package skills

import (
	"strings"
	"testing"
)

func TestBuiltinContracts(t *testing.T) {
	r := NewRegistry()
	for _, s := range Builtins() {
		if err := r.Register(s); err != nil {
			t.Error(err)
		}
	}
	for _, m := range r.Definitions() {
		t.Run(m.ID, func(t *testing.T) {
			defaults := map[string]any{}
			for _, f := range m.ConfigSchema {
				if _, exists := defaults[f.Key]; exists || f.Key == "" {
					t.Errorf("duplicate or empty field %q", f.Key)
				}
				defaults[f.Key] = f.Default
			}
			for _, key := range m.SecretFields {
				if key != "api_key" {
					t.Fatalf("add %s to the skill_config_versions SQL redaction before enabling this credential", key)
				}
				if defaults[key] != "" {
					t.Errorf("secret %q must be declared with an empty default", key)
				}
			}
			if err := ValidateConfig(m, defaults); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestSkillSchema(t *testing.T) {
	for _, tt := range []struct {
		s     Skill
		cfg   map[string]any
		field string
	}{
		{&Captcha{}, map[string]any{"timeout": nil}, "timeout"},
		{&Captcha{}, map[string]any{"mode": "bad"}, "mode"},
		{&Captcha{}, map[string]any{"max_retries": 1.5}, "max_retries"},
		{&Captcha{}, map[string]any{"welcome_after": "false"}, "welcome_after"},
		{&AIAssistant{}, map[string]any{"api_base": "http://example.invalid"}, "api_base"},
		{&VoiceTranscribe{}, map[string]any{"api_url": "https://user@example.invalid"}, "api_url"},
		{&AIAssistant{}, map[string]any{"max_tokens": 4097}, "max_tokens"},
		{&AIAssistant{}, map[string]any{"temperature": 0.7}, ""},
		{&AutoReply{}, map[string]any{"rules": []any{"hi"}}, "rules"},
		{&AutoReply{}, map[string]any{"rules": []any{map[string]any{"keyword": "hi", "replies": []any{1}}}}, "replies"},
		{&AutoReply{}, map[string]any{"rules": []any{map[string]any{"keyword": "hi", "replies": []any{"hello"}}}}, ""},
		{&CustomCommands{}, map[string]any{"commands": []any{map[string]any{"name": "test"}}}, "response"},
		{&Checkin{}, map[string]any{"undeclared": 1}, "undeclared"},
		{&ScheduledMessages{}, map[string]any{"timezone": "invalid-zone"}, "timezone"},
	} {
		err := ValidateConfig(tt.s.Manifest(), tt.cfg)
		if (err == nil) != (tt.field == "") || err != nil && !strings.Contains(err.Error(), tt.field) {
			t.Errorf("%s %v: %v", tt.s.Manifest().ID, tt.cfg, err)
		}
	}
}
func TestLegacySkillSettings(t *testing.T) {
	for _, tc := range []struct {
		id   string
		cfg  map[string]any
		key  string
		want any
	}{
		{"captcha", map[string]any{"timeout_seconds": 181}, "timeout", 181},
		{"welcome", map[string]any{"welcome_delay": 3}, "auto_delete", true},
		{"anti-flood", map[string]any{"duration_minutes": 3}, "punish_duration", float64(180)},
		{"warn-system", map[string]any{"warn_duration": "2h"}, "punish_duration", 7200},
		{"warn-system", map[string]any{"warn_action": "kick"}, "punish_action", "kick"},
	} {
		NormalizeConfig(tc.id, tc.cfg)
		NormalizeConfig(tc.id, tc.cfg)
		if tc.cfg[tc.key] != tc.want {
			t.Errorf("%s: %v", tc.id, tc.cfg)
		}
	}
	if (&WarnSystem{}).getWarnAction(nil) != "mute" {
		t.Fatal("default punishment differs from UI")
	}
}

func TestAutoReplySchemaBehavior(t *testing.T) {
	if !autoReplyMatches("Hello", "HELLO", "", "exact", true) {
		t.Fatal("case-insensitive exact match failed")
	}
	if autoReplyMatches("Hello", "HELLO world", "", "exact", false) {
		t.Fatal("case-sensitive exact match was broadened")
	}
	if !autoReplyMatches("hello", "say hello", "", "contains", true) {
		t.Fatal("contains match failed")
	}
}
