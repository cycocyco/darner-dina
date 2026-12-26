package core

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.2.0", "0.2.0", 0},
		{"0.2.0", "0.3.0", -1},
		{"0.3.0", "0.2.0", 1},
		{"v0.2.0", "0.2.0", 0},
		{"0.10.0", "0.9.9", 1},
		{"1.0.0-beta.2", "1.0.0-beta.10", -1},
		{"1.0.0-beta.1", "1.0.0", -1},
		{"1.0.0", "1.0.0-rc.1", 1},
		{"1.0.0+build.1", "1.0.0+build.2", 0},
		{"", "0.1.0", -1},
	}
	for _, tc := range cases {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func manifestServer(t *testing.T, m updateManifest) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(m)
	}))
}

func TestCheckUpdateReturnsNewerVersionAndNotes(t *testing.T) {
	srv := manifestServer(t, updateManifest{
		Version:    "0.3.0",
		Notes:      "## 0.3.0\n- 新功能",
		Date:       "2026-12-25T12:00:00Z",
		URL:        "https://github.com/cycocyco/darner-dina/releases/download/v0.3.0/darner-dina-0.3.0-windows-amd64.tar.gz",
		Signature2: "sig2",
	})
	defer srv.Close()

	info, ok := checkUpdate(context.Background(), srv.Client(), srv.URL+"/update-windows-amd64.json", "0.2.0", 2*time.Second)
	if !ok {
		t.Fatal("checkUpdate() = no update, want 0.3.0")
	}
	if info.Version != "0.3.0" {
		t.Errorf("Version = %q, want 0.3.0", info.Version)
	}
	if info.Notes != "## 0.3.0\n- 新功能" {
		t.Errorf("Notes = %q", info.Notes)
	}
	if !info.Date.Equal(time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)) {
		t.Errorf("Date = %v", info.Date)
	}
	if info.URL == "" {
		t.Error("URL is empty")
	}
}

func TestCheckUpdateIgnoresSameOrOlderVersion(t *testing.T) {
	for _, version := range []string{"0.2.0", "0.1.9"} {
		srv := manifestServer(t, updateManifest{
			Version:    version,
			URL:        "https://example.com/a.tar.gz",
			Signature2: "sig2",
		})
		info, ok := checkUpdate(context.Background(), srv.Client(), srv.URL+"/m.json", "0.2.0", 2*time.Second)
		srv.Close()
		if ok || info.Version != "" {
			t.Errorf("version %s: checkUpdate() = (%+v, %v), want no update", version, info, ok)
		}
	}
}

func TestCheckUpdateRejectsIncompleteManifest(t *testing.T) {
	cases := []updateManifest{
		{Version: "0.3.0", URL: "https://example.com/a.tar.gz"},   // no signature2
		{Version: "0.3.0", Signature2: "sig2"},                    // no URL
		{URL: "https://example.com/a.tar.gz", Signature2: "sig2"}, // no version
	}
	for i, m := range cases {
		srv := manifestServer(t, m)
		_, ok := checkUpdate(context.Background(), srv.Client(), srv.URL+"/m.json", "0.2.0", 2*time.Second)
		srv.Close()
		if ok {
			t.Errorf("case %d: checkUpdate() accepted incomplete manifest %+v", i, m)
		}
	}
}

func TestCheckUpdateHTTPErrorIsSilentAndNotRetried(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()

	start := time.Now()
	info, ok := checkUpdate(context.Background(), srv.Client(), srv.URL+"/m.json", "0.2.0", 2*time.Second)
	if ok || info.Version != "" {
		t.Fatalf("checkUpdate() = (%+v, %v), want silent no update", info, ok)
	}
	if n := requests.Load(); n != 1 {
		t.Errorf("requests = %d, want 1 (no retries)", n)
	}
	if time.Since(start) > time.Second {
		t.Errorf("failed check took %v, want fast", time.Since(start))
	}
}

func TestCheckUpdateBadJSONIsSilent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "{not json")
	}))
	defer srv.Close()
	if _, ok := checkUpdate(context.Background(), srv.Client(), srv.URL+"/m.json", "0.2.0", 2*time.Second); ok {
		t.Fatal("checkUpdate() accepted invalid JSON")
	}
}

func TestCheckUpdateTimesOutSilentlyAndNotRetried(t *testing.T) {
	var requests atomic.Int32
	handlerDone := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
		}
		close(handlerDone)
	}))
	defer srv.Close()

	start := time.Now()
	info, ok := checkUpdate(context.Background(), srv.Client(), srv.URL+"/m.json", "0.2.0", 100*time.Millisecond)
	elapsed := time.Since(start)

	if ok || info.Version != "" {
		t.Fatalf("checkUpdate() = (%+v, %v), want silent no update on timeout", info, ok)
	}
	if elapsed > time.Second {
		t.Errorf("timeout check took %v, want near 100ms", elapsed)
	}
	select {
	case <-handlerDone:
	case <-time.After(time.Second):
		t.Error("timed-out request was not canceled")
	}
	if n := requests.Load(); n != 1 {
		t.Errorf("requests = %d, want 1 (no retries)", n)
	}
}

