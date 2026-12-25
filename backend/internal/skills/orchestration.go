package skills

import (
	"errors"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/telegrambothub/backend/internal/ruleengine"
	telebot "gopkg.in/telebot.v3"
)

func NewRuleEngine(db *pgxpool.Pool, rdb *redis.Client, bot *telebot.Bot) *ruleengine.Engine {
	engine := ruleengine.NewEngine(db, rdb, bot)
	engine.SendSkill = func(id string, chat *telebot.Chat, command string, cfg map[string]any) error {
		ctx := SkillContext{DB: db, Redis: rdb, Bot: bot, BotID: id, ChatID: chat.ID, Config: cfg}
		var text string
		var err error
		opts := &telebot.SendOptions{}
		switch command {
		case "rules":
			text = (&Rules{}).getRulesText(ctx)
			if !IsRichHTML(text) {
				opts.ParseMode = telebot.ModeMarkdown
			}
		case "checkin_rank":
			text, err = rankText(ctx)
		case "lottery_status":
			text, opts, err = (&Lottery{}).statusText(ctx)
		case "poll_list":
			text, err = (&Polls{}).listText(ctx)
			opts.ParseMode = telebot.ModeMarkdown
		default:
			return errors.New("unsupported skill command")
		}
		if err != nil {
			return err
		}
		var sent *telebot.Message
		if command == "rules" && IsRichHTML(text) {
			sent, err = SendRichContent(ctx, chat, text, opts)
		} else {
			sent, err = bot.Send(chat, text, opts)
		}
		if err == nil && (sent == nil || sent.ID <= 0) {
			return errors.New("missing message receipt")
		}
		return err
	}
	return engine
}
