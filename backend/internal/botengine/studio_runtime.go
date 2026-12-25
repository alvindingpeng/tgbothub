package botengine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/ruleengine"
	"github.com/telegrambothub/backend/internal/skills"
	telebot "gopkg.in/telebot.v3"
)

type studioCommand struct {
	Name      string              `json:"name"`
	Enabled   bool                `json:"enabled"`
	MenuOnly  bool                `json:"menu_only"`
	Scope     studioCommandScope  `json:"scope"`
	Actions   []ruleengine.Action `json:"actions"`
	RateLimit struct {
		Enabled        bool   `json:"enabled"`
		PerUserSeconds int    `json:"per_user_seconds"`
		PerChatSeconds int    `json:"per_chat_seconds"`
		ExceededText   string `json:"exceeded_text"`
	} `json:"rate_limit"`
}

type studioCommandScope struct {
	Visibility     string   `json:"visibility"`
	WhitelistUsers []int64  `json:"whitelist_user_ids"`
	Visible        *bool    `json:"visible"`
	ChatTypes      []string `json:"chat_types"`
	DeniedText     string   `json:"denied_text"`
}

type studioPublishedConfig struct {
	Commands []studioCommand `json:"commands"`
	Menus    []studioMenu    `json:"menus"`
	Settings struct {
		CallbackTTLHours int `json:"callback_ttl_hours"`
	} `json:"settings"`
}

type studioCacheEntry struct {
	config  studioPublishedConfig
	expires time.Time
}

var studioConfigCache sync.Map

// InvalidateStudioConfig makes a newly published snapshot visible immediately.
func InvalidateStudioConfig(botID string, chatID int64) {
	studioConfigCache.Delete(botID + ":" + strconv.FormatInt(chatID, 10))
}

type studioMenu struct {
	Access   studioCommandScope  `json:"access"`
	ID       string              `json:"id"`
	ParentID *string             `json:"parent_id"`
	Title    string              `json:"title"`
	Enabled  bool                `json:"enabled"`
	Header   studioHeader        `json:"header"`
	Buttons  []studioButton      `json:"buttons"`
	OnEnter  []ruleengine.Action `json:"on_enter"`
}
type studioHeader struct {
	Mode      string `json:"mode"`
	Text      string `json:"text"`
	ParseMode string `json:"parse_mode"`
	MediaURL  string `json:"media_url"`
}
type studioButton struct {
	ID       string         `json:"id"`
	Text     string         `json:"text"`
	Enabled  bool           `json:"enabled"`
	Row      int            `json:"row"`
	Behavior studioBehavior `json:"behavior"`
}
type studioBehavior struct {
	Type     string `json:"type"`
	Navigate *struct {
		TargetMenuID string `json:"target_menu_id"`
	} `json:"navigate"`
	Command *struct {
		CommandName string `json:"command_name"`
		Args        string `json:"args"`
	} `json:"command"`
	URL *struct {
		Href string `json:"href"`
	} `json:"url"`
	RunActions *struct {
		Actions []ruleengine.Action `json:"actions"`
	} `json:"run_actions"`
}

func commandName(text string) string {
	first := strings.Fields(strings.TrimSpace(text))
	if len(first) == 0 || !strings.HasPrefix(first[0], "/") {
		return ""
	}
	name := strings.TrimPrefix(first[0], "/")
	if at := strings.IndexByte(name, '@'); at >= 0 {
		name = name[:at]
	}
	return strings.ToLower(strings.TrimSpace(name))
}

func (i *Instance) executeStudioCommand(msg *telebot.Message) bool {
	name := commandName(msg.Text)
	if name == "" || msg.Chat == nil {
		return false
	}
	cfg, ok := i.loadStudioConfig(msg.Chat.ID)
	if !ok {
		return false
	}
	for _, cmd := range cfg.Commands {
		if strings.ToLower(strings.TrimPrefix(cmd.Name, "/")) != name {
			continue
		}
		if !cmd.Enabled {
			return true
		}
		if !studioCommandAllowed(i.Bot, msg, cmd.Scope) {
			_, _ = i.Bot.Reply(msg, "⚠️ 你没有权限执行此命令")
			return true
		}
		if !studioRateLimitAllowed(i.ID, msg, cmd) {
			text := strings.TrimSpace(cmd.RateLimit.ExceededText)
			if text == "" {
				text = "操作过于频繁，请稍后再试"
			}
			_, _ = i.Bot.Reply(msg, text)
			return true
		}
		if cmd.MenuOnly {
			return false
		}
		engine := skills.NewRuleEngine(database.Pool, database.Redis, i.Bot)
		engine.ExecuteActions(context.Background(), i.studioRule("studio:"+name, msg.Chat.ID, cmd.Actions), msg)
		return true
	}
	return false
}

