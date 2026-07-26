package skills

// ScheduledMessages 定时消息技能
// 功能: 定时发送消息/公告，支持一次性定时和循环定时（每日/每周）
// 类别: notification
// 命令: sched_add (admin), sched_list (user), sched_remove (admin), sched_status (user)
//
// 注意: 本技能采用"惰性求值"方式触发定时消息。即每次 HandleMessage 被调用时，
// 检查是否有到期的定时任务。活跃群组中消息频繁，延迟很小；不活跃群组可能略有延迟。
// 这是因为 Skill 接口没有 Init/Start 生命周期钩子，无法启动独立后台 goroutine。

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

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
	if msg == nil || msg.Chat == nil || ctx.Redis == nil {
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
	key := s.redisKey(ctx.BotID, ctx.ChatID)
	cctx := context.Background()
	now := time.Now().Unix()

	// 读取所有定时任务
	data, err := ctx.Redis.Get(cctx, key).Result()
	if err != nil {
		return
	}

	var tasks []ScheduledMessage
	if err := json.Unmarshal([]byte(data), &tasks); err != nil {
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
					changed = true
				}
			}

			ctx.Logger("sent", "scheduled-messages", fmt.Sprintf("定时消息已发送: %s", tasks[i].Text))
		}
	}

	if changed {
		// 移除已完成的 one-time 任务
		var kept []ScheduledMessage
		for _, t := range tasks {
			if t.NextRun > 0 {
				kept = append(kept, t)
			}
		}

		if len(kept) == 0 {
			ctx.Redis.Del(cctx, key)
		} else {
			jsonData, _ := json.Marshal(kept)
			ctx.Redis.Set(cctx, key, jsonData, 0)
		}
	}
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
	tasks := s.loadTasks(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID)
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

	if err := s.saveTasks(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID, tasks); err != nil {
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
	if skillCtx.Redis == nil {
		return c.Reply("⚠️ 系统未就绪，请稍后重试")
	}

	tasks := s.loadTasks(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID)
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
		return c.Reply("用法: `/sched_remove <序号>`\n使用 `/sched_list` 查看序号", &telebot.SendOptions{ParseMode: telebot.ModeMarkdown})
	}

	index, err := strconv.Atoi(args[1])
	if err != nil || index < 1 {
		return c.Reply("⚠️ 请输入有效的序号")
	}

	tasks := s.loadTasks(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID)
	if index > len(tasks) {
		return c.Reply(fmt.Sprintf("⚠️ 序号超出范围，当前共 %d 条定时消息", len(tasks)))
	}

	removed := tasks[index-1]
	tasks = append(tasks[:index-1], tasks[index-1:]...)

	if len(tasks) == 0 {
		skillCtx.Redis.Del(context.Background(), s.redisKey(skillCtx.BotID, skillCtx.ChatID))
	} else {
		if err := s.saveTasks(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID, tasks); err != nil {
			return c.Reply("⚠️ 删除失败: " + err.Error())
		}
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
	if skillCtx.Redis != nil {
		tasks := s.loadTasks(skillCtx.Redis, skillCtx.BotID, skillCtx.ChatID)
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

// ============ Redis 辅助 ============

func (s *ScheduledMessages) redisKey(botID string, chatID int64) string {
	return fmt.Sprintf("sched:%s:%d", botID, chatID)
}

func (s *ScheduledMessages) loadTasks(rdb *redis.Client, botID string, chatID int64) []ScheduledMessage {
	key := s.redisKey(botID, chatID)
	data, err := rdb.Get(context.Background(), key).Result()
	if err != nil {
		return nil
	}
	var tasks []ScheduledMessage
	if err := json.Unmarshal([]byte(data), &tasks); err != nil {
		return nil
	}
	return tasks
}

func (s *ScheduledMessages) saveTasks(rdb *redis.Client, botID string, chatID int64, tasks []ScheduledMessage) error {
	key := s.redisKey(botID, chatID)
	jsonData, err := json.Marshal(tasks)
	if err != nil {
		return err
	}
	return rdb.Set(context.Background(), key, jsonData, 0).Err()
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
