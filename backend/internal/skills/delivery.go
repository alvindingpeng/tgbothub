package skills

import (
	"context"
	"errors"
	"github.com/telegrambothub/backend/internal/skillmetrics"
	"net"
	"time"

	"github.com/jackc/pgx/v5"
)

var errDailyQuota = errors.New("daily quota reached")

// A confirmed send can outlive the worker that was about to advance next_run.
// Returning true on replay lets the caller finish cleanup without sending again.
func deliver(ctx SkillContext, skill, source string, due int64, send func() error) bool {
	if ctx.DB == nil || source == "" {
		return false
	}
	bg := context.Background()
	var id string
	var generation int64
	err := ctx.DB.QueryRow(bg, `INSERT INTO skill_deliveries AS d
		(bot_id,chat_id,skill_id,source_id,due_at,state) VALUES ($1,$2,$3,$4,$5,'sending')
		ON CONFLICT (bot_id,chat_id,skill_id,source_id,due_at) DO UPDATE SET
		state='sending',attempts=d.attempts+1,generation=d.generation+1,updated_at=now()
		WHERE d.state='retry' AND d.next_attempt<=now()
		RETURNING id,generation`, ctx.BotID, ctx.ChatID, skill, source, due).Scan(&id, &generation)
	if errors.Is(err, pgx.ErrNoRows) {
		var sent bool
		err = ctx.DB.QueryRow(bg, `SELECT state='sent' FROM skill_deliveries
			WHERE bot_id=$1 AND chat_id=$2 AND skill_id=$3 AND source_id=$4 AND due_at=$5`,
			ctx.BotID, ctx.ChatID, skill, source, due).Scan(&sent)
		return err == nil && sent
	}
	if err != nil {
		return false
	}
	state := "sent"
	start := time.Now()
	sendErr := send()
	skillmetrics.Observe(skill, "delivery", time.Since(start), sendErr != nil)
	if sendErr != nil {
		if errors.Is(sendErr, errDailyQuota) {
			_, _ = ctx.DB.Exec(bg, `UPDATE skill_deliveries SET state='retry',attempts=attempts-1,
				next_attempt=date_trunc('day',now())+interval '1 day',updated_at=now()
				WHERE id=$1 AND generation=$2 AND state='sending'`, id, generation)
			return false
		}
		state = "retry"
		var netErr net.Error
		if errors.As(sendErr, &netErr) || errors.Is(sendErr, context.Canceled) {
			state = "unknown"
		}
	}
	tag, err := ctx.DB.Exec(bg, `UPDATE skill_deliveries SET
		state=CASE WHEN $3='retry' AND attempts>=5 THEN 'failed' ELSE $3 END,
		next_attempt=now()+interval '30 seconds' * power(2,attempts-1),updated_at=now()
		WHERE id=$1 AND generation=$2 AND state='sending'`, id, generation, state)
	return err == nil && tag.RowsAffected() == 1 && state == "sent"
}
