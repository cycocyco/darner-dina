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

func offOnChoices() []Choice     { return choicePairs("off", "关", "on", "开") }
func zeroOneChoices() []Choice   { return choicePairs("0", "关", "1", "开") }
func oneZeroChoices() []Choice   { return choicePairs("1", "开", "0", "关") }
func dlssOnOffChoices() []Choice { return choicePairs("Off", "关", "On", "开") }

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
	resChoices := choicePairs(
		"3840x2160", "3840 × 2160", "5120x1440", "5120 × 1440",
		"3440x1440", "3440 × 1440", "2560x1440", "2560 × 1440",
		"1920x1080", "1920 × 1080", "1664x936", "1664 × 936",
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
	upscalerChoices := choicePairs("off", "关闭", "dlss", "DLSS", "fsr", "FSR", "dittosr", "DittoSR")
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
	frameGenKindChoices := choicePairs("dlss", "DLSS", "fsr", "FSR", "mvfg", "MVFG", "ditto", "DittoSR")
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
	sensChoices := choicePairs("0.25", "0.25", "0.5", "0.5", "0.75", "0.75", "1", "1", "1.25", "1.25", "1.5", "1.5", "2", "2", "3", "3")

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
			About: "画面超分辨率技术：NVIDIA DLSS、AMD FSR（支持 FSR 4 则用 FSR 4，否则 FSR 3.1）或 DittoSR，替代游戏自带超分（关闭）。",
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
		{Key: "ray_reconstruction", File: KindMenuStyle, FileLabel: menuFile, Label: "光线重建 (DLSS)",
			About: "开启：DLSS 光线重建可清理光线追踪的反射和光照。需 NVIDIA RTX 显卡，并开启 DLSS 超分辨率和光线追踪。下次启动时生效。",
			Kind:  KindSwitch, Choices: rrChoices, Default: "0",
			EnvVars: []string{"DARNER_RR"}, Effect: EffectNextStart, Pages: []string{PageGraphics}, Group: "upscale"},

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

		// ---- frame generation ----
		{Key: "frame_generation", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "帧生成",
			About: "在游戏帧之间生成的画面数：每帧 1 到 5 张（2x 到 6x；FSR 与 DittoSR 只生成一张）。需要 DLSS、FSR 或 DittoSR 超分。",
			Kind:  KindSegmented, Choices: frameGenChoices, Default: "default",
			EnvVars: []string{"DARNER_FRAME_GENERATION"}, Effect: EffectNow, Pages: []string{PageFrameGen}, Group: "framegen"},
		{Key: "frame_generator", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "帧生成类型",
			About: "生成中间帧的技术：NVIDIA DLSS、AMD FSR、MVFG 或 DittoSR；可与任意超分搭配。",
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
			Kind:  KindSelect, Choices: percentChoices(false), Default: "default",
			EnvVars: []string{"DARNER_CROWD_DENSITY"}, Effect: EffectNow, Pages: []string{PageAdvanced}, Group: "quality"},
		{Key: "traffic_density", File: KindSettings, FileLabel: settingsFile, Section: "picture", Label: "交通密度",
			About: "道路上行驶和停放的车辆数量，按游戏自身数量的比例（0% 到 150%）。立即作用于之后出现的车辆。",
			Kind:  KindSelect, Choices: percentChoices(false), Default: "default",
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
			Kind:  KindSegmented, Choices: displayModeChoices, Default: "borderless",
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
			Kind:  KindSwitch, Choices: rebarChoices, Default: "0",
			EnvVars: []string{"DARNER_RRB"}, Effect: EffectNextStart, Pages: []string{PageGraphics, PageAdvanced}, Group: "display"},
		{Key: "supersampling", File: KindMenuStyle, FileLabel: menuFile, Label: "Supersampling",
			About: "在窗口尺寸之上渲染再由 Darner 缩放回窗口，画面更锐利平稳，开销接近以该更大尺寸运行；需要 16:9 分辨率，上限 3840x2160。下次启动生效。",
			Kind:  KindSelect, Choices: supersampleChoices, Default: "0",
			EnvVars: []string{"DARNER_SUPERSAMPLING"}, Effect: EffectNextStart, Pages: []string{PageAdvanced}, Group: "display"},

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
