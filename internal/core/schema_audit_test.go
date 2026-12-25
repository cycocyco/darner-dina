package core

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// This file audits the launcher's schema against Darner's own setting tables.
// Darner ships two engines that share settings.ini:
//
//   - Classic: crates/darner-game/src/settings.rs
//   - Native:  native/crates/darner-game/src/settings.rs
//
// menu_style.ini and controls.ini come from
// crates/darner-hle/src/settings/extra.rs; dlss5.ini's choices are generated
// in code by crates/darner-hle/src/settings/neural.rs. Where the two
// settings.rs lists differ, the schema keeps the union of both official
// engines' tokens (see schema_data.go), because settings.ini is shared and the
// launcher supports switching between Native and Classic.
//
// The audit test locates the Darner tree via $DARNER_SRC or a sibling
// "Darner" directory and skips when the source tree is not available (CI
// without upstream). The self-contained regression test below always runs.

type rustSettingDef struct {
	choices []string
	page    string
	expr    string
}

type rustStartDef struct {
	choices []string
	store   string
	expr    string
}

func darnerSourceDir(t *testing.T) string {
	t.Helper()
	var candidates []string
	if env := strings.TrimSpace(os.Getenv("DARNER_SRC")); env != "" {
		candidates = append(candidates, env)
		if filepath.Base(env) != "Darner" {
			candidates = append(candidates, filepath.Join(env, "Darner"))
		}
	}
	if wd, err := os.Getwd(); err == nil {
		dir := wd
		for i := 0; i < 8; i++ {
			candidates = append(candidates,
				filepath.Join(dir, "Darner"),
				filepath.Join(dir, "..", "Darner"),
			)
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	for _, c := range candidates {
		c = filepath.Clean(c)
		if fileExists(filepath.Join(c, "native", "crates", "darner-game", "src", "settings.rs")) &&
			fileExists(filepath.Join(c, "crates", "darner-game", "src", "settings.rs")) {
			return c
		}
	}
	t.Skip("Darner source tree not found (set DARNER_SRC to audit against it)")
	return ""
}

// stripRustComments removes // and (nested) /* */ comments without touching
// string literals.
func stripRustComments(src string) string {
	var out strings.Builder
	out.Grow(len(src))
	inString, escaped := false, false
	for i := 0; i < len(src); {
		c := src[i]
		if inString {
			out.WriteByte(c)
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inString = false
			}
			i++
			continue
		}
		switch {
		case c == '"':
			inString = true
			out.WriteByte(c)
			i++
		case c == '/' && i+1 < len(src) && src[i+1] == '/':
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < len(src) && src[i+1] == '*':
			depth := 1
			i += 2
			for i < len(src) && depth > 0 {
				if i+1 < len(src) && src[i] == '/' && src[i+1] == '*' {
					depth++
					i += 2
				} else if i+1 < len(src) && src[i] == '*' && src[i+1] == '/' {
					depth--
					i += 2
				} else {
					i++
				}
			}
		default:
			out.WriteByte(c)
			i++
		}
	}
	return out.String()
}

// rustTopLevelEnd returns the index of the first byte at bracket depth zero
// that is one of stops (outside strings), or len(src) if none is found.
func rustTopLevelEnd(src string, stops string) int {
	depth := 0
	inString, escaped := false, false
	for i := 0; i < len(src); i++ {
		c := src[i]
		if inString {
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inString = false
			}
			continue
		}
		if c == '"' {
			inString = true
			continue
		}
		if strings.IndexByte(stops, c) >= 0 && depth == 0 {
			return i
		}
		switch c {
		case '[', '(', '{':
			depth++
		case ']', ')', '}':
			depth--
		}
	}
	return len(src)
}

var rustConstRe = regexp.MustCompile(`(?s)\bconst\s+([A-Z0-9_]+)\s*:\s*[^=]+?=\s*`)

