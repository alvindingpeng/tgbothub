package skills

import (
	"context"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	telebot "gopkg.in/telebot.v3"
)

// MemberCountRefresher 周期性刷新群组成员数。
//
// 背景: 群组成员数原本被硬编码为 0（见 ensureChatRegistered），导致群组管理
// 页面永远显示 0。已在消息驱动注册时改为实时拉取（带 30 分钟 TTL 缓存）。
// 但从不发言的"沉默群组"不会触发消息注册，因此其成员数永远是 0。本刷新器
// 作为兜底，周期性把成员数为 0 或较长时间未更新的群组补齐。
//
// 节流: 每次 tick 只处理有限条（membersPerTick），优先处理 member_count=0
// 的脏数据；FetchChatMemberCount 本身还有 30 分钟 TTL 缓存，二者叠加确保
// 不会频繁调用 Telegram API。
type MemberCountRefresher struct{}

const membersPerTick = 20

// TickRefresh 扫描本 bot 下需要刷新成员数的群组并补齐。
func (r *MemberCountRefresher) TickRefresh(
	botID string,
	db *pgxpool.Pool,
	rdb *redis.Client,
	bot *telebot.Bot,
	logger func(action, skill, detail string),
) {
	if db == nil || bot == nil {
		return
	}
	ctx := context.Background()
	rows, err := db.Query(ctx,
		`SELECT id, type FROM chats
		 WHERE bot_id = $1 AND type IN ('group', 'supergroup')
		   AND (member_count = 0 OR updated_at < NOW() - INTERVAL '30 minutes')
		 ORDER BY updated_at ASC
		 LIMIT $2`,
		botID, membersPerTick)
	if err != nil {
		if logger != nil {
			logger("error", "membercount", "查询待刷新群组失败: "+err.Error())
		}
		return
	}
	defer rows.Close()

	refreshed := 0
	for rows.Next() {
		var id int64
		var ctype string
		if err := rows.Scan(&id, &ctype); err != nil {
			continue
		}
		count := FetchChatMemberCount(bot, id, ctype)
		if count <= 0 {
			continue
		}
		if _, err := db.Exec(ctx,
			`UPDATE chats SET member_count = $3, updated_at = NOW() WHERE bot_id = $1 AND id = $2`,
			botID, id, count); err != nil {
			if logger != nil {
				logger("error", "membercount", "更新群组成员数失败 id="+strconv.FormatInt(id, 10)+": "+err.Error())
			}
			continue
		}
		refreshed++
	}
	if refreshed > 0 && logger != nil {
		logger("refresh", "membercount", "本 tick 刷新群组成员数 "+strconv.Itoa(refreshed)+" 个")
	}
}
