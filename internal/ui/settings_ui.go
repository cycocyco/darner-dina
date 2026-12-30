package ui

import (
	"github.com/cycocyco/darner-dina/internal/i18n"
	"math"
	"strings"

	"github.com/cycocyco/darner-dina/internal/core"
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
)

// shortDescriptions keeps the design's one-line row copy while the schema
// keeps Darner's full explanations.
var shortDescriptions = map[string]string{
	"resolution":          "输出画面尺寸",
	"frame_rate":          "与显示器刷新率匹配可减少撕裂",
	"motion_blur":         "镜头移动时的模糊效果",
	"upscaler":            "DLSS 需要 RTX 显卡，FSR 通用",
	"upscaler_mode":       "档位越低帧率越高，画面越软",
	"upscaler_sharpening": "超分后画面的锐利程度",
	"ray_reconstruction":  "光线重建，提升反射与光照质量",
	"rr_raw":              "光线重建获得每帧未平滑的反射光线（降低帧率）",
	"dlc_owned":           "告知游戏你拥有其主机追加内容（DLC）",
	"dlss5.enabled":       "在超分结果上再做一轮神经网络重绘",
	"dlss5.preset":        "默认 / 预设A / 预设B，切换会重新加载",
	"dlss5.style":         "模型A / 模型B / 模型C",
	"dlss5.intensity":     "神经结果融入画面的强度",
	"dlss5.tone":          "按区域平衡明暗对比",
	"dlss5.structure":     "恢复和锐化纹理、边缘等细节",
	"dlss5.skin":          "只作用于皮肤的细节控制",
	"dlss5.mask":          "让模型自行判断效果范围",
	"dlss5.ui":            "保护 HUD、菜单与字幕不被改写",
	"frame_generation":    "在游戏帧之间生成 2×–6× 画面",
	"frame_generator":     "生成中间帧的技术",
	"reflex":              "降低延迟，增强模式锁高频",
	"frame_warp":          "显示前朝瞄准方向转动一帧",
	"frame_warp_reach":    "Frame Warp 最大转动角度",
	"mfg_unlocker":        "RTX 20/30/40 的多帧生成解锁器",
	"fg_backend":          "darner 自带节奏或 NVIDIA Streamline",
	"dlss_preset":         "DLSS 模型 K / J / M / L",
	"rr_preset":           "光线重建模型：自动 / D / E",
	"ray_tracing":         "硬件光追、软件或关闭",
	"language":            "菜单、性能面板与诊断语言",
	"motion_blur_limit":   "动态模糊最长距离（默认 16）",
	"motion_blur_scale":   "动态模糊长度乘数（默认 1）",
	"exposure":            "整体曝光补偿（-2 到 +2 EV）",
	"texture_detail":      "整体降低流式纹理精度以省显存",
	"crowd_density":       "行人与摊位人数比例（0%–150%）",
	"traffic_density":     "道路车辆数量比例（0%–150%）",
	"draw_distance":       "物体与草地细节保留距离（20%–150%）",
	"nvapi_cvv":           "D3D12 GPU_UPLOAD 不可用时启用 CVV",
	"scaling_mode":        "游戏自身渲染比例；开启超分后由超分接管",
	"taa":                 "游戏时间性抗锯齿（0 为关闭）",
	"sync_interval":       "每帧等待刷新的次数（帧率上限为 0 时生效）",
	"gamma":               "画面伽马（默认 15，约 2.4）",
	"pipeline_cache_dir":  "管线缓存目录（默认缓存目录下 pipelines）",
	"display_mode":        "窗口或无边框全屏；游戏中也可 Alt+Enter 切换",
	"hdr":                 "Windows HDR 开启时使用原生 HDR10",
	"rebar":               "Resizable BAR 显存上传（BIOS 开启时生效）",
	"rrb":                 "小显存（8GB 及以下）把部分数据放到系统内存",
	"supersampling":       "以更高分辨率渲染后缩放回窗口，画面更锐利",
}

