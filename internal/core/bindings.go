package core

import (
	"errors"
	"fmt"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"sort"
	"strconv"
	"strings"
)

// ControlBindKeys are Darner's key-binding rows (native mouse.rs CONTROLS,
// 79 rows): the [controls] section of a settings export carries these keys
// with key text ("W", "Space, B", "none", ...). Importing a profile must
// apply them, not just write the profile label.
var ControlBindKeys = []string{
	"move_up", "move_down", "move_left", "move_right", "look_up", "look_down",
	"look_left", "look_right", "sprint", "jump", "reload", "enter_vehicle",
	"interact", "confirm", "cancel", "weapon_wheel", "cover", "crouch",
	"look_behind", "focus", "menu", "view", "dpad_up", "dpad_down",
	"dpad_left", "dpad_right", "shoot_key", "aim_key", "handbrake",
	"right_stick_mouse", "walk", "horn", "nitrous", "radio_wheel",
	"screenshot", "headlights", "headlight_mode", "vehicle_duck", "auto_drive",
	"cinematic_camera", "indicator_left", "indicator_right", "radio_next",
	"radio_previous", "radio_off", "exit_vehicle", "holster", "sprint_on_foot",
	"jump_on_foot", "crouch_on_foot", "take_cover", "phone", "switch_character",
	"character_wheel", "special_ability", "map_key", "skip_cutscene",
	"left_stick_drag", "right_stick_drag", "flight_throttle_up",
	"flight_throttle_down", "flight_yaw_left", "flight_yaw_right",
	"flight_pitch_down", "flight_pitch_up", "flight_roll_left",
	"flight_roll_right", "flight_fire", "flight_gear", "trigger_strength_up",
	"trigger_strength_down", "lt_strength_up", "lt_strength_down",
	"rt_strength_up", "rt_strength_down", "quick_throw", "switch_shoulder",
	"dive", "vehicle_aim",
}

var controlBindKeySet = func() map[string]bool {
	out := make(map[string]bool, len(ControlBindKeys))
	for _, k := range ControlBindKeys {
		out[k] = true
	}
	return out
}()

// IsControlBindKey reports whether key is a Darner key-binding row.
func IsControlBindKey(key string) bool {
	return controlBindKeySet[strings.ToLower(strings.TrimSpace(key))]
}

// vkNames mirrors native mouse.rs parse_vk/vk_name for the named keys.
var vkByName = map[string]byte{
	"WHEELUP": 0xFF, "WHEELDOWN": 0xFE,
	"MOUSE1": 0x01, "LMB": 0x01, "LEFTMOUSE": 0x01,
	"MOUSE2": 0x02, "RMB": 0x02, "RIGHTMOUSE": 0x02,
	"MOUSE3": 0x04, "MMB": 0x04, "MOUSE4": 0x05, "XBUTTON1": 0x05,
	"MOUSE5": 0x06, "XBUTTON2": 0x06,
	"SPACE": 0x20, "SPACEBAR": 0x20, "SHIFT": 0x10,
	"LSHIFT": 0xA0, "LEFT_SHIFT": 0xA0, "LEFTSHIFT": 0xA0,
	"RSHIFT": 0xA1, "RIGHT_SHIFT": 0xA1, "RIGHTSHIFT": 0xA1,
	"CTRL": 0x11, "CONTROL": 0x11,
	"LCTRL": 0xA2, "LCONTROL": 0xA2, "LEFT_CTRL": 0xA2, "LEFTCTRL": 0xA2,
	"RCTRL": 0xA3, "RCONTROL": 0xA3, "RIGHT_CTRL": 0xA3, "RIGHTCTRL": 0xA3,
	"ALT": 0x12, "MENU": 0x12,
	"LALT": 0xA4, "LMENU": 0xA4, "LEFT_ALT": 0xA4, "LEFTALT": 0xA4,
	"RALT": 0xA5, "RMENU": 0xA5, "RIGHT_ALT": 0xA5, "RIGHTALT": 0xA5,
	"TAB": 0x09, "ENTER": 0x0D, "RETURN": 0x0D, "ESC": 0x1B, "ESCAPE": 0x1B,
	"BACKSPACE": 0x08, "BACK": 0x08,
	"UP": 0x26, "ARROW_UP": 0x26, "DOWN": 0x28, "ARROW_DOWN": 0x28,
	"LEFT": 0x25, "ARROW_LEFT": 0x25, "RIGHT": 0x27, "ARROW_RIGHT": 0x27,
	"CAPSLOCK": 0x14, "CAPS": 0x14, "INSERT": 0x2D, "INS": 0x2D,
	"DELETE": 0x2E, "DEL": 0x2E, "HOME": 0x24, "END": 0x23,
	"PAGEUP": 0x21, "PGUP": 0x21, "PAGEDOWN": 0x22, "PGDN": 0x22,
	"NUMMULTIPLY": 0x6A, "NUMADD": 0x6B, "NUMSUBTRACT": 0x6D,
	"NUMDECIMAL": 0x6E, "NUMDIVIDE": 0x6F,
	"MINUS": 0xBD, "EQUALS": 0xBB, "COMMA": 0xBC, "PERIOD": 0xBE,
	"SLASH": 0xBF, "SEMICOLON": 0xBA, "LBRACKET": 0xDB, "RBRACKET": 0xDD,
	"BACKSLASH": 0xDC, "GRAVE": 0xC0, "QUOTE": 0xDE,
}

