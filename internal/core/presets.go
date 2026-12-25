package core

import (
	"fmt"
	"sort"
)

// Preset is one launcher-recommended VRAM profile. These are darner-dina's own
// suggestions based on community benchmarks, not Darner's own logic (Darner's
// rig::recommend is separate).
type Preset struct {
	ID    string
	Name  string
	Desc1 string
	Desc2 string
	// Values maps schema keys to raw ini tokens; only common keys are touched.
	Values map[string]string
}

// Presets are the four VRAM recommendations shown on the overview page.
var Presets = []Preset{
	{
		ID: "8", Name: "8 GB", Desc1: "Series S · 性能档超分", Desc2: "关帧生成",
		Values: map[string]string{
			"console":          "series-s",
			"upscaler":         "dlss",
			"upscaler_mode":    "performance",
			"frame_generation": "off",
			"texture_detail":   "1 level down",
		},
	},
	{
		ID: "12", Name: "12 GB", Desc1: "Series X · 平衡档超分", Desc2: "帧生成 2×",
		Values: map[string]string{
			"console":          "series-x",
			"upscaler":         "dlss",
			"upscaler_mode":    "balanced",
			"frame_generation": "2x",
			"texture_detail":   "full",
		},
	},
	{
		ID: "16", Name: "16 GB", Desc1: "Series X · 质量档超分", Desc2: "帧生成 2×",
		Values: map[string]string{
			"console":          "series-x",
			"upscaler":         "dlss",
			"upscaler_mode":    "quality",
			"frame_generation": "2x",
			"texture_detail":   "full",
		},
	},
	{
		ID: "24", Name: "24 GB +", Desc1: "Series X · DLAA", Desc2: "帧生成 3× 起",
		Values: map[string]string{
			"console":          "series-x",
			"upscaler":         "dlss",
			"upscaler_mode":    "native",
			"frame_generation": "3x",
			"texture_detail":   "full",
		},
	},
}

// PresetByID finds a preset.
func PresetByID(id string) (Preset, bool) {
	for _, p := range Presets {
		if p.ID == id {
			return p, true
		}
	}
	return Preset{}, false
}

// ApplyPreset writes the preset's subset, skipping settings locked by an
// environment variable or menu_style DARNER_* line. Each touched file gets one
// .bak backup (the pre-write file) and one atomic write. Clicking a preset is
// an explicit change, so this may create settings.ini/menu_style.ini if absent.
func ApplyPreset(paths Paths, env Env, id string) (applied, skipped []string, err error) {
	p, ok := PresetByID(id)
	if !ok {
		return nil, nil, fmt.Errorf("未知预设：%s", id)
	}
	ws, err := LoadWorkspace(paths, env)
	if err != nil {
		return nil, nil, err
	}
	vals := map[string]string{}
	keys := make([]string, 0, len(p.Values))
	for k := range p.Values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		ev, err := ws.Effective(key)
		if err != nil {
			return nil, nil, err
		}
		if ev.Locked {
			skipped = append(skipped, key)
			continue
		}
		vals[key] = p.Values[key]
		applied = append(applied, key)
	}
	if len(vals) > 0 {
		if err := ws.SetValues(vals); err != nil {
			return nil, skipped, err
		}
	}
	return applied, skipped, nil
}

// MatchPreset returns the index of the preset whose values all match the
// current effective values, or -1 when none does.
func MatchPreset(paths Paths, env Env) int {
	ws, err := LoadWorkspace(paths, env)
	if err != nil {
		return -1
	}
	for i, p := range Presets {
		match := true
		for key, want := range p.Values {
			ev, err := ws.Effective(key)
			if err != nil || ev.Raw != want {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

// ResetGraphicsDefaults restores the graphics page's schema subset to schema
// defaults, writing only files that already exist (it never creates
// settings.ini just to reset). Locked settings are skipped.
func ResetGraphicsDefaults(paths Paths, env Env) error {
	ws, err := LoadWorkspace(paths, env)
	if err != nil {
		return err
	}
	vals := map[string]string{}
	for _, s := range SettingsByPage(PageGraphics) {
		ev, err := ws.Effective(s.Key)
		if err != nil || ev.Locked {
			continue
		}
		switch s.File {
		case KindSettings:
			if !ws.SettingsFileExists() {
				continue
			}
		case KindMenuStyle:
			if ws.menuFile == nil || !ws.menuFile.Stamp.Exists {
				continue
			}
		case KindDLSS5:
			if ws.dlss5File == nil || !ws.dlss5File.Stamp.Exists {
				continue
			}
		}
		vals[s.Key] = s.Default
	}
	if len(vals) == 0 {
		return nil
	}
	return ws.SetValues(vals)
}
