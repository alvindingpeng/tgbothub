package skills

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/telegrambothub/backend/internal/database"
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
		if s.checkRepeat(ctx.Redis, ctx.BotID, msg, threshold) {
			deleteAndWarn(ctx, msg)
			ctx.Logger("deleted", "anti-spam", "重复消息已删除")
			return nil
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

// deleteAndWarn 删除消息并发送警告（5秒后自动删除警告）
func deleteAndWarn(ctx SkillContext, msg *telebot.Message) {
	if ctx.Bot == nil {
		return
	}

	_ = ctx.Bot.Delete(msg)

	warning := getWarningText(ctx.Config)
	warnMsg, err := ctx.Bot.Send(msg.Chat, warning)
	if err != nil {
		return
	}

	go func() {
		time.Sleep(5 * time.Second)
		_ = ctx.Bot.Delete(warnMsg)
	}()
}

// ============ 重复消息检测 ============

// checkRepeat 使用 Redis Sorted Set 检测重复消息
// key 格式: antispam:{botID}:{chatID}:{userID}, score = unix timestamp, member = 消息内容
func (s *AntiSpam) checkRepeat(rdb *redis.Client, botID string, msg *telebot.Message, threshold int) bool {
	key := fmt.Sprintf("antispam:%s:%d:%d", botID, msg.Chat.ID, msg.Sender.ID)
	now := float64(time.Now().Unix())
	cctx := context.Background()

	// 添加当前消息
	rdb.ZAdd(cctx, key, redis.Z{Score: now, Member: msg.Text})

	// 查询最近 60 秒内相同内容的数量
	opt := &redis.ZRangeBy{
		Min: fmt.Sprintf("%d", int(now)-60),
		Max: fmt.Sprintf("%d", int(now)),
	}
	results, err := rdb.ZRangeByScoreWithScores(cctx, key, opt).Result()
	if err != nil {
		return false
	}

	// 设置 key 过期时间
	rdb.Expire(cctx, key, 60*time.Second)

	// 统计相同内容出现次数
	contentCount := 0
	for _, z := range results {
		if fmt.Sprintf("%v", z.Member) == msg.Text {
			contentCount++
		}
	}

	return contentCount >= threshold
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
	if err != nil || n < 1 || n > 20 {
		return c.Reply("阈值范围为 1-20，请输入有效数字。")
	}

	if err := s.updateConfig(c, "repeat_threshold", n); err != nil {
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
	if err := s.updateConfig(c, "warning_text", text); err != nil {
		return c.Reply("更新失败，请稍后重试。")
	}

	return c.Reply(fmt.Sprintf("✅ 警告文本已设为: %s", text))
}

func (s *AntiSpam) handleStatus(c telebot.Context) error {
	config := s.loadConfigFromDB(c)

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
	if err := s.updateConfig(c, key, value); err != nil {
		return c.Reply("更新失败，请稍后重试。")
	}

	return c.Reply(fmt.Sprintf("✅ %s已%s", label, boolToOnOff(value)))
}

// updateConfig 更新 skill_instances 的 config 字段
func (s *AntiSpam) updateConfig(c telebot.Context, key string, value interface{}) error {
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
		 WHERE bot_id = $2 AND chat_id = $3 AND skill_id = 'anti-spam'`,
		configJSON, botID, chatID)
	return err
}

// loadConfigFromDB 从数据库加载配置
func (s *AntiSpam) loadConfigFromDB(c telebot.Context) map[string]interface{} {
	botID, chatID := s.getBotAndChatID(c)

	config := defaultAntiSpamConfig()

	if botID == "" {
		return config
	}

	var configJSON []byte
	err := database.Pool.QueryRow(context.Background(),
		`SELECT config FROM skill_instances
		 WHERE bot_id = $1 AND chat_id = $2 AND skill_id = 'anti-spam'`,
		botID, chatID).Scan(&configJSON)
	if err == nil && configJSON != nil {
		_ = json.Unmarshal(configJSON, &config)
	}

	return config
}

// getBotAndChatID 从 telebot.Context 获取数据库中的 botID 和 chatID
func (s *AntiSpam) getBotAndChatID(c telebot.Context) (string, int64) {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return "", 0
	}

	// 通过 bot username 查找数据库 botID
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

// ============ 通用辅助 ============

// defaultAntiSpamConfig 返回默认配置
func defaultAntiSpamConfig() map[string]interface{} {
	return map[string]interface{}{
		"block_repeats":    false,
		"repeat_threshold": 3,
		"warning_text":     "⚠️ 请勿发送违规链接/内容！",
	}
}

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
