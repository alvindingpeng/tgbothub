package skills

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"net/http"
	"strings"
	"time"

	"github.com/telegrambothub/backend/internal/planutil"
	telebot "gopkg.in/telebot.v3"
)

// ============ 会员权益 ============

// aiModelRank AI 模型档位：none 无权益；gpt-3.5/4o-mini 为基础档；gpt-4o 为高级档。
var aiModelRank = map[string]int{
	"none":          0,
	"gpt-3.5-turbo": 1,
	"gpt-4o-mini":   1,
	"gpt-4o":        2,
}

// entitledAIModel 返回该 bot 所属会员计划允许使用的最高 AI 模型（plan_features.ai_assistant）。
// 返回 "none" 表示当前会员等级不包含 AI 助手权益。
func entitledAIModel(sctx SkillContext) string {
	if sctx.DB == nil {
		return "gpt-4o-mini" // 无 DB 环境（单测）不强制
	}
	plan := planutil.EffectivePlanByBot(context.Background(), sctx.DB, sctx.BotID)
	return planutil.FeatureStr(context.Background(), sctx.DB, plan, "ai_assistant", "none")
}

// clampAIModel 若配置的模型超过会员权益档位，则降级为权益允许的模型。
func clampAIModel(configured, entitled string) string {
	cr, ok1 := aiModelRank[configured]
	er, ok2 := aiModelRank[entitled]
	if !ok1 || !ok2 {
		return entitled
	}
	if cr > er {
		return entitled
	}
	return configured
}

// ============ AI ASSISTANT 技能 ============

// AIAssistant AI 助手 - GPT 集成 · 上下文问答 · 知识库 RAG
type AIAssistant struct{}

func (s *AIAssistant) Manifest() SkillManifest {
	return SkillManifest{
		ID:           "ai-assistant",
		Name:         "AI 助手",
		Description:  "GPT 集成 · 上下文问答 · @bot 触发 · 可配 System Prompt",
		Category:     "advanced",
		Icon:         "brain",
		Tier:         "pro",
		Version:      "1.0.0",
		SecretFields: []string{"api_key"},
		ConfigSchema: []ConfigField{
			{Key: "api_key", Label: "OpenAI API Key", Type: "text", Default: "", Placeholder: "sk-...", Hint: "OpenAI 兼容 API 密钥"},
			{Key: "api_base", Label: "API 地址", Type: "text", Default: "https://api.openai.com/v1", Placeholder: "https://api.openai.com/v1", Hint: "支持 OpenAI 兼容接口"},
			{Key: "model", Label: "模型", Type: "select", Default: "gpt-4o-mini",
				Options: []ConfigOption{
					{Label: "GPT-4o Mini", Value: "gpt-4o-mini"},
					{Label: "GPT-4o", Value: "gpt-4o"},
					{Label: "GPT-3.5 Turbo", Value: "gpt-3.5-turbo"},
				},
				Hint: "使用的 AI 模型"},
			{Key: "system_prompt", Label: "系统提示词", Type: "textarea", Default: "你是一个友好的群管理助手。请用中文回答，保持简洁专业。", Placeholder: "设定 AI 的角色和行为", Hint: "定义 AI 的行为风格"},
			{Key: "max_tokens", Label: "最大 Token 数", Type: "number", Default: 500, Min: intPtr(50), Max: intPtr(4096), Hint: "单次回复的最大 token 数"},
			{Key: "temperature", Label: "创意度", Type: "number", Default: 0.7, Min: intPtr(0), Max: intPtr(2), Hint: "0=精确, 1=平衡, 2=创意"},
			{Key: "context_messages", Label: "上下文消息数", Type: "number", Default: 5, Min: intPtr(1), Max: intPtr(20), Hint: "保留最近 N 条消息作为上下文"},
		},
	}
}

func (s *AIAssistant) Priority() int { return 5 }

