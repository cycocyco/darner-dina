package core

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Env is an environment snapshot (variable name to value). Keeping it as a
// value makes path resolution and environment-lock detection testable without
// touching the process environment.
type Env map[string]string

// SystemEnv returns the current process environment.
func SystemEnv() Env {
	e := Env{}
	for _, kv := range os.Environ() {
		if i := strings.IndexByte(kv, '='); i > 0 {
			e[kv[:i]] = kv[i+1:]
		}
	}
	return e
}

// Get returns the value of key, or "" when unset.
func (e Env) Get(key string) string {
	if e == nil {
		return ""
	}
	if v, ok := e[key]; ok {
		return v
	}
	// Windows environment names are case-insensitive; a variable set as
	// darner_home in the registry must still be seen as DARNER_HOME.
	for k, v := range e {
		if strings.EqualFold(k, key) {
			return v
		}
	}
	return ""
}

// Has reports whether key is present with a non-empty value, as Darner's
// folders::outside and env readers treat it.
func (e Env) Has(key string) bool {
	return strings.TrimSpace(e.Get(key)) != ""
}

// unquoted mirrors darner_core::config::unquoted: surrounding spaces and
// quotes go, as cmd keeps them (`set X="D:\a b"`).
func unquoted(v string) string {
	return strings.TrimSpace(strings.Trim(strings.TrimSpace(v), `"`))
}

// envPathValue reads an environment path the way Darner's Config::load does:
// empty (or only quotes) is unset, surrounding spaces/quotes are trimmed.
func envPathValue(e Env, key string) string {
	return unquoted(e.Get(key))
}

// looksWindowsPath reports whether p uses Windows path syntax even when tests
// run on Linux (drive letter or backslashes without a slash).
func looksWindowsPath(p string) bool {
	if len(p) >= 2 && p[1] == ':' {
		return true
	}
	return strings.Contains(p, `\`) && !strings.Contains(p, "/")
}

// joinPath joins path elements, keeping Windows separators for Windows-looking
// bases so Windows-path logic can be tested on Linux.
func joinPath(base string, elems ...string) string {
	if runtime.GOOS != "windows" && !looksWindowsPath(base) {
		all := make([]string, 0, 1+len(elems))
		all = append(all, base)
		all = append(all, elems...)
		return filepath.Join(all...)
	}
	sep := `\`
	out := strings.TrimRight(base, `/\`)
	for _, elem := range elems {
		elem = strings.Trim(elem, `/\`)
		if elem == "" {
			continue
		}
		if out == "" {
			out = elem
			continue
		}
		if strings.HasSuffix(out, sep) {
			out += elem
		} else {
			out += sep + elem
		}
	}
	if out == "" && strings.HasPrefix(base, sep) {
		out = sep
	}
	return out
}

// dirPath is filepath.Dir that also understands Windows separators on Linux.
func dirPath(p string) string {
	if runtime.GOOS != "windows" && !looksWindowsPath(p) {
		return filepath.Dir(p)
	}
	p = strings.TrimRight(p, `/\`)
	if p == "" {
		return ""
	}
	i := strings.LastIndexAny(p, `/\`)
	if i < 0 {
		return ""
	}
	if i == 0 {
		return p[:1]
	}
	if i == 2 && len(p) >= 2 && p[1] == ':' {
		return p[:3]
	}
	return p[:i]
}

// basePath is the last element of a path, accepting both separators.
func basePath(p string) string {
	p = strings.TrimRight(p, `/\`)
	i := strings.LastIndexAny(p, `/\`)
	if i < 0 {
		return p
	}
	return p[i+1:]
}

// normPathKey normalises a path for case-insensitive Windows comparisons and
// deduplication, as Darner's folders::same, place_key and policy helpers do.
func normPathKey(p string) string {
	s := strings.ReplaceAll(p, "/", `\`)
	s = strings.TrimRight(s, `\`)
	return strings.ToLower(s)
}

func samePath(a, b string) bool {
	return normPathKey(a) == normPathKey(b)
}

// isWithin reports whether child is parent or lies inside parent, comparing
// case-insensitively with both slash styles (Darner's policy::is_within).
func isWithin(child, parent string) bool {
	c, p := normPathKey(child), normPathKey(parent)
	if c == p {
		return true
	}
	if p == "" {
		return false
	}
	return strings.HasPrefix(c, p+`\`)
}

func fileExists(path string) bool {
	if path == "" {
		return false
	}
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

func dirExists(path string) bool {
	if path == "" {
		return false
	}
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

func fileSize(path string) (int64, bool) {
	if path == "" {
		return 0, false
	}
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return 0, false
	}
	return st.Size(), true
}
