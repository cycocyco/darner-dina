package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func overrideMFGRuntime(t *testing.T, url, sha string) {
	t.Helper()
	oldURL, oldSHA := mfgRuntimeURL, mfgRuntimeSHA
	mfgRuntimeURL, mfgRuntimeSHA = url, sha
	t.Cleanup(func() { mfgRuntimeURL, mfgRuntimeSHA = oldURL, oldSHA })
}

func TestMFGRuntimeDetection(t *testing.T) {
	paths := runtimeTestPaths(t)
	item := findRuntime(t, ListRuntimes(paths), RuntimeMFG)
	if item.Installed || !item.Downloadable {
		t.Fatalf("fresh MFG item = %+v, want uninstalled downloadable", item)
	}
	wantPath := filepath.Join(paths.DarnerDir, "mfg", "MFGUnlocker.dll")
	if item.Path != wantPath {
		t.Errorf("MFG path = %q, want %q", item.Path, wantPath)
	}

	// winmm.dll beside darner.exe counts.
	writeFile(t, filepath.Join(paths.DarnerDir, "winmm.dll"), "dll")
	item = findRuntime(t, ListRuntimes(paths), RuntimeMFG)
	if !item.Installed || !strings.HasSuffix(item.Path, "winmm.dll") {
		t.Errorf("beside-exe winmm.dll not detected: %+v", item)
	}
	if err := os.Remove(filepath.Join(paths.DarnerDir, "winmm.dll")); err != nil {
		t.Fatal(err)
	}

	// mfg-unlocker folder in Home counts.
	mkdir(t, filepath.Join(paths.Home, "mfg-unlocker"))
	writeFile(t, filepath.Join(paths.Home, "mfg-unlocker", "MFGUnlocker.dll"), "dll")
	item = findRuntime(t, ListRuntimes(paths), RuntimeMFG)
	if !item.Installed {
		t.Errorf("home mfg-unlocker not detected: %+v", item)
	}
}

func TestDownloadRuntimeMFGInstall(t *testing.T) {
	paths := runtimeTestPaths(t)
	archive := makeTestZip(t, []testZipEntry{
		{name: "MFGUnlocker.dll", data: []byte("mfg-dll")},
		{name: "Only for games without DLSS/RTXMFG-Streamline/sl.interposer.dll", data: []byte("sl")},
	})
	srv := serveRuntimeFiles(t, map[string][]byte{"/mfg.zip": archive})
	overrideMFGRuntime(t, srv.URL+"/mfg.zip", sha256Hex(archive))

	if err := DownloadRuntime(paths, RuntimeMFG, nil); err != nil {
		t.Fatalf("DownloadRuntime MFG: %v", err)
	}
	dest := filepath.Join(paths.DarnerDir, "mfg", "MFGUnlocker.dll")
	data, err := os.ReadFile(dest)
	if err != nil || string(data) != "mfg-dll" {
		t.Fatalf("installed dll = %q, err %v", data, err)
	}
	// Only MFGUnlocker.dll is extracted; the Streamline subfolder is not.
	entries, err := os.ReadDir(filepath.Join(paths.DarnerDir, "mfg"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("mfg dir entries = %v, err %v", entries, err)
	}
	if item := findRuntime(t, ListRuntimes(paths), RuntimeMFG); !item.Installed {
		t.Errorf("MFG not installed after download: %+v", item)
	}
	assertNoRuntimeLeftovers(t, paths.DarnerDir)
}

func TestDownloadRuntimeMFGFailuresLeaveNothing(t *testing.T) {
	paths := runtimeTestPaths(t)

	// Missing MFGUnlocker.dll inside the zip.
	archive := makeTestZip(t, []testZipEntry{{name: "other.dll", data: []byte("x")}})
	srv := serveRuntimeFiles(t, map[string][]byte{"/mfg.zip": archive})
	overrideMFGRuntime(t, srv.URL+"/mfg.zip", sha256Hex(archive))
	if err := DownloadRuntime(paths, RuntimeMFG, nil); err == nil {
		t.Fatal("zip without MFGUnlocker.dll should fail")
	}
	if dirExists(filepath.Join(paths.DarnerDir, "mfg")) {
		t.Error("failed download left an mfg folder")
	}

	// SHA-256 mismatch.
	archive = makeTestZip(t, []testZipEntry{{name: "MFGUnlocker.dll", data: []byte("mfg")}})
	srv2 := serveRuntimeFiles(t, map[string][]byte{"/mfg.zip": archive})
	overrideMFGRuntime(t, srv2.URL+"/mfg.zip", strings.Repeat("0", 64))
	if err := DownloadRuntime(paths, RuntimeMFG, nil); err == nil {
		t.Fatal("SHA mismatch should fail")
	}
	if dirExists(filepath.Join(paths.DarnerDir, "mfg")) {
		t.Error("checksum failure left an mfg folder")
	}
	assertNoRuntimeLeftovers(t, paths.DarnerDir)
}

func TestReuseRuntimeMFG(t *testing.T) {
	paths := runtimeTestPaths(t)
	src := filepath.Join(t.TempDir(), "old", "mfg")
	mkdir(t, src)
	writeFile(t, filepath.Join(src, "winmm.dll"), "winmm")
	if err := ReuseRuntime(paths, RuntimeMFG, filepath.Dir(src)); err != nil {
		t.Fatalf("ReuseRuntime MFG: %v", err)
	}
	dest := filepath.Join(paths.DarnerDir, "mfg", "winmm.dll")
	if data, err := os.ReadFile(dest); err != nil || string(data) != "winmm" {
		t.Fatalf("reused dll = %q, err %v", data, err)
	}
	if item := findRuntime(t, ListRuntimes(paths), RuntimeMFG); !item.Installed {
		t.Errorf("MFG not installed after reuse: %+v", item)
	}
	if err := ReuseRuntime(paths, RuntimeMFG, t.TempDir()); err == nil {
		t.Error("reuse from empty folder should fail")
	}
}
