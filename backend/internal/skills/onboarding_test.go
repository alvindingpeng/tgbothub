package skills

import (
	"testing"

	telebot "gopkg.in/telebot.v3"
)

func TestOnboardingWelcomeWaitsForVerificationAndRules(t *testing.T) {
	msg := &telebot.Message{Chat: &telebot.Chat{ID: -1001}, UserJoined: &telebot.User{ID: 42}}
	ctx := SkillContext{LiveConfig: func(id string, _ int64) (map[string]any, bool) {
		switch id {
		case "captcha":
			return map[string]any{}, true
		case "rules":
			return map[string]any{"show_on_join": true}, true
		default:
			return nil, false
		}
	}}
	if !shouldDeferWelcome(ctx, msg) || !shouldDeferRules(ctx, msg) {
		t.Fatal("an unverified member must not receive welcome or rules before CAPTCHA")
	}
	ctx.OnboardingVerified = true
	if shouldDeferWelcome(ctx, msg) || shouldDeferRules(ctx, msg) {
		t.Fatal("the explicit post-verification continuation must bypass join gates")
	}
}

func TestJoinMessagePreservesGroupIdentityAndSyntheticFields(t *testing.T) {
	chat := &telebot.Chat{ID: -1001, Type: telebot.ChatSuperGroup, Title: "Original group"}
	user := &telebot.User{ID: 42}
	msg := joinMessage(chat, user)
	if msg.ID != 0 || msg.Chat != chat || msg.Chat.Title != "Original group" || msg.Chat.Type != telebot.ChatSuperGroup || msg.UserJoined != user || len(msg.UsersJoined) != 1 || msg.UsersJoined[0].ID != user.ID {
		t.Fatalf("unexpected synthetic join message: %+v", msg)
	}
}

func TestOnboardingWelcomeWaitsForRulesWhenCaptchaIsDisabled(t *testing.T) {
	msg := &telebot.Message{Chat: &telebot.Chat{ID: -1001}, UserJoined: &telebot.User{ID: 42}}
	ctx := SkillContext{LiveConfig: func(id string, _ int64) (map[string]any, bool) {
		if id == "rules" {
			return map[string]any{"show_on_join": true}, true
		}
		return nil, false
	}}
	if !shouldDeferWelcome(ctx, msg) {
		t.Fatal("welcome must wait until the rules handler sends its message")
	}
	ctx.LiveConfig = func(id string, _ int64) (map[string]any, bool) {
		if id == "rules" {
			return map[string]any{"show_on_join": false}, true
		}
		return nil, false
	}
	if shouldDeferWelcome(ctx, msg) {
		t.Fatal("welcome must not wait when rules are hidden on join")
	}
}
