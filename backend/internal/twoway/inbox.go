package twoway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/telegrambothub/backend/internal/taskqueue"
	telebot "gopkg.in/telebot.v3"
)

const TaskKind = "two_way_copy"

type CopyTask struct {
	LinkID         string `json:"link_id"`
	Direction      string `json:"direction"`
	FromChatID     int64  `json:"from_chat_id"`
	MessageID      int    `json:"message_id"`
	ToChatID       int64  `json:"to_chat_id"`
	TelegramUserID int64  `json:"telegram_user_id,omitempty"`
	DisplayName    string `json:"display_name,omitempty"`
}

type inboxConfig struct {
	ID             string
	TenantID       string
	OwnerID        int64
	OperatorIDs    []int64
	WelcomeMessage string
	RateLimit      int
}

func IsCommand(text string) bool { return strings.HasPrefix(strings.TrimSpace(text), "/") }

// ProcessPrivateMessage persists routing before delivery and enqueues the copy in the same transaction.
func ProcessPrivateMessage(ctx context.Context, db *pgxpool.Pool, botID string, bot *telebot.Bot, msg *telebot.Message) (bool, error) {
	if msg == nil || msg.Chat == nil || msg.Sender == nil || msg.Chat.Type != telebot.ChatPrivate || IsCommand(msg.Text) {
		return false, nil
	}
	var cfg inboxConfig
	err := db.QueryRow(ctx, `SELECT id,tenant_id,owner_telegram_user_id,
		COALESCE(NULLIF(operator_telegram_user_ids, ARRAY[]::BIGINT[]), ARRAY[owner_telegram_user_id]),
		welcome_message,rate_limit_per_minute FROM two_way_inboxes WHERE bot_id=$1 AND enabled=TRUE`, botID).
		Scan(&cfg.ID, &cfg.TenantID, &cfg.OwnerID, &cfg.OperatorIDs, &cfg.WelcomeMessage, &cfg.RateLimit)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return true, err
	}
	cfg.OperatorIDs = NormalizeOperatorIDs(cfg.OperatorIDs, cfg.OwnerID)
	if isOperator(cfg.OperatorIDs, cfg.OwnerID, msg.Sender.ID) {
		return true, enqueueOperatorReply(ctx, db, botID, cfg, msg)
	}
	return true, enqueueCustomerMessage(ctx, db, botID, bot, cfg, msg)
}

func enqueueCustomerMessage(ctx context.Context, db *pgxpool.Pool, botID string, bot *telebot.Bot, cfg inboxConfig, msg *telebot.Message) error {
	var blocked bool
	if err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM two_way_blocked_users WHERE inbox_id=$1 AND telegram_user_id=$2)`, cfg.ID, msg.Sender.ID).Scan(&blocked); err != nil {
		return err
	}
	if blocked {
		return nil
	}
	var recent int
	if err := db.QueryRow(ctx, `SELECT COUNT(*) FROM two_way_message_links l JOIN two_way_conversations c ON c.id=l.conversation_id WHERE c.inbox_id=$1 AND c.telegram_user_id=$2 AND l.direction='customer_to_operator' AND l.created_at>NOW()-INTERVAL '1 minute'`, cfg.ID, msg.Sender.ID).Scan(&recent); err != nil {
		return err
	}
	if recent >= cfg.RateLimit {
		_, _ = bot.Send(msg.Chat, "消息发送过于频繁，请稍后再试。")
		return nil
	}

	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	displayName := strings.TrimSpace(msg.Sender.FirstName + " " + msg.Sender.LastName)
	var conversationID string
	operatorID := int64(0)
	created := false
	// Serialize new conversations on the inbox row so the round-robin cursor and
	// the sticky assignment are selected exactly once under concurrent messages.
	var lockedInboxID string
	if err = tx.QueryRow(ctx, `SELECT id FROM two_way_inboxes WHERE id=$1 FOR UPDATE`, cfg.ID).Scan(&lockedInboxID); err != nil {
		return err
	}
	err = tx.QueryRow(ctx, `SELECT id,COALESCE(assigned_operator_telegram_user_id,$3) FROM two_way_conversations
		WHERE inbox_id=$1 AND telegram_user_id=$2 FOR UPDATE`, cfg.ID, msg.Sender.ID, cfg.OwnerID).Scan(&conversationID, &operatorID)
	if errors.Is(err, pgx.ErrNoRows) {
		var cursor int64
		var operatorIDs []int64
		var ownerID int64
		if err = tx.QueryRow(ctx, `UPDATE two_way_inboxes SET operator_cursor=operator_cursor+1 WHERE id=$1
			RETURNING operator_cursor-1,COALESCE(NULLIF(operator_telegram_user_ids, ARRAY[]::BIGINT[]), ARRAY[owner_telegram_user_id]),owner_telegram_user_id`, cfg.ID).Scan(&cursor, &operatorIDs, &ownerID); err != nil {
			return err
		}
		operatorID = nextOperator(NormalizeOperatorIDs(operatorIDs, ownerID), cursor, ownerID)
		err = tx.QueryRow(ctx, `INSERT INTO two_way_conversations(tenant_id,inbox_id,bot_id,telegram_user_id,telegram_chat_id,username,display_name,assigned_operator_telegram_user_id)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, cfg.TenantID, cfg.ID, botID, msg.Sender.ID, msg.Chat.ID, msg.Sender.Username, displayName, operatorID).Scan(&conversationID)
		if err != nil {
			return err
		}
		created = true
	} else if err != nil {
		return err
	} else {
		if operatorID == 0 {
			operatorID = cfg.OwnerID
			if _, err = tx.Exec(ctx, `UPDATE two_way_conversations SET assigned_operator_telegram_user_id=$2 WHERE id=$1`, conversationID, operatorID); err != nil {
				return err
			}
		}
		if _, err = tx.Exec(ctx, `UPDATE two_way_conversations SET telegram_chat_id=$2,username=$3,display_name=$4,status='open',last_message_at=NOW(),updated_at=NOW() WHERE id=$1`, conversationID, msg.Chat.ID, msg.Sender.Username, displayName); err != nil {
			return err
		}
	}
	var linkID string
	err = tx.QueryRow(ctx, `INSERT INTO two_way_message_links(tenant_id,conversation_id,bot_id,direction,source_chat_id,source_message_id)
		VALUES($1,$2,$3,'customer_to_operator',$4,$5) ON CONFLICT(bot_id,source_chat_id,source_message_id) DO NOTHING RETURNING id`,
		cfg.TenantID, conversationID, botID, msg.Chat.ID, msg.ID).Scan(&linkID)
	if errors.Is(err, pgx.ErrNoRows) {
		return tx.Commit(ctx)
	}
	if err != nil {
		return err
	}
	payload, _ := json.Marshal(CopyTask{LinkID: linkID, Direction: "customer_to_operator", FromChatID: msg.Chat.ID, MessageID: msg.ID, ToChatID: operatorID, TelegramUserID: msg.Sender.ID, DisplayName: displayName})
	if err = taskqueue.EnqueueTx(ctx, tx, botID, TaskKind, payload); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	if created && cfg.WelcomeMessage != "" {
		_, _ = bot.Send(msg.Chat, cfg.WelcomeMessage)
	}
	return nil
}

