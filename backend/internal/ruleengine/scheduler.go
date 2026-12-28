package ruleengine

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// LoadScheduledRules 加载本 bot（或全局）下所有启用的「定时触发」规则。
// 定时规则必须指定目标群组（chat_id），否则无法执行，会被跳过。
func LoadScheduledRules(ctx context.Context, db *pgxpool.Pool, botID string) ([]Rule, error) {
	rows, err := db.Query(ctx,
		`SELECT id, tenant_id, bot_id, chat_id, name, description,
		        trigger, conditions, actions, priority, enabled, created_at, updated_at, published_version
		 FROM rules
		 WHERE enabled = true AND trigger->>'type' = 'scheduled'
		   AND tenant_id = (SELECT tenant_id FROM bots WHERE id=$1)
		   AND (bot_id IS NULL OR bot_id = $1)
		 ORDER BY priority DESC`, botID)
	if err != nil {
		return nil, fmt.Errorf("load scheduled rules: %w", err)
	}
	defer rows.Close()

	var rules []Rule
	for rows.Next() {
		var r Rule
		var triggerJSON, conditionsJSON, actionsJSON []byte
		if err := rows.Scan(&r.ID, &r.TenantID, &r.BotID, &r.ChatID,
			&r.Name, &r.Description,
			&triggerJSON, &conditionsJSON, &actionsJSON,
			&r.Priority, &r.Enabled, &r.CreatedAt, &r.UpdatedAt, &r.Version); err != nil {
			continue
		}
		json.Unmarshal(triggerJSON, &r.Trigger)
		json.Unmarshal(conditionsJSON, &r.Conditions)
		json.Unmarshal(actionsJSON, &r.Actions)
		if r.ChatID == nil {
			continue // 定时规则必须有目标群
		}
		rules = append(rules, r)
	}
	if rules == nil {
		rules = []Rule{}
	}
	return rules, nil
}

// TickScheduledRules 调度器每轮调用：找出到期的「定时触发」规则并执行。
// logger 签名与 skills/scheduler.go 的 schedLogger 一致：func(action, skill, detail string)。
func (engine *Engine) TickScheduledRules(ctx context.Context, botID string, logger func(string, string, string)) {
	db, bot := engine.DB, engine.Bot
	if db == nil || bot == nil {
		return
	}
	if err := engine.recoverRuns(ctx, botID); err != nil {
		logger("scheduled", "recover", err.Error())
		return
	}
	rules, err := LoadScheduledRules(ctx, db, botID)
	if err != nil {
		logger("scheduled", "load", err.Error())
		return
	}
	if len(rules) == 0 {
		return
	}
	now := time.Now()
	for _, rule := range rules {
		rule.BotID = &botID
		run, err := engine.claimSchedule(ctx, rule, now)
		if err != nil {
			logger("scheduled", "claim", err.Error())
			continue
		}
		if run == nil {
			continue
		}
		rule.run = run
		results := engine.ExecuteScheduled(ctx, rule)
		LogRuleExecution(ctx, db, rule.ID, botID, *rule.ChatID, 0, "", TriggerScheduled, true, "scheduled", strings.Join(results, "; "))
	}
}

// scheduledDue 判断规则是否到期，并返回下一次预计触发时间（用于日志/调度）。
func scheduledDue(rule Rule, last, now time.Time) (bool, time.Time) {
	cfg := rule.Trigger.Config
	mode := getStringConfig(cfg, "mode", "interval")

	if mode == "daily" {
		at := getStringConfig(cfg, "at", "09:00")
		tz := getStringConfig(cfg, "tz", "Asia/Shanghai")
		loc, err := time.LoadLocation(tz)
		if err != nil {
			loc = time.UTC
		}
		nowLocal := now.In(loc)
		atMin := parseHHMM(at)
		todayAt := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), atMin/60, atMin%60, 0, 0, loc)
		if last.IsZero() {
			return !nowLocal.Before(todayAt), todayAt.AddDate(0, 0, 1)
		}
		lastLocal := last.In(loc)
		sameDay := lastLocal.Year() == nowLocal.Year() && lastLocal.YearDay() == nowLocal.YearDay()
		if sameDay && (lastLocal.Hour()*60+lastLocal.Minute()) >= atMin {
			return false, todayAt.AddDate(0, 0, 1) // 今天已触发
		}
		return !nowLocal.Before(todayAt), todayAt.AddDate(0, 0, 1)
	}

	// 默认 interval 模式
	interval := getStringConfig(cfg, "interval", "1h")
	d, err := time.ParseDuration(interval)
	if err != nil || d <= 0 {
		d = time.Hour
	}
	if last.IsZero() {
		return true, now.Add(d)
	}
	if now.Sub(last) >= d {
		return true, last.Add(d)
	}
	return false, last.Add(d)
}

func parseHHMM(s string) int {
	parts := strings.SplitN(s, ":", 2)
	h, m := 0, 0
	if len(parts) >= 1 {
		fmt.Sscanf(parts[0], "%d", &h)
	}
	if len(parts) >= 2 {
		fmt.Sscanf(parts[1], "%d", &m)
	}
	if h < 0 || h > 23 {
		h = 9
	}
	if m < 0 || m > 59 {
		m = 0
	}
	return h*60 + m
}