func settingDescription(st core.Setting) string {
	if d, ok := shortDescriptions[st.Key]; ok {
		return i18n.T(d)
	}
	return st.AboutText()
}

// settingRowHook is a test-only observer for rendered setting rows. Tests use
// it to prove every schema key is rendered on its page exactly once, including
// rows inside the collapsed expert group. It is nil in the app.
var settingRowHook func(key string)

func (a *App) settingRow(st core.Setting, last bool) mgo.Element {
	return a.settingRowVariant(st, last, false)
}

// settingRowVariant renders a setting row; compact drops the description
// line (used by the graphics common tab's two-column layout).
func (a *App) settingRowVariant(st core.Setting, last, compact bool) mgo.Element {
	if settingRowHook != nil {
		settingRowHook(st.Key)
	}
	if a.ws == nil {
		return row(st.LabelText(), settingDescription(st), "", last, nil)
	}
	ev, err := a.ws.Effective(st.Key)
	if err != nil {
		ev = core.EffectiveValue{Raw: st.Default, Source: "default"}
	}
	disabled := a.running || ev.Locked
	badge := ""
	if ev.Locked {
		badge = i18n.T("由环境变量固定 · ") + ev.LockedBy
		if ev.LockedIn == "menu_style.ini" {
			badge += "（menu_style.ini）"
		}
	}
	desc := settingDescription(st)
	if compact {
		desc = ""
	}
	if !ev.Locked && ev.Raw != "" && !strings.EqualFold(ev.Raw, "default") && !st.ValidRaw(ev.Raw) && st.Kind != core.KindText {
		desc += i18n.T(" · 当前值：自定义（") + ev.Raw + "）"
	}
	if compact {
		return rowSized(st.LabelText(), desc, badge, last, 33, 13, 11.5, func() {
			a.settingControlVariant(st, ev, disabled, true)
		})
	}
	return row(st.LabelText(), desc, badge, last, func() {
		a.settingControl(st, ev, disabled)
	})
}

func (a *App) settingCard(title, hint string, settings []core.Setting) mgo.Element {
	return a.settingCardVariant(title, hint, settings, false)
}

func (a *App) settingCardVariant(title, hint string, settings []core.Setting, compact bool) mgo.Element {
	if !compact {
		return card(i18n.T(title), i18n.T(hint), func() {
			cardRows(func() {
				for i, s := range settings {
					a.settingRowVariant(s, i == len(settings)-1, compact)
				}
			})
		})
	}
	return mgo.Column().
		Style(
			s.Width(s.Fill),
			s.Margin(10, 0, 0, 0),
			s.Background(colCard),
			s.BorderWidth(1),
			s.BorderColor(colBorder),
			s.Radius(12),
		).
		Children(func() {
			mgo.Row().
				Style(s.Padding(8, 16, 0), s.Gap(8), s.Align(s.Center)).
				Children(func() {
					mgo.Text(i18n.T(title)).Style(
						s.FontSize(13), s.FontWeight(s.Semibold),
						s.TextColor(colTextDim), s.LetterSpacing(0.2),
					)
					if hint != "" {
						mgo.Text(i18n.T(hint)).Style(
							s.FontSize(11.5), s.TextColor(colTextFaint),
							s.Grow(1), s.MinWidth(0), s.SingleLine(true),
						)
					}
				})
			mgo.Column().Style(s.Padding(2, 16, 4)).Children(func() {
				for i, st := range settings {
					a.settingRowVariant(st, i == len(settings)-1, true)
				}
			})
		})
}

func segmentedLabelRunes(st core.Setting, ev core.EffectiveValue) int {
	n := 0
	known := false
	for _, c := range st.Choices {
		n += len([]rune(i18n.T(c.Label)))
		if strings.EqualFold(c.Raw, ev.Raw) {
			known = true
		}
	}
	if !known {
		// The current value renders as an extra custom choice (e.g. the
		// "default" pill); count it too or wide controls slip through.
		n += len([]rune(st.ChoiceLabel(ev.Raw)))
	}
	return n
}

