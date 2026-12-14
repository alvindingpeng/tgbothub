package skills

// RSSFeed RSS 订阅技能
// 功能: 订阅 RSS/Atom 源，定时检查新条目并推送到群组
// 类别: notification
// 命令: rss_add (admin), rss_remove (admin), rss_list (user), rss_check (admin)
//
// 持久化: 订阅以 PostgreSQL (rss_feeds 表) 为准，Redis 仅作读缓存。
// Redis 重启/丢失后首次访问会自动从数据库恢复缓存，订阅不再丢失。
// 调度: 由 bot-worker 内的独立调度器 (scheduler.go) 调用 TickCheck 主动扫描
// 到期的 RSS 订阅并推送，摆脱"惰性求值"对消息流量的依赖（P1-4）。

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	telebot "gopkg.in/telebot.v3"
)

// RSSFeed RSS 订阅技能
type RSSFeed struct{}

var rssClient = &http.Client{Timeout: 10 * time.Second}

// ============ RSS/Atom XML 结构 ============

// RSS 2.0 结构
type rssXML struct {
	XMLName xml.Name   `xml:"rss"`
	Channel rssChannel `xml:"channel"`
}

type rssChannel struct {
	Title string    `xml:"title"`
	Link  string    `xml:"link"`
	Items []rssItem `xml:"item"`
}

type rssItem struct {
	Title   string `xml:"title"`
	Link    string `xml:"link"`
	GUID    string `xml:"guid"`
	PubDate string `xml:"pubDate"`
}

// Atom 结构
type atomXML struct {
	XMLName xml.Name    `xml:"http://www.w3.org/2005/Atom feed"`
	Title   string      `xml:"title"`
	Entries []atomEntry `xml:"entry"`
}

type atomEntry struct {
	Title   string `xml:"title"`
	Link    string `xml:"link"`
	ID      string `xml:"id"`
	Updated string `xml:"updated"`
}

// rssSubscription 订阅信息（同时存于 PG 与 Redis 缓存）
type rssSubscription struct {
	URL           string `json:"url"`
	Title         string `json:"title"`
	LastChecked   int64  `json:"last_checked"`
	LastEntryGUID string `json:"last_entry_guid"`
}

// rssFeedEntry 解析后的通用条目
type rssFeedEntry struct {
	Title string
	Link  string
	GUID  string
}

func (s *RSSFeed) Manifest() SkillManifest {
	return SkillManifest{
		ID:          "rss-feed",
		Name:        "RSS 订阅",
		Description: "订阅 RSS/Atom 源 · 自动推送新条目 · 支持手动检查",
		Category:    "notification",
		Icon:        "rss",
		Tier:        "free",
		Version:     "1.0.0",
		ConfigSchema: []ConfigField{
			{Key: "check_interval_minutes", Label: "检查间隔(分钟)", Type: "number", Default: 30,
				Min: intPtr(5), Max: intPtr(360), Hint: "自动检查 RSS 更新的间隔时间"},
			{Key: "max_feeds", Label: "最大订阅数", Type: "number", Default: 10,
				Min: intPtr(1), Max: intPtr(30), Hint: "每个群组最多可订阅的 RSS 源数量"},
			{Key: "item_template", Label: "推送模板(富文本)", Type: "richtext",
				Default: "<div style=\"font-family:'PingFang SC','Microsoft YaHei',sans-serif;padding:4px\"><div style=\"font-size:20px;font-weight:bold;color:#229ed9;margin-bottom:8px\">📢 {feed_title}</div><div style=\"font-size:16px;margin-bottom:6px\"><a href=\"{link}\">{title}</a></div></div>",
				Hint:    "支持 HTML 与变量 {feed_title} {title} {link}；保存为图片发送"},
		},
	}
}

func (s *RSSFeed) Priority() int { return 5 }

func (s *RSSFeed) Commands() []SkillCommand {
	return []SkillCommand{
		{Name: "rss_add", Description: "添加 RSS 订阅 /rss_add <url> [title]", AdminOnly: true, Handler: s.handleAdd,
			Usage:    "/rss_add <url> [标题]",
			Examples: []string{"/rss_add https://news.example.com/feed 每日新闻"}},
		{Name: "rss_remove", Description: "删除 RSS 订阅 /rss_remove <序号>", AdminOnly: true, Handler: s.handleRemove,
			Usage:    "/rss_remove <序号>",
			Examples: []string{"/rss_remove 1"}},
		{Name: "rss_list", Description: "查看所有 RSS 订阅", AdminOnly: false, Handler: s.handleList,
			Usage:    "/rss_list",
			Examples: []string{"/rss_list"}},
		{Name: "rss_check", Description: "手动检查所有 RSS 源", AdminOnly: true, Handler: s.handleCheck,
			Usage:    "/rss_check",
			Examples: []string{"/rss_check"}},
	}
}

