package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

const logHeaderSample = "darner         build v2026.12.24.04 (release line not named by the build), commit abc123\n" +
	"exe            darner.exe 12345 bytes, SHA-256 0000\n" +
	"os             Windows 11.0 build 26100\n" +
	"launch         --execute; no DARNER_* variable set\n"

func logTestPaths(home, gameDir string) Paths {
	return Paths{
		Home:         home,
		DarnerDir:    gameDir,
		DarnerExe:    filepath.Join(gameDir, "darner.exe"),
		LocalAppData: filepath.Dir(home),
	}
}

func writePlayLog(t *testing.T, dir, name, content string, modTime time.Time) string {
	t.Helper()
	path := filepath.Join(dir, name)
	writeFile(t, path, content)
	if !modTime.IsZero() {
		if err := os.Chtimes(path, modTime, modTime); err != nil {
			t.Fatalf("chtimes %s: %v", path, err)
		}
	}
	return path
}

func TestLastLaunchModeNativeAndFallbacks(t *testing.T) {
	tmp := t.TempDir()
	now := time.Now()

	cases := []struct {
		name       string
		content    string
		wantMode   string
		wantReason string
		wantOK     bool
	}{
		{
			name:     "native",
			content:  logHeaderSample + `native         C:\Games\Game\native\darner.exe` + "\n" + "mods           winmm.dll: C:\\Windows\\System32\\winmm.dll\n",
			wantMode: "Native",
			wantOK:   true,
		},
		{
			name: "fallback rebar",
			content: logHeaderSample +
				`native         not used: no card: NVIDIA GeForce RTX 3050 lacks mesh shaders, Resizable BAR (is it on in the BIOS?), enhanced barriers; the game starts the classic way` + "\n",
			wantMode:   "Classic",
			wantReason: "Resizable BAR",
			wantOK:     true,
		},
		{
			name: "fallback version check",
			content: logHeaderSample +
				`native         not used: this is another version of the game than the native program is for (its BLAKE3 is deadbeef); the game starts the classic way` + "\n",
			wantMode:   "Classic",
			wantReason: "校验失败",
			wantOK:     true,
		},
		{
			name: "classic chosen",
			content: logHeaderSample +
				`native         not used: the settings say classic; the game starts the classic way` + "\n",
			wantMode:   "Classic",
			wantReason: "Classic",
			wantOK:     true,
		},
		{
			name: "classic options only",
			content: logHeaderSample +
				`native         not used: started with options that only the classic way has; the game starts the classic way` + "\n",
			wantMode:   "Classic",
			wantReason: "Classic",
			wantOK:     true,
		},
		{
			name:     "new version without native line",
			content:  logHeaderSample + "gpu            NVIDIA GeForce RTX 5080\n",
			wantMode: "Native",
			wantOK:   true,
		},
		{
			name: "classic asked but removed",
			content: logHeaderSample +
				"native         the settings ask for Classic, which this version no longer has\n",
			wantMode: "Native",
			wantOK:   true,
		},
		{
			name:    "unrecognized text",
			content: "hello world\nnot a darner log\n",
			wantOK:  false,
		},
		{
			name:    "empty file",
			content: "",
			wantOK:  false,
		},
		{
			name:    "already running",
			content: logHeaderSample + "native         the game is running already (busy)\n",
			wantOK:  false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(tmp, "case-"+strings.ReplaceAll(tc.name, " ", "-"))
			homeDir := filepath.Join(dir, "home")
			game := filepath.Join(dir, "game")
			logs := filepath.Join(homeDir, "logs")
			mkdir(t, logs)
			writePlayLog(t, logs, "darner-play-20261224-120000-1234.log", tc.content, now)
			p := logTestPaths(homeDir, game)
			mode, reason, ok := LastLaunchMode(p)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v (mode=%q reason=%q)", ok, tc.wantOK, mode, reason)
			}
			if !ok {
				return
			}
			if mode != tc.wantMode {
				t.Errorf("mode = %q, want %q", mode, tc.wantMode)
			}
			if tc.wantReason != "" && !strings.Contains(reason, tc.wantReason) {
				t.Errorf("reason = %q, want it to contain %q", reason, tc.wantReason)
			}
			if tc.wantReason == "" && tc.name == "native" && reason != "" {
				t.Errorf("native reason = %q, want empty", reason)
			}
		})
	}

	// No log at all.
	emptyHome := filepath.Join(tmp, "no-logs-home")
	emptyGame := filepath.Join(tmp, "no-logs-game")
	if _, _, ok := LastLaunchMode(logTestPaths(emptyHome, emptyGame)); ok {
		t.Errorf("LastLaunchMode without any log: ok = true, want false")
	}
}

