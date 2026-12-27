package core

import (
	"fmt"
	"github.com/cycocyco/darner-dina/internal/i18n"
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
// The upscaler itself is deliberately not written: the launcher has no GPU
// vendor detection, so forcing DLSS would break AMD/Intel users. Only the
// upscaler tier is set; the user's current upscaler choice is kept.
// Density values use Darner's DENSITY_SCALE tokens; draw_distance uses its
// own 20%-150% steps (65% is not a legal step, so the 8 GB tier uses 60%).
var Presets = []Preset{
	{
		ID: "8", Name: "8 GB", Desc1: "低配流畅优先", Desc2: "绘制 60% · 人车流量 50% · 关光追与帧生成",
		Values: map[string]string{
			"console":          "series-s",
			"upscaler_mode":    "performance",
			"frame_generation": "off",
			"texture_detail":   "1 level down",
			"draw_distance":    "60%",
			"traffic_density":  "50%",
			"crowd_density":    "50%",
			"ray_tracing":      "off",
			"rrb":              "1",
		},
	},
	{
		ID: "12", Name: "12 GB", Desc1: "中配均衡", Desc2: "绘制 80% · 人车流量 75% · 软件光追 · 帧生成 2×",
		Values: map[string]string{
			"console":          "series-x",
			"upscaler_mode":    "balanced",
			"frame_generation": "2x",
			"texture_detail":   "full",
			"draw_distance":    "80%",
			"traffic_density":  "75%",
			"crowd_density":    "75%",
			"ray_tracing":      "software",
			"rrb":              "0",
		},
	},
	{
		ID: "16", Name: "16 GB", Desc1: "高配画质优先", Desc2: "绘制与人车流量 100% · 硬件光追 · 帧生成 2×",
		Values: map[string]string{
			"console":          "series-x",
			"upscaler_mode":    "quality",
			"frame_generation": "2x",
			"texture_detail":   "full",
			"draw_distance":    "100%",
			"traffic_density":  "100%",
			"crowd_density":    "100%",
			"ray_tracing":      "hardware",
			"rrb":              "0",
		},
	},
	{
		ID: "24", Name: "24 GB +", Desc1: "顶配全开", Desc2: "绘制 125% · 人车流量 125% · 硬件光追 · 帧生成 3×",
		Values: map[string]string{
			"console":          "series-x",
			"upscaler_mode":    "native",
			"frame_generation": "3x",
			"texture_detail":   "full",
			"draw_distance":    "125%",
			"traffic_density":  "125%",
			"crowd_density":    "125%",
			"ray_tracing":      "hardware",
			"rrb":              "0",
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
		return nil, nil, fmt.Errorf(i18n.T("未知预设：%s"), id)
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
