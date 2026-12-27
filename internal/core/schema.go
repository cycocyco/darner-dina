package core

import (
	"fmt"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"math"
	"strconv"
	"strings"
)

// SettingKind is the control family a schema item prefers.
type SettingKind string

const (
	KindSegmented SettingKind = "segmented"
	KindSwitch    SettingKind = "switch"
	KindSelect    SettingKind = "select"
	KindSlider    SettingKind = "slider"
	KindStepper   SettingKind = "stepper"
	KindText      SettingKind = "text"
)

// EffectTiming mirrors Darner's settings::When: when a changed value reaches
// the game. An external launcher's changes are written to the ini and apply
// on the next start at the latest, as PLAN §14.5 notes.
type EffectTiming string

const (
	EffectNow       EffectTiming = "now"        // Darner applies while running
	EffectReset     EffectTiming = "reset"      // Darner applies at frame reset
	EffectStart     EffectTiming = "start"      // Darner applies at next start
	EffectNextStart EffectTiming = "next_start" // launcher/start option, next start
)

// Text returns a short Chinese description of the timing.
func (e EffectTiming) Text() string {
	switch e {
	case EffectNow:
		return i18n.T("立即生效")
	case EffectReset:
		return i18n.T("立即生效（帧重置）")
	case EffectStart:
		return i18n.T("下次启动生效")
	case EffectNextStart:
		return i18n.T("下次启动生效")
	default:
		return i18n.T("下次启动生效")
	}
}

// Choice distinguishes the raw token written to the ini from its display text
// (Darner's Choice{text, value}; dlss5.ini's tokens differ from labels).
type Choice struct {
	Raw   string
	Label string
}

// Setting describes one ini key: where it lives (file + section), its raw
// tokens and display copy, its default, environment override and when it takes
// effect. Pages and UI read only this table.
type Setting struct {
	Key         string
	File        FileKind
	FileLabel   string // "settings.ini", "menu_style.ini", "dlss5.ini", "controls.ini"
	Section     string
	Label       string
	About       string
	Kind        SettingKind
	Choices     []Choice
	Default     string // raw token shown when the key is absent or "default"
	EnvVars     []string
	Effect      EffectTiming
	EffectText  string
	Pages       []string
	Group       string
	RenamedFrom []string // old keys migrated by renamed_key, for diagnostics
}

// Pages and groups used by the UI.
const (
	PageOverview = "overview"
	PageGraphics = "graphics"
	PageFrameGen = "framegen"
	PageAdvanced = "advanced"
	PageControls = "controls"

	GroupStart    = "start"
	GroupDisplay  = "display"
	GroupUpscale  = "upscale"
	GroupDLSS5    = "dlss5"
	GroupFrameGen = "framegen"
	GroupRay      = "ray"
)

// SettingFileLabel gives the file name for display and diagnostics.
func (s Setting) SettingFileLabel() string {
	if s.FileLabel != "" {
		return s.FileLabel
	}
	switch s.File {
	case KindMenuStyle:
		return MenuStyleFileName
	case KindDLSS5:
		return DLSS5FileName
	case KindControls:
		return ControlsFileName
	default:
		return SettingsFileName
	}
}

// Choice finds the choice whose raw token matches (case-insensitive).
func (s Setting) Choice(raw string) (Choice, bool) {
	for _, c := range s.Choices {
		if equalFoldASCII(c.Raw, raw) {
			return c, true
		}
	}
	return Choice{}, false
}

// ChoiceLabel returns the display text for a raw token, marking unknown values
// as "自定义（value）" so the UI never overwrites them silently.
func (s Setting) ChoiceLabel(raw string) string {
	if c, ok := s.Choice(raw); ok {
		return i18n.T(c.Label)
	}
	if raw == "" || strings.EqualFold(raw, "default") {
		return i18n.T("默认")
	}
	return fmt.Sprintf(i18n.T("自定义（%s）"), raw)
}

// ValidRaw reports whether raw is one of the item's choices.
func (s Setting) ValidRaw(raw string) bool {
	_, ok := s.Choice(raw)
	return ok
}