func TestLastLaunchModePicksNewestMainPlayLog(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	gameDir := filepath.Join(tmp, "game")
	logs := filepath.Join(home, "logs")
	mkdir(t, logs)
	now := time.Now()

	writePlayLog(t, logs, "darner-play-20261223-000000-1.log", logHeaderSample+`native         C:\Games\Game\native\darner.exe`+"\n", now.Add(-3*time.Hour))
	writePlayLog(t, logs, "darner-play-20261224-000000-2.log", logHeaderSample+
		`native         not used: the settings say classic; the game starts the classic way`+"\n", now.Add(-2*time.Hour))
	// Newer companion/native/preload logs must be ignored.
	writePlayLog(t, logs, "darner-play-20261225-000000-3-native.log", "INFO darner_pc::start: everything is in place; the game begins\n", now.Add(-time.Hour))
	writePlayLog(t, logs, "darner-play-20261225-000000-3-native-pipelines.log", "pipeline log\n", now.Add(-30*time.Minute))
	writePlayLog(t, logs, "darner-preload-20261226-000000-4.log", "preload log\n", now.Add(-time.Minute))

	mode, reason, ok := LastLaunchMode(logTestPaths(home, gameDir))
	if !ok || mode != "Classic" || !strings.Contains(reason, "Classic") {
		t.Errorf("selected mode = %q reason = %q ok = %v, want newest main log (Classic selected)", mode, reason, ok)
	}
}

func TestLastLaunchModeBesideExeAndLegacyPlayLog(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home") // no logs here
	gameDir := filepath.Join(tmp, "game")
	gameLogs := filepath.Join(gameDir, "logs")
	mkdir(t, gameLogs)
	writePlayLog(t, gameLogs, "play.log", logHeaderSample+`native         C:\Games\Game\native\darner.exe`+"\n", time.Now())

	mode, reason, ok := LastLaunchMode(logTestPaths(home, gameDir))
	if !ok || mode != "Native" {
		t.Errorf("legacy beside-exe play.log: mode=%q reason=%q ok=%v", mode, reason, ok)
	}

	// Fallback log in a logs folder above the exe folder (bin layout).
	binDir := filepath.Join(tmp, "Darner", "bin")
	aboveLogs := filepath.Join(tmp, "Darner", "logs")
	mkdir(t, aboveLogs)
	writePlayLog(t, aboveLogs, "darner-play-20261224-111111-9.log", logHeaderSample+
		`native         not used: no card: X lacks Resizable BAR (is it on in the BIOS?); the game starts the classic way`+"\n", time.Now())
	mode, reason, ok = LastLaunchMode(logTestPaths(filepath.Join(tmp, "empty-home"), binDir))
	if !ok || mode != "Classic" || !strings.Contains(reason, "Resizable BAR") {
		t.Errorf("above-exe logs: mode=%q reason=%q ok=%v", mode, reason, ok)
	}
}

func TestLastLaunchModeCompanionNativeLogAndUTF16(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	gameDir := filepath.Join(tmp, "game")
	logs := filepath.Join(home, "logs")
	mkdir(t, logs)
	now := time.Now()
	writePlayLog(t, logs, "darner-play-20261224-120000-1.log", logHeaderSample, now)
	writePlayLog(t, logs, "darner-play-20261224-120000-1-native.log",
		"INFO darner_pc::start: everything is in place; the game begins\n", now.Add(-time.Second))
	mode, reason, ok := LastLaunchMode(logTestPaths(home, gameDir))
	if !ok || mode != "Native" {
		t.Errorf("companion native log: mode=%q reason=%q ok=%v", mode, reason, ok)
	}

	// UTF-16LE play log with BOM (old logs written by Windows).
	home2 := filepath.Join(tmp, "home2")
	logs2 := filepath.Join(home2, "logs")
	mkdir(t, logs2)
	text := logHeaderSample + `native         not used: the settings say classic; the game starts the classic way` + "\n"
	u := utf16.Encode([]rune(text))
	raw := []byte{0xFF, 0xFE}
	for _, r := range u {
		raw = append(raw, byte(r), byte(r>>8))
	}
	if err := os.WriteFile(filepath.Join(logs2, "darner-play-20261224-120000-2.log"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	mode, reason, ok = LastLaunchMode(logTestPaths(home2, gameDir))
	if !ok || mode != "Classic" || !strings.Contains(reason, "Classic") {
		t.Errorf("UTF-16 log: mode=%q reason=%q ok=%v", mode, reason, ok)
	}
}
