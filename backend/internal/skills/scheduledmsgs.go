package skills

// ScheduledMessages 定时消息技能
// 功能: 定时发送消息/公告，支持一次性定时和循环定时（每日/每周）
// 类别: notification
// 命令: sched_add (admin), sched_list (user), sched_remove (admin), sched_status (user)
//
// 注意: 本技能采用"惰性求值"方式触发定时消息。即每次 HandleMessage 被调用时，
// 检查是否有到期的定时任务。活跃群组中消息频繁，延迟很小；不活跃群组可能略有延迟。
// 这是因为 Skill 接口没有 Init/Start 生命周期钩子，无法启动独立后台 goroutine。
//
// 持久化: 任务以 PostgreSQL (scheduled_messages 表) 为准，Redis 仅作读缓存。
// Redis 重启/丢失后首次访问会自动从数据库恢复缓存，数据不再丢失。

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	telebot "gopkg.in/telebot.v3"
)

// ScheduledMessage 定时消息任务
type ScheduledMessage struct {
	ID        string    `json:"id"`
	Text      string    `json:"text"`
	TimeType  string    `json:"time_type"`  // once, daily, weekly
	TimeValue string    `json:"time_value"` // 原始时间描述
	NextRun   int64     `json:"next_run"`   // unix timestamp
	CreatedBy string    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
}

// ScheduledMessages 定时消息技能
type ScheduledMessages struct{}

func (s *ScheduledMessages) Manifest() SkillManifest {
	return SkillManifest{
		ID:          "scheduled-messages",
		Name:        "定时消息",
		Description: "定时发送消息/公告 · 支持一次性/每日/每周循环",
		Category:    "notification",
		Icon:        "clock",
		Tier:        "free",
		Version:     "1.0.0",
		ConfigSchema: []ConfigField{
			{Key: "timezone", Label: "时区", Type: "text", Default: "Asia/Shanghai",
				Hint: "定时任务使用的时区", Placeholder: "Asia/Shanghai"},
			{Key: "max_scheduled", Label: "最大定时任务数", Type: "number", Default: 10,
				Min: intPtr(1), Max: intPtr(50), Hint: "每个群组最多可创建的定时消息数量"},
		},
	}
}

func (s *ScheduledMessages) Priority() int { return 5 }

func (s *ScheduledMessages) Commands() []SkillCommand {
	return []SkillCommand{
		{Name: "sched_add", Description: "添加定时消息 (admin)", AdminOnly: true, Handler: s.handleAdd},
		{Name: "sched_list", Description: "查看所有定时消息", AdminOnly: false, Handler: s.handleList},
		{Name: "sched_remove", Description: "删除定时消息 (admin)", AdminOnly: true, Handler: s.handleRemove},
		{Name: "sched_status", Description: "查看定时消息配置", AdminOnly: false, Handler: s.handleStatus},
	}
}

// ============ 消息处理（惰性求值） ============

func (s *ScheduledMessages) HandleMessage(ctx SkillContext, msg *telebot.Message) error {
	if msg == nil || msg.Chat == nil || (ctx.Redis == nil && ctx.DB == nil) {
		return nil
	}

	// 惰性求值: 检查是否有到期的定时任务
	s.checkAndSendDue(ctx, msg.Chat)
	return nil
}

func (s *ScheduledMessages) HandleCallback(ctx SkillContext, cb *telebot.Callback) error {
	return nil
}

func (s *ScheduledMessages) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

func (s *ScheduledMessages) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error {
	return nil
}

// ============ 核心逻辑 ============

// checkAndSendDue 检查并发送到期的定时消息
func (s *ScheduledMessages) checkAndSendDue(ctx SkillContext, chat *telebot.Chat) {
	schedMu.Lock()
	defer schedMu.Unlock()
	now := time.Now().Unix()

	// 读取所有定时任务（Redis 缓存优先，未命中回源数据库）
	tasks := s.loadTasks(ctx)
	if len(tasks) == 0 {
		return
	}

	changed := false
	for i := range tasks {
		if tasks[i].NextRun <= now {
			// 发送消息
			if ctx.Bot != nil {
				_, _ = ctx.Bot.Send(chat, tasks[i].Text)
			}

			// 更新下次运行时间或移除
			if tasks[i].TimeType == "once" {
				tasks[i].NextRun = 0 // 标记为待删除
				changed = true
			} else {
				next := s.calcNextRun(tasks[i].TimeType, tasks[i].TimeValue, ctx.Config)
				if next > 0 {
					tasks[i].NextRun = next
				} else {
					tasks[i].NextRun = 0 // 无法计算下次时间，移除
				}
				changed = true
			}

			ctx.Logger("sent", "scheduled-messages", fmt.Sprintf("定时消息已发送: %s", tasks[i].Text))
		}
	}

	if changed {
		// 移除已完成的 one-time 任务
		kept := make([]ScheduledMessage, 0, len(tasks))
		for _, t := range tasks {
			if t.NextRun > 0 {
				kept = append(kept, t)
			}
		}
		s.persistTasks(ctx, kept)
	}
}

