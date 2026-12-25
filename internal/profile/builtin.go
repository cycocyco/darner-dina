package profile

// BuiltinProfiles are community presets collected from lee's group chat
// (2026-12-25). They are starting points, not Darner official settings;
// values use the same raw tokens as the launcher schema.
func BuiltinProfiles() []*Profile {
	return []*Profile{
		{
			Meta: Metadata{Name: "群友预设 · S + RR/BR 全开", Author: "群友实测", Note: "S 预设，RR/BR 全开，2K 性能档，M 模型"},
			Sections: map[string]map[string]string{
				"menu":     {"console": "series-s", "ray_reconstruction": "1"},
				"settings": {"resolution": "2560x1440", "upscaler": "dlss", "upscaler_mode": "performance"},
			},
		},
		{
			Meta: Metadata{Name: "群友预设 · xss 2K 平衡", Author: "群友实测", VRAMGB: 8, Note: "主机 xss，2K DLSS 平衡，Beer 反射+光线重建；8G 显存实测约 6.1G"},
			Sections: map[string]map[string]string{
				"menu":     {"console": "series-s", "ray_reconstruction": "1"},
				"settings": {"resolution": "2560x1440", "upscaler": "dlss", "upscaler_mode": "balanced"},
			},
		},
		{
			Meta: Metadata{Name: "群友预设 · 2K 超高 BeerRR", Author: "群友实测", Note: "2K 超高，BeerRR 超高，毛发/纹理/远景替代体超高，细节距离 1.5，长阴影开，暗边/暗角/热浪/景深关（细节项需在 F1 核对）"},
			Sections: map[string]map[string]string{
				"menu":     {"console": "series-x", "ray_reconstruction": "1"},
				"settings": {"resolution": "2560x1440", "upscaler": "dlss", "upscaler_mode": "quality", "texture_detail": "full"},
			},
		},
	}
}
