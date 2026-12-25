package handlers

import (
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/taskqueue"
	"strconv"
)

// Project only operational metadata. Payloads and provider errors may contain credentials.
func ListTasks(c *gin.Context) {
	if !AuthorizeWorkspace(c, PermissionView) {
		return
	}
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil || page < 1 || page > 100000 {
		Error(c, 400, "invalid page")
		return
	}
	var data []byte
	err = database.Pool.QueryRow(c.Request.Context(), `WITH tasks(source,id,kind,status,attempts,updated_at,bot_id,chat_id,due) AS (
 SELECT 'worker',id,kind,status,attempts,updated_at,bot_id,NULL::text,available_at FROM worker_tasks WHERE tenant_id=$1
 UNION ALL SELECT 'outbox',id,kind,status,attempts,updated_at,NULL,payload->>'chat_id',available_at FROM outbox_events WHERE tenant_id=$1
 UNION ALL SELECT 'webhook',id,'webhook',status,attempts,updated_at,NULL,NULL,available_at FROM webhook_deliveries WHERE tenant_id=$1
 UNION ALL SELECT 'alert',id,'alert',status,attempts,updated_at,NULL,NULL,available_at FROM alert_deliveries WHERE tenant_id=$1
 UNION ALL SELECT 'schedule',d.id,d.skill_id,CASE WHEN d.state='sending' AND d.updated_at<now()-interval '10 minutes' THEN 'unknown' ELSE d.state END,d.attempts,d.updated_at,d.bot_id,d.chat_id::text,d.next_attempt FROM skill_deliveries d JOIN bots b ON b.id=d.bot_id WHERE b.tenant_id=$1
 UNION ALL SELECT 'migration',m.id,'migration',m.status,1,m.updated_at,m.bot_id,NULL,NULL FROM node_migrations m JOIN bots b ON b.id=m.bot_id WHERE b.tenant_id=$1
 UNION ALL SELECT 'automation',id,trigger_type,status,attempt,coalesce(finished_at,started_at,created_at),NULL,NULL,NULL FROM automation_runs WHERE tenant_id=$1
 UNION ALL SELECT 'billing',p.id,'billing',p.status,NULL,coalesce(p.processed_at,p.received_at),NULL,NULL,NULL FROM payment_events p JOIN orders o ON o.id=p.order_id WHERE o.tenant_id=$1
 UNION ALL SELECT 'commerce',p.id,'commerce',p.status,NULL,coalesce(p.processed_at,p.received_at),o.bot_id,NULL,NULL FROM commerce_payment_events p JOIN commerce_orders o ON o.id=p.order_id WHERE o.tenant_id=$1
 ), scoped AS (SELECT *,CASE WHEN status IN ('dead','failed','unknown','error') THEN 'failed'
 WHEN status IN ('pending','running','retry','sending','queued','processing','starting_target') THEN 'active' ELSE 'done' END AS state FROM tasks WHERE $2='' OR source=$2),
 items AS (SELECT * FROM scoped WHERE $3='' OR state=$3 ORDER BY updated_at DESC,source,id LIMIT 30 OFFSET $4)
 SELECT json_build_object('failed',count(*) FILTER(WHERE state='failed'),'active',count(*) FILTER(WHERE state='active'),
 'total',count(*) FILTER(WHERE $3='' OR state=$3),'items',coalesce((SELECT json_agg(i) FROM items i),'[]')) FROM scoped`, middleware.GetTenantID(c), c.Query("source"), c.Query("state"), (page-1)*30).Scan(&data)
	if err != nil {
		Error(c, 500, "task list unavailable")
		return
	}
	c.Data(200, "application/json", data)
}

func RetryTask(c *gin.Context) {
	source, id := c.Param("source"), c.Param("id")
	permission := PermissionAdmin
	if source == "outbox" {
		permission = PermissionPublish
	}
	if !AuthorizeWorkspace(c, permission) {
		return
	}
	if uuid.Validate(id) != nil {
		Error(c, 400, "invalid task")
		return
	}
	ctx, tenant := c.Request.Context(), middleware.GetTenantID(c)
	var query string
	switch source {
	case "worker":
	case "alert":
		query = `UPDATE alert_deliveries d SET status='pending',attempts=0,available_at=now(),updated_at=now(),last_error='' FROM ops_alerts a,alert_channels ch WHERE d.id=$1 AND d.tenant_id=$2 AND d.status='dead' AND a.id=d.alert_id AND a.tenant_id=$2 AND a.status<>'resolved' AND coalesce(a.muted_until,now())<=now() AND ch.id=d.channel_id AND ch.tenant_id=$2 AND ch.enabled AND a.severity=ANY(ch.severities)`
	case "webhook":
		query = `UPDATE webhook_deliveries d SET status='pending',attempts=0,available_at=now(),updated_at=now(),last_error='' FROM event_subscriptions s WHERE d.id=$1 AND d.tenant_id=$2 AND d.status='dead' AND s.id=d.subscription_id AND s.tenant_id=$2 AND s.enabled`
	case "outbox":
		query = `UPDATE outbox_events e SET status='pending',attempts=0,available_at=now(),updated_at=now(),last_error='' FROM bots b JOIN chats c ON b.id=c.bot_id WHERE e.id=$1 AND e.tenant_id=$2 AND e.status='dead' AND b.tenant_id=$2 AND b.id::text=e.payload->>'bot_id' AND c.id::text=e.payload->>'chat_id' AND (e.kind='skill.commands.sync' OR (e.kind='interaction.commands.sync' AND EXISTS(SELECT 1 FROM interaction_versions v WHERE v.bot_id=b.id AND v.chat_id=c.id AND v.status='published' AND v.version::text=e.payload->>'version')))`
	default:
		Error(c, 400, "task does not support replay")
		return
	}
	var ok bool
	var err error
	if source == "worker" {
		ok, err = taskqueue.ReplayDead(ctx, database.Pool, tenant, id)
	} else {
		var tag pgconn.CommandTag
		tag, err = database.Pool.Exec(ctx, query, id, tenant)
		ok = tag.RowsAffected() == 1
	}
	var pgErr *pgconn.PgError
	if err != nil && !(errors.As(err, &pgErr) && pgErr.Code == "23505") {
		Error(c, 500, "task replay failed")
		return
	}
	if !ok {
		Error(c, 409, "task no longer eligible")
		return
	}
	Audit(c, "task.retry", source, id, nil)
	c.JSON(202, gin.H{"status": "pending"})
}
