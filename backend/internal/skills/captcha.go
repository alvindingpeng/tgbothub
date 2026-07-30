package skills

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/telegrambothub/backend/internal/database"
	telebot "gopkg.in/telebot.v3"
)

// ============ CAPTCHA 技能 ============

// Captcha 入群验证技能
type Captcha struct{}

func (s *Captcha) Manifest() SkillManifest {
	return SkillManifest{
		ID:          "captcha",
		Name:        "入群验证",
		Description: "4种验证模式 · 按钮/算术/文字 · 超时自动踢出",
		Category:    "moderation",
		Icon:        "shield-check",
		Tier:        "free",
		Version:     "1.0.0",
		ConfigSchema: []ConfigField{
			{Key: "mode", Label: "验证模式", Type: "select", Default: "button",
				Options: []ConfigOption{
					{Label: "按钮验证", Value: "button"},
					{Label: "算术验证", Value: "math"},
					{Label: "文字验证", Value: "text"},
				},
				Hint: "button=点击按钮即可, math=回答算术题, text=输入验证码"},
			{Key: "timeout", Label: "验证超时(秒)", Type: "number", Default: 120, Min: intPtr(30), Max: intPtr(600), Hint: "超时未验证自动踢出"},
			{Key: "max_retries", Label: "最大重试次数", Type: "number", Default: 3, Min: intPtr(1), Max: intPtr(10), Hint: "验证失败后允许重试的次数"},
			{Key: "welcome_after", Label: "验证后发送欢迎语", Type: "toggle", Default: true, Hint: "通过验证后自动发送欢迎消息"},
		},
	}
}

func (s *Captcha) Priority() int { return 1 }

func (s *Captcha) Commands() []SkillCommand {
	return []SkillCommand{
		{
			Name:        "captcha_mode",
			Description: "设置验证类型 button/math/text（默认button）",
			AdminOnly:   true,
			Handler:     s.handleCaptchaMode,

			Usage:    "/captcha_mode <button|math|text>",
			Examples: []string{"/captcha_mode button"}},
		{
			Name:        "captcha_timeout",
			Description: "超时时间秒（默认300）",
			AdminOnly:   true,
			Handler:     s.handleCaptchaTimeout,

			Usage:    "/captcha_timeout <秒数(10-3600)>",
			Examples: []string{"/captcha_timeout 300"}},
		{
			Name:        "captcha_fail_action",
			Description: "超时/失败后动作 kick/ban（默认kick）",
			AdminOnly:   true,
			Handler:     s.handleCaptchaFailAction,

			Usage:    "/captcha_fail_action <kick|ban>",
			Examples: []string{"/captcha_fail_action kick"}},
		{
			Name:        "captcha_retries",
			Description: "最大重试次数（默认2）",
			AdminOnly:   true,
			Handler:     s.handleCaptchaRetries,

			Usage:    "/captcha_retries <次数(0-10)>",
			Examples: []string{"/captcha_retries 3"}},
		{
			Name:        "captcha_welcome",
			Description: "验证通过后是否发欢迎消息 on/off",
			AdminOnly:   true,
			Handler:     s.handleCaptchaWelcome,

			Usage:    "/captcha_welcome <on|off>",
			Examples: []string{"/captcha_welcome on"}},
		{
			Name:        "captcha_status",
			Description: "查看当前配置",
			AdminOnly:   false,
			Handler:     s.handleCaptchaStatus,

			Usage:    "/captcha_status",
			Examples: []string{"/captcha_status"}},
	}
}

// ============ 默认配置 ============

func defaultCaptchaConfig() map[string]interface{} {
	return map[string]interface{}{
		"mode":               "button",
		"timeout_seconds":    300,
		"fail_action":        "kick",
		"max_retries":        2,
		"welcome_after_pass": true,
	}
}

// ============ Redis 会话类型 ============