func parseVK(name string) (byte, bool) {
	s := strings.ToUpper(strings.TrimSpace(name))
	if len(s) == 1 {
		b := s[0]
		if (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') {
			return b, true
		}
	}
	if hex, ok := strings.CutPrefix(s, "0X"); ok {
		if v, err := strconv.ParseUint(hex, 16, 8); err == nil {
			return byte(v), true
		}
	}
	if v, ok := vkByName[s]; ok {
		return v, true
	}
	if strings.HasPrefix(s, "F") {
		if n, err := strconv.Atoi(s[1:]); err == nil && n >= 1 && n <= 12 {
			return byte(0x70 + n - 1), true
		}
	}
	for _, p := range []string{"NUMPAD", "NUM"} {
		if rest, ok := strings.CutPrefix(s, p); ok && len(rest) == 1 && rest[0] >= '0' && rest[0] <= '9' {
			return 0x60 + rest[0] - '0', true
		}
	}
	return 0, false
}

func vkName(vk byte) string {
	switch vk {
	case 0xFF:
		return "WheelUp"
	case 0xFE:
		return "WheelDown"
	}
	if (vk >= 'A' && vk <= 'Z') || (vk >= '0' && vk <= '9') {
		return string(rune(vk))
	}
	for v, name := range map[byte]string{
		0x01: "Mouse1", 0x02: "Mouse2", 0x04: "Mouse3", 0x05: "Mouse4", 0x06: "Mouse5",
		0x20: "Space", 0x10: "Shift", 0xA0: "LShift", 0xA1: "RShift",
		0x11: "Ctrl", 0xA2: "LCtrl", 0xA3: "RCtrl", 0x12: "Alt", 0xA4: "LAlt", 0xA5: "RAlt",
		0x09: "Tab", 0x0D: "Enter", 0x1B: "Esc", 0x08: "Backspace",
		0x26: "Up", 0x28: "Down", 0x25: "Left", 0x27: "Right",
		0x14: "CapsLock", 0x2D: "Insert", 0x2E: "Delete", 0x24: "Home", 0x23: "End",
		0x21: "PageUp", 0x22: "PageDown",
		0x6A: "NumMultiply", 0x6B: "NumAdd", 0x6D: "NumSubtract", 0x6E: "NumDecimal", 0x6F: "NumDivide",
		0xBD: "Minus", 0xBB: "Equals", 0xBC: "Comma", 0xBE: "Period", 0xBF: "Slash",
		0xBA: "Semicolon", 0xDB: "LBracket", 0xDD: "RBracket", 0xDC: "Backslash",
		0xC0: "Grave", 0xDE: "Quote",
	} {
		if v == vk {
			return name
		}
	}
	if vk >= 0x70 && vk <= 0x7B {
		return fmt.Sprintf("F%d", vk-0x70+1)
	}
	if vk >= 0x60 && vk <= 0x69 {
		return fmt.Sprintf("Num%d", vk-0x60)
	}
	return fmt.Sprintf("0x%02X", vk)
}

// CleanControlBinding mirrors native mouse.rs clean_binding: "none"/
// "unbound" stays "none"; otherwise every comma part must be a known key
// name and the result is canonical key names joined with ", ".
func CleanControlBinding(text string) (string, bool) {
	t := strings.TrimSpace(text)
	if strings.EqualFold(t, "none") || strings.EqualFold(t, "unbound") {
		return "none", true
	}
	var names []string
	for _, p := range strings.Split(t, ",") {
		vk, ok := parseVK(p)
		if !ok {
			return "", false
		}
		names = append(names, vkName(vk))
	}
	if len(names) == 0 {
		return "", false
	}
	return strings.Join(names, ", "), true
}