func (s *AIAssistant) Commands() []SkillCommand {
	return []SkillCommand{
		{Name: "ai", Description: "向 AI 助手提问", AdminOnly: false, Handler: s.handleAsk,
			Usage:    "/ai <问题>",
			Examples: []string{"/ai 今天天气怎么样", "/ai 帮我写一首诗"}},
		{Name: "ai_clear", Description: "清除对话上下文", AdminOnly: false, Handler: s.handleClear,
			Usage:    "/ai_clear",
			Examples: []string{"/ai_clear"}},
		{Name: "ai_status", Description: "查看 AI 助手状态", AdminOnly: false, Handler: s.handleStatus,
			Usage:    "/ai_status",
			Examples: []string{"/ai_status"}},
		{Name: "ai_prompt", Description: "设置系统提示词（管理员）", AdminOnly: true, Handler: s.handleSetPrompt,
			Usage:    "/ai_prompt <新的系统提示词>",
			Examples: []string{"/ai_prompt 你是一个专业的客服助手"}},
	}
}

// ============ 消息处理 ============

func aiQuestion(msg *telebot.Message, username string) string {
	if msg == nil || msg.Sender == nil {
		return ""
	}
	cmd, rest, _ := strings.Cut(msg.Text, " ")
	if cmd == "/ai" || username != "" && strings.EqualFold(cmd, "/ai@"+username) {
		return strings.TrimSpace(rest)
	}
	if username == "" || strings.HasPrefix(cmd, "/") {
		return ""
	}
	for _, e := range msg.Entities {
		if e.Type == telebot.EntityMention {
			mention := msg.EntityText(e)
			if strings.EqualFold(mention, "@"+username) {
				return strings.TrimSpace(strings.ReplaceAll(msg.Text, mention, ""))
			}
		}
	}
	return ""
}

func aiHistoryKey(ctx SkillContext, userID int64) string {
	return fmt.Sprintf("ai:%s:%d:%d:history", ctx.BotID, ctx.ChatID, userID)
}

func (s *AIAssistant) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	if ctx.Bot == nil || ctx.Bot.Me == nil {
		return nil
	}
	question := aiQuestion(msg, ctx.Bot.Me.Username)
	if question == "" || readAPIKey(ctx.Config) == "" {
		return nil
	}

	// 会员权益校验：等级不含 AI 助手权益时提示升级
	entitled := entitledAIModel(ctx)
	if entitled == "none" || entitled == "" {
		_, _ = ctx.Bot.Reply(msg, "🔒 AI 助手为付费会员权益，当前套餐不可用。请联系管理员升级会员等级。")
		return nil
	}

	// 获取上下文
	key := aiHistoryKey(ctx, msg.Sender.ID)
	contextN := getIntConfig(ctx.Config, "context_messages", 5)

	// 获取历史上下文
	history, _ := ctx.Redis.LRange(context.Background(), key, -int64(contextN*2), -1).Result()

	// 构建消息
	messages := []map[string]string{
		{"role": "system", "content": getStringConfig(ctx.Config, "system_prompt", "你是一个友好的群管理助手。")},
	}

	// 添加历史消息（从旧到新）
	for i := 0; i+1 < len(history); i += 2 {
		messages = append(messages, map[string]string{"role": "user", "content": history[i]}, map[string]string{"role": "assistant", "content": history[i+1]})
	}

	messages = append(messages, map[string]string{"role": "user", "content": question})

	// 调用 API
	answer, err := s.callOpenAI(ctx, messages)
	if err != nil {
		_, _ = ctx.Bot.Reply(msg, "🤖 AI 服务暂时不可用，请稍后再试。")
		return fmt.Errorf("ai call: %w", err)
	}

	// 发送回复
	if _, err = ctx.Bot.Reply(msg, answer); err != nil {
		return err
	}
	pipe := ctx.Redis.TxPipeline()
	pipe.RPush(context.Background(), key, question, answer)
	pipe.LTrim(context.Background(), key, -int64(contextN*2), -1)
	pipe.Expire(context.Background(), key, 24*time.Hour)
	if _, err := pipe.Exec(context.Background()); err != nil {
		return err
	}

	return nil
}

func (s *AIAssistant) HandleCallback(ctx SkillContext, cb *telebot.Callback) error    { return nil }
func (s *AIAssistant) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error  { return nil }
func (s *AIAssistant) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error { return nil }

// ============ 命令处理 ============