// OnPage reports whether the setting belongs to page.
func (s Setting) OnPage(page string) bool {
	for _, p := range s.Pages {
		if p == page {
			return true
		}
	}
	return false
}

// SchemaSetting returns the setting with key.
func SchemaSetting(key string) (Setting, bool) {
	for _, s := range Schema {
		if s.Key == key {
			return s, true
		}
	}
	return Setting{}, false
}

// SettingsByPageGroup returns the schema items of one page/group in table
// order.
func SettingsByPageGroup(page, group string) []Setting {
	var out []Setting
	for _, s := range Schema {
		if s.OnPage(page) && s.Group == group {
			out = append(out, s)
		}
	}
	return out
}

// SettingsByPage returns every schema item of a page in table order.
func SettingsByPage(page string) []Setting {
	var out []Setting
	for _, s := range Schema {
		if s.OnPage(page) {
			out = append(out, s)
		}
	}
	return out
}

// numericValue parses a raw token for slider/stepper controls: numbers,
// percentages and "off" -> 0 are understood.
func (s Setting) numericValue(raw string) (float64, bool) {
	if strings.EqualFold(strings.TrimSpace(raw), "off") {
		return 0, true
	}
	t := strings.TrimSpace(raw)
	t = strings.TrimSuffix(t, "%")
	v, err := strconv.ParseFloat(t, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// NumericValue exposes numericValue for UI sliders.
func (s Setting) NumericValue(raw string) (float64, bool) {
	return s.numericValue(raw)
}

// SliderPercent reports whether the slider's choices are percentages
// (dlss5.ini's 0%..100% rows) rather than a 0..1 fraction.
func (s Setting) SliderPercent() bool {
	for _, c := range s.Choices {
		if strings.HasSuffix(strings.TrimSpace(c.Raw), "%") {
			return true
		}
	}
	return false
}

// SliderDisplay formats a slider value's display text.
func (s Setting) SliderDisplay(raw string) string {
	if raw == "" || strings.EqualFold(raw, "default") {
		return i18n.T("默认")
	}
	if !s.ValidRaw(raw) {
		return fmt.Sprintf(i18n.T("自定义（%s）"), raw)
	}
	if s.SliderPercent() {
		v, _ := s.numericValue(raw)
		return fmt.Sprintf("%.0f%%", math.Round(v))
	}
	v, _ := s.numericValue(raw)
	return fmt.Sprintf("%.2f", v)
}

// RawForSliderValue maps a slider's numeric value back to a valid raw token.
func (s Setting) RawForSliderValue(v float64) string {
	if s.SliderPercent() {
		return fmt.Sprintf("%.0f%%", math.Round(v))
	}
	if v <= 0.0001 {
		for _, c := range s.Choices {
			if strings.EqualFold(c.Raw, "off") {
				return c.Raw
			}
		}
		return "0"
	}
	if math.Abs(v-1) < 0.0001 {
		for _, c := range s.Choices {
			if strings.EqualFold(c.Raw, "1") {
				return c.Raw
			}
		}
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
}

// SliderStep returns the step between the item's numeric choices.
func (s Setting) SliderStep() float64 {
	if s.SliderPercent() {
		return 5
	}
	// The sharpening row goes from off(0) through 0.1..1 in 0.1 steps.
	return 0.1
}

func equalFoldASCII(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if ca >= 'A' && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}

// LabelText is the localized setting label. The schema table keeps the
// Chinese source; localization happens at render time.
func (s Setting) LabelText() string { return i18n.T(s.Label) }

// AboutText is the localized setting description, including the expert
// (untested) note appended in the active language.
func (s Setting) AboutText() string {
	about := s.About
	note := ""
	if strings.HasSuffix(about, untestedSettingNote) {
		about = strings.TrimSuffix(about, untestedSettingNote)
		note = i18n.T(untestedSettingNote)
	}
	return i18n.T(about) + note
}

// EffectTextLocalized is the localized effect-timing note.
func (s Setting) EffectTextLocalized() string { return i18n.T(s.EffectText) }
