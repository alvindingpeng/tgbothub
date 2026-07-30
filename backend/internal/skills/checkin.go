package skills

// Checkin 签到系统技能
// 功能: 每日签到获得积分，支持连签加成、排行榜，奖励可在技能配置中设置
// 类别: engagement
// 命令: checkin (user), checkin_me (user), checkin_rank (user), checkin_reset (admin)

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	telebot "gopkg.in/telebot.v3"
)

// Checkin 签到系统技能
type Checkin struct{}

const checkinDefaultMessage = "✅ 签到成功！\n👤 {name}\n🎁 本次获得：{points} 积分\n🔥 连续签到：{streak} 天\n💰 累计积分：{total}"

func (s *Checkin) Manifest() SkillManifest {
	return SkillManifest{
		ID:          "checkin",
		Name:        "签到系统",
		Description: "每日签到 · 积分奖励 · 连签加成 · 排行榜",
		Category:    "engagement",
		Icon:        "calendar-check",
		Tier:        "free",
		Version:     "1.0.0",
		ConfigSchema: []ConfigField{
			{Key: "reward_points", Label: "每日签到奖励积分", Type: "number", Default: 10,
				Min: intPtr(1), Max: intPtr(10000), Hint: "每次签到的基础奖励积分"},
			{Key: "streak_bonus", Label: "连签加成(每天)", Type: "number", Default: 5,
				Min: intPtr(0), Max: intPtr(1000), Hint: "连续签到时每多一天额外增加的积分，设 0 关闭加成"},
			{Key: "max_streak_bonus", Label: "连签加成上限", Type: "number", Default: 50,
				Min: intPtr(0), Max: intPtr(10000), Hint: "连签加成的最高额外积分"},
			{Key: "checkin_message", Label: "签到成功文案", Type: "textarea", Default: checkinDefaultMessage,
				Placeholder: checkinDefaultMessage,
				Hint:        "支持变量：{name} 用户名、{points} 本次积分、{streak} 连签天数、{total} 累计积分"},
			{Key: "rank_size", Label: "排行榜显示人数", Type: "number", Default: 10,
				Min: intPtr(3), Max: intPtr(50), Hint: "/checkin_rank 显示的名次数量"},
		},
	}
}

func (s *Checkin) Priority() int { return 5 }

func (s *Checkin) Commands() []SkillCommand {
	return []SkillCommand{
		{Name: "checkin", Description: "每日签到，获得积分奖励", AdminOnly: false, Handler: s.handleCheckin,
			Usage: "/checkin", Examples: []string{"/checkin"}},
		{Name: "checkin_me", Description: "查看我的签到与积分", AdminOnly: false, Handler: s.handleMe,
			Usage: "/checkin_me", Examples: []string{"/checkin_me"}},
		{Name: "checkin_rank", Description: "查看本群积分排行榜", AdminOnly: false, Handler: s.handleRank,
			Usage: "/checkin_rank", Examples: []string{"/checkin_rank"}},
		{Name: "checkin_reset", Description: "清空本群签到积分（管理员）", AdminOnly: true, Handler: s.handleReset,
			Usage: "/checkin_reset confirm", Examples: []string{"/checkin_reset confirm"}},
	}
}

// ============ 事件处理（本技能只处理命令） ============

func (s *Checkin) HandleMessage(ctx SkillContext, msg *telebot.Message) error     { return nil }
func (s *Checkin) HandleCallback(ctx SkillContext, cb *telebot.Callback) error    { return nil }
func (s *Checkin) HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error  { return nil }
func (s *Checkin) HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error { return nil }

// ============ 命令处理 ============

func checkinDisplayName(u *telebot.User) string {
	if u == nil {
		return "未知用户"
	}
	name := strings.TrimSpace(u.FirstName + " " + u.LastName)
	if name == "" {
		name = u.Username
	}
	if name == "" {
		name = fmt.Sprintf("用户%d", u.ID)
	}
	return name
}