type captchaSession struct {
	Mode                string `json:"mode"`
	Answer              string `json:"answer"`
	Attempts            int    `json:"attempts"`
	MessageID           int    `json:"message_id"`
	TimerKey            string `json:"timer_key"`
	WelcomeSkillEnabled bool   `json:"welcome_skill_enabled"`
}

func captchaKey(botID string, chatID int64, userID int64) string {
	return fmt.Sprintf("captcha:%s:%d:%d", botID, chatID, userID)
}

// ============ 事件处理 ============

// HandleMessage 检查未验证用户的消息，删除并提示
func (s *Captcha) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	if msg.Sender == nil || msg.Chat == nil {
		return nil
	}

	if ctx.Redis == nil {
		return nil
	}

	key := captchaKey(ctx.BotID, ctx.ChatID, msg.Sender.ID)
	exists, err := ctx.Redis.Exists(context.Background(), key).Result()
	if err != nil || exists == 0 {
		return nil
	}

	// 用户尚未通过验证，删除消息
	_ = ctx.Bot.Delete(msg)

	// 读取会话判断验证模式
	sessionData, err := ctx.Redis.Get(context.Background(), key).Bytes()
	if err != nil {
		return nil
	}

	var session captchaSession
	if err := json.Unmarshal(sessionData, &session); err != nil {
		return nil
	}

	// text模式：检查是否输入了正确答案
	if session.Mode == "text" && msg.Text != "" {
		if msg.Text == session.Answer {
			return s.passCaptcha(ctx, msg.Chat, msg.Sender, key, session)
		}
		// 错误答案，扣除尝试次数
		session.Attempts--
		if session.Attempts <= 0 {
			return s.failCaptcha(ctx, msg.Chat, msg.Sender, key, session)
		}
		s.saveSession(ctx.Redis, key, session, s.getTimeout(ctx.Config))
		remainingMsg, _ := ctx.Bot.Send(msg.Chat,
			fmt.Sprintf("❌ 验证码错误！你还有 %d 次机会，请重新输入验证码。", session.Attempts))
		go func() {
			time.Sleep(5 * time.Second)
			_ = ctx.Bot.Delete(remainingMsg)
		}()
		return nil
	}

	// button/math 模式：提示点击按钮
	hintMsg, _ := ctx.Bot.Send(msg.Chat,
		fmt.Sprintf("请先完成验证再发言，点击上方验证按钮。"))
	go func() {
		time.Sleep(5 * time.Second)
		_ = ctx.Bot.Delete(hintMsg)
	}()

	return nil
}

// HandleCallback 处理验证按钮回调
func (s *Captcha) HandleCallback(ctx SkillContext, cb *telebot.Callback) error {
	if cb.Sender == nil || cb.Message == nil || cb.Message.Chat == nil {
		return nil
	}

	if ctx.Redis == nil {
		return nil
	}

	userID := cb.Sender.ID
	chat := cb.Message.Chat
	key := captchaKey(ctx.BotID, ctx.ChatID, userID)

	exists, err := ctx.Redis.Exists(context.Background(), key).Result()
	if err != nil || exists == 0 {
		return ctx.Bot.Respond(cb, &telebot.CallbackResponse{
			Text: "验证会话已过期，请联系管理员。",
		})
	}

	sessionData, err := ctx.Redis.Get(context.Background(), key).Bytes()
	if err != nil {
		return ctx.Bot.Respond(cb, &telebot.CallbackResponse{
			Text: "验证会话异常，请重新加群。",
		})
	}

	var session captchaSession
	if err := json.Unmarshal(sessionData, &session); err != nil {
		return ctx.Bot.Respond(cb, &telebot.CallbackResponse{
			Text: "验证数据异常，请联系管理员。",
		})
	}

	data := cb.Data

	// 判断是否点击了正确选项
	if session.Mode == "button" {
		// button模式：data为 "captcha_verify" 表示点击了验证按钮
		if data == "captcha_verify" {
			return s.passCaptcha(ctx, chat, cb.Sender, key, session)
		}
	} else if session.Mode == "math" {
		// math模式：data为答案数字
		if data == session.Answer {
			return s.passCaptcha(ctx, chat, cb.Sender, key, session)
		}
		// 错误答案
		session.Attempts--
		if session.Attempts <= 0 {
			return s.failCaptcha(ctx, chat, cb.Sender, key, session)
		}
		s.saveSession(ctx.Redis, key, session, s.getTimeout(ctx.Config))
		return ctx.Bot.Respond(cb, &telebot.CallbackResponse{
			Text: fmt.Sprintf("❌ 答案错误！你还有 %d 次机会。", session.Attempts),
		})
	}

	// 非预期的callback数据
	return ctx.Bot.Respond(cb, &telebot.CallbackResponse{
		Text: "请点击正确的验证按钮。",
	})
}

