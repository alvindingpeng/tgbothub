package skills

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"

	telebot "gopkg.in/telebot.v3"
)

func RequiredRights(id string, cfg map[string]any) []string {
	const del = "can_delete_messages"
	const restrict = "can_restrict_members"
	switch id {
	case "type-locks", "auto-cleanup":
		return []string{del}
	case "anti-spam":
		if cfg["block_repeats"] == true {
			return []string{del}
		}
	case "welcome":
		if cfg["welcome_clean"] == true {
			return []string{del}
		}
	case "captcha", "warn-system":
		return []string{del, restrict}
	case "anti-flood":
		return []string{restrict}
	case "content-filter":
		if cfg["default_action"] == "kick" || cfg["default_action"] == "ban" {
			return []string{del, restrict}
		}
		return []string{del}
	case "rules":
		if cfg["force_accept"] == true {
			return []string{restrict}
		}
	}
	return nil
}

// Use the authenticated worker scope, never a mutable Telegram username.
func saveCommandConfig(ctx SkillContext, skill Skill, changes map[string]any) error {
	if ctx.DB == nil || ctx.BotID == "" || ctx.ConfigRevision == "" {
		return errors.New("技能上下文不可用")
	}
	m := skill.Manifest()
	cfg := maps.Clone(ctx.Config)
	if cfg == nil {
		cfg = map[string]any{}
	}
	for k, v := range changes {
		if slices.Contains(m.SecretFields, k) || k == "api_url" || k == "api_base" {
			return errors.New("请在控制台更新凭据")
		}
		if v == nil {
			delete(cfg, k)
		} else {
			cfg[k] = v
		}
	}
	NormalizeConfig(m.ID, cfg)
	// Commands can supply typed slices; validate their exact JSON representation.
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	var stored map[string]any
	if err = json.Unmarshal(raw, &stored); err != nil {
		return err
	}
	if err = ValidateConfig(m, stored); err != nil {
		return err
	}
	previous := RequiredRights(m.ID, ctx.Config)
	for _, right := range RequiredRights(m.ID, stored) {
		if slices.Contains(previous, right) {
			continue
		}
		if ctx.Bot == nil || ctx.Bot.Me == nil {
			return errors.New("无法确认机器人权限")
		}
		member, err := ctx.Bot.ChatMemberOf(&telebot.Chat{ID: ctx.ChatID}, ctx.Bot.Me)
		if err != nil || member == nil || member.Role != telebot.Creator && (member.Role != telebot.Administrator || right == "can_delete_messages" && !member.CanDeleteMessages || right == "can_restrict_members" && !member.CanRestrictMembers) {
			return errors.New("机器人权限不足")
		}
	}
	tag, err := ctx.DB.Exec(context.Background(), `UPDATE skill_instances SET config=$4,updated_at=now() WHERE bot_id=$1 AND chat_id=$2 AND skill_id=$3 AND enabled AND xmin::text=$5`, ctx.BotID, ctx.ChatID, m.ID, raw, ctx.ConfigRevision)
	if err != nil || tag.RowsAffected() != 1 {
		return errors.New("配置已变更或技能已暂停，请重试")
	}
	return nil
}
