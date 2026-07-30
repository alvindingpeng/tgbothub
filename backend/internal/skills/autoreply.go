package skills

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"

	"github.com/telegrambothub/backend/internal/database"
	telebot "gopkg.in/telebot.v3"
)

// AutoReply 智能回复技能
type AutoReply struct{}

func (s *AutoReply) Manifest() SkillManifest {
	return SkillManifest{
		ID:          "auto-reply",
		Name:        "智能回复",
		Description: "关键词自动回复 · 精确/模糊匹配 · 多回复随机选择",
		Category:    "engagement",
		Icon:        "chat",
		Tier:        "free",
		Version:     "1.0.0",
		ConfigSchema: []ConfigField{
			{Key: "rules", Label: "回复规则", Type: "array", Default: nil,
				Hint: "关键词匹配规则列表，每项包含 keyword, reply, exact 字段"},
			{Key: "match_mode", Label: "默认匹配模式", Type: "select", Default: "contains",
				Options: []ConfigOption{
					{Label: "模糊匹配", Value: "contains"},
					{Label: "精确匹配", Value: "exact"},
				},
				Hint: "contains=包含关键词即触发, exact=完全匹配才触发"},
			{Key: "ignore_case", Label: "忽略大小写", Type: "toggle", Default: true, Hint: "匹配关键词时是否忽略英文字母大小写"},
			{Key: "cooldown", Label: "冷却时间(秒)", Type: "number", Default: 5, Min: intPtr(0), Max: intPtr(300), Hint: "同一用户触发自动回复的最小间隔"},
		},
	}
}

func (s *AutoReply) Priority() int { return 4 }

func (s *AutoReply) Commands() []SkillCommand {
	return []SkillCommand{
		{
			Name:        "reply_add",
			Description: "添加回复规则（keyword;reply）",
			AdminOnly:   true,
			TextContent: true,
			Handler:     s.handleReplyAdd,

			Usage:    "/reply_add <关键词>;<自动回复>",
			Examples: []string{"/reply_add 你好;您好，请问有什么可以帮您"}},
		{
			Name:        "reply_remove",
			Description: "删除回复规则",
			AdminOnly:   true,
			Handler:     s.handleReplyRemove,

			Usage:    "/reply_remove <关键词>",
			Examples: []string{"/reply_remove 你好"}},
		{
			Name:        "reply_list",
			Description: "查看所有规则",
			AdminOnly:   false,
			Handler:     s.handleReplyList,

			Usage:    "/reply_list",
			Examples: []string{"/reply_list"}},
		{
			Name:        "reply_mode",
			Description: "匹配模式 exact/contains",
			AdminOnly:   true,
			Handler:     s.handleReplyMode,

			Usage:    "/reply_mode <exact|contains>",
			Examples: []string{"/reply_mode contains"}},
		{
			Name:        "reply_test",
			Description: "测试匹配",
			AdminOnly:   true,
			Handler:     s.handleReplyTest,

			Usage:    "/reply_test <关键词>",
			Examples: []string{"/reply_test 你好"}},
	}
}

// ============ 事件处理 ============

func (s *AutoReply) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	if msg.Text == "" {
		return nil
	}

	rules := s.getRules(ctx.Config)
	if len(rules) == 0 {
		return nil
	}

	textLower := strings.ToLower(msg.Text)

	for _, rule := range rules {
		if rule.Keyword == "" || len(rule.Replies) == 0 {
			continue
		}

		matched := false
		if rule.Mode == "exact" {
			matched = textLower == strings.ToLower(rule.Keyword)
		} else {
			// 默认 contains 模式，不区分大小写
			matched = strings.Contains(textLower, strings.ToLower(rule.Keyword))
		}

		if matched {
			// 多回复随机选择
			reply := rule.Replies[rand.Intn(len(rule.Replies))]

			var err error
			if CommandRichTextEnabled(ctx.DB, "auto-reply", "reply_add") && IsRichHTML(reply) {
				// 富文本模式：渲染为图片发送（不支持 ReplyTo）
				_, err = SendRichContent(ctx, msg.Chat, reply, nil)
			} else {
				_, err = ctx.Bot.Send(msg.Chat, reply, &telebot.SendOptions{
					ReplyTo: msg,
				})
			}
			if err == nil {
				ctx.Logger("replied", "auto-reply", fmt.Sprintf("匹配关键词「%s」已回复", rule.Keyword))
			}
			return nil
		}
	}

	return nil
}

func (s *AutoReply) HandleCallback(ctx SkillContext, cb *telebot.Callback) error {
	return nil
}