func (i *Instance) loadStudioConfig(chatID int64) (studioPublishedConfig, bool) {
	key := i.ID + ":" + strconv.FormatInt(chatID, 10)
	if cached, ok := studioConfigCache.Load(key); ok {
		entry := cached.(studioCacheEntry)
		if time.Now().Before(entry.expires) {
			return entry.config, true
		}
		studioConfigCache.Delete(key)
	}
	var raw []byte
	var cfg studioPublishedConfig
	err := database.Pool.QueryRow(context.Background(), `SELECT config FROM interaction_versions WHERE bot_id=$1 AND chat_id=$2 AND status='published' ORDER BY version DESC LIMIT 1`, i.ID, chatID).Scan(&raw)
	if err != nil || json.Unmarshal(raw, &cfg) != nil {
		return cfg, false
	}
	studioConfigCache.Store(key, studioCacheEntry{config: cfg, expires: time.Now().Add(3 * time.Second)})
	return cfg, true
}

func (i *Instance) showStudioMenu(msg *telebot.Message) bool {
	chatID := msg.Chat.ID
	cfg, ok := i.loadStudioConfig(chatID)
	if !ok {
		return false
	}
	for _, menu := range cfg.Menus {
		if menu.Enabled && menu.ParentID == nil {
			if !studioCommandAllowed(i.Bot, msg, menu.Access) {
				text := menu.Access.DeniedText
				if text == "" {
					text = "⚠️ 你没有权限访问此菜单"
				}
				_, _ = i.Bot.Reply(msg, text)
				return true
			}
			i.sendStudioMenu(msg, menu)
			return true
		}
	}
	return false
}

func (i *Instance) sendStudioMenu(msg *telebot.Message, menu studioMenu) bool {
	chatID := msg.Chat.ID
	cfg, _ := i.loadStudioConfig(chatID)
	commands := make(map[string]studioCommand)
	for _, cmd := range cfg.Commands {
		commands[strings.TrimPrefix(cmd.Name, "/")] = cmd
	}
	live := make(map[string]bool)
	rowMap := map[int][]telebot.InlineButton{}
	maxRow := -1
	for _, button := range menu.Buttons {
		if !button.Enabled {
			continue
		}
		if button.Behavior.Type == "command" && button.Behavior.Command != nil {
			name := strings.TrimPrefix(button.Behavior.Command.CommandName, "/")
			entry, found := commands[name]
			if found && (!entry.Enabled || entry.Scope.Visible != nil && !*entry.Scope.Visible) {
				continue
			}
			if !found || entry.MenuOnly {
				cmd, ok := i.Registry.CommandRegistry().Get(name)
				if !ok {
					continue
				}
				if _, checked := live[cmd.SkillID]; !checked {
					_, live[cmd.SkillID] = i.ScheduledSkillConfig(cmd.SkillID, chatID)
				}
				if !live[cmd.SkillID] {
					continue
				}
			}
		}
		item := telebot.InlineButton{Text: button.Text}
		if button.Behavior.Type == "url" && button.Behavior.URL != nil {
			item.URL = button.Behavior.URL.Href
		} else {
			item.Data = "studio:" + menu.ID + ":" + button.ID
		}
		rowMap[button.Row] = append(rowMap[button.Row], item)
		if button.Row > maxRow {
			maxRow = button.Row
		}
	}
	keyboard := make([][]telebot.InlineButton, 0, maxRow+1)
	for row := 0; row <= maxRow; row++ {
		if len(rowMap[row]) > 0 {
			keyboard = append(keyboard, rowMap[row])
		}
	}
	text := strings.TrimSpace(menu.Header.Text)
	if text == "" {
		text = menu.Title
	}
	options := &telebot.SendOptions{ReplyMarkup: &telebot.ReplyMarkup{InlineKeyboard: keyboard}, ParseMode: menu.Header.ParseMode}
	var err error
	if menu.Header.Mode == "media" && strings.TrimSpace(menu.Header.MediaURL) != "" {
		_, err = i.Bot.Send(&telebot.Chat{ID: chatID}, &telebot.Photo{File: telebot.FromURL(menu.Header.MediaURL), Caption: text}, options)
	} else {
		_, err = i.Bot.Send(&telebot.Chat{ID: chatID}, text, options)
	}
	if err == nil && len(menu.OnEnter) > 0 {

		skills.NewRuleEngine(database.Pool, database.Redis, i.Bot).ExecuteActions(context.Background(), i.studioRule("studio:menu:"+menu.ID, chatID, menu.OnEnter), msg)
	}
	return err == nil
}