func (s *Checkin) handleCheckin(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil || msg.Sender == nil {
		return nil
	}
	sctx := getSkillCtx(c)
	if sctx.DB == nil {
		return c.Reply("⚠️ 服务不可用，请稍后重试")
	}

	userID := msg.Sender.ID
	name := checkinDisplayName(msg.Sender)
	now := time.Now()
	today := now.Format("2006-01-02")

	// 快速路径：Redis 去重（非权威，DB 唯一约束兜底）
	bg, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if sctx.Redis != nil {
		key := fmt.Sprintf("checkin:%s:%d:%d:%s", sctx.BotID, sctx.ChatID, userID, today)
		ok, err := sctx.Redis.SetNX(bg, key, "1", 26*time.Hour).Result()
		if err == nil && !ok {
			return c.Reply("📅 您今天已经签到过了，明天再来吧～")
		}
	}

	// 读取当前累计状态
	var curPoints int64
	var curStreak, bestStreak, totalCheckins int
	var lastCheckin *time.Time
	err := sctx.DB.QueryRow(bg,
		`SELECT points, current_streak, best_streak, total_checkins, last_checkin
		   FROM user_points WHERE bot_id=$1 AND chat_id=$2 AND user_id=$3`,
		sctx.BotID, sctx.ChatID, userID).Scan(&curPoints, &curStreak, &bestStreak, &totalCheckins, &lastCheckin)
	if err != nil {
		// 无记录视为新用户
		curPoints, curStreak, bestStreak, totalCheckins, lastCheckin = 0, 0, 0, 0, nil
	}

	// DB 层今日已签兜底
	if lastCheckin != nil && lastCheckin.Format("2006-01-02") == today {
		return c.Reply("📅 您今天已经签到过了，明天再来吧～")
	}

	// 计算连签
	streak := 1
	yesterday := now.AddDate(0, 0, -1).Format("2006-01-02")
	if lastCheckin != nil && lastCheckin.Format("2006-01-02") == yesterday {
		streak = curStreak + 1
	}

	// 计算奖励（基础 + 连签加成，加成有上限）
	reward := getIntConfig(sctx.Config, "reward_points", 10)
	bonusPer := getIntConfig(sctx.Config, "streak_bonus", 5)
	bonusCap := getIntConfig(sctx.Config, "max_streak_bonus", 50)
	bonus := (streak - 1) * bonusPer
	if bonus > bonusCap {
		bonus = bonusCap
	}
	gained := reward + bonus

	// 写入签到流水（唯一约束兜底并发/重复）
	tag, err := sctx.DB.Exec(bg,
		`INSERT INTO checkin_records (bot_id, chat_id, user_id, user_name, checkin_date, points, streak)
		 VALUES ($1,$2,$3,$4,$5,$6,$7)
		 ON CONFLICT (bot_id, chat_id, user_id, checkin_date) DO NOTHING`,
		sctx.BotID, sctx.ChatID, userID, name, today, gained, streak)
	if err != nil {
		return c.Reply("⚠️ 签到失败，请稍后重试")
	}
	if tag.RowsAffected() == 0 {
		return c.Reply("📅 您今天已经签到过了，明天再来吧～")
	}

	// 更新累计积分
	newBest := bestStreak
	if streak > newBest {
		newBest = streak
	}
	_, err = sctx.DB.Exec(bg,
		`INSERT INTO user_points (bot_id, chat_id, user_id, user_name, points, total_checkins, current_streak, best_streak, last_checkin, updated_at)
		 VALUES ($1,$2,$3,$4,$5,1,$6,$7,$8,NOW())
		 ON CONFLICT (bot_id, chat_id, user_id) DO UPDATE SET
		   user_name=$4,
		   points=user_points.points+$5,
		   total_checkins=user_points.total_checkins+1,
		   current_streak=$6,
		   best_streak=GREATEST(user_points.best_streak,$7),
		   last_checkin=$8,
		   updated_at=NOW()`,
		sctx.BotID, sctx.ChatID, userID, name, gained, streak, newBest, today)
	if err != nil {
		return c.Reply("⚠️ 签到失败，请稍后重试")
	}

	total := curPoints + int64(gained)
	tpl := getStringConfig(sctx.Config, "checkin_message", checkinDefaultMessage)
	reply := strings.NewReplacer(
		"{name}", name,
		"{points}", strconv.Itoa(gained),
		"{streak}", strconv.Itoa(streak),
		"{total}", strconv.FormatInt(total, 10),
	).Replace(tpl)

	if sctx.Logger != nil {
		sctx.Logger("checkin", "checkin", fmt.Sprintf("user=%d points=%d streak=%d", userID, gained, streak))
	}
	return c.Reply(reply)
}

