package ui

import (
	"encoding/json"
	"errors"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"os"
	"path/filepath"

	"github.com/cycocyco/darner-dina/internal/core"
)

func launcherDataDir(env core.Env, base string) (string, error) {
	cfgPath, err := core.ConfigPath(env, base)
	if err != nil {
		return "", err
	}
	return filepath.Dir(cfgPath), nil
}

// loadDisableAllMods reads the launcher-wide "disable all mods" toggle from
// <launcher config dir>/config.json. The field is merged into config.json by
// the UI layer because core.LauncherConfig (internal/core) is off-limits;
// core.LoadConfig ignores unknown JSON fields.
func (a *App) loadDisableAllMods() bool {
	path, err := core.ConfigPath(a.env, a.base)
	if err != nil {
		return false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return false
	}
	raw, ok := m["disable_all_mods"]
	if !ok {
		return false
	}
	var on bool
	if err := json.Unmarshal(raw, &on); err != nil {
		return false
	}
	return on
}

// mergeDisableAllModsIntoConfig preserves core's fields in config.json and
// writes the UI-only disable_all_mods key beside them. core.SaveConfig drops
// unknown fields, so every launcher config save re-applies this key.
func (a *App) mergeDisableAllModsIntoConfig() {
	path, err := core.ConfigPath(a.env, a.base)
	if err != nil {
		a.setMessage(i18n.T("无法确定启动器配置目录。"))
		return
	}
	m := map[string]json.RawMessage{}
	if b, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(b, &m); err != nil {
			m = map[string]json.RawMessage{}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		a.setMessage(i18n.T("读取启动器配置失败：") + err.Error())
		return
	}
	if a.disableAllMods {
		m["disable_all_mods"] = json.RawMessage("true")
	} else {
		delete(m, "disable_all_mods")
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		a.setMessage(i18n.T("保存启动器配置失败：") + err.Error())
		return
	}
	data = append(data, '\n')
	if err := writeFileAtomic(path, data, 0o644); err != nil {
		a.setMessage(i18n.T("保存启动器配置失败：") + err.Error())
	}
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".darner-dina-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(name)
	}
	if err := tmp.Chmod(perm); err != nil {
		cleanup()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}
