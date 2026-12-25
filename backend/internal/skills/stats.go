package skills

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	telebot "gopkg.in/telebot.v3"
)

// ============ STATS 群统计技能 ============

// Stats 群统计 - 活跃度趋势 · 发言排行 · 时段热力图
type Stats struct{}

func (s *Stats) Manifest() SkillManifest {
	return SkillManifest{
		ID:          "stats",
		Name:        "群统计",
		Description: "活跃度趋势 · 发言排行 · 时段热力图 · 数据可视化",
		Category:    "analytics",
		Icon:        "chart-bar",
		Tier:        "free",
		Version:     "1.0.0",
		ConfigSchema: []ConfigField{
			{Key: "track_messages", Label: "追踪消息", Type: "toggle", Default: true, Hint: "记录每条消息用于统计分析"},
			{Key: "top_n", Label: "排行榜人数", Type: "number", Default: 10, Min: intPtr(3), Max: intPtr(50), Hint: "发言排行显示前N名"},
			{Key: "heatmap_hours", Label: "热力图时段", Type: "number", Default: 24, Min: intPtr(1), Max: intPtr(168), Hint: "热力图统计的时间范围（小时）"},
		},
	}
}

func (s *Stats) Priority() int { return 5 }

func (s *Stats) Commands() []SkillCommand {
	return []SkillCommand{
		{Name: "stats_overview", Description: "查看群统计概览", AdminOnly: false, Handler: s.handleStats,
			Usage:    "/stats_overview",
			Examples: []string{"/stats_overview"}},
		{Name: "stats_top", Description: "查看发言排行榜", AdminOnly: false, Handler: s.handleTop,
			Usage:    "/stats_top",
			Examples: []string{"/stats_top"}},
		{Name: "stats_me", Description: "查看我的发言统计", AdminOnly: false, Handler: s.handleMe,
			Usage:    "/stats_me",
			Examples: []string{"/stats_me"}},
		{Name: "stats_heatmap", Description: "查看时段热力图", AdminOnly: false, Handler: s.handleHeatmap,
			Usage:    "/stats_heatmap",
			Examples: []string{"/stats_heatmap"}},
		{Name: "stats_status", Description: "查看统计追踪状态", AdminOnly: false, Handler: s.handleStatus,
			Usage:    "/stats_status",
			Examples: []string{"/stats_status"}},
	}
}

// ============ 消息处理（记录统计数据） ============

func (s *Stats) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	enabled := getBoolConfig(ctx.Config, "track_messages", true)
	if !enabled {
		return nil
	}

	bg := context.Background()
	now := time.Now()
	dateKey := now.Format("2006-01-02")
	hour := now.Hour()
	userID := strconv.FormatInt(msg.Sender.ID, 10)
	chatID := strconv.FormatInt(ctx.ChatID, 10)
	prefix := fmt.Sprintf("stats:%s:%s", ctx.BotID, chatID)

	pipe := ctx.Redis.Pipeline()

	// 总消息数
	pipe.Incr(bg, fmt.Sprintf("%s:total", prefix))

	// 今日消息数
	pipe.Incr(bg, fmt.Sprintf("%s:day:%s", prefix, dateKey))
	pipe.Expire(bg, fmt.Sprintf("%s:day:%s", prefix, dateKey), 7*24*time.Hour)

	// 用户发言数
	pipe.ZIncrBy(bg, fmt.Sprintf("%s:users", prefix), 1, userID)

	// 用户今日发言数
	pipe.ZIncrBy(bg, fmt.Sprintf("%s:users:day:%s", prefix, dateKey), 1, userID)
	pipe.Expire(bg, fmt.Sprintf("%s:users:day:%s", prefix, dateKey), 7*24*time.Hour)

	// 时段统计（小时粒度）
	pipe.ZIncrBy(bg, fmt.Sprintf("%s:hours:day:%s", prefix, dateKey), 1, strconv.Itoa(hour))
	pipe.Expire(bg, fmt.Sprintf("%s:hours:day:%s", prefix, dateKey), 7*24*time.Hour)

	// 最近活跃用户（留存最近7天）
	pipe.ZAdd(bg, fmt.Sprintf("%s:active", prefix), redis.Z{
		Score:  float64(now.Unix()),
		Member: userID,
	})

	if _, err := pipe.Exec(bg); err != nil {
		return fmt.Errorf("stats record: %w", err)
	}

	return nil
}

func (s *Stats) HandleCallback(ctx SkillContext, cb *telebot.Callback) error    { return nil }
func (s *Stats) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error  { return nil }
func (s *Stats) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error { return nil }

// ============ 命令处理 ============