// ============ 事件处理 ============

func (s *RSSFeed) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	if msg == nil || msg.Chat == nil || (ctx.Redis == nil && ctx.DB == nil) {
		return nil
	}
	// 惰性检查（活跃群组消息频繁，延迟极小）；调度器兜底不活跃群组
	s.lazyCheck(ctx, msg.Chat)
	return nil
}

func (s *RSSFeed) HandleCallback(ctx SkillContext, cb *telebot.Callback) error {
	return nil
}

func (s *RSSFeed) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *RSSFeed) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

// ============ 核心逻辑 ============

// lazyCheck 消息路径：按本群组配置的检查间隔推动 RSS 检查
func (s *RSSFeed) lazyCheck(ctx SkillContext, chat *telebot.Chat) {
	interval := getIntConfig(ctx.Config, "check_interval_minutes", 30)
	intervalSeconds := int64(interval) * 60
	s.processFeeds(ctx, chat, intervalSeconds)
}

// processFeeds 检查所有到期订阅、推送新条目并持久化。
// intervalSeconds 控制"两次检查的最小间隔"（消息路径用群组配置，调度路径用下限）。
// 返回本次推送的新条目数。
func (s *RSSFeed) processFeeds(ctx SkillContext, chat *telebot.Chat, intervalSeconds int64) int {
	subs := s.loadSubscriptions(ctx)
	if len(subs) == 0 {
		return 0
	}

	now := time.Now().Unix()
	changed := false
	newTotal := 0

	for url, sub := range subs {
		// 检查是否到了检查时间
		if sub.LastChecked > 0 && (now-sub.LastChecked) < intervalSeconds {
			continue
		}

		// 获取并解析 feed
		entries, err := s.fetchAndParse(sub.URL)
		if err != nil {
			ctx.Logger("error", "rss-feed", fmt.Sprintf("获取失败 %s: %v", sub.URL, err))
			continue
		}

		sub.LastChecked = now

		// 找出新条目
		var newEntries []rssFeedEntry
		for _, entry := range entries {
			if entry.GUID == "" {
				entry.GUID = entry.Link
			}
			if sub.LastEntryGUID != "" && entry.GUID == sub.LastEntryGUID {
				break
			}
			newEntries = append(newEntries, entry)
		}

		// 发送新条目
		if len(newEntries) > 0 && ctx.Bot != nil {
			// 倒序发送（最新的先发），标记 last GUID 为最新条目
			sub.LastEntryGUID = newEntries[0].GUID

			// 正序发送（旧到新）
			for i := len(newEntries) - 1; i >= 0; i-- {
				entry := newEntries[i]
				tpl := "<div style=\"font-family:'PingFang SC','Microsoft YaHei',sans-serif;padding:4px\"><div style=\"font-size:20px;font-weight:bold;color:#229ed9;margin-bottom:8px\">📢 {feed_title}</div><div style=\"font-size:16px;margin-bottom:6px\"><a href=\"{link}\">{title}</a></div></div>"
				if t, ok := ctx.Config["item_template"].(string); ok && t != "" {
					tpl = t
				}
				html := strings.ReplaceAll(tpl, "{feed_title}", sub.Title)
				html = strings.ReplaceAll(html, "{title}", entry.Title)
				html = strings.ReplaceAll(html, "{link}", entry.Link)
				if _, e := SendRichContent(ctx, chat, html, nil); e != nil {
					ctx.Logger("error", "rss-feed", fmt.Sprintf("渲染推送图片失败: %v", e))
					fallback := fmt.Sprintf("📢 *%s*\n[%s](%s)", escapeMarkdown(sub.Title), escapeMarkdown(entry.Title), entry.Link)
					_, _ = ctx.Bot.Send(chat, fallback, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown, DisableWebPagePreview: true})
				}
			}

			ctx.Logger("sent", "rss-feed", fmt.Sprintf("推送 %d 条新条目: %s", len(newEntries), sub.URL))
			newTotal += len(newEntries)
		}

		subs[url] = sub
		changed = true
	}

	if changed {
		s.saveSubscriptions(ctx, subs)
	}
	return newTotal
}

