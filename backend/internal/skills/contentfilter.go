package skills

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/telegrambothub/backend/internal/database"
	telebot "gopkg.in/telebot.v3"
)

// ContentFilter 内容过滤技能
// 参考 Rose Blocklist：关键词黑/白名单、通配符匹配、前缀/精确匹配
type ContentFilter struct{}

// 关键词规则结构
type FilterRule struct {
	Keyword string `json:"keyword"`  // 关键词
	Mode    string `json:"mode"`     // exact / prefix / wildcard / regex
	Action  string `json:"action"`   // delete / warn / kick / ban
	IsWhite bool   `json:"is_white"` // true = 白名单，false = 黑名单
}

func (s *ContentFilter) Manifest() SkillManifest {
	return SkillManifest{
		ID:          "content-filter",
		Name:        "内容过滤",
		Description: "关键词黑/白名单 · 通配符匹配（? *）· 前缀匹配（prefix:）· 精确匹配（exact:）· 正则匹配 · 多级处理（删除/警告/踢出/封禁）",
		Category:    "moderation",
		Icon:        "filter",
		Tier:        "free",
		Version:     "1.0.0",
		ConfigSchema: []ConfigField{
			{Key: "admin_exempt", Label: "管理员豁免", Type: "toggle", Default: true, Hint: "管理员消息不受过滤限制"},
			{Key: "default_action", Label: "默认处理动作", Type: "select", Default: "delete",
				Options: []ConfigOption{
					{Label: "仅删除", Value: "delete"},
					{Label: "删除+警告", Value: "warn"},
					{Label: "踢出", Value: "kick"},
					{Label: "封禁", Value: "ban"},
				},
				Hint: "命中黑名单关键词后的默认处理方式"},
			{Key: "warning_text", Label: "警告文案", Type: "text", Default: "⚠️ 您的消息包含违规内容，已被删除。", Placeholder: "触发过滤时的警告消息"},
			{Key: "case_sensitive", Label: "区分大小写", Type: "toggle", Default: false, Hint: "英文关键词是否区分大小写"},
		},
	}
}

func (s *ContentFilter) Priority() int { return 3 } // 在反垃圾和类型锁定之后

func (s *ContentFilter) Commands() []SkillCommand {
	return []SkillCommand{
		{
			Name:        "cf_add",
			Description: "添加关键词规则: /cf_add <模式> <关键词> [动作]\n模式: exact/prefix/wildcard/regex\n动作: delete/warn/kick/ban（可选，默认delete）",
			AdminOnly:   true,
			Handler:     s.handleAdd,

			Usage:    "/cf_add <模式> <关键词> [动作]",
			Examples: []string{"/cf_add exact 广告 delete", "/cf_add wildcard 代开发票 warn"}},
		{
			Name:        "cf_remove",
			Description: "移除关键词规则: /cf_remove <关键词>",
			AdminOnly:   true,
			Handler:     s.handleRemove,

			Usage:    "/cf_remove <关键词>",
			Examples: []string{"/cf_remove 广告"}},
		{
			Name:        "cf_list",
			Description: "查看关键词规则列表",
			AdminOnly:   false,
			Handler:     s.handleList,

			Usage:    "/cf_list",
			Examples: []string{"/cf_list"}},
		{
			Name:        "cf_whitelist",
			Description: "添加白名单: /cf_whitelist <关键词>",
			AdminOnly:   true,
			Handler:     s.handleWhitelist,

			Usage:    "/cf_whitelist <关键词>",
			Examples: []string{"/cf_whitelist 官方通知"}},
		{
			Name:        "cf_clear",
			Description: "清除所有规则",
			AdminOnly:   true,
			Handler:     s.handleClear,

			Usage:    "/cf_clear",
			Examples: []string{"/cf_clear"}},
		{
			Name:        "cf_status",
			Description: "查看过滤配置状态",
			AdminOnly:   false,
			Handler:     s.handleStatus,

			Usage:    "/cf_status",
			Examples: []string{"/cf_status"}},
	}
}

