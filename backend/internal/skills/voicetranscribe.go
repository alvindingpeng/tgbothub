package skills

// VoiceTranscribe 语音转文字技能
// 功能: 自动将群内语音消息转录为文字
// 类别: advanced
// 命令: vt_status (user), vt_toggle (admin), vt_set (admin)

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/telegrambothub/backend/internal/database"
	telebot "gopkg.in/telebot.v3"
)

// VoiceTranscribe 语音转文字技能
type VoiceTranscribe struct{}

func (s *VoiceTranscribe) Manifest() SkillManifest {
	return SkillManifest{
		ID:          "voice-transcribe",
		Name:        "语音转文字",
		Description: "自动将语音消息转录为文字 · 支持 Whisper API",
		Category:    "advanced",
		Icon:        "mic",
		Tier:        "free",
		Version:     "1.0.0",
		ConfigSchema: []ConfigField{
			{Key: "api_url", Label: "API 地址", Type: "text",
				Default: "https://api.openai.com/v1/audio/transcriptions",
				Hint:    "Whisper API 的端点地址"},
			{Key: "api_key", Label: "API Key", Type: "text", Default: "",
				Placeholder: "sk-...", Hint: "OpenAI API 密钥"},
			{Key: "model", Label: "模型", Type: "select", Default: "whisper-1",
				Options: []ConfigOption{
					{Label: "Whisper-1", Value: "whisper-1"},
					{Label: "Large-v3", Value: "large-v3"},
				}, Hint: "使用的转录模型"},
			{Key: "language", Label: "语言", Type: "text", Default: "zh",
				Hint: "音频语言代码 (zh=中文, en=英文, 留空=自动检测)"},
			{Key: "auto_transcribe", Label: "自动转录", Type: "toggle", Default: true,
				Hint: "开启后收到语音消息自动转录"},
		},
	}
}

func (s *VoiceTranscribe) Priority() int { return 5 }

func (s *VoiceTranscribe) Commands() []SkillCommand {
	return []SkillCommand{
		{Name: "vt_status", Description: "查看转录配置状态", AdminOnly: false, Handler: s.handleStatus,
			Usage:    "/vt_status",
			Examples: []string{"/vt_status"}},
		{Name: "vt_toggle", Description: "开关自动转录 on/off", AdminOnly: true, Handler: s.handleToggle,
			Usage:    "/vt_toggle <on|off>",
			Examples: []string{"/vt_toggle on"}},
		{Name: "vt_set", Description: "设置 API Key", AdminOnly: true, Handler: s.handleSetKey,
			Usage:    "/vt_set <API Key>",
			Examples: []string{"/vt_set sk-xxxxxxxx"}},
	}
}

// ============ 消息处理 ============

func (s *VoiceTranscribe) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	if msg == nil || msg.Chat == nil || msg.Voice == nil {
		return nil
	}

	// 检查是否启用自动转录
	autoTranscribe := getBoolConfig(ctx.Config, "auto_transcribe", true)
	if !autoTranscribe {
		return nil
	}

	// 检查 API Key 是否已配置
	apiKey := getStringConfig(ctx.Config, "api_key", "")
	if apiKey == "" {
		return nil
	}

	if ctx.Bot == nil {
		return nil
	}

	// 下载语音文件
	file, err := ctx.Bot.FileByID(msg.Voice.FileID)
	if err != nil {
		return nil
	}

	tmpFile, err := os.CreateTemp("", "voice_*.ogg")
	if err != nil {
		return nil
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)
	tmpFile.Close()

	if err := ctx.Bot.Download(&file, tmpPath); err != nil {
		return nil
	}

	// 调用转录 API
	text, err := s.transcribe(ctx.Config, tmpPath)
	if err != nil {
		ctx.Bot.Send(msg.Chat, "⚠️ 语音转录失败: "+err.Error())
		return nil
	}

	if text == "" {
		return nil
	}

	reply := fmt.Sprintf("🎤 *语音转文字*\n\n%s", escapeMarkdown(text))
	_, _ = ctx.Bot.Send(msg.Chat, reply, &telebot.SendOptions{
		ParseMode: telebot.ModeMarkdown,
		ReplyTo:   msg,
	})

	if ctx.Logger != nil {
		ctx.Logger("transcribed", "voice-transcribe", fmt.Sprintf("语音消息已转录 (%d 字)", len(text)))
	}

	return nil
}

func (s *VoiceTranscribe) HandleCallback(ctx SkillContext, cb *telebot.Callback) error {
	return nil
}

func (s *VoiceTranscribe) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *VoiceTranscribe) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

// ============ 核心转录逻辑 ============

// whisperResponse 是 OpenAI Whisper API 的响应结构
type whisperResponse struct {
	Text  string `json:"text"`
	Error struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error"`
}

