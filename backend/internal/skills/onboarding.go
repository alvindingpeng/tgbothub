package skills

import telebot "gopkg.in/telebot.v3"

func ContinueOnboardingAfterVerification(ctx SkillContext, chat *telebot.Chat, user *telebot.User) error {
	if chat == nil || user == nil || ctx.LiveConfig == nil {
		return nil
	}
	if cfg, enabled := ctx.LiveConfig("rules", chat.ID); enabled && getBoolConfig(cfg, "show_on_join", true) {
		ctx.ChatID = chat.ID
		ctx.Config = cfg
		ctx.OnboardingVerified = true
		return (&Rules{}).HandleMemberJoin(ctx, joinMessage(chat, user))
	}
	return SendOnboardingWelcome(ctx, chat, user)
}

func SendOnboardingWelcome(ctx SkillContext, chat *telebot.Chat, user *telebot.User) error {
	if chat == nil || user == nil || ctx.LiveConfig == nil {
		return nil
	}
	if cfg, enabled := ctx.LiveConfig("captcha", chat.ID); enabled && cfg["welcome_after"] == false {
		return nil
	}
	cfg, enabled := ctx.LiveConfig("welcome", chat.ID)
	if !enabled {
		return nil
	}
	ctx.ChatID = chat.ID
	ctx.Config = cfg
	ctx.OnboardingVerified = true
	return (&Welcome{}).HandleMemberJoin(ctx, joinMessage(chat, user))
}

func joinMessage(chat *telebot.Chat, user *telebot.User) *telebot.Message {
	return &telebot.Message{Chat: chat, UserJoined: user, UsersJoined: []telebot.User{*user}}
}

func shouldDeferWelcome(ctx SkillContext, msg *telebot.Message) bool {
	if ctx.OnboardingVerified || msg == nil || msg.Chat == nil || msg.UserJoined == nil || ctx.LiveConfig == nil {
		return false
	}
	if _, enabled := ctx.LiveConfig("captcha", msg.Chat.ID); enabled {
		if ctx.Bot == nil || !IsAdmin(ctx.Bot, msg.Chat, msg.UserJoined) {
			return true
		}
	}
	if cfg, enabled := ctx.LiveConfig("rules", msg.Chat.ID); enabled {
		return getBoolConfig(cfg, "show_on_join", true)
	}
	return false
}

func shouldDeferRules(ctx SkillContext, msg *telebot.Message) bool {
	if ctx.OnboardingVerified || msg == nil || msg.Chat == nil || msg.UserJoined == nil || ctx.LiveConfig == nil {
		return false
	}
	if _, enabled := ctx.LiveConfig("captcha", msg.Chat.ID); enabled {
		return ctx.Bot == nil || !IsAdmin(ctx.Bot, msg.Chat, msg.UserJoined)
	}
	return false
}
