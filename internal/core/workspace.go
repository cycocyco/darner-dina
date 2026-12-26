package core

import (
	"errors"
	"fmt"
	"strings"
)

var (
	// ErrLocked is returned when a setting is fixed by a DARNER_* variable
	// (process env or a DARNER_* line in menu_style.ini).
	ErrLocked = errors.New("设置项由环境变量固定")
	// ErrUnknownSetting means the key is not in the schema subset.
	ErrUnknownSetting = errors.New("未知设置项")
	// ErrInvalidValue means the raw token is not one of the item's choices.
	ErrInvalidValue = errors.New("设置值不在可选范围内")
)

// EffectiveValue is one setting's current value plus its lock state.
type EffectiveValue struct {
	Raw        string
	Source     string // "file", "default", or "env"
	Locked     bool
	LockedBy   string // variable name, from the process env or menu_style.ini
	LockedIn   string // "env" or "menu_style.ini"
	EnvText    string
	FileExists bool
}

// Workspace is the file model of one Darner installation: settings.ini,
// menu_style.ini and dlss5.ini, kept with their stamps for optimistic locking.
// It never creates settings.ini on load and never runs darner.exe.
type Workspace struct {
	Paths Paths
	Env   Env

	settingsFile *INIFile
	menuFile     *INIFile
	dlss5File    *INIFile
	controlsFile *INIFile
	dlss         map[string]string
	menuVars     map[string]string
}

// controlAliases mirrors mouse.rs key aliases that matter for the schema
// subset: sensitivity supersedes the old mouse_sensitivity key.
var controlAliases = map[string][]string{
	"sensitivity": {"mouse_sensitivity"},
}

// LoadWorkspace loads the three settings files (missing ones are empty
// documents). It does not write anything.
func LoadWorkspace(paths Paths, env Env) (*Workspace, error) {
	if env == nil {
		env = paths.Env
	}
	if env == nil {
		env = SystemEnv()
	}
	w := &Workspace{Paths: paths, Env: env}
	if err := w.Reload(); err != nil {
		return nil, err
	}
	return w, nil
}

// Reload re-reads all files from disk, discarding unsaved in-memory edits.
func (w *Workspace) Reload() error {
	var err error
	if w.Paths.SettingsFile != "" {
		w.settingsFile, err = LoadINIFile(w.Paths.SettingsFile, KindSettings)
		if err != nil {
			return err
		}
	} else {
		w.settingsFile = &INIFile{Kind: KindSettings, EOL: "\n"}
	}
	if w.Paths.MenuStyleFile != "" {
		w.menuFile, err = LoadINIFile(w.Paths.MenuStyleFile, KindMenuStyle)
		if err != nil {
			return err
		}
	} else {
		w.menuFile = &INIFile{Kind: KindMenuStyle, EOL: "\n"}
	}
	if w.Paths.DLSS5File != "" {
		w.dlss5File, err = LoadINIFile(w.Paths.DLSS5File, KindDLSS5)
		if err != nil {
			return err
		}
	} else {
		w.dlss5File = &INIFile{Kind: KindDLSS5, EOL: "\n"}
	}
	controlsPath := w.Paths.ControlsEffective
	if controlsPath == "" {
		controlsPath = w.Paths.ControlsIni
	}
	if controlsPath == "" && w.Paths.DarnerDir != "" {
		controlsPath = joinPath(w.Paths.DarnerDir, ControlsFileName)
	}
	if controlsPath != "" {
		w.controlsFile, err = LoadINIFile(controlsPath, KindControls)
		if err != nil {
			return err
		}
	} else {
		w.controlsFile = &INIFile{Kind: KindControls, EOL: "\n"}
	}
	w.dlss = DefaultDLSS5()
	if w.dlss5File.Stamp.Exists {
		for _, e := range w.dlss5File.Entries() {
			if !strings.HasPrefix(e.Key, "dlss5.") {
				s, ok := SchemaSetting("dlss5." + e.Key)
				if !ok {
					continue
				}
				if c, ok := s.Choice(e.Value); ok {
					w.dlss[e.Key] = c.Raw
				}
			}
		}
	}
	w.menuVars = map[string]string{}
	if w.menuFile.Stamp.Exists {
		for _, e := range w.menuFile.Entries() {
			if isMenuVarName(e.Key) && strings.TrimSpace(e.Value) != "" {
				w.menuVars[e.Key] = strings.TrimSpace(e.Value)
			}
		}
	}
	return nil
}