// layoutRows mirrors layouts.rs DARNER/CLASSIC/MODERN rows (profile name ->
// row -> key text). Custom has no fixed rows.
var layoutRows = map[string]map[string]string{
	"darner": {
		"move_up": "W", "move_down": "S", "move_left": "A", "move_right": "D",
		"look_up": "none", "look_down": "none", "look_left": "none", "look_right": "none",
		"shoot_key": "Mouse1", "aim_key": "Mouse2", "sprint": "Shift", "reload": "R", "jump": "Space",
		"enter_vehicle": "F", "weapon_wheel": "Tab", "cover": "Q", "crouch": "Ctrl", "look_behind": "Mouse3",
		"view": "V", "menu": "Esc", "dpad_up": "Up", "dpad_down": "Down", "dpad_left": "Left", "dpad_right": "Right",
		"handbrake": "Space", "focus": "none", "right_stick_mouse": "none", "confirm": "Enter", "cancel": "Backspace",
		"interact": "none", "map": "none", "pause": "none",
	},
	"classic": {
		"move_up": "W", "move_down": "S", "move_left": "A", "move_right": "D",
		"look_up": "I", "look_down": "K", "look_left": "J", "look_right": "L",
		"walk": "G", "sprint": "Shift", "jump": "Space, B", "crouch": "Ctrl", "reload": "Backspace",
		"enter_vehicle": "F, E", "interact": "none", "weapon_wheel": "Tab", "cover": "Q, Mouse3", "look_behind": "C",
		"focus": "CapsLock", "confirm": "Enter", "cancel": "Backspace", "view": "V, M", "menu": "Esc", "pause": "P", "map": "none",
		"dpad_up": "Up, T", "dpad_down": "Down", "dpad_left": "Left", "dpad_right": "Right",
		"aim_key": "Z", "shoot_key": "X", "handbrake": "Space", "right_stick_mouse": "Alt", "horn": "G", "headlights": "H",
		"flight_yaw_left": "A, Num7", "flight_yaw_right": "D, Num9", "flight_pitch_down": "Num8, I", "flight_pitch_up": "Num5, K",
		"flight_gear": "G",
	},
	"modern": {
		"move_up": "W", "move_down": "S", "move_left": "A", "move_right": "D",
		"look_up": "I", "look_down": "K", "look_left": "J", "look_right": "L",
		"sprint": "Shift", "jump": "Space", "reload": "R", "enter_vehicle": "F", "interact": "E", "confirm": "Enter", "cancel": "Backspace",
		"weapon_wheel": "Tab", "cover": "Q", "crouch": "Ctrl", "look_behind": "C", "focus": "CapsLock", "view": "V",
		"menu": "Esc", "pause": "P", "map": "M", "dpad_up": "Up", "dpad_down": "Down", "dpad_left": "Left", "dpad_right": "Right",
		"shoot_key": "X", "aim_key": "Z", "handbrake": "Space", "right_stick_mouse": "Alt",
	},
}

// madeOf mirrors layouts.rs MADE_OF: bindings.ini line -> groups of row
// names (first present name in a group counts).
var madeOf = []struct {
	line  string
	parts [][]string
}{
	{"MoveUp", [][]string{{"move_up", "moveup"}}},
	{"MoveDown", [][]string{{"move_down", "movedown"}}},
	{"MoveLeft", [][]string{{"move_left", "moveleft"}}},
	{"MoveRight", [][]string{{"move_right", "moveright"}}},
	{"A", [][]string{{"sprint", "a"}, {"confirm"}}},
	{"B", [][]string{{"reload", "b"}, {"cancel"}}},
	{"X", [][]string{{"jump", "x"}, {"melee"}}},
	{"Y", [][]string{{"enter_vehicle", "y"}}},
	{"LB", [][]string{{"weapon_wheel", "lb"}}},
	{"RB", [][]string{{"cover", "rb"}}},
	{"LS", [][]string{{"crouch", "ls"}}},
	{"RS", [][]string{{"look_behind", "rs"}}},
	{"LT", [][]string{{"aim_key", "lt"}}},
	{"RT", [][]string{{"shoot_key", "rt"}}},
	{"Menu", [][]string{{"menu", "start"}, {"pause"}, {"map"}}},
	{"View", [][]string{{"view", "back", "select"}}},
	{"DpadUp", [][]string{{"dpad_up", "dpadup"}}},
	{"DpadDown", [][]string{{"dpad_down", "dpaddown"}}},
	{"DpadLeft", [][]string{{"dpad_left", "dpadleft"}}},
	{"DpadRight", [][]string{{"interact"}, {"dpad_right", "dpadright"}}},
	{"LookUp", [][]string{{"look_up", "lookup"}}},
	{"LookDown", [][]string{{"look_down", "lookdown"}}},
	{"LookLeft", [][]string{{"look_left", "lookleft"}}},
	{"LookRight", [][]string{{"look_right", "lookright"}}},
	{"Focus", [][]string{{"focus"}}},
	{"Walk", [][]string{{"walk"}}},
	{"Handbrake", [][]string{{"handbrake", "driverhandbrake"}}},
	{"RightStickMouse", [][]string{{"right_stick_mouse", "rightstickmouse"}}},
	{"Horn", [][]string{{"horn"}}},
	{"Headlights", [][]string{{"headlights"}}},
	{"AircraftGear", [][]string{{"flight_gear", "flightgear"}}},
	{"AircraftYawLeft", [][]string{{"flight_yaw_left", "flightyawleft"}}},
	{"AircraftYawRight", [][]string{{"flight_yaw_right", "flightyawright"}}},
	{"AircraftPitchForward", [][]string{{"flight_pitch_down", "flightpitchdown"}}},
	{"AircraftPitchBack", [][]string{{"flight_pitch_up", "flightpitchup"}}},
}

