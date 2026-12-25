package skills

import (
	"context"
	"crypto/sha256"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	telebot "gopkg.in/telebot.v3"
)

// AntiSpam 反垃圾技能
type AntiSpam struct{}

// URL 检测正则
var urlRegex = regexp.MustCompile(`https?://[^\s]+|www\.[^\s]+|t\.me/[^\s]+`)

func (s *AntiSpam) Manifest() SkillManifest {
	return SkillManifest{
		ID:          "anti-spam",
		Name:        "反垃圾",
		Description: "重复消息检测 · 智能频率限制 · 自动删消息+警告",
		Category:    "moderation",
		Icon:        "shield",
		Tier:        "free",
		Version:     "1.0.0",
		ConfigSchema: []ConfigField{
			{Key: "block_repeats", Label: "拦截重复消息", Type: "toggle", Default: false, Hint: "检测并删除短时间内重复发送的相同内容"},
			{Key: "repeat_threshold", Label: "重复消息阈值", Type: "number", Default: 3, Min: intPtr(2), Max: intPtr(10), Hint: "同一消息重复多少次后触发拦截"},
			{Key: "repeat_window", Label: "重复检测窗口(秒)", Type: "number", Default: 60, Min: intPtr(10), Max: intPtr(300), Hint: "检测重复消息的时间窗口"},
			{Key: "_url_note", Label: "链接拦截", Type: "text", Default: "已迁移到「内容过滤」技能", Hint: "URL拦截功能已移至内容过滤技能"},
			{Key: "warning_text", Label: "警告文案", Type: "text", Default: "⚠️ 请勿发送违规链接/内容！", Placeholder: "发送给违规用户的警告消息"},
		},
	}
}

func (s *AntiSpam) Priority() int { return 2 }

func (s *AntiSpam) Commands() []SkillCommand {
	return []SkillCommand{
		{
			Name:        "antispam_blockrepeats",
			Description: "开关重复消息检测 on/off",
			AdminOnly:   true,
			Handler:     s.handleBlockRepeats,

			Usage:    "/antispam_blockrepeats <on|off>",
			Examples: []string{"/antispam_blockrepeats on"}},
		{
			Name:        "antispam_repeat_threshold",
			Description: "重复消息阈值（默认3）",
			AdminOnly:   true,
			Handler:     s.handleRepeatThreshold,

			Usage:    "/antispam_repeat_threshold <次数>",
			Examples: []string{"/antispam_repeat_threshold 5"}},
		{
			Name:        "antispam_warning",
			Description: "自定义警告文本",
			AdminOnly:   true,
			Handler:     s.handleWarning,

			Usage:    "/antispam_warning <警告文本>",
			Examples: []string{"/antispam_warning 请勿刷屏"}},
		{
			Name:        "antispam_status",
			Description: "查看当前配置",
			AdminOnly:   false,
			Handler:     s.handleStatus,

			Usage:    "/antispam_status",
			Examples: []string{"/antispam_status"}},
	}
}

func (s *AntiSpam) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	if msg.Text == "" || msg.Chat == nil || msg.Sender == nil {
		return nil
	}

	// 管理员豁免
	if ctx.Bot != nil && IsAdmin(ctx.Bot, msg.Chat, msg.Sender) {
		return nil
	}

	blockRepeats, _ := ctx.Config["block_repeats"].(bool)

	// 检测重复消息
	if blockRepeats && ctx.Redis != nil {
		threshold := getRepeatThreshold(ctx.Config)
		if s.checkRepeat(ctx.Redis, ctx.BotID, msg, threshold, getIntConfig(ctx.Config, "repeat_window", 60)) {
			if err := ctx.Bot.Delete(msg); err != nil {
				return err
			}
			ctx.Logger("deleted", "anti-spam", "重复消息已删除")
			warning, err := ctx.Bot.Send(msg.Chat, getWarningText(ctx.Config))
			if err != nil {
				return err
			}
			time.AfterFunc(5*time.Second, func() { _ = ctx.Bot.Delete(warning) })
			return ErrBlocked
		}
	}

	return nil
}

func (s *AntiSpam) HandleCallback(ctx SkillContext, cb *telebot.Callback) error {
	return nil
}

func (s *AntiSpam) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *AntiSpam) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

// ============ 消息处理 ============

// ============ 重复消息检测 ============