func (i *Instance) handleStudioCallback(cb *telebot.Callback) bool {
	cb.Data = strings.TrimPrefix(cb.Data, "\fstudio|")
	if cb.Message == nil || cb.Message.Chat == nil || !strings.HasPrefix(cb.Data, "studio:") {
		return false
	}
	parts := strings.SplitN(cb.Data, ":", 3)
	if len(parts) != 3 {
		return false
	}
	cfg, ok := i.loadStudioConfig(cb.Message.Chat.ID)
	if !ok {
		return false
	}
	ttl := cfg.Settings.CallbackTTLHours
	if ttl <= 0 {
		ttl = 24
	}
	if cb.Message.Unixtime > 0 && time.Since(time.Unix(cb.Message.Unixtime, 0)) > time.Duration(ttl)*time.Hour {
		_ = i.Bot.Respond(cb, &telebot.CallbackResponse{Text: "菜单已更新，请重新打开", ShowAlert: true})
		return true
	}
	response := &telebot.CallbackResponse{}
	defer i.Bot.Respond(cb, response)
	msg := *cb.Message
	msg.Sender = cb.Sender
	for _, menu := range cfg.Menus {
		if menu.Enabled && menu.ID == parts[1] {
			if !studioCommandAllowed(i.Bot, &msg, menu.Access) {
				response.Text = "没有菜单访问权限"
				return true
			}
			for _, button := range menu.Buttons {
				if button.ID != parts[2] || !button.Enabled {
					continue
				}
				if button.Behavior.Type == "navigate" && button.Behavior.Navigate != nil {
					for _, target := range cfg.Menus {
						if target.ID == button.Behavior.Navigate.TargetMenuID && target.Enabled {
							if !studioCommandAllowed(i.Bot, &msg, target.Access) {
								response.Text = "没有目标菜单访问权限"
								return true
							}
							if i.sendStudioMenu(&msg, target) {
								_ = i.Bot.Delete(cb.Message)
							}
							return true
						}
					}
				}
				if button.Behavior.Type == "command" && button.Behavior.Command != nil {
					target := button.Behavior.Command
					if !i.runButtonCommand(cb, target.CommandName, target.Args, true) {
						_, _ = i.Bot.Send(cb.Message.Chat, "⚠️ 命令不可用，请刷新菜单。")
					}
					return true
				}
				if button.Behavior.Type == "run_actions" && button.Behavior.RunActions != nil {

					skills.NewRuleEngine(database.Pool, database.Redis, i.Bot).ExecuteActions(context.Background(), i.studioRule("studio:button:"+button.ID, msg.Chat.ID, button.Behavior.RunActions.Actions), &msg)
					return true
				}
			}
		}
	}
	response.Text = "菜单已更新，请重新打开"
	return true
}

func studioRateLimitAllowed(botID string, msg *telebot.Message, cmd studioCommand) bool {
	if !cmd.RateLimit.Enabled {
		return true
	}
	if database.Redis == nil || msg.Chat == nil {
		return false
	}
	ctx := context.Background()
	name := strings.ToLower(strings.TrimPrefix(cmd.Name, "/"))
	checks := []struct {
		key     string
		seconds int
	}{
		{fmt.Sprintf("studio:rl:chat:%s:%d:%s", botID, msg.Chat.ID, name), cmd.RateLimit.PerChatSeconds},
	}
	if msg.Sender != nil {
		checks = append(checks, struct {
			key     string
			seconds int
		}{fmt.Sprintf("studio:rl:user:%s:%d:%s", botID, msg.Sender.ID, name), cmd.RateLimit.PerUserSeconds})
	}
	for _, check := range checks {
		if check.seconds > 0 {
			ok, err := database.Redis.SetNX(ctx, check.key, "1", time.Duration(check.seconds)*time.Second).Result()
			if err != nil || !ok {
				return false
			}
		}
	}
	return true
}

func studioCommandAllowed(bot *telebot.Bot, msg *telebot.Message, scope studioCommandScope) bool {
	if msg == nil || msg.Chat == nil || msg.Sender == nil || scope.Visible != nil && !*scope.Visible {
		return false
	}
	if len(scope.ChatTypes) > 0 && !slices.Contains(scope.ChatTypes, string(msg.Chat.Type)) {
		return false
	}
	switch scope.Visibility {
	case "", "all":
		return true
	case "admin":
		return bot != nil && skills.IsAdmin(bot, msg.Chat, msg.Sender)
	case "member":
		if bot == nil {
			return false
		}
		member, err := bot.ChatMemberOf(msg.Chat, msg.Sender)
		return err == nil && member != nil && (member.Role == telebot.Member || member.Role == telebot.Administrator || member.Role == telebot.Creator || member.Role == telebot.Restricted && member.Member)
	case "whitelist":
		return slices.Contains(scope.WhitelistUsers, msg.Sender.ID)
	default:
		return false
	}
}