var oneKeyLines = map[string]bool{
	"Handbrake": true, "RightStickMouse": true, "Horn": true, "Headlights": true,
	"AircraftGear": true, "AircraftYawLeft": true, "AircraftYawRight": true,
}

func bindingKeyNames(value string) []string {
	if strings.EqualFold(strings.TrimSpace(value), "none") || strings.EqualFold(strings.TrimSpace(value), "unbound") {
		return nil
	}
	var out []string
	for _, p := range strings.Split(value, ",") {
		if vk, ok := parseVK(p); ok {
			out = append(out, vkName(vk))
		}
	}
	return out
}

// composedBindingLines mirrors layouts.rs composed(): bindings.ini lines
// for the given row values over a layout's rows.
func composedBindingLines(said map[string]string, rows map[string]string) [][2]string {
	type lineKeys struct {
		line string
		keys []string
	}
	var all []lineKeys
	for _, m := range madeOf {
		var found [][]string
		for _, names := range m.parts {
			var got []string
			present := false
			for _, n := range names {
				if v, ok := said[n]; ok {
					got, present = bindingKeyNames(v), true
					break
				}
			}
			if !present {
				for _, n := range names {
					if v, ok := rows[n]; ok {
						got, present = bindingKeyNames(v), true
						break
					}
				}
			}
			if present {
				found = append(found, got)
			}
		}
		if len(found) == 0 {
			continue
		}
		var on []string
		switch m.line {
		case "LT":
			on = []string{"Mouse2"}
		case "RT":
			on = []string{"Mouse1"}
		}
		for _, names := range found {
			for _, name := range names {
				dup := false
				for _, has := range on {
					if strings.EqualFold(has, name) {
						dup = true
					}
				}
				if !dup {
					on = append(on, name)
				}
			}
		}
		all = append(all, lineKeys{m.line, on})
	}
	// Unsaid D-pad number keys stay unless taken (layouts.rs UNSAID).
	for _, u := range [][2]string{{"DpadUp", "1"}, {"DpadDown", "2"}, {"DpadLeft", "3"}, {"DpadRight", "4"}} {
		taken := false
		for _, v := range said {
			for _, name := range bindingKeyNames(v) {
				if name == u[1] {
					taken = true
				}
			}
		}
		for _, lk := range all {
			for _, name := range lk.keys {
				if name == u[1] {
					taken = true
				}
			}
		}
		if !taken {
			for i := range all {
				if all[i].line == u[0] {
					all[i].keys = append(all[i].keys, u[1])
				}
			}
		}
	}
	onLine := func(line string) []string {
		for _, lk := range all {
			if lk.line == line {
				return lk.keys
			}
		}
		return nil
	}
	isOn := func(lines []string, name string) bool {
		for _, line := range lines {
			for _, k := range onLine(line) {
				if strings.EqualFold(k, name) {
					return true
				}
			}
		}
		return false
	}
	var lines [][2]string
	for _, lk := range all {
		keys := lk.keys
		if strings.HasPrefix(lk.line, "AircraftYaw") {
			var kept []string
			for _, name := range keys {
				if !isOn([]string{"MoveLeft", "MoveRight"}, name) {
					kept = append(kept, name)
				}
			}
			keys = kept
		}
		text := strings.Join(keys, ", ")
		if oneKeyLines[lk.line] {
			text = "none"
			if len(keys) > 0 {
				text = keys[0]
			}
		}
		if text == "" {
			text = "none"
		}
		lines = append(lines, [2]string{lk.line, text})
	}
	lines = append(lines, [2]string{"AutoPadLayout", "0"})
	return lines
}

