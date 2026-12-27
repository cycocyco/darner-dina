package core

import (
	"github.com/cycocyco/darner-dina/internal/i18n"
	"strings"
)

// versionNotes is the launcher's version knowledge table. It is updated with
// the launcher; unknown versions have no notes.
var versionNotes = map[string][]string{
	"v2026.12.24.04": {
		"此版本建议关闭原始反射（Raw reflections / Beer RR），改用光线重建（Ray Reconstruction）替代。",
	},
}

// VersionNotes returns the notes for a Darner version (e.g.
// "v2026.12.24.04"). Unknown or empty versions return an empty result.
func VersionNotes(version string) []string {
	key := normalizeVersion(version)
	if key == "" {
		return nil
	}
	notes, ok := versionNotes[key]
	if !ok || len(notes) == 0 {
		return nil
	}
	out := make([]string, len(notes))
	for i, n := range notes {
		out[i] = i18n.T(n)
	}
	return out
}

func normalizeVersion(version string) string {
	v := strings.TrimSpace(version)
	v = strings.Trim(v, `"'`)
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if strings.EqualFold(v, i18n.T("未知")) || strings.EqualFold(v, "unknown") {
		return ""
	}
	// Accept "darner v2026.12.24.04" as well as a bare version.
	if fields := strings.Fields(v); len(fields) > 0 {
		if len(fields) == 2 && strings.EqualFold(fields[0], "darner") {
			v = fields[1]
		} else {
			v = strings.Join(fields, " ")
		}
	}
	if v[0] != 'v' && v[0] != 'V' {
		v = "v" + v
	}
	return strings.ToLower(v)
}
