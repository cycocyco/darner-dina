package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeReuseTree(t *testing.T, dir string, names []string, contentPrefix string) {
	t.Helper()
	mkdir(t, dir)
	for _, name := range names {
		writeFile(t, filepath.Join(dir, name), contentPrefix+name)
	}
}

func TestReuseRuntimeNvidiaSourceShapes(t *testing.T) {
	nvRel := []string{"nvidia-sdk", "Streamline", "bin", "x64"}
	cases := []struct {
		name    string
		srcFunc func(root string) string
	}{
		{
			name: "layout folder itself",
			srcFunc: func(root string) string {
				return filepath.Join(append([]string{root}, nvRel...)...)
			},
		},
		{
			name: "parent nvidia-sdk folder",
			srcFunc: func(root string) string {
				return filepath.Join(root, "nvidia-sdk")
			},
		},
		{
			name: "root folder containing nvidia-sdk",
			srcFunc: func(root string) string {
				return root
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			layoutDir := filepath.Join(append([]string{root}, nvRel...)...)
			writeReuseTree(t, layoutDir, nvidiaRuntimeDLLs, "src:")
			writeFile(t, filepath.Join(layoutDir, "nvngx_dlss.license.txt"), "license-src")
			writeFile(t, filepath.Join(layoutDir, "extra.dll"), "should-not-copy")

			paths := runtimeTestPaths(t)
			if err := ReuseRuntime(paths, RuntimeNvidia, tc.srcFunc(root)); err != nil {
				t.Fatalf("ReuseRuntime: %v", err)
			}
			target := filepath.Join(append([]string{paths.DarnerDir}, nvRel...)...)
			for _, name := range nvidiaRuntimeDLLs {
				got, err := os.ReadFile(filepath.Join(target, name))
				if err != nil {
					t.Fatalf("target %s: %v", name, err)
				}
				if want := "src:" + name; string(got) != want {
					t.Errorf("%s = %q, want %q", name, got, want)
				}
			}
			if got, err := os.ReadFile(filepath.Join(target, "nvngx_dlss.license.txt")); err != nil || string(got) != "license-src" {
				t.Errorf("license copied = %q, err=%v", got, err)
			}
			if fileExists(filepath.Join(target, "extra.dll")) {
				t.Error("non-required file extra.dll was copied")
			}
			item := findRuntime(t, ListRuntimes(paths), RuntimeNvidia)
			if !item.Installed || !samePath(item.Path, target) {
				t.Errorf("nvidia after reuse: installed=%v path=%q, want true at %q", item.Installed, item.Path, target)
			}
			assertNoRuntimeLeftovers(t, filepath.Join(paths.DarnerDir, "nvidia-sdk"))
		})
	}
}