// HandleMemberJoin 新成员入群 → 限制权限 → 发送验证消息
func (s *Captcha) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error {
	if msg.UsersJoined == nil || len(msg.UsersJoined) == 0 {
		return nil
	}

	if ctx.Bot == nil || ctx.Redis == nil {
		return nil
	}

	// 注册群组
	EnsureChatRegistered(ctx.BotID, msg.Chat, ctx.Bot)

	for _, member := range msg.UsersJoined {
		// 管理员豁免
		if IsAdmin(ctx.Bot, msg.Chat, &member) {
			ctx.Logger("skip", "captcha", fmt.Sprintf("管理员 %s 免验证", GetUserDisplayName(&member)))
			continue
		}

		// 限制用户权限（只读）
		restrictUntil := time.Now().Add(367 * 24 * time.Hour).Unix()
		memberRestrict := &telebot.ChatMember{
			User: &member,
			Rights: telebot.Rights{
				CanSendMessages: false,
				CanSendPolls:    false,
				CanSendOther:    false,
				CanAddPreviews:  false,
			},
			RestrictedUntil: restrictUntil,
		}
		_ = ctx.Bot.Restrict(msg.Chat, memberRestrict)

		// 获取配置
		mode := s.getMode(ctx.Config)
		timeout := s.getTimeout(ctx.Config)
		maxRetries := s.getMaxRetries(ctx.Config)

		// 查询 welcome 技能是否启用，避免重复发送欢迎消息
		var welcomeEnabled bool
		if ctx.DB != nil {
			ctx.DB.QueryRow(context.Background(),
				`SELECT EXISTS(SELECT 1 FROM skill_instances WHERE bot_id=$1 AND chat_id=$2 AND skill_id='welcome' AND enabled=true)`,
				ctx.BotID, ctx.ChatID).Scan(&welcomeEnabled)
		}

		// 生成验证会话
		var session captchaSession
		session.Mode = mode
		session.Attempts = maxRetries
		session.WelcomeSkillEnabled = welcomeEnabled

		// 构建验证消息
		var markup *telebot.ReplyMarkup
		var text string

		switch mode {
		case "button":
			session.Answer = "verified"
			markup = &telebot.ReplyMarkup{}
			btn := telebot.InlineButton{
				Text: "✅ 我是真人",
				Data: "captcha_verify",
			}
			markup.InlineKeyboard = [][]telebot.InlineButton{{btn}}
			text = fmt.Sprintf("欢迎 %s！请在 %d 秒内点击下方按钮完成验证，超时将被移出群组。",
				GetUserDisplayName(&member), timeout)

		case "math":
			a, b, answer := s.generateMath()
			session.Answer = strconv.Itoa(answer)

			// 生成3个干扰项
			options := s.generateMathOptions(answer)

			markup = &telebot.ReplyMarkup{}
			buttons := make([]telebot.InlineButton, 4)
			for i, opt := range options {
				buttons[i] = telebot.InlineButton{
					Text: strconv.Itoa(opt),
					Data: strconv.Itoa(opt),
				}
			}
			markup.InlineKeyboard = [][]telebot.InlineButton{{buttons[0], buttons[1]}, {buttons[2], buttons[3]}}
			text = fmt.Sprintf("欢迎 %s！请回答以下问题完成验证（%d秒内，%d次机会）：\n\n%d + %d = ?",
				GetUserDisplayName(&member), timeout, maxRetries, a, b)

		case "text":
			code := s.generateTextCode()
			session.Answer = code
			markup = nil
			text = fmt.Sprintf("欢迎 %s！请在 %d 秒内在聊天中发送验证码完成验证（%d次机会）：\n\n验证码：%s",
				GetUserDisplayName(&member), timeout, maxRetries, code)
		}

		// 发送验证消息
		var sentMsg *telebot.Message
		var err error
		if markup != nil {
			sentMsg, err = ctx.Bot.Send(msg.Chat, text, markup)
		} else {
			sentMsg, err = ctx.Bot.Send(msg.Chat, text)
		}
		if err != nil {
			ctx.Logger("error", "captcha", fmt.Sprintf("发送验证消息失败: %v", err))
			continue
		}

		session.MessageID = sentMsg.ID

		// 保存会话到Redis
		key := captchaKey(ctx.BotID, ctx.ChatID, member.ID)
		s.saveSession(ctx.Redis, key, session, timeout)

		// 设置超时定时器
		session.TimerKey = key
		go s.startTimeout(ctx, msg.Chat, &member, key, session, time.Duration(timeout)*time.Second)

		ctx.Logger("challenged", "captcha", fmt.Sprintf("已向 %s 发送验证（模式：%s）", GetUserDisplayName(&member), mode))
	}

	return nil
}