func isOperator(operatorIDs []int64, ownerID, candidate int64) bool {
	if candidate == ownerID {
		return true
	}
	for _, operatorID := range operatorIDs {
		if candidate == operatorID {
			return true
		}
	}
	return false
}

func NormalizeOperatorIDs(operatorIDs []int64, ownerID int64) []int64 {
	if ownerID <= 0 {
		return nil
	}
	result := []int64{ownerID}
	seen := map[int64]bool{ownerID: true}
	for _, operatorID := range operatorIDs {
		if operatorID > 0 && !seen[operatorID] {
			result = append(result, operatorID)
			seen[operatorID] = true
		}
	}
	return result
}

func nextOperator(operatorIDs []int64, offset, fallback int64) int64 {
	if len(operatorIDs) == 0 {
		return fallback
	}
	return operatorIDs[offset%int64(len(operatorIDs))]
}

func enqueueOperatorReply(ctx context.Context, db *pgxpool.Pool, botID string, cfg inboxConfig, msg *telebot.Message) error {
	if msg.ReplyTo == nil {
		return nil
	}
	var conversationID string
	var customerChatID, customerID int64
	err := db.QueryRow(ctx, `SELECT c.id,c.telegram_chat_id,c.telegram_user_id FROM two_way_message_links l JOIN two_way_conversations c ON c.id=l.conversation_id
		WHERE l.bot_id=$1 AND l.direction='customer_to_operator' AND l.target_chat_id=$2 AND l.target_message_id=$3 AND c.assigned_operator_telegram_user_id=$4`, botID, msg.Chat.ID, msg.ReplyTo.ID, msg.Sender.ID).
		Scan(&conversationID, &customerChatID, &customerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var linkID string
	err = tx.QueryRow(ctx, `INSERT INTO two_way_message_links(tenant_id,conversation_id,bot_id,direction,source_chat_id,source_message_id)
		VALUES($1,$2,$3,'operator_to_customer',$4,$5) ON CONFLICT(bot_id,source_chat_id,source_message_id) DO NOTHING RETURNING id`,
		cfg.TenantID, conversationID, botID, msg.Chat.ID, msg.ID).Scan(&linkID)
	if errors.Is(err, pgx.ErrNoRows) {
		return tx.Commit(ctx)
	}
	if err != nil {
		return err
	}
	payload, _ := json.Marshal(CopyTask{LinkID: linkID, Direction: "operator_to_customer", FromChatID: msg.Chat.ID, MessageID: msg.ID, ToChatID: customerChatID, TelegramUserID: customerID})
	if err = taskqueue.EnqueueTx(ctx, tx, botID, TaskKind, payload); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func Deliver(ctx context.Context, db *pgxpool.Pool, bot *telebot.Bot, task CopyTask) error {
	stored := &telebot.StoredMessage{ChatID: task.FromChatID, MessageID: strconv.Itoa(task.MessageID)}
	var options []interface{}
	if task.Direction == "customer_to_operator" {
		label := strings.TrimSpace(task.DisplayName)
		if label == "" {
			label = "Telegram 用户"
		}
		markup := &telebot.ReplyMarkup{}
		markup.Inline(markup.Row(markup.URL("👤 "+label, fmt.Sprintf("tg://user?id=%d", task.TelegramUserID))))
		options = append(options, &telebot.SendOptions{ReplyMarkup: markup})
	}
	copied, err := bot.Copy(telebot.ChatID(task.ToChatID), stored, options...)
	if err != nil {
		_, _ = db.Exec(ctx, `UPDATE two_way_message_links SET delivery_status='failed',error=$2 WHERE id=$1`, task.LinkID, err.Error())
		return err
	}
	_, err = db.Exec(ctx, `UPDATE two_way_message_links SET target_chat_id=$2,target_message_id=$3,delivery_status='delivered',error='',delivered_at=NOW() WHERE id=$1`, task.LinkID, task.ToChatID, copied.ID)
	return err
}
