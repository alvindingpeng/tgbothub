package handlers

import (
	"testing"

	"github.com/telegrambothub/backend/internal/skills"
)

func TestCompositionDefaultsAreValid(t *testing.T) {
	registry := skills.NewRegistry()
	for _, skill := range skills.Builtins() {
		if err := registry.Register(skill); err != nil {
			t.Fatal(err)
		}
	}
	for _, composition := range skills.Compositions() {
		for _, id := range composition.Skills {
			skill, ok := registry.Get(id)
			if !ok {
				t.Fatalf("composition %q refers to missing skill %q", composition.ID, id)
			}
			if err := skills.ValidateConfig(skill.Manifest(), compositionDefaults(skill.Manifest())); err != nil {
				t.Errorf("%s default config is invalid: %v", id, err)
			}
		}
	}
}