func TestCheckUpdateRespectsCanceledContext(t *testing.T) {
	srv := manifestServer(t, updateManifest{
		Version:    "0.3.0",
		URL:        "https://example.com/a.tar.gz",
		Signature2: "sig2",
	})
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	info, ok := checkUpdate(ctx, srv.Client(), srv.URL+"/m.json", "0.2.0", 2*time.Second)
	if ok || info.Version != "" {
		t.Fatalf("checkUpdate() = (%+v, %v), want silent no update", info, ok)
	}
	if time.Since(start) > time.Second {
		t.Errorf("canceled check took %v, want fast", time.Since(start))
	}
}

func TestProxyUpdateSourceManifestAndOpen(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/cycocyco/darner-dina/releases":
			io.WriteString(w, `[{"tag_name":"v0.4.0-beta.1","draft":false,"prerelease":true},{"tag_name":"v0.3.0","draft":false,"prerelease":false}]`)
		case "/cycocyco/darner-dina/releases/download/v0.4.0-beta.1/update-windows-amd64.json":
			gotPath = r.URL.Path
			io.WriteString(w, `{"version":"0.4.0-beta.1","url":"https://example.com/a.tar.gz","signature2":"sig2"}`)
		case "/file.tar.gz":
			io.WriteString(w, "archive-bytes")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	src := &ProxyUpdateSource{
		client:     srv.Client(),
		repo:       "cycocyco/darner-dina",
		target:     "windows-amd64",
		apiBase:    srv.URL,
		githubBase: srv.URL,
	}
	body, err := src.Manifest(context.Background(), true)
	if err != nil {
		t.Fatalf("Manifest(prereleases=true): %v", err)
	}
	data, _ := io.ReadAll(body)
	body.Close()
	if gotPath == "" {
		t.Fatal("prerelease manifest was not requested")
	}
	var m updateManifest
	if err := json.Unmarshal(data, &m); err != nil || m.Version != "0.4.0-beta.1" {
		t.Errorf("prerelease manifest = %s, err %v", data, err)
	}

	body, err = src.Open(context.Background(), srv.URL+"/file.tar.gz")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	data, _ = io.ReadAll(body)
	body.Close()
	if string(data) != "archive-bytes" {
		t.Errorf("Open body = %q, want archive-bytes", data)
	}
	if _, err := src.Open(context.Background(), srv.URL+"/missing"); err == nil {
		t.Error("Open of 404 succeeded, want error")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestUpdateOpenMirrorFallbackOrder: official URL first, then each mirror
// prefix in order, until one succeeds; non-GitHub URLs are not mirrored.
func TestUpdateOpenMirrorFallbackOrder(t *testing.T) {
	old := mirrorPrefixes
	mirrorPrefixes = []string{"https://m1.example/", "https://m2.example/"}
	defer func() { mirrorPrefixes = old }()

	var tried []string
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		tried = append(tried, r.URL.String())
		status := http.StatusBadGateway
		body := "boom"
		if strings.HasPrefix(r.URL.String(), "https://m2.example/") {
			status, body = http.StatusOK, "manifest-bytes"
		}
		return &http.Response{
			StatusCode: status,
			Status:     http.StatusText(status),
			Body:       io.NopCloser(strings.NewReader(body)),
			Header:     make(http.Header),
		}, nil
	})}
	src := &ProxyUpdateSource{client: client}
	raw := "https://github.com/cycocyco/darner-dina/releases/latest/download/update-windows-amd64.json"
	body, err := src.Open(context.Background(), raw)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	data, _ := io.ReadAll(body)
	body.Close()
	if string(data) != "manifest-bytes" {
		t.Errorf("body = %q, want manifest-bytes", data)
	}
	want := []string{raw, "https://m1.example/" + raw, "https://m2.example/" + raw}
	if len(tried) != len(want) {
		t.Fatalf("tried = %v, want %v", tried, want)
	}
	for i := range want {
		if tried[i] != want[i] {
			t.Errorf("tried[%d] = %q, want %q", i, tried[i], want[i])
		}
	}

	// Non-GitHub URLs (e.g. the API base in tests) are tried once, as-is.
	tried = nil
	if _, err := src.Open(context.Background(), "https://api.github.com/repos/x/y/releases"); err == nil {
		t.Error("Open of failing API URL succeeded")
	}
	if len(tried) != 1 {
		t.Errorf("api tried = %v, want single attempt", tried)
	}
}