func rustConsts(src string) map[string]string {
	out := map[string]string{}
	for _, m := range rustConstRe.FindAllStringSubmatchIndex(src, -1) {
		name := src[m[2]:m[3]]
		start := m[1]
		end := rustTopLevelEnd(src[start:], ";")
		if end == len(src)-start {
			continue
		}
		out[name] = strings.TrimSpace(src[start : start+end])
	}
	return out
}

func rustStrings(expr string) []string {
	var out []string
	inString, escaped := false, false
	var cur strings.Builder
	for i := 0; i < len(expr); i++ {
		c := expr[i]
		if !inString {
			if c == '"' {
				inString = true
				cur.Reset()
			}
			continue
		}
		if escaped {
			switch c {
			case 'n':
				cur.WriteByte('\n')
			case 't':
				cur.WriteByte('\t')
			case '\\', '"':
				cur.WriteByte(c)
			default:
				cur.WriteByte(c)
			}
			escaped = false
			continue
		}
		switch c {
		case '\\':
			escaped = true
		case '"':
			out = append(out, cur.String())
			inString = false
		default:
			cur.WriteByte(c)
		}
	}
	return out
}

var rustChoiceCallRe = regexp.MustCompile(`\bc\(\s*"((?:[^"\\]|\\.)*)"`)
var rustTupleFirstRe = regexp.MustCompile(`\(\s*"((?:[^"\\]|\\.)*)"`)

func resolveRustExpr(expr string, consts map[string]string, tuple bool, seen map[string]bool) []string {
	expr = strings.TrimSpace(expr)
	if seen == nil {
		seen = map[string]bool{}
	}
	if strings.HasPrefix(expr, "&[") || strings.HasPrefix(expr, "[") {
		if tuple {
			var out []string
			for _, m := range rustTupleFirstRe.FindAllStringSubmatch(expr, -1) {
				out = append(out, rustUnescape(m[1]))
			}
			return out
		}
		var out []string
		for _, m := range rustChoiceCallRe.FindAllStringSubmatch(expr, -1) {
			out = append(out, rustUnescape(m[1]))
		}
		return out
	}
	name := expr
	if seen[name] {
		return nil
	}
	seen[name] = true
	if v, ok := consts[name]; ok {
		return resolveRustExpr(v, consts, tuple, seen)
	}
	base := name
	if idx := strings.LastIndex(base, "::"); idx >= 0 {
		base = base[idx+2:]
	}
	if v, ok := consts[base]; ok {
		return resolveRustExpr(v, consts, tuple, seen)
	}
	return nil
}

