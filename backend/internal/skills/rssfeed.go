package skills

// RSSFeed RSS 订阅技能
// 功能: 订阅 RSS/Atom 源，定时检查新条目并推送到群组
// 类别: notification
// 命令: rss_add (admin), rss_remove (admin), rss_list (user), rss_check (admin)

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

// rssSubscription 存储在 Redis 中的订阅信息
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
		},
	}
}

func (s *RSSFeed) Priority() int { return 5 }

func (s *RSSFeed) Commands() []SkillCommand {
	return []SkillCommand{
		{Name: "rss_add", Description: "添加 RSS 订阅 /rss_add <url> [title]", AdminOnly: true, Handler: s.handleAdd},
		{Name: "rss_remove", Description: "删除 RSS 订阅 /rss_remove <序号>", AdminOnly: true, Handler: s.handleRemove},
		{Name: "rss_list", Description: "查看所有 RSS 订阅", AdminOnly: false, Handler: s.handleList},
		{Name: "rss_check", Description: "手动检查所有 RSS 源", AdminOnly: true, Handler: s.handleCheck},
	}
}

// ============ 事件处理 ============

func (s *RSSFeed) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	if msg == nil || msg.Chat == nil || ctx.Redis == nil {
		return nil
	}

	// 惰性检查: 检查间隔是否已过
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

// lazyCheck 惰性检查所有订阅是否有新条目
func (s *RSSFeed) lazyCheck(ctx SkillContext, chat *telebot.Chat) {
	subs := s.loadSubscriptions(ctx.Redis, ctx.BotID, ctx.ChatID)
	if len(subs) == 0 {
		return
	}

	interval := getIntConfig(ctx.Config, "check_interval_minutes", 30)
	intervalSeconds := int64(interval) * 60
	now := time.Now().Unix()

	changed := false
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
			// 倒序发送（最新的先发），但先标记 last GUID 为最新条目
			sub.LastEntryGUID = newEntries[0].GUID

			// 正序发送（旧到新）
			for i := len(newEntries) - 1; i >= 0; i-- {
				entry := newEntries[i]
				text := fmt.Sprintf("📢 *%s*\n[%s](%s)",
					escapeMarkdown(sub.Title),
					escapeMarkdown(entry.Title),
					entry.Link,
				)
				_, _ = ctx.Bot.Send(chat, text, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown, DisableWebPagePreview: true})
			}

			ctx.Logger("sent", "rss-feed", fmt.Sprintf("推送 %d 条新条目: %s", len(newEntries), sub.URL))
		}

		subs[url] = sub
		changed = true
	}

	if changed {
		s.saveSubscriptions(ctx.Redis, ctx.BotID, ctx.ChatID, subs)
	}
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
			// Atom link 是元素，href 是属性，这里用简单解析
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
	if skillCtx.Redis == nil {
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
	subs := s.loadSubscriptions(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID)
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
			// 使用 feed 标题（如果能获取到）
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

	if err := s.saveSubscriptions(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID, subs); err != nil {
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
	if skillCtx.Redis == nil {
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

	subs := s.loadSubscriptions(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID)
	if index > len(subs) {
		return c.Reply(fmt.Sprintf("⚠️ 序号超出范围，当前共 %d 个订阅", len(subs)))
	}

	// 按排序删除
	keys := s.sortedSubKeys(subs)
	removedKey := keys[index-1]
	removed := subs[removedKey]
	delete(subs, removedKey)

	if len(subs) == 0 {
		skillCtx.Redis.Del(context.Background(), s.redisKey(skillCtx.BotID, skillCtx.ChatID))
	} else {
		if err := s.saveSubscriptions(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID, subs); err != nil {
			return c.Reply("⚠️ 删除失败: " + err.Error())
		}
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
	if skillCtx.Redis == nil {
		return c.Reply("⚠️ 系统未就绪，请稍后重试")
	}

	subs := s.loadSubscriptions(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID)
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
	if skillCtx.Redis == nil {
		return c.Reply("⚠️ 系统未就绪，请稍后重试")
	}

	subs := s.loadSubscriptions(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID)
	if len(subs) == 0 {
		return c.Reply("📭 暂无 RSS 订阅")
	}

	// 强制检查所有订阅
	now := time.Now().Unix()
	totalNew := 0
	changed := false

	for url, sub := range subs {
		entries, err := s.fetchAndParse(sub.URL)
		if err != nil {
			continue
		}

		sub.LastChecked = now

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

		if len(newEntries) > 0 {
			sub.LastEntryGUID = newEntries[0].GUID
			totalNew += len(newEntries)

			if skillCtx.Bot != nil {
				for i := len(newEntries) - 1; i >= 0; i-- {
					entry := newEntries[i]
					text := fmt.Sprintf("📢 *%s*\n[%s](%s)",
						escapeMarkdown(sub.Title),
						escapeMarkdown(entry.Title),
						entry.Link,
					)
					_, _ = skillCtx.Bot.Send(msg.Chat, text, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown, DisableWebPagePreview: true})
				}
			}
		}

		subs[url] = sub
		changed = true
	}

	if changed {
		s.saveSubscriptions(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID, subs)
	}

	return c.Reply(fmt.Sprintf("✅ 检查完成，共发现 %d 条新内容", totalNew))
}

// ============ Redis 辅助 ============

func (s *RSSFeed) redisKey(botID string, chatID int64) string {
	return fmt.Sprintf("rss:%s:%d", botID, chatID)
}

// loadSubscriptions 从 Redis hash 加载所有订阅
func (s *RSSFeed) loadSubscriptions(rdb *redis.Client, botID string, chatID int64) map[string]rssSubscription {
	key := s.redisKey(botID, chatID)
	cctx := context.Background()

	result, err := rdb.HGetAll(cctx, key).Result()
	if err != nil {
		return make(map[string]rssSubscription)
	}

	subs := make(map[string]rssSubscription)
	for url, data := range result {
		var sub rssSubscription
		if err := json.Unmarshal([]byte(data), &sub); err == nil {
			subs[url] = sub
		}
	}
	return subs
}

// saveSubscriptions 保存所有订阅到 Redis hash
func (s *RSSFeed) saveSubscriptions(rdb *redis.Client, botID string, chatID int64, subs map[string]rssSubscription) error {
	key := s.redisKey(botID, chatID)
	cctx := context.Background()

	if len(subs) == 0 {
		return rdb.Del(cctx, key).Err()
	}

	values := make(map[string]interface{})
	for url, sub := range subs {
		data, err := json.Marshal(sub)
		if err != nil {
			continue
		}
		values[url] = string(data)
	}

	return rdb.HSet(cctx, key, values).Err()
}

// sortedSubKeys 返回按 URL 排序的 key 列表（保证列表顺序稳定）
func (s *RSSFeed) sortedSubKeys(subs map[string]rssSubscription) []string {
	keys := make([]string, 0, len(subs))
	for k := range subs {
		keys = append(keys, k)
	}
	// 简单排序
	for i := 0; i < len(keys); i++ {
		for j := i + 1; j < len(keys); j++ {
			if keys[i] > keys[j] {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}
	return keys
}