func (s *ContentFilter) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	if msg.Text == "" || msg.Chat == nil || msg.Sender == nil {
		return nil
	}

	// 管理员豁免
	adminExempt, _ := ctx.Config["admin_exempt"].(bool)
	if adminExempt && ctx.Bot != nil && IsAdmin(ctx.Bot, msg.Chat, msg.Sender) {
		return nil
	}

	// 加载规则
	rules := s.loadRules(ctx.BotID, ctx.ChatID)

	// 先检查白名单（白名单优先）
	caseSensitive, _ := ctx.Config["case_sensitive"].(bool)
	for _, rule := range rules {
		if !rule.IsWhite {
			continue
		}
		if s.matchKeyword(msg.Text, rule, caseSensitive) {
			// 白名单命中，允许通过
			return nil
		}
	}

	// 检查黑名单
	for _, rule := range rules {
		if rule.IsWhite {
			continue
		}
		if s.matchKeyword(msg.Text, rule, caseSensitive) {
			return s.executeAction(ctx, msg, rule)
		}
	}

	return nil
}

func (s *ContentFilter) HandleCallback(ctx SkillContext, cb *telebot.Callback) error {
	return nil
}

func (s *ContentFilter) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *ContentFilter) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

// ============ 关键词匹配 ============

func (s *ContentFilter) matchKeyword(text string, rule FilterRule, caseSensitive bool) bool {
	keyword := rule.Keyword
	searchText := text

	if !caseSensitive {
		keyword = strings.ToLower(keyword)
		searchText = strings.ToLower(text)
	}

	switch rule.Mode {
	case "exact":
		// 精确匹配
		words := strings.Fields(searchText)
		for _, w := range words {
			if w == keyword {
				return true
			}
		}
		return false

	case "prefix":
		// 前缀匹配：检查是否有词以 keyword 开头
		words := strings.Fields(searchText)
		for _, w := range words {
			if strings.HasPrefix(w, keyword) {
				return true
			}
		}
		return false

	case "wildcard":
		// 通配符匹配：将 * 转为 .*?，将 ? 转为 .
		pattern := regexp.QuoteMeta(keyword)
		pattern = strings.ReplaceAll(pattern, `\*`, ".*?")
		pattern = strings.ReplaceAll(pattern, `\?`, ".")
		pattern = "(?i)" + pattern
		re, err := regexp.Compile(pattern)
		if err != nil {
			return false
		}
		return re.MatchString(searchText)

	case "regex":
		// 正则匹配
		flags := ""
		if !caseSensitive {
			flags = "(?i)"
		}
		re, err := regexp.Compile(flags + keyword)
		if err != nil {
			return false
		}
		return re.MatchString(searchText)

	default:
		// 默认：子串匹配
		return strings.Contains(searchText, keyword)
	}
}

// ============ 动作执行 ============

func (s *ContentFilter) executeAction(ctx SkillContext, msg *telebot.Message, rule FilterRule) error {
	if ctx.Bot == nil {
		return nil
	}

	action := rule.Action
	if action == "" {
		// 使用默认动作
		defaultAction, _ := ctx.Config["default_action"].(string)
		if defaultAction == "" {
			defaultAction = "delete"
		}
		action = defaultAction
	}

	switch action {
	case "delete":
		_ = ctx.Bot.Delete(msg)
		ctx.Logger("deleted", "content-filter", fmt.Sprintf("命中关键词: %s", rule.Keyword))
		return nil

	case "warn":
		_ = ctx.Bot.Delete(msg)
		warningText := "⚠️ 您的消息包含违规内容，已被删除。"
		if wt, ok := ctx.Config["warning_text"].(string); ok && wt != "" {
			warningText = wt
		}
		warnMsg, _ := ctx.Bot.Send(msg.Chat, warningText)
		if warnMsg != nil {
			go func() {
				time.Sleep(5 * time.Second)
				_ = ctx.Bot.Delete(warnMsg)
			}()
		}
		ctx.Logger("warned", "content-filter", fmt.Sprintf("命中关键词: %s", rule.Keyword))
		return nil

	case "kick":
		_ = ctx.Bot.Delete(msg)
		// 踢出用户（Telegram Bot API 需要 ban + unban 来实现 kick）
		chatMember := &telebot.ChatMember{User: msg.Sender, RestrictedUntil: 0}
		_ = ctx.Bot.Ban(msg.Chat, chatMember, false)
		time.Sleep(1 * time.Second)
		_ = ctx.Bot.Unban(msg.Chat, msg.Sender, false)
		ctx.Logger("kicked", "content-filter", fmt.Sprintf("命中关键词: %s", rule.Keyword))
		return nil

	case "ban":
		_ = ctx.Bot.Delete(msg)
		chatMember := &telebot.ChatMember{User: msg.Sender, RestrictedUntil: 0}
		_ = ctx.Bot.Ban(msg.Chat, chatMember, false)
		ctx.Logger("banned", "content-filter", fmt.Sprintf("命中关键词: %s", rule.Keyword))
		return nil
	}

	return nil
}

