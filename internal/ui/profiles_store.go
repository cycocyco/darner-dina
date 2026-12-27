package ui

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/cycocyco/darner-dina/internal/core"
	"github.com/cycocyco/darner-dina/internal/profile"
)

const (
	profileBackupDirName = ".pre-apply"
	profileBackupKeep    = 5
	profileIniSuffix     = ".ini"
)

// profileEntry is one row of the profile library: either a read-only builtin
// from internal/profile or a file in <launcher data dir>/profiles/<id>.ini.
// Library file names use a stable ID; the display name lives in metadata.
type profileEntry struct {
	ID       string
	Source   string // 本地 / 导入 / 内置
	FilePath string
	Profile  *profile.Profile
	Builtin  bool
}

func (e profileEntry) DisplayName() string {
	if e.Profile != nil {
		if n := strings.TrimSpace(e.Profile.Meta.Name); n != "" {
			return n
		}
	}
	if e.ID != "" {
		return e.ID
	}
	return i18n.T("未命名方案")
}

type profileChange struct {
	Kind    string // "schema" or "controller"
	Section string
	Key     string
	Label   string
	Current string
	Target  string
}

type profileDiff struct {
	Changes       []profileChange
	Same          int
	Skipped       []string
	Ignored       []string
	DLSS5Included bool
}

func (d profileDiff) Summary() string {
	if len(d.Changes) == 0 {
		return i18n.T("与当前配置一致，没有需要修改的项")
	}
	s := fmt.Sprintf(i18n.T("将修改 %d 项设置"), len(d.Changes))
	if d.Same > 0 {
		s += fmt.Sprintf(i18n.T("（%d 项已一致）"), d.Same)
	}
	return s
}

func profilesDirFor(env core.Env, base string) (string, error) {
	dir, err := launcherDataDir(env, base)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "profiles"), nil
}

func (a *App) profilesDir() (string, error) {
	return profilesDirFor(a.env, a.base)
}

// loadProfileLibrary reads the builtin profiles and the user library. Hidden
// entries (the .pre-apply backup folder) are skipped.
func loadProfileLibrary(env core.Env, base string) ([]profileEntry, error) {
	var builtins []profileEntry
	for i, p := range profile.BuiltinProfiles() {
		builtins = append(builtins, profileEntry{
			ID:      fmt.Sprintf("builtin-%d", i),
			Source:  i18n.T("内置"),
			Profile: p,
			Builtin: true,
		})
	}
	dir, err := profilesDirFor(env, base)
	if err != nil {
		return builtins, err
	}
	items, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return builtins, nil
		}
		return builtins, err
	}
	var user []profileEntry
	for _, de := range items {
		if de.IsDir() || strings.HasPrefix(de.Name(), ".") {
			continue
		}
		if !strings.HasSuffix(strings.ToLower(de.Name()), profileIniSuffix) {
			continue
		}
		path := filepath.Join(dir, de.Name())
		if info, err := de.Info(); err != nil || info.Size() > profile.MaxImportSize {
			continue
		}
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		p, err := profile.Parse(b)
		if err != nil {
			continue
		}
		id := strings.TrimSuffix(de.Name(), filepath.Ext(de.Name()))
		src := i18n.T("本地")
		if strings.HasPrefix(id, "imported-") {
			src = i18n.T("导入")
		}
		user = append(user, profileEntry{ID: id, Source: src, FilePath: path, Profile: p})
	}
	sort.SliceStable(user, func(i, j int) bool {
		ci, cj := user[i].Profile.Meta.CreatedAt, user[j].Profile.Meta.CreatedAt
		if ci != cj {
			return ci > cj
		}
		return user[i].ID > user[j].ID
	})
	return append(builtins, user...), nil
}

func (a *App) libraryEntries() []profileEntry {
	entries, err := loadProfileLibrary(a.env, a.base)
	if err != nil {
		a.setMessage(i18n.T("读取方案库失败：") + err.Error())
	}
	return entries
}

func newProfileID(prefix string) string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return prefix + time.Now().Format("20060102-150405") + "-" + hex.EncodeToString(b[:])
}

func sanitizeMetaValue(s string) string {
	r := strings.NewReplacer(";", "", "#", "", "[", "", "]", "", "\n", " ", "\r", " ")
	return strings.TrimSpace(r.Replace(s))
}