func (s *Checkin) handleMe(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil || msg.Sender == nil {
		return nil
	}
	sctx := getSkillCtx(c)
	if sctx.DB == nil {
		return c.Reply("⚠️ 服务不可用，请稍后重试")
	}
	bg, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var points int64
	var curStreak, bestStreak, totalCheckins int
	var lastCheckin *time.Time
	err := sctx.DB.QueryRow(bg,
		`SELECT points, current_streak, best_streak, total_checkins, last_checkin
		   FROM user_points WHERE bot_id=$1 AND chat_id=$2 AND user_id=$3`,
		sctx.BotID, sctx.ChatID, msg.Sender.ID).Scan(&points, &curStreak, &bestStreak, &totalCheckins, &lastCheckin)
	if err != nil {
		return c.Reply("📋 您还没有签到记录，发送 /checkin 开始第一次签到吧！")
	}

	today := time.Now().Format("2006-01-02")
	status := "❌ 今日未签到"
	if lastCheckin != nil && lastCheckin.Format("2006-01-02") == today {
		status = "✅ 今日已签到"
	}
	// 排名
	var rank int
	_ = sctx.DB.QueryRow(bg,
		`SELECT COUNT(*)+1 FROM user_points WHERE bot_id=$1 AND chat_id=$2 AND points > $3`,
		sctx.BotID, sctx.ChatID, points).Scan(&rank)

	return c.Reply(fmt.Sprintf(
		"📋 %s 的签到信息\n%s\n💰 累计积分：%d\n🔥 当前连签：%d 天（最佳 %d 天）\n📅 累计签到：%d 次\n🏆 当前排名：第 %d 名",
		checkinDisplayName(msg.Sender), status, points, curStreak, bestStreak, totalCheckins, rank))
}

func (s *Checkin) handleRank(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}
	sctx := getSkillCtx(c)
	if sctx.DB == nil {
		return c.Reply("⚠️ 服务不可用，请稍后重试")
	}
	bg, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	size := getIntConfig(sctx.Config, "rank_size", 10)
	rows, err := sctx.DB.Query(bg,
		`SELECT user_name, points, current_streak FROM user_points
		  WHERE bot_id=$1 AND chat_id=$2 ORDER BY points DESC, updated_at ASC LIMIT $3`,
		sctx.BotID, sctx.ChatID, size)
	if err != nil {
		return c.Reply("⚠️ 查询失败，请稍后重试")
	}
	defer rows.Close()

	var sb strings.Builder
	sb.WriteString("🏆 本群积分排行榜\n")
	medals := []string{"🥇", "🥈", "🥉"}
	i := 0
	for rows.Next() {
		var name string
		var points int64
		var streak int
		if err := rows.Scan(&name, &points, &streak); err != nil {
			continue
		}
		i++
		prefix := fmt.Sprintf("%2d.", i)
		if i <= len(medals) {
			prefix = medals[i-1]
		}
		sb.WriteString(fmt.Sprintf("%s %s — %d 分（连签 %d 天）\n", prefix, name, points, streak))
	}
	if i == 0 {
		return c.Reply("🏆 本群还没有人签到，发送 /checkin 抢占第一名吧！")
	}
	return c.Reply(sb.String())
}

func (s *Checkin) handleReset(c telebot.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil {
		return nil
	}
	if !isAdmin(c) {
		return c.Reply("⚠️ 仅管理员可使用此命令")
	}
	sctx := getSkillCtx(c)
	if sctx.DB == nil {
		return c.Reply("⚠️ 服务不可用，请稍后重试")
	}
	args := strings.Fields(msg.Text)
	if len(args) < 2 || args[1] != "confirm" {
		return c.Reply("⚠️ 此操作将清空本群所有用户的签到积分且不可恢复！\n确认请发送：/checkin_reset confirm")
	}
	bg, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err1 := sctx.DB.Exec(bg, `DELETE FROM user_points WHERE bot_id=$1 AND chat_id=$2`, sctx.BotID, sctx.ChatID)
	_, err2 := sctx.DB.Exec(bg, `DELETE FROM checkin_records WHERE bot_id=$1 AND chat_id=$2`, sctx.BotID, sctx.ChatID)
	if err1 != nil || err2 != nil {
		return c.Reply("⚠️ 重置失败，请稍后重试")
	}
	if sctx.Logger != nil {
		sctx.Logger("checkin_reset", "checkin", fmt.Sprintf("chat=%d by=%d", sctx.ChatID, msg.Sender.ID))
	}
	return c.Reply("✅ 本群签到积分已全部清空")
}