// ============ Redis 规则存储 ============

func (s *ContentFilter) rulesKey(botID string, chatID int64) string {
	return fmt.Sprintf("cf:rules:%s:%d", botID, chatID)
}

func (s *ContentFilter) loadRules(botID string, chatID int64) []FilterRule {
	if database.Redis == nil {
		return nil
	}

	key := s.rulesKey(botID, chatID)
	data, err := database.Redis.Get(context.Background(), key).Result()
	if err != nil {
		return nil
	}

	var rules []FilterRule
	if err := json.Unmarshal([]byte(data), &rules); err != nil {
		return nil
	}
	return rules
}

func (s *ContentFilter) saveRules(botID string, chatID int64, rules []FilterRule) error {
	if database.Redis == nil {
		return fmt.Errorf("Redis 不可用")
	}

	data, err := json.Marshal(rules)
	if err != nil {
		return err
	}

	key := s.rulesKey(botID, chatID)
	return database.Redis.Set(context.Background(), key, string(data), 0).Err()
}

// ============ 命令处理器 ============

func (s *ContentFilter) handleAdd(c telebot.Context) error {
	args := strings.Fields(c.Message().Text)
	if len(args) < 3 {
		return c.Reply("用法: /cf_add <模式> <关键词> [动作]\n模式: exact/prefix/wildcard/regex\n动作: delete/warn/kick/ban（可选）\n\n示例:\n/cf_add exact 广告 delete\n/cf_add wildcard *菠菜* ban\n/cf_add regex 诈骗|骗子 warn")
	}

	mode := strings.ToLower(args[1])
	validModes := map[string]bool{"exact": true, "prefix": true, "wildcard": true, "regex": true}
	if !validModes[mode] {
		return c.Reply("❌ 无效模式。可用: exact, prefix, wildcard, regex")
	}

	keyword := args[2]
	action := "delete"
	if len(args) >= 4 {
		validActions := map[string]bool{"delete": true, "warn": true, "kick": true, "ban": true}
		action = strings.ToLower(args[3])
		if !validActions[action] {
			return c.Reply("❌ 无效动作。可用: delete, warn, kick, ban")
		}
	}

	botID, chatID := s.getBotAndChatID(c)
	rules := s.loadRules(botID, chatID)

	// 检查重复
	for _, r := range rules {
		if r.Keyword == keyword && r.Mode == mode {
			return c.Reply("⚠️ 该关键词规则已存在")
		}
	}

	rule := FilterRule{
		Keyword: keyword,
		Mode:    mode,
		Action:  action,
		IsWhite: false,
	}
	rules = append(rules, rule)

	if err := s.saveRules(botID, chatID, rules); err != nil {
		return c.Reply("❌ 保存规则失败")
	}

	actionLabel := map[string]string{"delete": "删除", "warn": "警告", "kick": "踢出", "ban": "封禁"}
	return c.Reply(fmt.Sprintf("✅ 已添加黑名单规则\n关键词: %s\n模式: %s\n动作: %s",
		keyword, mode, actionLabel[action]))
}

func (s *ContentFilter) handleRemove(c telebot.Context) error {
	args := strings.Fields(c.Message().Text)
	if len(args) < 2 {
		return c.Reply("用法: /cf_remove <关键词>")
	}

	keyword := args[1]
	botID, chatID := s.getBotAndChatID(c)
	rules := s.loadRules(botID, chatID)

	found := false
	var newRules []FilterRule
	for _, r := range rules {
		if r.Keyword == keyword {
			found = true
			continue
		}
		newRules = append(newRules, r)
	}

	if !found {
		return c.Reply("❌ 未找到该关键词规则")
	}

	if err := s.saveRules(botID, chatID, newRules); err != nil {
		return c.Reply("❌ 删除失败")
	}

	return c.Reply(fmt.Sprintf("✅ 已删除关键词规则: %s", keyword))
}