func isMenuVarName(key string) bool {
	if len(key) <= 7 || !strings.HasPrefix(key, "DARNER_") {
		return false
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		if (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' {
			continue
		}
		return false
	}
	return true
}

// SettingsFileExists reports whether settings.ini exists (false before the
// first game run or first change).
func (w *Workspace) SettingsFileExists() bool {
	return w.settingsFile != nil && w.settingsFile.Stamp.Exists
}

// SettingsPath returns the settings.ini path being edited.
func (w *Workspace) SettingsPath() string { return w.Paths.SettingsFile }

// Effective returns the value shown for key, respecting defaults, env locks
// and menu_style DARNER_* lines.
func (w *Workspace) Effective(key string) (EffectiveValue, error) {
	s, ok := SchemaSetting(key)
	if !ok {
		return EffectiveValue{}, fmt.Errorf("%w: %s", ErrUnknownSetting, key)
	}
	ev := EffectiveValue{FileExists: w.SettingsFileExists()}
	// Lock detection: a process env variable wins over menu_style's DARNER_*
	// line, and either fixes the option (settings.rs env(), extra.rs fixed()).
	// controls.ini is the exception: extra.rs fixed() returns false for
	// Store::Controls because the controls file wins over its variable
	// (environment values only supply defaults there).
	for _, v := range s.EnvVars {
		if s.File == KindControls {
			break
		}
		if text := strings.TrimSpace(w.Env.Get(v)); text != "" {
			ev.Locked, ev.LockedBy, ev.LockedIn, ev.EnvText = true, v, "env", text
			break
		}
		if text := strings.TrimSpace(w.menuVars[v]); text != "" {
			ev.Locked, ev.LockedBy, ev.LockedIn, ev.EnvText = true, v, "menu_style.ini", text
			break
		}
	}
	raw, source := w.fileRaw(s)
	if raw == "" {
		raw, source = s.Default, "default"
	}
	if ev.Locked {
		if mapped := envRawFor(s, ev.EnvText); mapped != "" {
			raw = mapped
		}
		ev.Source = "env"
	} else {
		ev.Source = source
	}
	ev.Raw = raw
	return ev, nil
}

// legacyMenuKeys are settings the launcher used to keep in menu_style.ini
// (Classic-era STARTS form) but native Darner keeps in settings.ini
// [picture]; F1 writes settings.ini. When settings.ini has no value yet,
// fall back to the old menu_style copy (translated to native tokens) so a
// user's earlier launcher choice still shows; writing the key creates the
// settings.ini value and the stale menu copy is ignored from then on.
// display_mode also benefits: Alt+Enter in game writes menu_style only.
var legacyMenuKeys = map[string]map[string]string{
	"display_mode":       {"windowed": "windowed", "borderless": "borderless"},
	"hdr":                {"0": "off", "1": "on"},
	"ray_reconstruction": {"0": "off", "1": "on"},
	"rr_preset":          {"": "default", "d": "d", "e": "e"},
	"dlss_preset":        {"default": "default", "k": "k", "j": "j", "m": "m", "l": "l"},
	"ray_tracing":        {"hardware": "hardware", "software": "software", "off": "off"},
	"supersampling":      {"0": "off", "1.25": "1.25", "1.5": "1.5", "2": "2"},
}

func (w *Workspace) legacyRaw(s Setting) (string, bool) {
	trans, ok := legacyMenuKeys[s.Key]
	if !ok || w.menuFile == nil || !w.menuFile.Stamp.Exists {
		return "", false
	}
	v, ok := w.menuFile.Value(s.Key)
	if !ok {
		return "", false
	}
	if nv, ok := trans[strings.ToLower(strings.TrimSpace(v))]; ok {
		return nv, true
	}
	return "", false
}

