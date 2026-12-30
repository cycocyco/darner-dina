package core

import "strconv"

// RenamedKeys mirrors darner-game/src/settings.rs RENAMED_KEYS: old setting
// names that are read and saved as their current name (file.rs:50-59).
var RenamedKeys = []struct{ Old, New string }{
	{"lod_scale", "object_detail_distance"},
	{"tex_lod_scale_global", "texture_distance_all"},
	{"tex_lod_scale_mat_high", "texture_distance_high_mat"},
	{"tex_lod_scale_mat_med", "texture_distance_medium_mat"},
	{"tex_lod_scale_mat_low", "texture_distance_low_mat"},
	{"tex_lod_scale_buildings", "texture_distance_buildings"},
	{"tex_lod_scale_objects", "texture_distance_objects"},
	{"tex_lod_scale_hd", "texture_distance_hd_models"},
	{"tex_lod_scale_orphan_hd", "texture_distance_lone_hd"},
	{"tex_lod_scale_lod", "texture_distance_distant"},
	{"tex_lod_scale_slod1", "texture_distance_far_1"},
	{"tex_lod_scale_slod2", "texture_distance_far_2"},
	{"tex_lod_scale_slod3", "texture_distance_far_3"},
	{"tex_lod_scale_slod4", "texture_distance_far_4"},
	{"max_tex_upgrades_per_frame", "texture_upgrades_a_frame"},
	{"decoration_resolution_shift", "decoration_texture_shift"},
	{"manual_mip_bias", "texture_level_bias"},
	{"ped_max_texture_quality", "people_texture_limit"},
	{"ped_prop_max_texture_quality", "people_props_texture_limit"},
	{"vehicle_max_texture_quality", "vehicle_texture_limit"},
	{"weapon_max_texture_quality", "weapon_texture_limit"},
	{"draw_scale", "draw_distance"},
}

func renamedKey(k string) (string, bool) {
	for _, r := range RenamedKeys {
		if r.Old == k {
			return r.New, true
		}
	}
	return "", false
}

// Schema is the v1 static subset of Darner's settings (about forty common
// items): display, upscaler, DLSS 5's nine dlss5.ini rows, frame generation,
// menu_style start options (engine/console/...), common advanced keys and a
// few controls.ini keys. Labels/descriptions reuse Darner's locales/zh-CN.json
// (GPL-3.0-or-later) where they exist; DLSS 5 labels are translated from
// neural.rs ROWS.
var Schema []Setting

func ch(raw, label string) Choice { return Choice{Raw: raw, Label: label} }

func choicePairs(p ...string) []Choice {
	out := make([]Choice, 0, len(p)/2)
	for i := 0; i+1 < len(p); i += 2 {
		out = append(out, Choice{Raw: p[i], Label: p[i+1]})
	}
	return out
}

// rawChoices builds choices whose display text is the raw token itself.
func rawChoices(raw ...string) []Choice {
	out := make([]Choice, 0, len(raw))
	for _, r := range raw {
		out = append(out, Choice{Raw: r, Label: r})
	}
	return out
}

func offOnChoices() []Choice     { return choicePairs("off", "关", "on", "开") }
func zeroOneChoices() []Choice   { return choicePairs("0", "关", "1", "开") }
func oneZeroChoices() []Choice   { return choicePairs("1", "开", "0", "关") }
func dlssOnOffChoices() []Choice { return choicePairs("Off", "关", "On", "开") }

// untestedSettingNote is the legacy per-row disclaimer for expert
// settings; the card header hint covers it now, so rows no longer carry
// it. Kept so AboutText can still strip/translate it if it reappears.
const untestedSettingNote = "（Darner 作者未逐项验证，实际效果未知，请谨慎调整。）"

// expertSetting builds one of Darner's Page::Untested settings.ini options
// (the [untested] section of settings.rs). The expert group is shown on the
// launcher's advanced/graphics page.
func expertSetting(key, label, about string, kind SettingKind, choices []Choice, effect EffectTiming) Setting {
	return Setting{
		Key: key, File: KindSettings, FileLabel: SettingsFileName, Section: "untested",
		Label: label, About: about,
		Kind: kind, Choices: choices, Default: "default",
		Effect: effect, Pages: []string{PageAdvanced}, Group: "expert",
	}
}

// pictureSetting builds one of the native settings.rs Page::Picture options
// written to settings.ini's [picture] section. Some of the same keys also
// appear in menu_style.ini STARTS; the launcher writes the settings.ini form
// so a key is never listed twice.
func pictureSetting(key, label, about string, kind SettingKind, choices []Choice, effect EffectTiming, group string, pages []string, env ...string) Setting {
	return Setting{
		Key: key, File: KindSettings, FileLabel: SettingsFileName, Section: "picture",
		Label: label, About: about, Kind: kind, Choices: choices, Default: "default",
		EnvVars: env, Effect: effect, Pages: pages, Group: group,
	}
}

// densityChoices is Darner's own DENSITY_SCALE list for crowd_density and
// traffic_density. Only these tokens are accepted; any other percentage (20%,
// 30%, ...) is ignored by Darner and its F1 menu falls back to 100%.
func densityChoices() []Choice {
	return rawChoices("0%", "10%", "25%", "40%", "50%", "65%", "75%", "85%", "100%", "125%", "150%")
}

func percentChoices(withAuto bool) []Choice {
	out := make([]Choice, 0, 22)
	if withAuto {
		out = append(out, ch("Auto", "自动"))
	}
	for i := 0; i <= 20; i++ {
		v := strconv.Itoa(i*5) + "%"
		out = append(out, ch(v, v))
	}
	return out
}

// strengthChoices is Darner's KEY_STRENGTHS: every whole percent from 100 down
// to 1 (full press first, as before), for lt_strength and rt_strength.
func strengthChoices() []Choice {
	out := make([]Choice, 0, 100)
	for i := 100; i >= 1; i-- {
		v := strconv.Itoa(i)
		out = append(out, ch(v, v+"%"))
	}
	return out
}

// vibrationStrengthChoices is Darner's VIBRATION_STRENGTHS: every whole percent
// from 100 down to 0, for vibration_strength and trigger_vibration_strength.
func vibrationStrengthChoices() []Choice {
	out := make([]Choice, 0, 101)
	for i := 100; i >= 0; i-- {
		v := strconv.Itoa(i)
		out = append(out, ch(v, v+"%"))
	}
	return out
}

// vibrationFeedbackChoices is Darner's VIBRATION_FEEDBACK_STEPS (10% steps).
func vibrationFeedbackChoices() []Choice {
	out := make([]Choice, 0, 11)
	for i := 100; i >= 0; i -= 10 {
		v := strconv.Itoa(i)
		out = append(out, ch(v, v+"%"))
	}
	return out
}

// ownTriggerStrengthChoices is native extra.rs OWN_TRIGGER_STRENGTHS.
func ownTriggerStrengthChoices() []Choice {
	out := choicePairs("same", "与扳机强度相同", "off", "关")
	for i := 1; i <= 20; i++ {
		v := strconv.Itoa(i)
		out = append(out, ch(v, v))
	}
	return out
}

// ownLightbarChoices is native extra.rs OWN_LIGHTBARS.
func ownLightbarChoices() []Choice {
	return choicePairs("same", "与灯条相同", "blue", "蓝色", "red", "红色", "amber", "琥珀色",
		"magenta", "品红色", "green", "绿色", "purple", "紫色", "white", "白色")
}

// swipeChoices is native extra.rs swipes(default): the default first, then
// the rest in SWIPES order.
func swipeChoices(def string) []Choice {
	all := choicePairs("off", "关", "up", "十字键上", "down", "十字键下", "left", "十字键左", "right", "十字键右",
		"cross", "Cross（A）", "circle", "Circle（B）", "square", "Square（X）", "triangle", "Triangle（Y）",
		"l1", "L1", "r1", "R1", "l2", "L2", "r2", "R2", "l3", "L3", "r3", "R3",
		"options", "Options（菜单）", "touchpad", "触摸板按下")
	out := make([]Choice, 0, len(all))
	for _, c := range all {
		if c.Raw == def {
			out = append([]Choice{c}, out...)
		} else {
			out = append(out, c)
		}
	}
	return out
}

func init() {
	buildSchema()
	for i := range Schema {
		s := &Schema[i]
		if s.EffectText == "" {
			s.EffectText = defaultEffectText(s.Effect)
		}
	}
}

func defaultEffectText(e EffectTiming) string {
	switch e {
	case EffectNow:
		return "立即生效。"
	case EffectReset:
		return "立即生效：游戏会重建渲染器资源。"
	case EffectStart:
		return "下次启动生效。"
	default:
		return "下次启动生效（由外部启动器写入）。"
	}
}

