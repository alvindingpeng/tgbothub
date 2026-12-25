package skills

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	telebot "gopkg.in/telebot.v3"
)

// Redis keeps a short recovery window for worker restarts. The original challenge
// ID is always checked again, so an old timer cannot remove a returning member.
type joinDeadline struct {
	Chat, User     int64
	CaptchaMessage int
	RulesToken     string
	LinkWarn       bool
}

func (d joinDeadline) save(db *redis.Client, bot, key string, value any, delay time.Duration) error {
	data, err := json.Marshal(d)
	if err != nil {
		return err
	}
	index := "join:deadlines:" + bot
	c := context.Background()
	_, err = db.TxPipelined(c, func(p redis.Pipeliner) error {
		p.Set(c, key, value, delay+time.Minute)
		p.ZAdd(c, index, redis.Z{Score: float64(time.Now().Add(delay).UnixMilli()), Member: data})
		p.Expire(c, index, 2*time.Hour)
		return nil
	})
	return err
}

func recoverJoinDeadlines(ctx SkillContext) {
	if ctx.Redis == nil || ctx.LiveConfig == nil {
		return
	}
	index := "join:deadlines:" + ctx.BotID
	c := context.Background()
	due, err := ctx.Redis.ZRangeByScore(c, index, &redis.ZRangeBy{Min: "-inf", Max: strconv.FormatInt(time.Now().UnixMilli(), 10), Count: 256}).Result()
	if err != nil {
		ctx.Logger("error", "scheduler", "读取验证队列失败")
		return
	}
	for _, raw := range due {
		var d joinDeadline
		if json.Unmarshal([]byte(raw), &d) == nil {
			if err := d.expire(ctx); err != nil {
				ctx.Logger("error", "scheduler", "验证超时处理失败")
				continue
			}
		}
		ctx.Redis.ZRem(c, index, raw)
	}
}

// A timeout closes confirmation but keeps a retry marker until Telegram succeeds.
// Leave/rejoin replaces the marker; a stale worker cannot restore the old challenge.
var claimTimeout = redis.NewScript(`local v=redis.call('GET',KEYS[1])
if not v then return 0 end
if v~=ARGV[3] then
  if ARGV[2]=='0' then
    if v~=ARGV[1] then return 0 end
  elseif string.sub(v,1,1)~='{' or cjson.decode(v).message_id~=tonumber(ARGV[2]) then return 0 end
end
local ttl=redis.call('PTTL',KEYS[1])
if ttl<=0 then return 0 end
if not redis.call('SET',KEYS[2],ARGV[4],'NX','EX',30) then return -1 end
redis.call('SET',KEYS[1],ARGV[3],'PX',ttl)
return 1`)

func (d joinDeadline) expire(ctx SkillContext) (err error) {
	ctx.ChatID = d.Chat
	chat, user := &telebot.Chat{ID: d.Chat}, &telebot.User{ID: d.User}
	key := rulesPendingKey(ctx.BotID, d.Chat, d.User)
	if d.CaptchaMessage != 0 {
		key = captchaKey(ctx.BotID, d.Chat, d.User)
	}
	c := context.Background()
	marker := "expired:" + d.RulesToken + ":" + strconv.Itoa(d.CaptchaMessage)
	lock, owner := key+":"+marker, uuid.NewString()
	n, err := claimTimeout.Run(c, ctx.Redis, []string{key, lock}, d.RulesToken, d.CaptchaMessage, marker, owner).Int()
	if err != nil || n == 0 {
		return err
	}
	if n < 0 {
		return errors.New("join timeout in progress")
	}
	defer ctx.Redis.Eval(c, claimRulesPending, []string{lock}, owner)
	defer func() {
		if err == nil {
			err = ctx.Redis.Eval(c, claimRulesPending, []string{key}, marker).Err()
		}
	}()
	if d.CaptchaMessage != 0 {
		return (&Captcha{}).failCaptcha(ctx, chat, user, key, captchaSession{MessageID: d.CaptchaMessage})
	}
	if ctx.LiveConfig == nil {
		return nil
	}
	cfg, ok := ctx.LiveConfig("rules", d.Chat)
	if !ok || cfg["force_accept"] != true || cfg["show_on_join"] == false {
		return nil
	}
	if err := removeUnverified(ctx.Bot, chat, user, false); err != nil {
		return err
	}
	if d.LinkWarn && cfg["link_warn_system"] == true {
		if warn, enabled := ctx.LiveConfig("warn-system", d.Chat); enabled {
			ctx.Config = warn
			if _, _, err := (&WarnSystem{}).addWarn(ctx, d.User, "群规确认超时"); err != nil {
				ctx.Logger("error", "rules", "移出成员成功，但记录警告失败")
			}
		}
		_, _ = ctx.Bot.Send(chat, "⚠️ 新成员未在规定时间内确认群规，已被移出群组。")
	}
	ctx.Logger("accept_timeout", "rules", "群规确认超时，已移出成员")
	return nil
}

// telebot v3 treats an empty/non-JSON gateway response as success. Require a positive acknowledgement.
func removeUnverified(bot *telebot.Bot, chat *telebot.Chat, user *telebot.User, ban bool) error {
	method := "unbanChatMember"
	if ban {
		method = "banChatMember"
	}
	raw, err := bot.Raw(method, map[string]string{"chat_id": chat.Recipient(), "user_id": user.Recipient()})
	if err != nil {
		return err
	}
	var ack struct{ OK, Result bool }
	if json.Unmarshal(raw, &ack) != nil || !ack.OK || !ack.Result {
		return errors.New("missing Telegram acknowledgement")
	}
	return nil
}
