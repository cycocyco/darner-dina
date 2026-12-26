package core

import "strings"

// DLSS5Keys is the canonical order of DLSS 5's eleven dlss5.ini rows
// (crates/darner-hle/src/settings/neural.rs ROWS).
var DLSS5Keys = []string{
	"enabled", "preset", "style", "intensity", "tone", "structure", "skin", "mask", "ui", "passes", "color",
}

// DefaultDLSS5 returns DLSS 5's defaults from neural.rs DEFAULTS:
// enabled Off, preset 0, style 1, intensity/tone/structure 100%, skin Auto,
// mask Off, ui Off.
func DefaultDLSS5() map[string]string {
	m := map[string]string{}
	for _, s := range Schema {
		if s.File != KindDLSS5 {
			continue
		}
		m[strings.TrimPrefix(s.Key, "dlss5.")] = s.Default
	}
	// Keep the source defaults explicit even if the schema changes.
	fallback := map[string]string{
		"enabled": "Off", "preset": "0", "style": "1", "intensity": "100%",
		"tone": "100%", "structure": "100%", "skin": "Auto", "mask": "Off", "ui": "Off", "passes": "1", "color": "100%",
	}
	for k, v := range fallback {
		if _, ok := m[k]; !ok {
			m[k] = v
		}
	}
	return m
}

// ParseDLSS5 decodes dlss5.ini into canonical choice tokens, mirroring
// neural.rs encode/decode: values match choices case-insensitively, invalid
// values keep the default, and later lines win.
func ParseDLSS5(text string) map[string]string {
	out := DefaultDLSS5()
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		s, ok := SchemaSetting("dlss5." + key)
		if !ok {
			continue
		}
		if c, ok := s.Choice(val); ok {
			out[key] = c.Raw
		}
	}
	return out
}

// RenderDLSS5 encodes all eleven rows in canonical order, as Darner rewrites
// the whole file on every save (neural.rs encode).
func RenderDLSS5(values map[string]string) []byte {
	def := DefaultDLSS5()
	var b strings.Builder
	for _, key := range DLSS5Keys {
		v := values[key]
		if s, ok := SchemaSetting("dlss5." + key); ok {
			if c, found := s.Choice(v); found {
				v = c.Raw
			} else {
				v = def[key]
			}
		} else if v == "" {
			v = def[key]
		}
		b.WriteString(key)
		b.WriteString(" = ")
		b.WriteString(v)
		b.WriteByte('\n')
	}
	return []byte(b.String())
}