// fileRaw returns the explicit value stored for s. For settings.ini and
// menu_style.ini a missing key, an empty value or `default` means the schema
// default, and unknown tokens are returned as custom values so the UI can show
// them without overwriting them.
func (w *Workspace) fileRaw(s Setting) (string, string) {
	switch s.File {
	case KindSettings:
		if w.settingsFile == nil || !w.settingsFile.Stamp.Exists {
			if v, ok := w.legacyRaw(s); ok {
				return v, "file"
			}
			return "", "default"
		}
		if v, ok := w.settingsFile.Value(s.Key); ok {
			v = strings.TrimSpace(v)
			if v != "" && !strings.EqualFold(v, "default") {
				return v, "file"
			}
		}
		if v, ok := w.legacyRaw(s); ok {
			return v, "file"
		}
		return "", "default"
	case KindMenuStyle:
		if s.Key == "language" && w.settingsFile != nil && w.settingsFile.Stamp.Exists {
			_, inMenu := "", false
			if w.menuFile != nil && w.menuFile.Stamp.Exists {
				_, inMenu = w.menuFile.Value("language")
			}
			if !inMenu {
				if v, ok := w.settingsFile.Value("language"); ok && strings.TrimSpace(v) != "" && !strings.EqualFold(strings.TrimSpace(v), "default") {
					return strings.TrimSpace(v), "file"
				}
			}
		}
		if w.menuFile == nil || !w.menuFile.Stamp.Exists {
			return "", "default"
		}
		if v, ok := w.menuFile.Value(s.Key); ok {
			v = strings.TrimSpace(v)
			if v != "" {
				return v, "file"
			}
		}
		return "", "default"
	case KindDLSS5:
		name := strings.TrimPrefix(s.Key, "dlss5.")
		if w.dlss5File != nil && w.dlss5File.Stamp.Exists {
			if v, ok := w.dlss[name]; ok {
				return v, "file"
			}
		}
		return "", "default"
	case KindControls:
		if w.controlsFile == nil || !w.controlsFile.Stamp.Exists {
			return "", "default"
		}
		keys := append([]string{s.Key}, controlAliases[s.Key]...)
		for _, k := range keys {
			if v, ok := w.controlsFile.Value(k); ok {
				v = strings.TrimSpace(v)
				if v != "" {
					return v, "file"
				}
			}
		}
		return "", "default"
	}
	return "", "default"
}

// envRawFor maps a DARNER_* value to its canonical raw token where Darner's
// env() readers take one (choice text, or the documented numeric forms).
func envRawFor(s Setting, text string) string {
	t := strings.TrimSpace(text)
	for _, ch := range s.Choices {
		if equalFoldASCII(ch.Raw, t) || equalFoldASCII(ch.Label, t) {
			return ch.Raw
		}
	}
	// Darner's env readers accept 0/1 and off/on (or true/false) words for
	// switches; map those to the setting's canonical off/on token.
	switch strings.ToLower(t) {
	case "0", "false", "no":
		for _, ch := range s.Choices {
			if equalFoldASCII(ch.Raw, "off") {
				return ch.Raw
			}
		}
	case "1", "true", "yes":
		for _, ch := range s.Choices {
			if equalFoldASCII(ch.Raw, "on") {
				return ch.Raw
			}
		}
	}
	switch s.Key {
	case "upscaler":
		switch t {
		case "0":
			return "off"
		case "1":
			return "dlss"
		case "2":
			return "fsr"
		case "3":
			return "xess"
		}
	case "frame_generator":
		switch t {
		case "1":
			return "dlss"
		case "2":
			return "fsr"
		}
	case "frame_generation":
		switch t {
		case "0":
			return "off"
		case "1", "2":
			return "2x"
		case "3":
			return "3x"
		case "4":
			return "4x"
		case "5":
			return "5x"
		case "6":
			return "6x"
		}
	case "reflex":
		switch t {
		case "0":
			return "off"
		case "1":
			return "on"
		case "2":
			return "boost"
		}
	case "mlss5.enabled", "dlss5.enabled", "dlss5.mask", "dlss5.ui":
		// no env in Darner
	}
	return ""
}

// Value returns raw and whether an explicit non-default value is present.
func (w *Workspace) Value(key string) (string, bool, error) {
	s, ok := SchemaSetting(key)
	if !ok {
		return "", false, fmt.Errorf("%w: %s", ErrUnknownSetting, key)
	}
	ev, err := w.Effective(key)
	if err != nil {
		return "", false, err
	}
	explicit := ev.Source == "file" || ev.Source == "env"
	_ = s
	return ev.Raw, explicit, nil
}

