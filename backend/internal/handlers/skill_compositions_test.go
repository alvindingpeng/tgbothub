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

func TestMemberOnboardingCompositionRequiresOrderedSteps(t *testing.T) {
	composition, ok := skills.FindComposition("member-onboarding")
	if !ok || len(composition.Skills) != 3 || composition.Skills[0] != "captcha" || composition.Skills[1] != "rules" || composition.Skills[2] != "welcome" {
		t.Fatalf("unexpected onboarding steps: %#v", composition.Skills)
	}
	registry := skills.NewRegistry()
	for _, skill := range skills.Builtins() {
		if err := registry.Register(skill); err != nil {
			t.Fatal(err)
		}
	}
	rules, _ := registry.Get("rules")
	config := compositionDefaults(rules.Manifest())
	if config["show_on_join"] != true || config["force_accept"] != true {
		t.Fatalf("onboarding rules must require confirmation: %#v", config)
	}
}
