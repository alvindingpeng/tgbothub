package skills

// Currency 汇率查询技能
// 功能: 查询法币汇率和加密货币价格
// 类别: engagement
// 命令: rate (user), rate_set (admin), rate_crypto (user)

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/telegrambothub/backend/internal/database"
	telebot "gopkg.in/telebot.v3"
)

// Currency 汇率查询技能
type Currency struct{}

var currencyClient = &http.Client{Timeout: 10 * time.Second}

// ============ API 响应结构 ============

// exchangeRateResponse open.er-api.com 响应
type exchangeRateResponse struct {
	Result string             `json:"result"`
	Rates  map[string]float64 `json:"rates"`
}

// cryptoPriceResponse CoinGecko 响应
type cryptoPriceResponse map[string]struct {
	USD float64 `json:"usd"`
	CNY float64 `json:"cny"`
}

func (s *Currency) Manifest() SkillManifest {
	return SkillManifest{
		ID:          "currency",
		Name:        "汇率查询",
		Description: "查询法币汇率与加密货币价格 · 免费API · 无需密钥",
		Category:    "engagement",
		Icon:        "dollar-sign",
		Tier:        "free",
		Version:     "1.0.0",
		ConfigSchema: []ConfigField{
			{Key: "default_base", Label: "默认基准货币", Type: "text", Default: "USD",
				Hint: "默认的基准货币代码", Placeholder: "USD"},
			{Key: "default_target", Label: "默认目标货币", Type: "text", Default: "CNY",
				Hint: "默认的目标货币代码", Placeholder: "CNY"},
		},
	}
}

func (s *Currency) Priority() int { return 5 }

func (s *Currency) Commands() []SkillCommand {
	return []SkillCommand{
		{Name: "rate", Description: "查询汇率 /rate [金额] [from] [to]", AdminOnly: false, Handler: s.handleRate,
			Usage:    "/rate [金额] [源货币] [目标货币]",
			Examples: []string{"/rate 100 USD CNY", "/rate USD CNY"}},
		{Name: "rate_set", Description: "设置默认货币对 /rate_set <base> <target>", AdminOnly: true, Handler: s.handleSetPair,
			Usage:    "/rate_set <基准货币> <目标货币>",
			Examples: []string{"/rate_set USD CNY"}},
		{Name: "rate_crypto", Description: "查询加密货币价格 /rate_crypto [coin]", AdminOnly: false, Handler: s.handleCrypto,
			Usage:    "/rate_crypto [币种]",
			Examples: []string{"/rate_crypto ethereum", "/rate_crypto"}},
	}
}

// ============ 事件处理 ============

func (s *Currency) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *Currency) HandleCallback(ctx SkillContext, cb *telebot.Callback) error {
	return nil
}

func (s *Currency) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *Currency) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

// ============ 命令处理器 ============