func (s *AutoReply) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *AutoReply) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

// ============ 规则类型 ============

type replyRule struct {
	Keyword string   `json:"keyword"`
	Replies []string `json:"replies"`
	Mode    string   `json:"mode"` // "exact" 或 "contains"
}

func (s *AutoReply) getRules(config map[string]interface{}) []replyRule {
	rules := make([]replyRule, 0)

	raw, ok := config["rules"]
	if !ok {
		return rules
	}

	switch v := raw.(type) {
	case []interface{}:
		for _, item := range v {
			if m, ok := item.(map[string]interface{}); ok {
				rule := replyRule{
					Keyword: getString(m, "keyword"),
					Mode:    getString(m, "mode"),
				}
				if rule.Mode == "" {
					rule.Mode = "contains"
				}

				// 处理 replies 数组
				if repliesRaw, ok := m["replies"]; ok {
					switch rr := repliesRaw.(type) {
					case []interface{}:
						for _, r := range rr {
							if rs, ok := r.(string); ok && rs != "" {
								rule.Replies = append(rule.Replies, rs)
							}
						}
					}
				}

				if rule.Keyword != "" && len(rule.Replies) > 0 {
					rules = append(rules, rule)
				}
			}
		}
	}

	return rules
}

func (s *AutoReply) setRules(config map[string]interface{}, rules []replyRule) {
	config["rules"] = rules
}

// ============ 命令处理器 ============

func (s *AutoReply) handleReplyAdd(c telebot.Context) error {
	args := strings.Fields(c.Message().Text)
	if len(args) < 2 {
		return c.Reply("用法: /reply_add <keyword>;<reply>\n\n用分号分隔关键词和回复内容")
	}

	input := strings.Join(args[1:], " ")
	parts := strings.SplitN(input, ";", 2)
	if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
		return c.Reply("格式错误。用法: /reply_add <keyword>;<reply>")
	}

	keyword := strings.TrimSpace(parts[0])
	reply := strings.TrimSpace(parts[1])

	config := s.loadConfigFromDB(c)
	rules := s.getRules(config)

	// 获取当前匹配模式
	mode := "contains"
	if m, ok := config["reply_mode"].(string); ok && m == "exact" {
		mode = "exact"
	}

	// 查找是否已存在相同关键词
	found := false
	for i, rule := range rules {
		if rule.Keyword == keyword {
			// 追加回复到已有规则
			rules[i].Replies = append(rules[i].Replies, reply)
			found = true
			break
		}
	}

	if !found {
		rules = append(rules, replyRule{
			Keyword: keyword,
			Replies: []string{reply},
			Mode:    mode,
		})
	}

	config["rules"] = rules

	if err := s.saveConfig(c, config); err != nil {
		return c.Reply("保存失败，请稍后重试。")
	}

	if found {
		return c.Reply(fmt.Sprintf("✅ 已为关键词「%s」追加回复", keyword))
	}
	return c.Reply(fmt.Sprintf("✅ 已添加规则: %s → %s", keyword, reply))
}

func (s *AutoReply) handleReplyRemove(c telebot.Context) error {
	args := strings.Fields(c.Message().Text)
	if len(args) < 2 {
		return c.Reply("用法: /reply_remove <keyword>")
	}

	keyword := strings.Join(args[1:], " ")

	config := s.loadConfigFromDB(c)
	rules := s.getRules(config)

	newRules := make([]replyRule, 0)
	removed := false
	for _, rule := range rules {
		if rule.Keyword == keyword {
			removed = true
			continue
		}
		newRules = append(newRules, rule)
	}

	if !removed {
		return c.Reply(fmt.Sprintf("未找到关键词「%s」的规则", keyword))
	}

	config["rules"] = newRules

	if err := s.saveConfig(c, config); err != nil {
		return c.Reply("保存失败，请稍后重试。")
	}

	return c.Reply(fmt.Sprintf("✅ 已删除规则: %s", keyword))
}

func (s *AutoReply) handleReplyList(c telebot.Context) error {
	config := s.loadConfigFromDB(c)
	rules := s.getRules(config)

	if len(rules) == 0 {
		return c.Reply("当前没有任何回复规则。\n\n使用 /reply_add <keyword>;<reply> 添加")
	}

	mode := "模糊匹配"
	if m, ok := config["reply_mode"].(string); ok && m == "exact" {
		mode = "精确匹配"
	}

	lines := []string{fmt.Sprintf("📋 回复规则列表（%s）:", mode)}
	for _, rule := range rules {
		repliesPreview := strings.Join(rule.Replies, " | ")
		if len(repliesPreview) > 50 {
			repliesPreview = repliesPreview[:50] + "..."
		}
		lines = append(lines, fmt.Sprintf("  • %s → %s", rule.Keyword, repliesPreview))
	}

	return c.Reply(strings.Join(lines, "\n"))
}

