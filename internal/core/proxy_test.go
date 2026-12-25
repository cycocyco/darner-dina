package core

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

// clearProxyEnv removes every proxy variable from the test environment so
// ambient settings (such as a cloud egress proxy) do not leak into tests.
func clearProxyEnv(t *testing.T) {
	t.Helper()
	for _, name := range proxyEnvNames {
		t.Setenv(name, "")
	}
}

func TestDetectProxiesEnvPriorityAndNormalization(t *testing.T) {
	clearProxyEnv(t)
	t.Setenv("HTTP_PROXY", "127.0.0.1:8080")
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:7890")
	t.Setenv("ALL_PROXY", "socks5://127.0.0.1:1080")

	got := DetectProxies()
	want := []string{
		"http://127.0.0.1:7890",
		"http://127.0.0.1:8080",
		"socks5://127.0.0.1:1080",
	}
	if len(got) != len(want) {
		t.Fatalf("DetectProxies() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("DetectProxies()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestDetectProxiesEnvDedupesAndSkipsInvalid(t *testing.T) {
	clearProxyEnv(t)
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:7890")
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:7890")
	t.Setenv("ALL_PROXY", "ftp://127.0.0.1:21")

	got := DetectProxies()
	want := []string{"http://127.0.0.1:7890"}
	if len(got) != 1 || got[0] != want[0] {
		t.Fatalf("DetectProxies() = %v, want %v", got, want)
	}
}

func TestDetectProxiesLowercaseFallback(t *testing.T) {
	clearProxyEnv(t)
	t.Setenv("https_proxy", "http://127.0.0.1:7891")

	got := DetectProxies()
	if len(got) != 1 || got[0] != "http://127.0.0.1:7891" {
		t.Fatalf("DetectProxies() = %v, want lowercase https_proxy", got)
	}
}

func TestProbeLocalProxiesOrdersHTTPFirst(t *testing.T) {
	p1 := openLocalPort(t)
	p2 := openLocalPort(t)
	closed := closedLocalPort(t)

	got := probeLocalProxies([]int{closed, p1, p2}, time.Second, defaultProxyDial)
	want := []string{
		"http://127.0.0.1:" + strconv.Itoa(p1),
		"http://127.0.0.1:" + strconv.Itoa(p2),
		"socks5://127.0.0.1:" + strconv.Itoa(p1),
		"socks5://127.0.0.1:" + strconv.Itoa(p2),
	}
	if len(got) != len(want) {
		t.Fatalf("probeLocalProxies() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("probeLocalProxies()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestProbeLocalProxiesConcurrentAndTimesOut(t *testing.T) {
	ports := []int{7890, 7897, 10809, 10808, 1080, 20171, 33210, 2080}
	var active, maxActive atomic.Int32
	dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
		n := active.Add(1)
		for {
			m := maxActive.Load()
			if n <= m || maxActive.CompareAndSwap(m, n) {
				break
			}
		}
		<-ctx.Done()
		return nil, ctx.Err()
	}

	start := time.Now()
	got := probeLocalProxies(ports, 80*time.Millisecond, dial)
	elapsed := time.Since(start)

	if len(got) != 0 {
		t.Fatalf("probeLocalProxies() = %v, want none on timeout", got)
	}
	if maxActive.Load() != int32(len(ports)) {
		t.Errorf("max concurrent dials = %d, want %d (probes must run concurrently)", maxActive.Load(), len(ports))
	}
	if elapsed > time.Second {
		t.Errorf("probeLocalProxies took %v, want near the 80ms timeout", elapsed)
	}
}

func TestProxyHTTPClientUsesEnvProxy(t *testing.T) {
	clearProxyEnv(t)
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "direct")
	}))
	defer target.Close()

	proxied := make(chan string, 1)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxied <- r.URL.String()
		io.WriteString(w, "via-proxy")
	}))
	defer proxy.Close()
	t.Setenv("HTTP_PROXY", proxy.URL)

	client := ProxyHTTPClient(2 * time.Second)
	if client.Timeout != 2*time.Second {
		t.Errorf("client.Timeout = %v, want 2s", client.Timeout)
	}
	resp, err := client.Get(target.URL)
	if err != nil {
		t.Fatalf("GET through proxy: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "via-proxy" {
		t.Errorf("body = %q, want via-proxy", body)
	}
	select {
	case got := <-proxied:
		if got != target.URL+"/" {
			t.Errorf("proxy saw %q, want %q", got, target.URL+"/")
		}
	default:
		t.Error("proxy did not receive the request")
	}
}

func TestProxyHTTPClientFallsBackToNextProxy(t *testing.T) {
	clearProxyEnv(t)
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "direct")
	}))
	defer target.Close()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "second-proxy")
	}))
	defer proxy.Close()

	dead := closedLocalPort(t)
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:"+strconv.Itoa(dead))
	t.Setenv("ALL_PROXY", proxy.URL)

	resp, err := ProxyHTTPClient(2 * time.Second).Get(target.URL)
	if err != nil {
		t.Fatalf("GET with fallback proxy: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "second-proxy" {
		t.Errorf("body = %q, want second-proxy", body)
	}
}

func TestProxyHTTPClientDirectWithoutProxy(t *testing.T) {
	clearProxyEnv(t)
	oldPorts := localProxyPorts
	localProxyPorts = nil
	defer func() { localProxyPorts = oldPorts }()
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "direct")
	}))
	defer target.Close()

	resp, err := ProxyHTTPClient(2 * time.Second).Get(target.URL)
	if err != nil {
		t.Fatalf("direct GET: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "direct" {
		t.Errorf("body = %q, want direct", body)
	}
}

func TestParseProxyURL(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"127.0.0.1:7890", "http://127.0.0.1:7890", true},
		{"http://127.0.0.1:7890", "http://127.0.0.1:7890", true},
		{"SOCKS5://127.0.0.1:1080", "socks5://127.0.0.1:1080", true},
		{"socks5h://user:pass@127.0.0.1:1080", "socks5h://user:pass@127.0.0.1:1080", true},
		{"ftp://127.0.0.1:21", "", false},
		{"", "", false},
		{"http://", "", false},
	}
	for _, tc := range cases {
		u, ok := parseProxyURL(tc.in)
		if ok != tc.ok {
			t.Errorf("parseProxyURL(%q) ok = %v, want %v", tc.in, ok, tc.ok)
			continue
		}
		if ok && u.String() != tc.want {
			t.Errorf("parseProxyURL(%q) = %q, want %q", tc.in, u.String(), tc.want)
		}
	}
}

func openLocalPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { ln.Close() })
	return ln.Addr().(*net.TCPAddr).Port
}

func closedLocalPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if err := ln.Close(); err != nil {
		t.Fatalf("close listener: %v", err)
	}
	// Confirm it is really closed before using it as an unreachable proxy.
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 200*time.Millisecond)
	if err == nil {
		conn.Close()
		t.Skipf("port %d was reused immediately after closing", port)
	}
	return port
}