func (s *Currency) handleRate(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)
	args := strings.Fields(msg.Text)

	amount := 1.0
	fromCurrency := getStringConfig(skillCtx.Config, "default_base", "USD")
	toCurrency := getStringConfig(skillCtx.Config, "default_target", "CNY")

	switch len(args) {
	case 1:
		// /rate — 使用默认值
	case 2:
		// /rate <amount> or /rate <from>
		if n, err := parseFloat(args[1]); err == nil {
			amount = n
		} else {
			fromCurrency = strings.ToUpper(args[1])
		}
	case 3:
		// /rate <from> <to>
		fromCurrency = strings.ToUpper(args[1])
		toCurrency = strings.ToUpper(args[2])
	case 4:
		// /rate <amount> <from> <to>
		if n, err := parseFloat(args[1]); err == nil {
			amount = n
		}
		fromCurrency = strings.ToUpper(args[2])
		toCurrency = strings.ToUpper(args[3])
	default:
		return c.Reply("用法: `/rate [金额] [源货币] [目标货币]`\n示例:\n`/rate`\n`/rate 100 USD CNY`", &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	fromCurrency = strings.ToUpper(fromCurrency)
	toCurrency = strings.ToUpper(toCurrency)

	// 获取汇率
	rates, err := s.getExchangeRates(fromCurrency)
	if err != nil {
		return c.Reply("⚠️ 获取汇率失败: " + err.Error())
	}

	rate, ok := rates[toCurrency]
	if !ok {
		return c.Reply(fmt.Sprintf("⚠️ 未找到 %s → %s 的汇率", fromCurrency, toCurrency))
	}

	converted := amount * rate
	fromSymbol := currencySymbol(fromCurrency)
	toSymbol := currencySymbol(toCurrency)

	text := fmt.Sprintf("💱 *汇率查询*\n\n"+
		"💰 %s%.2f %s = *%s%.2f %s*\n"+
		"📊 1 %s = *%.4f %s*",
		fromSymbol, amount, fromCurrency,
		toSymbol, converted, toCurrency,
		fromCurrency, rate, toCurrency,
	)

	return c.Reply(text, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *Currency) handleSetPair(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}
	if !isAdmin(c) {
		return c.Reply("⚠️ 仅管理员可使用此命令")
	}

	args := strings.Fields(msg.Text)
	if len(args) < 3 {
		return c.Reply("用法: /rate_set <基准货币> <目标货币>\n示例: /rate_set USD CNY")
	}

	base := strings.ToUpper(args[1])
	target := strings.ToUpper(args[2])

	if err := s.updateConfig(c, "default_base", base); err != nil {
		return c.Reply("⚠️ 更新失败，请稍后重试")
	}
	if err := s.updateConfig(c, "default_target", target); err != nil {
		return c.Reply("⚠️ 更新失败，请稍后重试")
	}

	return c.Reply(fmt.Sprintf("✅ 默认货币对已设为: %s → %s", base, target))
}

func (s *Currency) handleCrypto(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	args := strings.Fields(msg.Text)
	coin := "bitcoin"
	if len(args) >= 2 {
		coin = strings.ToLower(strings.Join(args[1:], " "))
	}

	// 调用 CoinGecko API
	apiURL := fmt.Sprintf(
		"https://api.coingecko.com/api/v3/simple/price?ids=%s&vs_currencies=usd,cny",
		coin,
	)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, apiURL, nil)
	if err != nil {
		return c.Reply("⚠️ 请求创建失败")
	}
	req.Header.Set("Accept", "application/json")

	resp, err := currencyClient.Do(req)
	if err != nil {
		return c.Reply("⚠️ 请求失败: " + err.Error())
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return c.Reply(fmt.Sprintf("⚠️ API返回错误: %d", resp.StatusCode))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return c.Reply("⚠️ 读取响应失败")
	}

	var result cryptoPriceResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return c.Reply("⚠️ 解析响应失败")
	}

	coinData, ok := result[coin]
	if !ok {
		return c.Reply(fmt.Sprintf("⚠️ 未找到加密货币: %s", coin))
	}

	text := fmt.Sprintf("₿ *加密货币价格*\n\n"+
		"🪙 %s\n"+
		"💵 USD: *$%.2f*\n"+
		"🇨🇳 CNY: *¥%.2f*",
		escapeMarkdown(coin),
		coinData.USD,
		coinData.CNY,
	)

	return c.Reply(text, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

// ============ API 调用 ============

// getExchangeRates 调用 open.er-api.com 获取汇率
func (s *Currency) getExchangeRates(base string) (map[string]float64, error) {
	apiURL := fmt.Sprintf("https://open.er-api.com/v6/latest/%s", strings.ToUpper(base))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, fmt.Errorf("请求创建失败")
	}

	resp, err := currencyClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求失败")
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API返回错误: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取响应失败")
	}

	var result exchangeRateResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("解析响应失败")
	}

	if result.Result != "success" {
		return nil, fmt.Errorf("API返回非成功状态")
	}

	return result.Rates, nil
}

// ============ 辅助函数 ============

// currencySymbol 返回货币符号
func currencySymbol(code string) string {
	symbols := map[string]string{
		"USD": "$",
		"CNY": "¥",
		"EUR": "€",
		"GBP": "£",
		"JPY": "¥",
		"KRW": "₩",
		"RUB": "₽",
		"INR": "₹",
		"BRL": "R$",
		"TRY": "₺",
		"THB": "฿",
		"UAH": "₴",
		"VND": "₫",
		"PHP": "₱",
		"ILS": "₪",
	}
	if sym, ok := symbols[strings.ToUpper(code)]; ok {
		return sym
	}
	return ""
}

// parseFloat 解析浮点数
func parseFloat(s string) (float64, error) {
	var f float64
	_, err := fmt.Sscanf(s, "%f", &f)
	return f, err
}

// ============ 配置辅助 ============

func (s *Currency) updateConfig(c telebot.Context, key string, value interface{}) error {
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
		 WHERE bot_id = $2 AND chat_id = $3 AND skill_id = 'currency'`,
		configJSON, botID, chatID)
	return err
}

func (s *Currency) loadConfigFromDB(c telebot.Context) map[string]interface{} {
	config := map[string]interface{}{
		"default_base":   "USD",
		"default_target": "CNY",
	}

	botID, chatID := s.getBotAndChatID(c)
	if botID == "" {
		return config
	}

	var configJSON []byte
	err := database.Pool.QueryRow(context.Background(),
		`SELECT config FROM skill_instances
		 WHERE bot_id = $1 AND chat_id = $2 AND skill_id = 'currency'`,
		botID, chatID).Scan(&configJSON)
	if err == nil && configJSON != nil {
		_ = json.Unmarshal(configJSON, &config)
	}

	return config
}

func (s *Currency) getBotAndChatID(c telebot.Context) (string, int64) {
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
