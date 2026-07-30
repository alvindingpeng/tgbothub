package skills

// CustomCommands 自定义命令技能
// 功能: 管理员创建自定义斜杠命令，触发预设回复
// 类别: content
// 命令: cmd_add (admin), cmd_remove (admin), cmd_list (user)
//
// 注意: 自定义命令的拦截在 HandleMessage 中实现。因为 telebot 的命令处理器
// 在 bot.Start() 后无法动态注册，所以 HandleMessage 会检查每条以 / 开头的
// 消息，匹配自定义命令名后发送预设回复。系统已注册的命令和保留命令会被跳过，
// 以避免冲突。

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/telegrambothub/backend/internal/database"
	telebot "gopkg.in/telebot.v3"
)

// CustomCommand 自定义命令定义
type CustomCommand struct {
	Name      string `json:"name"`
	Response  string `json:"response"`
	CreatedBy string `json:"created_by"`
}

// CustomCommands 自定义命令技能
type CustomCommands struct{}

func (s *CustomCommands) Manifest() SkillManifest {
	return SkillManifest{
		ID:          "custom-commands",
		Name:        "自定义命令",
		Description: "创建自定义斜杠命令 · 触发预设回复 · 无需代码",
		Category:    "content",
		Icon:        "terminal",
		Tier:        "free",
		Version:     "1.0.0",
		ConfigSchema: []ConfigField{
			{Key: "max_commands", Label: "最大命令数", Type: "number", Default: 20,
				Min: intPtr(1), Max: intPtr(50), Hint: "每个群组最多可创建的自定义命令数量"},
			{Key: "commands", Label: "命令列表", Type: "array", Default: []interface{}{},
				Hint: "自定义命令列表（由系统自动管理）"},
		},
	}
}

func (s *CustomCommands) Priority() int { return 5 }

func (s *CustomCommands) Commands() []SkillCommand {
	return []SkillCommand{
		{Name: "cmd_add", Description: "添加自定义命令: /cmd_add <名称> <回复内容>", AdminOnly: true, TextContent: true, Handler: s.handleAdd,
			Usage:    "/cmd_add <名称> <回复内容>",
			Examples: []string{"/cmd_add 公告 欢迎来到本群"}},
		{Name: "cmd_remove", Description: "删除自定义命令: /cmd_remove <名称>", AdminOnly: true, Handler: s.handleRemove,
			Usage:    "/cmd_remove <名称>",
			Examples: []string{"/cmd_remove 公告"}},
		{Name: "cmd_list", Description: "查看所有自定义命令", AdminOnly: false, Handler: s.handleList,
			Usage:    "/cmd_list",
			Examples: []string{"/cmd_list"}},
	}
}

// ============ 消息处理（核心: 拦截自定义命令） ============

func (s *CustomCommands) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	if msg == nil || msg.Text == "" || ctx.Bot == nil {
		return nil
	}

	// 只处理以 / 开头的消息
	if !strings.HasPrefix(msg.Text, "/") {
		return nil
	}

	// 提取命令名（去掉 / 前缀，取空格前或整段）
	cmdName := msg.Text[1:]
	if idx := strings.IndexAny(cmdName, " \n"); idx > 0 {
		cmdName = cmdName[:idx]
	}
	// 去掉 @botusername 后缀
	if atIdx := strings.Index(cmdName, "@"); atIdx > 0 {
		cmdName = cmdName[:atIdx]
	}
	if cmdName == "" {
		return nil
	}

	// 跳过系统保留命令
	if reservedCommands[cmdName] {
		return nil
	}

	// 跳过已注册的系统命令前缀（如 antispam_, poll_, sched_ 等）
	// 检查是否有下划线，如果有，检查前缀是否为已知技能命令前缀
	// 这里通过检查 reservedCommands 和 cmd_add/cmd_remove/cmd_list 自身来避免循环
	if cmdName == "cmd_add" || cmdName == "cmd_remove" || cmdName == "cmd_list" {
		return nil
	}

	// 加载自定义命令列表
	commands := s.loadCommands(ctx)
	if len(commands) == 0 {
		return nil
	}

	// 匹配自定义命令
	for _, cmd := range commands {
		if cmd.Name == cmdName {
			// 发送预设回复（富文本模式开启时按结构化富媒体发送，否则纯文本）
			if CommandRichTextEnabled(ctx.DB, "custom-commands", "cmd_add") {
				_ = SendRichMedia(ctx, msg.Chat, cmd.Response, nil)
			} else {
				_, _ = ctx.Bot.Send(msg.Chat, cmd.Response)
			}

			if ctx.Logger != nil {
				ctx.Logger("triggered", "custom-commands", fmt.Sprintf("自定义命令 /%s 被触发", cmdName))
			}
			break
		}
	}

	return nil
}

