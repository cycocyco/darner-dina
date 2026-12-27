package profile

import "github.com/cycocyco/darner-dina/internal/i18n"

// BuiltinProfiles are the launcher's bundled starting-point presets.
// They are not Darner official settings; values use the same raw tokens
// as the launcher schema.
func BuiltinProfiles() []*Profile {
	return []*Profile{
		{
			Meta: Metadata{Name: i18n.T("预设 · Series S + 光线重建"), Note: i18n.T("Series S，RR/BR 全开，2560×1440，DLSS 性能档")},
			Sections: map[string]map[string]string{
				"menu":     {"console": "series-s", "ray_reconstruction": "1"},
				"settings": {"resolution": "2560x1440", "upscaler": "dlss", "upscaler_mode": "performance"},
			},
		},
		{
			Meta: Metadata{Name: i18n.T("预设 · Series S 2K 平衡"), VRAMGB: 8, Note: i18n.T("Series S，2560×1440，DLSS 平衡档，光线重建；8 GB 显存占用约 6.1 GB")},
			Sections: map[string]map[string]string{
				"menu":     {"console": "series-s", "ray_reconstruction": "1"},
				"settings": {"resolution": "2560x1440", "upscaler": "dlss", "upscaler_mode": "balanced"},
			},
		},
		{
			Meta: Metadata{Name: i18n.T("预设 · Series X 2K 质量"), Note: i18n.T("Series X，2560×1440，DLSS 质量档，光线重建，纹理完整")},
			Sections: map[string]map[string]string{
				"menu":     {"console": "series-x", "ray_reconstruction": "1"},
				"settings": {"resolution": "2560x1440", "upscaler": "dlss", "upscaler_mode": "quality", "texture_detail": "full"},
			},
		},
	}
}