func (a *App) settingControl(st core.Setting, ev core.EffectiveValue, disabled bool) {
	a.settingControlVariant(st, ev, disabled, false)
}

func (a *App) settingControlVariant(st core.Setting, ev core.EffectiveValue, disabled, compact bool) {
	commit := func(raw string) {
		if disabled {
			return
		}
		a.commitSetting(st.Key, raw)
	}
	kind := st.Kind
	if kind == core.KindSegmented && (len(st.Choices) > 5 || segmentedLabelRunes(st, ev) > 38) {
		// Wide segmented controls (long translated labels) squeeze the
		// description column to nothing; use a dropdown instead.
		kind = core.KindSelect
	}
	switch kind {
	case core.KindSwitch:
		onRaw, offRaw := switchTokens(st)
		on := strings.EqualFold(ev.Raw, onRaw)
		sig := mgo.NewSignal(on)
		sw := switchControl(sig, st.LabelText())
		if disabled {
			sw = sw.Disabled(true)
		}
		sw = sw.OnChange(func() {
			if sig.Peek() {
				commit(onRaw)
			} else {
				commit(offRaw)
			}
		})

	case core.KindSegmented:
		raws := make([]string, 0, len(st.Choices)+1)
		labels := make([]string, 0, len(st.Choices)+1)
		sel := -1
		for i, c := range st.Choices {
			raws = append(raws, c.Raw)
			labels = append(labels, i18n.T(c.Label))
			if strings.EqualFold(c.Raw, ev.Raw) {
				sel = i
			}
		}
		custom := false
		if sel < 0 {
			raws = append(raws, ev.Raw)
			labels = append(labels, st.ChoiceLabel(ev.Raw))
			sel = len(raws) - 1
			custom = true
		}
		sig := mgo.NewSignal(sel)
		seg := segmentedControl(sig, labels...)
		if disabled {
			seg.Element = seg.Element.Disabled(true)
		}
		seg.OnChange(func() {
			idx := sig.Peek()
			if idx < 0 || idx >= len(raws) {
				return
			}
			if custom && idx == len(raws)-1 {
				return
			}
			if st.ValidRaw(raws[idx]) {
				commit(raws[idx])
			}
		})

	case core.KindSelect:
		options := make([]string, 0, len(st.Choices)+1)
		known := false
		for _, c := range st.Choices {
			options = append(options, c.Raw)
			if strings.EqualFold(c.Raw, ev.Raw) {
				known = true
			}
		}
		if !known && ev.Raw != "" && !strings.EqualFold(ev.Raw, "default") {
			options = append(options, ev.Raw)
		}
		sig := mgo.NewSignal(ev.Raw)
		name := func(raw string) string {
			if strings.EqualFold(raw, "default") && !st.ValidRaw("default") {
				return i18n.T("默认")
			}
			if raw == "" && st.ValidRaw("") {
				return st.ChoiceLabel("")
			}
			return st.ChoiceLabel(raw)
		}
		selectControl(sig, options, name, st.LabelText(), disabled, func() {
			raw := sig.Peek()
			if raw == ev.Raw {
				return
			}
			if st.ValidRaw(raw) {
				commit(raw)
			}
		})

	case core.KindSlider:
		n, _ := st.NumericValue(ev.Raw)
		sig := mgo.NewSignal(n)
		labelSig := mgo.NewSignal(st.SliderDisplay(ev.Raw))
		lo, hi, step := 0.0, 1.0, st.SliderStep()
		if st.SliderPercent() {
			lo, hi, step = 0, 100, 5
		}
		mgo.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
			sliderControl(sig, lo, hi, step, st.LabelText()+i18n.T(" 滑杆"), disabled, func() {
				if disabled {
					return
				}
				v := sig.Peek()
				if st.SliderPercent() {
					v = math.Round(v/5) * 5
				} else {
					v = math.Round(v*10) / 10
				}
				raw := st.RawForSliderValue(v)
				if c, ok := st.Choice(raw); ok {
					raw = c.Raw
				}
				labelSig.Set(st.SliderDisplay(raw))
				commit(raw)
			})
			mgo.Text(labelSig).Style(
				s.Width(48),
				s.FontSize(12.5),
				s.TextColor(colTextMuted),
				s.TextAlign(s.End),
				s.NoShrink(true),
			)
		})

	case core.KindStepper:
		cur := 0
		for i, c := range st.Choices {
			if strings.EqualFold(c.Raw, ev.Raw) {
				cur = i
				break
			}
		}
		sig := mgo.NewSignal(cur)
		stepperControl(sig, 0, len(st.Choices)-1, st.LabelText(), disabled, func() {
			idx := sig.Peek()
			if idx >= 0 && idx < len(st.Choices) {
				commit(st.Choices[idx].Raw)
			}
		})

	default:
		mgo.Text(st.ChoiceLabel(ev.Raw)).Style(
			s.FontSize(12.5), s.TextColor(colTextMuted),
		)
	}
}

