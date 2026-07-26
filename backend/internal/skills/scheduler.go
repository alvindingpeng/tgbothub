package skills

import (
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	telebot "gopkg.in/telebot.v3"
)

// StartScheduler 启动独立定时任务调度器。
//
// 背景: 定时消息/提醒原本采用"惰性求值"——只在收到群消息时检查到期任务。
// 这在不活跃群组会有很大延迟（P1 问题）。本调度器在 bot-worker 进程内以
// 固定间隔主动扫描数据库里到期的 scheduled_messages / reminders 并发送，
// 彻底摆脱对消息流量的依赖。它与消息 handler 并存: handler 在消息到达时
// 即时检查（零延迟），调度器兜底不活跃群组，二者行为完全一致（复用同一
// 套发送/持久化逻辑）。
//
// stop 通道用于优雅关闭: 收到信号后调度器退出。
func StartScheduler(botID string, bot *telebot.Bot, db *pgxpool.Pool, rdb *redis.Client, stop <-chan struct{}) {
	if db == nil || bot == nil {
		log.Printf("⚠️ [scheduler] 未启动: 缺少 DB 或 Bot 实例")
		return
	}
	const interval = 15 * time.Second
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	// 等待 bot 实例就绪后再首次扫描，避免启动早期发送失败
	time.Sleep(3 * time.Second)
	log.Printf("⏰ [scheduler] 定时任务调度器已启动 (间隔 %s)", interval)

	schedLogger := func(action, skill, detail string) {
		log.Printf("[scheduler:%s] %s: %s", skill, action, detail)
	}

	runTick := func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("⚠️ [scheduler] tick panic 已恢复: %v", r)
			}
		}()
		(&ScheduledMessages{}).TickSendDue(botID, db, rdb, bot, schedLogger)
		(&Reminder{}).TickSendDue(botID, db, rdb, bot, schedLogger)
		(&RSSFeed{}).TickCheck(botID, db, rdb, bot, schedLogger)
		(&MemberCountRefresher{}).TickRefresh(botID, db, rdb, bot, schedLogger)
	}

	runTick() // 首次立即扫描
	for {
		select {
		case <-stop:
			log.Printf("⏰ [scheduler] 收到停止信号，调度器退出")
			return
		case <-ticker.C:
			runTick()
		}
	}
}