// fetchAndParse 获取并解析 RSS/Atom feed
func (s *RSSFeed) fetchAndParse(feedURL string) ([]rssFeedEntry, error) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, feedURL, nil)
	if err != nil {
		return nil, fmt.Errorf("请求创建失败")
	}
	req.Header.Set("User-Agent", "TelegramBotHub-RSS/1.0")

	resp, err := rssClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求失败")
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取响应失败")
	}

	return s.parseFeed(body), nil
}

// parseFeed 解析 RSS 或 Atom 格式的 feed
func (s *RSSFeed) parseFeed(data []byte) []rssFeedEntry {
	// 先尝试 RSS 2.0
	var rss rssXML
	if err := xml.Unmarshal(data, &rss); err == nil && len(rss.Channel.Items) > 0 {
		var entries []rssFeedEntry
		for _, item := range rss.Channel.Items {
			guid := item.GUID
			if guid == "" {
				guid = item.Link
			}
			entries = append(entries, rssFeedEntry{
				Title: item.Title,
				Link:  item.Link,
				GUID:  guid,
			})
		}
		return entries
	}

	// 尝试 Atom
	var atom atomXML
	if err := xml.Unmarshal(data, &atom); err == nil && len(atom.Entries) > 0 {
		var entries []rssFeedEntry
		for _, entry := range atom.Entries {
			link := ""
			if entry.Link != "" {
				link = entry.Link
			}
			guid := entry.ID
			if guid == "" {
				guid = link
			}
			entries = append(entries, rssFeedEntry{
				Title: entry.Title,
				Link:  link,
				GUID:  guid,
			})
		}
		return entries
	}

	return nil
}

// ============ 命令处理器 ============

