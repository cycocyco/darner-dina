//go:build !windows

package core

// systemEnvOverride is one DARNER_* variable found in the persistent Windows
// environment. Non-Windows platforms do not have the registry keys, so
// scanning skips this check (the returned slice is always nil).
type systemEnvOverride struct {
	Scope string
	Name  string
	Value string
}

func readSystemEnvOverrides() []systemEnvOverride { return nil }