func buildSchema() {
	// settings.ini choices, from native/crates/darner-game/src/settings.rs
	// (Classic was removed in Darner v2026.12.25.01; the audit test still
	// parses the leftover crates/ table to catch drift).
	resChoices := choicePairs(
		"5120x2160", "5120 × 2160", "5120x1440", "5120 × 1440", "3840x2400", "3840 × 2400",
		"3840x2160", "3840 × 2160", "3840x1600", "3840 × 1600",
		"3840x1200", "3840 × 1200", "3840x1080", "3840 × 1080",
		"3440x1440", "3440 × 1440", "2560x1600", "2560 × 1600",
		"2560x1440", "2560 × 1440", "2560x1080", "2560 × 1080", "1920x1200", "1920 × 1200",
		"1920x1080", "1920 × 1080", "1680x1050", "1680 × 1050",
		"1664x936", "1664 × 936", "1280x800", "1280 × 800",
		"1280x720", "1280 × 720",
	)
	// 116/138/158/224 sit just under 120/144/165/240 Hz so a variable-refresh
	// display (G-Sync/FreeSync) stays in range without tearing (upstream).
	fpsChoices := choicePairs(
		"20", "20 FPS", "30", "30 FPS", "40", "40 FPS", "60", "60 FPS",
		"116", "116 FPS（120 Hz VRR）", "120", "120 FPS",
		"138", "138 FPS（144 Hz VRR）", "144", "144 FPS",
		"158", "158 FPS（165 Hz VRR）", "165", "165 FPS",
		"224", "224 FPS（240 Hz VRR）", "240", "240 FPS", "unlimited", "无限制",
	)
	upscalerChoices := choicePairs("off", "关闭（选项）", "dlss", "DLSS", "fsr", "FSR", "xess", "XeSS") // XeSS 超分 v2026.12.30.01 加回（所有显卡）
	upscalerModeChoices := choicePairs(
		"native", "原生 DLAA", "ultra quality", "超高质量", "quality", "质量",
		"balanced", "平衡", "performance", "性能", "ultra performance", "超级性能",
	)
	sharpChoices := []Choice{ch("off", "0.00")}
	for i := 1; i <= 9; i++ {
		raw := "0." + strconv.Itoa(i)
		sharpChoices = append(sharpChoices, ch(raw, "0."+strconv.Itoa(i)+"0"))
	}
	sharpChoices = append(sharpChoices, ch("1", "1.00"))
	frameGenChoices := choicePairs("off", "关", "2x", "2×", "3x", "3×", "4x", "4×", "5x", "5×", "6x", "6×")
	frameGenKindChoices := choicePairs("dlss", "DLSS", "fsr", "FSR", "xess", "XeSS") // MVFG/DittoSR 已移除；XeSS 帧生成 v2026.12.26.01 已实现
	exposureChoices := choicePairs(
		"-2.0", "-2.0", "-1.5", "-1.5", "-1.0", "-1.0", "-0.75", "-0.75",
		"-0.5", "-0.5", "-0.25", "-0.25", "0.0", "0.0", "+0.25", "+0.25",
		"+0.5", "+0.5", "+0.75", "+0.75", "+1.0", "+1.0", "+1.5", "+1.5", "+2.0", "+2.0",
	)
	gammaChoices := make([]Choice, 0, 31)
	for i := 0; i <= 30; i++ {
		v := strconv.Itoa(i)
		gammaChoices = append(gammaChoices, ch(v, v))
	}
	langChoices := choicePairs(
		"en", "英语", "de", "德语", "fr", "法语", "pl", "波兰语", "tr", "土耳其语",
		"zh-CN", "简体中文", "zh-TW", "繁體中文", "es", "西班牙语", "pt-BR", "葡萄牙语（巴西）",
		"ru", "俄语", "it", "意大利语", "cs", "捷克语",
	)
	textureDetailChoices := choicePairs("full", "完整", "1 level down", "降低 1 级", "2 levels down", "降低 2 级")
	cvvChoices := offOnChoices()
	scaleModeChoices := []Choice{}
	for _, v := range []string{"1/1", "1/2", "2/3", "3/4", "4/5", "5/6", "7/8", "9/10", "11/12", "14/15", "29/30"} {
		scaleModeChoices = append(scaleModeChoices, ch(v, v))
	}
	taaChoices := choicePairs("0", "0", "1", "1", "2", "2")
	syncChoices := choicePairs("1", "1", "2", "2", "3", "3", "4", "4")
	reachChoices := choicePairs("1.0°", "1.0°", "1.5°", "1.5°", "1.9°", "1.9°", "2.5°", "2.5°", "3.0°", "3.0°", "4.0°", "4.0°")
	qualityChoices := choicePairs("low", "低", "medium", "中", "high", "高", "ultra", "超高")

	// menu_style.ini choices.
	consoleChoices := choicePairs("series-s", "Series S", "series-x", "Series X")
	displayModeChoices := choicePairs("borderless", "无边框全屏", "windowed", "窗口")
	dlssPresetChoices := choicePairs("k", "K", "j", "J", "m", "M", "l", "L")
	fgBackendChoices := choicePairs("auto", "自动", "darner", "darner（自带节奏）", "streamline", "Streamline")
	mfgChoices := zeroOneChoices()
	rebarChoices := oneZeroChoices()
	supersampleChoices := choicePairs("off", "关", "1.25", "1.25×", "1.5", "1.5×", "2", "2×")
	rtChoices := choicePairs("hardware", "硬件", "software", "软件", "off", "关")

	// dlss5.ini choices (values formatted as neural.rs choices()).
	dlssPreset := choicePairs("0", "默认", "1", "预设A", "2", "预设B")
	dlssStyle := choicePairs("0", "模型A", "1", "模型B（默认）", "2", "模型C")
	pct := percentChoices(false)
	skin := percentChoices(true)
	dlssOnOff := dlssOnOffChoices()

	// controls.ini choices.
	profileChoices := choicePairs("darner", "Darner（默认）", "classic", "经典 PC", "modern", "现代 PC", "custom", "自定义")
	sensChoices := choicePairs("1", "1", "0.25", "0.25", "0.5", "0.5", "0.75", "0.75", "1.25", "1.25", "1.5", "1.5", "2", "2", "3", "3")
	gasRiseChoices := choicePairs(
		"0", "关", "250", "0.25 秒", "500", "0.5 秒", "750", "0.75 秒",
		"1000", "1 秒", "1500", "1.5 秒", "2000", "2 秒",
	)

	// native settings.rs Page::Picture choices (settings.ini [picture]).
	upscalerSharpenerChoices := choicePairs("rcas", "RCAS", "cas", "CAS", "nis", "NIS")
	neuralRenderingScaleChoices := rawChoices("100%", "75%", "50%")
	hudPlacementChoices := choicePairs("centered", "居中", "screen edges", "屏幕边缘")
	hudScaleChoices := rawChoices("50%", "75%", "100%", "125%", "150%")
	firstPersonFovChoices := make([]Choice, 0, 51)
	for i := 70; i <= 120; i++ {
		v := strconv.Itoa(i)
		firstPersonFovChoices = append(firstPersonFovChoices, ch(v, v+"°"))
	}
	fovOrGameChoices := []Choice{ch("game", "跟随步行视野")}
	fovOrGameChoices = append(fovOrGameChoices, firstPersonFovChoices...)
	carDetailChoices := rawChoices("12.5%", "25%", "37.5%", "50%", "62.5%", "75%", "100%", "125%", "150%")
	mipBiasChoices := []Choice{ch("off", "关"), ch("auto", "自动（DLSS）"), ch("auto-soft", "自动柔和")}
	mipBiasChoices = append(mipBiasChoices, ch("0", "0（不添加偏移）"))
	for _, v := range []string{"-3", "-2.75", "-2.5", "-2.25", "-2", "-1.75", "-1.5", "-1.25", "-1", "-0.75", "-0.5", "-0.25", "0.25", "0.5", "0.75", "1"} {
		mipBiasChoices = append(mipBiasChoices, ch(v, v))
	}
	shadowLiftChoices := choicePairs(
		"off", "0%（关）", "10%", "10%", "20%", "20%", "30%", "30%",
		"40%", "40%", "50%", "50%", "60%", "60%", "70%", "70%",
		"80%", "80%", "90%", "90%", "100%", "100%（最大）",
	)
	darkeningStrengthChoices := choicePairs("custom", "分别设置", "0%", "0%", "25%", "25%", "50%", "50%", "75%", "75%", "100%", "100%")
	fogCapChoices := choicePairs("1", "1", "0.5", "0.5", "0.6", "0.6", "0.75", "0.75", "1.5", "1.5", "2", "2", "no cap", "无")
	lightEstimateChoices := choicePairs("0.8", "0.8", "1", "1", "0.5", "0.5", "off", "关")
	mirrorLightChoices := choicePairs("1", "1（默认）", "off", "关", "2", "2", "4", "4")
	neutralProbeChoices := choicePairs("off", "关", "on", "开 (0.3)")
	leaveOutChoices := choicePairs("run", "运行", "left out", "省略")
	colorTempChoices := rawChoices("-100%", "-80%", "-60%", "-50%", "-40%", "-30%", "-20%", "-10%", "0%", "+10%", "+20%", "+30%", "+40%", "+50%", "+60%", "+80%", "+100%")
	weatherChoices := choicePairs("game", "游戏默认", "rain", "游戏默认 + 下雨", "varied", "多变")
	panelScaleChoices := rawChoices("50%", "60%", "70%", "75%", "80%", "90%", "100%", "110%", "120%", "125%", "130%", "140%", "150%", "200%", "250%")
	panelSideChoices := choicePairs("left", "左", "right", "右")
	hwRtHostChoices := choicePairs("card", "显卡")
	hwRtPositionsChoices := choicePairs("on", "开")
	hwRtCompactChoices := choicePairs("title", "按作品要求")

	// native settings.rs Target::Ours choices (settings.ini [picture]).
	adapterChoices := choicePairs("#1", "显卡 1", "#2", "显卡 2", "#3", "显卡 3", "#4", "显卡 4")
	paceChoices := choicePairs("off", "关", "auto", "自动", "even", "均匀", "1", "1", "2", "2", "4", "4")
	skipIntroChoices := choicePairs("off", "关", "on", "开", "all", "全部")
	darkTitleChoices := choicePairs("off", "关", "on", "开", "auto", "自动")
	pauseIdleChoices := choicePairs("off", "关", "1 min", "1 分钟", "5 min", "5 分钟")
	screenshotFolderChoices := choicePairs("darner", "Darner 目录", "pictures", "图片\\Darner", "captures", "视频\\捕获")
	dspGainChoices := rawChoices("100%", "150%", "200%", "300%", "400%")
	aspectRatioChoices := rawChoices("16:9", "16:10", "21:9", "32:9", "4:3", "3:2")
	monitorChoices := choicePairs("#1", "显示器 1", "#2", "显示器 2", "#3", "显示器 3", "#4", "显示器 4")
	preloadWorkersChoices := choicePairs("auto", "自动", "1", "1", "2", "2", "4", "4", "6", "6", "8", "8", "12", "12", "16", "16", "24", "24", "32", "32")
	hostCacheChoices := choicePairs(
		"auto", "自动", "0", "关",
		"256", "256 MB", "512", "512 MB", "1024", "1 GB", "2048", "2 GB",
		"3072", "3 GB", "4096", "4 GB", "6144", "6 GB", "8192", "8 GB",
		"12288", "12 GB", "16384", "16 GB",
	)

	const (
		settingsFile = "settings.ini"
		menuFile     = "menu_style.ini"
		dlssFile     = "dlss5.ini"
		controlsFile = "controls.ini"
	)

	Schema = []Setting{
		// ---- overview: menu_style.ini ----
		{Key: "console", File: KindMenuStyle, FileLabel: menuFile, Label: "主机",
			About: "游戏看到的主机（设备类型和内存）：游戏据此选择设置。值必须是精确小写 series-s / series-x。下次启动生效。",
			Kind:  KindSegmented, Choices: consoleChoices, Default: "series-x",
			Effect: EffectNextStart, EffectText: "下次启动生效；命令行 --console 优先。", Pages: []string{PageOverview}, Group: "start"},

		// ---- graphics: display ----
		{Key: "resolution", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "分辨率",
			About: "游戏渲染输出尺寸：包含窗口、后台缓冲区及按输出缩放的渲染目标。",
			Kind:  KindSelect, Choices: resChoices, Default: "default",
			EnvVars: []string{"DARNER_NATIVE_OUTPUT", "DARNER_NATIVE_SIZE", "DARNER_RESOLUTION"},
			Effect:  EffectStart, EffectText: "下次启动生效：游戏仅在启动时按此尺寸创建窗口与后台缓冲区。",
			Pages: []string{PageGraphics}, Group: "display"},
		{Key: "frame_rate", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "帧率上限",
			About: "游戏目标每秒帧数：决定请求的帧间隔与游戏时钟最小步长。VRR 显示器（G-Sync/FreeSync）选略低于刷新率的档位（116/138/158/224）可避免撕裂。",
			Kind:  KindSelect, Choices: fpsChoices, Default: "default",
			EnvVars: []string{"DARNER_FRAME_RATE"}, Effect: EffectNow, Pages: []string{PageGraphics}, Group: "display"},
		{Key: "motion_blur", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "动态模糊",
			About: "游戏自带动态模糊。", Kind: KindSwitch, Choices: offOnChoices(), Default: "default",
			Effect: EffectReset, Pages: []string{PageGraphics}, Group: "display"},
		pictureSetting("color_temperature", "色温",
			"在界面之前让画面更冷或更暖。低于 0% 减少黄色、增加蓝色，高于 0% 则相反；灰色亮度不变。0% 为作品自身的画面。立即生效。",
			KindSelect, colorTempChoices, EffectNow, GroupDisplay, []string{PageGraphics}),
		pictureSetting("stay_under_screen", "保持低于屏幕刷新率",
			"限制游戏帧率，使包括生成帧在内的最终帧数略低于屏幕每秒能显示的数量。开启帧生成后画面撕裂时可使用。真实帧数不会低于 30。立即生效。",
			KindSwitch, offOnChoices(), EffectNow, GroupFrameGen, []string{PageFrameGen}),

		// ---- graphics: upscaler ----
		{Key: "upscaler", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "超分辨率",
			About: "画面超分辨率技术：NVIDIA DLSS、AMD FSR（支持 FSR 4 则用 FSR 4，否则 FSR 3.1）或 Intel XeSS（所有显卡可用），替代游戏自带超分（关闭）。",
			Kind:  KindSegmented, Choices: upscalerChoices, Default: "default",
			EnvVars: []string{"DARNER_UPSCALER"}, Effect: EffectReset, Pages: []string{PageGraphics}, Group: "upscale"},
		{Key: "upscaler_mode", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "超分档位",
			About: "开启 DLSS/FSR 时的渲染比例：原生 DLAA 1.0、超高质量 0.77、质量 0.667、平衡 0.58、性能 0.5、超级性能 0.333。默认：DLSS 为原生，FSR 为质量。",
			Kind:  KindSegmented, Choices: upscalerModeChoices, Default: "default",
			EnvVars: []string{"DARNER_UPSCALER_SCALE"}, Effect: EffectReset, Pages: []string{PageGraphics}, Group: "upscale"},
		{Key: "upscaler_sharpening", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "锐化强度",
			About: "超分画面的锐化：FSR 使用自带 RCAS，DLSS 使用 NVIDIA Image Scaling，游戏自带超分下不启用。",
			Kind:  KindSlider, Choices: sharpChoices, Default: "default",
			EnvVars: []string{"DARNER_SHARPENING"}, Effect: EffectNow, Pages: []string{PageGraphics}, Group: "upscale"},
		pictureSetting("upscaler_sharpener", "锐化滤镜",
			"按锐化强度锐化 DLSS 画面的方式：NIS 跟随边缘，CAS（AMD 对比度自适应锐化）也会锐化细节纹理，RCAS（AMD 稳健对比度自适应锐化，即 FSR 自带的锐化）锐化时没有光晕，并会避开噪点。立即生效；未开 DLSS 时无效。",
			KindSegmented, upscalerSharpenerChoices, EffectNow, GroupUpscale, []string{PageGraphics}, "DARNER_SHARPENER"),
		pictureSetting("fsr4_int8", "FSR 4 INT8 模型",
			"开启：FSR 4 使用你放在 Darner 主目录 fsr4-int8 文件夹中的 INT8 超分辨率文件（不是 AMD 官方文件，风险自负）。用于 FSR 4。重启后生效。",
			KindSwitch, offOnChoices(), EffectStart, GroupUpscale, []string{PageGraphics}, "DARNER_FSR4_INT8"),
		{Key: "ray_reconstruction", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "光线重建 (DLSS)",
			About: "开启：DLSS 光线重建可清理光线追踪的反射和光照。需 NVIDIA RTX 显卡，并开启 DLSS 超分辨率和光线追踪。立即生效。",
			Kind:  KindSwitch, Choices: offOnChoices(), Default: "default",
			EnvVars: []string{"DARNER_RR"}, Effect: EffectNow, Pages: []string{PageGraphics}, Group: "upscale"},
		pictureSetting("rr_raw", "原始反射 (Beer RR)",
			"开启：光线重建会获得每帧所有未经平滑的反射光线，每条光线使用各自的随机数，并获得不含错误数值的画面。会降低帧率。仅在开启光线重建时有效，且仅限原生版本。默认关闭。下次启动时生效，该次启动会多花几秒钟。",
			KindSwitch, offOnChoices(), EffectStart, GroupUpscale, []string{PageGraphics}, "DARNER_RR_RAW"),

		// ---- graphics: DLSS 5 (dlss5.ini) ----
		// dlss5.enabled is the dlss5.ini copy of neural_rendering; the UI shows
		// only the latter and Workspace mirrors writes to both files.
		{Key: "dlss5.enabled", File: KindDLSS5, FileLabel: dlssFile, Label: "启用神经渲染",
			About: "dlss5.ini 的神经渲染开关，与「神经渲染（DLSS 5）」同步。",
			Kind:  KindSwitch, Choices: dlssOnOff, Default: "Off", Effect: EffectNextStart},
		{Key: "dlss5.preset", File: KindDLSS5, FileLabel: dlssFile, Label: "NR 预设",
			About: "神经渲染预设：默认、预设A、预设B；切换后会重新加载模型，可能短暂卡顿。默认「默认」。",
			Kind:  KindSegmented, Choices: dlssPreset, Default: "0", Effect: EffectNextStart,
			Pages: []string{PageGraphics}, Group: "dlss5"},
		{Key: "dlss5.style", File: KindDLSS5, FileLabel: dlssFile, Label: "NR 风格",
			About: "神经模型风格：模型A、模型B、模型C；预设选组合，风格选模型，强度决定效果多强。默认模型B。",
			Kind:  KindSegmented, Choices: dlssStyle, Default: "1", Effect: EffectNextStart,
			Pages: []string{PageGraphics}, Group: "dlss5"},
		{Key: "dlss5.intensity", File: KindDLSS5, FileLabel: dlssFile, Label: "神经渲染强度",
			About: "神经结果融入画面的强度，0% 到 100%；画面过处理或与普通 DLSS 差异过大时调低。默认 100%。",
			Kind:  KindSlider, Choices: pct, Default: "100%", Effect: EffectNextStart,
			Pages: []string{PageGraphics}, Group: "dlss5"},
		{Key: "dlss5.tone", File: KindDLSS5, FileLabel: dlssFile, Label: "局部色调",
			About: "模型按区域提亮或压暗以平衡对比度的程度，0% 到 100%；越低越接近游戏自身光照。默认 100%。",
			Kind:  KindSlider, Choices: pct, Default: "100%", Effect: EffectNextStart,
			Pages: []string{PageGraphics}, Group: "dlss5"},
		{Key: "dlss5.structure", File: KindDLSS5, FileLabel: dlssFile, Label: "局部结构",
			About: "模型恢复和锐化纹理、边缘、毛发、布料等细节的程度，0% 到 100%；过高可能显得锐化过度。默认 100%。",
			Kind:  KindSlider, Choices: pct, Default: "100%", Effect: EffectNextStart,
			Pages: []string{PageGraphics}, Group: "dlss5"},
		{Key: "dlss5.skin", File: KindDLSS5, FileLabel: dlssFile, Label: "皮肤结构",
			About: "与局部结构相同，但只作用于皮肤。自动让 NVIDIA 模型自行选择；皮肤太滑可调高，太粗糙可调低。默认自动。",
			Kind:  KindSlider, Choices: skin, Default: "Auto", Effect: EffectNextStart,
			Pages: []string{PageGraphics}, Group: "dlss5"},
		{Key: "dlss5.mask", File: KindDLSS5, FileLabel: dlssFile, Label: "自动遮罩",
			About: "让模型自行判断效果应作用于画面哪些区域；若出现异常斑块或边缘闪烁则关闭。默认关。",
			Kind:  KindSwitch, Choices: dlssOnOff, Default: "Off", Effect: EffectNextStart,
			Pages: []string{PageGraphics}, Group: "dlss5"},
		{Key: "dlss5.ui", File: KindDLSS5, FileLabel: dlssFile, Label: "界面修正",
			About: "告诉模型画面含界面（HUD、菜单、字幕），尽量不改动这些区域；文字或图标变形、拖影时开启。默认关。",
			Kind:  KindSwitch, Choices: dlssOnOff, Default: "Off", Effect: EffectNextStart,
			Pages: []string{PageGraphics}, Group: "dlss5"},
		{Key: "dlss5.passes", File: KindDLSS5, FileLabel: dlssFile, Label: "神经渲染遍数",
			About: "神经渲染每帧运行的遍数（1 到 10）。默认 1。",
			Kind:  KindSelect, Choices: rawChoices("1", "2", "3", "4", "5", "6", "7", "8", "9", "10"), Default: "1", Effect: EffectNextStart,
			Pages: []string{PageGraphics}, Group: "dlss5"},
		{Key: "dlss5.color", File: KindDLSS5, FileLabel: dlssFile, Label: "神经渲染色彩",
			About: "神经结果的色彩强度，0% 到 100%。默认 100%。",
			Kind:  KindSlider, Choices: pct, Default: "100%", Effect: EffectNextStart,
			Pages: []string{PageGraphics}, Group: "dlss5"},
		{Key: "dlss5.lights", File: KindDLSS5, FileLabel: dlssFile, Label: "NR 保留高光",
			About: "DLSS 5 可能让明亮的灯、招牌和 HDR 高光变暗、发灰。开：明亮部分至少保留自身 95% 的亮度和颜色，画面其余部分保持 DLSS 5 的结果。关：原样显示 DLSS 5 的结果。默认关。",
			Kind:  KindSwitch, Choices: dlssOnOff, Default: "Off", Effect: EffectNextStart,
			Pages: []string{PageGraphics}, Group: GroupDLSS5},
		pictureSetting("neural_rendering", "神经渲染（DLSS 5）",
			"默认关闭。需要 DLSS 或 FSR 超分、支持该功能的显卡与驱动，以及放入 dlss 文件夹的 NVIDIA 官方 nvngx_dlssnr.dll。",
			KindSwitch, offOnChoices(), EffectNow, GroupDLSS5, []string{PageGraphics}),
		pictureSetting("neural_rendering_scale", "神经渲染分辨率",
			"设置模型分辨率。较低设置可减少 GPU 负载、降低细节；显示分辨率不变。",
			KindSegmented, neuralRenderingScaleChoices, EffectNow, GroupDLSS5, []string{PageGraphics}),

		// ---- frame generation ----
		{Key: "frame_generation", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "帧生成",
			About: "在游戏帧之间生成的画面数：每帧 1 到 5 张（2x 到 6x；FSR 只生成一张）。需要 DLSS、FSR 或 XeSS。",
			Kind:  KindSegmented, Choices: frameGenChoices, Default: "default",
			EnvVars: []string{"DARNER_FRAME_GENERATION"}, Effect: EffectNow, Pages: []string{PageFrameGen}, Group: "framegen"},
		{Key: "frame_generator", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "帧生成类型",
			About: "生成中间帧的技术：NVIDIA DLSS（Streamline，RTX 40/50 或 MFG 解锁）、AMD FSR（2×）或 Intel XeSS（2×，Intel 显卡更高；需 Intel 文件，工具页可获取）。",
			Kind:  KindSegmented, Choices: frameGenKindChoices, Default: "default",
			EnvVars: []string{"DARNER_FRAME_GENERATOR"}, Effect: EffectNow, Pages: []string{PageFrameGen}, Group: "framegen"},
		{Key: "reflex", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "NVIDIA Reflex",
			About: "驱动尽量延迟每帧游戏逻辑以降低延迟；增强模式还会锁定显卡高频。仅限 NVIDIA 显卡。",
			Kind:  KindSegmented, Choices: choicePairs("off", "关", "on", "开", "boost", "增强"), Default: "default",
			EnvVars: []string{"DARNER_REFLEX"}, Effect: EffectNow, Pages: []string{PageFrameGen}, Group: "framegen"},
		{Key: "frame_warp", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "NVIDIA Frame Warp",
			About: "每帧显示前将画面朝瞄准方向稍微转动，让转向提前一帧显示。需要 RTX、DLSS 与 nvngx_latewarp.dll。",
			Kind:  KindSwitch, Choices: offOnChoices(), Default: "default",
			EnvVars: []string{"DARNER_FRAME_WARP"}, Effect: EffectNow, Pages: []string{PageFrameGen}, Group: "framegen"},
		{Key: "frame_warp_reach", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "Frame Warp 幅度",
			About: "Frame Warp 对画面的最大转动角度；1.9° 以内 NVIDIA 保持干净，更大可能让边缘出现空洞和颗粒。",
			Kind:  KindSelect, Choices: reachChoices, Default: "default",
			EnvVars: []string{"DARNER_FRAME_WARP_MAX_DEG"}, Effect: EffectNow, Pages: []string{PageFrameGen}, Group: "framegen"},
		{Key: "mfg_unlocker", File: KindMenuStyle, FileLabel: menuFile, Label: "MFG 解锁模组（RTX 20/30/40）",
			About: "加载多帧生成解锁器（mfg 文件夹中的 winmm.dll），用于不支持 DLSS 多帧生成的显卡；需要 streamline 文件夹中的 NVIDIA Streamline 文件。",
			Kind:  KindSwitch, Choices: mfgChoices, Default: "0",
			EnvVars: []string{"DARNER_MFG_UNLOCKER"}, Effect: EffectNextStart, Pages: []string{PageFrameGen}, Group: "framegen"},
		{Key: "fg_backend", File: KindMenuStyle, FileLabel: menuFile, Label: "帧生成节奏",
			About: "由 darner 自带的节奏控制还是 NVIDIA Streamline 呈现并控制 DLSS 生成帧；自动在 Streamline 文件齐全时使用 Streamline。",
			Kind:  KindSegmented, Choices: fgBackendChoices, Default: "auto",
			EnvVars: []string{"DARNER_FG_BACKEND"}, Effect: EffectNextStart, Pages: []string{PageFrameGen}, Group: "framegen"},
		{Key: "dlss_preset", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "DLSS 模型",
			About: "DLSS 模型：K、J、M 或 L。需要较新的 DLSS 文件。",
			Kind:  KindSelect, Choices: dlssPresetChoices, Default: "default",
			EnvVars: []string{"DARNER_DLSS_PRESET"}, Effect: EffectNow, Pages: []string{PageGraphics}, Group: "upscale"},
		{Key: "rr_preset", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "光线重建预设",
			About: "光线重建使用的模型：自动（由 NVIDIA 选择），或 Transformer 预设 D、E。仅在开启光线重建时有效。",
			Kind:  KindSelect, Choices: choicePairs("d", "D", "e", "E"), Default: "default",
			EnvVars: []string{"DARNER_RR_PRESET"}, Effect: EffectNow, Pages: []string{PageFrameGen}, Group: "ray"},
		{Key: "ray_tracing", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "光线追踪",
			About: "作品的光照、阴影和反射。硬件使用显卡光追核心；关不构建场景结构，适合较弱显卡。下次启动生效。",
			Kind:  KindSegmented, Choices: rtChoices, Default: "default",
			EnvVars: []string{"DARNER_RAY_TRACING"}, Effect: EffectNextStart, Pages: []string{PageFrameGen}, Group: "ray"},
		pictureSetting("light_estimate", "光照估算",
			"光线追踪关闭时，为作品用光线追踪照亮的地方在没有它的情况下生成光照。越高阴影处越亮。关：无，房间和阴影更暗。",
			KindSelect, lightEstimateChoices, EffectNow, GroupRay, []string{PageFrameGen}, "DARNER_AMBIENT"),
		pictureSetting("probe_light", "用探针估算光照",
			"开：游戏自己照亮表面，使用各个方向上最后看到的光。关：光照估算直接叠加在画面上。光线追踪开启或光照估算关闭时无效。",
			KindSwitch, choicePairs("on", "开", "off", "关"), EffectNow, GroupRay, []string{PageFrameGen}, "DARNER_AMBIENT_PROBES"),
		pictureSetting("steady_light", "稳定间接光",
			"开启：视角静止时，暗处的间接光会在更多帧上取平均，因而不再闪烁。光照变化的响应稍慢一些。仅适用于 Windows 下的 NVIDIA 显卡。会明显降低帧率。默认关闭。下次启动时生效。",
			KindSwitch, offOnChoices(), EffectStart, GroupRay, []string{PageFrameGen}),
		pictureSetting("neutral_probe", "中性探针光照",
			"开：在光照估算没有光的地方使用纯灰色光，而不是偏色。光线追踪开启或光照估算关闭时无效。",
			KindSwitch, neutralProbeChoices, EffectNow, GroupRay, []string{PageFrameGen}, "DARNER_PROBE_NEUTRAL"),
		pictureSetting("reflection_estimate", "反射估算",
			"开：光线追踪关闭时，反射获得其应显示内容的替代，而不是天空。可能出现奇怪的颜色：反射看起来不对时请关闭。",
			KindSwitch, offOnChoices(), EffectNow, GroupRay, []string{PageFrameGen}, "DARNER_AMBIENT_SPECULAR"),
		pictureSetting("fog_cap", "雾气上限",
			"光线追踪关闭时雾和薄雾可拥有的最大光照。越低雾气越不会过亮。无：保持作品原样。",
			KindSelect, fogCapChoices, EffectNow, GroupRay, []string{PageFrameGen}, "DARNER_AMBIENT_AIR"),
		pictureSetting("mirror_light", "镜面光照",
			"无光线追踪时：为镜中所见的房间提供光照（否则为黑色）。越高越亮。",
			KindSelect, mirrorLightChoices, EffectNow, GroupRay, []string{PageFrameGen}, "DARNER_MIRROR_AMBIENT"),
		pictureSetting("shadow_lift", "灰色阴影提亮",
			"在界面之前提亮场景中的暗像素。0% 为关，100% 为最大提亮。仅限非 HDR 画面。立即生效，无需重启即可保存。",
			KindSelect, shadowLiftChoices, EffectNow, GroupRay, []string{PageFrameGen}, "DARNER_SHADOW_LIFT"),
		pictureSetting("water_light", "水体光照",
			"开：水体获得自身深度的光照。关：水更暗更蓝，稍快一些。下次启动时生效。",
			KindSwitch, offOnChoices(), EffectNow, GroupRay, []string{PageFrameGen}, "DARNER_WATER_LIGHT"),
		pictureSetting("distant_rt_shadows", "远处光追阴影",
			"开：远处物体投射光线追踪阴影。关：跳过四个远处阴影通道（远处阴影中没有暗条纹或圆圈）。下次启动时生效。",
			KindSwitch, offOnChoices(), EffectNow, GroupRay, []string{PageFrameGen}, "DARNER_DISTANT_RT_SHADOWS"),
		pictureSetting("leave_out", "堆碎片整理与热浪",
			"运行：作品两者都做。省略：跳过其三角形堆碎片整理和热浪，稍快一些，与超高性能相同。下次启动时生效。",
			KindSegmented, leaveOutChoices, EffectNow, GroupRay, []string{PageFrameGen}, "DARNER_LEAVE_OUT"),
		pictureSetting("hw_rt_host", "光追构建（硬件）",
			"硬件光线追踪如何构建其结构：使用显卡自己的构建器，并在其自己的内存中。本程序只有这一种方式。",
			KindSelect, hwRtHostChoices, EffectNow, GroupRay, []string{PageFrameGen}),
		pictureSetting("hw_rt_positions", "光追命中三角形（硬件）",
			"开：光线命中时读取其真实三角形来计算法线，而不是虚构的。",
			KindSelect, hwRtPositionsChoices, EffectNow, GroupRay, []string{PageFrameGen}),
		pictureSetting("hw_rt_compact", "光追压缩（硬件）",
			"光线追踪结构在构建后压缩以减少显存占用：按作品的要求进行。",
			KindSelect, hwRtCompactChoices, EffectNow, GroupRay, []string{PageFrameGen}),

		// ---- advanced common keys ----
		{Key: "language", File: KindMenuStyle, FileLabel: menuFile, Label: "界面语言",
			About: "菜单、性能面板与诊断提示的显示语言。修改后立即生效。",
			Kind:  KindSelect, Choices: langChoices, Default: "default",
			EnvVars: []string{"DARNER_LANGUAGE"}, Effect: EffectNow, Pages: []string{PageAdvanced}, Group: "general"},
		{Key: "motion_blur_limit", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "动态模糊上限",
			About: "最长模糊距离，限制动态模糊的最大长度（游戏默认 16）。",
			Kind:  KindSelect, Choices: choicePairs("4", "4", "8", "8", "12", "12", "16", "16", "24", "24", "32", "32"),
			Default: "default", Effect: EffectNow, Pages: []string{PageAdvanced}, Group: "display"},
		{Key: "motion_blur_scale", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "动态模糊强度",
			About: "动态模糊强度，长度乘数（游戏默认 1）。",
			Kind:  KindSelect, Choices: choicePairs("0.25", "0.25", "0.5", "0.5", "0.75", "0.75", "1", "1", "1.5", "1.5", "2", "2"),
			Default: "default", Effect: EffectNow, Pages: []string{PageAdvanced}, Group: "display"},
		{Key: "exposure", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "曝光",
			About: "在界面之前调亮或调暗画面（-2 到 +2 EV）。立即生效。",
			Kind:  KindSelect, Choices: exposureChoices, Default: "default",
			EnvVars: []string{"DARNER_EXPOSURE"}, Effect: EffectNow, Pages: []string{PageAdvanced}, Group: "display"},
		{Key: "texture_detail", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "纹理质量",
			About: "将流式纹理整体降低 1 或 2 级，每降 1 级约节省近景纹理四分之三显存，适合显存吃紧时使用。",
			Kind:  KindSegmented, Choices: textureDetailChoices, Default: "default",
			EnvVars: []string{"DARNER_TEXTURE_DETAIL"}, Effect: EffectNow, Pages: []string{PageAdvanced}, Group: "quality"},
		pictureSetting("sharper_textures", "更清晰的纹理",
			"按屏幕大小加载纹理，而不是按超分所用的较小画面加载，并且高速行驶时不再限制纹理细节。会占用更多显存：显存快满时请保持关闭。立即生效。",
			KindSwitch, offOnChoices(), EffectNow, "quality", []string{PageAdvanced}),
		{Key: "crowd_density", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "行人密度",
			About: "街上行人与摊位旁的人数，按游戏自身数量的比例（0% 到 150%）。立即作用于之后出现的人。",
			Kind:  KindSelect, Choices: densityChoices(), Default: "default",
			EnvVars: []string{"DARNER_CROWD_DENSITY"}, Effect: EffectNow, Pages: []string{PageAdvanced}, Group: "quality"},
		{Key: "traffic_density", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "交通密度",
			About: "道路上行驶和停放的车辆数量，按游戏自身数量的比例（0% 到 150%）。立即作用于之后出现的车辆。",
			Kind:  KindSelect, Choices: densityChoices(), Default: "default",
			EnvVars: []string{"DARNER_TRAFFIC_DENSITY"}, Effect: EffectNow, Pages: []string{PageAdvanced}, Group: "quality"},
		pictureSetting("car_detail_distance", "车辆细节距离",
			"车辆保持完整细节的距离，按游戏自身距离的比例。调低在多车战斗/爆炸时帮助最大；50% 时残骸小碎片更早消失，25% 及以下近处车辆也会显得有棱角。立即生效。",
			KindSelect, carDetailChoices, EffectNow, "quality", []string{PageAdvanced}),
		{Key: "draw_distance", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "绘制距离",
			About: "物体和草地保持细节的距离，按游戏自身数值的比例（20% 到 150%）。",
			Kind:  KindSelect, Choices: choicePairs("20%", "20%", "30%", "30%", "40%", "40%", "50%", "50%", "60%", "60%", "70%", "70%", "80%", "80%", "90%", "90%", "100%", "100%", "125%", "125%", "150%", "150%"),
			Default: "default", EnvVars: []string{"DARNER_DRAW_DISTANCE"}, Effect: EffectNow, Pages: []string{PageAdvanced}, Group: "quality"},
		{Key: "nvapi_cvv", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "NVAPI CPU-Visible VRAM (CVV)",
			About: "为支持 Resizable BAR 的 NVIDIA 显卡在 D3D12 GPU_UPLOAD 不可用时启用 CVV。默认关；下次启动生效。",
			Kind:  KindSwitch, Choices: cvvChoices, Default: "default",
			EnvVars: []string{"DARNER_CVV"}, Effect: EffectStart, Pages: []string{PageAdvanced}, Group: "quality"},
		{Key: "scaling_mode", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "渲染比例 (游戏)",
			About: "游戏自身渲染尺寸相对输出尺寸的比例；开启 DLSS 或 FSR 时由超分接管。",
			Kind:  KindSelect, Choices: scaleModeChoices, Default: "default", Effect: EffectNextStart,
			Pages: []string{PageAdvanced}, Group: "quality"},
		{Key: "taa", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "时间性抗锯齿",
			About: "游戏的时间性抗锯齿：0 为关闭，大于 0 为开启（游戏默认 1）。",
			Kind:  KindSelect, Choices: taaChoices, Default: "default", Effect: EffectReset,
			Pages: []string{PageAdvanced}, Group: "quality"},
		{Key: "sync_interval", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "垂直同步间隔",
			About: "每帧等待屏幕刷新的次数；仅在帧率上限为 0 时生效。",
			Kind:  KindSelect, Choices: syncChoices, Default: "default", Effect: EffectReset,
			Pages: []string{PageAdvanced}, Group: "display"},
		{Key: "gamma", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "Gamma",
			About: "画面伽马，默认 15（约 2.4）。",
			Kind:  KindSelect, Choices: gammaChoices, Default: "default", Effect: EffectNow,
			Pages: []string{PageAdvanced}, Group: "display"},
		{Key: "pipeline_cache_dir", File: KindSettings, FileLabel: settingsFile, Section: "layer", Label: "管线缓存目录",
			About: "编译后的管线（驱动 blob）与标题管线列表的保存目录，默认为缓存目录的 pipelines；环境变量 DARNER_PIPELINE_CACHE_DIR 优先。",
			Kind:  KindText, Default: "default", EnvVars: []string{"DARNER_PIPELINE_CACHE_DIR"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "layer"},
		{Key: "display_mode", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "无边框全屏",
			About: "窗口或无边框全屏，立即生效；游戏中也可用 Alt+Enter 切换。",
			Kind:  KindSegmented, Choices: displayModeChoices, Default: "default",
			EnvVars: []string{"DARNER_DISPLAY_MODE"}, Effect: EffectNow, Pages: []string{PageAdvanced}, Group: "display"},
		{Key: "hdr", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "HDR（先在 Windows 开启）",
			About: "Windows HDR 开启时使用原生 HDR10。",
			Kind:  KindSwitch, Choices: offOnChoices(), Default: "default",
			EnvVars: []string{"DARNER_HDR"}, Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "display"},
		{Key: "rebar", File: KindMenuStyle, FileLabel: menuFile, Label: "ReBAR",
			About: "【新版 Darner 此项恒定/未实现，修改不生效】处理器直接写入的显卡内存（Resizable BAR）。默认开启；在 BIOS 中开启 ReBAR 时生效。下次启动生效。",
			Kind:  KindSwitch, Choices: rebarChoices, Default: "1",
			EnvVars: []string{"DARNER_GPU_UPLOAD"}, Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "display"},
		{Key: "rrb", File: KindMenuStyle, FileLabel: menuFile, Label: "Reverse ReBAR（小显存）",
			About: "显存接近预算上限时把一部分数据放到系统内存，专为 8 GB 及以下显存设计，默认关闭。下次启动生效。",
			Kind:  KindSwitch, Choices: zeroOneChoices(), Default: "0",
			EnvVars: []string{"DARNER_RRB"}, Effect: EffectNextStart, Pages: []string{PageGraphics, PageAdvanced}, Group: "display"},
		{Key: "supersampling", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "超级采样",
			About: "【新版 Darner 尚未实现，修改不生效】在窗口尺寸之上渲染再由 Darner 缩放回窗口，画面更锐利平稳，开销接近以该更大尺寸运行；需要 16:9 分辨率，上限 3840x2160。下次启动生效。",
			Kind:  KindSelect, Choices: supersampleChoices, Default: "default",
			EnvVars: []string{"DARNER_SUPERSAMPLING"}, Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "display"},
		pictureSetting("hud_placement", "HUD 位置",
			"原生超宽屏输出时的实验性雷达位置。",
			KindSegmented, hudPlacementChoices, EffectNow, GroupDisplay, []string{PageAdvanced}, "DARNER_HUD_PLACEMENT"),
		pictureSetting("hud_scale", "HUD 缩放",
			"锚定在左下角的实验性雷达尺寸。在 3840x2160 下（引擎把界面画进画面本身），仅当启动时已开启 Frame Warp 才可用。",
			KindSelect, hudScaleChoices, EffectNow, GroupDisplay, []string{PageAdvanced}, "DARNER_HUD_SCALE"),
		pictureSetting("depth_of_field", "景深",
			"关闭：比焦点更近或更远的物体不模糊。着色器会重新翻译一次。",
			KindSwitch, offOnChoices(), EffectNow, GroupDisplay, []string{PageAdvanced}, "DARNER_DEPTH_OF_FIELD"),
		pictureSetting("first_person", "第一人称视角",
			"以角色视角观看，步行和驾驶时均可（游戏自带但没有按键可开启）。也可按 F7 切换。仅限游戏版本 1.0.2.1。",
			KindSwitch, offOnChoices(), EffectNow, GroupDisplay, []string{PageAdvanced}, "DARNER_FIRST_PERSON"),
		pictureSetting("first_person_prompt", "游戏内的第一人称按钮",
			"把游戏自带的第一/第三人称切换按钮加入屏幕上的按键提示。它可能会占用同一按钮上的其他提示，例如呼叫另一位角色的提示。关闭时：F7 或绑定的手柄按钮仍可切换视角。仅适用于游戏版本 b99f876b。",
			KindSwitch, offOnChoices(), EffectNow, GroupDisplay, []string{PageAdvanced}, "DARNER_FIRST_PERSON_PROMPT"),
		pictureSetting("first_person_fov", "第一人称视野",
			"16:9 下的基础水平视野（整度）。缩放仍然有效。",
			KindSelect, firstPersonFovChoices, EffectNow, GroupDisplay, []string{PageAdvanced}),
		pictureSetting("first_person_vehicle_fov", "第一人称视野（载具内）",
			"16:9 下的基础水平视野，坐在载具内时以角色视角。默认跟随步行视野。缩放仍然有效。立即生效。",
			KindSelect, fovOrGameChoices, EffectNow, GroupDisplay, []string{PageAdvanced}),
		pictureSetting("third_person_fov", "第三人称视野（步行）",
			"16:9 下的基础水平视野，步行时在角色身后。瞄准仍会缩放。立即生效。",
			KindSelect, firstPersonFovChoices, EffectNow, GroupDisplay, []string{PageAdvanced}),
		pictureSetting("third_person_vehicle_fov", "第三人称视野（载具内）",
			"16:9 下的基础水平视野，在角色所乘载具的后方。瞄准仍会缩放。立即生效。",
			KindSelect, firstPersonFovChoices, EffectNow, GroupDisplay, []string{PageAdvanced}),
		pictureSetting("vignette", "暗角",
			"关闭：去掉画面的暗角。着色器会重新翻译一次。",
			KindSwitch, offOnChoices(), EffectNow, GroupDisplay, []string{PageAdvanced}, "DARNER_VIGNETTE"),
		pictureSetting("aim_vignette", "瞄准与高速暗角",
			"关闭：瞄准或高速移动时没有暗角。需要游戏的 1.0.2.1 可执行文件；其他版本保持原样。",
			KindSwitch, offOnChoices(), EffectStart, GroupDisplay, []string{PageAdvanced}, "DARNER_AIM_VIGNETTE"),
		pictureSetting("dark_edges", "屏幕边缘压暗",
			"关闭：顶部、底部和两侧不压暗。着色器会重新翻译一次。",
			KindSwitch, offOnChoices(), EffectNow, GroupDisplay, []string{PageAdvanced}, "DARNER_DARK_EDGES"),
		pictureSetting("heat_haze", "热浪",
			"关闭：道路、火焰和排气口上方不再有热空气的扭曲；天空和大气保持不变。只去掉热浪（光照中的“堆碎片整理与热浪”还会跳过碎片整理）。着色器会重新翻译一次。下次启动时生效。",
			KindSwitch, offOnChoices(), EffectNow, GroupDisplay, []string{PageAdvanced}, "DARNER_HEAT_HAZE"),
		pictureSetting("darkening_strength", "屏幕变暗强度",
			"同时调整屏幕暗边和屏幕叠加层。100% 保持两种原始效果。选择“分别设置”可使用下面两行。重启后生效。",
			KindSelect, darkeningStrengthChoices, EffectNow, GroupDisplay, []string{PageAdvanced}, "DARNER_DARKENING_STRENGTH"),
		pictureSetting("screen_overlay", "屏幕叠加层",
			"关闭：画面上没有全屏纹理（针对顶部的暗带）。着色器会重新翻译一次。",
			KindSwitch, offOnChoices(), EffectNow, GroupDisplay, []string{PageAdvanced}, "DARNER_SCREEN_OVERLAY"),
		pictureSetting("lens_flare", "镜头光晕",
			"关闭：没有镜头光晕。需要游戏的 1.0.2.1 可执行文件；其他版本保持原样。",
			KindSwitch, offOnChoices(), EffectNow, GroupDisplay, []string{PageAdvanced}, "DARNER_LENS_FLARE"),
		pictureSetting("weather", "天气",
			"游戏默认 + 下雨：使用游戏自身的天气，雨天时会真正下雨。多变：天气卡住时雨、风暴和雾会回来；不跟随季节和剧情章节。需要游戏的 1.0.2.1 可执行文件。",
			KindSegmented, weatherChoices, EffectStart, GroupDisplay, []string{PageAdvanced}, "DARNER_WEATHER"),
		pictureSetting("mip_bias", "纹理 LOD 偏移",
			"游戏采样器读取的纹理级别：低于 0 更锐利（闪烁也更多），高于 0 更柔和。关闭和 0.00 都不添加任何偏移。自动（DLSS）按 NVIDIA 对渲染比例的建议：更锐利，但可能降低帧率，并使沥青路面和布料闪烁。自动柔和则少一个级别。重启游戏后生效。",
			KindSelect, mipBiasChoices, EffectStart, GroupDisplay, []string{PageAdvanced}, "DARNER_MIP_BIAS"),
		pictureSetting("panel_scale", "面板大小",
			"面板及其文字的大小。中面板在 100% 时占满可用高度，更小的值会缩小它。立即生效。",
			KindSelect, panelScaleChoices, EffectNow, GroupDisplay, []string{PageAdvanced}, "DARNER_PANEL_SCALE"),
		pictureSetting("panel_side", "性能面板位置",
			"把性能面板放在屏幕左上角（默认）或右上角。",
			KindSegmented, panelSideChoices, EffectNow, GroupDisplay, []string{PageAdvanced}, "DARNER_HUD_SIDE"),

		// ---- native settings.rs Target::Ours (PC program's own options) ----
		pictureSetting("adapter", "GPU",
			"在有多块显卡的电脑上由哪块显卡运行游戏。自动按通常顺序（高性能显卡优先）。列出的是自带显存 2 GB 及以上的显卡。",
			KindSelect, adapterChoices, EffectStart, GroupDisplay, []string{PageAdvanced}, "DARNER_ADAPTER"),
		pictureSetting("monitor", "显示器",
			"在有多台显示器的电脑上，游戏在哪台显示器上打开。自动使用 Windows 的主显示器。如果所选显示器未连接，游戏会在主显示器上打开。下次启动时生效。",
			KindSelect, monitorChoices, EffectStart, GroupDisplay, []string{PageGraphics}),
		pictureSetting("aspect_ratio", "画面比例",
			"画面的形状：仅限 Series X 的 2560x1440（3840x2160 或 Series S 不适用）。选择显示器的比例即可铺满；其他比例会显示黑边。16:9 即 2560x1440，3:2 为 2160x1440。",
			KindSelect, aspectRatioChoices, EffectStart, GroupDisplay, []string{PageAdvanced}, "DARNER_ASPECT"),
		pictureSetting("stretch", "拉伸至窗口",
			"用画面填满整个窗口，而不是加黑边保持比例。",
			KindSwitch, offOnChoices(), EffectNow, GroupDisplay, []string{PageAdvanced}, "DARNER_STRETCH"),
		pictureSetting("pause_bars", "暂停菜单和地图两侧的黑边",
			"宽屏上：暂停菜单和地图按 16:9 绘制，两侧显示黑边。关闭则在那里显示游戏世界。立即生效。",
			KindSwitch, offOnChoices(), EffectNow, GroupDisplay, []string{PageAdvanced}, "DARNER_PAUSE_BARS"),
		pictureSetting("cutscene_bars", "过场动画的黑边",
			"游戏在过场动画上下方显示的黑边。关闭则在那里显示场景；偶尔可能会看到原本被黑边遮住的东西。立即生效。",
			KindSwitch, offOnChoices(), EffectNow, GroupDisplay, []string{PageAdvanced}, "DARNER_CUTSCENE_BARS"),
		pictureSetting("pace", "帧节奏",
			"每帧恰好显示该数量的刷新周期，无 G-SYNC 时节奏更均匀。 会限制帧率。自动：从约 30 FPS 开始，电脑跟不上时会固定在更低的帧率，例如正好 25。 均匀：按时钟计时，电脑达不到帧率上限时，各帧以相等间隔显示；帧生成开启时不起作用。 默认关闭。",
			KindSegmented, paceChoices, EffectNow, "general", []string{PageAdvanced}, "DARNER_PACE"),
		pictureSetting("skip_intro", "跳过片头视频",
			"跳过只播放一次的视频（标志、片头），或包括菜单视频在内的所有视频。",
			KindSegmented, skipIntroChoices, EffectNow, "general", []string{PageAdvanced}, "DARNER_SKIP_INTRO"),
		pictureSetting("skip_start", "跳过开始画面",
			"开启后，自动应答等待 A（回车）的开始画面。默认关闭。",
			KindSwitch, offOnChoices(), EffectNow, "general", []string{PageAdvanced}, "DARNER_SKIP_START"),
		pictureSetting("dark_title", "深色标题栏",
			"深色窗口标题栏；“自动”跟随 Windows 主题。",
			KindSegmented, darkTitleChoices, EffectNow, "general", []string{PageAdvanced}, "DARNER_DARK_TITLE"),
		pictureSetting("keep_awake", "保持屏幕常亮",
			"开启后，游戏运行时屏幕保持常亮（手柄输入不算活动）。关闭后，由电源计划决定。默认开启。",
			KindSwitch, offOnChoices(), EffectNow, "general", []string{PageAdvanced}, "DARNER_KEEP_AWAKE"),
		pictureSetting("pause_idle", "闲置省电",
			"在暂停菜单、地图或 F1 中无输入达到该时长后，游戏以 5 FPS 运行；任意输入即恢复全速。默认关闭。",
			KindSegmented, pauseIdleChoices, EffectNow, "general", []string{PageAdvanced}, "DARNER_PAUSE_IDLE_SECS"),
		pictureSetting("record_side", "RENDER THREAD PRIORITY BOOST",
			"让绘制与录制线程以最高优先级运行，部分电脑可提高帧率，但繁忙场景可能抢占音频线程导致爆音。默认关闭；下次启动生效。",
			KindSwitch, offOnChoices(), EffectStart, "general", []string{PageAdvanced}, "DARNER_RECORD_SIDE"),
		pictureSetting("screenshot_folder", "SCREENSHOT FOLDER",
			"截图（F12 或手柄截图键）保存位置：Darner 目录的 screenshots、图片\\Darner 或视频\\捕获。立即生效；其他文件夹可通过 DARNER_SCREENSHOT_DIR 指定。",
			KindSegmented, screenshotFolderChoices, EffectNow, "general", []string{PageAdvanced}),
		pictureSetting("dsp_gain", "场景扬声器音量",
			"混响及场景中扬声器（电视、电话）相对其余声音的响度。默认 1。",
			KindSelect, dspGainChoices, EffectNow, "general", []string{PageAdvanced}, "DARNER_DSP_GAIN"),
		pictureSetting("preload_workers", "预编译线程数",
			"下一次着色器预加载的工作线程数。自动使用每个步骤的默认值；线程越少占用内存越少，电脑也更空闲。",
			KindSelect, preloadWorkersChoices, EffectStart, "general", []string{PageAdvanced}, "DARNER_PRELOAD_JOBS"),

		// ---- expert: Darner's Page::Untested settings ([untested] in settings.ini) ----
		expertSetting("desired_fps", "期望帧率", "游戏在上限之外保留的目标帧率，未发现读取方。", KindSegmented, rawChoices("30", "40", "60"), EffectNow),
		expertSetting("directional_shadow_quality", "太阳阴影品质", "太阳阴影品质。", KindSegmented, qualityChoices, EffectReset),
		expertSetting("global_illumination_quality", "全局光照品质", "全局光照品质。", KindSegmented, qualityChoices, EffectReset),
		expertSetting("graphics_quality_preset", "画质预设", "游戏画质预设编号，未发现读取方。", KindSegmented, rawChoices("0", "1", "2", "3"), EffectNow),
		expertSetting("lighting_quality", "光照品质", "光照品质。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("local_shadow_quality", "局部阴影品质", "局部光源阴影品质。", KindSegmented, qualityChoices, EffectReset),
		expertSetting("mirror_quality", "镜面反射品质", "镜面反射品质。", KindSegmented, qualityChoices, EffectReset),
		expertSetting("particle_quality", "粒子品质", "粒子效果品质。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("reflection_quality", "反射品质", "反射品质。开启光线重建时，每帧追踪反射光线的像素比例：低 四分之一，中 一半，高 四分之三，极高 全部。越高越干净，越低越快。", KindSegmented, qualityChoices, EffectNextStart),
		expertSetting("subsurface_scatter_quality", "次表面散射", "次表面散射品质（皮肤等材质）。", KindSegmented, qualityChoices, EffectReset),
		expertSetting("tessellation", "曲面细分", "曲面细分级别。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("texture_quality", "纹理品质（无效果）", "纹理品质，未发现读取方。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("volumetrics_quality", "体积效果品质", "体积效果（雾、光柱）的品质。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("volumetrics_raymarch_quality", "体积光线步进品质", "雾和光束沿每条光线采样的精细程度。", KindSegmented, qualityChoices, EffectReset),
		expertSetting("water_quality", "水面品质", "水面品质。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("async_compute_enabled", "异步计算", "允许游戏在异步计算队列上执行任务。", KindSwitch, offOnChoices(), EffectStart),
		expertSetting("alpha_transmission", "薄表面透光", "光线穿透薄表面（树叶、布料）的品质。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("bvh_quality", "光追结构品质", "光线追踪加速结构的品质。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("damage_models_enabled", "损毁模型", "载具和物体的损毁模型。", KindSwitch, offOnChoices(), EffectNow),
		expertSetting("decal_quality", "贴花品质", "贴花品质。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("decoration_texture_shift", "装饰纹理降级", "装饰纹理分辨率的 2 的幂次降级。", KindSegmented, rawChoices("0", "1", "2", "3"), EffectReset),
		expertSetting("deepsurface_quality", "深层地表品质", "深层地表（雪地、泥泞、沙地变形）的品质。", KindSegmented, qualityChoices, EffectReset),
		expertSetting("directional_screen_space_shadow_quality", "太阳屏幕阴影", "太阳屏幕空间阴影的品质。", KindSegmented, rawChoices("0", "1", "2", "3"), EffectNow),
		expertSetting("fur_display_quality", "毛发显示品质", "毛发显示品质。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("grass_lod", "草地细节距离", "草地细节的距离缩放。", KindSelect, rawChoices("0.25", "0.5", "0.75", "1", "1.5", "2", "4"), EffectNow),
		expertSetting("hair_gpu_memory_budget", "毛发显存预算", "显卡上的毛发显存预算。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("hair_simulation_quality", "毛发模拟品质", "毛发物理模拟品质。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("object_detail_distance", "物体细节距离", "物体细节的距离缩放。", KindSelect, rawChoices("0.25", "0.5", "0.75", "1", "1.5", "2", "4"), EffectNow),
		expertSetting("texture_distance_all", "纹理距离 (全部)", "所有纹理的细节距离缩放。", KindSelect, rawChoices("0.25", "0.5", "0.75", "1", "1.5", "2", "4"), EffectNow),
		expertSetting("texture_distance_high_mat", "纹理距离 (高材质)", "高细节材质的纹理距离缩放。", KindSelect, rawChoices("0.0625", "0.125", "0.1875", "0.25", "0.375", "0.5", "1"), EffectNow),
		expertSetting("texture_distance_medium_mat", "纹理距离 (中材质)", "中细节材质的纹理距离缩放。", KindSelect, rawChoices("0.125", "0.25", "0.375", "0.5", "0.75", "1", "2"), EffectNow),
		expertSetting("texture_distance_low_mat", "纹理距离 (低材质)", "低细节材质的纹理距离缩放。", KindSelect, rawChoices("0.25", "0.5", "0.75", "1", "1.5", "2", "4"), EffectNow),
		expertSetting("texture_distance_buildings", "纹理距离 (建筑)", "建筑纹理的细节距离缩放。", KindSelect, rawChoices("0.25", "0.5", "0.75", "1", "1.5", "2", "4"), EffectNow),
		expertSetting("texture_distance_objects", "纹理距离 (物体)", "物体纹理的细节距离缩放。", KindSelect, rawChoices("0.25", "0.5", "0.75", "1", "1.5", "2", "4"), EffectNow),
		expertSetting("texture_distance_hd_models", "纹理距离 (高清)", "高精度模型的纹理细节距离缩放。", KindSelect, rawChoices("0.25", "0.5", "0.75", "1", "1.5", "2", "4"), EffectNow),
		expertSetting("texture_distance_lone_hd", "纹理距离 (独立高清)", "无父级高精度模型的纹理细节距离缩放。", KindSelect, rawChoices("0.25", "0.5", "0.75", "1", "1.5", "2", "4"), EffectNow),
		expertSetting("texture_distance_distant", "纹理距离 (远景)", "远景模型的纹理细节距离缩放。", KindSelect, rawChoices("0.5", "1", "1.5", "2", "3", "4", "8"), EffectNow),
		expertSetting("texture_distance_far_1", "纹理距离 (超远 1)", "超远景模型 1 级纹理细节距离缩放。", KindSelect, rawChoices("1", "2", "3", "4", "6", "8", "16"), EffectNow),
		expertSetting("texture_distance_far_2", "纹理距离 (超远 2)", "超远景模型 2 级纹理细节距离缩放。", KindSelect, rawChoices("2", "4", "6", "8", "12", "16", "32"), EffectNow),
		expertSetting("texture_distance_far_3", "纹理距离 (超远 3)", "超远景模型 3 级纹理细节距离缩放。", KindSelect, rawChoices("4", "8", "12", "16", "24", "32", "64"), EffectNow),
		expertSetting("texture_distance_far_4", "纹理距离 (超远 4)", "超远景模型 4 级纹理细节距离缩放。", KindSelect, rawChoices("8", "16", "24", "32", "48", "64", "128"), EffectNow),
		expertSetting("small_cull_threshold", "小物体剔除阈值", "小于此尺寸的小物体将不会被绘制。", KindSelect, rawChoices("0", "0.5", "1", "2", "4"), EffectNow),
		expertSetting("texture_upgrades_a_frame", "每帧纹理升级数", "流式加载器每帧最多执行的纹理细节升级次数。", KindSelect, rawChoices("1", "2", "5", "10", "20", "40"), EffectNow),
		expertSetting("texture_streaming_quality", "纹理流式加载", "纹理流式加载品质。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("lens_flares_screen_res_div_exponent", "镜头光晕分辨率", "镜头光晕分辨率，按屏幕的 2 的幂次缩放。", KindSelect, rawChoices("0", "1", "2", "3", "4"), EffectNow),
		expertSetting("people_texture_limit", "行人纹理上限", "行人最高纹理品质。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("people_props_texture_limit", "行人配饰纹理", "行人配饰最高纹理品质。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("pom_quality", "视差遮蔽品质", "视差遮蔽贴图品质。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("rt_directional_shadows", "光追太阳阴影", "太阳阴影品质。高于“低”时，车辆自身的阴影可能消失。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("rt_local_shadows", "光追局部阴影", "局部光源阴影品质。高于“低”时，夜间路灯阴影可能消失。", KindSegmented, qualityChoices, EffectStart),
		expertSetting("rt_lod_light_shadows", "光追远景灯光", "远景灯光的光线追踪阴影。", KindSwitch, offOnChoices(), EffectNow),
		expertSetting("rt_dynamic_shadows", "光追动态阴影", "移动物体的光线追踪阴影。", KindSwitch, offOnChoices(), EffectNow),
		expertSetting("shadow_alpha_shadow_quality", "半透明阴影品质", "半透明表面的阴影品质。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("shadow_alpha_tinted_shadows", "半透明染色阴影", "半透明表面的染色阴影。", KindSwitch, offOnChoices(), EffectNow),
		expertSetting("shadow_grass_shadows", "草地阴影", "草地阴影品质。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("shadow_long_shadows", "长阴影", "长距离阴影。", KindSwitch, offOnChoices(), EffectNow),
		expertSetting("shadow_particle_shadows", "粒子阴影", "粒子阴影。", KindSwitch, offOnChoices(), EffectNow),
		expertSetting("shadow_soft_shadows", "软阴影", "柔和阴影。", KindSegmented, qualityChoices, EffectReset),
		expertSetting("sharpen_intensity", "锐化强度 (高级)", "高级设置中的第二锐化强度，未发现读取方。", KindSelect, rawChoices("0", "0.25", "0.5", "0.75", "1", "1.25", "1.5", "2"), EffectNow),
		expertSetting("ssro_sample_count", "屏幕空间采样", "屏幕空间反射与遮蔽的采样数。", KindSegmented, rawChoices("1", "2", "4", "8"), EffectNow),
		expertSetting("transfer_queues_enabled", "传输队列", "允许游戏使用传输队列。", KindSwitch, offOnChoices(), EffectNow),
		expertSetting("tree_quality", "树木品质", "树木品质。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("tree_tessellation_enabled", "树木曲面细分", "树木曲面细分。", KindSwitch, offOnChoices(), EffectNow),
		expertSetting("imposter_quality", "远景替代体品质", "远景平面替代体（Imposter）的品质。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("vehicle_lod_bias", "载具细节偏移", "载具细节偏移。", KindSelect, rawChoices("-1", "-0.5", "0", "0.5", "1"), EffectNow),
		expertSetting("vehicle_texture_limit", "载具纹理上限", "载具最高纹理品质。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("vehicle_hd_count", "高精度载具数", "同时保持高精度模型的载具数量。", KindSelect, rawChoices("0", "1", "2", "3", "4", "6", "8"), EffectNow),
		expertSetting("volumetrics_lighting_quality", "体积光照品质", "体积效果光照品质。", KindSegmented, qualityChoices, EffectReset),
		expertSetting("volumetrics_raymarch_resolution_unclamped", "体积全分辨率", "以未限制分辨率执行体积光线步进。", KindSwitch, offOnChoices(), EffectReset),
		expertSetting("water_lighting_quality", "水面光照品质", "水面光照品质。", KindSegmented, qualityChoices, EffectReset),
		expertSetting("water_reflection_res_x", "水面反射宽度", "水面反射宽度。", KindSegmented, rawChoices("256", "512", "1024", "2048"), EffectNow),
		expertSetting("water_reflection_res_y", "水面反射高度", "水面反射高度。", KindSegmented, rawChoices("128", "256", "512", "1024"), EffectNow),
		expertSetting("water_reflection_ssr", "水面屏幕反射", "水面屏幕空间反射。", KindSwitch, offOnChoices(), EffectNow),
		expertSetting("water_simulation_quality", "水体模拟品质", "水体模拟品质。", KindSegmented, qualityChoices, EffectReset),
		expertSetting("water_surface_wave_sim_quality", "水面波浪模拟", "水面波浪模拟品质。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("water_tessellation_quality", "水面曲面细分", "水面曲面细分。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("weapon_texture_limit", "武器纹理上限", "武器最高纹理品质。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("world_height_shadow_quality", "高度图阴影品质", "世界高度图阴影品质。", KindSegmented, rawChoices("0", "1", "2", "3"), EffectNow),
		expertSetting("map_msaa", "地图抗锯齿", "地图多重采样抗锯齿。", KindSwitch, offOnChoices(), EffectNow),
		expertSetting("vrs_enabled", "可变速率着色", "可变速率着色（VRS）。", KindSwitch, offOnChoices(), EffectNow),
		expertSetting("timecycle_quality", "昼夜效果品质", "昼夜时间循环效果品质。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("texture_level_bias", "纹理层级偏移", "手动添加的纹理层级偏移（小于 0 更锐利，大于 0 更模糊）。", KindSelect, rawChoices("-2", "-1", "-0.5", "0", "0.5", "1"), EffectNow),

		// ---- controls.ini common keys (controls page placeholder this round) ----
		{Key: "profile", File: KindControls, FileLabel: controlsFile, Label: "控制方案",
			About: "F1 控制页的键位方案：darner（默认）、classic、modern 或 custom。",
			Kind:  KindSelect, Choices: profileChoices, Default: "darner", Effect: EffectNextStart,
			Pages: []string{"controls"}, Group: "controls"},
		{Key: "enabled", File: KindControls, FileLabel: controlsFile, Label: "启用鼠标与键盘",
			About: "是否启用鼠标键盘控制（controls.ini 的 enabled；DARNER_MNK 优先）。",
			Kind:  KindSwitch, Choices: zeroOneChoices(), Default: "0",
			EnvVars: []string{"DARNER_MNK"}, Effect: EffectNow,
			Pages: []string{"controls"}, Group: "controls"},
		{Key: "sensitivity", File: KindControls, FileLabel: controlsFile, Label: "鼠标灵敏度",
			About: "鼠标移动时镜头转动的幅度（默认 1）。",
			Kind:  KindSelect, Choices: sensChoices, Default: "1",
			EnvVars: []string{"DARNER_MOUSE_SENS"}, Effect: EffectNow,
			Pages: []string{"controls"}, Group: "controls"},
		{Key: "invert_y", File: KindControls, FileLabel: controlsFile, Label: "鼠标 Y 轴反转",
			About: "向前移动鼠标会向下看。",
			Kind:  KindSwitch, Choices: zeroOneChoices(), Default: "0",
			EnvVars: []string{"DARNER_MOUSE_INVERT_Y"}, Effect: EffectNow,
			Pages: []string{"controls"}, Group: "controls"},
		{Key: "wheel_invert", File: KindControls, FileLabel: controlsFile, Label: "反转滚轮滚动",
			About: "反转鼠标滚轮的滚动方向。",
			Kind:  KindSwitch, Choices: zeroOneChoices(), Default: "0",
			EnvVars: []string{"DARNER_WHEEL_SCROLL_INVERT"}, Effect: EffectNow,
			Pages: []string{"controls"}, Group: "controls"},

		// ---- extra.rs STARTS (menu_style.ini / controls.ini) second-round audit ----
		{Key: "vehicle_auto_center", File: KindControls, FileLabel: controlsFile, Label: "驾驶视角自动回正",
			About: "鼠标移动镜头后，镜头会回到车辆后方。",
			Kind:  KindSegmented, Choices: choicePairs("1", "开", "auto", "自动", "0", "关"), Default: "1", EnvVars: []string{"DARNER_VEHICLE_AUTO_CENTER"},
			Effect: EffectNow, Pages: []string{PageControls}, Group: "controls"},
		{Key: "gas_rise", File: KindControls, FileLabel: controlsFile, Label: "键盘渐进油门",
			About: "在汽车和摩托车中，按住油门键后达到全油门所需的时间，让车辆起步时不打滑。短暂松开后会从原来的位置继续。关闭：立即全油门。立即生效。",
			Kind:  KindSelect, Choices: gasRiseChoices, Default: "0",
			Effect: EffectNow, Pages: []string{PageControls}, Group: "controls"},
		{Key: "lt_strength", File: KindControls, FileLabel: controlsFile, Label: "左扳机按键强度（瞄准/刹车）",
			About: "绑定左扳机的按键按下力度，100% 为全压。立即生效。",
			Kind:  KindSelect, Choices: strengthChoices(), Default: "100",
			Effect: EffectNow, Pages: []string{PageControls}, Group: "controls"},
		{Key: "rt_strength", File: KindControls, FileLabel: controlsFile, Label: "右扳机按键强度（射击/油门）",
			About: "绑定右扳机的按键按下力度，100% 为全压。立即生效。",
			Kind:  KindSelect, Choices: strengthChoices(), Default: "100",
			Effect: EffectNow, Pages: []string{PageControls}, Group: "controls"},
		{Key: "strength_step", File: KindControls, FileLabel: controlsFile, Label: "按键强度步进",
			About: "游戏中增减扳机强度的每步幅度。",
			Kind:  KindSelect, Choices: choicePairs("5", "5%", "1", "1%", "2", "2%", "10", "10%", "20", "20%", "25", "25%"), Default: "5",
			Effect: EffectNow, Pages: []string{PageControls}, Group: "controls"},
		{Key: "vibration_strength", File: KindControls, FileLabel: controlsFile, Label: "震动强度",
			About: "手柄握把震动强度，0% 关闭。立即生效。",
			Kind:  KindSelect, Choices: vibrationStrengthChoices(), Default: "100",
			Effect: EffectNow, Pages: []string{PageControls}, Group: "controls"},
		{Key: "trigger_vibration_strength", File: KindControls, FileLabel: controlsFile, Label: "扳机震动强度",
			About: "扳机震动强度，0% 关闭。立即生效。",
			Kind:  KindSelect, Choices: vibrationStrengthChoices(), Default: "100",
			Effect: EffectNow, Pages: []string{PageControls}, Group: "controls"},
		{Key: "vibration_gunfire_strength", File: KindControls, FileLabel: controlsFile, Label: "开火反馈强度",
			About: "Xbox 脉冲扳机开火反馈的强度，50% 为 Darner 原始强度。需开启开火扳机反馈。立即生效。",
			Kind:  KindSelect, Choices: vibrationFeedbackChoices(), Default: "50",
			Effect: EffectNow, Pages: []string{PageControls}, Group: "controls"},
		{Key: "vibration_gunfire_duration", File: KindControls, FileLabel: controlsFile, Label: "开火反馈时长",
			About: "开火反馈脉冲的时长，50% 为原始时长。立即生效。",
			Kind:  KindSelect, Choices: vibrationFeedbackChoices(), Default: "50",
			Effect: EffectNow, Pages: []string{PageControls}, Group: "controls"},
		{Key: "vibration_aim_strength", File: KindControls, FileLabel: controlsFile, Label: "瞄准反馈强度",
			About: "瞄准时左扳机反馈的强度，默认关（0%）。立即生效。",
			Kind:  KindSelect, Choices: vibrationFeedbackChoices(), Default: "0",
			Effect: EffectNow, Pages: []string{PageControls}, Group: "controls"},
		{Key: "vibration_vehicle_strength", File: KindControls, FileLabel: controlsFile, Label: "载具反馈强度",
			About: "载具反馈（刹车、打滑、换挡、损伤、碰撞）的强度，50% 为原始强度。立即生效。",
			Kind:  KindSelect, Choices: vibrationFeedbackChoices(), Default: "50",
			Effect: EffectNow, Pages: []string{PageControls}, Group: "controls"},
		{Key: "vibration_driving_strength", File: KindControls, FileLabel: controlsFile, Label: "驾驶反馈强度",
			About: "驾驶时扳机反馈的强度，默认关（0%）。立即生效。",
			Kind:  KindSelect, Choices: vibrationFeedbackChoices(), Default: "0",
			Effect: EffectNow, Pages: []string{PageControls}, Group: "controls"},
		{Key: "vibration_game", File: KindControls, FileLabel: controlsFile, Label: "游戏震动",
			About: "游戏自身的震动，关闭后只保留下方载具反馈。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1",
			Effect: EffectNow, Pages: []string{PageControls}, Group: "controls"},
		{Key: "vibration_braking", File: KindControls, FileLabel: controlsFile, Label: "载具反馈：刹车",
			About: "刹车时左扳机轻震，重刹时 ABS 脉冲。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1",
			Effect: EffectNow, Pages: []string{PageControls}, Group: "controls"},
		{Key: "vibration_traction", File: KindControls, FileLabel: controlsFile, Label: "载具反馈：打滑与漂移",
			About: "起步打滑或漂移时右扳机震动。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1",
			Effect: EffectNow, Pages: []string{PageControls}, Group: "controls"},
		{Key: "vibration_shifts", File: KindControls, FileLabel: controlsFile, Label: "载具反馈：换挡",
			About: "每次升挡时右扳机短震。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1",
			Effect: EffectNow, Pages: []string{PageControls}, Group: "controls"},
		{Key: "vibration_damage", File: KindControls, FileLabel: controlsFile, Label: "载具反馈：引擎损伤",
			About: "引擎重损时给油右扳机抖动。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1",
			Effect: EffectNow, Pages: []string{PageControls}, Group: "controls"},
		{Key: "vibration_crashes", File: KindControls, FileLabel: controlsFile, Label: "载具反馈：碰撞",
			About: "碰撞骤减速时双扳机震动。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1",
			Effect: EffectNow, Pages: []string{PageControls}, Group: "controls"},
		{Key: "vibration_landings", File: KindControls, FileLabel: controlsFile, Label: "载具反馈：落地",
			About: "腾空落地时双扳机震动。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1",
			Effect: EffectNow, Pages: []string{PageControls}, Group: "controls"},
		{Key: "vibration_gunfire", File: KindControls, FileLabel: controlsFile, Label: "开火扳机反馈",
			About: "Xbox 手柄脉冲扳机：步行时单发射击的后坐力、全自动射击时随武器变化的震动节奏，以及扣过扳机击发点时的清脆触感。默认关闭；立即生效。",
			Kind:  KindSwitch, Choices: choicePairs("0", "关", "1", "开"), Default: "0",
			Effect: EffectNow, Pages: []string{PageControls}, Group: "controls"},
		{Key: "mouse_linear_look", File: KindControls, FileLabel: controlsFile, Label: "鼠标不使用摇杆加速",
			About: "使用鼠标和键盘时，镜头随鼠标匀速转动：转得越久也不会加速，也没有响应曲线。手柄保持游戏原有手感。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1", EnvVars: []string{"DARNER_MOUSE_LINEAR_LOOK"},
			Effect: EffectNow, Pages: []string{PageControls}, Group: "controls"},
		{Key: "lmb_melee", File: KindControls, FileLabel: controlsFile, Label: "徒手时鼠标左键",
			About: "步行且未持武器时，B 或 X 替代鼠标左键原来的扳机输入。X + RT 同时发送两种输入。需要游戏版本 1.0.2.1。",
			Kind:  KindSegmented, Choices: choicePairs("0", "关", "b", "B", "x", "X", "1", "X + RT"), Default: "0", EnvVars: []string{"DARNER_LMB_MELEE"},
			Effect: EffectNow, Pages: []string{PageControls}, Group: "controls"},
		{Key: "controls", File: KindMenuStyle, FileLabel: menuFile, Label: "输入模式",
			About: "兼容层使用的输入设备：自动（手柄与键鼠同时可用）、仅键盘和鼠标，或仅手柄。",
			Kind:  KindSelect, Choices: choicePairs("auto", "自动", "mnk", "键盘和鼠标", "pad", "手柄", "dualsense", "DualSense（原生）"), Default: "auto",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "prompts", File: KindMenuStyle, FileLabel: menuFile, Label: "按键提示",
			About: "游戏显示的按钮：按所连接的手柄（自动）、自动但忽略鼠标（只由键盘按键切回键帽，鼠标移动或点击不再切换；仅对 Darner 自己的键鼠操作有效，TrueKeys 不适用）、Xbox、PlayStation、Nintendo 或键盘按键。下次启动生效。",
			Kind:  KindSelect, Choices: choicePairs("auto", "自动", "nomouse", "自动（忽略鼠标）", "xbox", "Xbox", "playstation", "PlayStation", "nintendo", "Nintendo", "keys", "键盘"), Default: "auto", EnvVars: []string{"DARNER_PROMPTS"},
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_triggers", File: KindMenuStyle, FileLabel: menuFile, Label: "自适应扳机",
			About: "将游戏的扳机效果和扳机震动发送到 DualSense。",
			Kind:  KindSegmented, Choices: choicePairs("auto", "自动", "1", "开", "0", "关"), Default: "auto", EnvVars: []string{"DARNER_DS_TRIGGERS"},
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_trigger_strength", File: KindMenuStyle, FileLabel: menuFile, Label: "扳机强度",
			About: "实时调节 DualSense 自适应扳机阻力强度（1 到 20，默认 10，或关闭）。",
			Kind:  KindSelect, Choices: choicePairs("10", "10（默认）", "off", "关", "1", "1", "2", "2", "3", "3", "4", "4", "5", "5", "6", "6", "7", "7", "8", "8", "9", "9", "11", "11", "12", "12", "13", "13", "14", "14", "15", "15", "16", "16", "17", "17", "18", "18", "19", "19", "20", "20"), Default: "10", EnvVars: []string{"DARNER_DS_TRIGGER_STRENGTH"},
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_lightbar", File: KindMenuStyle, FileLabel: menuFile, Label: "DualSense 灯条",
			About: "实时控制 DualSense LED 灯条：跟随游戏动态灯效、选择固定颜色或关闭 LED。",
			Kind:  KindSelect, Choices: choicePairs("dynamic", "动态（游戏）", "off", "关", "blue", "蓝色", "red", "红色", "amber", "琥珀色", "magenta", "品红色", "green", "绿色", "purple", "紫色", "white", "白色"), Default: "dynamic", EnvVars: []string{"DARNER_DS_LIGHTBAR"},
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_haptics", File: KindMenuStyle, FileLabel: menuFile, Label: "DUALSENSE 触觉反馈",
			About: "将游戏的 PadHaptics 子混音输出至 DualSense USB 致动器（3–4 声道）。已挂钩时实时生效。",
			Kind:  KindSegmented, Choices: choicePairs("auto", "自动", "1", "开", "0", "关"), Default: "auto", EnvVars: []string{"DARNER_DS_HAPTICS"},
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},

		// Darner v2026.12.26.01 STARTS additions.
		{Key: "sc_haptics", File: KindMenuStyle, FileLabel: menuFile, Label: "Steam Controller 触觉反馈",
			About: "2026 年款 Steam Controller（通过其接收器）：握把播放细腻振动，触控板播放扳机振动。关闭为普通振动。需要 SDL3.dll。立即生效。",
			Kind:  KindSegmented, Choices: choicePairs("1", "开", "0", "关"), Default: "1",
			Effect: EffectNow, Pages: []string{PageControls}, Group: "input"},
		{Key: "sc_gyro", File: KindMenuStyle, FileLabel: menuFile, Label: "陀螺仪瞄准（Steam Controller）",
			About: "2026 年款 Steam Controller（通过其接收器）：步行时按住左扳机，手柄转多少镜头就转多少。需要 SDL3.dll。立即生效。",
			Kind:  KindSelect, Choices: choicePairs("100", "100%", "off", "关", "25", "25%", "50", "50%", "75", "75%", "125", "125%", "150", "150%", "200", "200%", "250", "250%", "300", "300%"), Default: "100",
			Effect: EffectNow, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_gyro", File: KindMenuStyle, FileLabel: menuFile, Label: "陀螺仪瞄准（PlayStation）",
			About: "DualSense 和 DualShock 4：步行时按住 L2，手柄转动多少，镜头就转动多少。高于 100% 时转动幅度更大。摇杆照常使用。默认关闭。立即生效。",
			Kind:  KindSelect, Choices: choicePairs("off", "关", "25", "25%", "50", "50%", "75", "75%", "100", "100%", "125", "125%", "150", "150%", "200", "200%", "250", "250%", "300", "300%"), Default: "off",
			Effect: EffectNow, Pages: []string{PageControls}, Group: "input"},
		{Key: "cores", File: KindMenuStyle, FileLabel: menuFile, Label: "游戏只用一个芯粒",
			About: "适用于 12 或 16 核 Ryzen 9：开启后游戏线程只在缓存较大的那半处理器上运行，可能减轻城市卡顿，也可能损失少量帧数。关闭由 Windows 决定。立即生效。",
			Kind:  KindSegmented, Choices: choicePairs("free", "关", "ccd", "开"), Default: "free", EnvVars: []string{"DARNER_CORES"},
			Effect: EffectNow, Pages: []string{PageAdvanced}, Group: "general"},
		{Key: "fast_sim", File: KindMenuStyle, FileLabel: menuFile, Label: "快速模拟（实验性）",
			About: "降低部分远处物体的更新频率，并将模拟任务分配到多个 CPU 核心。当 CPU 成为性能瓶颈时，可能会提高帧率。需要重启游戏。",
			Kind:  KindSwitch, Choices: choicePairs("0", "关", "1", "开"), Default: "0", EnvVars: []string{"DARNER_FAST_SIM"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "general"},
		{Key: "ultrawide", File: KindMenuStyle, FileLabel: menuFile, Label: "超宽屏兼容性",
			About: "自动模式在屏幕比 16:9 宽或窄超过 1% 时（21:9、16:10、3:2、4:3），让界面与屏幕形状一致。启用后也适用于更小的宽度差异。禁用后保留原布局。需重启游戏。",
			Kind:  KindSegmented, Choices: choicePairs("auto", "自动", "enabled", "启用", "disabled", "禁用"), Default: "auto",
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "display"},
		{Key: "ultrawide_scale", File: KindMenuStyle, FileLabel: menuFile, Label: "超宽屏界面缩放",
			About: "同时缩放 HUD 和菜单。尺寸越小占用的显存越多。需重启游戏。",
			Kind:  KindSegmented, Choices: choicePairs("100", "100%", "80", "80%", "120", "120%"), Default: "100",
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "display"},
		{Key: "fog_filter", File: KindMenuStyle, FileLabel: menuFile, Label: "雾与烟过滤",
			About: "开启：消除光线在雾和烟中移动时游戏留下的细小图案。游戏每帧只计算雾中四分之一的点，其余取自之前的帧。开销很小。默认开启。立即生效。",
			Kind:  KindSegmented, Choices: choicePairs("1", "开", "0", "关"), Default: "1", EnvVars: []string{"DARNER_FOG_FILTER"},
			Effect: EffectNow, Pages: []string{PageAdvanced}, Group: "quality"},
		{Key: "water_filter", File: KindMenuStyle, FileLabel: menuFile, Label: "水面反射过滤",
			About: "开启后水面反射由周围光线沿波浪合成，减少流动水面颗粒感。仅开启光线追踪时有效；光线重建生成画面时不起作用。默认关闭。立即生效。",
			Kind:  KindSegmented, Choices: choicePairs("0", "关", "1", "开"), Default: "0", EnvVars: []string{"DARNER_WATER_FILTER"},
			Effect: EffectNow, Pages: []string{PageAdvanced}, Group: "quality"},

		{Key: "hair", File: KindMenuStyle, FileLabel: menuFile, Label: "头发",
			About: "由 DLSS 生成画面时头发的画法。精细：发丝一个像素宽，近处不模糊。柔和：发丝稍宽，适合觉得精细太锐利的人。与游戏相同：发丝较宽，并带游戏自己的模糊。不用 DLSS 时始终与游戏相同。",
			Kind:  KindSegmented, Choices: choicePairs("fine", "精细", "softer", "柔和", "game", "与游戏相同"), Default: "fine", EnvVars: []string{"DARNER_PC_RENDER_HAIR"},
			Effect: EffectNow, Pages: []string{PageAdvanced}, Group: "quality"},
		{Key: "glass_color", File: KindMenuStyle, FileLabel: menuFile, Label: "棕色啤酒瓶",
			About: "开启：游戏中显示为灰色并且闪烁的棕色啤酒瓶会恢复棕色：透过玻璃的光带上玻璃的颜色。其他薄的物体仍可能闪烁。几乎不影响性能。默认关闭。立即生效。",
			Kind:  KindSwitch, Choices: choicePairs("0", "关", "1", "开"), Default: "0", EnvVars: []string{"DARNER_GLASS_COLOR"},
			Effect: EffectNow, Pages: []string{PageAdvanced}, Group: "quality"},
		// DualSense fine controls + pc_controls/view_notice (native extra.rs STARTS).
		{Key: "ds_link", File: KindMenuStyle, FileLabel: menuFile, Label: "手柄连接方式",
			About: "自动：插着数据线就用数据线，否则用蓝牙。蓝牙：始终无线，充电时也一样。USB：没有数据线就没有触觉反馈和声音。立即生效。",
			Kind:  KindSegmented, Choices: choicePairs("auto", "自动", "bluetooth", "Bluetooth", "usb", "USB"), Default: "auto", EnvVars: []string{"DARNER_DS_LINK"},
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_aim_trigger", File: KindMenuStyle, FileLabel: menuFile, Label: "瞄准扳机（步行时 L2）",
			About: "单独设置这个扳机的强度，分步行（含乘客）和驾驶。“与扳机强度相同”跟随扳机强度。超过 10 比 PS5 更强，也更耗电。立即生效。",
			Kind:  KindSelect, Choices: ownTriggerStrengthChoices(), Default: "same",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_shoot_trigger", File: KindMenuStyle, FileLabel: menuFile, Label: "射击扳机（步行时 R2）",
			About: "单独设置这个扳机的强度，分步行（含乘客）和驾驶。“与扳机强度相同”跟随扳机强度。超过 10 比 PS5 更强，也更耗电。立即生效。",
			Kind:  KindSelect, Choices: ownTriggerStrengthChoices(), Default: "same",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_brake_trigger", File: KindMenuStyle, FileLabel: menuFile, Label: "刹车扳机（驾驶时 L2）",
			About: "单独设置这个扳机的强度，分步行（含乘客）和驾驶。“与扳机强度相同”跟随扳机强度。超过 10 比 PS5 更强，也更耗电。立即生效。",
			Kind:  KindSelect, Choices: ownTriggerStrengthChoices(), Default: "same",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_gas_trigger", File: KindMenuStyle, FileLabel: menuFile, Label: "油门扳机（驾驶时 R2）",
			About: "单独设置这个扳机的强度，分步行（含乘客）和驾驶。“与扳机强度相同”跟随扳机强度。超过 10 比 PS5 更强，也更耗电。立即生效。",
			Kind:  KindSelect, Choices: ownTriggerStrengthChoices(), Default: "same",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_stiffness", File: KindMenuStyle, FileLabel: menuFile, Label: "扳机持续阻力",
			About: "游戏时两个扳机始终有阻力，10 最强。更耗电。在菜单和地图中关闭。立即生效。",
			Kind:  KindSelect, Choices: choicePairs("off", "关", "1", "1", "2", "2", "3", "3", "4", "4", "5", "5", "6", "6", "7", "7", "8", "8", "9", "9", "10", "10"), Default: "off",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_speed_limiter", File: KindMenuStyle, FileLabel: menuFile, Label: "自适应限速器",
			About: "将 R2 保持在阻力点，即可按道路限速行驶。需要先启用自适应扳机（DualSense）。立即生效。",
			Kind:  KindSwitch, Choices: zeroOneChoices(), Default: "0",
			Effect: EffectNow, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_lightbar_first", File: KindMenuStyle, FileLabel: menuFile, Label: "灯条：第一位角色",
			About: "使用该角色时灯条的颜色。“与灯条相同”跟随灯条设置。警灯仍然优先。立即生效。",
			Kind:  KindSelect, Choices: ownLightbarChoices(), Default: "same",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_lightbar_second", File: KindMenuStyle, FileLabel: menuFile, Label: "灯条：第二位角色",
			About: "使用该角色时灯条的颜色。“与灯条相同”跟随灯条设置。警灯仍然优先。立即生效。",
			Kind:  KindSelect, Choices: ownLightbarChoices(), Default: "same",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_police_lights", File: KindMenuStyle, FileLabel: menuFile, Label: "灯条显示警灯",
			About: "被警察追捕时灯条闪红蓝光。关闭则保持你的颜色。立即生效。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_wanted_stars", File: KindMenuStyle, FileLabel: menuFile, Label: "玩家指示灯显示通缉星级",
			About: "触摸板下方的五个灯显示通缉星级；六星时全部闪烁。仅限 DualSense。立即生效。",
			Kind:  KindSwitch, Choices: choicePairs("0", "关", "1", "开"), Default: "0",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_haptics_boost", File: KindMenuStyle, FileLabel: menuFile, Label: "触觉反馈增强",
			About: "让 DualSense 的触觉反馈和振动比 PS5 上更强，USB 和蓝牙均可。最大约等于 Xbox 手柄的强度。立即生效。",
			Kind:  KindSelect, Choices: choicePairs("off", "关", "low", "低", "medium", "中", "high", "高", "max", "最大"), Default: "off",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_speaker", File: KindMenuStyle, FileLabel: menuFile, Label: "手柄扬声器",
			About: "通过 DualSense 自带的扬声器播放电话、导航和警用电台的声音，支持 USB 和蓝牙。“两者”：手柄和普通扬声器同时播放。立即生效。",
			Kind:  KindSegmented, Choices: choicePairs("pad", "仅手柄", "both", "两者", "0", "仅普通扬声器"), Default: "pad", EnvVars: []string{"DARNER_DS_SPEAKER"},
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_speaker_volume", File: KindMenuStyle, FileLabel: menuFile, Label: "手柄扬声器音量",
			About: "DualSense 自带扬声器的音量。立即生效。",
			Kind:  KindSelect, Choices: choicePairs("100", "100%", "90", "90%", "80", "80%", "70", "70%", "60", "60%", "50", "50%", "40", "40%", "30", "30%", "20", "20%", "10", "10%"), Default: "100", EnvVars: []string{"DARNER_DS_SPEAKER_VOLUME"},
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_phone", File: KindMenuStyle, FileLabel: menuFile, Label: "手柄播放电话和 GPS",
			About: "电话、通话和 GPS 从手柄播放。需要开启手柄扬声器。立即生效。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_police_radio", File: KindMenuStyle, FileLabel: menuFile, Label: "手柄播放警用电台",
			About: "警用电台从手柄播放。需要开启手柄扬声器。立即生效。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_mute_button", File: KindMenuStyle, FileLabel: menuFile, Label: "静音键",
			About: "按一下把手柄的声音切到普通扬声器，再按切回。声音在那边时按键亮起。立即生效。",
			Kind:  KindSwitch, Choices: choicePairs("0", "关", "1", "开"), Default: "0",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_touchpad", File: KindMenuStyle, FileLabel: menuFile, Label: "触摸板",
			About: "在地图上，单指移动，双指缩放。游戏中滑动相当于按键，默认是十字键。也支持 DualShock 4。立即生效。",
			Kind:  KindSelect, Choices: choicePairs("1", "地图和滑动", "map", "地图", "swipes", "滑动", "0", "关"), Default: "1", EnvVars: []string{"DARNER_DS_TOUCHPAD"},
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_touch_speed", File: KindMenuStyle, FileLabel: menuFile, Label: "触摸板灵敏度",
			About: "触摸板移动和缩放地图的速度。数值越高，较短的滑动也能识别。立即生效。",
			Kind:  KindSelect, Choices: choicePairs("5", "5", "1", "1", "2", "2", "3", "3", "4", "4", "6", "6", "7", "7", "8", "8", "9", "9", "10", "10"), Default: "5",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_touch_invert", File: KindMenuStyle, FileLabel: menuFile, Label: "触摸板地图反向",
			About: "关闭：手指往哪边，地图视角就往哪边。开启：手指拖动地图。立即生效。",
			Kind:  KindSwitch, Choices: choicePairs("0", "关", "1", "开"), Default: "0",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_swipe_up", File: KindMenuStyle, FileLabel: menuFile, Label: "向上滑动",
			About: "游戏中这个滑动按下的按键。需要在“触摸板”中开启滑动。立即生效。",
			Kind:  KindSelect, Choices: swipeChoices("up"), Default: "up",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_swipe_down", File: KindMenuStyle, FileLabel: menuFile, Label: "向下滑动",
			About: "游戏中这个滑动按下的按键。需要在“触摸板”中开启滑动。立即生效。",
			Kind:  KindSelect, Choices: swipeChoices("down"), Default: "down",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_swipe_left", File: KindMenuStyle, FileLabel: menuFile, Label: "向左滑动",
			About: "游戏中这个滑动按下的按键。需要在“触摸板”中开启滑动。立即生效。",
			Kind:  KindSelect, Choices: swipeChoices("left"), Default: "left",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_swipe_right", File: KindMenuStyle, FileLabel: menuFile, Label: "向右滑动",
			About: "游戏中这个滑动按下的按键。需要在“触摸板”中开启滑动。立即生效。",
			Kind:  KindSelect, Choices: swipeChoices("right"), Default: "right",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_swipe_up_hold", File: KindMenuStyle, FileLabel: menuFile, Label: "向上滑动并按住",
			About: "滑动后手指停住时一直按下的按键。关闭：只算滑动。需要在“触摸板”中开启滑动。立即生效。",
			Kind:  KindSelect, Choices: swipeChoices("off"), Default: "off",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_swipe_down_hold", File: KindMenuStyle, FileLabel: menuFile, Label: "向下滑动并按住",
			About: "滑动后手指停住时一直按下的按键。关闭：只算滑动。需要在“触摸板”中开启滑动。立即生效。",
			Kind:  KindSelect, Choices: swipeChoices("off"), Default: "off",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_swipe_left_hold", File: KindMenuStyle, FileLabel: menuFile, Label: "向左滑动并按住",
			About: "滑动后手指停住时一直按下的按键。关闭：只算滑动。需要在“触摸板”中开启滑动。立即生效。",
			Kind:  KindSelect, Choices: swipeChoices("off"), Default: "off",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "ds_swipe_right_hold", File: KindMenuStyle, FileLabel: menuFile, Label: "向右滑动并按住",
			About: "滑动后手指停住时一直按下的按键。关闭：只算滑动。需要在“触摸板”中开启滑动。立即生效。",
			Kind:  KindSelect, Choices: swipeChoices("off"), Default: "off",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "pc_controls", File: KindMenuStyle, FileLabel: menuFile, Label: "键盘和鼠标操作",
			About: "TrueKeys：每个按键直接执行游戏自带的动作，提示会显示你的按键。按键和选项在 truekeys.ini 中，保存后一秒内生效。Darner：Darner 自己的操作方式，使用本页的按键绑定。下次启动生效。自带键盘鼠标操作的模组会取代两者。其他程序：键盘和鼠标交给 Darner 无法自动识别的模组或外部程序，TrueKeys 和 Darner 自己的操作都会关闭。",
			Kind:  KindSegmented, Choices: choicePairs("truekeys", "TrueKeys", "darner", "Darner", "external", "其他程序"), Default: "truekeys", EnvVars: []string{"DARNER_PC_CONTROLS"},
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "view_notice", File: KindMenuStyle, FileLabel: menuFile, Label: "视角切换提示",
			About: "在第一人称和第三人称之间切换（F7 或手柄按键）时，屏幕底部显示当前视角的文字。隐藏：切换视角时不显示文字。立即生效。",
			Kind:  KindSegmented, Choices: choicePairs("1", "显示", "0", "隐藏"), Default: "1",
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "general"},
		{Key: "view_key", File: KindMenuStyle, FileLabel: menuFile, Label: "F7 切换视角",
			About: "按 F7 键在第一人称和第三人称之间切换。关：按键无作用；第一人称视角选项和手柄按键仍可切换。立即生效。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1",
			Effect: EffectNow, Pages: []string{PageControls}, Group: "controls"},
		{Key: "mod_keys", File: KindMenuStyle, FileLabel: menuFile, Label: "F1 至 F4 归 Darner 使用",
			About: "开：F1 打开此菜单，F2、F3、F4 分别显示或隐藏 FPS 限制因素、统计面板和 FPS 行。关：Darner 把这四个键留给模组。F10 仍可打开此菜单，所有项目都能在这里切换。立即生效。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1",
			Effect: EffectNow, Pages: []string{PageControls}, Group: "controls"},
		{Key: "f10_key", File: KindMenuStyle, FileLabel: menuFile, Label: "F10 打开此菜单",
			About: "开：F10 与 F1 一样打开此菜单。关：F10 在 Darner 中不起作用，留给游戏之外使用它的程序。如果 F1 至 F4 已留给模组，F10 仍会打开菜单。立即生效。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1",
			Effect: EffectNow, Pages: []string{PageControls}, Group: "controls"},
		{Key: "quiet_behind", File: KindMenuStyle, FileLabel: menuFile, Label: "后台静音",
			About: "开：其他窗口在前台时游戏静音，游戏本身继续运行。关：始终有声音。立即生效。默认关。",
			Kind:  KindSwitch, Choices: choicePairs("0", "关", "1", "开"), Default: "0",
			Effect: EffectNow, Pages: []string{PageAdvanced}, Group: "general"},
		{Key: "fps_behind", File: KindMenuStyle, FileLabel: menuFile, Label: "后台帧率上限",
			About: "其他窗口在前台时每秒的最高帧数，显卡负担更小。回到游戏后恢复平时的上限。立即生效。默认关。",
			Kind:  KindSegmented, Choices: choicePairs("0", "关", "60", "60 FPS", "30", "30 FPS"), Default: "0",
			Effect: EffectNow, Pages: []string{PageAdvanced}, Group: "general"},
		{Key: "screenshot_name", File: KindMenuStyle, FileLabel: menuFile, Label: "截图命名",
			About: "新截图的文件名。按回车打开输入框：可输入任意文字，[date]、[time] 和 [number] 会替换为日期、时间和编号。例如“海滩 [date] [number]”会变成“海滩 2026-12-29 0001.png”。不会覆盖任何已有图片。重置后恢复为“Darner_[date]_[time]”。立即生效。",
			Kind:  KindText, Default: "default",
			Effect: EffectNow, Pages: []string{PageAdvanced}, Group: "general"},
		// controls.ini keys outside STARTS (share.rs / controls_ini.rs).
		{Key: "keyboard_driving", File: KindControls, FileLabel: controlsFile, Label: "键盘驾驶",
			About: "用键盘按键驾驶车辆（前进/刹车/转向），下次启动生效。",
			Kind:  KindSwitch, Choices: zeroOneChoices(), Default: "0",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "controls"},
		{Key: "walk_scale", File: KindControls, FileLabel: controlsFile, Label: "步行速度比例",
			About: "步行键的速度比例（0.05 到 1）。",
			Kind:  KindSelect, Choices: rawChoices("1", "0.75", "0.5", "0.25", "0.1"), Default: "1",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "controls"},
		{Key: "show_menu", File: KindControls, FileLabel: controlsFile, Label: "菜单按键",
			About: "打开/关闭 Darner 菜单的按键，默认 F1, F10。填 none 解绑。下次启动生效。",
			Kind:  KindText, Default: "F1, F10",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "controls"},
		{Key: "show_limits", File: KindControls, FileLabel: controlsFile, Label: "限制面板按键",
			About: "显示帧率限制因素面板的按键，默认 F2。填 none 解绑。下次启动生效。",
			Kind:  KindText, Default: "F2",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "controls"},
		{Key: "show_stats", File: KindControls, FileLabel: controlsFile, Label: "统计面板按键",
			About: "显示统计面板的按键，默认 F3。填 none 解绑。下次启动生效。",
			Kind:  KindText, Default: "F3",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "controls"},
		{Key: "show_fps", File: KindControls, FileLabel: controlsFile, Label: "FPS 行按键",
			About: "显示 FPS 行的按键，默认 F4。填 none 解绑。下次启动生效。",
			Kind:  KindText, Default: "F4",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "controls"},
		{Key: "show_panels", File: KindControls, FileLabel: controlsFile, Label: "性能面板按键",
			About: "切换性能面板大小的按键，默认 F9。填 none 解绑。下次启动生效。",
			Kind:  KindText, Default: "F9",
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "controls"},
		{Key: "perf_overlay", File: KindMenuStyle, FileLabel: menuFile, Label: "启动时的性能面板 (F9)",
			About: "启动时性能面板的大小。游戏中按 F9 在小、中、大和关闭之间切换。",
			Kind:  KindSegmented, Choices: choicePairs("0", "关", "mini", "小", "1", "中", "large", "大"), Default: "0", EnvVars: []string{"DARNER_PERF_OVERLAY"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "panel"},
		{Key: "building_notice", File: KindMenuStyle, FileLabel: menuFile, Label: "游戏中的着色器提示",
			About: "游戏过程中画面等待着色器时出现的小窗口。隐藏：画面等待的时间不变，只是不显示窗口。启动前的准备进度仍会显示。立即生效。",
			Kind:  KindSwitch, Choices: choicePairs("1", "显示", "0", "隐藏"), Default: "1",
			Effect: EffectNow, Pages: []string{PageAdvanced}, Group: "panel"},
		{Key: "advisor", File: KindMenuStyle, FileLabel: menuFile, Label: "启动提示",
			About: "启动时顾问的检查（着色器堆、内存速度）写入日志。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1", EnvVars: []string{"DARNER_ADVISOR"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "general"},
		{Key: "panel_corner", File: KindMenuStyle, FileLabel: menuFile, Label: "帧率和统计面板位置",
			About: "选择帧率栏和统计面板的位置。 可放在四个角中的任意一个， 避免挡住游戏本身的界面。",
			Kind:  KindSelect, Choices: choicePairs("top-left", "左上", "top-center", "顶部居中", "top-right", "右上", "bottom-left", "左下", "bottom-center", "底部居中", "bottom-right", "右下"), Default: "top-left", EnvVars: []string{"DARNER_PANEL_CORNER"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "panel"},
		{Key: "panel_opacity", File: KindMenuStyle, FileLabel: menuFile, Label: "面板背景",
			About: "中面板和大面板背景的不透明度。立即生效。",
			Kind:  KindSelect, Choices: choicePairs("75", "75%", "0", "0%", "25", "25%", "50", "50%", "100", "100%"), Default: "75", EnvVars: []string{"DARNER_PANEL_OPACITY"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "panel"},
		{Key: "panel_color", File: KindMenuStyle, FileLabel: menuFile, Label: "面板颜色",
			About: "面板背后的背景颜色。立即生效。",
			Kind:  KindSelect, Choices: choicePairs("darner", "Darner", "black", "黑色", "plum", "梅紫", "graphite", "石墨灰", "navy", "海军蓝", "petrol", "石油蓝", "forest", "森林绿", "wine", "酒红", "violet", "紫罗兰", "brown", "棕色", "midnight", "午夜蓝"), Default: "darner", EnvVars: []string{"DARNER_PANEL_COLOR"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "panel"},
		{Key: "panel_font", File: KindMenuStyle, FileLabel: menuFile, Label: "面板字体",
			About: "F3 面板和小面板的字体。Consolas 是面板最初使用的字体。立即生效。",
			Kind:  KindSegmented, Choices: choicePairs("bahnschrift", "Bahnschrift", "consolas", "Consolas"), Default: "bahnschrift", EnvVars: []string{"DARNER_PANEL_FONT"},
			Effect: EffectNow, Pages: []string{PageAdvanced}, Group: "panel"},
		{Key: "panel_small_detail", File: KindMenuStyle, FileLabel: menuFile, Label: "帧时间和 1% 低帧",
			About: "帧率后的帧时间和 1% 低帧（小面板）。立即生效。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1", EnvVars: []string{"DARNER_PANEL_SMALL_DETAIL"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "panel"},
		{Key: "hdr_paper_white", File: KindMenuStyle, FileLabel: menuFile, Label: "HDR 纸白亮度",
			About: "HDR 下菜单/HUD/白色区域亮度（尼特），默认 150。立即生效。",
			Kind:  KindSelect, Choices: choicePairs("150", "150 NITS", "80", "80 NITS", "100", "100 NITS", "200", "200 NITS", "250", "250 NITS", "300", "300 NITS", "400", "400 NITS", "500", "500 NITS"), Default: "150", EnvVars: []string{"DARNER_HDR_PAPER_WHITE"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: GroupDisplay},
		{Key: "hdr_max_nits", File: KindMenuStyle, FileLabel: menuFile, Label: "HDR 峰值亮度",
			About: "告知游戏的屏幕峰值亮度，自动读取或手动设定。重启生效。",
			Kind:  KindSelect, Choices: choicePairs("auto", "自动", "400", "400 NITS", "600", "600 NITS", "800", "800 NITS", "1000", "1000 NITS", "1500", "1500 NITS", "2000", "2000 NITS", "4000", "4000 NITS"), Default: "auto", EnvVars: []string{"DARNER_HDR_MAX_NITS"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: GroupDisplay},
		{Key: "map_drag_invert", File: KindMenuStyle, FileLabel: menuFile, Label: "反转地图拖动",
			About: "用鼠标反向拖动地图。",
			Kind:  KindSwitch, Choices: choicePairs("0", "关", "1", "开"), Default: "0", EnvVars: []string{"DARNER_MAP_DRAG_INVERT"},
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "dualsense", File: KindMenuStyle, FileLabel: menuFile, Label: "PlayStation 手柄",
			About: "通过 USB 和蓝牙支持 DualSense 和 DualShock 4。",
			Kind:  KindSegmented, Choices: choicePairs("auto", "自动", "1", "开", "0", "关"), Default: "auto", EnvVars: []string{"DARNER_DUALSENSE"},
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "stream_budget", File: KindMenuStyle, FileLabel: menuFile, Label: "流式加载预算",
			About: "游戏流式加载纹理和几何体所用的内存（替代主机的）：显存较小的显卡可调低。",
			Kind:  KindSelect, Choices: choicePairs("", "默认", "2000", "2000 MB", "2200", "2200 MB", "2500", "2500 MB", "3000", "3000 MB", "4000", "4000 MB", "5000", "5000 MB", "6000", "6000 MB"), Default: "",
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "memory"},
		{Key: "card_budget", File: KindMenuStyle, FileLabel: menuFile, Label: "显存上限",
			About: "游戏力求使用的最大显存。调低可给其他程序留出空间，但纹理可能更晚载入。自动：Windows 分给显卡的量，8 GB 及以下的显卡再少 512 MB。",
			Kind:  KindSelect, Choices: choicePairs("", "默认", "4096", "4096 MB", "5120", "5120 MB", "6144", "6144 MB", "7168", "7168 MB", "8192", "8192 MB", "9216", "9216 MB", "10240", "10240 MB", "11264", "11264 MB", "12288", "12288 MB", "14336", "14336 MB", "16384", "16384 MB", "18432", "18432 MB", "20480", "20480 MB", "22528", "22528 MB"), Default: "",
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "memory"},
		{Key: "host_cache", File: KindMenuStyle, FileLabel: menuFile, Label: "RAM→VRAM 纹理缓存",
			About: "从显卡显存中被换出的纹理会保存在显卡可直接读取的系统内存中，再次需要时由复制队列直接拷回，无需重新读取文件或占用处理器。自动（默认）按空闲内存和提交余量选择上限（最多为电脑内存的四分之一且不超过 16 GB，不计缓存自身占用）；关闭则禁用缓存；固定大小会限制缓存上限。立即生效。",
			Kind:  KindSelect, Choices: hostCacheChoices, Default: "auto",
			Effect: EffectNow, Pages: []string{PageAdvanced}, Group: "memory"},
		{Key: "wc_no_back", File: KindMenuStyle, FileLabel: menuFile, Label: "跳过大块回拷",
			About: "【新版 Darner 此项恒定/未实现，修改不生效】开：着色器写入游戏写合并内存中大缓冲区的内容留在显卡上，不再每帧拷回电脑。更快。仅在测试画面缺失部分时关闭。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1", EnvVars: []string{"DARNER_WC_NO_BACK"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "memory"},
		{Key: "texture_no_wait", File: KindMenuStyle, FileLabel: menuFile, Label: "纹理不等待",
			About: "【新版 Darner 此项恒定/未实现，修改不生效】开：读取正被运行时重新映射的游戏内存时立即经由系统读取，而不等待，因此纹理可能稍晚出现。关：读取会等待（最多 0.1 秒）。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1", EnvVars: []string{"DARNER_TEXTURE_NO_WAIT"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "memory"},
		{Key: "ram_trim", File: KindMenuStyle, FileLabel: menuFile, Label: "内存修剪",
			About: "内存不足时，游戏未触碰的内存交还给 Windows。默认：驱动的着色器缓存文件。轻度：也包括其他只读文件。全部：一次全部交还（短暂卡顿）。创建着色器时从不进行。",
			Kind:  KindSegmented, Choices: choicePairs("driver-cache", "驱动缓存", "soft", "轻度", "whole", "全部", "off", "关"), Default: "driver-cache", EnvVars: []string{"DARNER_RAM_TRIM"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "memory"},
		{Key: "pipeline_release", File: KindMenuStyle, FileLabel: menuFile, Label: "释放闲置管线",
			About: "开：预先创建的管线会被释放，直到绘制需要时再载入：占用更少内存。若游戏卡顿可尝试关闭。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1", EnvVars: []string{"DARNER_PIPELINE_RELEASE"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "memory"},
		{Key: "audio_heap_lock", File: KindMenuStyle, FileLabel: menuFile, Label: "音频常驻内存",
			About: "开：游戏音频（最多 1 GB）常驻内存，防止长时间游玩时出现爆音。",
			Kind:  KindSwitch, Choices: choicePairs("0", "关", "1", "开"), Default: "0", EnvVars: []string{"DARNER_AUDIO_HEAP_LOCK"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "memory"},
		{Key: "chroma_scrub", File: KindMenuStyle, FileLabel: menuFile, Label: "植被斑点修复",
			About: "【新版 Darner 此项恒定/未实现，修改不生效】开：光线追踪关闭时，去除旧光照探针在叶片边缘留下的绿色和青色斑点。默认关。",
			Kind:  KindSwitch, Choices: choicePairs("0", "关", "1", "开"), Default: "0", EnvVars: []string{"DARNER_AMBIENT_CHROMA_SCRUB"},
			Effect: EffectNextStart, Pages: []string{PageFrameGen}, Group: GroupRay},
		{Key: "movie_gate", File: KindMenuStyle, FileLabel: menuFile, Label: "过场中暂停帧生成",
			About: "【新版 Darner 此项恒定/未实现，修改不生效】开启后，在播放影片时暂停帧生成。 游戏在开放场景中几乎每帧都处理影片， 开启此项可能让帧生成一直处于暂停状态。",
			Kind:  KindSwitch, Choices: choicePairs("0", "关", "1", "开"), Default: "0", EnvVars: []string{"DARNER_MOVIE_GATE"},
			Effect: EffectNextStart, Pages: []string{PageFrameGen}, Group: GroupFrameGen},
		{Key: "cutscene_gate", File: KindMenuStyle, FileLabel: menuFile, Label: "过场动画中暂停帧生成",
			About: "开：过场动画播放时暂停帧生成，结束后恢复，使过场声音和节奏保持正常。游戏过程中仍使用帧生成。请用它代替“影片中暂停帧生成”，后者在世界中几乎一直暂停。需要游戏版本 1.0.2.1。重启后生效。默认：关。",
			Kind:  KindSwitch, Choices: choicePairs("0", "关", "1", "开"), Default: "0", EnvVars: []string{"DARNER_CUTSCENE_GATE"},
			Effect: EffectNextStart, Pages: []string{PageFrameGen}, Group: GroupFrameGen},
		{Key: "force_mfg_rtx40", File: KindMenuStyle, FileLabel: menuFile, Label: "RTX 40 强制 3 倍帧生成（模组）",
			About: "通过 MFG 解锁模组在 RTX 40 系列上使用 3 倍 DLSS 帧生成。 RTX 40 系列没有 Flip Metering，帧间隔可能比 2 倍模式更不均匀。 显卡不支持 3 倍时保留 2 倍。下次启动生效。",
			Kind:  KindSwitch, Choices: choicePairs("0", "关", "1", "开"), Default: "0", EnvVars: []string{"DARNER_FORCE_MFG_RTX40"},
			Effect: EffectNextStart, Pages: []string{PageFrameGen}, Group: GroupFrameGen},
		{Key: "what_limits_fps", File: KindMenuStyle, FileLabel: menuFile, Label: "帧率瓶颈提示（F2）",
			About: "顶部提示会标出帧率瓶颈， 例如显卡、CPU 或仍在编译的着色器，并给出建议。 游戏中按 F2 可以切换显示。",
			Kind:  KindSwitch, Choices: choicePairs("0", "关", "1", "开"), Default: "0", EnvVars: []string{"DARNER_ADVISOR"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "panel"},
		{Key: "fps_line", File: KindMenuStyle, FileLabel: menuFile, Label: "顶部帧率显示 (F4)",
			About: "在屏幕顶部显示帧率 以及单帧耗时。游戏中按 F4 可以切换显示。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1", EnvVars: []string{"DARNER_FPS_LINE"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "panel"},
		{Key: "stats_see", File: KindMenuStyle, FileLabel: menuFile, Label: "透明度",
			About: "调整帧率栏和统计面板背景的透明度。 文字始终清晰显示。此项立即生效。",
			Kind:  KindSelect, Choices: choicePairs("", "关闭（不透明）", "0", "0%", "25", "25%", "50", "50%", "75", "75%", "100", "100%"), Default: "", EnvVars: []string{"DARNER_PANEL_SEE"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "panel"},
		{Key: "stats_fps", File: KindMenuStyle, FileLabel: menuFile, Label: "帧率与帧耗时",
			About: "显示帧率、每帧耗时，以及 近期最大帧耗时，卡顿时该值会升高。",
			Kind:  KindSwitch, Choices: choicePairs("1", "显示", "0", "隐藏"), Default: "1", EnvVars: []string{"DARNER_PANEL_FPS"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "panel"},
		{Key: "stats_game", File: KindMenuStyle, FileLabel: menuFile, Label: "主机与构建版本",
			About: "显示当前模拟的主机模式（Series X 或 S） 以及 Darner 构建版本。",
			Kind:  KindSwitch, Choices: choicePairs("1", "显示", "0", "隐藏"), Default: "1", EnvVars: []string{"DARNER_PANEL_GAME"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "panel"},
		{Key: "stats_picture", File: KindMenuStyle, FileLabel: menuFile, Label: "分辨率、DLSS、光线追踪",
			About: "显示内部渲染与输出分辨率、DLSS 模式和模型， 以及帧生成和光线追踪模式。",
			Kind:  KindSwitch, Choices: choicePairs("1", "显示", "0", "隐藏"), Default: "1", EnvVars: []string{"DARNER_PANEL_PICTURE"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "panel"},
		{Key: "stats_gpu", File: KindMenuStyle, FileLabel: menuFile, Label: "GPU 耗时与绘制次数",
			About: "显示 GPU 单帧处理时间、游戏等待 GPU 的时间、 每帧绘制次数以及跳过的绘制次数。 GPU 满载时，显卡性能会限制帧率。",
			Kind:  KindSwitch, Choices: choicePairs("1", "显示", "0", "隐藏"), Default: "1", EnvVars: []string{"DARNER_PANEL_GPU"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "panel"},
		{Key: "stats_gpu_temp", File: KindMenuStyle, FileLabel: menuFile, Label: "GPU 温度",
			About: "GPU 温度（°C），约每秒读取一次。仅限 NVIDIA 显卡，其他显卡不显示此行。没有 CPU 温度：Windows 不提供无需管理员权限的读取方式。默认关闭。",
			Kind:  KindSwitch, Choices: choicePairs("0", "关", "1", "开"), Default: "0", EnvVars: []string{"DARNER_PANEL_GPU_TEMP"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "panel"},
		{Key: "stats_memory", File: KindMenuStyle, FileLabel: menuFile, Label: "游戏内存与显存",
			About: "显示游戏的内存、已用显存及显存预算， 以及显卡使用的共享内存。",
			Kind:  KindSwitch, Choices: choicePairs("1", "显示", "0", "隐藏"), Default: "1", EnvVars: []string{"DARNER_PANEL_MEMORY"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "panel"},
		{Key: "stats_cpu", File: KindMenuStyle, FileLabel: menuFile, Label: "CPU 占用与可用内存",
			About: "显示游戏和整台电脑的 CPU 占用。 同时显示可用内存和剩余可提交内存。",
			Kind:  KindSwitch, Choices: choicePairs("1", "显示", "0", "隐藏"), Default: "1", EnvVars: []string{"DARNER_PANEL_CPU"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "panel"},
		{Key: "stats_specs", File: KindMenuStyle, FileLabel: menuFile, Label: "电脑配置（CPU、内存、GPU）",
			About: "显示 CPU 型号与实时频率、内存容量与速度， 以及 GPU 型号与显存。",
			Kind:  KindSwitch, Choices: choicePairs("1", "显示", "0", "隐藏"), Default: "1", EnvVars: []string{"DARNER_PANEL_SPECS"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "panel"},
		{Key: "stats_graphs", File: KindMenuStyle, FileLabel: menuFile, Label: "趋势图",
			About: "用趋势图显示过去两分钟的帧率、 显示内存和显存占用。条形图显示提交线程耗时 （标线对应 30 FPS）和显存分布，悬停可查看详情。",
			Kind:  KindSwitch, Choices: choicePairs("1", "显示", "0", "隐藏"), Default: "1", EnvVars: []string{"DARNER_PANEL_GRAPHS"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "panel"},
		{Key: "stats_cost", File: KindMenuStyle, FileLabel: menuFile, Label: "面板绘制开销",
			About: "显示统计面板每帧耗时（微秒）。 供测试使用，默认关闭。",
			Kind:  KindSwitch, Choices: choicePairs("0", "关", "1", "开"), Default: "0", EnvVars: []string{"DARNER_PANEL_COST"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "panel"},
		{Key: "tearing", File: KindMenuStyle, FileLabel: menuFile, Label: "画面撕裂（无垂直同步）",
			About: "开启后，帧一就绪即显示（G-SYNC/FreeSync 下不撕裂）。 关闭后，等待屏幕刷新。 默认开启。下次启动生效。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1", EnvVars: []string{"DARNER_TEARING"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: GroupDisplay},
		{Key: "achievements", File: KindMenuStyle, FileLabel: menuFile, Label: "成就",
			About: "开：游戏成就保存在本机，解锁时显示通知，暂停菜单中有“成就”项。关：不保存也不显示任何内容，该项消失。下次启动时生效。默认开。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1", EnvVars: []string{"DARNER_ACHIEVEMENTS"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "achievements"},
		{Key: "pause_entries", File: KindMenuStyle, FileLabel: menuFile, Label: "暂停菜单条目",
			About: "开：暂停菜单中有“成就”、“Darner 菜单”和“退出游戏”条目。仅成就：只有“成就”条目。关：暂停菜单与游戏原样相同（F1 仍可通过其按键和手柄按钮打开）。下次启动时生效。默认开。",
			Kind:  KindSegmented, Choices: choicePairs("1", "开", "achievements", "仅成就", "0", "关"), Default: "1", EnvVars: []string{"DARNER_PAUSE_ENTRIES"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "achievements"},
		{Key: "mouse_capture", File: KindMenuStyle, FileLabel: menuFile, Label: "鼠标锁定",
			About: "开启：键鼠操作时，点击后鼠标锁定在游戏窗口内，游玩时隐藏光标。关闭：光标可自由移动，只有按键操作游戏。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1", EnvVars: []string{"DARNER_MOUSE_CAPTURE"},
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "menu_mouse", File: KindMenuStyle, FileLabel: menuFile, Label: "在游戏菜单中使用鼠标",
			About: "Darner 布局：用鼠标悬停、点击游戏菜单，并操作世界地图。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1", EnvVars: []string{"DARNER_MENU_MOUSE"},
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "menu_layout", File: KindMenuStyle, FileLabel: menuFile, Label: "菜单布局",
			About: "居中：菜单为可移动的窗口（Ctrl + 方向键）。左侧栏：屏幕左边缘的窄栏，旁边可以看到游戏。",
			Kind:  KindSegmented, Choices: choicePairs("middle", "居中", "left", "左侧栏", "right", "右侧栏"), Default: "middle", EnvVars: []string{"DARNER_MENU_LAYOUT"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "menu"},
		{Key: "menu_graphs", File: KindMenuStyle, FileLabel: menuFile, Label: "图表",
			About: "列表下方的 Frame ms、GPU % 和 VRAM % 图表（专家模式）。关闭后空间留给说明和选项。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1", EnvVars: []string{"DARNER_MENU_GRAPHS"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "menu"},
		{Key: "bindings_only", File: KindMenuStyle, FileLabel: menuFile, Label: "仅使用已绑定的按键",
			About: "Darner 布局：仅使用已绑定的按键。关闭后，未被绑定占用的原始模拟手柄按键也可使用。",
			Kind:  KindSwitch, Choices: choicePairs("0", "关", "1", "开"), Default: "0", EnvVars: []string{"DARNER_BINDINGS_ONLY"},
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "wheel_hold", File: KindMenuStyle, FileLabel: menuFile, Label: "驾驶时保持电台轮盘打开",
			About: "Darner 布局：按住鼠标右键时，电台轮盘保持打开。",
			Kind:  KindSwitch, Choices: choicePairs("0", "关", "1", "开"), Default: "0", EnvVars: []string{"DARNER_WHEEL_HOLD"},
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "wheel_sensitivity", File: KindMenuStyle, FileLabel: menuFile, Label: "轮盘菜单灵敏度",
			About: "Darner 布局：调整移动鼠标时轮盘菜单选项的移动幅度。",
			Kind:  KindSelect, Choices: choicePairs("0.008", "0.008", "0.004", "0.004", "0.012", "0.012", "0.016", "0.016", "0.024", "0.024"), Default: "0.008", EnvVars: []string{"DARNER_WHEEL_SENS"},
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "map_drag_sensitivity", File: KindMenuStyle, FileLabel: menuFile, Label: "地图拖动灵敏度",
			About: "调整用鼠标拖动时世界地图的移动幅度。",
			Kind:  KindSelect, Choices: choicePairs("2.5", "2.5", "0.5", "0.5", "1", "1", "5", "5", "10", "10"), Default: "2.5", EnvVars: []string{"DARNER_MAP_DRAG_SENS"},
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "native_mouse", File: KindMenuStyle, FileLabel: menuFile, Label: "鼠标直接瞄准",
			About: "键鼠操作时：开启后鼠标 1:1 转动镜头。关闭后经由模拟摇杆。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1", EnvVars: []string{"DARNER_NATIVE_MOUSE"},
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "map_key_speed", File: KindMenuStyle, FileLabel: menuFile, Label: "地图按键移动速度",
			About: "设置地图和菜单中按键推动摇杆的幅度，让 WASD 移动选项更慢。1 为游戏原速。步行时按键不受影响。立即生效。",
			Kind:  KindSelect, Choices: choicePairs("", "0.5（默认）", "0.25", "0.25", "0.4", "0.4", "0.75", "0.75", "1", "1（全速）"), Default: "", EnvVars: []string{"DARNER_KEY_STICK_MENU"},
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "english_keyboard", File: KindMenuStyle, FileLabel: menuFile, Label: "英文键盘",
			About: "开启：游戏窗口使用英文（美国）键盘布局，其他语言的输入法不会抢占按键。",
			Kind:  KindSwitch, Choices: choicePairs("0", "关", "1", "开"), Default: "0", EnvVars: []string{"DARNER_IME_ENGLISH"},
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "game_keyboard", File: KindMenuStyle, FileLabel: menuFile, Label: "游戏内键盘",
			About: "关闭：游戏不会收到任何按键，适合用手柄游玩、键盘另作他用的情况。F1 和 Darner 自己的按键仍然有效。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1", EnvVars: []string{"DARNER_GAME_KEYBOARD"},
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "generic_pads", File: KindMenuStyle, FileLabel: menuFile, Label: "其他手柄",
			About: "开启：读取既非 Xbox 也非 PlayStation 的 USB/蓝牙手柄。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1", EnvVars: []string{"DARNER_GENERIC_PADS"},
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "hid_pads", File: KindMenuStyle, FileLabel: menuFile, Label: "Stadia 手柄",
			About: "开启：读取 Stadia 手柄（USB 或蓝牙）。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1", EnvVars: []string{"DARNER_HID_PADS"},
			Effect: EffectNextStart, Pages: []string{PageControls}, Group: "input"},
		{Key: "picture_preset", File: KindMenuStyle, FileLabel: menuFile, Label: "画质预设",
			About: "一次设置分辨率、主机、DLSS、光线追踪和光照：从超级性能（帧数最多）到最高画质（画面最好）。左右选择，Enter 应用，空格返回。之后手动改过的行会变为自定义；由变量固定的行保持不变。",
			Kind:  KindSelect, Choices: choicePairs("custom", "自定义", "ultra", "超级性能", "low", "低", "medium", "中", "high", "高", "veryhigh", "很高", "max", "最高画质"), Default: "custom",
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "general"},
		{Key: "aniso", File: KindMenuStyle, FileLabel: menuFile, Label: "各向异性过滤",
			About: "在倾斜角度观看时保持纹理清晰（道路、贴纸、地面）。关闭则保留游戏自身的过滤；2x 到 16x 设定最低强度。16x 时会多占用少量 GPU。对之后创建的采样器立即生效。",
			Kind:  KindSelect, Choices: choicePairs("16", "16x（默认）", "8", "8x", "4", "4x", "2", "2x", "0", "关"), Default: "16", EnvVars: []string{"DARNER_ANISO"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: GroupDisplay},
		{Key: "dlc_owned", File: KindMenuStyle, FileLabel: menuFile, Label: "已拥有的主机追加内容",
			About: "开启：告知游戏你拥有其追加内容（DLC），适用于在主机上拥有并迁移存档的玩家。默认关闭。下次启动时生效。",
			Kind:  KindSwitch, Choices: choicePairs("0", "关", "1", "开"), Default: "0", EnvVars: []string{"DARNER_DLC_OWNED"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "general"},
		{Key: "rain_range", File: KindMenuStyle, FileLabel: menuFile, Label: "雨雾修复",
			About: "【新版 Darner 此项恒定/未实现，修改不生效】开：下雨时地面雾不再跳动一帧（游戏代码修复）。默认开启。下次启动时生效。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1", EnvVars: []string{"DARNER_RAIN_RANGE"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "advanced"},
		{Key: "record_guard", File: KindMenuStyle, FileLabel: menuFile, Label: "记录集保护",
			About: "开：防止游戏的记录集溢出，溢出会破坏内存并在之后导致崩溃（游戏代码修复）。默认开启。下次启动时生效。",
			Kind:  KindSwitch, Choices: choicePairs("1", "开", "0", "关"), Default: "1", EnvVars: []string{"DARNER_RECORD_GUARD"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "advanced"},
	}
	for i := range Schema {
		for _, r := range RenamedKeys {
			if r.New == Schema[i].Key {
				Schema[i].RenamedFrom = append(Schema[i].RenamedFrom, r.Old)
			}
		}
	}
}