// transcribe 调用 Whisper API 进行语音转录
func (s *VoiceTranscribe) transcribe(config map[string]interface{}, filePath string) (string, error) {
	apiURL := getStringConfig(config, "api_url", "https://api.openai.com/v1/audio/transcriptions")
	apiKey := getStringConfig(config, "api_key", "")
	model := getStringConfig(config, "model", "whisper-1")
	language := getStringConfig(config, "language", "zh")

	if apiKey == "" {
		return "", fmt.Errorf("API Key 未配置")
	}

	file, err := os.Open(filePath)
	if err != nil {
		return "", fmt.Errorf("打开文件失败: %w", err)
	}
	defer file.Close()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	// 写入 model 字段
	if err := writer.WriteField("model", model); err != nil {
		return "", err
	}

	// 写入 language 字段（非空时）
	if language != "" {
		if err := writer.WriteField("language", language); err != nil {
			return "", err
		}
	}

	// 写入文件
	part, err := writer.CreateFormFile("file", filepath.Base(filePath))
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(part, file); err != nil {
		return "", err
	}

	writer.Close()

	req, err := http.NewRequest("POST", apiURL, &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+apiKey)

	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		var errResp whisperResponse
		if err := json.Unmarshal(respBody, &errResp); err == nil && errResp.Error.Message != "" {
			return "", fmt.Errorf("API 错误: %s", errResp.Error.Message)
		}
		return "", fmt.Errorf("API 返回状态码 %d", resp.StatusCode)
	}

	var result whisperResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", fmt.Errorf("解析响应失败: %w", err)
	}

	return strings.TrimSpace(result.Text), nil
}

// ============ 命令处理器 ============

func (s *VoiceTranscribe) handleStatus(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)
	autoTranscribe := getBoolConfig(skillCtx.Config, "auto_transcribe", true)
	model := getStringConfig(skillCtx.Config, "model", "whisper-1")
	language := getStringConfig(skillCtx.Config, "language", "zh")
	apiKey := getStringConfig(skillCtx.Config, "api_key", "")

	keyStatus := "❌ 未配置"
	if apiKey != "" {
		keyStatus = "✅ 已配置"
	}

	text := fmt.Sprintf(
		"🎤 *语音转文字配置*\n\n"+
			"🔄 自动转录: *%s*\n"+
			"🤖 模型: *%s*\n"+
			"🌍 语言: *%s*\n"+
			"🔑 API Key: *%s*",
		boolToOnOff(autoTranscribe),
		escapeMarkdown(model),
		escapeMarkdown(language),
		keyStatus,
	)

	return c.Reply(text, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *VoiceTranscribe) handleToggle(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}
	if !isAdmin(c) {
		return c.Reply("⚠️ 仅管理员可使用此命令")
	}

	args := strings.Fields(msg.Text)
	if len(args) < 2 || (args[1] != "on" && args[1] != "off") {
		return c.Reply("用法: /vt_toggle on/off")
	}

	value := args[1] == "on"
	if err := s.updateConfig(c, "auto_transcribe", value); err != nil {
		return c.Reply("⚠️ 更新失败，请稍后重试")
	}

	return c.Reply(fmt.Sprintf("✅ 自动转录已%s", boolToOnOff(value)))
}

func (s *VoiceTranscribe) handleSetKey(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}
	if !isAdmin(c) {
		return c.Reply("⚠️ 仅管理员可使用此命令")
	}

	args := strings.Fields(msg.Text)
	if len(args) < 2 {
		return c.Reply("用法: /vt_set <API Key>")
	}

	key := args[1]
	if err := s.updateConfig(c, "api_key", key); err != nil {
		return c.Reply("⚠️ 更新失败，请稍后重试")
	}

	// 不回显完整 key，防止泄露
	masked := key
	if len(masked) > 8 {
		masked = masked[:4] + "..." + masked[len(masked)-4:]
	}

	return c.Reply(fmt.Sprintf("✅ API Key 已设置: %s", masked))
}

// ============ 配置辅助 ============

func (s *VoiceTranscribe) updateConfig(c telebot.Context, key string, value interface{}) error {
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
		 WHERE bot_id = $2 AND chat_id = $3 AND skill_id = 'voice-transcribe'`,
		configJSON, botID, chatID)
	return err
}

func (s *VoiceTranscribe) loadConfigFromDB(c telebot.Context) map[string]interface{} {
	botID, chatID := s.getBotAndChatID(c)

	config := map[string]interface{}{
		"api_url":         "https://api.openai.com/v1/audio/transcriptions",
		"api_key":         "",
		"model":           "whisper-1",
		"language":        "zh",
		"auto_transcribe": true,
	}

	if botID == "" {
		return config
	}

	var configJSON []byte
	err := database.Pool.QueryRow(context.Background(),
		`SELECT config FROM skill_instances
		 WHERE bot_id = $1 AND chat_id = $2 AND skill_id = 'voice-transcribe'`,
		botID, chatID).Scan(&configJSON)
	if err == nil && configJSON != nil {
		_ = json.Unmarshal(configJSON, &config)
	}

	return config
}

func (s *VoiceTranscribe) getBotAndChatID(c telebot.Context) (string, int64) {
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