func (s *AutoReply) handleReplyMode(c telebot.Context) error {
	args := strings.Fields(c.Message().Text)
	if len(args) < 2 || (args[1] != "exact" && args[1] != "contains") {
		return c.Reply("用法: /reply_mode exact/contains")
	}

	mode := args[1]
	if err := s.updateConfig(c, "reply_mode", mode); err != nil {
		return c.Reply("更新失败，请稍后重试。")
	}

	label := "模糊匹配"
	if mode == "exact" {
		label = "精确匹配"
	}
	return c.Reply(fmt.Sprintf("✅ 匹配模式已切换为: %s", label))
}

func (s *AutoReply) handleReplyTest(c telebot.Context) error {
	args := strings.Fields(c.Message().Text)
	if len(args) < 2 {
		return c.Reply("用法: /reply_test <keyword>")
	}

	keyword := strings.Join(args[1:], " ")

	config := s.loadConfigFromDB(c)
	rules := s.getRules(config)

	keywordLower := strings.ToLower(keyword)
	matchedRules := make([]string, 0)

	for _, rule := range rules {
		if rule.Keyword == "" {
			continue
		}

		matched := false
		if rule.Mode == "exact" {
			matched = keywordLower == strings.ToLower(rule.Keyword)
		} else {
			matched = strings.Contains(keywordLower, strings.ToLower(rule.Keyword))
		}

		if matched {
			for _, reply := range rule.Replies {
				matchedRules = append(matchedRules, fmt.Sprintf("  • %s → %s", rule.Keyword, reply))
			}
		}
	}

	if len(matchedRules) == 0 {
		return c.Reply(fmt.Sprintf("没有规则匹配「%s」", keyword))
	}

	return c.Reply(fmt.Sprintf("匹配到以下规则:\n%s", strings.Join(matchedRules, "\n")))
}

// ============ 配置辅助 ============

func (s *AutoReply) updateConfig(c telebot.Context, key string, value interface{}) error {
	config := s.loadConfigFromDB(c)
	config[key] = value

	configJSON, err := json.Marshal(config)
	if err != nil {
		return err
	}

	botID, chatID := s.getBotAndChatID(c)
	if botID == "" {
		return fmt.Errorf("无法获取 botID")
	}

	_, err = database.Pool.Exec(context.Background(),
		`UPDATE skill_instances SET config = $1
		 WHERE bot_id = $2 AND chat_id = $3 AND skill_id = 'auto-reply'`,
		configJSON, botID, chatID)
	return err
}

func (s *AutoReply) loadConfigFromDB(c telebot.Context) map[string]interface{} {
	botID, chatID := s.getBotAndChatID(c)

	config := map[string]interface{}{}

	if botID == "" {
		return config
	}

	var configJSON []byte
	err := database.Pool.QueryRow(context.Background(),
		`SELECT config FROM skill_instances
		 WHERE bot_id = $1 AND chat_id = $2 AND skill_id = 'auto-reply'`,
		botID, chatID).Scan(&configJSON)
	if err == nil && configJSON != nil {
		_ = json.Unmarshal(configJSON, &config)
	}

	return config
}

func (s *AutoReply) saveConfig(c telebot.Context, config map[string]interface{}) error {
	configJSON, err := json.Marshal(config)
	if err != nil {
		return err
	}

	botID, chatID := s.getBotAndChatID(c)
	if botID == "" {
		return fmt.Errorf("无法获取 botID")
	}

	_, err = database.Pool.Exec(context.Background(),
		`UPDATE skill_instances SET config = $1
		 WHERE bot_id = $2 AND chat_id = $3 AND skill_id = 'auto-reply'`,
		configJSON, botID, chatID)
	return err
}

func (s *AutoReply) getBotAndChatID(c telebot.Context) (string, int64) {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return "", 0
	}

	botUsername := ""
	if c.Bot().Me != nil {
		botUsername = c.Bot().Me.Username
	}

	var dbBotID string
	err := database.Pool.QueryRow(context.Background(),
		`SELECT id FROM bots WHERE username = $1`, botUsername).Scan(&dbBotID)
	if err != nil {
		return "", msg.Chat.ID
	}

	return dbBotID, msg.Chat.ID
}

func getString(m map[string]interface{}, key string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}
