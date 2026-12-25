package skills

// Translation 翻译技能
// 功能: 使用免费 Google Translate API 翻译文本
// 类别: engagement
// 命令: tr (user), tr_set (admin), tr_status (user)

import (
	"context"
	"encoding/json"
	"fmt"

	"net/http"
	"net/url"
	"strings"
	"time"

	telebot "gopkg.in/telebot.v3"
)

// Translation 翻译技能
type Translation struct{}

func (s *Translation) Manifest() SkillManifest {
	return SkillManifest{
		ID:          "translation",
		Name:        "翻译",
		Description: "多语言翻译 · 支持自动检测源语言 · 免费Google翻译API",
		Category:    "engagement",
		Icon:        "languages",
		Tier:        "free",
		Version:     "1.0.0",
		ConfigSchema: []ConfigField{
			{Key: "target_lang", Label: "默认目标语言", Type: "text", Default: "zh",
				Hint: "翻译的目标语言代码，如 zh, en, ja, ko", Placeholder: "zh"},
			{Key: "api_provider", Label: "API提供商", Type: "select", Default: "google",
				Options: []ConfigOption{
					{Label: "Google免费API", Value: "google"},
					{Label: "Free(备用)", Value: "free"},
				},
				Hint: "翻译API提供商"},
		},
	}
}

func (s *Translation) Priority() int { return 5 }

func (s *Translation) Commands() []SkillCommand {
	return []SkillCommand{
		{Name: "tr", Description: "翻译文本 /tr [lang] <text>", AdminOnly: false, Handler: s.handleTranslate,
			Usage:    "/tr [语言] <文本>",
			Examples: []string{"/tr en 你好", "/tr 今天天气真好"}},
		{Name: "tr_set", Description: "设置默认目标语言 /tr_set <lang>", AdminOnly: true, Handler: s.handleSetLang,
			Usage:    "/tr_set <语言代码>",
			Examples: []string{"/tr_set en"}},
		{Name: "tr_status", Description: "查看翻译配置", AdminOnly: false, Handler: s.handleStatus,
			Usage:    "/tr_status",
			Examples: []string{"/tr_status"}},
	}
}

// ============ 事件处理 ============

func (s *Translation) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *Translation) HandleCallback(ctx SkillContext, cb *telebot.Callback) error {
	return nil
}

func (s *Translation) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *Translation) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

// ============ 命令处理器 ============

func (s *Translation) handleTranslate(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)

	// 如果回复了一条消息，翻译那条消息
	if msg.ReplyTo != nil && msg.ReplyTo.Text != "" {
		text := strings.TrimSpace(msg.ReplyTo.Text)
		if text == "" {
			return c.Reply("⚠️ 被回复的消息没有文本内容")
		}
		return s.doTranslate(c, skillCtx.Config, text, "")
	}

	args := strings.SplitN(msg.Text, " ", 3)
	if len(args) < 2 {
		return c.Reply("用法: `/tr [语言] <文本>`\n示例:\n`/tr 你好`\n`/tr en 你好`", &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	// 判断第一个参数是否为语言代码（2-5个字母）
	targetLang := ""
	text := ""
	if len(args) == 3 && isLangCode(args[1]) {
		targetLang = args[1]
		text = args[2]
	} else {
		// 合并所有参数作为文本
		text = strings.TrimSpace(strings.TrimPrefix(msg.Text, "/tr"))
		if text == "" {
			return c.Reply("⚠️ 请输入要翻译的文本")
		}
	}

	if text == "" {
		return c.Reply("⚠️ 请输入要翻译的文本")
	}

	return s.doTranslate(c, skillCtx.Config, text, targetLang)
}

func (s *Translation) handleSetLang(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}
	if !isAdmin(c) {
		return c.Reply("⚠️ 仅管理员可使用此命令")
	}

	args := strings.Fields(msg.Text)
	if len(args) < 2 {
		return c.Reply("用法: /tr_set <语言代码>\n示例: /tr_set en")
	}

	lang := args[1]
	if len(lang) > 10 {
		return c.Reply("⚠️ 语言代码过长，请输入有效的语言代码（如 zh, en, ja）")
	}

	if err := saveCommandConfig(getSkillCtx(c), s, map[string]any{"target_lang": lang}); err != nil {
		return c.Reply("⚠️ 更新失败，请稍后重试")
	}

	return c.Reply(fmt.Sprintf("✅ 默认翻译语言已设为: %s", lang))
}

func (s *Translation) handleStatus(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)
	targetLang := getStringConfig(skillCtx.Config, "target_lang", "zh")
	apiProvider := getStringConfig(skillCtx.Config, "api_provider", "google")

	text := fmt.Sprintf(
		"🌐 *翻译配置*\n\n"+
			"📝 默认目标语言: `%s`\n"+
			"🔌 API提供商: `%s`\n\n"+
			"用法:\n"+
			"• `/tr <文本>` — 翻译到默认语言\n"+
			"• `/tr en <文本>` — 翻译到指定语言\n"+
			"• 回复消息 + `/tr` — 翻译被回复的消息",
		escapeMarkdown(targetLang),
		escapeMarkdown(apiProvider),
	)

	return c.Reply(text, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

// ============ 核心逻辑 ============

// doTranslate 执行翻译并回复
func (s *Translation) doTranslate(c telebot.Context, config map[string]interface{}, text, targetLang string) error {
	if targetLang == "" {
		targetLang = getStringConfig(config, "target_lang", "zh")
	}

	translated, err := s.callGoogleTranslate(text, targetLang)
	if err != nil {
		return c.Reply("⚠️ 翻译失败: " + err.Error())
	}

	result := fmt.Sprintf("🌐 翻译结果 (%s):\n\n%s", targetLang, translated)
	return c.Reply(result)
}

// callGoogleTranslate 调用免费 Google Translate API
// API 返回格式: [[[translated_text, original_text, ...], ...], ...]
// 取 [0][0][0] 作为翻译后的文本
func (s *Translation) callGoogleTranslate(text, targetLang string) (string, error) {
	apiURL := fmt.Sprintf(
		"https://translate.googleapis.com/translate_a/single?client=gtx&sl=auto&tl=%s&dt=t&q=%s",
		url.QueryEscape(targetLang),
		url.QueryEscape(text),
	)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, apiURL, nil)
	if err != nil {
		return "", fmt.Errorf("请求创建失败")
	}

	body, err := providerRequest("translation", req, 10*time.Second)
	if err != nil {
		return "", err
	}

	// 解析 Google Translate JSON 响应
	var result []interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", fmt.Errorf("解析响应失败")
	}

	// result[0] 是翻译段数组，每段 [translated, original, ...]
	// 拼接所有翻译段
	if len(result) == 0 {
		return "", fmt.Errorf("空响应")
	}

	segments, ok := result[0].([]interface{})
	if !ok || len(segments) == 0 {
		return "", fmt.Errorf("解析失败")
	}

	var sb strings.Builder
	for _, seg := range segments {
		segArr, ok := seg.([]interface{})
		if !ok || len(segArr) == 0 {
			continue
		}
		if translated, ok := segArr[0].(string); ok {
			sb.WriteString(translated)
		}
	}

	translated := sb.String()
	if translated == "" {
		return "", fmt.Errorf("翻译结果为空")
	}

	return translated, nil
}

// isLangCode 判断字符串是否像语言代码（2-5个字母）
func isLangCode(s string) bool {
	if len(s) < 2 || len(s) > 5 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') {
			return false
		}
	}
	return true
}