// removeTaskAt 移除指定序号（1-based）的任务，返回新切片和被移除的任务。
// index 越界时返回原切片和 nil。
func removeTaskAt(tasks []ScheduledMessage, index int) ([]ScheduledMessage, *ScheduledMessage) {
	if index < 1 || index > len(tasks) {
		return tasks, nil
	}
	removed := tasks[index-1]
	out := make([]ScheduledMessage, 0, len(tasks)-1)
	out = append(out, tasks[:index-1]...)
	out = append(out, tasks[index:]...)
	return out, &removed
}

// calcNextRun 计算下次运行时间 (unix timestamp)
func (s *ScheduledMessages) calcNextRun(timeType, timeValue string, config map[string]interface{}) int64 {
	loc := s.getTimezone(config)
	now := time.Now().In(loc)

	switch timeType {
	case "daily":
		// timeValue = "HH:MM"
		t, err := time.ParseInLocation("15:04", timeValue, loc)
		if err != nil {
			return 0
		}
		next := time.Date(now.Year(), now.Month(), now.Day(),
			t.Hour(), t.Minute(), 0, 0, loc)
		if next.Before(now) || next.Equal(now) {
			next = next.AddDate(0, 0, 1)
		}
		return next.Unix()

	case "weekly":
		// timeValue = "D HH:MM" (D=0-6, 0=Sunday)
		parts := strings.SplitN(timeValue, " ", 2)
		if len(parts) != 2 {
			return 0
		}
		dayOfWeek, err := strconv.Atoi(parts[0])
		if err != nil || dayOfWeek < 0 || dayOfWeek > 6 {
			return 0
		}
		t, err := time.ParseInLocation("15:04", parts[1], loc)
		if err != nil {
			return 0
		}
		next := time.Date(now.Year(), now.Month(), now.Day(),
			t.Hour(), t.Minute(), 0, 0, loc)
		// 计算到目标星期几的天数差
		daysDiff := (dayOfWeek - int(next.Weekday()) + 7) % 7
		next = next.AddDate(0, 0, daysDiff)
		if next.Before(now) || next.Equal(now) {
			next = next.AddDate(0, 0, 7)
		}
		return next.Unix()
	}

	return 0
}

// parseTimeArg 解析时间参数，返回 timeType, timeValue, nextRun
func (s *ScheduledMessages) parseTimeArg(arg string, config map[string]interface{}) (timeType, timeValue string, nextRun int64, err error) {
	loc := s.getTimezone(config)
	now := time.Now().In(loc)

	// daily HH:MM
	if strings.HasPrefix(arg, "daily ") {
		tmStr := strings.TrimPrefix(arg, "daily ")
		t, perr := time.ParseInLocation("15:04", tmStr, loc)
		if perr != nil {
			return "", "", 0, fmt.Errorf("时间格式错误，应为 daily HH:MM")
		}
		next := time.Date(now.Year(), now.Month(), now.Day(),
			t.Hour(), t.Minute(), 0, 0, loc)
		if next.Before(now) {
			next = next.AddDate(0, 0, 1)
		}
		return "daily", tmStr, next.Unix(), nil
	}

	// weekly D HH:MM
	if strings.HasPrefix(arg, "weekly ") {
		rest := strings.TrimPrefix(arg, "weekly ")
		parts := strings.SplitN(rest, " ", 2)
		if len(parts) != 2 {
			return "", "", 0, fmt.Errorf("格式错误，应为 weekly D HH:MM (D=0-6)")
		}
		dayOfWeek, perr := strconv.Atoi(parts[0])
		if perr != nil || dayOfWeek < 0 || dayOfWeek > 6 {
			return "", "", 0, fmt.Errorf("星期错误，D 应为 0-6 (0=周日)")
		}
		t, perr := time.ParseInLocation("15:04", parts[1], loc)
		if perr != nil {
			return "", "", 0, fmt.Errorf("时间格式错误，应为 HH:MM")
		}
		next := time.Date(now.Year(), now.Month(), now.Day(),
			t.Hour(), t.Minute(), 0, 0, loc)
		daysDiff := (dayOfWeek - int(next.Weekday()) + 7) % 7
		next = next.AddDate(0, 0, daysDiff)
		if next.Before(now) {
			next = next.AddDate(0, 0, 7)
		}
		return "weekly", rest, next.Unix(), nil
	}

	// YYYY-MM-DD HH:MM (一次性)
	if len(arg) >= 16 && arg[4] == '-' && arg[7] == '-' {
		t, perr := time.ParseInLocation("2006-01-02 15:04", arg, loc)
		if perr != nil {
			return "", "", 0, fmt.Errorf("日期格式错误，应为 YYYY-MM-DD HH:MM")
		}
		if t.Before(now) {
			return "", "", 0, fmt.Errorf("指定时间已过去")
		}
		return "once", arg, t.Unix(), nil
	}

	// HH:MM (今天或明天)
	t, perr := time.ParseInLocation("15:04", arg, loc)
	if perr != nil {
		return "", "", 0, fmt.Errorf("无法解析时间格式")
	}
	next := time.Date(now.Year(), now.Month(), now.Day(),
		t.Hour(), t.Minute(), 0, 0, loc)
	if next.Before(now) {
		next = next.AddDate(0, 0, 1)
	}
	return "once", arg, next.Unix(), nil
}

