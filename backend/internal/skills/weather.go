package skills

// Weather 天气查询技能
// 功能: 使用 Open-Meteo 免费 API 查询天气和预报
// 类别: engagement
// 命令: weather (user), weather_set (admin), weather_forecast (user)

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/telegrambothub/backend/internal/database"
	telebot "gopkg.in/telebot.v3"
)

// Weather 天气查询技能
type Weather struct{}

var weatherClient = &http.Client{Timeout: 10 * time.Second}

// ============ API 响应结构 ============

// geocodingResponse Open-Meteo Geocoding API 响应
type geocodingResponse struct {
	Results []geoResult `json:"results"`
}

type geoResult struct {
	Name      string  `json:"name"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Country   string  `json:"country"`
}

// weatherResponse Open-Meteo Forecast API 响应
type weatherResponse struct {
	Current struct {
		Temperature float64 `json:"temperature_2m"`
		Humidity    float64 `json:"relative_humidity_2m"`
		WindSpeed   float64 `json:"wind_speed_10m"`
		WeatherCode int     `json:"weather_code"`
	} `json:"current"`
	Daily struct {
		WeatherCode []int     `json:"weather_code"`
		TempMax     []float64 `json:"temperature_2m_max"`
		TempMin     []float64 `json:"temperature_2m_min"`
		Time        []string  `json:"time"`
	} `json:"daily"`
}

func (s *Weather) Manifest() SkillManifest {
	return SkillManifest{
		ID:          "weather",
		Name:        "天气查询",
		Description: "查询实时天气与3天预报 · Open-Meteo免费API · 无需密钥",
		Category:    "engagement",
		Icon:        "cloud-sun",
		Tier:        "free",
		Version:     "1.0.0",
		ConfigSchema: []ConfigField{
			{Key: "default_city", Label: "默认城市", Type: "text", Default: "Beijing",
				Hint: "未指定城市时使用的默认城市", Placeholder: "Beijing"},
			{Key: "units", Label: "温度单位", Type: "select", Default: "metric",
				Options: []ConfigOption{
					{Label: "公制 (°C)", Value: "metric"},
					{Label: "英制 (°F)", Value: "imperial"},
				},
				Hint: "温度和风速显示单位"},
		},
	}
}

func (s *Weather) Priority() int { return 5 }

func (s *Weather) Commands() []SkillCommand {
	return []SkillCommand{
		{Name: "weather", Description: "查询当前天气 /weather [城市]", AdminOnly: false, Handler: s.handleWeather,
			Usage:    "/weather [城市]",
			Examples: []string{"/weather 上海", "/weather"}},
		{Name: "weather_set", Description: "设置默认城市 /weather_set <城市>", AdminOnly: true, Handler: s.handleSetCity,
			Usage:    "/weather_set <城市>",
			Examples: []string{"/weather_set 上海"}},
		{Name: "weather_forecast", Description: "查询3天预报 /weather_forecast [城市]", AdminOnly: false, Handler: s.handleForecast,
			Usage:    "/weather_forecast [城市]",
			Examples: []string{"/weather_forecast 北京", "/weather_forecast"}},
	}
}

// ============ 事件处理 ============

func (s *Weather) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *Weather) HandleCallback(ctx SkillContext, cb *telebot.Callback) error {
	return nil
}

func (s *Weather) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *Weather) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

// ============ 命令处理器 ============

func (s *Weather) handleWeather(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)

	city := ""
	args := strings.Fields(msg.Text)
	if len(args) >= 2 {
		city = strings.Join(args[1:], " ")
	}
	if city == "" {
		city = getStringConfig(skillCtx.Config, "default_city", "Beijing")
	}

	// 获取经纬度
	geo, err := s.geocode(city)
	if err != nil {
		return c.Reply("⚠️ 无法找到城市: " + err.Error())
	}

	// 获取天气
	units := getStringConfig(skillCtx.Config, "units", "metric")
	w, err := s.getWeather(geo.Latitude, geo.Longitude, units)
	if err != nil {
		return c.Reply("⚠️ 获取天气失败: " + err.Error())
	}

	emoji, desc := weatherCodeToEmoji(w.Current.WeatherCode)
	tempUnit := "°C"
	windUnit := "km/h"
	if units == "imperial" {
		tempUnit = "°F"
		windUnit = "mph"
	}

	text := fmt.Sprintf("🌤 *%s 天气*\n\n"+
		"%s %s\n"+
		"🌡 温度: *%.1f%s*\n"+
		"💧 湿度: *%.0f%%*\n"+
		"💨 风速: *%.1f %s*",
		escapeMarkdown(geo.Name),
		emoji, desc,
		w.Current.Temperature, tempUnit,
		w.Current.Humidity,
		w.Current.WindSpeed, windUnit,
	)

	return c.Reply(text, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *Weather) handleForecast(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)

	city := ""
	args := strings.Fields(msg.Text)
	if len(args) >= 2 {
		city = strings.Join(args[1:], " ")
	}
	if city == "" {
		city = getStringConfig(skillCtx.Config, "default_city", "Beijing")
	}

	geo, err := s.geocode(city)
	if err != nil {
		return c.Reply("⚠️ 无法找到城市: " + err.Error())
	}

	units := getStringConfig(skillCtx.Config, "units", "metric")
	w, err := s.getWeather(geo.Latitude, geo.Longitude, units)
	if err != nil {
		return c.Reply("⚠️ 获取预报失败: " + err.Error())
	}

	tempUnit := "°C"
	if units == "imperial" {
		tempUnit = "°F"
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("📅 *%s 3天预报*\n\n", escapeMarkdown(geo.Name)))

	for i := 0; i < len(w.Daily.Time) && i < 3; i++ {
		emoji, desc := weatherCodeToEmoji(w.Daily.WeatherCode[i])
		dayLabel := w.Daily.Time[i]
		if i == 0 {
			dayLabel = "今天"
		} else if i == 1 {
			dayLabel = "明天"
		} else if i == 2 {
			dayLabel = "后天"
		}
		sb.WriteString(fmt.Sprintf("%s %s %s\n🌡 %.1f%s ~ %.1f%s\n\n",
			dayLabel, emoji, desc,
			w.Daily.TempMin[i], tempUnit,
			w.Daily.TempMax[i], tempUnit,
		))
	}

	return c.Reply(sb.String(), &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *Weather) handleSetCity(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}
	if !isAdmin(c) {
		return c.Reply("⚠️ 仅管理员可使用此命令")
	}

	args := strings.Fields(msg.Text)
	if len(args) < 2 {
		return c.Reply("用法: /weather_set <城市>\n示例: /weather_set Shanghai")
	}

	city := strings.Join(args[1:], " ")

	if err := s.updateConfig(c, "default_city", city); err != nil {
		return c.Reply("⚠️ 更新失败，请稍后重试")
	}

	return c.Reply(fmt.Sprintf("✅ 默认城市已设为: %s", city))
}

// ============ API 调用 ============

// geocode 调用 Open-Meteo Geocoding API 获取城市经纬度
func (s *Weather) geocode(city string) (*geoResult, error) {
	apiURL := fmt.Sprintf(
		"https://geocoding-api.open-meteo.com/v1/search?name=%s&count=1&language=zh",
		url.QueryEscape(city),
	)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, fmt.Errorf("请求创建失败")
	}

	resp, err := weatherClient.Do(req)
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

	var result geocodingResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("解析响应失败")
	}

	if len(result.Results) == 0 {
		return nil, fmt.Errorf("未找到城市: %s", city)
	}

	return &result.Results[0], nil
}

// getWeather 调用 Open-Meteo Forecast API 获取天气数据
func (s *Weather) getWeather(lat, lon float64, units string) (*weatherResponse, error) {
	tempUnit := "celsius"
	windUnit := "kmh"
	if units == "imperial" {
		tempUnit = "fahrenheit"
		windUnit = "mph"
	}

	apiURL := fmt.Sprintf(
		"https://api.open-meteo.com/v1/forecast?latitude=%f&longitude=%f"+
			"&current=temperature_2m,relative_humidity_2m,wind_speed_10m,weather_code"+
			"&daily=weather_code,temperature_2m_max,temperature_2m_min"+
			"&timezone=auto&forecast_days=3&temperature_unit=%s&wind_speed_unit=%s",
		lat, lon, tempUnit, windUnit,
	)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, fmt.Errorf("请求创建失败")
	}

	resp, err := weatherClient.Do(req)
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

	var result weatherResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("解析响应失败")
	}

	return &result, nil
}

// ============ 配置辅助 ============

func (s *Weather) updateConfig(c telebot.Context, key string, value interface{}) error {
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
		 WHERE bot_id = $2 AND chat_id = $3 AND skill_id = 'weather'`,
		configJSON, botID, chatID)
	return err
}

