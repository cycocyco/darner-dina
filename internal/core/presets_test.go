package core

import "testing"

// Every preset value must be a legal schema choice, and presets must not
// force an upscaler (no GPU vendor detection; AMD/Intel users keep theirs).
func TestPresetValuesAreLegalChoices(t *testing.T) {
	byKey := map[string]Setting{}
	for _, s := range Schema {
		byKey[s.Key] = s
	}
	for _, p := range Presets {
		if _, ok := p.Values["upscaler"]; ok {
			t.Errorf("preset %s must not force upscaler", p.ID)
		}
		for key, raw := range p.Values {
			s, ok := byKey[key]
			if !ok {
				t.Errorf("preset %s: unknown key %q", p.ID, key)
				continue
			}
			legal := raw == s.Default
			for _, c := range s.Choices {
				if c.Raw == raw {
					legal = true
				}
			}
			if !legal {
				t.Errorf("preset %s: %s=%q is not a legal choice", p.ID, key, raw)
			}
		}
		for _, key := range []string{"draw_distance", "traffic_density", "crowd_density", "ray_tracing"} {
			if _, ok := p.Values[key]; !ok {
				t.Errorf("preset %s missing %s", p.ID, key)
			}
		}
	}
}