// HandleMemberLeave 成员离开，清理会话
func (s *Captcha) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error {
	if msg.UserLeft == nil {
		return nil
	}

	if ctx.Redis != nil {
		key := captchaKey(ctx.BotID, ctx.ChatID, msg.UserLeft.ID)
		ctx.Redis.Del(context.Background(), key)
	}

	return nil
}

// ============ 验证通过/失败处理 ============

func (s *Captcha) passCaptcha(ctx SkillContext, chat *telebot.Chat, user *telebot.User, key string, session captchaSession) error {
	// 恢复用户权限
	memberRestore := &telebot.ChatMember{
		User: user,
		Rights: telebot.Rights{
			CanSendMessages: true,
			CanSendPolls:    true,
			CanSendOther:    true,
			CanAddPreviews:  true,
		},
		RestrictedUntil: 0,
	}
	_ = ctx.Bot.Restrict(chat, memberRestore)

	// 清理Redis会话
	ctx.Redis.Del(context.Background(), key)

	// 删除验证消息
	if session.MessageID > 0 {
		_ = ctx.Bot.Delete(&telebot.StoredMessage{
			ChatID:    chat.ID,
			MessageID: strconv.Itoa(session.MessageID),
		})
	}

	// 欢迎消息
	welcomeAfterPass := true
	if v, ok := ctx.Config["welcome_after_pass"].(bool); ok {
		welcomeAfterPass = v
	}
	if welcomeAfterPass && !session.WelcomeSkillEnabled {
		ctx.Bot.Send(chat, fmt.Sprintf("欢迎 %s！", GetUserDisplayName(user)))
	}

	ctx.Logger("passed", "captcha", fmt.Sprintf("%s 验证通过", GetUserDisplayName(user)))
	return nil
}

