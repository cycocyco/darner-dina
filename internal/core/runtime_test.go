package core

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

type testZipEntry struct {
	name string
	data []byte
}

func makeTestZip(t *testing.T, entries []testZipEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, entry := range entries {
		if strings.HasSuffix(entry.name, "/") {
			if _, err := zw.CreateHeader(&zip.FileHeader{Name: entry.name, Method: zip.Store}); err != nil {
				t.Fatal(err)
			}
			continue
		}
		w, err := zw.Create(entry.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(entry.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return fmt.Sprintf("%x", sum)
}

func serveRuntimeFiles(t *testing.T, files map[string][]byte) *httptest.Server {
	t.Helper()
	oldClient := runtimeHTTPClient
	runtimeHTTPClient = func() *http.Client { return &http.Client{Timeout: runtimeHTTPTimeout} }
	t.Cleanup(func() { runtimeHTTPClient = oldClient })
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		if r.Method == http.MethodHead {
			return
		}
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func runtimeTestPaths(t *testing.T) Paths {
	t.Helper()
	tmp := t.TempDir()
	local := filepath.Join(tmp, "local")
	darnerDir := filepath.Join(tmp, "Darner")
	gameDir := filepath.Join(tmp, "Game")
	mkdir(t, darnerDir)
	mkdir(t, gameDir)
	writeFile(t, filepath.Join(darnerDir, DarnerExeName), "")
	writeFile(t, filepath.Join(gameDir, GameExeName), "")
	env := Env{"LOCALAPPDATA": local}
	return DiscoverPaths(env, LauncherConfig{
		DarnerExe: filepath.Join(darnerDir, DarnerExeName),
		GameDir:   gameDir,
	})
}

func findRuntime(t *testing.T, items []RuntimeItem, id string) RuntimeItem {
	t.Helper()
	for _, item := range items {
		if item.ID == id {
			return item
		}
	}
	t.Fatalf("runtime %s not found in %+v", id, items)
	return RuntimeItem{}
}

func overrideNvidiaRuntime(t *testing.T, url, sha string, entries []zipEntry) {
	t.Helper()
	oldURL, oldSHA, oldEntries := nvidiaRuntimeURL, nvidiaRuntimeSHA, nvidiaRuntimeEntries
	nvidiaRuntimeURL, nvidiaRuntimeSHA, nvidiaRuntimeEntries = url, sha, entries
	t.Cleanup(func() {
		nvidiaRuntimeURL, nvidiaRuntimeSHA, nvidiaRuntimeEntries = oldURL, oldSHA, oldEntries
	})
}

func overrideAMDRuntime(t *testing.T, baseURL string, files []remoteFile) {
	t.Helper()
	oldBase, oldFiles := amdRuntimeBaseURL, amdRuntimeFiles
	amdRuntimeBaseURL, amdRuntimeFiles = baseURL, files
	t.Cleanup(func() {
		amdRuntimeBaseURL, amdRuntimeFiles = oldBase, oldFiles
	})
}

func overrideXeSSRuntime(t *testing.T, url, sha string, entries []zipEntry) {
	t.Helper()
	oldURL, oldSHA, oldEntries := xessRuntimeURL, xessRuntimeSHA, xessRuntimeEntries
	xessRuntimeURL, xessRuntimeSHA, xessRuntimeEntries = url, sha, entries
	t.Cleanup(func() {
		xessRuntimeURL, xessRuntimeSHA, xessRuntimeEntries = oldURL, oldSHA, oldEntries
	})
}

func assertNoRuntimeLeftovers(t *testing.T, dir string) {
	t.Helper()
	if !dirExists(dir) {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".runtime-stage-") || strings.Contains(name, ".backup-") {
			t.Errorf("runtime leftover %s in %s", name, dir)
		}
	}
}

func TestListRuntimesDetection(t *testing.T) {
	paths := runtimeTestPaths(t)
	items := ListRuntimes(paths)
	wantIDs := []string{RuntimeNvidia, RuntimeAMD, RuntimeDLSS5, RuntimeXeSS, RuntimeMFG, RuntimeAgility}
	if len(items) != len(wantIDs) {
		t.Fatalf("ListRuntimes returned %d items, want %d: %+v", len(items), len(wantIDs), items)
	}
	for i, id := range wantIDs {
		if items[i].ID != id {
			t.Errorf("item %d ID = %q, want %q", i, items[i].ID, id)
		}
		if items[i].Installed {
			t.Errorf("%s should not be installed in a fresh fixture", id)
		}
		if items[i].Name == "" || items[i].Desc == "" || items[i].Note == "" {
			t.Errorf("%s has empty display fields: %+v", id, items[i])
		}
	}
	for id, wantDownloadable := range map[string]bool{
		RuntimeNvidia:  true,
		RuntimeAMD:     true,
		RuntimeDLSS5:   false,
		RuntimeXeSS:    true,
		RuntimeMFG:     true,
		RuntimeAgility: false,
	} {
		if got := findRuntime(t, items, id).Downloadable; got != wantDownloadable {
			t.Errorf("%s Downloadable = %v, want %v", id, got, wantDownloadable)
		}
	}
	if got := findRuntime(t, items, RuntimeDLSS5).Note; !strings.Contains(got, paths.DarnerDir) || !strings.Contains(got, "dlss5-compat") || !strings.Contains(got, "276162560") {
		t.Errorf("dlss5 note lacks directory/size guidance: %q", got)
	}

	// NVIDIA: require every DLL, including Ray Reconstruction's nvngx_dlssd.dll.
	nvBin := filepath.Join(paths.Home, "nvidia-sdk", "Streamline", "bin", "x64")
	for _, name := range nvidiaRuntimeDLLs[:len(nvidiaRuntimeDLLs)-1] {
		writeFile(t, filepath.Join(nvBin, name), "x")
	}
	if findRuntime(t, ListRuntimes(paths), RuntimeNvidia).Installed {
		t.Error("nvidia-streamline counted installed without nvngx_dlssd.dll")
	}
	writeFile(t, filepath.Join(nvBin, "nvngx_dlssd.dll"), "x")
	nv := findRuntime(t, ListRuntimes(paths), RuntimeNvidia)
	if !nv.Installed || nv.Path != nvBin {
		t.Errorf("nvidia-streamline installed=%v path=%q, want true at %q", nv.Installed, nv.Path, nvBin)
	}

	// AMD: the loader alone is not an install; all three DLLs are.
	amdDir := filepath.Join(paths.Home, "amd-fidelityfx")
	writeFile(t, filepath.Join(amdDir, "amd_fidelityfx_loader_dx12.dll"), "x")
	if findRuntime(t, ListRuntimes(paths), RuntimeAMD).Installed {
		t.Error("amd-fidelityfx counted installed with only the loader")
	}
	writeFile(t, filepath.Join(amdDir, "amd_fidelityfx_upscaler_dx12.dll"), "x")
	writeFile(t, filepath.Join(amdDir, "amd_fidelityfx_framegeneration_dx12.dll"), "x")
	amd := findRuntime(t, ListRuntimes(paths), RuntimeAMD)
	if !amd.Installed || amd.Path != amdDir {
		t.Errorf("amd-fidelityfx installed=%v path=%q, want true at %q", amd.Installed, amd.Path, amdDir)
	}

	// DLSS 5 neural runtime: strict size, beside exe or in dlss5-compat\.
	dlss5Exe := filepath.Join(paths.DarnerDir, DLSS5RuntimeName)
	dlss5Compat := filepath.Join(paths.DarnerDir, "dlss5-compat", DLSS5RuntimeName)
	writeFile(t, dlss5Exe, "tiny")
	dlss5 := findRuntime(t, ListRuntimes(paths), RuntimeDLSS5)
	if dlss5.Installed {
		t.Error("dlss5-neural counted installed with wrong size")
	}
	if !strings.Contains(dlss5.Note, "大小不符") || !strings.Contains(dlss5.Note, "276162560") {
		t.Errorf("wrong-size dlss5 note = %q", dlss5.Note)
	}
	if err := os.Remove(dlss5Exe); err != nil {
		t.Fatal(err)
	}
	writeSparseFile(t, dlss5Compat, DLSS5RuntimeSize)
	dlss5 = findRuntime(t, ListRuntimes(paths), RuntimeDLSS5)
	if !dlss5.Installed || dlss5.Path != dlss5Compat {
		t.Errorf("dlss5-compat exact size not accepted: %+v", dlss5)
	}
	_ = os.Remove(dlss5Compat)
	writeSparseFile(t, dlss5Exe, DLSS5RuntimeSize)
	dlss5 = findRuntime(t, ListRuntimes(paths), RuntimeDLSS5)
	if !dlss5.Installed || dlss5.Path != dlss5Exe {
		t.Errorf("dlss5 beside exe exact size not accepted: %+v", dlss5)
	}

	// XeSS: both DLLs in xess\ beside darner.exe.
	xessDir := filepath.Join(paths.DarnerDir, "xess")
	writeFile(t, filepath.Join(xessDir, "libxess_fg.dll"), "x")
	if findRuntime(t, ListRuntimes(paths), RuntimeXeSS).Installed {
		t.Error("xess counted installed with only libxess_fg.dll")
	}
	writeFile(t, filepath.Join(xessDir, "libxell.dll"), "x")
	xess := findRuntime(t, ListRuntimes(paths), RuntimeXeSS)
	if !xess.Installed || xess.Path != xessDir {
		t.Errorf("xess installed=%v path=%q, want true at %q", xess.Installed, xess.Path, xessDir)
	}

	// Agility SDK: D3D12\D3D12Core.dll in the game directory or beside darner.exe.
	gameD3D := filepath.Join(paths.GameDir, "D3D12", "D3D12Core.dll")
	writeFile(t, gameD3D, "x")
	agility := findRuntime(t, ListRuntimes(paths), RuntimeAgility)
	if !agility.Installed || agility.Path != gameD3D {
		t.Errorf("agility in game dir not detected: %+v", agility)
	}
	_ = os.Remove(gameD3D)
	exeD3D := filepath.Join(paths.DarnerDir, "D3D12", "D3D12Core.dll")
	writeFile(t, exeD3D, "x")
	agility = findRuntime(t, ListRuntimes(paths), RuntimeAgility)
	if !agility.Installed || agility.Path != exeD3D {
		t.Errorf("agility beside exe not detected: %+v", agility)
	}
}

func TestListRuntimesBesideExeLayout(t *testing.T) {
	paths := runtimeTestPaths(t)

	// FULL package layout: NVIDIA and AMD folders sit beside darner.exe
	// instead of under Home.
	nvBeside := filepath.Join(paths.DarnerDir, "nvidia-sdk", "Streamline", "bin", "x64")
	for _, name := range nvidiaRuntimeDLLs[:len(nvidiaRuntimeDLLs)-1] {
		writeFile(t, filepath.Join(nvBeside, name), "x")
	}
	if findRuntime(t, ListRuntimes(paths), RuntimeNvidia).Installed {
		t.Error("nvidia-streamline beside exe counted installed with a missing DLL")
	}
	writeFile(t, filepath.Join(nvBeside, nvidiaRuntimeDLLs[len(nvidiaRuntimeDLLs)-1]), "x")
	nv := findRuntime(t, ListRuntimes(paths), RuntimeNvidia)
	if !nv.Installed || nv.Path != nvBeside {
		t.Errorf("nvidia-streamline beside exe installed=%v path=%q, want true at %q", nv.Installed, nv.Path, nvBeside)
	}

	amdBeside := filepath.Join(paths.DarnerDir, "amd-fidelityfx")
	writeFile(t, filepath.Join(amdBeside, "amd_fidelityfx_loader_dx12.dll"), "x")
	if findRuntime(t, ListRuntimes(paths), RuntimeAMD).Installed {
		t.Error("amd-fidelityfx beside exe counted installed with only the loader")
	}
	writeFile(t, filepath.Join(amdBeside, "amd_fidelityfx_upscaler_dx12.dll"), "x")
	writeFile(t, filepath.Join(amdBeside, "amd_fidelityfx_framegeneration_dx12.dll"), "x")
	amd := findRuntime(t, ListRuntimes(paths), RuntimeAMD)
	if !amd.Installed || amd.Path != amdBeside {
		t.Errorf("amd-fidelityfx beside exe installed=%v path=%q, want true at %q", amd.Installed, amd.Path, amdBeside)
	}
}

func writeSparseFile(t *testing.T, path string, size int64) {
	t.Helper()
	mkdir(t, filepath.Dir(path))
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(size); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestDownloadRuntimeNvidiaInstallAndUpdate(t *testing.T) {
	paths := runtimeTestPaths(t)
	var zipEntries []testZipEntry
	for _, entry := range nvidiaRuntimeEntries {
		zipEntries = append(zipEntries, testZipEntry{name: entry.Name, data: []byte("nvidia:" + entry.Name)})
	}
	zipData := makeTestZip(t, zipEntries)
	srv := serveRuntimeFiles(t, map[string][]byte{"/streamline.zip": zipData})
	overrideNvidiaRuntime(t, srv.URL+"/streamline.zip", sha256Hex(zipData), nvidiaRuntimeEntries)

	var calls [][2]int64
	progress := func(done, total int64) {
		calls = append(calls, [2]int64{done, total})
	}
	if err := DownloadRuntime(paths, RuntimeNvidia, progress); err != nil {
		t.Fatalf("DownloadRuntime nvidia: %v", err)
	}
	target := filepath.Join(paths.Home, "nvidia-sdk", "Streamline")
	for _, entry := range nvidiaRuntimeEntries {
		got, err := os.ReadFile(filepath.Join(target, filepath.FromSlash(entry.Dest)))
		if err != nil {
			t.Fatalf("installed file %s: %v", entry.Dest, err)
		}
		want := "nvidia:" + entry.Name
		if string(got) != want {
			t.Errorf("%s = %q, want %q", entry.Dest, got, want)
		}
	}
	if len(calls) == 0 {
		t.Fatal("progress callback was never called")
	}
	last := calls[len(calls)-1]
	if last[0] != int64(len(zipData)) || last[1] != int64(len(zipData)) {
		t.Errorf("final progress = %v, want %d/%d", last, len(zipData), len(zipData))
	}
	var previous int64
	for _, call := range calls {
		if call[0] < previous {
			t.Errorf("progress went backwards: %v after %d", call, previous)
		}
		previous = call[0]
	}
	if item := findRuntime(t, ListRuntimes(paths), RuntimeNvidia); !item.Installed || item.Path != filepath.Join(target, "bin", "x64") {
		t.Errorf("nvidia not detected after install: %+v", item)
	}

	// Downloading again updates atomically: a stale file disappears and no
	// temp/backup directory remains.
	writeFile(t, filepath.Join(target, "stale.dll"), "old")
	calls = nil
	if err := DownloadRuntime(paths, RuntimeNvidia, progress); err != nil {
		t.Fatalf("update nvidia: %v", err)
	}
	if fileExists(filepath.Join(target, "stale.dll")) {
		t.Error("update left a stale file in the runtime directory")
	}
	last = calls[len(calls)-1]
	if last[0] != int64(len(zipData)) || last[1] != int64(len(zipData)) {
		t.Errorf("update final progress = %v, want %d/%d", last, len(zipData), len(zipData))
	}
	assertNoRuntimeLeftovers(t, filepath.Join(paths.Home, "nvidia-sdk"))
}

func TestDownloadRuntimeAMDInstall(t *testing.T) {
	paths := runtimeTestPaths(t)
	var serverFiles = map[string][]byte{}
	files := make([]remoteFile, 0, len(amdRuntimeFiles))
	var totalBytes int64
	for _, file := range amdRuntimeFiles {
		data := []byte("amd:" + file.Name)
		serverFiles["/"+file.Relative] = data
		files = append(files, remoteFile{
			Relative: file.Relative,
			Name:     file.Name,
			SHA256:   sha256Hex(data),
			Limit:    maxZipEntryBytes,
		})
		totalBytes += int64(len(data))
	}
	srv := serveRuntimeFiles(t, serverFiles)
	overrideAMDRuntime(t, srv.URL, files)

	var calls [][2]int64
	err := DownloadRuntime(paths, RuntimeAMD, func(done, total int64) {
		calls = append(calls, [2]int64{done, total})
	})
	if err != nil {
		t.Fatalf("DownloadRuntime amd: %v", err)
	}
	target := filepath.Join(paths.Home, "amd-fidelityfx")
	for _, file := range files {
		got, err := os.ReadFile(filepath.Join(target, file.Name))
		if err != nil {
			t.Fatalf("installed file %s: %v", file.Name, err)
		}
		if want := "amd:" + file.Name; string(got) != want {
			t.Errorf("%s = %q, want %q", file.Name, got, want)
		}
	}
	if len(calls) == 0 {
		t.Fatal("progress callback was never called")
	}
	last := calls[len(calls)-1]
	if last[0] != totalBytes || last[1] != totalBytes {
		t.Errorf("final progress = %v, want %d/%d", last, totalBytes, totalBytes)
	}
	if item := findRuntime(t, ListRuntimes(paths), RuntimeAMD); !item.Installed || item.Path != target {
		t.Errorf("amd not detected after install: %+v", item)
	}
	assertNoRuntimeLeftovers(t, paths.Home)
}

func TestDownloadRuntimeXeSSInstall(t *testing.T) {
	paths := runtimeTestPaths(t)
	zipData := makeTestZip(t, []testZipEntry{
		{name: "bin/"},
		{name: "bin/extra.dll", data: []byte("not in manifest")},
		{name: "bin/libxess_fg.dll", data: []byte("xess-fg")},
		{name: "bin/libxell.dll", data: []byte("xess-xell")},
	})
	srv := serveRuntimeFiles(t, map[string][]byte{"/XeSS_SDK_3.0.2.zip": zipData})
	overrideXeSSRuntime(t, srv.URL+"/XeSS_SDK_3.0.2.zip", sha256Hex(zipData), xessRuntimeEntries)

	var calls [][2]int64
	err := DownloadRuntime(paths, RuntimeXeSS, func(done, total int64) {
		calls = append(calls, [2]int64{done, total})
	})
	if err != nil {
		t.Fatalf("DownloadRuntime xess: %v", err)
	}
	target := filepath.Join(paths.DarnerDir, "xess")
	for name, want := range map[string]string{
		"libxess_fg.dll": "xess-fg",
		"libxell.dll":    "xess-xell",
	} {
		got, err := os.ReadFile(filepath.Join(target, name))
		if err != nil {
			t.Fatalf("installed %s: %v", name, err)
		}
		if string(got) != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if fileExists(filepath.Join(target, "extra.dll")) {
		t.Error("zip entry not in the manifest was extracted")
	}
	if len(calls) == 0 {
		t.Fatal("progress callback was never called")
	}
	last := calls[len(calls)-1]
	if last[0] != int64(len(zipData)) || last[1] != int64(len(zipData)) {
		t.Errorf("final progress = %v, want %d/%d", last, len(zipData), len(zipData))
	}
	if item := findRuntime(t, ListRuntimes(paths), RuntimeXeSS); !item.Installed || item.Path != target {
		t.Errorf("xess not detected after install: %+v", item)
	}
	assertNoRuntimeLeftovers(t, paths.DarnerDir)
}

func TestDownloadRuntimeVerificationFailureCleansUp(t *testing.T) {
	t.Run("nvidia archive hash mismatch keeps old install", func(t *testing.T) {
		paths := runtimeTestPaths(t)
		oldTarget := filepath.Join(paths.Home, "nvidia-sdk", "Streamline")
		writeFile(t, filepath.Join(oldTarget, "marker.txt"), "old")
		srv := serveRuntimeFiles(t, map[string][]byte{"/bad.zip": []byte("not the pinned archive")})
		overrideNvidiaRuntime(t, srv.URL+"/bad.zip", strings.Repeat("0", 64), nvidiaRuntimeEntries)

		err := DownloadRuntime(paths, RuntimeNvidia, nil)
		if err == nil {
			t.Fatal("expected SHA-256 failure")
		}
		if !strings.Contains(err.Error(), "SHA-256") {
			t.Errorf("error = %v, want SHA-256 mismatch", err)
		}
		if !fileExists(filepath.Join(oldTarget, "marker.txt")) {
			t.Error("failed update removed the existing install")
		}
		assertNoRuntimeLeftovers(t, filepath.Join(paths.Home, "nvidia-sdk"))
	})

	t.Run("amd second file hash mismatch leaves no target", func(t *testing.T) {
		paths := runtimeTestPaths(t)
		good := []byte("good")
		bad := []byte("bad")
		files := []remoteFile{
			{Relative: "signedbin/amd_fidelityfx_loader_dx12.dll", Name: "amd_fidelityfx_loader_dx12.dll", SHA256: sha256Hex(good), Limit: maxZipEntryBytes},
			{Relative: "signedbin/amd_fidelityfx_upscaler_dx12.dll", Name: "amd_fidelityfx_upscaler_dx12.dll", SHA256: strings.Repeat("f", 64), Limit: maxZipEntryBytes},
		}
		srv := serveRuntimeFiles(t, map[string][]byte{
			"/signedbin/amd_fidelityfx_loader_dx12.dll":   good,
			"/signedbin/amd_fidelityfx_upscaler_dx12.dll": bad,
		})
		overrideAMDRuntime(t, srv.URL, files)

		err := DownloadRuntime(paths, RuntimeAMD, nil)
		if err == nil {
			t.Fatal("expected SHA-256 failure")
		}
		if !strings.Contains(err.Error(), "SHA-256") || !strings.Contains(err.Error(), "amd_fidelityfx_upscaler_dx12.dll") {
			t.Errorf("error = %v, want SHA-256 failure for second file", err)
		}
		target := filepath.Join(paths.Home, "amd-fidelityfx")
		if dirExists(target) || fileExists(target) {
			t.Errorf("failed download left target %s behind", target)
		}
		assertNoRuntimeLeftovers(t, paths.Home)
	})
}

func TestDownloadRuntimeZipSlipRejected(t *testing.T) {
	paths := runtimeTestPaths(t)
	entries := []zipEntry{{Name: "bin/x64/sl.interposer.dll", Dest: "bin/x64/sl.interposer.dll"}}
	zipData := makeTestZip(t, []testZipEntry{
		{name: "bin/x64/sl.interposer.dll", data: []byte("ok")},
		{name: "../evil.dll", data: []byte("evil")},
	})
	srv := serveRuntimeFiles(t, map[string][]byte{"/evil.zip": zipData})
	overrideNvidiaRuntime(t, srv.URL+"/evil.zip", sha256Hex(zipData), entries)

	err := DownloadRuntime(paths, RuntimeNvidia, nil)
	if err == nil {
		t.Fatal("expected zip slip entry to be rejected")
	}
	if !strings.Contains(err.Error(), "非法路径") {
		t.Errorf("error = %v, want unsafe zip path error", err)
	}
	if fileExists(filepath.Join(paths.Home, "nvidia-sdk", "evil.dll")) ||
		fileExists(filepath.Join(paths.Home, "evil.dll")) {
		t.Error("zip slip entry escaped the staging directory")
	}
	if dirExists(filepath.Join(paths.Home, "nvidia-sdk", "Streamline")) {
		t.Error("zip slip archive was installed")
	}
	assertNoRuntimeLeftovers(t, filepath.Join(paths.Home, "nvidia-sdk"))
}

func TestExtractZipRejectsUnsafeEntryNames(t *testing.T) {
	for _, badName := range []string{
		"../evil.dll",
		"bin/../../evil.dll",
		"/absolute.dll",
		`bin\evil.dll`,
		"C:/evil.dll",
	} {
		t.Run(badName, func(t *testing.T) {
			dir := t.TempDir()
			archive := filepath.Join(dir, "bad.zip")
			zipData := makeTestZip(t, []testZipEntry{
				{name: "ok.dll", data: []byte("ok")},
				{name: badName, data: []byte("evil")},
			})
			if err := os.WriteFile(archive, zipData, 0o644); err != nil {
				t.Fatal(err)
			}
			dest := filepath.Join(dir, "dest")
			err := extractZip(archive, []zipEntry{{Name: "ok.dll", Dest: "ok.dll"}}, dest, maxZipEntryBytes)
			if err == nil {
				t.Fatalf("extractZip accepted unsafe entry %q", badName)
			}
			if fileExists(filepath.Join(dir, "evil.dll")) {
				t.Error("unsafe entry was written outside dest")
			}
			if fileExists(filepath.Join(dest, "ok.dll")) {
				t.Error("extraction wrote files despite rejecting the archive")
			}
		})
	}
}

func TestDownloadRuntimeNotDownloadableAndErrors(t *testing.T) {
	paths := runtimeTestPaths(t)
	if err := DownloadRuntime(paths, RuntimeDLSS5, nil); err == nil || !strings.Contains(err.Error(), "没有公开下载源") {
		t.Errorf("dlss5 error = %v", err)
	}
	if err := DownloadRuntime(paths, RuntimeAgility, nil); err == nil || !strings.Contains(err.Error(), "只检测不下载") {
		t.Errorf("agility error = %v", err)
	}
	if err := DownloadRuntime(paths, "mfg-unlock", nil); err == nil || !strings.Contains(err.Error(), "未知运行时") {
		t.Errorf("unknown id error = %v", err)
	}
	if err := DownloadRuntime(Paths{}, RuntimeNvidia, nil); err == nil {
		t.Error("expected missing home error")
	}
	if err := DownloadRuntime(Paths{}, RuntimeXeSS, nil); err == nil {
		t.Error("expected missing darner directory error")
	}
}