// Locked reports whether the setting is fixed by an environment variable or
// a menu_style.ini DARNER_* line.
func (w *Workspace) Locked(key string) (bool, string) {
	ev, err := w.Effective(key)
	if err != nil {
		return false, ""
	}
	return ev.Locked, ev.LockedBy
}

func (w *Workspace) validate(key, raw string) (Setting, error) {
	s, ok := SchemaSetting(key)
	if !ok {
		return Setting{}, fmt.Errorf("%w: %s", ErrUnknownSetting, key)
	}
	if !s.ValidRaw(raw) && !(s.File == KindSettings && strings.EqualFold(raw, "default")) {
		return Setting{}, fmt.Errorf("%w: %s = %q", ErrInvalidValue, key, raw)
	}
	if locked, _ := w.Locked(key); locked {
		return Setting{}, fmt.Errorf("%w: %s", ErrLocked, key)
	}
	return s, nil
}

// SetValue writes one schema setting to its file, with backup + optimistic
// lock + atomic replace. It refuses unknown keys, invalid tokens and settings
// locked by env/menu_style. It never creates settings.ini on load; writing a
// setting is an explicit change and creates the file if needed.
func (w *Workspace) SetValue(key, raw string) error {
	return w.SetValues(map[string]string{key: raw})
}

// SetValues writes several settings, batching writes per file (one backup and
// one atomic write per file).
func (w *Workspace) SetValues(values map[string]string) error {
	if len(values) == 0 {
		return nil
	}
	// settings.ini neural_rendering and dlss5.ini enabled are two copies;
	// enabled from dlss5.ini; mirror the toggle so both modes agree and
	// F1/launcher edits stay in sync.
	if v, ok := values["neural_rendering"]; ok {
		if _, has := values["dlss5.enabled"]; !has {
			if v == "on" {
				values["dlss5.enabled"] = "On"
			} else {
				values["dlss5.enabled"] = "Off"
			}
		}
	}
	if v, ok := values["dlss5.enabled"]; ok {
		if _, has := values["neural_rendering"]; !has {
			if v == "On" {
				values["neural_rendering"] = "on"
			} else {
				values["neural_rendering"] = "off"
			}
		}
	}
	// Validate everything first so a locked/invalid item leaves files untouched.
	settingsKeys := map[string]Setting{}
	menuKeys := map[string]Setting{}
	dlssKeys := map[string]Setting{}
	controlsKeys := map[string]Setting{}
	for key, raw := range values {
		s, err := w.validate(key, raw)
		if err != nil {
			return err
		}
		switch s.File {
		case KindSettings:
			settingsKeys[key] = s
		case KindMenuStyle:
			menuKeys[key] = s
		case KindDLSS5:
			dlssKeys[key] = s
		case KindControls:
			controlsKeys[key] = s
		default:
			return fmt.Errorf("%w: %s 写入文件类型不支持", ErrUnknownSetting, key)
		}
	}
	// Refuse before touching any file when a needed file is unlocated, so
	// a multi-file batch never applies partially for that reason.
	if len(settingsKeys) > 0 && (w.settingsFile == nil || w.settingsFile.Path == "") {
		return errors.New("未定位 settings.ini")
	}
	if len(menuKeys) > 0 && (w.menuFile == nil || w.menuFile.Path == "") {
		return errors.New("未定位 menu_style.ini")
	}
	if len(dlssKeys) > 0 && (w.dlss5File == nil || w.dlss5File.Path == "") {
		return errors.New("未定位 dlss5.ini")
	}
	if len(controlsKeys) > 0 && (w.controlsFile == nil || w.controlsFile.Path == "") {
		return errors.New("未定位 controls.ini")
	}
	// Apply settings.ini batch.
	if len(settingsKeys) > 0 {
		if w.settingsFile == nil || w.settingsFile.Path == "" {
			return errors.New("未定位 settings.ini")
		}
		for key, s := range settingsKeys {
			w.settingsFile.Set(key, values[key], s.Section)
		}
		if err := w.settingsFile.Save(); err != nil {
			_ = w.reloadSettingsOnly()
			return err
		}
	}
	// Apply menu_style.ini batch.
	if len(menuKeys) > 0 {
		if w.menuFile == nil || w.menuFile.Path == "" {
			return errors.New("未定位 menu_style.ini")
		}
		for key, s := range menuKeys {
			w.menuFile.Set(key, values[key], s.Section)
		}
		if err := w.menuFile.Save(); err != nil {
			_ = w.reloadMenuOnly()
			return err
		}
		// Refresh menu_style DARNER_* lines (they can lock items).
		w.refreshMenuVars()
	}
	// Apply dlss5.ini as one canonical nine-row file, matching neural.rs.
	if len(dlssKeys) > 0 {
		if w.dlss5File == nil || w.dlss5File.Path == "" {
			return errors.New("未定位 dlss5.ini")
		}
		next := make(map[string]string, len(w.dlss))
		for k, v := range w.dlss {
			next[k] = v
		}
		for key, s := range dlssKeys {
			next[strings.TrimPrefix(s.Key, "dlss5.")] = values[key]
		}
		data := RenderDLSS5(next)
		stamp, err := WriteFileChecked(w.Paths.DLSS5File, data, w.dlss5File.Stamp, true)
		if err != nil {
			_ = w.reloadDLSSOnly()
			return err
		}
		w.dlss = next
		w.dlss5File.Stamp = stamp
	}
	if len(controlsKeys) > 0 {
		if w.controlsFile == nil || w.controlsFile.Path == "" {
			return errors.New("未定位 controls.ini")
		}
		for key, s := range controlsKeys {
			w.controlsFile.SetControls(key, values[key], controlAliases[s.Key])
		}
		if err := w.controlsFile.Save(); err != nil {
			_ = w.reloadControlsOnly()
			return err
		}
	}
	return nil
}