func sanitizeProfileMeta(p *profile.Profile) {
	if p == nil {
		return
	}
	p.Meta.Name = sanitizeMetaValue(p.Meta.Name)
	p.Meta.Author = sanitizeMetaValue(p.Meta.Author)
	p.Meta.GPU = sanitizeMetaValue(p.Meta.GPU)
	p.Meta.DarnerVersion = sanitizeMetaValue(p.Meta.DarnerVersion)
	p.Meta.CreatedAt = sanitizeMetaValue(p.Meta.CreatedAt)
	p.Meta.Note = sanitizeMetaValue(p.Meta.Note)
}

// saveProfileToLibrary writes p to the profile library under a stable ID.
// existingID != "" overwrites that entry (used when confirming a duplicate
// name); otherwise a new ID is generated.
func saveProfileToLibrary(env core.Env, base string, p *profile.Profile, imported bool, existingID string) (profileEntry, error) {
	if p == nil {
		return profileEntry{}, errors.New(i18n.T("方案为空"))
	}
	if existingID != "" && (strings.HasPrefix(existingID, "builtin-") || strings.ContainsAny(existingID, `/\`)) {
		return profileEntry{}, errors.New(i18n.T("不能覆盖内置方案"))
	}
	now := time.Now()
	if strings.TrimSpace(p.Meta.CreatedAt) == "" {
		p.Meta.CreatedAt = now.Format(time.RFC3339)
	}
	sanitizeProfileMeta(p)
	data, err := p.Serialize()
	if err != nil {
		return profileEntry{}, err
	}
	dir, err := profilesDirFor(env, base)
	if err != nil {
		return profileEntry{}, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return profileEntry{}, err
	}
	id := existingID
	if id == "" {
		prefix := "local-"
		if imported {
			prefix = "imported-"
		}
		for i := 0; i < 8; i++ {
			id = newProfileID(prefix)
			if _, err := os.Stat(filepath.Join(dir, id+profileIniSuffix)); errors.Is(err, os.ErrNotExist) {
				break
			}
		}
	}
	path := filepath.Join(dir, id+profileIniSuffix)
	if err := writeFileAtomic(path, data, 0o644); err != nil {
		return profileEntry{}, err
	}
	src := i18n.T("本地")
	if imported || strings.HasPrefix(id, "imported-") {
		src = i18n.T("导入")
	}
	return profileEntry{ID: id, Source: src, FilePath: path, Profile: p}, nil
}

func deleteProfileEntry(env core.Env, base string, entry profileEntry) error {
	if entry.Builtin {
		return errors.New(i18n.T("内置方案不能删除"))
	}
	dir, err := profilesDirFor(env, base)
	if err != nil {
		return err
	}
	path := entry.FilePath
	if path == "" {
		path = filepath.Join(dir, entry.ID+profileIniSuffix)
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if absPath != absDir && !strings.HasPrefix(absPath, absDir+string(os.PathSeparator)) {
		return errors.New(i18n.T("拒绝删除方案库目录以外的文件"))
	}
	if err := os.Remove(absPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// backupBeforeApply stores a snapshot in the hidden .pre-apply directory and
// keeps only the newest profileBackupKeep files.
func backupBeforeApply(env core.Env, base string, p *profile.Profile) error {
	if p == nil {
		return errors.New(i18n.T("备份方案为空"))
	}
	sanitizeProfileMeta(p)
	data, err := p.Serialize()
	if err != nil {
		return err
	}
	dir, err := profilesDirFor(env, base)
	if err != nil {
		return err
	}
	backupDir := filepath.Join(dir, profileBackupDirName)
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return err
	}
	var rnd [4]byte
	_, _ = rand.Read(rnd[:])
	name := "preapply-" + time.Now().Format("20060102-150405") + "-" + hex.EncodeToString(rnd[:]) + profileIniSuffix
	if err := writeFileAtomic(filepath.Join(backupDir, name), data, 0o644); err != nil {
		return err
	}
	items, err := os.ReadDir(backupDir)
	if err != nil {
		return nil
	}
	type fileInfo struct {
		path string
		mod  time.Time
		name string
	}
	var files []fileInfo
	for _, de := range items {
		if de.IsDir() || !strings.HasSuffix(strings.ToLower(de.Name()), profileIniSuffix) {
			continue
		}
		info, err := de.Info()
		if err != nil {
			continue
		}
		files = append(files, fileInfo{path: filepath.Join(backupDir, de.Name()), mod: info.ModTime(), name: de.Name()})
	}
	sort.SliceStable(files, func(i, j int) bool {
		if !files[i].mod.Equal(files[j].mod) {
			return files[i].mod.After(files[j].mod)
		}
		return files[i].name > files[j].name
	})
	for i := profileBackupKeep; i < len(files); i++ {
		_ = os.Remove(files[i].path)
	}
	return nil
}

func sectionForFile(kind core.FileKind) string {
	switch kind {
	case core.KindSettings:
		return "settings"
	case core.KindMenuStyle:
		return "menu"
	case core.KindControls:
		return "controls"
	default:
		return ""
	}
}

// excludedProfileKey mirrors Darner share.rs excluded(): machine-specific
// keys (folders, paths, DLLs, devices, memory budgets) never go in profiles.
func excludedProfileKey(key string) bool {
	k := strings.ToLower(strings.TrimSpace(key))
	if k == "stream_budget" || k == "card_budget" {
		return true
	}
	if strings.HasSuffix(k, "_dir") || strings.HasSuffix(k, "_id") {
		return true
	}
	for _, w := range []string{"path", "folder", "dll", "device", "guid", "serial"} {
		if strings.Contains(k, w) {
			return true
		}
	}
	return false
}

func looksLikePathValue(v string) bool {
	return strings.Contains(v, `:\`) || strings.Contains(v, ":/") ||
		strings.HasPrefix(v, `\\`) || strings.HasPrefix(v, "/") || strings.Contains(v, `\`)
}

func validControllerKey(k string) bool {
	if len(k) <= 5 || len(k) > 128 {
		return false
	}
	low := strings.ToLower(k)
	if !strings.HasPrefix(low, "bind_") && !strings.HasPrefix(low, "macro_") {
		return false
	}
	for i := 0; i < len(k); i++ {
		c := k[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' {
			continue
		}
		return false
	}
	return true
}

func validControllerValue(v string) bool {
	if v == "" || len(v) > 256 {
		return false
	}
	if looksLikePathValue(v) || strings.ContainsAny(v, "\n\r;#[]") {
		return false
	}
	return true
}

func renamedProfileKey(k string) (string, bool) {
	for _, r := range core.RenamedKeys {
		if strings.EqualFold(r.Old, k) {
			return r.New, true
		}
	}
	return "", false
}

type profileSections map[string]map[string]string

func normalizeProfileSections(p *profile.Profile) profileSections {
	out := profileSections{"settings": {}, "menu": {}, "controls": {}, "controller": {}}
	if p == nil {
		return out
	}
	for sec, kv := range p.Sections {
		if _, ok := out[sec]; !ok {
			continue
		}
		for k, v := range kv {
			key := strings.ToLower(strings.TrimSpace(k))
			if key == "" {
				continue
			}
			out[sec][key] = strings.TrimSpace(v)
		}
	}
	for old, newKey := range func() map[string]string {
		m := map[string]string{}
		for _, r := range core.RenamedKeys {
			m[strings.ToLower(r.Old)] = strings.ToLower(r.New)
		}
		return m
	}() {
		if v, ok := out["settings"][old]; ok {
			if _, has := out["settings"][newKey]; !has {
				out["settings"][newKey] = v
			}
			delete(out["settings"], old)
		}
	}
	return out
}

func normalizeTargetValue(s core.Setting, val string) (string, bool) {
	v := strings.TrimSpace(val)
	if s.File == core.KindSettings && strings.EqualFold(v, "default") {
		return "default", true
	}
	if c, ok := s.Choice(v); ok {
		return c.Raw, true
	}
	return "", false
}

// diffProfile compares a profile against the current effective values
// (including environment-variable overrides) and returns the changes that
// would be applied, plus skipped/ignored keys.
func diffProfile(ws *core.Workspace, paths core.Paths, p *profile.Profile) profileDiff {
	var d profileDiff
	if p == nil || ws == nil {
		return d
	}
	norm := normalizeProfileSections(p)
	matched := map[string]bool{}
	for _, s := range core.Schema {
		if s.File == core.KindDLSS5 {
			continue
		}
		sec := sectionForFile(s.File)
		if sec == "" {
			continue
		}
		val, ok := norm[sec][s.Key]
		if !ok {
			continue
		}
		matched[sec+"\x00"+s.Key] = true
		if excludedProfileKey(s.Key) {
			d.Skipped = append(d.Skipped, s.Key+i18n.T("：机器相关项，不导入"))
			continue
		}
		if looksLikePathValue(val) {
			d.Skipped = append(d.Skipped, s.Key+i18n.T("：值是路径，不导入"))
			continue
		}
		target, ok := normalizeTargetValue(s, val)
		if !ok {
			d.Skipped = append(d.Skipped, fmt.Sprintf(i18n.T("%s：值 %q 不在可选范围"), s.Key, val))
			continue
		}
		ev, err := ws.Effective(s.Key)
		if err != nil {
			d.Skipped = append(d.Skipped, s.Key+"："+err.Error())
			continue
		}
		if ev.Locked {
			d.Skipped = append(d.Skipped, fmt.Sprintf(i18n.T("%s：由 %s 固定，跳过"), s.Key, ev.LockedBy))
			continue
		}
		if strings.EqualFold(strings.TrimSpace(ev.Raw), target) {
			d.Same++
			continue
		}
		d.Changes = append(d.Changes, profileChange{
			Kind: "schema", Section: sec, Key: s.Key, Label: s.LabelText(),
			Current: ev.Raw, Target: target,
		})
	}

	// Key-binding rows ([controls] move_up = W, ...): not schema items,
	// applied for real through core.ApplyControlBindings.
	currentBinds := ws.ReadControlBindings()
	bindKeys := make([]string, 0, len(norm["controls"]))
	for k := range norm["controls"] {
		if core.IsControlBindKey(k) {
			bindKeys = append(bindKeys, k)
		}
	}
	sort.Strings(bindKeys)
	for _, k := range bindKeys {
		matched["controls\x00"+k] = true
		target, ok := core.CleanControlBinding(norm["controls"][k])
		if !ok {
			d.Skipped = append(d.Skipped, fmt.Sprintf(i18n.T("controls.%s：值 %q 不是有效按键，跳过"), k, norm["controls"][k]))
			continue
		}
		cur := currentBinds[k]
		if clean, ok := core.CleanControlBinding(cur); ok {
			cur = clean
		}
		if strings.EqualFold(cur, target) {
			d.Same++
			continue
		}
		d.Changes = append(d.Changes, profileChange{
			Kind: "binding", Section: "controls", Key: k, Label: i18n.T("按键绑定 · ") + k,
			Current: cur, Target: target,
		})
	}

	// Unknown keys in the official sections are ignored, as F1 does.
	for _, sec := range []string{"settings", "menu", "controls"} {
		keys := make([]string, 0, len(norm[sec]))
		for k := range norm[sec] {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if matched[sec+"\x00"+k] {
				continue
			}
			if sec == "menu" && k == "style" {
				continue
			}
			d.Ignored = append(d.Ignored, sec+"."+k)
		}
	}

	// DLSS 5 section.
	if p.DLSS5 != nil {
		d.DLSS5Included = true
		dl := map[string]string{}
		for k, v := range p.DLSS5 {
			dl[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
		}
		seen := map[string]bool{}
		for _, k := range core.DLSS5Keys {
			seen[k] = true
			val, ok := dl[k]
			if !ok {
				continue
			}
			key := "dlss5." + k
			s, ok := core.SchemaSetting(key)
			if !ok {
				continue
			}
			if looksLikePathValue(val) {
				d.Skipped = append(d.Skipped, key+i18n.T("：值是路径，不导入"))
				continue
			}
			target, ok := normalizeTargetValue(s, val)
			if !ok {
				d.Skipped = append(d.Skipped, fmt.Sprintf(i18n.T("%s：值 %q 不在可选范围"), key, val))
				continue
			}
			ev, err := ws.Effective(key)
			if err != nil {
				d.Skipped = append(d.Skipped, key+"："+err.Error())
				continue
			}
			if ev.Locked {
				d.Skipped = append(d.Skipped, fmt.Sprintf(i18n.T("%s：由 %s 固定，跳过"), key, ev.LockedBy))
				continue
			}
			if strings.EqualFold(strings.TrimSpace(ev.Raw), target) {
				d.Same++
				continue
			}
			d.Changes = append(d.Changes, profileChange{
				Kind: "schema", Section: "dlss5", Key: key, Label: s.LabelText(),
				Current: ev.Raw, Target: target,
			})
		}
		for k := range dl {
			if !seen[k] {
				d.Ignored = append(d.Ignored, "dlss5."+k)
			}
		}
	}

	// Controller bindings ([controller] in settings.ini).
	ctrl := norm["controller"]
	if len(ctrl) > 0 {
		current := readControllerEntries(paths.SettingsFile)
		keys := make([]string, 0, len(ctrl))
		for k := range ctrl {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			v := strings.TrimSpace(ctrl[k])
			if excludedProfileKey(k) || looksLikePathValue(v) || !validControllerKey(k) || !validControllerValue(v) {
				d.Skipped = append(d.Skipped, "controller."+k+i18n.T("：不支持或机器相关的条目"))
				continue
			}
			cur := current[k]
			if cur == v {
				d.Same++
				continue
			}
			d.Changes = append(d.Changes, profileChange{
				Kind: "controller", Section: "controller", Key: k, Label: i18n.T("控制器 · ") + k,
				Current: cur, Target: v,
			})
		}
	}
	return d
}

// applyProfileDiff writes only the differences (schema values through the
// workspace writer, controller bindings through settings.ini's [controller]).
func applyProfileDiff(ws *core.Workspace, paths core.Paths, d profileDiff) (int, error) {
	if ws == nil {
		return 0, errors.New(i18n.T("当前配置尚未加载"))
	}
	vals := map[string]string{}
	type ctrlKV struct{ k, v string }
	var ctrls []ctrlKV
	binds := map[string]string{}
	for _, c := range d.Changes {
		switch c.Kind {
		case "controller":
			ctrls = append(ctrls, ctrlKV{c.Key, c.Target})
		case "binding":
			binds[c.Key] = c.Target
		default:
			vals[c.Key] = c.Target
		}
	}
	applied := 0
	if len(vals) > 0 {
		if err := ws.SetValues(vals); err != nil {
			return 0, err
		}
		applied += len(vals)
	}
	if len(binds) > 0 {
		profileName := vals["profile"]
		if profileName == "" {
			if ev, err := ws.Effective("profile"); err == nil {
				profileName = ev.Raw
			}
		}
		n, skipped, err := ws.ApplyControlBindings(profileName, binds)
		applied += n
		if err != nil {
			return applied, err
		}
		if len(skipped) > 0 {
			return applied, fmt.Errorf(i18n.T("部分按键绑定未应用：%s"), strings.Join(skipped, "；"))
		}
	}
	if len(ctrls) > 0 {
		if paths.SettingsFile == "" {
			return applied, errors.New(i18n.T("未定位 settings.ini，无法写入控制器绑定"))
		}
		f, err := core.LoadINIFile(paths.SettingsFile, core.KindSettings)
		if err != nil {
			return applied, err
		}
		for _, c := range ctrls {
			f.Set(c.k, c.v, "controller")
		}
		if err := f.Save(); err != nil {
			return applied, err
		}
		applied += len(ctrls)
	}
	return applied, nil
}

// snapshotCurrentProfile captures the launcher's editable schema subset plus
// DLSS 5's nine values and controller bindings as a profile.
func snapshotCurrentProfile(ws *core.Workspace, meta profile.Metadata) (*profile.Profile, error) {
	if ws == nil {
		return nil, errors.New(i18n.T("当前配置尚未加载"))
	}
	if strings.TrimSpace(meta.CreatedAt) == "" {
		meta.CreatedAt = time.Now().Format(time.RFC3339)
	}
	p := &profile.Profile{Meta: meta, Sections: map[string]map[string]string{}}
	set := func(sec, key, val string) {
		if val == "" {
			return
		}
		if p.Sections[sec] == nil {
			p.Sections[sec] = map[string]string{}
		}
		p.Sections[sec][key] = val
	}
	for _, s := range core.Schema {
		if s.File == core.KindDLSS5 {
			continue
		}
		sec := sectionForFile(s.File)
		if sec == "" || excludedProfileKey(s.Key) {
			continue
		}
		ev, err := ws.Effective(s.Key)
		if err != nil {
			continue
		}
		val := strings.TrimSpace(ev.Raw)
		if looksLikePathValue(val) {
			continue
		}
		set(sec, s.Key, val)
	}
	// Key bindings are exported only for the Custom/Darner control
	// profiles, mirroring Darner's share.rs.
	if ev, err := ws.Effective("profile"); err == nil {
		name := strings.ToLower(strings.TrimSpace(ev.Raw))
		if name == "custom" || name == "darner" {
			for k, v := range ws.ReadControlBindings() {
				set("controls", k, v)
			}
		}
	}
	for k, v := range readControllerEntries(ws.Paths.SettingsFile) {
		if validControllerKey(k) && validControllerValue(v) {
			set("controller", k, v)
		}
	}
	if dl := ws.DLSS5Values(); len(dl) > 0 {
		p.DLSS5 = map[string]string{}
		for k, v := range dl {
			p.DLSS5[k] = v
		}
	}
	return p, nil
}

// prepareImportedProfile parses an imported file after stripping inline
// comments the way Darner's share.rs parser does (F1 exports include labels
// after `;` on control binding rows).
func prepareImportedProfile(data []byte) (*profile.Profile, error) {
	if len(data) > profile.MaxImportSize {
		return nil, profile.ErrTooLarge
	}
	text := core.DecodeText(data)
	var b strings.Builder
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSuffix(raw, "\r")
		if i := strings.IndexAny(line, ";#"); i >= 0 {
			line = line[:i]
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return profile.Parse([]byte(b.String()))
}

func profileErrorText(err error) string {
	switch {
	case errors.Is(err, profile.ErrTooLarge):
		return i18n.T("文件超过 1 MiB 的导入上限")
	case errors.Is(err, profile.ErrBadHeader):
		return i18n.T("缺少 [darner-settings] 头，不是 Darner 导出的配置文件")
	case errors.Is(err, profile.ErrBadFormat):
		return i18n.T("format 不是 darner-settings")
	case errors.Is(err, profile.ErrBadVersion):
		return i18n.T("不支持的方案版本（仅支持 version = 1）")
	case errors.Is(err, profile.ErrBadMetadata):
		return i18n.T("方案元数据包含非法字符（; # [ ] 或换行）")
	default:
		return err.Error()
	}
}

func validateProfileName(name string) error {
	n := strings.TrimSpace(name)
	if n == "" {
		return errors.New(i18n.T("方案名称不能为空"))
	}
	if len([]rune(n)) > 60 {
		return errors.New(i18n.T("方案名称不能超过 60 个字符"))
	}
	if strings.ContainsAny(n, ";\n\r[]#") {
		return errors.New(i18n.T("方案名称不能包含 ; # [ ] 或换行"))
	}
	return nil
}

func parseKVLine(line string) (key, value string, ok bool) {
	t := strings.TrimSpace(line)
	if t == "" || strings.HasPrefix(t, ";") || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "[") {
		return "", "", false
	}
	eq := strings.IndexByte(t, '=')
	if eq < 0 {
		return "", "", false
	}
	key = strings.TrimSpace(t[:eq])
	rest := t[eq+1:]
	if i := strings.IndexAny(rest, ";#"); i >= 0 {
		rest = rest[:i]
	}
	return key, strings.TrimSpace(rest), true
}

// readControllerEntries reads the [controller] section of settings.ini
// (controller button bindings, chords and macros).
func readControllerEntries(settingsPath string) map[string]string {
	out := map[string]string{}
	if settingsPath == "" {
		return out
	}
	f, err := core.LoadINIFile(settingsPath, core.KindSettings)
	if err != nil || f == nil || !f.Stamp.Exists {
		return out
	}
	inController := false
	for _, line := range f.Lines {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
			name := strings.TrimSpace(t[1 : len(t)-1])
			inController = strings.EqualFold(name, "controller")
			continue
		}
		if !inController {
			continue
		}
		if k, v, ok := parseKVLine(line); ok {
			out[strings.ToLower(k)] = v
		}
	}
	return out
}
