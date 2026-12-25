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

// untestedSettingNote is appended to every expert setting's About: Darner
// marks these settings Page::Untested because the author has not verified
// each one on the game.
const untestedSettingNote = "（Darner 作者未逐项验证，实际效果未知，请谨慎调整。）"

// expertSetting builds one of Darner's Page::Untested settings.ini options
// (the [untested] section of settings.rs). The expert group is shown on the
// launcher's advanced/graphics page.
func expertSetting(key, label, about string, kind SettingKind, choices []Choice, effect EffectTiming) Setting {
	return Setting{
		Key: key, File: KindSettings, FileLabel: SettingsFileName, Section: "untested",
		Label: label, About: about + untestedSettingNote,
		Kind: kind, Choices: choices, Default: "default",
		Effect: effect, Pages: []string{PageAdvanced}, Group: "expert",
	}
}

// pictureSetting builds one of the native settings.rs Page::Picture options
// written to settings.ini's [picture] section. Native keeps these in
// settings.ini; classic keeps some of the same keys in menu_style.ini STARTS.
// The launcher writes the native form so a key is never listed twice.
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
	// settings.ini choices.
	// Darner has two engines sharing settings.ini: Classic
	// (crates/darner-game/src/settings.rs) and Native
	// (native/crates/darner-game/src/settings.rs). Where their lists differ
	// we keep the union so a value accepted by either official engine is
	// offered; see schema_audit_test.go for the per-engine lists.
	resChoices := choicePairs(
		"5120x1440", "5120 × 1440", "3840x2400", "3840 × 2400",
		"3840x2160", "3840 × 2160", "3840x1600", "3840 × 1600",
		"3440x1440", "3440 × 1440", "2560x1600", "2560 × 1600",
		"2560x1440", "2560 × 1440", "1920x1200", "1920 × 1200",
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
	upscalerChoices := choicePairs("off", "关闭", "dlss", "DLSS", "fsr", "FSR", "dittosr", "DittoSR", "xess", "XeSS")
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
	frameGenKindChoices := choicePairs("dlss", "DLSS", "fsr", "FSR", "mvfg", "MVFG", "ditto", "DittoSR", "xess", "XeSS")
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
	engineChoices := choicePairs("native", "Native", "classic", "Classic")
	consoleChoices := choicePairs("series-s", "Series S", "series-x", "Series X")
	displayModeChoices := choicePairs("windowed", "窗口", "borderless", "无边框全屏")
	dlssPresetChoices := choicePairs("default", "默认 (M)", "k", "K", "j", "J", "m", "M", "l", "L")
	fgBackendChoices := choicePairs("auto", "自动", "darner", "darner（自带节奏）", "streamline", "Streamline")
	hdrChoices := zeroOneChoices()
	rrChoices := zeroOneChoices()
	mfgChoices := zeroOneChoices()
	rebarChoices := oneZeroChoices()
	supersampleChoices := choicePairs("0", "关", "1.25", "1.25×", "1.5", "1.5×", "2", "2×")
	rtChoices := choicePairs("hardware", "硬件", "software", "软件", "off", "关")

	// dlss5.ini choices (values formatted as neural.rs choices()).
	dlssPreset := choicePairs("0", "0", "1", "1", "2", "2", "3", "3")
	dlssStyle := choicePairs("0", "0", "1", "1", "2", "2", "3", "3")
	pct := percentChoices(false)
	skin := percentChoices(true)
	dlssOnOff := dlssOnOffChoices()

	// controls.ini choices.
	profileChoices := choicePairs("darner", "Darner（默认）", "classic", "经典 PC", "modern", "现代 PC", "custom", "自定义")
	sensChoices := choicePairs("1", "1", "0.25", "0.25", "0.5", "0.5", "0.75", "0.75", "1.25", "1.25", "1.5", "1.5", "2", "2", "3", "3")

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
	mipBiasChoices := []Choice{ch("off", "关"), ch("auto", "自动（DLSS）"), ch("auto-soft", "自动柔和")}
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
	weatherChoices := choicePairs("game", "游戏默认", "rain", "游戏默认 + 下雨", "varied", "多变")
	panelScaleChoices := rawChoices("50%", "60%", "70%", "75%", "80%", "90%", "100%", "110%", "120%", "125%", "130%", "140%", "150%", "200%", "250%")
	panelSideChoices := choicePairs("left", "左", "right", "右")
	hwRtHostChoices := choicePairs("card", "显卡")
	hwRtPositionsChoices := choicePairs("on", "开")
	hwRtCompactChoices := choicePairs("title", "按作品要求")

	// native settings.rs Target::Ours choices (settings.ini [picture]).
	adapterChoices := choicePairs("#1", "显卡 1", "#2", "显卡 2", "#3", "显卡 3", "#4", "显卡 4")
	paceChoices := choicePairs("off", "关", "auto", "自动", "1", "1", "2", "2", "4", "4")
	skipIntroChoices := choicePairs("off", "关", "on", "开", "all", "全部")
	darkTitleChoices := choicePairs("off", "关", "on", "开", "auto", "自动")
	pauseIdleChoices := choicePairs("off", "关", "1 min", "1 分钟", "5 min", "5 分钟")
	screenshotFolderChoices := choicePairs("darner", "Darner 目录", "pictures", "图片\\Darner", "captures", "视频\\捕获")
	dspGainChoices := rawChoices("100%", "150%", "200%", "300%", "400%")
	aspectRatioChoices := rawChoices("16:9", "16:10", "21:9", "32:9", "4:3")
	preloadWorkersChoices := choicePairs("auto", "自动", "1", "1", "2", "2", "4", "4", "6", "6", "8", "8", "12", "12", "16", "16", "24", "24", "32", "32")

	const (
		settingsFile = "settings.ini"
		menuFile     = "menu_style.ini"
		dlssFile     = "dlss5.ini"
		controlsFile = "controls.ini"
	)

	Schema = []Setting{
		// ---- overview: menu_style.ini ----
		{Key: "engine", File: KindMenuStyle, FileLabel: menuFile, Label: "游戏启动方式",
			About: "原生：用你自己的游戏文件生成的 Windows 程序，更快。经典：由 Darner 运行主机程序，与以前相同。下次启动生效。",
			Kind:  KindSegmented, Choices: engineChoices, Default: "native",
			EnvVars: []string{"DARNER_ENGINE"}, Effect: EffectNextStart, Pages: []string{PageOverview}, Group: "start"},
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

		// ---- graphics: upscaler ----
		{Key: "upscaler", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "超分辨率",
			About: "画面超分辨率技术：NVIDIA DLSS、AMD FSR（支持 FSR 4 则用 FSR 4，否则 FSR 3.1）、DittoSR 或 XeSS，替代游戏自带超分（关闭）。",
			Kind:  KindSegmented, Choices: upscalerChoices, Default: "default",
			EnvVars: []string{"DARNER_UPSCALER"}, Effect: EffectReset, Pages: []string{PageGraphics}, Group: "upscale"},
		{Key: "upscaler_mode", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "超分档位",
			About: "开启 DLSS/FSR 时的渲染比例：原生 DLAA 1.0、超高质量 0.77、质量 0.667、平衡 0.58、性能 0.5、超级性能 0.333。",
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
		{Key: "ray_reconstruction", File: KindMenuStyle, FileLabel: menuFile, Label: "光线重建 (DLSS)",
			About: "开启：DLSS 光线重建可清理光线追踪的反射和光照。需 NVIDIA RTX 显卡，并开启 DLSS 超分辨率和光线追踪。下次启动时生效。",
			Kind:  KindSwitch, Choices: rrChoices, Default: "0",
			EnvVars: []string{"DARNER_RR"}, Effect: EffectNextStart, Pages: []string{PageGraphics}, Group: "upscale"},
		pictureSetting("rr_raw", "原始反射 (Beer RR)",
			"开启：光线重建会获得每帧所有未经平滑的反射光线，每条光线使用各自的随机数，并获得不含错误数值的画面。会降低帧率。仅在开启光线重建时有效，且仅限原生版本。默认关闭。下次启动时生效，该次启动会多花几秒钟。",
			KindSwitch, offOnChoices(), EffectStart, GroupUpscale, []string{PageGraphics}, "DARNER_RR_RAW"),

		// ---- graphics: DLSS 5 (dlss5.ini) ----
		{Key: "dlss5.enabled", File: KindDLSS5, FileLabel: dlssFile, Label: "启用神经渲染",
			About: "开启 NVIDIA DLSS 5 神经渲染：在超分后的画面上再由 AI 模型调整色调与细节，会额外消耗 GPU 性能。需要 DLSS 超分或开启帧生成的 FSR/DittoSR；实验性功能。默认关。",
			Kind:  KindSwitch, Choices: dlssOnOff, Default: "Off", Effect: EffectNextStart,
			Pages: []string{PageGraphics}, Group: "dlss5"},
		{Key: "dlss5.preset", File: KindDLSS5, FileLabel: dlssFile, Label: "NR 预设",
			About: "NVIDIA 的四种神经模型（0 到 3）之一；切换后会重新加载模型，可能短暂卡顿。默认 0。",
			Kind:  KindStepper, Choices: dlssPreset, Default: "0", Effect: EffectNextStart,
			Pages: []string{PageGraphics}, Group: "dlss5"},
		{Key: "dlss5.style", File: KindDLSS5, FileLabel: dlssFile, Label: "NR 风格",
			About: "NVIDIA 模型的观感变体（0 到 3）；预设选模型，风格选观感，强度决定效果多���。默认 1。",
			Kind:  KindStepper, Choices: dlssStyle, Default: "1", Effect: EffectNextStart,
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
			Kind:  KindSelect, Choices: skin, Default: "Auto", Effect: EffectNextStart,
			Pages: []string{PageGraphics}, Group: "dlss5"},
		{Key: "dlss5.mask", File: KindDLSS5, FileLabel: dlssFile, Label: "自动遮罩",
			About: "让模型自行判断效果应作用于画面哪些区域；若出现异常斑块或边缘闪烁则关闭。默认关。",
			Kind:  KindSwitch, Choices: dlssOnOff, Default: "Off", Effect: EffectNextStart,
			Pages: []string{PageGraphics}, Group: "dlss5"},
		{Key: "dlss5.ui", File: KindDLSS5, FileLabel: dlssFile, Label: "界面修正",
			About: "告诉模型画面含界面（HUD、菜单、字幕），尽量不改动这些区域；文字或图标变形、拖影时开启。默认关。",
			Kind:  KindSwitch, Choices: dlssOnOff, Default: "Off", Effect: EffectNextStart,
			Pages: []string{PageGraphics}, Group: "dlss5"},
		pictureSetting("neural_rendering", "神经渲染（DLSS 5）",
			"默认关闭。需要 DLSS 或 FSR 超分、支持该功能的显卡与驱动，以及放入 dlss 文件夹的 NVIDIA 官方 nvngx_dlssnr.dll。",
			KindSwitch, offOnChoices(), EffectNow, GroupDLSS5, []string{PageGraphics}),
		pictureSetting("neural_rendering_scale", "神经渲染分辨率",
			"设置模型分辨率。较低设置可减少 GPU 负载、降低细节；显示分辨率不变。",
			KindSegmented, neuralRenderingScaleChoices, EffectNow, GroupDLSS5, []string{PageGraphics}),

		// ---- frame generation ----
		{Key: "frame_generation", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "帧生成",
			About: "在游戏帧之间生成的画面数：每帧 1 到 5 张（2x 到 6x；FSR 与 DittoSR 只生成一张）。需要 DLSS、FSR 或 DittoSR 超分。",
			Kind:  KindSegmented, Choices: frameGenChoices, Default: "default",
			EnvVars: []string{"DARNER_FRAME_GENERATION"}, Effect: EffectNow, Pages: []string{PageFrameGen}, Group: "framegen"},
		{Key: "frame_generator", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "帧生成类型",
			About: "生成中间帧的技术：NVIDIA DLSS、AMD FSR、MVFG、DittoSR 或 XeSS；可与任意超分搭配。",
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
		{Key: "dlss_preset", File: KindMenuStyle, FileLabel: menuFile, Label: "DLSS 模型",
			About: "DLSS 模型：K、J、M 或 L。需要较新的 DLSS 文件。",
			Kind:  KindSelect, Choices: dlssPresetChoices, Default: "default",
			EnvVars: []string{"DARNER_DLSS_PRESET"}, Effect: EffectNextStart, Pages: []string{PageFrameGen}, Group: "ray"},
		{Key: "rr_preset", File: KindMenuStyle, FileLabel: menuFile, Label: "光线重建预设",
			About: "光线重建使用的模型：自动（由 NVIDIA 选择），或 Transformer 预设 D、E。仅在开启光线重建时有效。",
			Kind:  KindSelect, Choices: choicePairs("", "自动 (F)", "d", "D", "e", "E"), Default: "",
			EnvVars: []string{"DARNER_RR_PRESET"}, Effect: EffectNextStart, Pages: []string{PageFrameGen}, Group: "ray"},
		{Key: "ray_tracing", File: KindMenuStyle, FileLabel: menuFile, Label: "光线追踪",
			About: "作品的光照、阴影和反射。硬件使用显卡光追核心；关不构建场景结构，适合较弱显卡。下次启动生效。",
			Kind:  KindSegmented, Choices: rtChoices, Default: "hardware",
			EnvVars: []string{"DARNER_MENU_RT"}, Effect: EffectNextStart, Pages: []string{PageFrameGen}, Group: "ray"},
		pictureSetting("light_estimate", "光照估算",
			"光线追踪关闭时，为作品用光线追踪照亮的地方在没有它的情况下生成光照。越高阴影处越亮。关：无，房间和阴影更暗。",
			KindSelect, lightEstimateChoices, EffectNow, GroupRay, []string{PageFrameGen}, "DARNER_AMBIENT"),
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
		{Key: "language", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "界面语言",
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
		{Key: "crowd_density", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "行人密度",
			About: "街上行人与摊位旁的人数，按游戏自身数量的比例（0% 到 150%）。立即作用于之后出现的人。",
			Kind:  KindSelect, Choices: densityChoices(), Default: "default",
			EnvVars: []string{"DARNER_CROWD_DENSITY"}, Effect: EffectNow, Pages: []string{PageAdvanced}, Group: "quality"},
		{Key: "traffic_density", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "交通密度",
			About: "道路上行驶和停放的车辆数量，按游戏自身数量的比例（0% 到 150%）。立即作用于之后出现的车辆。",
			Kind:  KindSelect, Choices: densityChoices(), Default: "default",
			EnvVars: []string{"DARNER_TRAFFIC_DENSITY"}, Effect: EffectNow, Pages: []string{PageAdvanced}, Group: "quality"},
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
			Kind:  KindSelect, Choices: scaleModeChoices, Default: "default", Effect: EffectReset,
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
		{Key: "keep_graphics_pipelines", File: KindSettings, FileLabel: settingsFile, Section: "layer", Label: "保留图形管线的常驻内存",
			About: "让预热过的图形管线常驻系统内存；仅建议 64GB 及以上内存且提交余量充足的电脑开启。默认关；下次启动生效。",
			Kind:  KindSelect, Choices: choicePairs("default", "默认（关）", "off", "关", "on", "开"),
			Default: "default", EnvVars: []string{"DARNER_KEEP_GRAPHICS_PIPELINES"},
			Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "layer"},
		{Key: "display_mode", File: KindMenuStyle, FileLabel: menuFile, Label: "无边框全屏",
			About: "窗口或无边框全屏，立即生效；游戏中也可用 Alt+Enter 切换。",
			// Launcher override: Darner's menu row default is windowed, but the
			// launcher defaults to borderless and injects DARNER_DISPLAY_MODE
			// (lee's display_mode injection change).
			Kind: KindSegmented, Choices: displayModeChoices, Default: "borderless",
			EnvVars: []string{"DARNER_DISPLAY_MODE"}, Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "display"},
		{Key: "hdr", File: KindMenuStyle, FileLabel: menuFile, Label: "HDR（先在 Windows 开启）",
			About: "Windows HDR 开启时使用原生 HDR10。",
			Kind:  KindSwitch, Choices: hdrChoices, Default: "0",
			EnvVars: []string{"DARNER_HDR"}, Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "display"},
		{Key: "rebar", File: KindMenuStyle, FileLabel: menuFile, Label: "ReBAR",
			About: "处理器直接写入的显卡内存（Resizable BAR）。默认开启；在 BIOS 中开启 ReBAR 时生效。下次启动生效。",
			Kind:  KindSwitch, Choices: rebarChoices, Default: "1",
			EnvVars: []string{"DARNER_GPU_UPLOAD"}, Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "display"},
		{Key: "rrb", File: KindMenuStyle, FileLabel: menuFile, Label: "Reverse ReBAR（小显存）",
			About: "显存接近预算上限时把一部分数据放到系统内存，专为 8 GB 及以下显存设计，默认关闭。下次启动生效。",
			Kind:  KindSwitch, Choices: zeroOneChoices(), Default: "0",
			EnvVars: []string{"DARNER_RRB"}, Effect: EffectNextStart, Pages: []string{PageGraphics, PageAdvanced}, Group: "display"},
		{Key: "supersampling", File: KindMenuStyle, FileLabel: menuFile, Label: "Supersampling",
			About: "在窗口尺寸之上渲染再由 Darner 缩放回窗口，画面更锐利平稳，开销接近以该更大尺寸运行；需要 16:9 分辨率，上限 3840x2160。下次启动生效。",
			Kind:  KindSelect, Choices: supersampleChoices, Default: "0",
			EnvVars: []string{"DARNER_SUPERSAMPLING"}, Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "display"},
		pictureSetting("hud_placement", "HUD 位置",
			"原生超宽屏输出时的实验性雷达位置。",
			KindSegmented, hudPlacementChoices, EffectNow, GroupDisplay, []string{PageAdvanced}, "DARNER_HUD_PLACEMENT"),
		pictureSetting("hud_scale", "HUD 缩放",
			"锚定在左下角的实验性雷达尺寸。",
			KindSelect, hudScaleChoices, EffectNow, GroupDisplay, []string{PageAdvanced}, "DARNER_HUD_SCALE"),
		pictureSetting("depth_of_field", "景深",
			"关闭：比焦点更近或更远的物体不模糊。着色器会重新翻译一次。",
			KindSwitch, offOnChoices(), EffectNow, GroupDisplay, []string{PageAdvanced}, "DARNER_DEPTH_OF_FIELD"),
		pictureSetting("first_person", "第一人称视角",
			"以角色视角观看，步行和驾驶时均可（游戏自带但没有按键可开启）。也可按 F7 切换。仅限游戏版本 1.0.2.1。",
			KindSwitch, offOnChoices(), EffectNow, GroupDisplay, []string{PageAdvanced}, "DARNER_FIRST_PERSON"),
		pictureSetting("first_person_fov", "第一人称视野",
			"16:9 下的基础水平视野（整度）。缩放仍然有效。",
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
			"游戏采样器读取的纹理级别：低于 0 更锐利（闪烁也更多），高于 0 更柔和。自动（DLSS）按 NVIDIA 对渲染比例的建议，自动柔和取其一半；关闭则保留游戏自己的。对之后创建的采样器立即生效。",
			KindSelect, mipBiasChoices, EffectStart, GroupDisplay, []string{PageAdvanced}, "DARNER_MIP_BIAS"),
		pictureSetting("panel_scale", "面板大小",
			"面板及其文字的大小。中面板在 100% 时占满可用高度，更小的值会缩小它。立即生效。",
			KindSelect, panelScaleChoices, EffectNow, GroupDisplay, []string{PageAdvanced}, "DARNER_PANEL_SCALE"),
		pictureSetting("panel_side", "F9 面板位置",
			"把 F9 性能面板放在屏幕左上角（默认）或右上角。",
			KindSegmented, panelSideChoices, EffectNow, GroupDisplay, []string{PageAdvanced}, "DARNER_HUD_SIDE"),

		// ---- native settings.rs Target::Ours (PC program's own options) ----
		pictureSetting("adapter", "GPU",
			"在有多块显卡的电脑上由哪块显卡运行游戏。自动按通常顺序（高性能显卡优先）。列出的是自带显存 2 GB 及以上的显卡。",
			KindSelect, adapterChoices, EffectStart, GroupDisplay, []string{PageAdvanced}, "DARNER_ADAPTER"),
		pictureSetting("aspect_ratio", "画面比例",
			"画面的形状：仅限 Series X 的 2560x1440（3840x2160 或 Series S 不适用）。选择显示器的比例即可铺满；其他比例会显示黑边。16:9 即 2560x1440。",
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
			"每帧恰好显示该数量的刷新周期，无 G-SYNC 时节奏更均匀。会限制帧率。自动：从 30 FPS 起调整。默认关闭。",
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
		expertSetting("reflection_quality", "反射品质", "反射品质。开启光线重建时，每帧追踪反射光线的像素比例：低 四分之一，中 一半（默认），高 四分之三，极高 全部。越高越干净，越低越快。", KindSegmented, qualityChoices, EffectReset),
		expertSetting("subsurface_scatter_quality", "次表面散射", "次表面散射品质（皮肤等材质）。", KindSegmented, qualityChoices, EffectReset),
		expertSetting("tessellation", "曲面细分", "曲面细分级别。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("texture_quality", "纹理品质", "纹理品质，未发现读取方。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("volumetrics_quality", "体积效果品质", "体积效果（雾、光柱）的品质。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("water_quality", "水面品质", "水面品质。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("async_compute_enabled", "异步计算", "允许游戏在异步计算队列上执行任务。", KindSwitch, offOnChoices(), EffectNow),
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
		expertSetting("rt_directional_shadows", "光追太阳阴影", "太阳光线追踪阴影。", KindSegmented, qualityChoices, EffectNow),
		expertSetting("rt_local_shadows", "光追局部阴影", "局部光源的光线追踪阴影。", KindSegmented, qualityChoices, EffectStart),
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
			About: "是否启用鼠标键盘控制（controls.ini 的 enabled；DARNER_MNK / DARNER_CONTROLS 优先）。",
			Kind:  KindSwitch, Choices: zeroOneChoices(), Default: "0",
			EnvVars: []string{"DARNER_MNK", "DARNER_CONTROLS"}, Effect: EffectNow,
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
	}
	for i := range Schema {
		for _, r := range RenamedKeys {
			if r.New == Schema[i].Key {
				Schema[i].RenamedFrom = append(Schema[i].RenamedFrom, r.Old)
			}
		}
	}
}