func (s *Captcha) failCaptcha(ctx SkillContext, chat *telebot.Chat, user *telebot.User, key string, session captchaSession) error {
	// 清理Redis会话
	ctx.Redis.Del(context.Background(), key)

	// 删除验证消息
	if session.MessageID > 0 {
		_ = ctx.Bot.Delete(&telebot.StoredMessage{
			ChatID:    chat.ID,
			MessageID: strconv.Itoa(session.MessageID),
		})
	}

	// 执行失败动作
	failAction := "kick"
	if v, ok := ctx.Config["fail_action"].(string); ok {
		failAction = v
	}

	if failAction == "ban" {
		memberBan := &telebot.ChatMember{
			User:            user,
			RestrictedUntil: time.Now().Add(367 * 24 * time.Hour).Unix(),
		}
		_ = ctx.Bot.Ban(chat, memberBan)
		ctx.Logger("banned", "captcha", fmt.Sprintf("%s 验证失败已封禁", GetUserDisplayName(user)))
	} else {
		// kick: 解除限制后立即踢出
		memberRestore := &telebot.ChatMember{
			User: user,
			Rights: telebot.Rights{
				CanSendMessages: true,
				CanSendPolls:    true,
				CanSendOther:    true,
				CanAddPreviews:  true,
			},
			RestrictedUntil: 0,
		}
		_ = ctx.Bot.Restrict(chat, memberRestore)
		_ = ctx.Bot.Unban(chat, user)
		ctx.Logger("kicked", "captcha", fmt.Sprintf("%s 验证失败已踢出", GetUserDisplayName(user)))
	}

	return nil
}

// ============ 超时处理 ============

func (s *Captcha) startTimeout(ctx SkillContext, chat *telebot.Chat, user *telebot.User, key string, session captchaSession, timeout time.Duration) {
	time.AfterFunc(timeout, func() {
		// 检查Redis会话是否还存在
		exists, err := ctx.Redis.Exists(context.Background(), key).Result()
		if err != nil || exists == 0 {
			return // 已处理
		}

		// 清理会话
		ctx.Redis.Del(context.Background(), key)

		// 删除验证消息
		if session.MessageID > 0 {
			_ = ctx.Bot.Delete(&telebot.StoredMessage{
				ChatID:    chat.ID,
				MessageID: strconv.Itoa(session.MessageID),
			})
		}

		// 执行失败动作
		failAction := "kick"
		if v, ok := ctx.Config["fail_action"].(string); ok {
			failAction = v
		}

		if failAction == "ban" {
			memberBan := &telebot.ChatMember{
				User:            user,
				RestrictedUntil: time.Now().Add(367 * 24 * time.Hour).Unix(),
			}
			_ = ctx.Bot.Ban(chat, memberBan)
			ctx.Logger("banned", "captcha", fmt.Sprintf("%s 验证超时已封禁", GetUserDisplayName(user)))
		} else {
			memberRestore := &telebot.ChatMember{
				User: user,
				Rights: telebot.Rights{
					CanSendMessages: true,
					CanSendPolls:    true,
					CanSendOther:    true,
					CanAddPreviews:  true,
				},
				RestrictedUntil: 0,
			}
			_ = ctx.Bot.Restrict(chat, memberRestore)
			_ = ctx.Bot.Unban(chat, user)
			ctx.Logger("kicked", "captcha", fmt.Sprintf("%s 验证超时已踢出", GetUserDisplayName(user)))
		}
	})
}

// ============ 验证生成辅助 ============

// generateMath 生成随机加法题 (1-20)
func (s *Captcha) generateMath() (int, int, int) {
	a, _ := rand.Int(rand.Reader, big.NewInt(20))
	b, _ := rand.Int(rand.Reader, big.NewInt(20))
	av := int(a.Int64()) + 1
	bv := int(b.Int64()) + 1
	return av, bv, av + bv
}