func rustUnescape(s string) string {
	var b strings.Builder
	escaped := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if escaped {
			switch c {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			default:
				b.WriteByte(c)
			}
			escaped = false
			continue
		}
		if c == '\\' {
			escaped = true
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

func rustFieldExpr(body, field string) (string, bool) {
	re := regexp.MustCompile(`\b` + regexp.QuoteMeta(field) + `\s*:\s*`)
	loc := re.FindStringIndex(body)
	if loc == nil {
		return "", false
	}
	rest := body[loc[1]:]
	end := rustTopLevelEnd(rest, ",")
	return strings.TrimSpace(rest[:end]), true
}

func parseRustSettings(path string) map[string]rustSettingDef {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	src := stripRustComments(string(raw))
	consts := rustConsts(src)
	out := map[string]rustSettingDef{}
	// Setting { key: "...", page: Page::..., choices: ... }
	re := regexp.MustCompile(`\bSetting\s*\{`)
	for _, loc := range re.FindAllStringIndex(src, -1) {
		start := loc[1]
		end := rustTopLevelEnd(src[start:], "}") // includes nested braces in depth
		if end == len(src)-start {
			continue
		}
		body := src[start : start+end]
		km := regexp.MustCompile(`\bkey\s*:\s*"([^"]+)"`).FindStringSubmatch(body)
		if len(km) < 2 {
			continue
		}
		key := km[1]
		cm := regexp.MustCompile(`\bchoices\s*:\s*`).FindStringIndex(body)
		if cm == nil {
			continue
		}
		rest := body[cm[1]:]
		ce := rustTopLevelEnd(rest, ",")
		expr := strings.TrimSpace(rest[:ce])
		page := ""
		if pm := regexp.MustCompile(`\bpage\s*:\s*Page::(\w+)`).FindStringSubmatch(body); len(pm) == 2 {
			page = pm[1]
		}
		out[key] = rustSettingDef{choices: resolveRustExpr(expr, consts, false, nil), page: page, expr: expr}
	}
	// untested("key", "label", "about", 0x..., Kind::..., choices_expr, When::...)
	ure := regexp.MustCompile(`\buntested\s*\(`)
	for _, loc := range ure.FindAllStringIndex(src, -1) {
		start := loc[1]
		end := rustTopLevelEnd(src[start:], ")")
		if end == len(src)-start {
			continue
		}
		body := src[start : start+end]
		parts := splitRustTopLevel(body, ',')
		if len(parts) < 6 {
			continue
		}
		key := strings.Trim(strings.TrimSpace(parts[0]), `"`)
		expr := strings.TrimSpace(parts[5])
		out[key] = rustSettingDef{choices: resolveRustExpr(expr, consts, false, nil), page: "Untested", expr: expr}
	}
	return out
}

func splitRustTopLevel(s string, sep byte) []string {
	var out []string
	start, depth := 0, 0
	inString, escaped := false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inString {
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inString = false
			}
			continue
		}
		if c == '"' {
			inString = true
			continue
		}
		switch c {
		case '[', '(', '{':
			depth++
		case ']', ')', '}':
			depth--
		case sep:
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	out = append(out, s[start:])
	return out
}

func parseRustStarts(extraPath, lightingPath string) map[string]rustStartDef {
	raw, err := os.ReadFile(extraPath)
	if err != nil {
		return nil
	}
	src := stripRustComments(string(raw))
	consts := rustConsts(src)
	if lraw, err := os.ReadFile(lightingPath); err == nil {
		lsrc := stripRustComments(string(lraw))
		for k, v := range rustConsts(lsrc) {
			consts[k] = v
		}
	}
	out := map[string]rustStartDef{}
	re := regexp.MustCompile(`\bStart\s*\{`)
	for _, loc := range re.FindAllStringIndex(src, -1) {
		start := loc[1]
		end := rustTopLevelEnd(src[start:], "}")
		if end == len(src)-start {
			continue
		}
		body := src[start : start+end]
		km := regexp.MustCompile(`\bkey\s*:\s*"([^"]+)"`).FindStringSubmatch(body)
		if len(km) < 2 {
			continue
		}
		key := km[1]
		store := ""
		if sm := regexp.MustCompile(`\bstore\s*:\s*Store::(\w+)`).FindStringSubmatch(body); len(sm) == 2 {
			store = sm[1]
		}
		vm := regexp.MustCompile(`\bvalues\s*:\s*`).FindStringIndex(body)
		if vm == nil {
			continue
		}
		rest := body[vm[1]:]
		ve := rustTopLevelEnd(rest, ",")
		expr := strings.TrimSpace(rest[:ve])
		out[key] = rustStartDef{choices: resolveRustExpr(expr, consts, true, nil), store: store, expr: expr}
	}
	return out
}

func settingRaws(s Setting) []string {
	out := make([]string, 0, len(s.Choices))
	for _, c := range s.Choices {
		out = append(out, c.Raw)
	}
	return out
}

func sameStrings(a, b []string) bool { return reflect.DeepEqual(a, b) }

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	x := append([]string(nil), a...)
	y := append([]string(nil), b...)
	sort.Strings(x)
	sort.Strings(y)
	return reflect.DeepEqual(x, y)
}

func unionStrings(a, b []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(a)+len(b))
	for _, list := range [][]string{a, b} {
		for _, v := range list {
			if !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
	}
	return out
}

func TestSchemaAuditAgainstDarnerSource(t *testing.T) {
	root := darnerSourceDir(t)
	classicSettings := parseRustSettings(filepath.Join(root, "crates", "darner-game", "src", "settings.rs"))
	nativeSettings := parseRustSettings(filepath.Join(root, "native", "crates", "darner-game", "src", "settings.rs"))
	starts := parseRustStarts(
		filepath.Join(root, "crates", "darner-hle", "src", "settings", "extra.rs"),
		filepath.Join(root, "crates", "darner-hle", "src", "settings", "lighting.rs"),
	)
	if len(classicSettings) == 0 || len(nativeSettings) == 0 || len(starts) == 0 {
		t.Fatalf("failed to parse Darner source under %s: classic=%d native=%d starts=%d", root, len(classicSettings), len(nativeSettings), len(starts))
	}

	// dlss5 choices are generated by neural.rs choices(k) rather than listed
	// literally: preset/style 0..3, enabled/mask/ui Off/On, intensity/tone/
	// structure 0%..100% in 5% steps, skin Auto plus the same percentages.
	pct := make([]string, 0, 21)
	for i := 0; i <= 20; i++ {
		pct = append(pct, strconv.Itoa(i*5)+"%")
	}
	skin := append([]string{"Auto"}, pct...)
	dlss5Expected := map[string][]string{
		"dlss5.enabled":   {"Off", "On"},
		"dlss5.preset":    {"0", "1", "2", "3"},
		"dlss5.style":     {"0", "1", "2", "3"},
		"dlss5.intensity": pct,
		"dlss5.tone":      pct,
		"dlss5.structure": pct,
		"dlss5.skin":      skin,
		"dlss5.mask":      {"Off", "On"},
		"dlss5.ui":        {"Off", "On"},
	}
	dlss5Defaults := map[string]string{
		"dlss5.enabled": "Off", "dlss5.preset": "0", "dlss5.style": "1",
		"dlss5.intensity": "100%", "dlss5.tone": "100%", "dlss5.structure": "100%",
		"dlss5.skin": "Auto", "dlss5.mask": "Off", "dlss5.ui": "Off",
	}
	// Controls profile/enabled are not in extra.rs: profile is mouse.rs
	// Profile::ALL (darner, classic, modern, custom; default darner when the
	// key is absent) and enabled is a 0/1 switch defaulting to off (mouse.rs
	// initialises `enabled = false`).
	manualChoices := map[string][]string{
		"console": {"series-s", "series-x"},
		"profile": {"darner", "classic", "modern", "custom"},
		"enabled": {"0", "1"},
		"layer":   nil, // layer handled below
	}
	// display_mode's Darner row default is the first extra.rs value
	// ("windowed"), but the launcher intentionally defaults to borderless and
	// injects DARNER_DISPLAY_MODE=borderless (lee's local display_mode
	// injection change). Keep that documented override.
	defaultOverrides := map[string]string{
		"display_mode": "borderless",
		"console":      "series-x", // Darner picks Series S on <=8 GB cards, else Series X; schema uses the common Series X default.
	}

	seen := map[string]bool{}
	audited := 0
	for _, s := range Schema {
		if seen[s.Key] {
			t.Errorf("duplicate schema key %q", s.Key)
		}
		seen[s.Key] = true
		audited++
		got := settingRaws(s)
		switch s.File {
		case KindSettings:
			switch s.Section {
			case "picture":
				cs, cok := classicSettings[s.Key]
				ns, nok := nativeSettings[s.Key]
				if !cok && !nok {
					t.Errorf("%s: not found in either settings.rs", s.Key)
					continue
				}
				if cs.page != "" && cs.page != "Picture" || ns.page != "" && ns.page != "Picture" {
					t.Errorf("%s: source page classic=%q native=%q, want Picture", s.Key, cs.page, ns.page)
				}
				var want []string
				switch {
				case cok && nok && sameStrings(cs.choices, ns.choices):
					want = cs.choices
				case cok && nok:
					want = unionStrings(cs.choices, ns.choices)
				case cok:
					want = cs.choices
				default:
					want = ns.choices
				}
				if cok && nok && !sameStrings(cs.choices, ns.choices) {
					if !sameSet(got, want) {
						t.Errorf("%s: choices = %v, want union of Classic %v and Native %v", s.Key, got, cs.choices, ns.choices)
					}
					t.Logf("%s: Classic/Native diverge; schema holds their union (Classic=%v Native=%v)", s.Key, cs.choices, ns.choices)
				} else if !sameStrings(got, want) {
					t.Errorf("%s: choices = %v, want %v", s.Key, got, want)
				}
				if s.Default != "default" {
					t.Errorf("%s: default = %q, want %q (Darner accepts `default` to mean the title's own)", s.Key, s.Default, "default")
				}
			case "untested":
				cs, cok := classicSettings[s.Key]
				ns, nok := nativeSettings[s.Key]
				if !cok || !nok {
					t.Errorf("%s: missing from settings.rs (classic=%v native=%v)", s.Key, cok, nok)
					continue
				}
				if cs.page != "Untested" || ns.page != "Untested" {
					t.Errorf("%s: source pages classic=%q native=%q, want Untested", s.Key, cs.page, ns.page)
				}
				if !sameStrings(cs.choices, ns.choices) {
					t.Errorf("%s: Classic/Native untested choices disagree: %v vs %v", s.Key, cs.choices, ns.choices)
				}
				if !sameStrings(got, cs.choices) {
					t.Errorf("%s: choices = %v, want %v", s.Key, got, cs.choices)
				}
				if s.Default != "default" {
					t.Errorf("%s: default = %q, want default", s.Key, s.Default)
				}
			case "layer":
				// LAYER_KEYS = ["pipeline_cache_dir", "keep_graphics_pipelines"];
				// file.rs documents pipeline_cache_dir as default|path (text) and
				// keep_graphics_pipelines as default (off)|off|on.
				switch s.Key {
				case "pipeline_cache_dir":
					if s.Kind != KindText || len(s.Choices) != 0 || s.Default != "default" {
						t.Errorf("%s: kind=%v choices=%v default=%q, want text/no choices/default", s.Key, s.Kind, got, s.Default)
					}
				case "keep_graphics_pipelines":
					want := []string{"default", "off", "on"}
					if !sameStrings(got, want) || s.Default != "default" {
						t.Errorf("%s: choices=%v default=%q, want %v/default", s.Key, got, s.Default, want)
					}
				default:
					t.Errorf("%s: unknown [layer] schema key", s.Key)
				}
			default:
				t.Errorf("%s: unexpected settings.ini section %q", s.Key, s.Section)
			}
		case KindMenuStyle:
			if s.Key == "console" {
				want := manualChoices["console"]
				if !sameStrings(got, want) {
					t.Errorf("%s: choices = %v, want %v (menu.rs series-s/series-x)", s.Key, got, want)
				}
			} else if st, ok := starts[s.Key]; ok {
				if st.store != "Menu" {
					t.Errorf("%s: extra.rs store = %q, want Menu", s.Key, st.store)
				}
				if !sameStrings(got, st.choices) {
					t.Errorf("%s: choices = %v, want extra.rs %v", s.Key, got, st.choices)
				}
				if len(st.choices) > 0 {
					wantDefault := st.choices[0]
					if ov, ok := defaultOverrides[s.Key]; ok {
						wantDefault = ov
					}
					if s.Default != wantDefault {
						t.Errorf("%s: default = %q, want %q", s.Key, s.Default, wantDefault)
					}
				}
			} else {
				t.Errorf("%s: menu_style key not found in extra.rs STARTS", s.Key)
			}
		case KindControls:
			if st, ok := starts[s.Key]; ok {
				if st.store != "Controls" {
					t.Errorf("%s: extra.rs store = %q, want Controls", s.Key, st.store)
				}
				if !sameStrings(got, st.choices) {
					t.Errorf("%s: choices = %v, want extra.rs %v", s.Key, got, st.choices)
				}
				if len(st.choices) > 0 && s.Default != st.choices[0] {
					t.Errorf("%s: default = %q, want %q", s.Key, s.Default, st.choices[0])
				}
			} else if want, ok := manualChoices[s.Key]; ok {
				if !sameStrings(got, want) {
					t.Errorf("%s: choices = %v, want %v (manual source check)", s.Key, got, want)
				}
				if s.Key == "profile" && s.Default != "darner" {
					t.Errorf("%s: default = %q, want darner", s.Key, s.Default)
				}
				if s.Key == "enabled" && s.Default != "0" {
					t.Errorf("%s: default = %q, want 0", s.Key, s.Default)
				}
			} else {
				t.Errorf("%s: controls key not found in extra.rs STARTS or manual table", s.Key)
			}
		case KindDLSS5:
			want, ok := dlss5Expected[s.Key]
			if !ok {
				t.Errorf("%s: unknown dlss5 schema key", s.Key)
				continue
			}
			if !sameStrings(got, want) {
				t.Errorf("%s: choices = %v, want neural.rs generated %v", s.Key, got, want)
			}
			if wantDefault := dlss5Defaults[s.Key]; s.Default != wantDefault {
				t.Errorf("%s: default = %q, want neural DEFAULTS %q", s.Key, s.Default, wantDefault)
			}
		default:
			t.Errorf("%s: unexpected file kind %v", s.Key, s.File)
		}
		if s.FileLabel != s.SettingFileLabel() {
			t.Errorf("%s: FileLabel=%q, SettingFileLabel()=%q", s.Key, s.FileLabel, s.SettingFileLabel())
		}
	}
	if audited != len(Schema) || len(Schema) != 134 {
		t.Errorf("audited %d of %d schema items (want 134)", audited, len(Schema))
	}
	// Every extra.rs menu/controls row the schema claims must exist; make sure
	// the parser resolved its choices rather than silently yielding nil.
	for _, s := range Schema {
		if s.File == KindMenuStyle || s.File == KindControls {
			if len(s.Choices) == 0 {
				t.Errorf("%s has no choices", s.Key)
			}
		}
	}
}

func TestSchemaChoicesRegression(t *testing.T) {
	if len(Schema) != 134 {
		t.Fatalf("schema total = %d, want 134", len(Schema))
	}
	raws := func(key string) []string {
		t.Helper()
		s, ok := SchemaSetting(key)
		if !ok {
			t.Fatalf("missing schema key %q", key)
		}
		return settingRaws(s)
	}
	assertRaws := func(key string, want ...string) {
		t.Helper()
		if got := raws(key); !reflect.DeepEqual(got, want) {
			t.Errorf("%s choices = %v, want %v", key, got, want)
		}
	}
	assertDefault := func(key, want string) {
		t.Helper()
		s, ok := SchemaSetting(key)
		if !ok {
			t.Fatalf("missing schema key %q", key)
		}
		if s.Default != want {
			t.Errorf("%s default = %q, want %q", key, s.Default, want)
		}
	}

	// Density: Darner's DENSITY_SCALE, not a 5% grid.
	assertRaws("crowd_density", "0%", "10%", "25%", "40%", "50%", "65%", "75%", "85%", "100%", "125%", "150%")
	assertRaws("traffic_density", "0%", "10%", "25%", "40%", "50%", "65%", "75%", "85%", "100%", "125%", "150%")
	assertDefault("crowd_density", "default")
	assertDefault("traffic_density", "default")

	// Resolution/frame rate: Native settings.rs (superset of Classic).
	assertRaws("resolution",
		"5120x1440", "3840x2400", "3840x2160", "3840x1600", "3440x1440",
		"2560x1600", "2560x1440", "1920x1200", "1920x1080", "1680x1050",
		"1664x936", "1280x800", "1280x720")
	assertRaws("frame_rate",
		"20", "30", "40", "60", "116", "120", "138", "144", "158", "165", "224", "240", "unlimited")

	// Upscaler/frame generator: union of Classic and Native tokens.
	assertRaws("upscaler", "off", "dlss", "fsr", "dittosr", "xess")
	assertRaws("frame_generator", "dlss", "fsr", "mvfg", "ditto", "xess")
	assertRaws("upscaler_mode", "native", "ultra quality", "quality", "balanced", "performance", "ultra performance")
	assertRaws("frame_generation", "off", "2x", "3x", "4x", "5x", "6x")
	assertRaws("reflex", "off", "on", "boost")

	// Step-generated numeric lists.
	assertRaws("upscaler_sharpening", "off", "0.1", "0.2", "0.3", "0.4", "0.5", "0.6", "0.7", "0.8", "0.9", "1")
	gamma := make([]string, 0, 31)
	for i := 0; i <= 30; i++ {
		gamma = append(gamma, strconv.Itoa(i))
	}
	assertRaws("gamma", gamma...)
	pct := make([]string, 0, 21)
	for i := 0; i <= 20; i++ {
		pct = append(pct, strconv.Itoa(i*5)+"%")
	}
	assertRaws("dlss5.intensity", pct...)
	assertRaws("dlss5.tone", pct...)
	assertRaws("dlss5.structure", pct...)
	assertRaws("dlss5.skin", append([]string{"Auto"}, pct...)...)
	assertRaws("dlss5.enabled", "Off", "On")
	assertRaws("dlss5.preset", "0", "1", "2", "3")
	assertRaws("dlss5.style", "0", "1", "2", "3")
	assertDefault("dlss5.enabled", "Off")
	assertDefault("dlss5.preset", "0")
	assertDefault("dlss5.style", "1")
	assertDefault("dlss5.intensity", "100%")
	assertDefault("dlss5.skin", "Auto")

	// Switch formats: settings.ini uses off/on, menu_style/controls use 0/1.
	assertRaws("motion_blur", "off", "on")
	assertRaws("frame_warp", "off", "on")
	assertRaws("nvapi_cvv", "off", "on")
	assertRaws("async_compute_enabled", "off", "on")
	assertRaws("ray_reconstruction", "0", "1")
	assertRaws("mfg_unlocker", "0", "1")
	assertRaws("hdr", "0", "1")
	assertRaws("rebar", "1", "0")
	assertRaws("rrb", "0", "1")
	assertDefault("rrb", "0")
	assertDefault("rebar", "1")
	assertRaws("supersampling", "0", "1.25", "1.5", "2")
	assertRaws("keep_graphics_pipelines", "default", "off", "on")
	if s, _ := SchemaSetting("pipeline_cache_dir"); s.Kind != KindText || len(s.Choices) != 0 {
		t.Errorf("pipeline_cache_dir kind=%v choices=%v, want text without choices", s.Kind, settingRaws(s))
	}

	// Menu/controls enums and defaults.
	assertRaws("engine", "native", "classic")
	assertDefault("engine", "native")
	assertRaws("console", "series-s", "series-x")
	assertDefault("console", "series-x")
	assertRaws("display_mode", "windowed", "borderless")
	assertDefault("display_mode", "borderless") // documented launcher override; Darner row default is windowed
	assertRaws("fg_backend", "auto", "darner", "streamline")
	assertRaws("dlss_preset", "default", "k", "j", "m", "l")
	assertRaws("rr_preset", "", "d", "e")
	assertRaws("ray_tracing", "hardware", "software", "off")
	assertRaws("profile", "darner", "classic", "modern", "custom")
	assertDefault("profile", "darner")
	assertRaws("enabled", "0", "1")
	assertDefault("enabled", "0")
	assertRaws("sensitivity", "1", "0.25", "0.5", "0.75", "1.25", "1.5", "2", "3")
	assertDefault("sensitivity", "1")
	assertRaws("invert_y", "0", "1")
	assertRaws("wheel_invert", "0", "1")

	// Expert settings samples (all 81 are checked by the source audit test).
	assertRaws("desired_fps", "30", "40", "60")
	assertRaws("reflection_quality", "low", "medium", "high", "ultra")
	assertRaws("texture_level_bias", "-2", "-1", "-0.5", "0", "0.5", "1")
	assertRaws("water_reflection_res_x", "256", "512", "1024", "2048")
	assertRaws("vehicle_hd_count", "0", "1", "2", "3", "4", "6", "8")
}
