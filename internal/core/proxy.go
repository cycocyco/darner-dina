package core

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// proxyDialTimeout is how long a local proxy port has to accept a TCP
// connection before it is skipped.
const proxyDialTimeout = 300 * time.Millisecond

// localProxyPorts are the common local proxy ports probed, in priority
// order, when no proxy environment variable is set.
var localProxyPorts = []int{7890, 7897, 10809, 10808, 1080, 20171, 33210, 2080}

// proxyEnvNames are read in priority order. The lowercase names are the
// conventional spellings on Unix, where both may be set to different
// values.
var proxyEnvNames = []string{
	"HTTPS_PROXY", "https_proxy",
	"HTTP_PROXY", "http_proxy",
	"ALL_PROXY", "all_proxy",
}

type dialFunc func(ctx context.Context, network, addr string) (net.Conn, error)

func defaultProxyDial(ctx context.Context, network, addr string) (net.Conn, error) {
	d := net.Dialer{Timeout: proxyDialTimeout}
	return d.DialContext(ctx, network, addr)
}

// DetectProxies returns candidate proxy URLs for update requests, most
// preferred first.
//
// HTTPS_PROXY, HTTP_PROXY and ALL_PROXY (and their lowercase spellings)
// are read first; when at least one holds a valid proxy URL, those URLs
// are returned in that order without probing local ports. A value without
// a scheme is taken as http://.
//
// Otherwise the local proxy ports in localProxyPorts are probed at the
// same time, each with a TCP connect timeout of 300ms. Every reachable
// port yields both an http:// and a socks5:// URL, with all http URLs
// before the socks5 ones ("prefer http"). An empty result means no proxy
// was found and requests should go direct.
func DetectProxies() []string {
	if env := proxiesFromEnv(); len(env) > 0 {
		return env
	}
	return probeLocalProxies(localProxyPorts, proxyDialTimeout, defaultProxyDial)
}

// proxiesFromEnv returns the valid proxy URLs set in the environment,
// deduplicated, in priority order.
func proxiesFromEnv() []string {
	seen := make(map[string]bool)
	var out []string
	for _, name := range proxyEnvNames {
		raw := strings.TrimSpace(os.Getenv(name))
		if raw == "" {
			continue
		}
		u, ok := parseProxyURL(raw)
		if !ok {
			continue
		}
		s := u.String()
		if seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

// parseProxyURL parses a proxy URL, defaulting to the http scheme when the
// value has none, as HTTP_PROXY often does (127.0.0.1:7890).
func parseProxyURL(raw string) (*url.URL, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, false
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return nil, false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "socks5", "socks5h":
		u.Scheme = strings.ToLower(u.Scheme)
		return u, true
	default:
		return nil, false
	}
}

// probeLocalProxies dials every port at the same time under one timeout
// and returns the reachable ones as proxy URLs: all http:// URLs first, in
// port order, then all socks5:// URLs in port order.
func probeLocalProxies(ports []int, timeout time.Duration, dial dialFunc) []string {
	if len(ports) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	reachable := make([]bool, len(ports))
	var wg sync.WaitGroup
	for i, port := range ports {
		wg.Add(1)
		go func() {
			defer wg.Done()
			conn, err := dial(ctx, "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
			if err != nil {
				return
			}
			_ = conn.Close()
			reachable[i] = true
		}()
	}
	wg.Wait()

	var out []string
	for i, port := range ports {
		if reachable[i] {
			out = append(out, "http://127.0.0.1:"+strconv.Itoa(port))
		}
	}
	for i, port := range ports {
		if reachable[i] {
			out = append(out, "socks5://127.0.0.1:"+strconv.Itoa(port))
		}
	}
	return out
}

// ProxyHTTPClient returns an HTTP client for update checks and downloads
// that uses the proxies DetectProxies finds, trying them in order (http
// before socks5) when a connection fails, or goes direct when none is
// found. timeout bounds a whole request, including reading the body.
func ProxyHTTPClient(timeout time.Duration) *http.Client {
	var transports []*http.Transport
	for _, raw := range DetectProxies() {
		u, ok := parseProxyURL(raw)
		if !ok {
			continue
		}
		tr := newHTTPTransport(timeout)
		tr.Proxy = http.ProxyURL(u)
		transports = append(transports, tr)
	}
	client := &http.Client{Timeout: timeout}
	if len(transports) == 0 {
		client.Transport = newHTTPTransport(timeout)
		return client
	}
	if len(transports) == 1 {
		client.Transport = transports[0]
		return client
	}
	client.Transport = &proxyFallbackTransport{transports: transports}
	return client
}

func newHTTPTransport(timeout time.Duration) *http.Transport {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if timeout > 0 {
		tr.DialContext = (&net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}).DialContext
	}
	return tr
}

// proxyFallbackTransport tries each proxy transport in order until one
// connects. It is only safe for requests without a body (the update
// check and downloads are GETs); a request with a body is sent through the
// first proxy alone, as its body cannot be replayed.
type proxyFallbackTransport struct {
	transports []*http.Transport
}

func (t *proxyFallbackTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	var lastErr error
	for i, tr := range t.transports {
		resp, err := tr.RoundTrip(req)
		if err == nil {
			return resp, nil
		}
		lastErr = err
		if req.Context().Err() != nil {
			break
		}
		if i == 0 && req.Body != nil && req.Body != http.NoBody {
			break
		}
	}
	if lastErr == nil {
		lastErr = errors.New("core: no proxy transport available")
	}
	return nil, lastErr
}

func (t *proxyFallbackTransport) CloseIdleConnections() {
	for _, tr := range t.transports {
		tr.CloseIdleConnections()
	}
}