// BindingsIniPath locates an existing bindings.ini the way mnk.rs
// resolve_bindings_path does: DARNER_MNK_BINDINGS, beside darner.exe (and
// its parent), then %LOCALAPPDATA%\darner. Empty when none exists (Darner
// creates it on first start from controls.ini, so writing controls.ini is
// enough then).
func (p Paths) BindingsIniPath() string {
	if p.Env != nil {
		if v := strings.TrimSpace(p.Env.Get("DARNER_MNK_BINDINGS")); v != "" && fileExists(v) {
			return v
		}
	}
	candidates := []string{}
	if p.DarnerDir != "" {
		candidates = append(candidates,
			joinPath(p.DarnerDir, "bindings.ini"),
			joinPath(parentPath(p.DarnerDir), "bindings.ini"))
	}
	if p.LocalAppData != "" {
		candidates = append(candidates, joinPath(p.LocalAppData, "darner", "bindings.ini"))
	}
	if p.Home != "" {
		candidates = append(candidates, joinPath(p.Home, "bindings.ini"))
	}
	for _, c := range candidates {
		if fileExists(c) {
			return c
		}
	}
	return ""
}

// ReadControlBindings returns the key-binding rows currently kept in
// controls.ini (only rows present in the file).
func (w *Workspace) ReadControlBindings() map[string]string {
	out := map[string]string{}
	if w.controlsFile == nil || !w.controlsFile.Stamp.Exists {
		return out
	}
	for _, e := range w.controlsFile.Entries() {
		k := strings.ToLower(strings.TrimSpace(e.Key))
		if IsControlBindKey(k) {
			out[k] = strings.TrimSpace(e.Value)
		}
	}
	return out
}

// ApplyControlBindings applies a profile's key bindings for real: the
// profile label and every bind row are written to controls.ini, and when a
// bindings.ini already exists (native Darner only takes controls.ini over
// the first time), the composed bindings.ini lines for the profile layout
// plus these binds are written there too. Invalid rows/values are reported
// in skipped and never written. Returns the number of binds applied.
func (w *Workspace) ApplyControlBindings(profileName string, binds map[string]string) (applied int, skipped []string, err error) {
	profileName = strings.ToLower(strings.TrimSpace(profileName))
	if profileName == "default" {
		profileName = "modern"
	}
	clean := map[string]string{}
	keys := make([]string, 0, len(binds))
	for k := range binds {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		key := strings.ToLower(strings.TrimSpace(k))
		if !IsControlBindKey(key) {
			skipped = append(skipped, k+i18n.T("：不是按键绑定行"))
			continue
		}
		v, ok := CleanControlBinding(binds[k])
		if !ok {
			skipped = append(skipped, fmt.Sprintf(i18n.T("%s：值 %q 不是有效按键"), key, binds[k]))
			continue
		}
		clean[key] = v
	}
	if w.controlsFile == nil || w.controlsFile.Path == "" {
		return 0, skipped, errors.New(i18n.T("未定位 controls.ini，无法写入按键绑定"))
	}
	if profileName != "" {
		w.controlsFile.SetControls("profile", profileName, nil)
	}
	for _, k := range keys {
		if v, ok := clean[strings.ToLower(strings.TrimSpace(k))]; ok {
			w.controlsFile.SetControls(strings.ToLower(strings.TrimSpace(k)), v, nil)
		}
	}
	if err := w.controlsFile.Save(); err != nil {
		_ = w.reloadControlsOnly()
		return 0, skipped, err
	}
	applied = len(clean)
	// bindings.ini already in use: controls.ini alone would not take
	// effect, so compose and write its lines as layouts.rs does.
	if bp := w.Paths.BindingsIniPath(); bp != "" {
		rows := layoutRows[profileName]
		if rows == nil {
			rows = layoutRows["modern"]
		}
		lines := composedBindingLines(clean, rows)
		f, err := LoadINIFile(bp, KindControls)
		if err != nil {
			return applied, skipped, err
		}
		for _, kv := range lines {
			f.SetControls(kv[0], kv[1], nil)
		}
		if err := f.Save(); err != nil {
			return applied, skipped, err
		}
	}
	return applied, skipped, nil
}

func parentPath(p string) string {
	p = strings.TrimRight(p, `/\`)
	if i := strings.LastIndexAny(p, `/\`); i > 0 {
		return p[:i]
	}
	return p
}