// generateMathOptions 生成4个选项（1正确+3干扰）
func (s *Captcha) generateMathOptions(answer int) []int {
	options := map[int]bool{answer: true}
	used := map[int]bool{answer: true}

	for len(options) < 4 {
		offset, _ := rand.Int(rand.Reader, big.NewInt(7))
		off := int(offset.Int64()) - 3
		candidate := answer + off
		if candidate > 0 && candidate < 100 && !used[candidate] {
			options[candidate] = true
			used[candidate] = true
		}
	}

	result := make([]int, 0, 4)
	for k := range options {
		result = append(result, k)
	}

	// 随机打乱
	for i := range result {
		j, _ := rand.Int(rand.Reader, big.NewInt(int64(len(result))))
		ji := int(j.Int64())
		result[i], result[ji] = result[ji], result[i]
	}

	return result
}

// generateTextCode 生成4位随机验证码
func (s *Captcha) generateTextCode() string {
	code := ""
	for i := 0; i < 4; i++ {
		n, _ := rand.Int(rand.Reader, big.NewInt(10))
		code += strconv.Itoa(int(n.Int64()))
	}
	return code
}

// ============ 配置辅助 ============

func (s *Captcha) getMode(config map[string]interface{}) string {
	if v, ok := config["mode"].(string); ok && v != "" {
		return v
	}
	return "button"
}

func (s *Captcha) getTimeout(config map[string]interface{}) int {
	if v, ok := config["timeout_seconds"].(float64); ok && v > 0 {
		return int(v)
	}
	if v, ok := config["timeout_seconds"].(int); ok && v > 0 {
		return v
	}
	return 300
}

func (s *Captcha) getMaxRetries(config map[string]interface{}) int {
	if v, ok := config["max_retries"].(float64); ok && v >= 0 {
		return int(v)
	}
	if v, ok := config["max_retries"].(int); ok && v >= 0 {
		return v
	}
	return 2
}

func (s *Captcha) saveSession(rdb *redis.Client, key string, session captchaSession, ttlSeconds int) {
	data, err := json.Marshal(session)
	if err != nil {
		return
	}
	rdb.Set(context.Background(), key, data, time.Duration(ttlSeconds)*time.Second)
}

// ============ 命令处理器 ============

func (s *Captcha) handleCaptchaMode(c telebot.Context) error {
	args := strings.Fields(c.Message().Text)
	if len(args) < 2 || (args[1] != "button" && args[1] != "math" && args[1] != "text") {
		return c.Reply("用法: /captcha_mode button/math/text")
	}

	mode := args[1]
	if err := s.updateConfig(c, "mode", mode); err != nil {
		return c.Reply("更新失败，请稍后重试。")
	}

	labels := map[string]string{
		"button": "按钮点击",
		"math":   "算术题",
		"text":   "文字验证码",
	}
	return c.Reply(fmt.Sprintf("✅ 验证模式已切换为: %s", labels[mode]))
}

func (s *Captcha) handleCaptchaTimeout(c telebot.Context) error {
	args := strings.Fields(c.Message().Text)
	if len(args) < 2 {
		return c.Reply("用法: /captcha_timeout <n>\n\nn 为超时秒数（默认300）")
	}

	n, err := strconv.Atoi(args[1])
	if err != nil || n < 10 || n > 3600 {
		return c.Reply("请输入 10-3600 之间的有效秒数。")
	}

	if err := s.updateConfig(c, "timeout_seconds", n); err != nil {
		return c.Reply("更新失败，请稍后重试。")
	}

	return c.Reply(fmt.Sprintf("✅ 验证超时已设为 %d 秒", n))
}

func (s *Captcha) handleCaptchaFailAction(c telebot.Context) error {
	args := strings.Fields(c.Message().Text)
	if len(args) < 2 || (args[1] != "kick" && args[1] != "ban") {
		return c.Reply("用法: /captcha_fail_action kick/ban")
	}

	action := args[1]
	if err := s.updateConfig(c, "fail_action", action); err != nil {
		return c.Reply("更新失败，请稍后重试。")
	}

	labels := map[string]string{
		"kick": "踢出",
		"ban":  "封禁",
	}
	return c.Reply(fmt.Sprintf("✅ 失败动作已设为: %s", labels[action]))
}