// Keep one entry per message, without retaining message text in Redis.
var countRepeat = redis.NewScript(`redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', ARGV[1]-ARGV[2])
if redis.call('ZADD', KEYS[1], 'NX', ARGV[1], ARGV[3]) == 0 then return 0 end
redis.call('EXPIRE', KEYS[1], ARGV[2])
return redis.call('ZCARD', KEYS[1])`)

func (s *AntiSpam) checkRepeat(rdb *redis.Client, botID string, msg *telebot.Message, threshold, window int) bool {
	key := fmt.Sprintf("antispam:%s:%d:%d:%x", botID, msg.Chat.ID, msg.Sender.ID, sha256.Sum256([]byte(msg.Text)))
	count, err := countRepeat.Run(context.Background(), rdb, []string{key}, time.Now().Unix(), window, msg.ID).Int()
	return err == nil && count >= threshold
}

// ============ 命令处理器 ============

func (s *AntiSpam) handleBlockRepeats(c telebot.Context) error {
	return s.toggleConfig(c, "block_repeats", "重复消息检测")
}

func (s *AntiSpam) handleRepeatThreshold(c telebot.Context) error {
	args := strings.Fields(c.Message().Text)
	if len(args) < 2 {
		return c.Reply("用法: /antispam_repeat_threshold <n>")
	}

	n, err := strconv.Atoi(args[1])
	if err != nil || n < 2 || n > 10 {
		return c.Reply("阈值范围为 2-10，请输入有效数字。")
	}

	if err := saveCommandConfig(getSkillCtx(c), s, map[string]any{"repeat_threshold": n}); err != nil {
		return c.Reply("更新失败，请稍后重试。")
	}

	return c.Reply(fmt.Sprintf("✅ 重复消息阈值已设为 %d", n))
}

func (s *AntiSpam) handleWarning(c telebot.Context) error {
	args := strings.Fields(c.Message().Text)
	if len(args) < 2 {
		return c.Reply("用法: /antispam_warning <text>")
	}

	text := strings.Join(args[1:], " ")
	if err := saveCommandConfig(getSkillCtx(c), s, map[string]any{"warning_text": text}); err != nil {
		return c.Reply("更新失败，请稍后重试。")
	}

	return c.Reply(fmt.Sprintf("✅ 警告文本已设为: %s", text))
}

func (s *AntiSpam) handleStatus(c telebot.Context) error {
	config := getSkillCtx(c).Config

	blockRepeats, _ := config["block_repeats"].(bool)
	threshold := getRepeatThreshold(config)
	warning := getWarningText(config)

	status := fmt.Sprintf(
		"🛡️ 反垃圾配置状态:\n"+
			"• 重复检测: %s\n"+
			"• 重复阈值: %d\n"+
			"• 警告文本: %s",
		boolToOnOff(blockRepeats),
		threshold,
		warning,
	)

	return c.Reply(status)
}

// ============ 配置辅助 ============

// toggleConfig 切换开关配置
func (s *AntiSpam) toggleConfig(c telebot.Context, key string, label string) error {
	args := strings.Fields(c.Message().Text)
	if len(args) < 2 || (args[1] != "on" && args[1] != "off") {
		return c.Reply(fmt.Sprintf("用法: /antispam_%s on/off", key))
	}

	value := args[1] == "on"
	if err := saveCommandConfig(getSkillCtx(c), s, map[string]any{key: value}); err != nil {
		return c.Reply("更新失败，请稍后重试。")
	}

	return c.Reply(fmt.Sprintf("✅ %s已%s", label, boolToOnOff(value)))
}

// ============ 通用辅助 ============

// getWarningText 从配置中获取警告文本
func getWarningText(config map[string]interface{}) string {
	if w, ok := config["warning_text"].(string); ok && w != "" {
		return w
	}
	return "⚠️ 请勿发送违规链接/内容！"
}

// getRepeatThreshold 从配置中获取重复阈值
func getRepeatThreshold(config map[string]interface{}) int {
	if t, ok := config["repeat_threshold"].(float64); ok && t > 0 {
		return int(t)
	}
	if t, ok := config["repeat_threshold"].(int); ok && t > 0 {
		return t
	}
	return 3
}

func boolToOnOff(v bool) string {
	if v {
		return "开启"
	}
	return "关闭"
}
