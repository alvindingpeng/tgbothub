package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/skills"
)

func (h *SkillHandler) checkActivation(c *gin.Context, bot string, chat int64, m skills.SkillManifest, cfg map[string]any) bool {
	result := h.preflight(c.Request.Context(), bot, chat, m, cfg)
	if len(result.Missing) == 0 {
		return true
	}
	Error(c, 422, "技能启用条件未满足: "+strings.Join(result.Missing, ", "))
	return false
}

type skillPreflight struct {
	Permissions []string `json:"permissions"`
	Missing     []string `json:"missing"`
}

type telegramRights struct {
	Status   string `json:"status"`
	Delete   bool   `json:"can_delete_messages"`
	Restrict bool   `json:"can_restrict_members"`
}

func botRights(ctx context.Context, bot string, chat int64) (telegramRights, bool) {
	var encrypted string
	if database.Pool.QueryRow(ctx, "SELECT token_enc FROM bots WHERE id=$1", bot).Scan(&encrypted) != nil {
		return telegramRights{}, false
	}
	token, err := middleware.DecryptToken(encrypted)
	if err != nil {
		return telegramRights{}, false
	}
	id, _, ok := strings.Cut(token, ":")
	if _, err := strconv.ParseInt(id, 10, 64); !ok || err != nil {
		return telegramRights{}, false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.telegram.org/bot"+token+"/getChatMember?chat_id="+strconv.FormatInt(chat, 10)+"&user_id="+id, nil)
	if err != nil {
		return telegramRights{}, false
	}
	client := http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return telegramRights{}, false
	}
	defer resp.Body.Close()
	var result struct {
		OK     bool
		Result telegramRights
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&result) != nil || !result.OK {
		return telegramRights{}, false
	}
	return result.Result, true
}

func (h *SkillHandler) preflight(ctx context.Context, bot string, chat int64, m skills.SkillManifest, cfg map[string]any) skillPreflight {
	result := skillPreflight{Permissions: skills.RequiredRights(m.ID, cfg), Missing: []string{}}
	for _, key := range m.SecretFields {
		if v, _ := cfg[key].(string); strings.TrimSpace(v) == "" {
			result.Missing = append(result.Missing, "credential:"+key)
		}
	}
	if m.ID == "rules" && cfg["link_warn_system"] == true {
		var enabled bool
		err := database.Pool.QueryRow(ctx, "SELECT enabled FROM skill_instances WHERE bot_id=$1 AND chat_id=$2 AND skill_id='warn-system'", bot, chat).Scan(&enabled)
		if err != nil || !enabled || !database.GetBoolSetting(ctx, "skill_enabled.warn-system", true) || !planAllows(userPlanForBot(bot), database.GetSetting(ctx, "skill_min_plan.warn-system", "free")) {
			result.Missing = append(result.Missing, "skill:warn-system")
		}
	}
	if len(result.Permissions) > 0 {
		rights, ok := h.rights(ctx, bot, chat)
		if !ok {
			result.Missing = append(result.Missing, "telegram_unavailable")
			return result
		}
		for _, p := range result.Permissions {
			if rights.Status != "creator" && (rights.Status != "administrator" || p == "can_delete_messages" && !rights.Delete || p == "can_restrict_members" && !rights.Restrict) {
				result.Missing = append(result.Missing, p)
			}
		}
	}
	return result
}

// Toggle preserves existing settings. Preview and activation must check that same snapshot.
func effectiveSkillConfig(ctx context.Context, bot string, chat int64, id string, initial map[string]any) (map[string]any, bool, error) {
	var cfg map[string]any
	var enabled bool
	err := database.Pool.QueryRow(ctx, "SELECT config,enabled FROM skill_instances WHERE bot_id=$1 AND chat_id=$2 AND skill_id=$3", bot, chat, id).Scan(&cfg, &enabled)
	if err == pgx.ErrNoRows {
		return initial, false, nil
	}
	skills.NormalizeConfig(id, cfg)
	return cfg, enabled, err
}