func (s *Weather) loadConfigFromDB(c telebot.Context) map[string]interface{} {
	config := map[string]interface{}{
		"default_city": "Beijing",
		"units":        "metric",
	}

	botID, chatID := s.getBotAndChatID(c)
	if botID == "" {
		return config
	}

	var configJSON []byte
	err := database.Pool.QueryRow(context.Background(),
		`SELECT config FROM skill_instances
		 WHERE bot_id = $1 AND chat_id = $2 AND skill_id = 'weather'`,
		botID, chatID).Scan(&configJSON)
	if err == nil && configJSON != nil {
		_ = json.Unmarshal(configJSON, &config)
	}

	return config
}

func (s *Weather) getBotAndChatID(c telebot.Context) (string, int64) {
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

// ============ 辅助函数 ============

// weatherCodeToEmoji 将 WMO weather_code 映射为 emoji + 中文描述
func weatherCodeToEmoji(code int) (emoji, desc string) {
	switch {
	case code == 0:
		return "☀️", "晴"
	case code >= 1 && code <= 3:
		return "⛅", "多云"
	case code >= 45 && code <= 48:
		return "🌫️", "雾"
	case code >= 51 && code <= 67:
		return "🌧️", "雨"
	case code >= 71 && code <= 77:
		return "❄️", "雪"
	case code >= 80 && code <= 82:
		return "🌦️", "阵雨"
	case code >= 95 && code <= 99:
		return "⛈️", "雷暴"
	default:
		return "🌡", "未知"
	}
}
