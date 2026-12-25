//go:build windows

package core

import (
	"sort"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// systemEnvOverride is one DARNER_* variable found in the persistent Windows
// environment (registry), not just the current process environment.
type systemEnvOverride struct {
	Scope string
	Name  string
	Value string
}

// readSystemEnvOverrides reads DARNER_* values from HKCU\Environment and the
// machine environment keys. It only reads the registry.
func readSystemEnvOverrides() []systemEnvOverride {
	var out []systemEnvOverride
	seen := map[string]bool{}
	read := func(root registry.Key, path, scope string) {
		key, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
		if err != nil {
			return
		}
		defer key.Close()
		names, err := key.ReadValueNames(-1)
		if err != nil {
			return
		}
		sort.Strings(names)
		for _, name := range names {
			upper := strings.ToUpper(name)
			if !strings.HasPrefix(upper, "DARNER_") {
				continue
			}
			text, _, err := key.GetStringValue(name)
			if err != nil {
				continue
			}
			keyID := scope + "\x00" + upper
			if seen[keyID] {
				continue
			}
			seen[keyID] = true
			out = append(out, systemEnvOverride{Scope: scope, Name: name, Value: text})
		}
	}
	read(registry.CURRENT_USER, `Environment`, `HKCU\Environment`)
	read(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`, `HKLM\SYSTEM\CurrentControlSet\Control\Session Manager\Environment`)
	read(registry.LOCAL_MACHINE, `Environment`, `HKLM\Environment`)
	return out
}