func switchTokens(st core.Setting) (on, off string) {
	for _, c := range st.Choices {
		low := strings.ToLower(c.Raw)
		if low == "on" || low == "1" {
			on = c.Raw
		}
		if low == "off" || low == "0" {
			off = c.Raw
		}
	}
	if on == "" && len(st.Choices) > 0 {
		on = st.Choices[len(st.Choices)-1].Raw
	}
	if off == "" && len(st.Choices) > 0 {
		off = st.Choices[0].Raw
	}
	return on, off
}

func (a *App) pageHeader(title, lede string) {
	mgo.Column().Style(s.Padding(4, 0, 0, 0), s.Gap(4)).Children(func() {
		mgo.Text(title).Style(s.FontSize(21), s.FontWeight(s.Semibold), s.TextColor(colText), s.LetterSpacing(0.2))
		mgo.Text(lede).Style(s.FontSize(13), s.TextColor(colTextFaint))
	})
}

func (a *App) pageFooter(extra func()) mgo.Element {
	return mgo.Row().
		Style(
			s.Width(s.Fill),
			s.Padding(14, 2, 0, 2),
			s.Align(s.Center),
			s.Gap(10),
		).
		Children(func() {
			mgo.Textf(i18n.T("已修改 %d 项，自动保存"), a.dirtySig).Style(
				s.FontSize(12.5), s.TextColor(colTextFaint), s.NoShrink(true),
			)
			mgo.Text(a.messageSig).Style(
				s.FontSize(12),
				s.TextColor(colTextMuted),
				s.Grow(1),
				s.SingleLine(true),
			)
			if extra != nil {
				extra()
			}
		})
}

func (a *App) pageNotice() {
	if a.running {
		mgo.Text(i18n.T("游戏运行中：已锁定全部编辑，避免与 F1 菜单互相覆盖（退出游戏后自动解锁）。")).
			Style(s.FontSize(12.5), s.TextColor(colAmber), s.Padding(4, 0, 0, 0))
	}
}

func (a *App) settingsAbsentNotice() {
	if a.ws != nil && !a.ws.SettingsFileExists() {
		mgo.Text(i18n.T("尚未进入过游戏：当前显示默认值，首次修改后才会创建 settings.ini。")).
			Style(s.FontSize(12.5), s.TextColor(colAmber), s.Padding(4, 0, 0, 0))
	}
}

func (a *App) frameContentPadding(children func()) {
	mgo.Column().Style(s.Width(s.Fill), s.Padding(6, 0, 28, 0), s.Gap(4)).Children(children)
}

func (a *App) disabledMessage() string {
	if a.running {
		return i18n.T("游戏运行中，编辑已锁定。")
	}
	return ""
}
