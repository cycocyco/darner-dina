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
// menu_style.ini and controls.ini come from the native F1 table
// native/crates/darner-pc/src/panels/f1/extra.rs (STARTS, 180 rows);
// dlss5.ini's choices are generated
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
	when    string
	env     string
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
var rustWhenRe = regexp.MustCompile(`When::(Now|Reset|Start)`)
var rustEnvSomeRe = regexp.MustCompile(`Some\("([^"]+)"\)`)

func rustWhenOf(expr string) string {
	if m := rustWhenRe.FindStringSubmatch(expr); len(m) == 2 {
		return m[1]
	}
	return ""
}

func rustEnvOf(expr string) string {
	if m := rustEnvSomeRe.FindStringSubmatch(expr); len(m) == 2 {
		return m[1]
	}
	return ""
}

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
	if strings.HasPrefix(expr, "&swipes(") || strings.HasPrefix(expr, "swipes(") {
		// native extra.rs swipes(default): default first, then SWIPES order.
		def := ""
		if m := regexp.MustCompile(`"([^"]+)"`).FindStringSubmatch(expr); len(m) == 2 {
			def = m[1]
		}
		all := resolveRustExpr(consts["SWIPES"], consts, true, seen)
		out := []string{}
		for _, v := range all {
			if v == def {
				out = append([]string{v}, out...)
			} else {
				out = append(out, v)
			}
		}
		return out
	}
	if strings.HasPrefix(expr, "degrees![") {
		nums := regexp.MustCompile(`-?\d+(?:\.\d+)?`).FindAllString(expr, -1)
		if strings.Contains(expr, "game;") || strings.Contains(expr, "game]") {
			return append([]string{"game"}, nums...)
		}
		return nums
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
		whenExpr, _ := rustFieldExpr(body, "when")
		envExpr, _ := rustFieldExpr(body, "env")
		out[key] = rustSettingDef{
			choices: resolveRustExpr(expr, consts, false, nil),
			page:    page,
			expr:    expr,
			when:    rustWhenOf(whenExpr),
			env:     rustEnvOf(envExpr),
		}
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
		if len(parts) < 7 {
			continue
		}
		first := strings.TrimSpace(parts[0])
		if !strings.HasPrefix(first, `"`) {
			continue // the const fn untested(...) definition, not a SETTINGS entry
		}
		key := strings.Trim(first, `"`)
		expr := strings.TrimSpace(parts[5])
		out[key] = rustSettingDef{
			choices: resolveRustExpr(expr, consts, false, nil),
			page:    "Untested",
			expr:    expr,
			when:    rustWhenOf(parts[6]),
		}
	}
	// ours("key", "label", "about", Ours::..., choices_expr, When::..., Some("ENV")|None)
	ore := regexp.MustCompile(`\bours\s*\(`)
	for _, loc := range ore.FindAllStringIndex(src, -1) {
		start := loc[1]
		end := rustTopLevelEnd(src[start:], ")")
		if end == len(src)-start {
			continue
		}
		body := src[start : start+end]
		parts := splitRustTopLevel(body, ',')
		if len(parts) < 7 {
			continue
		}
		first := strings.TrimSpace(parts[0])
		if !strings.HasPrefix(first, `"`) {
			continue // the const fn ours(...) definition, not a SETTINGS entry
		}
		key := strings.Trim(first, `"`)
		expr := strings.TrimSpace(parts[4])
		out[key] = rustSettingDef{
			choices: resolveRustExpr(expr, consts, false, nil),
			page:    "Picture",
			expr:    expr,
			when:    rustWhenOf(parts[5]),
			env:     rustEnvOf(parts[6]),
		}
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

// nativeAddedSettings are the native settings.rs SETTINGS keys added to the
// schema in this round: the 33 Page::Picture keys missing from the 134-item
// audit plus the 15 Target::Ours keys the completeness check found (the 16th,
// supersampling, was already in the schema on the menu_style side).
var nativeAddedSettings = []string{
	"upscaler_sharpener", "fsr4_int8", "rr_raw",
	"neural_rendering", "neural_rendering_scale",
	"light_estimate", "neutral_probe", "reflection_estimate", "fog_cap",
	"mirror_light", "shadow_lift", "water_light", "distant_rt_shadows",
	"leave_out", "hw_rt_host", "hw_rt_positions", "hw_rt_compact",
	"hud_placement", "hud_scale", "depth_of_field", "first_person",
	"first_person_fov", "vignette", "aim_vignette", "dark_edges",
	"heat_haze", "darkening_strength", "screen_overlay", "lens_flare",
	"weather", "mip_bias", "panel_scale", "panel_side",
	"adapter", "aspect_ratio", "stretch", "pause_bars", "cutscene_bars",
	"pace", "skip_intro", "skip_start", "dark_title", "keep_awake",
	"pause_idle", "record_side", "screenshot_folder", "dsp_gain",
	"preload_workers",
	// v2026.12.25.01 additions:
	"color_temperature", "sharper_textures", "stay_under_screen",
	// v2026.12.27.01 additions:
	"monitor",
	// v2026.12.28.01 additions:
	"first_person_prompt", "probe_light", "steady_light",
}

func nativeAddedSet() map[string]bool {
	out := make(map[string]bool, len(nativeAddedSettings))
	for _, k := range nativeAddedSettings {
		out[k] = true
	}
	return out
}

func effectFromRustWhen(when string) EffectTiming {
	switch when {
	case "Now":
		return EffectNow
	case "Reset":
		return EffectReset
	case "Start":
		return EffectStart
	}
	return ""
}

func TestSchemaAuditAgainstDarnerSource(t *testing.T) {
	root := darnerSourceDir(t)
	classicSettings := parseRustSettings(filepath.Join(root, "crates", "darner-game", "src", "settings.rs"))
	nativeSettings := parseRustSettings(filepath.Join(root, "native", "crates", "darner-game", "src", "settings.rs"))
	starts := parseRustStarts(
		filepath.Join(root, "native", "crates", "darner-pc", "src", "panels", "f1", "extra.rs"),
		filepath.Join(root, "native", "crates", "darner-pc", "src", "panels", "f1", "lighting.rs"),
	)
	if len(classicSettings) == 0 || len(nativeSettings) == 0 || len(starts) == 0 {
		t.Fatalf("failed to parse Darner source under %s: classic=%d native=%d starts=%d", root, len(classicSettings), len(nativeSettings), len(starts))
	}

	// dlss5 choices are generated by neural.rs choices(k) rather than listed
	// literally: preset/style source generates 0..3 but only 0..2 are valid
	// models (no D; a legacy 3 in ini shows as custom and is retained), enabled/mask/ui Off/On, intensity/tone/
	// structure 0%..100% in 5% steps, skin Auto plus the same percentages.
	pct := make([]string, 0, 21)
	for i := 0; i <= 20; i++ {
		pct = append(pct, strconv.Itoa(i*5)+"%")
	}
	skin := append([]string{"Auto"}, pct...)
	dlss5Expected := map[string][]string{
		"dlss5.enabled":   {"Off", "On"},
		"dlss5.preset":    {"0", "1", "2"},
		"dlss5.style":     {"0", "1", "2"},
		"dlss5.intensity": pct,
		"dlss5.tone":      pct,
		"dlss5.structure": pct,
		"dlss5.skin":      skin,
		"dlss5.mask":      {"Off", "On"},
		"dlss5.ui":        {"Off", "On"},
		// Native neural.rs adds passes (1-10) and color (percent).
		"dlss5.passes": {"1", "2", "3", "4", "5", "6", "7", "8", "9", "10"},
		"dlss5.color":  pct,
		// v2026.12.27.01 adds the "lights" row (NR Keep Lights).
		"dlss5.lights": {"Off", "On"},
	}
	dlss5Defaults := map[string]string{
		"dlss5.enabled": "Off", "dlss5.preset": "0", "dlss5.style": "1",
		"dlss5.intensity": "100%", "dlss5.tone": "100%", "dlss5.structure": "100%",
		"dlss5.skin": "Auto", "dlss5.mask": "Off", "dlss5.ui": "Off", "dlss5.passes": "1", "dlss5.color": "100%",
		"dlss5.lights": "Off",
	}
	// Controls profile/enabled are not in extra.rs: profile is mouse.rs
	// Profile::ALL (darner, classic, modern, custom; default darner when the
	// key is absent) and enabled is a 0/1 switch defaulting to off (mouse.rs
	// initialises `enabled = false`).
	manualChoices := map[string][]string{
		"console": {"series-s", "series-x"},
		// language lives in menu_style.ini (native panels/f1/mod.rs reads and
		// writes it there; absent = auto), not in extra.rs STARTS.
		"language": {"en", "de", "fr", "pl", "tr", "zh-CN", "zh-TW", "es", "pt-BR", "ru", "it", "cs"},
		"profile":  {"darner", "classic", "modern", "custom"},
		"enabled":  {"0", "1"},
		// controls.ini keys outside STARTS (share.rs ControlsImport /
		// controls_ini.rs takeover): keyboard_driving is a 0/1 switch,
		// walk_scale a 0.05..1 ratio; screenshot is a CONTROLS bind row
		// (core.ControlBindKeys) and mouse_sensitivity an alias of
		// sensitivity, so neither is a separate schema item.
		"keyboard_driving": {"0", "1"},
		"walk_scale":       {"1", "0.75", "0.5", "0.25", "0.1"},
		"layer":            nil, // layer handled below
		// v2026.12.30.01 text keys outside STARTS: screenshot_name lives in
		// menu_style.ini (look.rs SHOT_NAME); show_* are controls.ini own
		// keys (controls_ini.rs OwnKey). Free text, no choices.
		"screenshot_name": nil,
		"show_menu":       nil,
		"show_limits":     nil,
		"show_stats":      nil,
		"show_fps":        nil,
		"show_panels":     nil,
	}
	defaultOverrides := map[string]string{
		"console": "series-x", // Darner picks Series S on <=8 GB cards, else Series X; schema uses the common Series X default.
	}

	seen := map[string]bool{}
	added := nativeAddedSet()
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
				if s.Key == "upscaler" {
					// DittoSR 已随 Classic 移除（v2026.12.25.01），只保留 Native 选项。
					want = []string{"off", "dlss", "fsr", "xess"} // XeSS 超分 v2026.12.30.01 加回
					if !sameSet(got, want) {
						t.Errorf("%s: choices = %v, want %v", s.Key, got, want)
					}
				} else if s.Key == "frame_generator" {
					// XeSS frame generation implemented in v2026.12.26.01.
					want = []string{"dlss", "fsr", "xess"} // mvfg/ditto 已移除，xess 未实现
					if !sameSet(got, want) {
						t.Errorf("%s: choices = %v, want %v", s.Key, got, want)
					}
				} else if cok && nok && !sameStrings(cs.choices, ns.choices) {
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
				if added[s.Key] {
					if s.FileLabel != SettingsFileName || s.Section != "picture" {
						t.Errorf("%s: file label=%q section=%q, want %s [picture]", s.Key, s.FileLabel, s.Section, SettingsFileName)
					}
					if s.Label == "" {
						t.Errorf("%s: empty label", s.Key)
					}
					if wantEffect := effectFromRustWhen(ns.when); s.Effect != wantEffect {
						t.Errorf("%s: effect = %v, want %v from native When::%s", s.Key, s.Effect, wantEffect, ns.when)
					}
					if ns.env == "" {
						if len(s.EnvVars) != 0 {
							t.Errorf("%s: env vars = %v, want none (native env: None)", s.Key, s.EnvVars)
						}
					} else if !sameStrings(s.EnvVars, []string{ns.env}) {
						t.Errorf("%s: env vars = %v, want [%s]", s.Key, s.EnvVars, ns.env)
					}
				}
			case "untested":
				cs, cok := classicSettings[s.Key]
				ns, nok := nativeSettings[s.Key]
				if !nok {
					t.Errorf("%s: missing from native settings.rs (classic=%v)", s.Key, cok)
					continue
				}
				if ns.page != "Untested" || (cok && cs.page != "Untested") {
					t.Errorf("%s: source pages classic=%q native=%q, want Untested", s.Key, cs.page, ns.page)
				}
				if cok && !sameStrings(cs.choices, ns.choices) {
					t.Errorf("%s: Classic/Native untested choices disagree: %v vs %v", s.Key, cs.choices, ns.choices)
				}
				if !sameStrings(got, ns.choices) {
					t.Errorf("%s: choices = %v, want %v", s.Key, got, ns.choices)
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
			if s.Key == "console" || s.Key == "language" || s.Key == "screenshot_name" {
				want := manualChoices[s.Key]
				if len(want) > 0 && !sameStrings(got, want) {
					t.Errorf("%s: choices = %v, want %v (manual source check)", s.Key, got, want)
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
				// v2026.12.30.01 feedback strengths default mid-scale
				// (vibration.rs STRENGTH_DEFAULTS), not at the first choice.
				wantDefault := ""
				if len(st.choices) > 0 {
					wantDefault = st.choices[0]
				}
				if ov, ok := map[string]string{
					"vibration_gunfire_strength": "50", "vibration_gunfire_duration": "50",
					"vibration_aim_strength": "0", "vibration_vehicle_strength": "50",
					"vibration_driving_strength": "0",
				}[s.Key]; ok {
					wantDefault = ov
				}
				if wantDefault != "" && s.Default != wantDefault {
					t.Errorf("%s: default = %q, want %q", s.Key, s.Default, wantDefault)
				}
			} else if want, ok := manualChoices[s.Key]; ok {
				if len(want) > 0 && !sameStrings(got, want) {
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
	if audited != len(Schema) || len(Schema) != 336 {
		t.Errorf("audited %d of %d schema items (want 336)", audited, len(Schema))
	}
	// Every extra.rs menu/controls row the schema claims must exist; make sure
	// the parser resolved its choices rather than silently yielding nil.
	for _, s := range Schema {
		if s.File == KindMenuStyle || s.File == KindControls {
			if len(s.Choices) == 0 && s.Kind != KindText {
				t.Errorf("%s has no choices", s.Key)
			}
		}
	}
}

// nativeSettingsExcluded records any native settings.rs SETTINGS key that is
// deliberately kept out of the schema, with the reason. It is empty today:
// every key in native SETTINGS is externally writable (settings.ini [picture]
// or [untested]) and is covered by the schema.
var nativeSettingsExcluded = map[string]string{}

// TestNativeSettingsSchemaCompleteness guards against a key in the native
// engine's SETTINGS table being silently left out of the schema: every
// Setting{}, untested(...) and ours(...) key must be in Schema or registered
// in nativeSettingsExcluded with a reason.
func TestNativeSettingsSchemaCompleteness(t *testing.T) {
	root := darnerSourceDir(t)
	nativeSettings := parseRustSettings(filepath.Join(root, "native", "crates", "darner-game", "src", "settings.rs"))
	if len(nativeSettings) == 0 {
		t.Fatal("failed to parse native settings.rs SETTINGS")
	}
	// Guard against the parser silently missing one of the three SETTINGS
	// entry forms (Setting{}, untested(...), ours(...)).
	for _, key := range []string{"rr_raw", "desired_fps", "adapter", "monitor", "first_person_prompt", "probe_light", "steady_light", "supersampling"} {
		if _, ok := nativeSettings[key]; !ok {
			t.Errorf("parser missed native SETTINGS key %q", key)
		}
	}
	if len(nativeSettings) != 171 {
		t.Errorf("native SETTINGS keys = %d, want 171 (71 Setting + 82 untested + 18 ours); parser or source changed", len(nativeSettings))
	}
	schemaKeys := map[string]bool{}
	for _, s := range Schema {
		schemaKeys[s.Key] = true
	}
	keys := make([]string, 0, len(nativeSettings))
	for k := range nativeSettings {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if reason, excluded := nativeSettingsExcluded[key]; excluded {
			if strings.TrimSpace(reason) == "" {
				t.Errorf("native SETTINGS key %q is excluded without a reason", key)
			}
			if schemaKeys[key] {
				t.Errorf("native SETTINGS key %q is both in schema and excluded", key)
			}
			continue
		}
		if !schemaKeys[key] {
			t.Errorf("native SETTINGS key %q is missing from schema; add it to schema_data.go or register an explicit exclusion reason in nativeSettingsExcluded", key)
		}
	}
	for key, reason := range nativeSettingsExcluded {
		if _, ok := nativeSettings[key]; !ok {
			t.Errorf("stale exclusion %q: not a key of native SETTINGS", key)
		}
		if strings.TrimSpace(reason) == "" {
			t.Errorf("exclusion %q has an empty reason", key)
		}
	}
}

// startsExcluded records every native extra.rs STARTS
// key deliberately kept out of the schema, with the reason. These are the rows
// that are action/state rows, aliases of a native settings.ini key already in
// the schema, absent from this build, or low-level/internal tuning/debug
// switches rather than user configuration. Every other STARTS key must be in
// Schema (or be added here with a reason).
var startsExcluded = map[string]string{
	"panel_shown":         "F1/F9 的当前运行状态而非落盘值；持久值由 perf_overlay 控制，写入 menu_style.ini 不读回。",
	"sharpener":           "Native F1 通过 ours::NAMES 把 sharpener 映射到 settings.ini 的 upscaler_sharpener（schema 已接入该键）；同一设置不重复建项。",
	"screen_gradient":     "Native F1 通过 ours::NAMES 把 screen_gradient 映射到 settings.ini 的 dark_edges（schema 已接入该键）；同一设置不重复建项。",
	"inplace_view":        "extra.rs NOT_IN_BUILD：本版不包含原位页池堆功能，F1 置灰，写入不生效。",
	"soft_views":          "extra.rs NOT_IN_BUILD：本版软视图始终生效，写入不生效。",
	"texture_pass_budget": "extra.rs NOT_IN_BUILD：本版纹理即时填充、没有每帧遍历，写入不生效。",
	"repainted_textures":  "lighting.rs NOT_HERE：本版不按帧重查重绘纹理，写入不生效。",
	"relay":               "advanced.rs WAITING：Darner 自带渲染器的提交中继通路，本版不包含，F1 置灰，属内部底层调参。",
	"card_steps":          "advanced.rs WAITING：Darner 自带渲染器的显卡步骤通路，本版不包含，属 card_* 底层调参。",
	"placed_fills":        "advanced.rs WAITING：Darner 自带渲染器的放置复制常量通路，本版不包含，属内部底层调参。",
	"narrow_barriers":     "advanced.rs WAITING：Darner 自带渲染器的窄 GPU 屏障调参，本版不包含，属内部底层调参。",
	"indirect_batch":      "advanced.rs WAITING：Darner 自带渲染器的间接批处理调参，本版不包含，属内部底层调参。",
	"port_constants":      "advanced.rs WAITING：Darner 渲染器移植的常量堆就地使用开关，本版不包含，属内部底层调参。",
	"thin":                "advanced.rs WAITING：Darner 精简列表/提交队列的底层开关，本版不包含，属内部底层调参。",
	"join_parts":          "advanced.rs WAITING：Darner 提交队列的分块合并调参，本版不包含，属内部底层调参。",
	"async_submit":        "advanced.rs WAITING：Darner 提交队列的异步提交开关，本版不包含，属内部底层调参。",
	"bake_flush_narrow":   "advanced.rs WAITING：Darner 纹理提前上传的窄烘焙等待调参，本版不包含，属 bake_* 底层调参。",
	"card_buffers_min_kb": "底层显存缓冲区拷贝/比较阈值调参（本版默认 1024），属 card_* 底层调参，不适合暴露给普通用户。",
	"recording_threads":   "底层渲染录制线程数覆盖（默认自动取编译上限），属内部性能调参。",
	"early_depth":         "调试/测试开关（说明写明关闭仅用于测试），底层着色器提前深度测试，非用户配置。",
	"skip_title_asserts":  "试验性且危险的调试开关：跳过游戏自身检查继续运行，可能掩盖崩溃或破坏游戏状态。",
}

// TestStartsSchemaCompleteness guards against a key in native extra.rs
// STARTS (the menu_style.ini / controls.ini start table, 201 rows:
// 181 Menu + 20 Controls)
// being silently left out of the schema: every row must be in Schema or
// registered in startsExcluded with a reason.
//
// Same-name different-file rows: Darner's Native F1 writes settings.ini for
// every row that is also a native settings.rs setting (ours::is / has_row),
// while Classic reads them from menu_style.ini. The schema keeps one entry per
// key and uses the native settings.ini form when the key is a native setting
// (e.g. panel_scale, rr_raw), so a STARTS row connected as settings.ini is
// accepted here only when that key exists in native settings.rs.
func TestStartsSchemaCompleteness(t *testing.T) {
	root := darnerSourceDir(t)
	starts := parseRustStarts(
		filepath.Join(root, "native", "crates", "darner-pc", "src", "panels", "f1", "extra.rs"),
		filepath.Join(root, "native", "crates", "darner-pc", "src", "panels", "f1", "lighting.rs"),
	)
	if len(starts) == 0 {
		t.Fatal("failed to parse native extra.rs STARTS")
	}
	if len(starts) != 210 {
		t.Fatalf("native STARTS keys = %d, want 210", len(starts))
	}
	stores := map[string]int{}
	for _, st := range starts {
		stores[st.store]++
	}
	if stores["Menu"] != 185 || stores["Controls"] != 25 {
		t.Errorf("STARTS stores = Menu %d / Controls %d, want 185 / 25", stores["Menu"], stores["Controls"])
	}
	for _, key := range []string{"dlc_owned", "controls", "lmb_melee", "stats_fps", "picture_preset", "hdr_max_nits", "gas_rise", "ds_speed_limiter", "host_cache", "view_key", "building_notice", "monitor", "vibration_gunfire", "ds_gyro", "fast_sim", "probe_light", "mod_keys", "f10_key", "quiet_behind", "steady_light"} {
		if _, ok := starts[key]; !ok {
			t.Errorf("parser missed STARTS key %q", key)
		}
	}
	nativeSettings := parseRustSettings(filepath.Join(root, "native", "crates", "darner-game", "src", "settings.rs"))
	schemaKeys := map[string]bool{}
	for _, s := range Schema {
		schemaKeys[s.Key] = true
	}
	keys := make([]string, 0, len(starts))
	for key := range starts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if reason, excluded := startsExcluded[key]; excluded {
			if strings.TrimSpace(reason) == "" {
				t.Errorf("STARTS key %q is excluded without a reason", key)
			}
			if schemaKeys[key] {
				t.Errorf("STARTS key %q is both in schema and excluded", key)
			}
			continue
		}
		if !schemaKeys[key] {
			t.Errorf("STARTS key %q is missing from schema; add it to schema_data.go or register an explicit exclusion reason in startsExcluded", key)
		}
	}
	for key, reason := range startsExcluded {
		if _, ok := starts[key]; !ok {
			t.Errorf("stale exclusion %q: not a key of extra.rs STARTS", key)
		}
		if strings.TrimSpace(reason) == "" {
			t.Errorf("exclusion %q has an empty reason", key)
		}
	}
	// A STARTS row's schema item must live in the file its store names, except
	// for same-name native settings where the launcher writes settings.ini.
	for _, s := range Schema {
		st, ok := starts[s.Key]
		if !ok {
			continue
		}
		if s.Label == "" || s.About == "" || s.Group == "" || len(s.Pages) == 0 {
			t.Errorf("STARTS schema key %q is incomplete: label=%q about=%q group=%q pages=%v", s.Key, s.Label, s.About, s.Group, s.Pages)
		}
		switch st.store {
		case "Menu":
			switch s.File {
			case KindMenuStyle:
				// menu_style.ini row.
			case KindSettings:
				if _, ok := nativeSettings[s.Key]; !ok {
					t.Errorf("%s: STARTS store=Menu but schema file is settings.ini and key is not a native settings.rs setting", s.Key)
				}
			default:
				t.Errorf("%s: STARTS store=Menu but schema file is %v", s.Key, s.File)
			}
		case "Controls":
			if s.File != KindControls {
				t.Errorf("%s: STARTS store=Controls but schema file is %v", s.Key, s.File)
			}
		default:
			t.Errorf("%s: unknown STARTS store %q", s.Key, st.store)
		}
	}
	// dlc_owned (owned console add-ons) was the reported gap: OFF_ON, default
	// off, DARNER_DLC_OWNED, and it must be on a page with a readable group.
	if s, ok := SchemaSetting("dlc_owned"); !ok {
		t.Error("dlc_owned missing from schema")
	} else {
		if !sameStrings(settingRaws(s), []string{"0", "1"}) || s.Default != "0" {
			t.Errorf("dlc_owned choices=%v default=%q, want [0 1]/0", settingRaws(s), s.Default)
		}
		if !sameStrings(s.EnvVars, []string{"DARNER_DLC_OWNED"}) || s.File != KindMenuStyle {
			t.Errorf("dlc_owned env=%v file=%v, want [DARNER_DLC_OWNED]/menu_style.ini", s.EnvVars, s.File)
		}
		if s.Label != "已拥有的主机追加内容" || s.Group != "general" || !s.OnPage(PageAdvanced) {
			t.Errorf("dlc_owned label=%q group=%q pages=%v, want 已拥有的主机追加内容/general/advanced", s.Label, s.Group, s.Pages)
		}
	}
}

func TestSchemaChoicesRegression(t *testing.T) {
	if len(Schema) != 336 {
		t.Fatalf("schema total = %d, want 336", len(Schema))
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
		"5120x2160", "5120x1440", "3840x2400", "3840x2160", "3840x1600", "3840x1200",
		"3840x1080", "3440x1440", "2560x1600", "2560x1440", "2560x1080", "1920x1200",
		"1920x1080", "1680x1050", "1664x936", "1280x800", "1280x720")
	assertRaws("frame_rate",
		"20", "30", "40", "60", "116", "120", "138", "144", "158", "165", "224", "240", "unlimited")

	// Upscaler/frame generator: union of Classic and Native tokens.
	assertRaws("upscaler", "off", "dlss", "fsr", "xess")
	assertRaws("frame_generator", "dlss", "fsr", "xess") // mvfg/ditto 已移除；xess v2026.12.26.01 已实现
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
	assertRaws("dlss5.preset", "0", "1", "2")
	assertRaws("dlss5.style", "0", "1", "2")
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
	assertRaws("ray_reconstruction", "off", "on")
	assertRaws("mfg_unlocker", "0", "1")
	assertRaws("hdr", "off", "on")
	assertRaws("rebar", "1", "0")
	assertRaws("rrb", "0", "1")
	assertDefault("rrb", "0")
	assertDefault("rebar", "1")
	assertRaws("supersampling", "off", "1.25", "1.5", "2")
	if s, _ := SchemaSetting("pipeline_cache_dir"); s.Kind != KindText || len(s.Choices) != 0 {
		t.Errorf("pipeline_cache_dir kind=%v choices=%v, want text without choices", s.Kind, settingRaws(s))
	}

	// Menu/controls enums and defaults.
	if _, ok := SchemaSetting("engine"); ok {
		t.Error("engine must be gone: Classic removed in Darner v2026.12.25.01")
	}
	assertRaws("console", "series-s", "series-x")
	assertDefault("console", "series-x")
	assertRaws("display_mode", "borderless", "windowed")
	assertDefault("display_mode", "default")
	assertRaws("fg_backend", "auto", "darner", "streamline")
	assertRaws("dlss_preset", "k", "j", "m", "l")
	assertRaws("rr_preset", "d", "e")
	assertRaws("ray_tracing", "hardware", "software", "off")
	assertRaws("profile", "darner", "classic", "modern", "custom")
	assertDefault("profile", "darner")
	assertRaws("enabled", "0", "1")
	assertDefault("enabled", "0")
	assertRaws("sensitivity", "1", "0.25", "0.5", "0.75", "1.25", "1.5", "2", "3")
	assertDefault("sensitivity", "1")
	assertRaws("invert_y", "0", "1")
	assertRaws("wheel_invert", "0", "1")

	// Darner v2026.12.27.01 additions and option changes.
	assertRaws("prompts", "auto", "nomouse", "xbox", "playstation", "nintendo", "keys")
	assertDefault("prompts", "auto")
	assertRaws("aspect_ratio", "16:9", "16:10", "21:9", "32:9", "4:3", "3:2")
	assertDefault("aspect_ratio", "default")
	assertRaws("mip_bias", "off", "auto", "auto-soft", "0", "-3", "-2.75", "-2.5", "-2.25", "-2", "-1.75", "-1.5", "-1.25", "-1", "-0.75", "-0.5", "-0.25", "0.25", "0.5", "0.75", "1")
	assertRaws("monitor", "#1", "#2", "#3", "#4")
	assertDefault("monitor", "default")
	assertRaws("gas_rise", "0", "250", "500", "750", "1000", "1500", "2000")
	assertDefault("gas_rise", "0")
	assertRaws("ds_speed_limiter", "0", "1")
	assertDefault("ds_speed_limiter", "0")
	assertRaws("host_cache", "auto", "0", "256", "512", "1024", "2048", "3072", "4096", "6144", "8192", "12288", "16384")
	assertDefault("host_cache", "auto")
	assertRaws("view_key", "1", "0")
	assertDefault("view_key", "1")
	assertRaws("building_notice", "1", "0")
	assertDefault("building_notice", "1")
	assertRaws("dlss5.lights", "Off", "On")
	assertDefault("dlss5.lights", "Off")

	// Expert settings samples (all 81 are checked by the source audit test).
	assertRaws("desired_fps", "30", "40", "60")
	assertRaws("reflection_quality", "low", "medium", "high", "ultra")
	assertRaws("texture_level_bias", "-2", "-1", "-0.5", "0", "0.5", "1")
	assertRaws("water_reflection_res_x", "256", "512", "1024", "2048")
	assertRaws("vehicle_hd_count", "0", "1", "2", "3", "4", "6", "8")
}

func TestNativeSettingsAdditionsRegression(t *testing.T) {
	if len(nativeAddedSettings) != 55 {
		t.Fatalf("nativeAddedSettings = %d, want 55", len(nativeAddedSettings))
	}
	cases := []struct {
		key    string
		effect EffectTiming
		env    string
	}{
		{"upscaler_sharpener", EffectNow, "DARNER_SHARPENER"},
		{"fsr4_int8", EffectStart, "DARNER_FSR4_INT8"},
		{"rr_raw", EffectStart, "DARNER_RR_RAW"},
		{"neural_rendering", EffectNow, ""},
		{"neural_rendering_scale", EffectNow, ""},
		{"light_estimate", EffectNow, "DARNER_AMBIENT"},
		{"neutral_probe", EffectNow, "DARNER_PROBE_NEUTRAL"},
		{"reflection_estimate", EffectNow, "DARNER_AMBIENT_SPECULAR"},
		{"fog_cap", EffectNow, "DARNER_AMBIENT_AIR"},
		{"mirror_light", EffectNow, "DARNER_MIRROR_AMBIENT"},
		{"shadow_lift", EffectNow, "DARNER_SHADOW_LIFT"},
		{"water_light", EffectNow, "DARNER_WATER_LIGHT"},
		{"distant_rt_shadows", EffectNow, "DARNER_DISTANT_RT_SHADOWS"},
		{"leave_out", EffectNow, "DARNER_LEAVE_OUT"},
		{"hw_rt_host", EffectNow, ""},
		{"hw_rt_positions", EffectNow, ""},
		{"hw_rt_compact", EffectNow, ""},
		{"hud_placement", EffectNow, "DARNER_HUD_PLACEMENT"},
		{"hud_scale", EffectNow, "DARNER_HUD_SCALE"},
		{"depth_of_field", EffectNow, "DARNER_DEPTH_OF_FIELD"},
		{"first_person", EffectNow, "DARNER_FIRST_PERSON"},
		{"first_person_fov", EffectNow, ""},
		{"vignette", EffectNow, "DARNER_VIGNETTE"},
		{"aim_vignette", EffectStart, "DARNER_AIM_VIGNETTE"},
		{"dark_edges", EffectNow, "DARNER_DARK_EDGES"},
		{"heat_haze", EffectNow, "DARNER_HEAT_HAZE"},
		{"darkening_strength", EffectNow, "DARNER_DARKENING_STRENGTH"},
		{"screen_overlay", EffectNow, "DARNER_SCREEN_OVERLAY"},
		{"lens_flare", EffectNow, "DARNER_LENS_FLARE"},
		{"weather", EffectStart, "DARNER_WEATHER"},
		{"mip_bias", EffectStart, "DARNER_MIP_BIAS"},
		{"panel_scale", EffectNow, "DARNER_PANEL_SCALE"},
		{"panel_side", EffectNow, "DARNER_HUD_SIDE"},
		{"adapter", EffectStart, "DARNER_ADAPTER"},
		{"aspect_ratio", EffectStart, "DARNER_ASPECT"},
		{"stretch", EffectNow, "DARNER_STRETCH"},
		{"pause_bars", EffectNow, "DARNER_PAUSE_BARS"},
		{"cutscene_bars", EffectNow, "DARNER_CUTSCENE_BARS"},
		{"pace", EffectNow, "DARNER_PACE"},
		{"skip_intro", EffectNow, "DARNER_SKIP_INTRO"},
		{"skip_start", EffectNow, "DARNER_SKIP_START"},
		{"dark_title", EffectNow, "DARNER_DARK_TITLE"},
		{"keep_awake", EffectNow, "DARNER_KEEP_AWAKE"},
		{"pause_idle", EffectNow, "DARNER_PAUSE_IDLE_SECS"},
		{"record_side", EffectStart, "DARNER_RECORD_SIDE"},
		{"screenshot_folder", EffectNow, ""},
		{"dsp_gain", EffectNow, "DARNER_DSP_GAIN"},
		{"preload_workers", EffectStart, "DARNER_PRELOAD_JOBS"},
		{"color_temperature", EffectNow, ""},
		{"sharper_textures", EffectNow, ""},
		{"stay_under_screen", EffectNow, ""},
		{"monitor", EffectStart, ""},
		{"first_person_prompt", EffectNow, "DARNER_FIRST_PERSON_PROMPT"},
		{"probe_light", EffectNow, "DARNER_AMBIENT_PROBES"},
		{"steady_light", EffectStart, ""},
	}
	if len(cases) != len(nativeAddedSettings) {
		t.Fatalf("test table has %d keys, nativeAddedSettings has %d", len(cases), len(nativeAddedSettings))
	}
	for _, tc := range cases {
		s, ok := SchemaSetting(tc.key)
		if !ok {
			t.Errorf("missing added schema key %q", tc.key)
			continue
		}
		if s.File != KindSettings || s.FileLabel != SettingsFileName || s.Section != "picture" {
			t.Errorf("%s: file=%v label=%q section=%q, want settings.ini [picture]", tc.key, s.File, s.FileLabel, s.Section)
		}
		if s.Default != "default" {
			t.Errorf("%s: default=%q, want default", tc.key, s.Default)
		}
		if s.Effect != tc.effect {
			t.Errorf("%s: effect=%v, want %v", tc.key, s.Effect, tc.effect)
		}
		if tc.env == "" {
			if len(s.EnvVars) != 0 {
				t.Errorf("%s: env=%v, want none", tc.key, s.EnvVars)
			}
		} else if !reflect.DeepEqual(s.EnvVars, []string{tc.env}) {
			t.Errorf("%s: env=%v, want [%s]", tc.key, s.EnvVars, tc.env)
		}
		if s.Label == "" || s.About == "" || s.Group == "" || len(s.Pages) == 0 || len(s.Choices) == 0 {
			t.Errorf("%s: incomplete schema entry: label=%q about=%q group=%q pages=%v choices=%v", tc.key, s.Label, s.About, s.Group, s.Pages, s.Choices)
		}
	}

	// Key values the user-reported Beer RR setting and the native-only rows
	// must carry exactly.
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
	assertRaws("rr_raw", "off", "on")
	if s, _ := SchemaSetting("rr_raw"); s.Label != "原始反射 (Beer RR)" || !s.OnPage(PageGraphics) || s.Group != GroupUpscale {
		t.Errorf("rr_raw = label %q pages %v group %q, want 原始反射 (Beer RR) on graphics/upscale", s.Label, s.Pages, s.Group)
	}
	if s, _ := SchemaSetting("rr_raw"); s.Kind != KindSwitch {
		t.Errorf("rr_raw kind = %v, want switch", s.Kind)
	}
	assertRaws("upscaler_sharpener", "rcas", "cas", "nis")
	assertRaws("neural_rendering", "off", "on")
	assertRaws("neural_rendering_scale", "100%", "75%", "50%")
	assertRaws("hud_placement", "centered", "screen edges")
	assertRaws("hud_scale", "50%", "75%", "100%", "125%", "150%")
	assertRaws("first_person_fov", func() []string {
		out := make([]string, 0, 51)
		for i := 70; i <= 120; i++ {
			out = append(out, strconv.Itoa(i))
		}
		return out
	}()...)
	assertRaws("dark_edges", "off", "on")
	assertRaws("weather", "game", "rain", "varied")
	assertRaws("mip_bias", "off", "auto", "auto-soft", "0", "-3", "-2.75", "-2.5", "-2.25", "-2", "-1.75", "-1.5", "-1.25", "-1", "-0.75", "-0.5", "-0.25", "0.25", "0.5", "0.75", "1")
	assertRaws("shadow_lift", "off", "10%", "20%", "30%", "40%", "50%", "60%", "70%", "80%", "90%", "100%")
	assertRaws("darkening_strength", "custom", "0%", "25%", "50%", "75%", "100%")
	assertRaws("fog_cap", "1", "0.5", "0.6", "0.75", "1.5", "2", "no cap")
	assertRaws("mirror_light", "1", "off", "2", "4")
	assertRaws("light_estimate", "0.8", "1", "0.5", "off")
	assertRaws("leave_out", "run", "left out")
	assertRaws("hw_rt_host", "card")
	assertRaws("hw_rt_positions", "on")
	assertRaws("hw_rt_compact", "title")
	assertRaws("panel_scale", "50%", "60%", "70%", "75%", "80%", "90%", "100%", "110%", "120%", "125%", "130%", "140%", "150%", "200%", "250%")
	assertRaws("panel_side", "left", "right")
	assertRaws("adapter", "#1", "#2", "#3", "#4")
	assertRaws("skip_intro", "off", "on", "all")
	assertRaws("dark_title", "off", "on", "auto")
	assertRaws("screenshot_folder", "darner", "pictures", "captures")
	assertRaws("aspect_ratio", "16:9", "16:10", "21:9", "32:9", "4:3", "3:2")
	assertRaws("preload_workers", "auto", "1", "2", "4", "6", "8", "12", "16", "24", "32")

	// A DARNER_* value of 1/0 must show the off/on choice token for the new
	// settings.ini switches.
	if got := envRawFor(mustSetting(t, "rr_raw"), "1"); got != "on" {
		t.Errorf("envRawFor(rr_raw, 1) = %q, want on", got)
	}
	if got := envRawFor(mustSetting(t, "rr_raw"), "0"); got != "off" {
		t.Errorf("envRawFor(rr_raw, 0) = %q, want off", got)
	}
}

// TestSchemaV2026122701Additions pins where the v2026.12.27.01 keys live and
// which launcher page/group shows them.
func TestSchemaV2026122701Additions(t *testing.T) {
	cases := []struct {
		key       string
		file      FileKind
		fileLabel string
		section   string
		group     string
		pages     []string
		def       string
	}{
		{"monitor", KindSettings, SettingsFileName, "picture", GroupDisplay, []string{PageGraphics}, "default"},
		{"gas_rise", KindControls, ControlsFileName, "", "controls", []string{PageControls}, "0"},
		{"ds_speed_limiter", KindMenuStyle, MenuStyleFileName, "", "input", []string{PageControls}, "0"},
		{"host_cache", KindMenuStyle, MenuStyleFileName, "", "memory", []string{PageAdvanced}, "auto"},
		{"view_key", KindMenuStyle, MenuStyleFileName, "", "controls", []string{PageControls}, "1"},
		{"building_notice", KindMenuStyle, MenuStyleFileName, "", "panel", []string{PageAdvanced}, "1"},
		{"dlss5.lights", KindDLSS5, DLSS5FileName, "", GroupDLSS5, []string{PageGraphics}, "Off"},
	}
	for _, tc := range cases {
		s, ok := SchemaSetting(tc.key)
		if !ok {
			t.Errorf("missing v2026.12.27.01 schema key %q", tc.key)
			continue
		}
		if s.File != tc.file || s.FileLabel != tc.fileLabel || s.Section != tc.section {
			t.Errorf("%s: file=%v label=%q section=%q, want %v/%q/%q", tc.key, s.File, s.FileLabel, s.Section, tc.file, tc.fileLabel, tc.section)
		}
		if s.Group != tc.group || !reflect.DeepEqual(s.Pages, tc.pages) {
			t.Errorf("%s: group=%q pages=%v, want %q/%v", tc.key, s.Group, s.Pages, tc.group, tc.pages)
		}
		if s.Default != tc.def {
			t.Errorf("%s: default=%q, want %q", tc.key, s.Default, tc.def)
		}
		if s.Label == "" || s.About == "" || len(s.Choices) == 0 {
			t.Errorf("%s: incomplete schema entry: label=%q about=%q choices=%v", tc.key, s.Label, s.About, s.Choices)
		}
	}
	for key, raw := range map[string]string{
		"prompts": "nomouse", "aspect_ratio": "3:2", "mip_bias": "0",
	} {
		s, ok := SchemaSetting(key)
		if !ok || !s.ValidRaw(raw) {
			t.Errorf("%s: missing v2026.12.27.01 choice %q", key, raw)
		}
	}
}

// TestSchemaV2026122801Additions pins where the v2026.12.28.01 keys live and
// which launcher page/group shows them.
func TestSchemaV2026122801Additions(t *testing.T) {
	cases := []struct {
		key       string
		file      FileKind
		fileLabel string
		section   string
		group     string
		pages     []string
		def       string
	}{
		{"first_person_prompt", KindSettings, SettingsFileName, "picture", GroupDisplay, []string{PageAdvanced}, "default"},
		{"probe_light", KindSettings, SettingsFileName, "picture", GroupRay, []string{PageFrameGen}, "default"},
		{"steady_light", KindSettings, SettingsFileName, "picture", GroupRay, []string{PageFrameGen}, "default"},
		{"vibration_gunfire", KindControls, ControlsFileName, "", "controls", []string{PageControls}, "0"},
		{"ds_gyro", KindMenuStyle, MenuStyleFileName, "", "input", []string{PageControls}, "off"},
		{"fast_sim", KindMenuStyle, MenuStyleFileName, "", "general", []string{PageAdvanced}, "0"},
		{"mod_keys", KindMenuStyle, MenuStyleFileName, "", "controls", []string{PageControls}, "1"},
		{"f10_key", KindMenuStyle, MenuStyleFileName, "", "controls", []string{PageControls}, "1"},
		{"quiet_behind", KindMenuStyle, MenuStyleFileName, "", "general", []string{PageAdvanced}, "0"},
	}
	for _, tc := range cases {
		s, ok := SchemaSetting(tc.key)
		if !ok {
			t.Errorf("missing v2026.12.28.01 schema key %q", tc.key)
			continue
		}
		if s.File != tc.file || s.FileLabel != tc.fileLabel || s.Section != tc.section {
			t.Errorf("%s: file=%v label=%q section=%q, want %v/%q/%q", tc.key, s.File, s.FileLabel, s.Section, tc.file, tc.fileLabel, tc.section)
		}
		if s.Group != tc.group || !reflect.DeepEqual(s.Pages, tc.pages) {
			t.Errorf("%s: group=%q pages=%v, want %q/%v", tc.key, s.Group, s.Pages, tc.group, tc.pages)
		}
		if s.Default != tc.def {
			t.Errorf("%s: default=%q, want %q", tc.key, s.Default, tc.def)
		}
		if s.Label == "" || s.About == "" || len(s.Choices) == 0 {
			t.Errorf("%s: incomplete schema entry: label=%q about=%q choices=%v", tc.key, s.Label, s.About, s.Choices)
		}
	}
	for key, raw := range map[string]string{
		"resolution": "3840x1200", "pace": "even", "fog_filter": "1",
		"perf_overlay": "large", "panel_color": "darner", "card_budget": "22528",
		"pc_controls": "external", "stats_see": "0",
	} {
		s, ok := SchemaSetting(key)
		if !ok || !s.ValidRaw(raw) {
			t.Errorf("%s: missing v2026.12.28.01 choice %q", key, raw)
		}
	}
	for key, def := range map[string]string{
		"fog_filter": "1", "panel_opacity": "75", "panel_color": "darner",
	} {
		if s, ok := SchemaSetting(key); !ok || s.Default != def {
			t.Errorf("%s: default = %q, want %q", key, s.Default, def)
		}
	}
	if s, _ := SchemaSetting("resolution"); !s.ValidRaw("3840x1080") {
		t.Errorf("resolution: missing v2026.12.28.01 choice 3840x1080")
	}
	if s, _ := SchemaSetting("controls"); len(s.EnvVars) != 0 {
		t.Errorf("controls env = %v, want none (DARNER_CONTROLS is not read by Native)", s.EnvVars)
	}
	if s, _ := SchemaSetting("enabled"); !reflect.DeepEqual(s.EnvVars, []string{"DARNER_MNK"}) {
		t.Errorf("enabled env = %v, want [DARNER_MNK]", s.EnvVars)
	}
}

func mustSetting(t *testing.T, key string) Setting {
	t.Helper()
	s, ok := SchemaSetting(key)
	if !ok {
		t.Fatalf("missing schema key %q", key)
	}
	return s
}

// TestSchemaV2026123001Additions pins the v2026.12.30.01 keys: XeSS upscaler
// back, trigger feedback strengths, hair/glass_color/fps_behind/panel_font,
// pause_entries achievements-only, panel_corner centres, screenshot_name and
// Darner's own menu/panel keys in controls.ini.
func TestSchemaV2026123001Additions(t *testing.T) {
	for key, def := range map[string]string{
		"vibration_gunfire_strength": "50", "vibration_gunfire_duration": "50",
		"vibration_aim_strength": "0", "vibration_vehicle_strength": "50",
		"vibration_driving_strength": "0", "hair": "fine", "glass_color": "0",
		"fps_behind": "0", "panel_font": "bahnschrift",
	} {
		s, ok := SchemaSetting(key)
		if !ok || s.Default != def || s.Label == "" || s.About == "" || len(s.Choices) == 0 {
			t.Errorf("%s: missing/incomplete v2026.12.30.01 entry default=%q", key, s.Default)
		}
	}
	for key, raw := range map[string]string{
		"upscaler": "xess", "pause_entries": "achievements",
		"panel_corner": "top-center", "hair": "softer", "fps_behind": "30",
	} {
		if s, ok := SchemaSetting(key); !ok || !s.ValidRaw(raw) {
			t.Errorf("%s: missing v2026.12.30.01 choice %q", key, raw)
		}
	}
	if s, ok := SchemaSetting("panel_corner"); !ok || !s.ValidRaw("bottom-center") {
		t.Errorf("panel_corner: missing bottom-center")
	}
	for _, key := range []string{"screenshot_name", "show_menu", "show_limits", "show_stats", "show_fps", "show_panels"} {
		if s, ok := SchemaSetting(key); !ok || s.Kind != KindText {
			t.Errorf("%s: missing v2026.12.30.01 text key", key)
		}
	}
}