func (s *ContentFilter) handleList(c telebot.Context) error {
	botID, chatID := s.getBotAndChatID(c)
	rules := s.loadRules(botID, chatID)

	if len(rules) == 0 {
		return c.Reply("📋 当前没有关键词过滤规则。\n使用 /cf_add 添加规则")
	}

	actionLabel := map[string]string{"delete": "删除", "warn": "警告", "kick": "踢出", "ban": "封禁"}

	var blacklist, whitelist []string
	for _, r := range rules {
		tag := ""
		if r.IsWhite {
			tag = "⚪"
		} else {
			tag = "⚫"
		}
		entry := fmt.Sprintf("%s [%s] `%s` → %s", tag, r.Mode, r.Keyword, actionLabel[r.Action])
		if r.IsWhite {
			whitelist = append(whitelist, entry)
		} else {
			blacklist = append(blacklist, entry)
		}
	}

	msg := "📋 **内容过滤规则**\n\n"
	if len(blacklist) > 0 {
		msg += "⚫ 黑名单:\n" + strings.Join(blacklist, "\n") + "\n\n"
	}
	if len(whitelist) > 0 {
		msg += "⚪ 白名单:\n" + strings.Join(whitelist, "\n")
	}

	return c.Reply(msg, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *ContentFilter) handleWhitelist(c telebot.Context) error {
	args := strings.Fields(c.Message().Text)
	if len(args) < 2 {
		return c.Reply("用法: /cf_whitelist <关键词>")
	}

	keyword := args[1]
	botID, chatID := s.getBotAndChatID(c)
	rules := s.loadRules(botID, chatID)

	// 检查重复
	for _, r := range rules {
		if r.Keyword == keyword && r.IsWhite {
			return c.Reply("⚠️ 该白名单关键词已存在")
		}
	}

	rule := FilterRule{
		Keyword: keyword,
		Mode:    "exact",
		Action:  "delete",
		IsWhite: true,
	}
	rules = append(rules, rule)

	if err := s.saveRules(botID, chatID, rules); err != nil {
		return c.Reply("❌ 保存失败")
	}

	return c.Reply(fmt.Sprintf("✅ 已添加白名单关键词: %s", keyword))
}

func (s *ContentFilter) handleClear(c telebot.Context) error {
	botID, chatID := s.getBotAndChatID(c)
	key := s.rulesKey(botID, chatID)
	database.Redis.Del(context.Background(), key)
	return c.Reply("✅ 已清除所有过滤规则")
}

func (s *ContentFilter) handleStatus(c telebot.Context) error {
	botID, chatID := s.getBotAndChatID(c)
	rules := s.loadRules(botID, chatID)

	// 加载配置
	var configJSON []byte
	config := map[string]interface{}{
		"admin_exempt":   true,
		"default_action": "delete",
	}
	err := database.Pool.QueryRow(context.Background(),
		`SELECT config FROM skill_instances
		 WHERE bot_id = $1 AND chat_id = $2 AND skill_id = 'content-filter'`,
		botID, chatID).Scan(&configJSON)
	if err == nil && configJSON != nil {
		_ = json.Unmarshal(configJSON, &config)
	}

	actionLabel := map[string]string{"delete": "仅删除", "warn": "删除+警告", "kick": "踢出", "ban": "封禁"}
	defaultAction := "仅删除"
	if da, ok := config["default_action"].(string); ok {
		if label, exists := actionLabel[da]; exists {
			defaultAction = label
		}
	}

	blackCount := 0
	whiteCount := 0
	for _, r := range rules {
		if r.IsWhite {
			whiteCount++
		} else {
			blackCount++
		}
	}

	adminExempt, _ := config["admin_exempt"].(bool)

	status := fmt.Sprintf(
		"🔍 **内容过滤状态**\n\n"+
			"⚫ 黑名单规则: %d\n"+
			"⚪ 白名单规则: %d\n"+
			"默认动作: %s\n"+
			"管理员豁免: %s\n\n"+
			"使用 /cf_list 查看详细规则",
		blackCount, whiteCount, defaultAction, boolToOnOff(adminExempt),
	)

	return c.Reply(status, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

// ============ 配置辅助 ============

func (s *ContentFilter) getBotAndChatID(c telebot.Context) (string, int64) {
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
