package skills

// Tags 标签管理技能
// 功能: 创建自定义标签（如"开发者"、"VIP"），@标签提及所有成员
// 类别: member
// 命令: tag_create (admin), tag_delete (admin), tag_add (admin), tag_remove (admin), tag_list (user), tag_mention (user)

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/redis/go-redis/v9"
	telebot "gopkg.in/telebot.v3"
)

// Tags 标签管理技能
type Tags struct{}

// tagMember 标签成员
type tagMember struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	FirstName string `json:"first_name"`
}

// tagData 标签数据
type tagData struct {
	Members []tagMember `json:"members"`
}

func (s *Tags) Manifest() SkillManifest {
	return SkillManifest{
		ID:          "tags",
		Name:        "标签管理",
		Description: "创建自定义标签 · 批量 @提及成员 · 群组角色分组",
		Category:    "member",
		Icon:        "users",
		Tier:        "free",
		Version:     "1.0.0",
		ConfigSchema: []ConfigField{
			{Key: "max_tags", Label: "最大标签数", Type: "number", Default: 10, Min: intPtr(1), Max: intPtr(30), Hint: "每个群组可创建的标签上限"},
			{Key: "max_members", Label: "标签成员上限", Type: "number", Default: 100, Min: intPtr(1), Max: intPtr(500), Hint: "每个标签的成员数量上限"},
		},
	}
}

func (s *Tags) Priority() int { return 3 }

func (s *Tags) Commands() []SkillCommand {
	return []SkillCommand{
		{
			Name:        "tag_create",
			Description: "创建标签 /tag_create <名称>",
			AdminOnly:   true,
			Handler:     s.handleTagCreate,

			Usage:    "/tag_create <名称>",
			Examples: []string{"/tag_create 管理员"}},
		{
			Name:        "tag_delete",
			Description: "删除标签 /tag_delete <名称>",
			AdminOnly:   true,
			Handler:     s.handleTagDelete,

			Usage:    "/tag_delete <名称>",
			Examples: []string{"/tag_delete 管理员"}},
		{
			Name:        "tag_add",
			Description: "添加成员到标签（回复目标消息）/tag_add <名称>",
			AdminOnly:   true,
			Handler:     s.handleTagAdd,

			Usage:    "/tag_add <名称>",
			Examples: []string{"/tag_add 管理员"}},
		{
			Name:        "tag_remove",
			Description: "从标签移除成员（回复目标消息）/tag_remove <名称>",
			AdminOnly:   true,
			Handler:     s.handleTagRemove,

			Usage:    "/tag_remove <名称>",
			Examples: []string{"/tag_remove 管理员"}},
		{
			Name:        "tag_list",
			Description: "查看所有标签 /tag_list",
			AdminOnly:   false,
			Handler:     s.handleTagList,

			Usage:    "/tag_list",
			Examples: []string{"/tag_list"}},
		{
			Name:        "tag_mention",
			Description: "提及标签所有成员 /tag_mention <名称> [消息]",
			AdminOnly:   false,
			Handler:     s.handleTagMention,

			Usage:    "/tag_mention <名称> [消息]",
			Examples: []string{"/tag_mention 管理员 开会了", "/tag_mention 管理员"}},
	}
}

func (s *Tags) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *Tags) HandleCallback(ctx SkillContext, cb *telebot.Callback) error {
	return nil
}

func (s *Tags) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *Tags) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

// ============ 命令处理器 ============

func (s *Tags) handleTagCreate(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Redis == nil {
		return c.Reply("⚠️ 服务不可用，请稍后重试。")
	}

	args := strings.Fields(msg.Text)
	if len(args) < 2 {
		return c.Reply("用法: /tag_create <名称>")
	}

	tagName := args[1]
	key := fmt.Sprintf("tags:%s:%d", skillCtx.BotID, msg.Chat.ID)
	ctx := context.Background()

	// 检查标签是否已存在
	exists, _ := skillCtx.Redis.HExists(ctx, key, tagName).Result()
	if exists {
		return c.Reply(fmt.Sprintf("⚠️ 标签「%s」已存在。", tagName))
	}

	// 检查标签数量上限
	maxTags := getIntConfig(skillCtx.Config, "max_tags", 10)
	count, _ := skillCtx.Redis.HLen(ctx, key).Result()
	if int(count) >= maxTags {
		return c.Reply(fmt.Sprintf("⚠️ 已达到标签数量上限 (%d)。", maxTags))
	}

	// 创建空标签
	data, _ := json.Marshal(tagData{Members: []tagMember{}})
	skillCtx.Redis.HSet(ctx, key, tagName, string(data))

	return c.Reply(fmt.Sprintf("✅ 标签「%s」已创建。", tagName))
}

