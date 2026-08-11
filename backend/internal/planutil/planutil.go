// Package planutil 提供全站统一的会员等级（plan）工具：
//   - 有效等级计算：读取 users.plan + plan_expires_at，已过期则惰性降级为 free（写回数据库）
//   - 配额读取：统一从 plan_features 表读取数值/字符串型权益
//   - 等级比较：free < pro < enterprise
//
// 所有需要判断会员等级或配额的代码（handlers / botengine / skills）都应使用本包，
// 避免散落的 `SELECT plan FROM users` 导致过期会员仍享受付费权益。
package planutil

import (
	"context"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// planRank 等级排序，值越大权益越高。
var planRank = map[string]int{"free": 1, "pro": 2, "enterprise": 3}

// Rank 返回等级序号（未知等级按 free 处理）。
func Rank(plan string) int {
	if r, ok := planRank[plan]; ok {
		return r
	}
	return planRank["free"]
}

// Allows 判断用户等级 userPlan 是否满足最低要求 minPlan。
func Allows(userPlan, minPlan string) bool {
	return Rank(userPlan) >= Rank(minPlan)
}

// expireUserSQL 惰性降级：将已过期的付费用户降为 free 并清空到期时间。
const expireUserSQL = `
UPDATE users SET plan='free', plan_expires_at=NULL, updated_at=NOW()
 WHERE id=$1 AND plan<>'free' AND plan_expires_at IS NOT NULL AND plan_expires_at < NOW()`

// EffectivePlanByUser 返回用户的"有效等级"。
// 若付费等级已过期，先降级为 free 再返回。任何错误均回退为 free。
func EffectivePlanByUser(ctx context.Context, db *pgxpool.Pool, userID string) string {
	if db == nil || userID == "" {
		return "free"
	}
	_, _ = db.Exec(ctx, expireUserSQL, userID)
	var plan string
	_ = db.QueryRow(ctx, `SELECT plan FROM users WHERE id=$1`, userID).Scan(&plan)
	if _, ok := planRank[plan]; !ok {
		return "free"
	}
	return plan
}

// EffectivePlanByBot returns the plan of the workspace that owns the bot.
func EffectivePlanByBot(ctx context.Context, db *pgxpool.Pool, botID string) string {
	if db == nil || botID == "" {
		return "free"
	}
	var tenantID string
	_ = db.QueryRow(ctx, `SELECT tenant_id FROM bots WHERE id=$1`, botID).Scan(&tenantID)
	return EffectivePlanByTenant(ctx, db, tenantID)
}

func EffectivePlanByTenant(ctx context.Context, db *pgxpool.Pool, tenantID string) string {
	if db == nil || tenantID == "" {
		return "free"
	}
	_, _ = db.Exec(ctx, `WITH expired AS (
		UPDATE subscriptions SET status='expired',updated_at=NOW()
		WHERE tenant_id=$1 AND status='active' AND current_period_end<NOW() RETURNING tenant_id
	) UPDATE tenants SET plan='free' WHERE id IN(SELECT tenant_id FROM expired)`, tenantID)
	var plan string
	_ = db.QueryRow(ctx, `SELECT plan FROM tenants WHERE id=$1`, tenantID).Scan(&plan)
	if _, ok := planRank[plan]; !ok {
		return "free"
	}
	return plan
}

// FeatureStr 从 plan_features 读取字符串型权益值；不存在或为空返回 fallback。
func FeatureStr(ctx context.Context, db *pgxpool.Pool, plan, key, fallback string) string {
	if db == nil {
		return fallback
	}
	var v string
	if err := db.QueryRow(ctx,
		`SELECT feature_value FROM plan_features WHERE plan=$1 AND feature_key=$2`,
		plan, key).Scan(&v); err != nil || strings.TrimSpace(v) == "" {
		return fallback
	}
	return strings.TrimSpace(v)
}

// FeatureInt 从 plan_features 读取数值型配额；约定 -1 表示不限。
// 不存在或解析失败返回 def。
func FeatureInt(ctx context.Context, db *pgxpool.Pool, plan, key string, def int) int {
	raw := FeatureStr(ctx, db, plan, key, "")
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	return n
}
