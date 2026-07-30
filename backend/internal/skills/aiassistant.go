package skills

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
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
		ID:          "ai-assistant",
		Name:        "AI 助手",
		Description: "GPT 集成 · 上下文问答 · @bot 触发 · 可配 System Prompt",
		Category:    "advanced",
		Icon:        "brain",
		Tier:        "pro",
		Version:     "1.0.0",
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
		{Name: "ai_prompt", Description: "设置系统提示词（管理员）", AdminOnly: false, Handler: s.handleSetPrompt,
			Usage:    "/ai_prompt <新的系统提示词>",
			Examples: []string{"/ai_prompt 你是一个专业的客服助手"}},
	}
}

// ============ 消息处理 ============

func (s *AIAssistant) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	apiKey := getStringConfig(ctx.Config, "api_key", "")
	if apiKey == "" {
		return nil // 未配置 API Key，静默跳过
	}

	// 检查是否 @bot 或 /ai 命令
	text := msg.Text
	if text == "" {
		return nil
	}

	// 仅在 @bot 或包含 bot username 时触发（非命令模式下）
	mentioned := false
	if msg.Entities != nil {
		for _, e := range msg.Entities {
			if e.Type == telebot.EntityMention && msg.Sender != nil {
				mentioned = true
				break
			}
		}
	}

	// 检查是否以 /ai 开头
	if !mentioned && !strings.HasPrefix(text, "/ai ") {
		return nil
	}

	// 提取问题
	question := text
	if strings.HasPrefix(question, "/ai ") {
		question = strings.TrimPrefix(question, "/ai ")
	} else if mentioned {
		// 移除 @bot 部分
		if ctx.Bot != nil && ctx.Bot.Me != nil {
			question = strings.ReplaceAll(question, "@"+ctx.Bot.Me.Username, "")
		}
		question = strings.TrimSpace(question)
	}

	if question == "" {
		return nil
	}

	// 会员权益校验：等级不含 AI 助手权益时提示升级
	entitled := entitledAIModel(ctx)
	if entitled == "none" || entitled == "" {
		_, _ = ctx.Bot.Reply(msg, "🔒 AI 助手为付费会员权益，当前套餐不可用。请联系管理员升级会员等级。")
		return nil
	}

	// 获取上下文
	chatID := fmt.Sprintf("%d", ctx.ChatID)
	prefix := fmt.Sprintf("ai:%s:%s", ctx.BotID, chatID)
	contextN := getIntConfig(ctx.Config, "context_messages", 5)

	// 获取历史上下文
	history, _ := ctx.Redis.LRange(context.Background(), prefix+":history", 0, int64(contextN*2-1)).Result()

	// 构建消息
	messages := []map[string]string{
		{"role": "system", "content": getStringConfig(ctx.Config, "system_prompt", "你是一个友好的群管理助手。")},
	}

	// 添加历史消息（从旧到新）
	for i := len(history) - 1; i >= 0; i -= 2 {
		if i > 0 {
			messages = append(messages, map[string]string{"role": "user", "content": history[i-1]})
			messages = append(messages, map[string]string{"role": "assistant", "content": history[i]})
		}
	}

	messages = append(messages, map[string]string{"role": "user", "content": question})

	// 调用 API
	answer, err := s.callOpenAI(ctx, messages)
	if err != nil {
		_, _ = ctx.Bot.Reply(msg, "🤖 AI 服务暂时不可用，请稍后再试。")
		return fmt.Errorf("ai call: %w", err)
	}

	// 发送回复
	_, err = ctx.Bot.Reply(msg, answer, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	if err != nil {
		// 如果 Markdown 解析失败，用纯文本重试
		_, _ = ctx.Bot.Reply(msg, answer)
	}

	// 保存上下文
	ctx.Redis.RPush(context.Background(), prefix+":history", question, answer)
	ctx.Redis.LTrim(context.Background(), prefix+":history", -int64(contextN*2), -1)
	ctx.Redis.Expire(context.Background(), prefix+":history", 24*time.Hour)

	return nil
}

func (s *AIAssistant) HandleCallback(ctx SkillContext, cb *telebot.Callback) error    { return nil }
func (s *AIAssistant) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error  { return nil }
func (s *AIAssistant) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error { return nil }

// ============ 命令处理 ============

func (s *AIAssistant) handleAsk(c telebot.Context) error {
	// /ai 命令由 HandleMessage 处理
	return c.Reply("请使用 /ai <你的问题> 来向 AI 提问")
}

func (s *AIAssistant) handleClear(c telebot.Context) error {
	ctx := c.Get("skill_ctx")
	skillCtx, _ := ctx.(SkillContext)
	chatID := fmt.Sprintf("%d", skillCtx.ChatID)
	prefix := fmt.Sprintf("ai:%s:%s", skillCtx.BotID, chatID)

	skillCtx.Redis.Del(context.Background(), prefix+":history")
	return c.Reply("🧹 对话上下文已清除")
}

func (s *AIAssistant) handleStatus(c telebot.Context) error {
	ctx := c.Get("skill_ctx")
	skillCtx, _ := ctx.(SkillContext)

	apiKey := getStringConfig(skillCtx.Config, "api_key", "")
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

	// 更新数据库中的配置
	ctx := c.Get("skill_ctx")
	skillCtx, _ := ctx.(SkillContext)

	configJSON, _ := json.Marshal(map[string]interface{}{
		"system_prompt": text,
	})

	_, err := skillCtx.DB.Exec(context.Background(),
		`INSERT INTO skill_instances (bot_id, chat_id, skill_id, config, enabled)
		 VALUES ($1, $2, 'ai-assistant', $3::jsonb, true)
		 ON CONFLICT (bot_id, chat_id, skill_id)
		 DO UPDATE SET config = skill_instances.config || $3::jsonb, updated_at = NOW()`,
		skillCtx.BotID, skillCtx.ChatID, configJSON)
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
	Temperature float64             `json:"temperature,omitempty"`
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
	apiKey := getStringConfig(ctx.Config, "api_key", "")
	apiBase := getStringConfig(ctx.Config, "api_base", "https://api.openai.com/v1")
	model := getStringConfig(ctx.Config, "model", "gpt-4o-mini")
	// 按会员权益钳制模型（配置超出档位时自动降级）
	model = clampAIModel(model, entitledAIModel(ctx))
	maxTokens := getIntConfig(ctx.Config, "max_tokens", 500)

	reqBody := chatCompletionRequest{
		Model:     model,
		Messages:  messages,
		MaxTokens: maxTokens,
	}

	body, _ := json.Marshal(reqBody)

	httpReq, err := http.NewRequest("POST", apiBase+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+apiKey)

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(httpReq)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	var result chatCompletionResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", fmt.Errorf("parse response: %w", err)
	}

	if result.Error != nil {
		return "", fmt.Errorf("api error: %s", result.Error.Message)
	}

	if len(result.Choices) == 0 {
		return "", fmt.Errorf("no response from AI")
	}

	return strings.TrimSpace(result.Choices[0].Message.Content), nil
}
