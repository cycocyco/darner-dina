package i18n

import (
	"regexp"
	"testing"
)

func TestTablesComplete(t *testing.T) {
	for k, v := range zhCN {
		// Context-disambiguated keys carry a parenthetical sense marker
		// that is not displayed: 关闭（选项） is the Off option, while
		// plain 关闭 is the Close button.
		if k == "关闭（选项）" && v == "关闭" {
			continue
		}
		// 全部（相册排序） is the album flat-sort option; plain 全部 is
		// a different sense elsewhere.
		if k == "全部（相册排序）" && v == "全部" {
			continue
		}
		if v != k {
			t.Errorf("zh-CN table is not identity for %q", k)
		}
	}
	for _, l := range Languages {
		tbl := tables[l.Tag]
		if tbl == nil {
			t.Errorf("no table for %q", l.Tag)
			continue
		}
		if len(tbl) != len(zhCN) {
			t.Errorf("table sizes differ: zh-CN %d, %s %d", len(zhCN), l.Tag, len(tbl))
		}
		for k := range zhCN {
			if tbl[k] == "" {
				t.Errorf("%s missing %q", l.Tag, k)
			}
		}
		for k := range tbl {
			if _, ok := zhCN[k]; !ok {
				t.Errorf("%s has extra key %q", l.Tag, k)
			}
		}
	}
}

var verbRe = regexp.MustCompile(`%[#0\-+]*\d*(?:\.\d+)?[a-zA-Z]`)

func TestPlaceholdersMatch(t *testing.T) {
	for _, l := range Languages {
		for k, v := range tables[l.Tag] {
			kv := verbRe.FindAllString(k, -1)
			vv := verbRe.FindAllString(v, -1)
			if len(kv) != len(vv) {
				t.Errorf("placeholder count %q -> %q", k, v)
				continue
			}
			for i := range kv {
				if kv[i] != vv[i] {
					t.Errorf("placeholder %d %q -> %q", i, k, v)
				}
			}
		}
	}
}

func TestFallbackAndSwitch(t *testing.T) {
	defer Set(ZhCN)
	Set(ZhCN)
	if got := T("概览"); got != "概览" {
		t.Errorf("zh T = %q", got)
	}
	Set(En)
	if got := T("概览"); got != "Overview" {
		t.Errorf("en T = %q", got)
	}
	if got := T("不存在的字符串xyz"); got != "不存在的字符串xyz" {
		t.Errorf("missing fallback = %q", got)
	}
	Set(De)
	if Current() != De || T("概览") == "概览" {
		t.Errorf("de switch = %q %q", Current(), T("概览"))
	}
	Set(Lang("ja")) // no table
	if Current() != En {
		t.Errorf("unknown lang = %q, want en fallback", Current())
	}
}

func TestParse(t *testing.T) {
	if Parse("zh-TW") != ZhTW || Parse("zh-HK") != ZhTW || Parse("zh-Hant") != ZhTW {
		t.Error("Traditional Chinese tags must map to zh-TW")
	}
	if Parse("zh") != ZhCN || Parse("zh-CN") != ZhCN || Parse("zh-Hans") != ZhCN {
		t.Error("Simplified Chinese tags must map to zh-CN")
	}
	if Parse("de-DE") != De || Parse("fr") != Fr || Parse("es-ES") != Es || Parse("it-IT") != It {
		t.Error("supported tags must map to their language")
	}
	if Parse("cs-CZ") != Cs || Parse("pl") != Pl || Parse("pt-BR") != PtBR ||
		Parse("pt") != PtBR || Parse("ru-RU") != Ru || Parse("tr-TR") != Tr {
		t.Error("batch-3 tags must map to their language")
	}
	if Parse("ja") != En || Parse("") != En {
		t.Error("unsupported must default to English")
	}
}