func TestReuseRuntimeAMDAndXeSS(t *testing.T) {
	t.Run("amd fidelityfx from parent", func(t *testing.T) {
		root := t.TempDir()
		srcDir := filepath.Join(root, "bundle", "amd-fidelityfx")
		writeReuseTree(t, srcDir, amdRuntimeDLLs, "amd:")
		writeFile(t, filepath.Join(srcDir, "amd-fidelityfx-license.md"), "amd-license")
		writeFile(t, filepath.Join(srcDir, "unrelated.txt"), "ignore")

		paths := runtimeTestPaths(t)
		if err := ReuseRuntime(paths, RuntimeAMD, filepath.Join(root, "bundle")); err != nil {
			t.Fatalf("ReuseRuntime amd: %v", err)
		}
		target := filepath.Join(paths.DarnerDir, "amd-fidelityfx")
		for _, name := range amdRuntimeDLLs {
			got, err := os.ReadFile(filepath.Join(target, name))
			if err != nil || string(got) != "amd:"+name {
				t.Errorf("%s = %q, err=%v", name, got, err)
			}
		}
		if got, err := os.ReadFile(filepath.Join(target, "amd-fidelityfx-license.md")); err != nil || string(got) != "amd-license" {
			t.Errorf("license copied = %q, err=%v", got, err)
		}
		if fileExists(filepath.Join(target, "unrelated.txt")) {
			t.Error("unrelated file was copied")
		}
		item := findRuntime(t, ListRuntimes(paths), RuntimeAMD)
		if !item.Installed || !samePath(item.Path, target) {
			t.Errorf("amd after reuse: installed=%v path=%q, want %q", item.Installed, item.Path, target)
		}
		assertNoRuntimeLeftovers(t, paths.DarnerDir)
	})

	t.Run("xess from layout folder", func(t *testing.T) {
		root := t.TempDir()
		srcDir := filepath.Join(root, "somewhere", "xess")
		writeReuseTree(t, srcDir, xessRuntimeDLLs, "xess:")
		writeFile(t, filepath.Join(srcDir, "license.txt"), "xess-license")

		paths := runtimeTestPaths(t)
		if err := ReuseRuntime(paths, RuntimeXeSS, srcDir); err != nil {
			t.Fatalf("ReuseRuntime xess: %v", err)
		}
		target := filepath.Join(paths.DarnerDir, "xess")
		for _, name := range xessRuntimeDLLs {
			got, err := os.ReadFile(filepath.Join(target, name))
			if err != nil || string(got) != "xess:"+name {
				t.Errorf("%s = %q, err=%v", name, got, err)
			}
		}
		if got, err := os.ReadFile(filepath.Join(target, "license.txt")); err != nil || string(got) != "xess-license" {
			t.Errorf("license copied = %q, err=%v", got, err)
		}
		item := findRuntime(t, ListRuntimes(paths), RuntimeXeSS)
		if !item.Installed || !samePath(item.Path, target) {
			t.Errorf("xess after reuse: installed=%v path=%q, want %q", item.Installed, item.Path, target)
		}
		assertNoRuntimeLeftovers(t, paths.DarnerDir)
	})
}

func TestReuseRuntimeMissingFilesError(t *testing.T) {
	root := t.TempDir()
	layoutDir := filepath.Join(root, "nvidia-sdk", "Streamline", "bin", "x64")
	missingName := "nvngx_dlssd.dll"
	for _, name := range nvidiaRuntimeDLLs {
		if name == missingName {
			continue
		}
		writeFile(t, filepath.Join(layoutDir, name), "x")
	}

	paths := runtimeTestPaths(t)
	err := ReuseRuntime(paths, RuntimeNvidia, root)
	if err == nil {
		t.Fatal("expected missing file error")
	}
	if !strings.Contains(err.Error(), missingName) {
		t.Errorf("error = %v, want mention of missing %s", err, missingName)
	}
	if !strings.Contains(err.Error(), "缺少") {
		t.Errorf("error = %v, want clear missing-files wording", err)
	}
	if dirExists(filepath.Join(paths.DarnerDir, "nvidia-sdk", "Streamline", "bin", "x64")) {
		t.Error("target was created despite missing source files")
	}

	t.Run("empty source directory", func(t *testing.T) {
		empty := t.TempDir()
		paths := runtimeTestPaths(t)
		err := ReuseRuntime(paths, RuntimeAMD, empty)
		if err == nil {
			t.Fatal("expected missing file error")
		}
		for _, name := range amdRuntimeDLLs {
			if !strings.Contains(err.Error(), name) {
				t.Errorf("error = %v, want mention of %s", err, name)
			}
		}
		_ = paths
	})
}

