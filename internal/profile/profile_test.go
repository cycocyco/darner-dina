package profile

import (
	"errors"
	"strings"
	"testing"
)

const sample = "[darner-settings]\nformat = darner-settings\nversion = 1\n\n[settings]\nresolution_scale = 100\n\n[menu]\nengine = native\n\n[unknown-section]\nfoo = bar\n\n[darner-dina-dlss5]\nenabled = On\nintensity = 60%\nbogus = x\n\n[darner-dina]\nname = 夜航配置\nauthor = example\nvram_gb = 16\n"

func TestParseLayered(t *testing.T) {
	p, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	if p.Meta.Name != "夜航配置" || p.Meta.VRAMGB != 16 {
		t.Errorf("meta = %+v", p.Meta)
	}
	if p.Sections["menu"]["engine"] != "native" {
		t.Errorf("menu = %v", p.Sections["menu"])
	}
	if _, ok := p.Sections["unknown-section"]; ok {
		t.Error("unknown section kept")
	}
	if p.DLSS5["enabled"] != "On" || len(p.DLSS5) != 2 {
		t.Errorf("dlss5 = %v", p.DLSS5)
	}
}

func TestParseOfficialOnlyLeavesDLSS5Nil(t *testing.T) {
	p, err := Parse([]byte("[darner-settings]\nformat = darner-settings\nversion = 1\n[menu]\nconsole = series-x\n"))
	if err != nil {
		t.Fatal(err)
	}
	if p.DLSS5 != nil {
		t.Errorf("dlss5 = %v, want nil", p.DLSS5)
	}
}

func TestParseRejects(t *testing.T) {
	if _, err := Parse([]byte("[menu]\nengine = native\n")); !errors.Is(err, ErrBadHeader) {
		t.Errorf("err = %v", err)
	}
	if _, err := Parse([]byte("[darner-settings]\nformat = other\nversion = 1\n")); !errors.Is(err, ErrBadFormat) {
		t.Errorf("err = %v", err)
	}
	if _, err := Parse([]byte("[darner-settings]\nformat = darner-settings\nversion = 2\n")); !errors.Is(err, ErrBadVersion) {
		t.Errorf("err = %v", err)
	}
	if _, err := Parse([]byte(strings.Repeat("x", MaxImportSize+1))); !errors.Is(err, ErrTooLarge) {
		t.Errorf("err = %v", err)
	}
}

func TestRoundTrip(t *testing.T) {
	p, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	out, err := p.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	p2, err := Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if p2.Meta != p.Meta || p2.DLSS5["intensity"] != "60%" || p2.Sections["settings"]["resolution_scale"] != "100" {
		t.Errorf("round trip mismatch: %+v", p2)
	}
}

func TestSerializeRejectsInjection(t *testing.T) {
	p := &Profile{Meta: Metadata{Name: "x\n[menu]\nengine = classic"}}
	if _, err := p.Serialize(); !errors.Is(err, ErrBadMetadata) {
		t.Errorf("err = %v", err)
	}
}
