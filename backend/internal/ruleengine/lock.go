package ruleengine

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// R7 水平扩展：基于 Redis SET NX 的轻量分布式锁。
//
// 用途：多实例（多 bot-worker / 多节点）部署时，防止同一定时任务在
// 同一时间窗口被多个实例重复触发。锁自动过期（ttl），无需显式续租；
// 持锁实例崩溃后锁最迟 ttl 后自动释放，不会造成死锁。
//
// 语义说明：
//   - AcquireLock 返回 true 表示本实例抢到锁，可以执行；
//   - 返回 false 表示其它实例已在执行（或 Redis 异常时的保守放行策略见调用方）；
//   - rdb 为 nil（未配置 Redis）时返回 true —— 单实例部署退化为无锁模式，行为不变。
func AcquireLock(ctx context.Context, rdb *redis.Client, key string, ttl time.Duration) bool {
	if rdb == nil {
		return true // 无 Redis：单实例模式，直接放行
	}
	ok, err := rdb.SetNX(ctx, key, "1", ttl).Result()
	if err != nil {
		// Redis 异常时保守放行：宁可单实例重复兜底，也不让调度停摆。
		// （执行侧仍有 rule_schedule_state 幂等判断兜底）
		return true
	}
	return ok
}

// ReleaseLock 主动释放锁（执行完成后调用，缩短锁占用窗口）。
// 注意：简单 DEL，不校验持有者。因为锁 ttl 很短（秒级）且 key 按
// 规则+时间窗隔离，误删他人锁的窗口极小，且有幂等状态兜底。
func ReleaseLock(ctx context.Context, rdb *redis.Client, key string) {
	if rdb == nil {
		return
	}
	rdb.Del(ctx, key)
}