func (s *RSSFeed) handleAdd(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}
	if !isAdmin(c) {
		return c.Reply("⚠️ 仅管理员可使用此命令")
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Redis == nil && skillCtx.DB == nil {
		return c.Reply("⚠️ 系统未就绪，请稍后重试")
	}

	args := strings.SplitN(msg.Text, " ", 3)
	if len(args) < 2 {
		return c.Reply("用法: `/rss_add <url> [标题]`\n示例: `/rss_add https://example.com/feed.xml`", &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	feedURL := args[1]
	title := ""
	if len(args) >= 3 {
		title = args[2]
	}

	// 检查数量限制
	maxFeeds := getIntConfig(skillCtx.Config, "max_feeds", 10)
	subs := s.loadSubscriptions(skillCtx)
	if len(subs) >= maxFeeds {
		return c.Reply(fmt.Sprintf("⚠️ 已达到最大订阅数 (%d)", maxFeeds))
	}

	// 检查是否已存在
	if _, exists := subs[feedURL]; exists {
		return c.Reply("⚠️ 该 RSS 源已订阅")
	}

	// 如果没有标题，尝试获取
	if title == "" {
		entries, err := s.fetchAndParse(feedURL)
		if err != nil {
			return c.Reply(fmt.Sprintf("⚠️ 无法获取 RSS 源: %v", err))
		}
		if len(entries) > 0 {
			title = feedURL
		} else {
			return c.Reply("⚠️ RSS 源无内容或格式不支持")
		}
	}

	sub := rssSubscription{
		URL:           feedURL,
		Title:         title,
		LastChecked:   0,
		LastEntryGUID: "",
	}
	subs[feedURL] = sub

	if err := s.saveSubscriptions(skillCtx, subs); err != nil {
		return c.Reply("⚠️ 保存失败: " + err.Error())
	}

	return c.Reply(fmt.Sprintf("✅ *RSS 订阅已添加*\n\n📌 标题: %s\n🔗 URL: %s",
		escapeMarkdown(title), escapeMarkdown(feedURL)),
		&telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *RSSFeed) handleRemove(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}
	if !isAdmin(c) {
		return c.Reply("⚠️ 仅管理员可使用此命令")
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Redis == nil && skillCtx.DB == nil {
		return c.Reply("⚠️ 系统未就绪，请稍后重试")
	}

	args := strings.Fields(msg.Text)
	if len(args) < 2 {
		return c.Reply("用法: `/rss_remove <序号>`\n使用 `/rss_list` 查看序号", &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	index, err := strconv.Atoi(args[1])
	if err != nil || index < 1 {
		return c.Reply("⚠️ 请输入有效的序号")
	}

	subs := s.loadSubscriptions(skillCtx)
	if index > len(subs) {
		return c.Reply(fmt.Sprintf("⚠️ 序号超出范围，当前共 %d 个订阅", len(subs)))
	}

	// 按排序删除
	keys := s.sortedSubKeys(subs)
	removedKey := keys[index-1]
	removed := subs[removedKey]
	delete(subs, removedKey)

	if err := s.saveSubscriptions(skillCtx, subs); err != nil {
		return c.Reply("⚠️ 删除失败: " + err.Error())
	}

	return c.Reply(fmt.Sprintf("✅ 已删除 RSS 订阅:\n%s", escapeMarkdown(removed.Title)),
		&telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *RSSFeed) handleList(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Redis == nil && skillCtx.DB == nil {
		return c.Reply("⚠️ 系统未就绪，请稍后重试")
	}

	subs := s.loadSubscriptions(skillCtx)
	if len(subs) == 0 {
		return c.Reply("📭 暂无 RSS 订阅\n使用 `/rss_add <url>` 添加", &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	keys := s.sortedSubKeys(subs)
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("📋 *RSS 订阅列表 (%d)*\n\n", len(subs)))

	for i, key := range keys {
		sub := subs[key]
		lastCheck := "未检查"
		if sub.LastChecked > 0 {
			lastCheck = time.Unix(sub.LastChecked, 0).Format("01-02 15:04")
		}
		sb.WriteString(fmt.Sprintf("%d. %s\n   🔗 %s\n   🕐 %s\n\n",
			i+1,
			escapeMarkdown(sub.Title),
			escapeMarkdown(sub.URL),
			lastCheck,
		))
	}

	sb.WriteString("删除: `/rss_remove <序号>`\n检查: `/rss_check`")

	return c.Reply(sb.String(), &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *RSSFeed) handleCheck(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}
	if !isAdmin(c) {
		return c.Reply("⚠️ 仅管理员可使用此命令")
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Redis == nil && skillCtx.DB == nil {
		return c.Reply("⚠️ 系统未就绪，请稍后重试")
	}

	// 手动检查：下限用 0，强制立即检查所有订阅
	totalNew := s.processFeeds(skillCtx, msg.Chat, 0)
	return c.Reply(fmt.Sprintf("✅ 检查完成，共发现 %d 条新内容", totalNew))
}

// ============ 持久化层 (PostgreSQL 为准, Redis 作缓存) ============

func (s *RSSFeed) redisKey(botID string, chatID int64) string {
	return fmt.Sprintf("rss:%s:%d", botID, chatID)
}

// loadSubscriptions 读取订阅: Redis 缓存优先; 未命中回源数据库并重建缓存。
func (s *RSSFeed) loadSubscriptions(ctx SkillContext) map[string]rssSubscription {
	cctx := context.Background()
	key := s.redisKey(ctx.BotID, ctx.ChatID)

	// 1. Redis 缓存
	if ctx.Redis != nil {
		if data, err := ctx.Redis.Get(cctx, key).Result(); err == nil {
			var subs map[string]rssSubscription
			if json.Unmarshal([]byte(data), &subs) == nil && subs != nil {
				return subs
			}
		}
	}

	// 2. 回源数据库
	subs := s.loadSubscriptionsFromDB(ctx)

	// 3. 重建缓存
	if ctx.Redis != nil {
		if jsonData, err := json.Marshal(subs); err == nil {
			_ = ctx.Redis.Set(cctx, key, jsonData, 0).Err()
		}
	}
	return subs
}

// loadSubscriptionsFromDB 从数据库读取本群组全部订阅
func (s *RSSFeed) loadSubscriptionsFromDB(ctx SkillContext) map[string]rssSubscription {
	subs := make(map[string]rssSubscription)
	if ctx.DB == nil {
		return subs
	}
	rows, err := ctx.DB.Query(context.Background(),
		`SELECT url, title, last_entry_guid, last_checked
		 FROM rss_feeds WHERE bot_id = $1 AND chat_id = $2`,
		ctx.BotID, ctx.ChatID)
	if err != nil {
		return subs
	}
	defer rows.Close()
	for rows.Next() {
		var url, title, guid string
		var lastChecked int64
		if err := rows.Scan(&url, &title, &guid, &lastChecked); err != nil {
			continue
		}
		subs[url] = rssSubscription{URL: url, Title: title, LastEntryGUID: guid, LastChecked: lastChecked}
	}
	return subs
}

// saveSubscriptions 写穿透: 逐条 upsert 到数据库 + 刷新 Redis 缓存。
// 空订阅集合会清空该群组在 DB 与 Redis 中的记录。
func (s *RSSFeed) saveSubscriptions(ctx SkillContext, subs map[string]rssSubscription) error {
	cctx := context.Background()

	// 1. 写数据库
	if ctx.DB != nil {
		for url, sub := range subs {
			if _, err := ctx.DB.Exec(cctx,
				`INSERT INTO rss_feeds (bot_id, chat_id, url, title, last_entry_guid, last_checked)
				 VALUES ($1, $2, $3, $4, $5, $6)
				 ON CONFLICT (bot_id, chat_id, url)
				 DO UPDATE SET title = EXCLUDED.title,
				               last_entry_guid = EXCLUDED.last_entry_guid,
				               last_checked = EXCLUDED.last_checked`,
				ctx.BotID, ctx.ChatID, url, sub.Title, sub.LastEntryGUID, sub.LastChecked); err != nil {
				return err
			}
		}
		if len(subs) == 0 {
			if _, err := ctx.DB.Exec(cctx,
				`DELETE FROM rss_feeds WHERE bot_id = $1 AND chat_id = $2`,
				ctx.BotID, ctx.ChatID); err != nil {
				return err
			}
		}
	}

	// 2. 刷新缓存
	if ctx.Redis != nil {
		key := s.redisKey(ctx.BotID, ctx.ChatID)
		if len(subs) == 0 {
			return ctx.Redis.Del(cctx, key).Err()
		}
		values := make(map[string]interface{})
		for url, sub := range subs {
			data, err := json.Marshal(sub)
			if err != nil {
				continue
			}
			values[url] = string(data)
		}
		return ctx.Redis.HSet(cctx, key, values).Err()
	}
	return nil
}

// sortedSubKeys 返回按 URL 排序的 key 列表（保证列表顺序稳定）
func (s *RSSFeed) sortedSubKeys(subs map[string]rssSubscription) []string {
	keys := make([]string, 0, len(subs))
	for k := range subs {
		keys = append(keys, k)
	}
	for i := 0; i < len(keys); i++ {
		for j := i + 1; j < len(keys); j++ {
			if keys[i] > keys[j] {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}
	return keys
}

// ============ 独立调度器支持 (P1: 摆脱"惰性求值") ============

// rssIntervalMinutes 读取某群组 RSS 技能配置中的检查间隔（分钟），缺省 30。
func rssIntervalMinutes(db *pgxpool.Pool, botID string, chatID int64) int {
	if db == nil {
		return 30
	}
	var cfgJSON []byte
	err := db.QueryRow(context.Background(),
		`SELECT config FROM skill_instances WHERE bot_id = $1 AND chat_id = $2 AND skill_id = 'rss-feed'`,
		botID, chatID).Scan(&cfgJSON)
	if err != nil {
		return 30
	}
	var cfg map[string]interface{}
	if json.Unmarshal(cfgJSON, &cfg) != nil {
		return 30
	}
	if v, ok := cfg["check_interval_minutes"]; ok {
		switch n := v.(type) {
		case float64:
			return int(n)
		case int:
			return n
		}
	}
	return 30
}

// TickCheck 由独立调度器调用：扫描本 bot 所有 chat 中"到期应检查"的 RSS 订阅并主动推送。
// 不再依赖"消息到达"才触发，保证不活跃群组也能按时收到 RSS 更新。
func (s *RSSFeed) TickCheck(botID string, db *pgxpool.Pool, rdb *redis.Client, bot *telebot.Bot, logger func(action, skill, detail string), config scheduledSkillConfig) {
	if db == nil || bot == nil {
		return
	}
	ctx := context.Background()

	// 找出本 bot 所有有订阅的 chat
	rows, err := db.Query(ctx, `SELECT DISTINCT chat_id FROM rss_feeds WHERE bot_id = $1`, botID)
	if err != nil {
		return
	}
	chatIDs := make([]int64, 0)
	for rows.Next() {
		var cid int64
		if err := rows.Scan(&cid); err == nil {
			chatIDs = append(chatIDs, cid)
		}
	}
	rows.Close()

	for _, cid := range chatIDs {
		if _, allowed := config("rss-feed", cid); !allowed {
			continue
		}
		mins := rssIntervalMinutes(db, botID, cid)
		floor := int64(mins) * 60
		if floor < 300 {
			floor = 300 // 调度器最低检查间隔 5 分钟，避免频繁请求源站
		}
		sk := SkillContext{
			BotID:  botID,
			ChatID: cid,
			Config: map[string]interface{}{"check_interval_minutes": mins},
			Bot:    bot,
			DB:     db,
			Redis:  rdb,
			Logger: logger,
		}
		s.processFeeds(sk, &telebot.Chat{ID: cid}, floor)
	}
}