func (s *CustomCommands) HandleCallback(ctx SkillContext, cb *telebot.Callback) error {
	return nil
}

func (s *CustomCommands) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *CustomCommands) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

// ============ 命令处理器 ============

func (s *CustomCommands) handleAdd(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}
	if !isAdmin(c) {
		return c.Reply("⚠️ 仅管理员可使用此命令")
	}

	// 解析: /cmd_add <name> <response>
	text := strings.TrimSpace(strings.TrimPrefix(msg.Text, "/cmd_add"))
	// 去掉可能的 @botusername
	if atIdx := strings.Index(text, "@"); atIdx == 0 {
		text = strings.TrimSpace(text[1:])
		if atIdx2 := strings.Index(text, " "); atIdx2 > 0 {
			text = text[atIdx2+1:]
		}
	}

	parts := strings.SplitN(text, " ", 2)
	if len(parts) < 2 || parts[0] == "" || strings.TrimSpace(parts[1]) == "" {
		return c.Reply("用法: `/cmd_add <名称> <回复内容>`\n\n示例:\n`/cmd_add rules 请遵守群规！`\n`/cmd_add github https://github.com/myorg`",
			&telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	name := strings.ToLower(strings.TrimSpace(parts[0]))
	response := strings.TrimSpace(parts[1])

	// 验证命令名
	if strings.Contains(name, " ") || strings.Contains(name, "/") || strings.Contains(name, "\n") {
		return c.Reply("⚠️ 命令名不能包含空格、斜杠或换行符")
	}
	if len(name) > 64 {
		return c.Reply("⚠️ 命令名长度不能超过 64 字符")
	}

	// 检查是否与保留命令冲突
	if reservedCommands[name] {
		return c.Reply(fmt.Sprintf("⚠️ 命令 /%s 与系统保留命令冲突", name))
	}

	// 检查是否与系统技能命令冲突
	if s.isSystemCommand(c, name) {
		return c.Reply(fmt.Sprintf("⚠️ 命令 /%s 与已注册的系统命令冲突", name))
	}

	// 加载现有命令
	skillCtx := getSkillCtx(c)
	commands := s.loadCommands(skillCtx)

	// 检查是否已存在
	for i, cmd := range commands {
		if cmd.Name == name {
			// 更新已有命令
			commands[i].Response = response
			commands[i].CreatedBy = GetUserDisplayName(msg.Sender)
			if err := s.saveCommands(skillCtx, commands); err != nil {
				return c.Reply("⚠️ 保存失败: " + err.Error())
			}
			return c.Reply(fmt.Sprintf("✅ 自定义命令 `/%s` 已更新", name),
				&telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
		}
	}

	// 检查数量限制
	maxCommands := getIntConfig(skillCtx.Config, "max_commands", 20)
	if len(commands) >= maxCommands {
		return c.Reply(fmt.Sprintf("⚠️ 已达到最大命令数 (%d)", maxCommands))
	}

	// 添加新命令
	commands = append(commands, CustomCommand{
		Name:      name,
		Response:  response,
		CreatedBy: GetUserDisplayName(msg.Sender),
	})

	if err := s.saveCommands(skillCtx, commands); err != nil {
		return c.Reply("⚠️ 保存失败: " + err.Error())
	}

	reply := fmt.Sprintf(
		"✅ *自定义命令已添加*\n\n"+
			"📌 命令: `/%s`\n"+
			"💬 回复: %s\n"+
			"👤 创建者: %s\n"+
			"📊 当前命令数: %d/%d",
		name,
		escapeMarkdown(response),
		escapeMarkdown(GetUserDisplayName(msg.Sender)),
		len(commands),
		maxCommands,
	)

	return c.Reply(reply, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *CustomCommands) handleRemove(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}
	if !isAdmin(c) {
		return c.Reply("⚠️ 仅管理员可使用此命令")
	}

	args := strings.Fields(msg.Text)
	if len(args) < 2 {
		return c.Reply("用法: `/cmd_remove <名称>`\n使用 `/cmd_list` 查看所有命令",
			&telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	name := strings.ToLower(args[1])

	skillCtx := getSkillCtx(c)
	commands := s.loadCommands(skillCtx)

	found := false
	var kept []CustomCommand
	for _, cmd := range commands {
		if cmd.Name == name {
			found = true
			continue
		}
		kept = append(kept, cmd)
	}

	if !found {
		return c.Reply(fmt.Sprintf("⚠️ 未找到命令 `/%s`", name),
			&telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	if err := s.saveCommands(skillCtx, kept); err != nil {
		return c.Reply("⚠️ 删除失败: " + err.Error())
	}

	return c.Reply(fmt.Sprintf("✅ 自定义命令 `/%s` 已删除", name),
		&telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *CustomCommands) handleList(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)
	commands := s.loadCommands(skillCtx)

	if len(commands) == 0 {
		return c.Reply("📭 暂无自定义命令\n使用 `/cmd_add <名称> <回复>` 添加",
			&telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("📋 *自定义命令列表 (%d)*\n\n", len(commands)))

	for i, cmd := range commands {
		// 截断过长的回复内容用于预览
		preview := cmd.Response
		if len(preview) > 80 {
			preview = preview[:80] + "..."
		}
		sb.WriteString(fmt.Sprintf(
			"%d. `/%s`\n   💬 %s\n   👤 %s\n\n",
			i+1,
			escapeMarkdown(cmd.Name),
			escapeMarkdown(preview),
			escapeMarkdown(cmd.CreatedBy),
		))
	}

	sb.WriteString("删除: `/cmd_remove <名称>`")

	return c.Reply(sb.String(), &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

// ============ 配置读写 ============

// loadCommands 从 skill config 中加载自定义命令列表
func (s *CustomCommands) loadCommands(ctx SkillContext) []CustomCommand {
	if ctx.Config == nil {
		return nil
	}

	raw, ok := ctx.Config["commands"]
	if !ok || raw == nil {
		return nil
	}

	// config 从 JSON 反序列化后，数组类型为 []interface{}
	switch v := raw.(type) {
	case []CustomCommand:
		return v
	case []interface{}:
		var commands []CustomCommand
		for _, item := range v {
			if m, ok := item.(map[string]interface{}); ok {
				cmd := CustomCommand{}
				if name, ok := m["name"].(string); ok {
					cmd.Name = name
				}
				if resp, ok := m["response"].(string); ok {
					cmd.Response = resp
				}
				if by, ok := m["created_by"].(string); ok {
					cmd.CreatedBy = by
				}
				if cmd.Name != "" {
					commands = append(commands, cmd)
				}
			}
		}
		return commands
	}
	return nil
}

// saveCommands 将自定义命令列表保存到 skill config
func (s *CustomCommands) saveCommands(ctx SkillContext, commands []CustomCommand) error {
	botID, chatID := ctx.BotID, ctx.ChatID
	if botID == "" {
		return fmt.Errorf("无法获取 botID")
	}

	// 读取当前完整配置
	config := s.loadConfigFromDB(botID, chatID)

	// 更新 commands 字段
	// 转换为 []interface{} 以保持与 JSON 反序列化一致
	cmdList := make([]interface{}, len(commands))
	for i, cmd := range commands {
		cmdList[i] = map[string]interface{}{
			"name":       cmd.Name,
			"response":   cmd.Response,
			"created_by": cmd.CreatedBy,
		}
	}
	config["commands"] = cmdList

	configJSON, err := json.Marshal(config)
	if err != nil {
		return err
	}

	_, err = database.Pool.Exec(context.Background(),
		`INSERT INTO skill_instances (bot_id, chat_id, skill_id, config, enabled)
		 VALUES ($1, $2, 'custom-commands', $3, true)
		 ON CONFLICT (bot_id, chat_id, skill_id)
		 DO UPDATE SET config = $3, updated_at = NOW()`,
		botID, chatID, configJSON)
	return err
}

// loadConfigFromDB 从数据库加载完整配置
func (s *CustomCommands) loadConfigFromDB(botID string, chatID int64) map[string]interface{} {
	config := map[string]interface{}{
		"max_commands": 20,
		"commands":     []interface{}{},
	}

	var configJSON []byte
	err := database.Pool.QueryRow(context.Background(),
		`SELECT config FROM skill_instances
		 WHERE bot_id = $1 AND chat_id = $2 AND skill_id = 'custom-commands'`,
		botID, chatID).Scan(&configJSON)
	if err == nil && configJSON != nil {
		_ = json.Unmarshal(configJSON, &config)
	}

	return config
}

// isSystemCommand 检查命令名是否与已注册的系统命令冲突
func (s *CustomCommands) isSystemCommand(c telebot.Context, name string) bool {
	// 检查已知技能命令前缀
	// 如果命令名包含下划线，检查前缀是否为已知技能前缀
	knownPrefixes := []string{
		"antispam_", "poll_", "sched_", "rules_", "cmd_",
		"warn_", "alert_", "captcha_", "autoreply_", "stats_",
		"reminder_", "filter_", "typelock_",
	}
	for _, prefix := range knownPrefixes {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}

	// 检查是否为已知精确命令名
	knownCommands := []string{
		"rules", "menu",
	}
	for _, cmd := range knownCommands {
		if name == cmd {
			return true
		}
	}

	return false
}