func TestReuseRuntimeDLSS5SizeValidation(t *testing.T) {
	t.Run("wrong size rejected", func(t *testing.T) {
		root := t.TempDir()
		writeSparseFile(t, filepath.Join(root, DLSS5RuntimeName), 1024)
		paths := runtimeTestPaths(t)
		err := ReuseRuntime(paths, RuntimeDLSS5, root)
		if err == nil {
			t.Fatal("expected size mismatch error")
		}
		if !strings.Contains(err.Error(), "大小不符") || !strings.Contains(err.Error(), "276162560") {
			t.Errorf("error = %v, want strict size mismatch", err)
		}
		if fileExists(filepath.Join(paths.DarnerDir, DLSS5RuntimeName)) {
			t.Error("wrong-size file was installed")
		}
		assertNoRuntimeLeftovers(t, paths.DarnerDir)
	})

	t.Run("missing file error", func(t *testing.T) {
		root := t.TempDir()
		paths := runtimeTestPaths(t)
		err := ReuseRuntime(paths, RuntimeDLSS5, root)
		if err == nil || !strings.Contains(err.Error(), DLSS5RuntimeName) {
			t.Errorf("error = %v, want missing %s", err, DLSS5RuntimeName)
		}
	})

	t.Run("exact size from folder copied beside exe", func(t *testing.T) {
		root := t.TempDir()
		writeSparseFile(t, filepath.Join(root, DLSS5RuntimeName), DLSS5RuntimeSize)
		paths := runtimeTestPaths(t)
		if err := ReuseRuntime(paths, RuntimeDLSS5, root); err != nil {
			t.Fatalf("ReuseRuntime dlss5: %v", err)
		}
		target := filepath.Join(paths.DarnerDir, DLSS5RuntimeName)
		if size, ok := fileSize(target); !ok || size != DLSS5RuntimeSize {
			t.Errorf("target size = %d (ok=%v), want %d", size, ok, DLSS5RuntimeSize)
		}
		item := findRuntime(t, ListRuntimes(paths), RuntimeDLSS5)
		if !item.Installed || !samePath(item.Path, target) {
			t.Errorf("dlss5 after reuse: installed=%v path=%q, want %q", item.Installed, item.Path, target)
		}
		assertNoRuntimeLeftovers(t, paths.DarnerDir)
	})

	t.Run("exact size from dlss5-compat subdir", func(t *testing.T) {
		root := t.TempDir()
		writeSparseFile(t, filepath.Join(root, "dlss5-compat", DLSS5RuntimeName), DLSS5RuntimeSize)
		paths := runtimeTestPaths(t)
		if err := ReuseRuntime(paths, RuntimeDLSS5, root); err != nil {
			t.Fatalf("ReuseRuntime dlss5 compat: %v", err)
		}
		target := filepath.Join(paths.DarnerDir, DLSS5RuntimeName)
		if size, ok := fileSize(target); !ok || size != DLSS5RuntimeSize {
			t.Errorf("target size = %d (ok=%v), want %d", size, ok, DLSS5RuntimeSize)
		}
		item := findRuntime(t, ListRuntimes(paths), RuntimeDLSS5)
		if !item.Installed {
			t.Errorf("dlss5 not detected after reuse: %+v", item)
		}
		assertNoRuntimeLeftovers(t, paths.DarnerDir)
	})
}

