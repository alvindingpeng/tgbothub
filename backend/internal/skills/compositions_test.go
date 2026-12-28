package skills

import "testing"

func TestCompositionsReferenceUniqueRegisteredSkills(t *testing.T) {
	registry := NewRegistry()
	for _, skill := range Builtins() {
		if err := registry.Register(skill); err != nil {
			t.Fatal(err)
		}
	}
	for _, composition := range Compositions() {
		seen := map[string]bool{}
		if len(composition.Skills) == 0 {
			t.Fatalf("composition %q is empty", composition.ID)
		}
		for _, id := range composition.Skills {
			if seen[id] {
				t.Errorf("composition %q repeats skill %q", composition.ID, id)
			}
			seen[id] = true
			if _, ok := registry.Get(id); !ok {
				t.Errorf("composition %q refers to unregistered skill %q", composition.ID, id)
			}
		}
	}
}