func (w *Workspace) reloadSettingsOnly() error {
	f, err := LoadINIFile(w.Paths.SettingsFile, KindSettings)
	if err != nil {
		return err
	}
	w.settingsFile = f
	return nil
}

func (w *Workspace) reloadMenuOnly() error {
	f, err := LoadINIFile(w.Paths.MenuStyleFile, KindMenuStyle)
	if err != nil {
		return err
	}
	w.menuFile = f
	w.refreshMenuVars()
	return nil
}

func (w *Workspace) reloadDLSSOnly() error {
	f, err := LoadINIFile(w.Paths.DLSS5File, KindDLSS5)
	if err != nil {
		return err
	}
	w.dlss5File = f
	w.dlss = DefaultDLSS5()
	if f.Stamp.Exists {
		for _, e := range f.Entries() {
			s, ok := SchemaSetting("dlss5." + e.Key)
			if !ok {
				continue
			}
			if c, ok := s.Choice(e.Value); ok {
				w.dlss[e.Key] = c.Raw
			}
		}
	}
	return nil
}

func (w *Workspace) reloadControlsOnly() error {
	path := w.Paths.ControlsEffective
	if path == "" {
		path = w.Paths.ControlsIni
	}
	if path == "" && w.Paths.DarnerDir != "" {
		path = joinPath(w.Paths.DarnerDir, ControlsFileName)
	}
	f, err := LoadINIFile(path, KindControls)
	if err != nil {
		return err
	}
	w.controlsFile = f
	return nil
}

func (w *Workspace) refreshMenuVars() {
	w.menuVars = map[string]string{}
	if w.menuFile == nil || !w.menuFile.Stamp.Exists {
		return
	}
	for _, e := range w.menuFile.Entries() {
		if isMenuVarName(e.Key) && strings.TrimSpace(e.Value) != "" {
			w.menuVars[e.Key] = strings.TrimSpace(e.Value)
		}
	}
}

// MenuVars returns the DARNER_* lines kept in menu_style.ini.
func (w *Workspace) MenuVars() map[string]string {
	out := make(map[string]string, len(w.menuVars))
	for k, v := range w.menuVars {
		out[k] = v
	}
	return out
}

// DLSS5Values returns a copy of the nine DLSS 5 values.
func (w *Workspace) DLSS5Values() map[string]string {
	out := make(map[string]string, len(w.dlss))
	for k, v := range w.dlss {
		out[k] = v
	}
	return out
}
