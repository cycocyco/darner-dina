// Package profile implements the darner-dina configuration profile file
// format (M4). A profile is a Darner official settings export
// ([darner-settings] header plus [settings]/[menu]/[controls]/[controller]
// sections) layered with two extra sections F1 ignores on import:
// [darner-dina] metadata and [darner-dina-dlss5] for the DLSS 5 settings
// the official format does not carry.
package profile

import (
	"bufio"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// MaxImportSize is Darner's official import limit.
const MaxImportSize = 1 << 20 // 1 MiB

// OfficialSections are the sections Darner's F1 import understands.
var OfficialSections = []string{"settings", "menu", "controls", "controller"}

// DLSS5Keys are the dlss5.ini keys carried in [darner-dina-dlss5].
var DLSS5Keys = []string{"enabled", "preset", "style", "intensity", "tone", "structure", "skin", "mask", "ui", "passes", "color", "lights"}

// Metadata is the [darner-dina] section.
type Metadata struct {
	Name          string
	Author        string
	GPU           string
	VRAMGB        int
	DarnerVersion string
	CreatedAt     string // RFC3339
	Note          string
}

// Profile is one parsed profile file.
type Profile struct {
	Meta     Metadata
	Sections map[string]map[string]string // official sections only
	DLSS5    map[string]string            // nil when section absent
}

var (
	ErrTooLarge    = errors.New("profile file exceeds 1 MiB import limit")
	ErrBadHeader   = errors.New("missing [darner-settings] header")
	ErrBadFormat   = errors.New("format is not darner-settings")
	ErrBadVersion  = errors.New("unsupported profile version")
	ErrBadMetadata = errors.New("invalid metadata value")
)

// Parse parses profile file contents. Unknown sections and keys are
// ignored, matching Darner's F1 import behaviour.
func Parse(data []byte) (*Profile, error) {
	if len(data) > MaxImportSize {
		return nil, ErrTooLarge
	}
	text := decodeText(data)
	raw := map[string]map[string]string{}
	section := ""
	sc := bufio.NewScanner(strings.NewReader(text))
	sc.Buffer(make([]byte, 0, 64*1024), MaxImportSize)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			if _, ok := raw[section]; !ok {
				raw[section] = map[string]string{}
			}
			continue
		}
		if section == "" {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		raw[section][strings.TrimSpace(k)] = strings.TrimSpace(v) // last wins
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	head, ok := raw["darner-settings"]
	if !ok {
		return nil, ErrBadHeader
	}
	if head["format"] != "darner-settings" {
		return nil, ErrBadFormat
	}
	if v, err := strconv.Atoi(head["version"]); err != nil || v != 1 {
		return nil, ErrBadVersion
	}
	p := &Profile{Sections: map[string]map[string]string{}}
	for _, s := range OfficialSections {
		if kv, ok := raw[s]; ok {
			p.Sections[s] = kv
		}
	}
	if kv, ok := raw["darner-dina-dlss5"]; ok {
		p.DLSS5 = map[string]string{}
		for _, k := range DLSS5Keys {
			if v, ok := kv[k]; ok {
				p.DLSS5[k] = v
			}
		}
	}
	if kv, ok := raw["darner-dina"]; ok {
		p.Meta = Metadata{
			Name: kv["name"], Author: kv["author"], GPU: kv["gpu"],
			DarnerVersion: kv["darner_version"], CreatedAt: kv["created_at"],
			Note: kv["note"],
		}
		p.Meta.VRAMGB, _ = strconv.Atoi(kv["vram_gb"])
	}
	return p, nil
}

// Serialize renders the profile in the layered format. Metadata values are
// validated so they cannot break out of their line or section.
func (p *Profile) Serialize() ([]byte, error) {
	for _, v := range []string{p.Meta.Name, p.Meta.Author, p.Meta.GPU, p.Meta.DarnerVersion, p.Meta.CreatedAt, p.Meta.Note} {
		if err := validateMetaValue(v); err != nil {
			return nil, err
		}
	}
	for _, kv := range p.Sections {
		for k, v := range kv {
			if err := validateMetaValue(k); err != nil {
				return nil, err
			}
			if strings.ContainsAny(v, "\n\r") {
				return nil, fmt.Errorf("%w: %q", ErrBadMetadata, v)
			}
		}
	}
	for k, v := range p.DLSS5 {
		if strings.ContainsAny(k+v, "\n\r[]") {
			return nil, fmt.Errorf("%w: %q", ErrBadMetadata, k)
		}
	}
	var b strings.Builder
	b.WriteString("[darner-settings]\nformat = darner-settings\nversion = 1\n")
	for _, s := range OfficialSections {
		kv := p.Sections[s]
		if len(kv) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n[%s]\n", s)
		writeSorted(&b, kv)
	}
	if p.DLSS5 != nil {
		b.WriteString("\n[darner-dina-dlss5]\n")
		for _, k := range DLSS5Keys {
			if v, ok := p.DLSS5[k]; ok {
				fmt.Fprintf(&b, "%s = %s\n", k, v)
			}
		}
	}
	b.WriteString("\n[darner-dina]\n")
	meta := map[string]string{
		"name": p.Meta.Name, "author": p.Meta.Author, "gpu": p.Meta.GPU,
		"darner_version": p.Meta.DarnerVersion, "created_at": p.Meta.CreatedAt,
		"note": p.Meta.Note,
	}
	if p.Meta.VRAMGB > 0 {
		meta["vram_gb"] = strconv.Itoa(p.Meta.VRAMGB)
	}
	writeSorted(&b, meta)
	return []byte(b.String()), nil
}

func writeSorted(b *strings.Builder, kv map[string]string) {
	keys := make([]string, 0, len(kv))
	for k, v := range kv {
		if v != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(b, "%s = %s\n", k, kv[k])
	}
}

func validateMetaValue(v string) error {
	if strings.ContainsAny(v, ";\n\r[]#") {
		return fmt.Errorf("%w: %q", ErrBadMetadata, v)
	}
	return nil
}

// decodeText mirrors Darner: UTF-16 LE/BE with BOM, else UTF-8 lossy.
func decodeText(data []byte) string {
	if len(data) >= 2 && data[0] == 0xFF && data[1] == 0xFE {
		return decodeUTF16(data[2:], true)
	}
	if len(data) >= 2 && data[0] == 0xFE && data[1] == 0xFF {
		return decodeUTF16(data[2:], false)
	}
	return strings.TrimPrefix(string(data), "\ufeff")
}

func decodeUTF16(data []byte, littleEndian bool) string {
	runes := make([]rune, 0, len(data)/2)
	for i := 0; i+1 < len(data); i += 2 {
		var u uint16
		if littleEndian {
			u = uint16(data[i]) | uint16(data[i+1])<<8
		} else {
			u = uint16(data[i])<<8 | uint16(data[i+1])
		}
		runes = append(runes, rune(u))
	}
	return string(runes)
}