func (s *AIAssistant) handleAsk(c telebot.Context) error {
	ctx, _ := c.Get("skill_ctx").(SkillContext)
	if aiQuestion(c.Message(), c.Bot().Me.Username) == "" {
		return c.Reply("请使用 /ai <你的问题> 来向 AI 提问")
	}
	if readAPIKey(ctx.Config) == "" {
		return c.Reply("请先在管理后台配置 AI 助手凭据。")
	}
	return s.HandleMessage(ctx, c.Message())
}

func (s *AIAssistant) handleClear(c telebot.Context) error {
	ctx := c.Get("skill_ctx")
	skillCtx, _ := ctx.(SkillContext)
	if err := skillCtx.Redis.Del(context.Background(), aiHistoryKey(skillCtx, c.Sender().ID)).Err(); err != nil {
		return err
	}
	return c.Reply("🧹 对话上下文已清除")
}

func (s *AIAssistant) handleStatus(c telebot.Context) error {
	ctx := c.Get("skill_ctx")
	skillCtx, _ := ctx.(SkillContext)

	apiKey := readAPIKey(skillCtx.Config)
	model := getStringConfig(skillCtx.Config, "model", "gpt-4o-mini")

	entitled := entitledAIModel(skillCtx)
	planLine := "🔒 当前会员等级不含 AI 助手权益"
	if entitled != "none" && entitled != "" {
		planLine = fmt.Sprintf("🎫 会员权益模型上限: %s", entitled)
		model = clampAIModel(model, entitled)
	}

	status := "❌ 未配置 API Key"
	if apiKey != "" {
		status = fmt.Sprintf("✅ 已配置 (模型: %s)", model)
	}

	return c.Reply(fmt.Sprintf("🤖 *AI 助手状态*\n\n🔑 API: %s\n%s\n📝 使用 /ai <问题> 提问\n🧹 /ai_clear 清除上下文", status, planLine),
		&telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *AIAssistant) handleSetPrompt(c telebot.Context) error {
	msg := c.Message()
	if msg == nil {
		return nil
	}

	text := strings.TrimPrefix(msg.Text, "/ai_prompt ")
	if text == "" || text == "/ai_prompt" {
		return c.Reply("用法: /ai_prompt <新的系统提示词>")
	}

	err := saveCommandConfig(getSkillCtx(c), s, map[string]any{"system_prompt": text})
	if err != nil {
		return c.Reply("⚠️ 更新失败")
	}

	return c.Reply("✅ 系统提示词已更新")
}

// ============ OpenAI API 调用 ============

type chatCompletionRequest struct {
	Model       string              `json:"model"`
	Messages    []map[string]string `json:"messages"`
	MaxTokens   int                 `json:"max_tokens,omitempty"`
	Temperature float64             `json:"temperature"`
}

type chatCompletionResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func (s *AIAssistant) callOpenAI(ctx SkillContext, messages []map[string]string) (string, error) {
	apiKey := readAPIKey(ctx.Config)
	apiBase := getStringConfig(ctx.Config, "api_base", "https://api.openai.com/v1")
	model := getStringConfig(ctx.Config, "model", "gpt-4o-mini")
	// 按会员权益钳制模型（配置超出档位时自动降级）
	model = clampAIModel(model, entitledAIModel(ctx))
	maxTokens := getIntConfig(ctx.Config, "max_tokens", 500)

	temperature, ok := number(ctx.Config["temperature"])
	if !ok {
		temperature = 0.7
	}
	reqBody := chatCompletionRequest{
		Temperature: temperature,
		Model:       model,
		Messages:    messages,
		MaxTokens:   maxTokens,
	}

	body, _ := json.Marshal(reqBody)

	httpReq, err := http.NewRequest("POST", apiBase+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+apiKey)

	respBody, err := providerRequest("ai-assistant", httpReq, 30*time.Second)
	if err != nil {
		return "", err
	}

	var result chatCompletionResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", fmt.Errorf("parse response: %w", err)
	}

	if result.Error != nil {
		return "", fmt.Errorf("AI provider declined request")
	}

	if len(result.Choices) == 0 {
		return "", fmt.Errorf("no response from AI")
	}

	return strings.TrimSpace(result.Choices[0].Message.Content), nil
}
