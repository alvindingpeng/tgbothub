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
// 持久化: 任务以 PostgreSQL (command_instances 表) 为准，Redis 仅作读缓存。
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
	"github.com/telegrambothub/backend/internal/planutil"
	telebot "gopkg.in/telebot.v3"
)

// ScheduledMessage 定时消息任务
type ScheduledMessage struct {
	ID        string    `json:"id"`
	Text      string    `json:"text"`
	TimeType  string    `json:"time_type"`  // once, daily, weekly, hourly, minutely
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
		Description: "定时发送消息/公告 · 支持一次性/每日/每周/每小时/按分钟循环",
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
		{Name: "sched_add", Description: "添加定时消息 (admin)", AdminOnly: true, Handler: s.handleAdd,
			Usage:    "/sched_add <时间> <内容>",
			Examples: []string{"/sched_add 09:00 早安", "/sched_add daily 20:00 晚安"}},
		{Name: "sched_list", Description: "查看所有定时消息", AdminOnly: false, Handler: s.handleList,
			Usage:    "/sched_list",
			Examples: []string{"/sched_list"}},
		{Name: "sched_remove", Description: "删除定时消息 (admin)", AdminOnly: true, Handler: s.handleRemove,
			Usage:    "/sched_remove <序号>",
			Examples: []string{"/sched_remove 1"}},
		{Name: "sched_status", Description: "查看定时消息配置", AdminOnly: false, Handler: s.handleStatus,
			Usage:    "/sched_status",
			Examples: []string{"/sched_status"}},
		{
			Name:          "sched_send",
			Description:   "定期发送消息（可配置多条）",
			AdminOnly:     true,
			MultiInstance: true,
			TextContent:   true,
			Usage:         "/sched_add <时间> <内容>",
			Examples: []string{
				"/sched_add daily 09:00 早安打卡",
				"/sched_add weekly 1 10:00 周一例会",
				"/sched_add hourly 0 整点报时",
				"/sched_add minutely 30 喝水提醒",
			},
			Params: []ParamSchema{
				{Key: "text", Label: "消息内容", Type: "textarea", Placeholder: "要定时发送的内容", Required: true, Hint: "支持纯文本；富文本以纯文本形式发送"},
				{Key: "time_type", Label: "循环类型", Type: "select", Required: true,
					Options: []ConfigOption{
						{Label: "一次性", Value: "once"},
						{Label: "每日", Value: "daily"},
						{Label: "每周", Value: "weekly"},
						{Label: "每小时", Value: "hourly"},
						{Label: "每N分钟", Value: "minutely"},
					}},
				{Key: "time_value", Label: "时间值", Type: "text", Required: true,
					Placeholder: "once: YYYY-MM-DD HH:MM / daily: HH:MM / weekly: D HH:MM / hourly: MM / minutely: N",
					Hint:        "weekly 的 D=0-6（0=周日）；hourly 的 MM=0-59（每小时第 MM 分）；minutely 的 N=1-1440（每 N 分钟）"},
			},
			Handler: s.handleAdd,
		},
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
	var toDelete []ScheduledMessage
	for i := range tasks {
		if tasks[i].NextRun <= 0 || tasks[i].NextRun > now {
			continue
		}

		// 每日发送配额校验（按 bot 维度）
		if !s.dailyQuotaAllowed(ctx) {
			// 超配额：跳过发送，但推进 next_run 避免反复重试刷屏
			if tasks[i].TimeType == "once" {
				tasks[i].NextRun = time.Now().Add(24 * time.Hour).Unix()
			} else if nx := s.calcNextRun(tasks[i].TimeType, tasks[i].TimeValue, ctx.Config); nx > 0 {
				tasks[i].NextRun = nx
			} else {
				tasks[i].NextRun = 0
				toDelete = append(toDelete, tasks[i])
			}
			changed = true
			ctx.Logger("daily_quota_exceeded", "scheduled-messages",
				fmt.Sprintf("今日定期发送配额已用尽，跳过: %s", tasks[i].Text))
			continue
		}

		// 发送消息：富文本模式开启时按结构化富媒体发送，否则纯文本
		if ctx.Bot != nil {
			if CommandRichTextEnabled(ctx.DB, "scheduled-messages", "sched_send") {
				_ = SendRichMedia(ctx, chat, tasks[i].Text, nil)
			} else {
				_, _ = ctx.Bot.Send(chat, tasks[i].Text)
			}
		}

		// 更新下次运行时间或标记删除
		if tasks[i].TimeType == "once" {
			tasks[i].NextRun = 0
			toDelete = append(toDelete, tasks[i])
		} else {
			if nx := s.calcNextRun(tasks[i].TimeType, tasks[i].TimeValue, ctx.Config); nx > 0 {
				tasks[i].NextRun = nx
			} else {
				tasks[i].NextRun = 0
				toDelete = append(toDelete, tasks[i])
			}
		}
		changed = true
		ctx.Logger("sent", "scheduled-messages", fmt.Sprintf("定时消息已发送: %s", tasks[i].Text))
	}

	if changed {
		kept := make([]ScheduledMessage, 0, len(tasks))
		for _, t := range tasks {
			if t.NextRun > 0 {
				kept = append(kept, t)
			}
		}
		if err := s.persistTasks(ctx, kept); err != nil {
			ctx.Logger("persist_error", "scheduled-messages", err.Error())
		}
		if len(toDelete) > 0 {
			_ = s.deleteTasks(ctx, toDelete)
		}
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

	case "hourly":
		// timeValue = "MM" (每小时的第 MM 分, 0-59)
		m, err := strconv.Atoi(strings.TrimSpace(timeValue))
		if err != nil || m < 0 || m > 59 {
			return 0
		}
		next := time.Date(now.Year(), now.Month(), now.Day(),
			now.Hour(), m, 0, 0, loc)
		if next.Before(now) || next.Equal(now) {
			next = next.Add(time.Hour)
		}
		return next.Unix()

	case "minutely":
		// timeValue = "N" (每 N 分钟, 1-1440)
		n, err := strconv.Atoi(strings.TrimSpace(timeValue))
		if err != nil || n < 1 || n > 1440 {
			return 0
		}
		return now.Add(time.Duration(n) * time.Minute).Unix()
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

	// hourly MM (每小时的第 MM 分)
	if strings.HasPrefix(arg, "hourly ") {
		mStr := strings.TrimSpace(strings.TrimPrefix(arg, "hourly "))
		m, perr := strconv.Atoi(mStr)
		if perr != nil || m < 0 || m > 59 {
			return "", "", 0, fmt.Errorf("格式错误，应为 hourly MM (MM=0-59，每小时的第 MM 分)")
		}
		next := time.Date(now.Year(), now.Month(), now.Day(),
			now.Hour(), m, 0, 0, loc)
		if !next.After(now) {
			next = next.Add(time.Hour)
		}
		return "hourly", mStr, next.Unix(), nil
	}

	// minutely N / every N (每 N 分钟)
	if strings.HasPrefix(arg, "minutely ") || strings.HasPrefix(arg, "every ") {
		nStr := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(arg, "minutely "), "every "))
		n, perr := strconv.Atoi(nStr)
		if perr != nil || n < 1 || n > 1440 {
			return "", "", 0, fmt.Errorf("格式错误，应为 minutely N (N=1-1440，每 N 分钟)")
		}
		return "minutely", nStr, now.Add(time.Duration(n) * time.Minute).Unix(), nil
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

	help := "用法: `/sched_add <时间> <内容>`\n\n" +
		"时间格式:\n" +
		"• `HH:MM` — 今天指定时间（已过则明天）\n" +
		"• `YYYY-MM-DD HH:MM` — 一次性定时\n" +
		"• `daily HH:MM` — 每日循环\n" +
		"• `weekly D HH:MM` — 每周循环 (D=0-6, 0=周日)\n" +
		"• `hourly MM` — 每小时的第 MM 分 (0-59)\n" +
		"• `minutely N` — 每 N 分钟 (1-1440)\n\n" +
		"示例:\n" +
		"`/sched_add 14:30 下午开会`\n" +
		"`/sched_add daily 09:00 早安打卡`\n" +
		"`/sched_add weekly 1 10:00 周一例会`\n" +
		"`/sched_add hourly 0 整点报时`\n" +
		"`/sched_add minutely 30 喝水提醒`"

	fields := strings.Fields(msg.Text)
	if len(fields) < 3 {
		return c.Reply(help, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	// 按循环类型确定时间参数占用的 token 数
	timeTokens := 1
	switch fields[1] {
	case "daily", "hourly", "minutely", "every":
		timeTokens = 2
	case "weekly":
		timeTokens = 3
	default:
		if len(fields[1]) == 10 && strings.Count(fields[1], "-") == 2 {
			timeTokens = 2 // YYYY-MM-DD HH:MM
		}
	}

	parts := strings.SplitN(msg.Text, " ", timeTokens+2)
	if len(parts) < timeTokens+2 {
		return c.Reply(help, &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}
	timeArg := strings.Join(parts[1:timeTokens+1], " ")
	text := parts[timeTokens+1]
	if text == "" {
		return c.Reply("⚠️ 消息内容不能为空")
	}

	// 解析时间
	timeType, timeValue, nextRun, err := s.parseTimeArg(timeArg, skillCtx.Config)
	if err != nil {
		return c.Reply("⚠️ " + err.Error())
	}

	// 检查会员等级的数量上限（max_scheduled_messages）；-1 表示不限
	limit := s.planLimit(skillCtx, "max_scheduled_messages", 5)
	tasks := s.loadTasks(skillCtx)
	if limit >= 0 && len(tasks) >= limit {
		return c.Reply(fmt.Sprintf("⚠️ 已达到当前会员等级的定期发送数量上限 (%d)", limit))
	}
	// 同时尊重技能级 max_scheduled 配置作为硬上限
	if cfgMax := getIntConfig(skillCtx.Config, "max_scheduled", 10); cfgMax >= 0 && len(tasks) >= cfgMax {
		return c.Reply(fmt.Sprintf("⚠️ 已达到本群组最大定时任务数 (%d)", cfgMax))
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
		"once":     "一次性",
		"daily":    "每日循环",
		"weekly":   "每周循环",
		"hourly":   "每小时循环",
		"minutely": "按分钟循环",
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
		"once":     "一次性",
		"daily":    "每日",
		"weekly":   "每周",
		"hourly":   "每小时",
		"minutely": "每N分钟",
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

	if err := s.deleteTasks(skillCtx, []ScheduledMessage{*removed}); err != nil {
		return c.Reply("⚠️ 删除失败: " + err.Error())
	}
	if err := s.persistTasks(skillCtx, tasks); err != nil {
		return c.Reply("⚠️ 保存失败: " + err.Error())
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
	planLimit := s.planLimit(skillCtx, "max_scheduled_messages", 5)
	maxScheduled := getIntConfig(skillCtx.Config, "max_scheduled", 10)
	if planLimit >= 0 && planLimit < maxScheduled {
		maxScheduled = planLimit
	}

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

// CalcScheduleNextRun 供 HTTP handler 使用：根据 time_type/time_value 计算下次执行时间。
// timezone 为空时默认 Asia/Shanghai。返回 0 表示解析失败。
func CalcScheduleNextRun(timeType, timeValue, timezone string) int64 {
	s := &ScheduledMessages{}
	cfg := map[string]interface{}{}
	if timezone != "" {
		cfg["timezone"] = timezone
	}
	if timeType == "once" {
		_, _, nextRun, err := s.parseTimeArg(timeValue, cfg)
		if err != nil {
			return 0
		}
		return nextRun
	}
	return s.calcNextRun(timeType, timeValue, cfg)
}

// InvalidateScheduleCache 供 HTTP handler 使用：实例变更后清除 Redis 任务缓存，
// 让 bot-worker 下次读取时回源 command_instances。
func InvalidateScheduleCache(rdb *redis.Client, botID string, chatID int64) {
	if rdb == nil {
		return
	}
	s := &ScheduledMessages{}
	_ = rdb.Del(context.Background(), s.redisKey(botID, chatID)).Err()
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

// loadTasksFromDB 从 command_instances 读取本群组全部定期发送实例
// （skill_id='scheduled-messages', command='sched_send'）
func (s *ScheduledMessages) loadTasksFromDB(ctx SkillContext) []ScheduledMessage {
	tasks := []ScheduledMessage{}
	if ctx.DB == nil {
		return tasks
	}
	rows, err := ctx.DB.Query(context.Background(),
		`SELECT id, config, next_run, created_at
		 FROM command_instances
		 WHERE bot_id = $1 AND chat_id = $2
		   AND skill_id = 'scheduled-messages' AND command = 'sched_send' AND enabled
		 ORDER BY created_at`, ctx.BotID, ctx.ChatID)
	if err != nil {
		return tasks
	}
	defer rows.Close()
	for rows.Next() {
		var id, configJSON string
		var nextRun int64
		var createdAt time.Time
		if err := rows.Scan(&id, &configJSON, &nextRun, &createdAt); err != nil {
			continue
		}
		var cfg map[string]interface{}
		_ = json.Unmarshal([]byte(configJSON), &cfg)
		tasks = append(tasks, ScheduledMessage{
			ID:        id,
			Text:      cfgStr(cfg, "text"),
			TimeType:  cfgStr(cfg, "time_type"),
			TimeValue: cfgStr(cfg, "time_value"),
			NextRun:   nextRun,
			CreatedBy: cfgStr(cfg, "created_by"),
			CreatedAt: createdAt,
		})
	}
	return tasks
}

// persistTasks 将任务逐条 upsert 到 command_instances，并刷新 Redis 缓存。
// 改为逐条 upsert（而非全量重写）以避免与调度器 goroutine 的竞态，并支持多实例命令。
func (s *ScheduledMessages) persistTasks(ctx SkillContext, tasks []ScheduledMessage) error {
	cctx := context.Background()

	if ctx.DB != nil {
		for _, t := range tasks {
			cfg := map[string]interface{}{
				"text":       t.Text,
				"time_type":  t.TimeType,
				"time_value": t.TimeValue,
				"created_by": t.CreatedBy,
			}
			cfgJSON, err := json.Marshal(cfg)
			if err != nil {
				return err
			}
			if _, err := ctx.DB.Exec(cctx,
				`INSERT INTO command_instances
				   (id, bot_id, chat_id, skill_id, command, config, next_run, enabled, created_at, updated_at)
				 VALUES ($1, $2, $3, 'scheduled-messages', 'sched_send', $4, $5, true, NOW(), NOW())
				 ON CONFLICT (id) DO UPDATE SET
				   config = $4, next_run = $5, enabled = true, updated_at = NOW()`,
				t.ID, ctx.BotID, ctx.ChatID, string(cfgJSON), t.NextRun); err != nil {
				return err
			}
		}
	}

	// 刷新缓存（含空列表，避免缓存穿透）
	if ctx.Redis != nil {
		jsonData, err := json.Marshal(tasks)
		if err != nil {
			return err
		}
		return ctx.Redis.Set(cctx, s.redisKey(ctx.BotID, ctx.ChatID), jsonData, 0).Err()
	}
	return nil
}

// deleteTasks 从 command_instances 删除指定实例
func (s *ScheduledMessages) deleteTasks(ctx SkillContext, tasks []ScheduledMessage) error {
	cctx := context.Background()
	if ctx.DB == nil {
		return nil
	}
	for _, t := range tasks {
		if _, err := ctx.DB.Exec(cctx,
			`DELETE FROM command_instances WHERE id = $1 AND bot_id = $2 AND chat_id = $3`,
			t.ID, ctx.BotID, ctx.ChatID); err != nil {
			return err
		}
	}
	return nil
}

// cfgStr 从 config map 安全读取字符串字段
func cfgStr(cfg map[string]interface{}, key string) string {
	if v, ok := cfg[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// planLimit 查询某 bot 所属会员等级在 plan_features 中的数值型配额。
// 返回值 < 0 表示不限；查询失败回退到默认值 def。
func (s *ScheduledMessages) planLimit(sctx SkillContext, key string, def int) int {
	if sctx.DB == nil {
		return def
	}
	cctx := context.Background()
	// 有效等级（含到期惰性降级）
	plan := planutil.EffectivePlanByBot(cctx, sctx.DB, sctx.BotID)
	return planutil.FeatureInt(cctx, sctx.DB, plan, key, def)
}

// dailyQuotaAllowed 检查并累加本 bot 当日已发送计数（Redis），未超 max_daily_scheduled_sends 返回 true。
func (s *ScheduledMessages) dailyQuotaAllowed(sctx SkillContext) bool {
	limit := s.planLimit(sctx, "max_daily_scheduled_sends", 20)
	if limit < 0 {
		return true // 不限
	}
	if sctx.Redis == nil {
		return true // 无 redis 时不强制限制
	}
	cctx := context.Background()
	key := fmt.Sprintf("sched:daily:%s:%s", sctx.BotID, time.Now().Format("2006-01-02"))
	n, err := sctx.Redis.Incr(cctx, key).Result()
	if err != nil {
		return true
	}
	if n == 1 {
		// 设置过期到当天 23:59:59，自然跨日重置
		until := time.Date(time.Now().Year(), time.Now().Month(), time.Now().Day(), 23, 59, 59, 0, time.Local)
		sctx.Redis.Expire(cctx, key, time.Until(until))
	}
	return n <= int64(limit)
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
		`SELECT DISTINCT chat_id FROM command_instances
		 WHERE bot_id = $1 AND skill_id = 'scheduled-messages' AND command = 'sched_send'
		   AND enabled AND next_run > 0 AND next_run <= $2`,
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
