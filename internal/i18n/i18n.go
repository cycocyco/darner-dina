// Package i18n holds the launcher's UI string tables.
//
// Architecture (batch 1: zh-CN + en; batch 2: zh-TW, de, fr, es, it;
// batch 3: cs, pl, pt-BR, ru, tr — all 12 Darner languages):
//
//   - Keys are the Chinese source strings themselves (gettext style), so
//     call sites read i18n.T("概览") and untranslated strings degrade to
//     readable Chinese instead of opaque keys.
//   - One table file per language: zh_cn.go (identity), en.go, later
//     zh_tw.go, de.go, ... A missing entry falls back to English, then to
//     the Chinese source.
//   - Schema labels/About and other package-level data keep their Chinese
//     source in the data table and are localized at render time through
//     T, so switching language never needs a data rebuild.
//   - Switching is instant: MyGo re-renders from state, and every string
//     is looked up at render/production time, so Set + a UI refresh is
//     enough; no restart prompt.
package i18n

import (
	"os"
	"strings"
	"sync/atomic"
)

// Lang is a UI language tag, matching Darner's locale tags.
type Lang string

const (
	ZhCN Lang = "zh-CN"
	ZhTW Lang = "zh-TW"
	En   Lang = "en"
	De   Lang = "de"
	Fr   Lang = "fr"
	Es   Lang = "es"
	It   Lang = "it"
	Cs   Lang = "cs"
	Pl   Lang = "pl"
	PtBR Lang = "pt-BR"
	Ru   Lang = "ru"
	Tr   Lang = "tr"
)

// Languages lists the languages with a table in this build, in menu order.
// Later batches append here as their tables land.
var Languages = []struct {
	Tag  Lang
	Name string // native name, shown untranslated in the picker
}{
	{ZhCN, "简体中文"},
	{ZhTW, "繁體中文"},
	{En, "English"},
	{De, "Deutsch"},
	{Fr, "Français"},
	{Es, "Español"},
	{It, "Italiano"},
	{Cs, "Čeština"},
	{Pl, "Polski"},
	{PtBR, "Português (Brasil)"},
	{Ru, "Русский"},
	{Tr, "Türkçe"},
}

var current atomic.Value // Lang

func init() { current.Store(ZhCN) }

// Current returns the active UI language.
func Current() Lang { return current.Load().(Lang) }

// Set switches the active language. Unknown tags fall back to English.
func Set(l Lang) {
	for _, e := range Languages {
		if e.Tag == l {
			current.Store(l)
			return
		}
	}
	current.Store(En)
}

// Parse normalizes a stored/system language tag to a supported Lang.
// Traditional Chinese variants map to zh-TW, other Chinese to zh-CN;
// unsupported languages default to English, per the product decision
// for first run.
func Parse(tag string) Lang {
	t := strings.ToLower(strings.TrimSpace(tag))
	t = strings.ReplaceAll(t, "_", "-")
	switch {
	case strings.HasPrefix(t, "zh-tw"), strings.HasPrefix(t, "zh-hk"),
		strings.HasPrefix(t, "zh-mo"), strings.Contains(t, "hant"):
		return ZhTW
	case strings.HasPrefix(t, "zh"):
		return ZhCN
	}
	if strings.HasPrefix(t, "pt") {
		return PtBR
	}
	for _, l := range []Lang{En, De, Fr, Es, It, Cs, Pl, Ru, Tr} {
		if t == string(l) || strings.HasPrefix(t, string(l)+"-") {
			return l
		}
	}
	return En
}

// SystemDefault picks the first-run language from the environment:
// Chinese systems get zh-CN, everything else English.
func SystemDefault() Lang {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
		if v := os.Getenv(k); v != "" {
			return Parse(v)
		}
	}
	if v := systemLanguageTag(); v != "" {
		return Parse(v)
	}
	return En
}

var tables = map[Lang]map[string]string{
	ZhCN: zhCN,
	ZhTW: zhTW,
	En:   en,
	De:   de,
	Fr:   fr,
	Es:   es,
	It:   it,
	Cs:   cs,
	Pl:   pl,
	PtBR: ptBR,
	Ru:   ru,
	Tr:   tr,
}

// T translates a Chinese source string into the active language.
// Missing entries fall back to English, then to the source itself.
func T(src string) string {
	lang := Current()
	if lang == ZhCN {
		// Identity except context keys like 关闭（选项）, whose zh-CN
		// display text differs from the source key.
		if s, ok := zhCN[src]; ok && s != "" {
			return s
		}
		return src
	}
	if s, ok := tables[lang][src]; ok && s != "" {
		return s
	}
	if s, ok := en[src]; ok && s != "" {
		return s
	}
	return src
}
