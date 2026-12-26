package core

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDownloadCandidates(t *testing.T) {
	gh := "https://github.com/NVIDIA-RTX/Streamline/releases/download/v2.14.16/streamline-sdk-v2.14.16.zip"
	raw := "https://raw.githubusercontent.com/GPUOpen-LibrariesAndSDKs/FidelityFX-SDK/v2.4.0/Kits/FidelityFX/signedbin/a.dll"

	if got := downloadCandidates(gh, DownloadSourceOfficial); len(got) != 1 || got[0] != gh {
		t.Errorf("official candidates = %v", got)
	}
	if got := downloadCandidates(gh, ""); len(got) != 1 || got[0] != gh {
		t.Errorf("empty source candidates = %v", got)
	}
	got := downloadCandidates(gh, DownloadSourceMirror)
	if len(got) != len(mirrorPrefixes)+1 {
		t.Fatalf("mirror candidates = %v", got)
	}
	for i, prefix := range mirrorPrefixes {
		if got[i] != prefix+gh {
			t.Errorf("candidate %d = %q, want %q", i, got[i], prefix+gh)
		}
	}
	if got[len(got)-1] != gh {
		t.Errorf("last candidate = %q, want official %q", got[len(got)-1], gh)
	}
	if got := downloadCandidates(raw, DownloadSourceMirror); got[len(got)-1] != raw || len(got) != len(mirrorPrefixes)+1 {
		t.Errorf("raw mirror candidates = %v", got)
	}
	other := "https://example.com/file.zip"
	if got := downloadCandidates(other, DownloadSourceMirror); len(got) != 1 || got[0] != other {
		t.Errorf("non-github candidates = %v", got)
	}
	if NormalizeDownloadSource("mirror") != DownloadSourceMirror ||
		NormalizeDownloadSource("bogus") != DownloadSourceOfficial ||
		NormalizeDownloadSource("") != DownloadSourceOfficial {
		t.Error("NormalizeDownloadSource mismatch")
	}
}

// Mirror candidates are tried in order: an HTTP failure and a SHA256
// mismatch both move on to the next candidate instead of installing.
func TestDownloadVerifiedFallbackOrder(t *testing.T) {
	good := []byte("good bytes")
	var hits []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits = append(hits, r.URL.Path)
		switch r.URL.Path {
		case "/fail":
			w.WriteHeader(http.StatusBadGateway)
		case "/bad":
			_, _ = w.Write([]byte("tampered"))
		case "/good":
			_, _ = w.Write(good)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	old := mirrorPrefixes
	mirrorPrefixes = []string{srv.URL + "/fail?u=", srv.URL + "/bad?u=", srv.URL + "/good?u="}
	defer func() { mirrorPrefixes = old }()

	dest := filepath.Join(t.TempDir(), "file.bin")
	done, err := downloadVerified(&http.Client{}, "https://github.com/x/y.zip",
		DownloadSourceMirror, dest, 1<<20, sha256Hex(good), nil)
	if err != nil {
		t.Fatalf("downloadVerified: %v", err)
	}
	if done != int64(len(good)) {
		t.Errorf("done = %d, want %d", done, len(good))
	}
	if got, _ := os.ReadFile(dest); string(got) != string(good) {
		t.Errorf("dest = %q, want good bytes", got)
	}
	want := []string{"/fail", "/bad", "/good"}
	if strings.Join(hits, ",") != strings.Join(want, ",") {
		t.Errorf("candidate order = %v, want %v", hits, want)
	}
}

// End to end: mirror mode downloads through the prefix and installs only
// after the pinned SHA256 passes.
func TestDownloadRuntimeMirrorInstall(t *testing.T) {
	paths := runtimeTestPaths(t)
	var zipEntries []testZipEntry
	for _, entry := range xessRuntimeEntries {
		zipEntries = append(zipEntries, testZipEntry{name: entry.Name, data: []byte("xess:" + entry.Name)})
	}
	zipData := makeTestZip(t, zipEntries)
	var hits []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits = append(hits, r.URL.Path)
		_, _ = w.Write(zipData)
	}))
	defer srv.Close()
	oldClient := runtimeHTTPClient
	runtimeHTTPClient = func() *http.Client { return &http.Client{Timeout: runtimeHTTPTimeout} }
	defer func() { runtimeHTTPClient = oldClient }()
	oldPrefixes := mirrorPrefixes
	mirrorPrefixes = []string{srv.URL + "/mirror/"}
	defer func() { mirrorPrefixes = oldPrefixes }()
	oldURL, oldSHA := xessRuntimeURL, xessRuntimeSHA
	xessRuntimeURL = "https://github.com/intel/xess/releases/download/v3.0.2/XeSS_SDK_3.0.2.zip"
	xessRuntimeSHA = sha256Hex(zipData)
	defer func() { xessRuntimeURL, xessRuntimeSHA = oldURL, oldSHA }()

	if err := DownloadRuntimeWithSource(paths, RuntimeXeSS, DownloadSourceMirror, nil); err != nil {
		t.Fatalf("DownloadRuntimeWithSource mirror: %v", err)
	}
	if len(hits) != 1 || !strings.HasPrefix(hits[0], "/mirror/https://github.com/intel/xess/") {
		t.Errorf("mirror hits = %v", hits)
	}
	if item := findRuntime(t, ListRuntimes(paths), RuntimeXeSS); !item.Installed {
		t.Errorf("xess not installed via mirror: %+v", item)
	}
}

func TestDownloadSourceConfigPersistence(t *testing.T) {
	base := t.TempDir()
	cfg := LauncherConfig{DownloadSource: DownloadSourceMirror}
	if _, err := SaveConfig(nil, base, cfg); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	loaded, _, exists, err := LoadConfig(nil, base)
	if err != nil || !exists {
		t.Fatalf("LoadConfig exists=%v err=%v", exists, err)
	}
	if loaded.DownloadSource != DownloadSourceMirror {
		t.Errorf("loaded download_source = %q", loaded.DownloadSource)
	}
	raw, err := os.ReadFile(filepath.Join(base, "darner-dina", "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"download_source": "mirror"`) {
		t.Errorf("config.json missing download_source: %s", raw)
	}
}