func (s *Stats) handleStats(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}
	if !isAdmin(c) {
		return c.Reply("⚠️ 仅管理员可使用此命令")
	}

	ctx := c.Get("skill_ctx")
	skillCtx, _ := ctx.(SkillContext)
	chatID := strconv.FormatInt(msg.Chat.ID, 10)
	prefix := fmt.Sprintf("stats:%s:%s", skillCtx.BotID, chatID)

	today := time.Now().Format("2006-01-02")
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")

	total, _ := skillCtx.Redis.Get(context.Background(), fmt.Sprintf("%s:total", prefix)).Result()
	todayCount, _ := skillCtx.Redis.Get(context.Background(), fmt.Sprintf("%s:day:%s", prefix, today)).Result()
	yesterdayCount, _ := skillCtx.Redis.Get(context.Background(), fmt.Sprintf("%s:day:%s", prefix, yesterday)).Result()
	activeUsers, _ := skillCtx.Redis.ZCard(context.Background(), fmt.Sprintf("%s:active", prefix)).Result()

	totalN, _ := strconv.Atoi(total)
	todayN, _ := strconv.Atoi(todayCount)
	yesterdayN, _ := strconv.Atoi(yesterdayCount)

	trend := "→"
	if todayN > yesterdayN {
		trend = "📈"
	} else if todayN < yesterdayN {
		trend = "📉"
	}

	text := fmt.Sprintf(
		"📊 *群统计概览*\n\n"+
			"💬 总消息数: *%s*\n"+
			"📅 今日消息: *%s* %s\n"+
			"��� 昨日消息: *%s*\n"+
			"👥 活跃用户: *%d*\n\n"+
			"使用 /stats_top 查看发言排行\n"+
			"使用 /stats_heatmap 查看时段热力图",
		formatCount(totalN),
		formatCount(todayN),
		trend,
		formatCount(yesterdayN),
		activeUsers,
	)

	return c.Reply(text, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *Stats) handleTop(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	ctx := c.Get("skill_ctx")
	skillCtx, _ := ctx.(SkillContext)
	chatID := strconv.FormatInt(msg.Chat.ID, 10)
	prefix := fmt.Sprintf("stats:%s:%s", skillCtx.BotID, chatID)

	topN := getIntConfig(skillCtx.Config, "top_n", 10)

	results, err := skillCtx.Redis.ZRevRangeWithScores(context.Background(), fmt.Sprintf("%s:users", prefix), 0, int64(topN-1)).Result()
	if err != nil || len(results) == 0 {
		return c.Reply("📊 暂无发言数据")
	}

	var sb strings.Builder
	sb.WriteString("🏆 *发言排行榜 (Top ")
	sb.WriteString(strconv.Itoa(topN))
	sb.WriteString(")*\n\n")

	for i, z := range results {
		emoji := ""
		switch i {
		case 0:
			emoji = "🥇"
		case 1:
			emoji = "🥈"
		case 2:
			emoji = "🥉"
		default:
			emoji = fmt.Sprintf("%d.", i+1)
		}

		// 获取用户显示名
		userID, _ := strconv.ParseInt(z.Member.(string), 10, 64)
		displayName := s.getUserDisplayName(c, userID)

		sb.WriteString(fmt.Sprintf("%s *%s* — %d 条消息\n", emoji, displayName, int(z.Score)))
	}

	return c.Reply(sb.String(), &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *Stats) handleMe(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	ctx := c.Get("skill_ctx")
	skillCtx, _ := ctx.(SkillContext)
	chatID := strconv.FormatInt(msg.Chat.ID, 10)
	prefix := fmt.Sprintf("stats:%s:%s", skillCtx.BotID, chatID)
	userID := strconv.FormatInt(msg.Sender.ID, 10)

	// 总发言
	score, _ := skillCtx.Redis.ZScore(context.Background(), fmt.Sprintf("%s:users", prefix), userID).Result()

	// 排名
	rank, _ := skillCtx.Redis.ZRevRank(context.Background(), fmt.Sprintf("%s:users", prefix), userID).Result()

	today := time.Now().Format("2006-01-02")
	todayScore, _ := skillCtx.Redis.ZScore(context.Background(), fmt.Sprintf("%s:users:day:%s", prefix, today), userID).Result()

	text := fmt.Sprintf(
		"📊 *我的发言统计*\n\n"+
			"💬 总发言: *%d* 条\n"+
			"🏅 总排名: *第 %d 名*\n"+
			"📅 今日发言: *%d* 条",
		int(score), rank+1, int(todayScore),
	)

	return c.Reply(text, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

// Aggregate by hour of day, including the current partial hour.
func heatmap(ctx context.Context, db *redis.Client, prefix string, now time.Time, hours int) ([24]float64, error) {
	var counts [24]float64
	pipe := db.Pipeline()
	var queries []*redis.FloatCmd
	var slots []int
	for i := 0; i < min(max(hours, 1), 168); i++ {
		at := now.Add(-time.Duration(i) * time.Hour)
		key := prefix + ":hours:day:" + at.Format("2006-01-02")
		queries = append(queries, pipe.ZScore(ctx, key, strconv.Itoa(at.Hour())))
		slots = append(slots, at.Hour())
	}
	if _, err := pipe.Exec(ctx); err != nil && err != redis.Nil {
		return counts, err
	}
	for i, q := range queries {
		if err := q.Err(); err != nil && err != redis.Nil {
			return counts, err
		}
		counts[slots[i]] += q.Val()
	}
	return counts, nil
}

func (s *Stats) handleHeatmap(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	ctx := c.Get("skill_ctx")
	skillCtx, _ := ctx.(SkillContext)
	chatID := strconv.FormatInt(msg.Chat.ID, 10)
	prefix := fmt.Sprintf("stats:%s:%s", skillCtx.BotID, chatID)

	hours := getIntConfig(skillCtx.Config, "heatmap_hours", 24)
	counts, err := heatmap(context.Background(), skillCtx.Redis, prefix, time.Now(), hours)
	if err != nil {
		return err
	}
	maxCount := 0.0
	for _, count := range counts {
		maxCount = max(maxCount, count)
	}
	if maxCount == 0 {
		return c.Reply("📊 暂无该时段数据")
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "🔥 *近 %d 小时时段热力图*\n\n", hours)
	sb.WriteString("```\n")
	for hour, count := range counts {
		// 生成柱状条
		barLen := 0
		if maxCount > 0 {
			barLen = int(count / maxCount * 20)
		}
		bar := strings.Repeat("█", barLen)
		if barLen == 0 && count > 0 {
			bar = "▏"
		}

		sb.WriteString(fmt.Sprintf("%02d:00 │ %s %d\n", hour, bar, int(count)))
	}
	sb.WriteString("```")

	return c.Reply(sb.String(), &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *Stats) handleStatus(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}
	if !isAdmin(c) {
		return c.Reply("⚠️ 仅管理员可使用此命令")
	}

	ctx := c.Get("skill_ctx")
	skillCtx, _ := ctx.(SkillContext)

	enabled := getBoolConfig(skillCtx.Config, "track_messages", true)
	topN := getIntConfig(skillCtx.Config, "top_n", 10)

	text := fmt.Sprintf(
		"📊 *统计追踪状态*\n\n"+
			"🔍 消息追踪: *%s*\n"+
			"��� 排行榜: *前 %d 名*\n"+
			"💾 数据保留: *7 天*",
		boolToStatus(enabled),
		topN,
	)

	return c.Reply(text, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

// ============ 辅助函数 ============

func (s *Stats) getUserDisplayName(c telebot.Context, userID int64) string {
	// 尝试从 chat member 获取
	chatMember, err := c.Bot().ChatMemberOf(c.Chat(), &telebot.User{ID: userID})
	if err == nil && chatMember != nil && chatMember.User != nil {
		name := chatMember.User.FirstName
		if chatMember.User.LastName != "" {
			name += " " + chatMember.User.LastName
		}
		if name != "" {
			return name
		}
		if chatMember.User.Username != "" {
			return "@" + chatMember.User.Username
		}
	}
	return fmt.Sprintf("用户%d", userID)
}

func formatCount(n int) string {
	if n >= 1000000 {
		return fmt.Sprintf("%.1fM", float64(n)/1000000)
	}
	if n >= 1000 {
		return fmt.Sprintf("%.1fK", float64(n)/1000)
	}
	return strconv.Itoa(n)
}

func boolToStatus(b bool) string {
	if b {
		return "✅ 已开启"
	}
	return "⛔ 已关闭"
}

// getBoolConfig 从配置中安全获取布尔值
func getBoolConfig(config map[string]interface{}, key string, defaultVal bool) bool {
	if val, ok := config[key]; ok {
		switch v := val.(type) {
		case bool:
			return v
		case string:
			return v == "true" || v == "1"
		case float64:
			return v != 0
		}
	}
	return defaultVal
}

// getIntConfig 从配置中安全获取整数值
func getIntConfig(config map[string]interface{}, key string, defaultVal int) int {
	if val, ok := config[key]; ok {
		switch v := val.(type) {
		case float64:
			return int(v)
		case int:
			return v
		case string:
			if n, err := strconv.Atoi(v); err == nil {
				return n
			}
		}
	}
	return defaultVal
}

// isAdmin 检查发送者是否为管理员
func isAdmin(c telebot.Context) bool {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return false
	}

	admins, err := c.Bot().AdminsOf(msg.Chat)
	if err != nil {
		return false
	}

	for _, admin := range admins {
		if admin.User.ID == msg.Sender.ID {
			return true
		}
	}
	return false
}