func (s *Captcha) handleCaptchaRetries(c telebot.Context) error {
	args := strings.Fields(c.Message().Text)
	if len(args) < 2 {
		return c.Reply("用法: /captcha_retries <n>\n\nn 为最大重试次数（默认2）")
	}

	n, err := strconv.Atoi(args[1])
	if err != nil || n < 0 || n > 10 {
		return c.Reply("请输入 0-10 之间的有效数字。")
	}

	if err := s.updateConfig(c, "max_retries", n); err != nil {
		return c.Reply("更新失败，请稍后重试。")
	}

	return c.Reply(fmt.Sprintf("✅ 最大重试次数已设为 %d", n))
}

func (s *Captcha) handleCaptchaWelcome(c telebot.Context) error {
	args := strings.Fields(c.Message().Text)
	if len(args) < 2 || (args[1] != "on" && args[1] != "off") {
		return c.Reply("用法: /captcha_welcome on/off")
	}

	value := args[1] == "on"
	if err := s.updateConfig(c, "welcome_after_pass", value); err != nil {
		return c.Reply("更新失败，请稍后重试。")
	}

	status := "关闭"
	if value {
		status = "开启"
	}
	return c.Reply(fmt.Sprintf("✅ 验证通过欢迎消息已%s", status))
}

func (s *Captcha) handleCaptchaStatus(c telebot.Context) error {
	config := s.loadConfigFromDB(c)

	mode := "button"
	if v, ok := config["mode"].(string); ok {
		mode = v
	}

	timeout := 300
	if v, ok := config["timeout_seconds"].(float64); ok {
		timeout = int(v)
	} else if v, ok := config["timeout_seconds"].(int); ok {
		timeout = v
	}

	failAction := "kick"
	if v, ok := config["fail_action"].(string); ok {
		failAction = v
	}

	retries := 2
	if v, ok := config["max_retries"].(float64); ok {
		retries = int(v)
	} else if v, ok := config["max_retries"].(int); ok {
		retries = v
	}

	welcomeAfterPass := true
	if v, ok := config["welcome_after_pass"].(bool); ok {
		welcomeAfterPass = v
	}

	modeLabels := map[string]string{
		"button": "按钮点击",
		"math":   "算术题",
		"text":   "文字验证码",
	}
	failLabels := map[string]string{
		"kick": "踢出",
		"ban":  "封禁",
	}

	status := fmt.Sprintf(
		"🛡️ 入群验证配置状态:\n"+
			"• 验证模式: %s\n"+
			"• 超时时间: %d 秒\n"+
			"• 失败动作: %s\n"+
			"• 最大重试: %d 次\n"+
			"• 欢迎消息: %s",
		modeLabels[mode],
		timeout,
		failLabels[failAction],
		retries,
		boolToOnOff(welcomeAfterPass),
	)

	return c.Reply(status)
}

// ============ 数据库配置辅助 ============

func (s *Captcha) updateConfig(c telebot.Context, key string, value interface{}) error {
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
		 WHERE bot_id = $2 AND chat_id = $3 AND skill_id = 'captcha'`,
		configJSON, botID, chatID)
	return err
}

func (s *Captcha) loadConfigFromDB(c telebot.Context) map[string]interface{} {
	botID, chatID := s.getBotAndChatID(c)

	config := defaultCaptchaConfig()

	if botID == "" {
		return config
	}

	var configJSON []byte
	err := database.Pool.QueryRow(context.Background(),
		`SELECT config FROM skill_instances
		 WHERE bot_id = $1 AND chat_id = $2 AND skill_id = 'captcha'`,
		botID, chatID).Scan(&configJSON)
	if err == nil && configJSON != nil {
		_ = json.Unmarshal(configJSON, &config)
	}

	return config
}

func (s *Captcha) getBotAndChatID(c telebot.Context) (string, int64) {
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