// ============ 命令处理器 ============

func (s *ScheduledMessages) handleAdd(c telebot.Context) error {
	schedMu.Lock()
	defer schedMu.Unlock()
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
	if len(args) < 3 {
		help := "用法: `/sched_add <时间> <内容>`\n\n" +
			"时间格式:\n" +
			"• `HH:MM` — 今天指定时间（已过则明天）\n" +
			"• `YYYY-MM-DD HH:MM` — 一次性定时\n" +
			"• `daily HH:MM` — 每日循环\n" +
			"• `weekly D HH:MM` — 每周循环 (D=0-6, 0=周日)\n\n" +
			"示例:\n" +
			"`/sched_add 14:30 下午开会`\n" +
			"`/sched_add daily 09:00 早安打卡`\n" +
			"`/sched_add weekly 1 10:00 周一例会`"
		return c.Reply(help, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	timeArg := args[1]
	text := args[2]
	if text == "" {
		return c.Reply("⚠️ 消息内容不能为空")
	}

	// 解析时间
	timeType, timeValue, nextRun, err := s.parseTimeArg(timeArg, skillCtx.Config)
	if err != nil {
		return c.Reply("⚠️ " + err.Error())
	}

	// 检查数量限制
	maxScheduled := getIntConfig(skillCtx.Config, "max_scheduled", 10)
	tasks := s.loadTasks(skillCtx)
	if len(tasks) >= maxScheduled {
		return c.Reply(fmt.Sprintf("⚠️ 已达到最大定时任务数 (%d)", maxScheduled))
	}

	// 创建任务
	task := ScheduledMessage{
		ID:        fmt.Sprintf("sched_%d", time.Now().UnixNano()),
		Text:      text,
		TimeType:  timeType,
		TimeValue: timeValue,
		NextRun:   nextRun,
		CreatedBy: GetUserDisplayName(msg.Sender),
		CreatedAt: time.Now(),
	}
	tasks = append(tasks, task)

	if err := s.persistTasks(skillCtx, tasks); err != nil {
		return c.Reply("⚠️ 保存失败: " + err.Error())
	}

	loc := s.getTimezone(skillCtx.Config)
	nextTime := time.Unix(nextRun, 0).In(loc)
	typeLabel := map[string]string{
		"once":   "一次性",
		"daily":  "每日循环",
		"weekly": "每周循环",
	}[timeType]

	reply := fmt.Sprintf(
		"✅ *定时消息已添加*\n\n"+
			"📝 内容: %s\n"+
			"🔁 类型: %s\n"+
			"⏰ 下次发送: %s\n"+
			"👤 创建者: %s",
		escapeMarkdown(text),
		typeLabel,
		nextTime.Format("2006-01-02 15:04 Mon"),
		escapeMarkdown(task.CreatedBy),
	)

	return c.Reply(reply, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *ScheduledMessages) handleList(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)
	if skillCtx.Redis == nil && skillCtx.DB == nil {
		return c.Reply("⚠️ 系统未就绪，请稍后重试")
	}

	tasks := s.loadTasks(skillCtx)
	if len(tasks) == 0 {
		return c.Reply("📭 暂无定时消息\n使用 `/sched_add` 添加", &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	loc := s.getTimezone(skillCtx.Config)
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("📋 *定时消息列表 (%d)*\n\n", len(tasks)))

	typeLabels := map[string]string{
		"once":   "一次性",
		"daily":  "每日",
		"weekly": "每周",
	}

	for i, t := range tasks {
		nextTime := time.Unix(t.NextRun, 0).In(loc)
		sb.WriteString(fmt.Sprintf(
			"%d. [%s] %s\n   ⏰ %s\n   👤 %s\n\n",
			i+1,
			typeLabels[t.TimeType],
			escapeMarkdown(t.Text),
			nextTime.Format("2006-01-02 15:04 Mon"),
			escapeMarkdown(t.CreatedBy),
		))
	}

	sb.WriteString("删除: `/sched_remove <序号>`")

	return c.Reply(sb.String(), &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *ScheduledMessages) handleRemove(c telebot.Context) error {
	schedMu.Lock()
	defer schedMu.Unlock()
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
		return c.Reply("用法: `/sched_remove <序号>`\n使用 `/sched_list` 查看序号", &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	index, err := strconv.Atoi(args[1])
	if err != nil || index < 1 {
		return c.Reply("⚠️ 请输入有效的序号")
	}

	tasks := s.loadTasks(skillCtx)
	if index > len(tasks) {
		return c.Reply(fmt.Sprintf("⚠️ 序号超出范围，当前共 %d 条定时消息", len(tasks)))
	}

	// P0 修复: 原实现 append(tasks[:index-1], tasks[index-1:]...) 不会删除元素
	tasks, removed := removeTaskAt(tasks, index)
	if removed == nil {
		return c.Reply("⚠️ 请输入有效的序号")
	}

	if err := s.persistTasks(skillCtx, tasks); err != nil {
		return c.Reply("⚠️ 删除失败: " + err.Error())
	}

	return c.Reply(fmt.Sprintf("✅ 已删除定时消息:\n%s", escapeMarkdown(removed.Text)),
		&telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

func (s *ScheduledMessages) handleStatus(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}

	skillCtx := getSkillCtx(c)
	timezone := getStringConfig(skillCtx.Config, "timezone", "Asia/Shanghai")
	maxScheduled := getIntConfig(skillCtx.Config, "max_scheduled", 10)

	taskCount := 0
	if skillCtx.Redis != nil || skillCtx.DB != nil {
		tasks := s.loadTasks(skillCtx)
		taskCount = len(tasks)
	}

	text := fmt.Sprintf(
		"🕐 *定时消息配置*\n\n"+
			"🌍 时区: `%s`\n"+
			"📊 最大任务数: *%d*\n"+
			"📋 当前任务数: *%d*",
		escapeMarkdown(timezone),
		maxScheduled,
		taskCount,
	)

	return c.Reply(text, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
}

// ============ 持久化层 (PostgreSQL 为准, Redis 作缓存) ============

func (s *ScheduledMessages) redisKey(botID string, chatID int64) string {
	return fmt.Sprintf("sched:%s:%d", botID, chatID)
}

// loadTasks 读取任务: Redis 缓存优先; 未命中则回源数据库并重建缓存。
// 空列表也会以 "[]" 形式缓存，避免每条消息都打到数据库。
func (s *ScheduledMessages) loadTasks(ctx SkillContext) []ScheduledMessage {
	cctx := context.Background()
	key := s.redisKey(ctx.BotID, ctx.ChatID)

	// 1. Redis 缓存
	if ctx.Redis != nil {
		if data, err := ctx.Redis.Get(cctx, key).Result(); err == nil {
			var tasks []ScheduledMessage
			if json.Unmarshal([]byte(data), &tasks) == nil {
				return tasks
			}
		}
	}

	// 2. 回源数据库
	tasks := s.loadTasksFromDB(ctx)

	// 3. 重建缓存（含空列表）
	if ctx.Redis != nil {
		if jsonData, err := json.Marshal(tasks); err == nil {
			_ = ctx.Redis.Set(cctx, key, jsonData, 0).Err()
		}
	}
	return tasks
}

// loadTasksFromDB 从数据库读取本群组全部定时任务
func (s *ScheduledMessages) loadTasksFromDB(ctx SkillContext) []ScheduledMessage {
	tasks := []ScheduledMessage{}
	if ctx.DB == nil {
		return tasks
	}
	rows, err := ctx.DB.Query(context.Background(),
		`SELECT id, text, time_type, time_value, next_run, created_by, created_at
		 FROM scheduled_messages
		 WHERE bot_id = $1 AND chat_id = $2
		 ORDER BY created_at`, ctx.BotID, ctx.ChatID)
	if err != nil {
		return tasks
	}
	defer rows.Close()
	for rows.Next() {
		var t ScheduledMessage
		if err := rows.Scan(&t.ID, &t.Text, &t.TimeType, &t.TimeValue,
			&t.NextRun, &t.CreatedBy, &t.CreatedAt); err != nil {
			continue
		}
		tasks = append(tasks, t)
	}
	return tasks
}

// persistTasks 全量写入数据库并刷新 Redis 缓存。
// 单群组任务数上限 50，全量重写实现简单且原子（事务内 delete + insert）。
func (s *ScheduledMessages) persistTasks(ctx SkillContext, tasks []ScheduledMessage) error {
	cctx := context.Background()

	// 1. 写数据库（事务全量重写）
	if ctx.DB != nil {
		tx, err := ctx.DB.Begin(cctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(cctx)

		if _, err := tx.Exec(cctx,
			`DELETE FROM scheduled_messages WHERE bot_id = $1 AND chat_id = $2`,
			ctx.BotID, ctx.ChatID); err != nil {
			return err
		}
		for _, t := range tasks {
			if _, err := tx.Exec(cctx,
				`INSERT INTO scheduled_messages
				 (id, bot_id, chat_id, text, time_type, time_value, next_run, created_by, created_at)
				 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
				t.ID, ctx.BotID, ctx.ChatID, t.Text, t.TimeType, t.TimeValue,
				t.NextRun, t.CreatedBy, t.CreatedAt); err != nil {
				return err
			}
		}
		if err := tx.Commit(cctx); err != nil {
			return err
		}
	}

	// 2. 刷新缓存（含空列表，避免缓存穿透）
	if ctx.Redis != nil {
		jsonData, err := json.Marshal(tasks)
		if err != nil {
			return err
		}
		return ctx.Redis.Set(cctx, s.redisKey(ctx.BotID, ctx.ChatID), jsonData, 0).Err()
	}
	return nil
}

func (s *ScheduledMessages) getTimezone(config map[string]interface{}) *time.Location {
	tz := getStringConfig(config, "timezone", "Asia/Shanghai")
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc, _ = time.LoadLocation("Asia/Shanghai")
	}
	if loc == nil {
		loc = time.Local
	}
	return loc
}

// getSkillCtx 从 telebot.Context 安全获取 SkillContext
func getSkillCtx(c telebot.Context) SkillContext {
	val := c.Get("skill_ctx")
	if val == nil {
		return SkillContext{}
	}
	skillCtx, _ := val.(SkillContext)
	return skillCtx
}

// ============ 独立调度器支持 (P1: 摆脱"惰性求值") ============

// schedMu 保护定时消息的读改写，避免调度器 goroutine 与消息 handler 并发时
// 对全量重写 (DELETE+INSERT) 产生竞态导致任务丢失。
var schedMu sync.Mutex

// defaultSchedulerConfig 调度器使用的默认配置。timezone 用于 daily/weekly 的
// 下次运行时间计算。各群组的自定义 timezone 暂以默认值处理。
func defaultSchedulerConfig() map[string]interface{} {
	return map[string]interface{}{
		"timezone":      "Asia/Shanghai",
		"max_scheduled": 10,
	}
}

// TickSendDue 由独立调度器调用：扫描本 bot 所有 chat 中到期的定时消息并主动发送。
// 不再依赖"消息到达"才触发，保证不活跃群组也能按时送达。发送/持久化逻辑复用
// checkAndSendDue，确保调度器与消息 handler 行为完全一致。
func (s *ScheduledMessages) TickSendDue(botID string, db *pgxpool.Pool, rdb *redis.Client, bot *telebot.Bot, logger func(action, skill, detail string)) {
	if db == nil || bot == nil {
		return
	}
	ctx := context.Background()
	now := time.Now().Unix()

	// 1. 找出所有存在到期任务的 chat（DISTINCT，避免重复处理）
	rows, err := db.Query(ctx,
		`SELECT DISTINCT chat_id FROM scheduled_messages
		 WHERE bot_id = $1 AND next_run > 0 AND next_run <= $2`,
		botID, now)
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

	if len(chatIDs) == 0 {
		return
	}

	cfg := defaultSchedulerConfig()
	for _, cid := range chatIDs {
		// 复用既有发送/持久化逻辑：用临时 SkillContext 包裹该 chat
		sk := SkillContext{
			BotID:  botID,
			ChatID: cid,
			Config: cfg,
			Bot:    bot,
			DB:     db,
			Redis:  rdb,
			Logger: logger,
		}
		s.checkAndSendDue(sk, &telebot.Chat{ID: cid})
	}
}