func (s *Tags) handleTagDelete(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Redis == nil {
		return c.Reply("⚠️ 服务不可用，请稍后重试。")
	}

	args := strings.Fields(msg.Text)
	if len(args) < 2 {
		return c.Reply("用法: /tag_delete <名称>")
	}

	tagName := args[1]
	key := fmt.Sprintf("tags:%s:%d", skillCtx.BotID, msg.Chat.ID)
	ctx := context.Background()

	deleted, _ := skillCtx.Redis.HDel(ctx, key, tagName).Result()
	if deleted == 0 {
		return c.Reply(fmt.Sprintf("⚠️ 标签「%s」不存在。", tagName))
	}

	return c.Reply(fmt.Sprintf("✅ 标签「%s」已删除。", tagName))
}

func (s *Tags) handleTagAdd(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	// 必须回复目标用户的消息
	if msg.ReplyTo == nil || msg.ReplyTo.Sender == nil {
		return c.Reply("请回复目标用户的消息来使用此命令。\n用法: 回复消息 → /tag_add <名称>")
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Redis == nil {
		return c.Reply("⚠️ 服务不可用，请稍后重试。")
	}

	args := strings.Fields(msg.Text)
	if len(args) < 2 {
		return c.Reply("用法: /tag_add <名称>（需回复目标消息）")
	}

	tagName := args[1]
	key := fmt.Sprintf("tags:%s:%d", skillCtx.BotID, msg.Chat.ID)

	// 读取现有标签
	td, err := s.loadTag(skillCtx.Redis, key, tagName)
	if err != nil {
		return c.Reply(fmt.Sprintf("⚠️ 标签「%s」不存在。", tagName))
	}

	target := msg.ReplyTo.Sender

	// 检查是否已在标签中
	for _, m := range td.Members {
		if m.ID == target.ID {
			return c.Reply(fmt.Sprintf("⚠️ %s 已在标签「%s」中。", GetUserDisplayName(target), tagName))
		}
	}

	// 检查成员数量上限
	maxMembers := getIntConfig(skillCtx.Config, "max_members", 100)
	if len(td.Members) >= maxMembers {
		return c.Reply(fmt.Sprintf("⚠️ 标签「%s」已达到成员上限 (%d)。", tagName, maxMembers))
	}

	// 添加成员
	td.Members = append(td.Members, tagMember{
		ID:        target.ID,
		Username:  target.Username,
		FirstName: target.FirstName,
	})

	if err := s.saveTag(skillCtx.Redis, key, tagName, td); err != nil {
		return c.Reply("⚠️ 添加失败，请稍后重试。")
	}

	return c.Reply(fmt.Sprintf("✅ 已将 %s 添加到标签「%s」（共 %d 人）。",
		GetUserDisplayName(target), tagName, len(td.Members)))
}

func (s *Tags) handleTagRemove(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	if msg.ReplyTo == nil || msg.ReplyTo.Sender == nil {
		return c.Reply("请回复目标用户的消息来使用此命令。\n用法: 回复消息 → /tag_remove <名称>")
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Redis == nil {
		return c.Reply("⚠️ 服务不可用，请稍后重试。")
	}

	args := strings.Fields(msg.Text)
	if len(args) < 2 {
		return c.Reply("用法: /tag_remove <名称>（需回复目标消息）")
	}

	tagName := args[1]
	key := fmt.Sprintf("tags:%s:%d", skillCtx.BotID, msg.Chat.ID)

	td, err := s.loadTag(skillCtx.Redis, key, tagName)
	if err != nil {
		return c.Reply(fmt.Sprintf("⚠️ 标签「%s」不存在。", tagName))
	}

	target := msg.ReplyTo.Sender
	found := false
	newMembers := make([]tagMember, 0, len(td.Members))
	for _, m := range td.Members {
		if m.ID == target.ID {
			found = true
			continue
		}
		newMembers = append(newMembers, m)
	}
	td.Members = newMembers

	if !found {
		return c.Reply(fmt.Sprintf("⚠️ %s 不在标签「%s」中。", GetUserDisplayName(target), tagName))
	}

	if err := s.saveTag(skillCtx.Redis, key, tagName, td); err != nil {
		return c.Reply("⚠️ 移除失败，请稍后重试。")
	}

	return c.Reply(fmt.Sprintf("✅ 已将 %s 从标签「%s」移除（剩余 %d 人）。",
		GetUserDisplayName(target), tagName, len(td.Members)))
}

func (s *Tags) handleTagList(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Redis == nil {
		return c.Reply("⚠️ 服务不可用，请稍后重试。")
	}

	key := fmt.Sprintf("tags:%s:%d", skillCtx.BotID, msg.Chat.ID)
	ctx := context.Background()

	all, err := skillCtx.Redis.HGetAll(ctx, key).Result()
	if err != nil || len(all) == 0 {
		return c.Reply("📋 当前没有标签。")
	}

	var sb strings.Builder
	sb.WriteString("📋 *标签列表*\n\n")
	for name, val := range all {
		var td tagData
		if json.Unmarshal([]byte(val), &td) != nil {
			continue
		}
		sb.WriteString(fmt.Sprintf("• %s — %d 人\n", name, len(td.Members)))
	}
	sb.WriteString("\n使用 /tag_mention <名称> 提及标签成员")

	return c.Reply(sb.String(), &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *Tags) handleTagMention(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Redis == nil {
		return c.Reply("⚠️ 服务不可用，请稍后重试。")
	}

	args := strings.Fields(msg.Text)
	if len(args) < 2 {
		return c.Reply("用法: /tag_mention <名称> [消息]")
	}

	tagName := args[1]
	customMsg := ""
	if len(args) > 2 {
		customMsg = strings.Join(args[2:], " ")
	}

	key := fmt.Sprintf("tags:%s:%d", skillCtx.BotID, msg.Chat.ID)

	td, err := s.loadTag(skillCtx.Redis, key, tagName)
	if err != nil {
		return c.Reply(fmt.Sprintf("⚠️ 标签「%s」不存在。", tagName))
	}

	if len(td.Members) == 0 {
		return c.Reply(fmt.Sprintf("⚠️ 标签「%s」没有成员。", tagName))
	}

	// 构建提及消息: tg://user?id= 链接 + 标签名
	var sb strings.Builder
	for _, m := range td.Members {
		displayName := GetUserDisplayName(&telebot.User{
			ID:        m.ID,
			Username:  m.Username,
			FirstName: m.FirstName,
		})
		sb.WriteString(fmt.Sprintf("<a href=\"tg://user?id=%d\">%s</a> ", m.ID, escapeHTML(displayName)))
	}
	sb.WriteString(fmt.Sprintf("[tag: %s]", tagName))

	if customMsg != "" {
		sb.WriteString("\n" + customMsg)
	}

	return c.Reply(sb.String(), &telebot.SendOptions{ParseMode: telebot.ModeHTML})
}

// ============ 内部辅助 ============

// loadTag 从 Redis 读取标签数据
func (s *Tags) loadTag(rdb *redis.Client, key, tagName string) (*tagData, error) {
	ctx := context.Background()
	val, err := rdb.HGet(ctx, key, tagName).Result()
	if err != nil {
		return nil, err
	}

	var td tagData
	if err := json.Unmarshal([]byte(val), &td); err != nil {
		return nil, err
	}
	return &td, nil
}

// saveTag 保存标签数据到 Redis
func (s *Tags) saveTag(rdb *redis.Client, key, tagName string, td *tagData) error {
	data, err := json.Marshal(td)
	if err != nil {
		return err
	}
	ctx := context.Background()
	return rdb.HSet(ctx, key, tagName, string(data)).Err()
}

// escapeHTML 转义 HTML 特殊字符
func escapeHTML(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}