func TestReuseRuntimeSameSourceAndTarget(t *testing.T) {
	paths := runtimeTestPaths(t)
	target := filepath.Join(paths.DarnerDir, "nvidia-sdk", "Streamline", "bin", "x64")
	writeReuseTree(t, target, nvidiaRuntimeDLLs, "existing:")
	writeFile(t, filepath.Join(target, "marker.txt"), "keep-me")

	if err := ReuseRuntime(paths, RuntimeNvidia, target); err != nil {
		t.Fatalf("ReuseRuntime same dir: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(target, "marker.txt")); err != nil || string(got) != "keep-me" {
		t.Errorf("same-source reuse replaced target contents: %q err=%v", got, err)
	}
	item := findRuntime(t, ListRuntimes(paths), RuntimeNvidia)
	if !item.Installed || !samePath(item.Path, target) {
		t.Errorf("nvidia not installed after same-source validation: %+v", item)
	}
	assertNoRuntimeLeftovers(t, filepath.Join(paths.DarnerDir, "nvidia-sdk"))

	// DLSS 5 source file already beside the exe: direct validation pass.
	dlss5Target := filepath.Join(paths.DarnerDir, DLSS5RuntimeName)
	writeSparseFile(t, dlss5Target, DLSS5RuntimeSize)
	if err := ReuseRuntime(paths, RuntimeDLSS5, paths.DarnerDir); err != nil {
		t.Fatalf("ReuseRuntime dlss5 same file: %v", err)
	}
	if size, ok := fileSize(dlss5Target); !ok || size != DLSS5RuntimeSize {
		t.Errorf("dlss5 target changed size: %d ok=%v", size, ok)
	}
	assertNoRuntimeLeftovers(t, paths.DarnerDir)
}

func TestReuseRuntimeFailurePreservesOldFiles(t *testing.T) {
	t.Run("incomplete source keeps old folder", func(t *testing.T) {
		paths := runtimeTestPaths(t)
		target := filepath.Join(paths.DarnerDir, "nvidia-sdk", "Streamline", "bin", "x64")
		writeReuseTree(t, target, nvidiaRuntimeDLLs, "old:")
		writeFile(t, filepath.Join(target, "marker.txt"), "old-marker")

		root := t.TempDir()
		srcDir := filepath.Join(root, "nvidia-sdk", "Streamline", "bin", "x64")
		for _, name := range nvidiaRuntimeDLLs[:len(nvidiaRuntimeDLLs)-1] {
			writeFile(t, filepath.Join(srcDir, name), "new:"+name)
		}
		err := ReuseRuntime(paths, RuntimeNvidia, root)
		if err == nil {
			t.Fatal("expected missing file failure")
		}
		if got, err := os.ReadFile(filepath.Join(target, "marker.txt")); err != nil || string(got) != "old-marker" {
			t.Errorf("old marker lost after failure: %q err=%v", got, err)
		}
		for _, name := range nvidiaRuntimeDLLs {
			got, err := os.ReadFile(filepath.Join(target, name))
			if err != nil || string(got) != "old:"+name {
				t.Errorf("old %s changed: %q err=%v", name, got, err)
			}
		}
		item := findRuntime(t, ListRuntimes(paths), RuntimeNvidia)
		if !item.Installed {
			t.Errorf("existing install no longer detected after failed reuse: %+v", item)
		}
		assertNoRuntimeLeftovers(t, filepath.Join(paths.DarnerDir, "nvidia-sdk"))
	})

	t.Run("wrong-size dlss5 keeps old file", func(t *testing.T) {
		paths := runtimeTestPaths(t)
		target := filepath.Join(paths.DarnerDir, DLSS5RuntimeName)
		writeSparseFile(t, target, DLSS5RuntimeSize)

		root := t.TempDir()
		writeSparseFile(t, filepath.Join(root, DLSS5RuntimeName), 4096)
		err := ReuseRuntime(paths, RuntimeDLSS5, root)
		if err == nil {
			t.Fatal("expected size mismatch failure")
		}
		if size, ok := fileSize(target); !ok || size != DLSS5RuntimeSize {
			t.Errorf("old dlss5 file changed after failure: size=%d ok=%v", size, ok)
		}
		item := findRuntime(t, ListRuntimes(paths), RuntimeDLSS5)
		if !item.Installed {
			t.Errorf("existing dlss5 no longer detected after failed reuse: %+v", item)
		}
		assertNoRuntimeLeftovers(t, paths.DarnerDir)
	})
}

func TestReuseRuntimeUnsupportedAndUnknown(t *testing.T) {
	paths := runtimeTestPaths(t)
	if err := ReuseRuntime(paths, RuntimeAgility, t.TempDir()); err == nil || !strings.Contains(err.Error(), "不支持") {
		t.Errorf("agility reuse error = %v, want unsupported error", err)
	}
	if err := ReuseRuntime(paths, "mfg-unlock", t.TempDir()); err == nil || !strings.Contains(err.Error(), "未知运行时") {
		t.Errorf("unknown id error = %v", err)
	}
	if err := ReuseRuntime(Paths{}, RuntimeNvidia, t.TempDir()); err == nil || !strings.Contains(err.Error(), "darner.exe") {
		t.Errorf("missing darner dir error = %v", err)
	}
}
