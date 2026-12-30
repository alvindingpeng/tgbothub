package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"github.com/telegrambothub/backend/internal/skills"
	"golang.org/x/crypto/bcrypt"
)

func TestSkillCompositionApplyAndSafeRevert(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires isolated PostgreSQL")
	}
	ctx := context.Background()
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := "skill_comp_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	config.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer db.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
	migrations, err := filepath.Glob("../../migrations/[0-9]*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range migrations {
		sql, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if _, err = db.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("migration %s: %v", filepath.Base(path), err)
		}
	}
	down, err := os.ReadFile("../../migrations/down/048_skill_composition_runs.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, string(down)); err != nil {
		t.Fatalf("migration down 048: %v", err)
	}
	up, err := os.ReadFile("../../migrations/048_skill_composition_runs.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, string(up)); err != nil {
		t.Fatalf("migration up 048 after down: %v", err)
	}
	oldDB := database.Pool
	database.Pool = db
	defer func() { database.Pool = oldDB }()

	user, bot := uuid.NewString(), uuid.NewString()
	hash, err := bcrypt.GenerateFromPassword([]byte("test-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO users(id,email,name,password_hash,plan) VALUES($1,'composition@example.invalid','fixture',$2,'enterprise')`, []any{user, string(hash)}},
		{`INSERT INTO tenants(id,name,plan) VALUES($1,'composition fixture','enterprise')`, []any{user}},
		{`INSERT INTO workspace_members(tenant_id,user_id,role,can_edit,can_publish) VALUES($1,$1,'owner',true,true)`, []any{user}},
		{`INSERT INTO bots(id,tenant_id,user_id,token_enc) VALUES($1,$2,$2,'fixture')`, []any{bot, user}},
		{`INSERT INTO chats(bot_id,id,title) VALUES($1,-951,'composition test')`, []any{bot}},
		{`INSERT INTO skill_instances(bot_id,chat_id,skill_id,config,enabled) VALUES($1,-951,'welcome','{}',false)`, []any{bot}},
		{`INSERT INTO skill_instances(bot_id,chat_id,skill_id,config,enabled) VALUES($1,-951,'rules','{"show_on_join":true,"force_accept":false,"rules_text":"keep this private"}',true)`, []any{bot}},
	} {
		if _, err := db.Exec(ctx, query.sql, query.args...); err != nil {
			t.Fatal(err)
		}
	}

	middleware.InitJWT(uuid.NewString())
	registry := skills.NewRegistry()
	for _, skill := range skills.Builtins() {
		if err := registry.Register(skill); err != nil {
			t.Fatal(err)
		}
	}
	h := NewSkillHandler(registry)
	h.rights = func(context.Context, string, int64) (telegramRights, bool) {
		return telegramRights{Status: "creator"}, true
	}
	router := gin.New()
	router.POST("/api/auth/login", NewAuthHandler().Login)
	group := router.Group("/api", middleware.AuthMiddleware())
	group.GET("/bots/:id/chats/:chatId/skill-compositions", h.ListCompositions)
	group.POST("/bots/:id/chats/:chatId/skill-compositions/:compositionId/preview", h.PreviewComposition)
	group.POST("/bots/:id/chats/:chatId/skill-compositions/:compositionId/apply", h.ApplyComposition)
	group.GET("/bots/:id/chats/:chatId/skill-compositions/runs", h.CompositionRuns)
	group.POST("/bots/:id/chats/:chatId/skill-compositions/runs/:runId/revert", h.RevertComposition)

	var cookie *http.Cookie
	request := func(method, path, body string, want int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, response.Code, want, response.Body.String())
		}
		if cookies := response.Result().Cookies(); len(cookies) > 0 {
			cookie = cookies[0]
		}
		return response.Body.Bytes()
	}
	request("POST", "/api/auth/login", `{"email":"composition@example.invalid","password":"test-password"}`, http.StatusOK)
	base := "/api/bots/" + bot + "/chats/-951/skill-compositions/member-onboarding"
	h.rights = func(context.Context, string, int64) (telegramRights, bool) {
		return telegramRights{Status: "administrator", Delete: true, Restrict: false}, true
	}
	var preview compositionPreview
	if err := json.Unmarshal(request("POST", base+"/preview", "{}", http.StatusOK), &preview); err != nil {
		t.Fatal(err)
	}
	if preview.CanApply {
		t.Fatal("missing Telegram rights should block the composition")
	}
	h.rights = func(context.Context, string, int64) (telegramRights, bool) {
		return telegramRights{Status: "creator"}, true
	}
	if err := json.Unmarshal(request("POST", base+"/preview", "{}", http.StatusOK), &preview); err != nil {
		t.Fatal(err)
	}
	if !preview.CanApply || len(preview.Revisions) != 3 {
		t.Fatalf("unexpected preview: %+v", preview)
	}
	for _, item := range preview.Skills {
		if item.RequiredPermissions == nil {
			t.Errorf("%s: permissions must serialize as an array", item.ID)
		}
	}
	request("POST", base+"/preview", `{"captcha_timeout":10}`, http.StatusBadRequest)
	request("POST", base+"/preview", `{"captcha_timeout":180}`, http.StatusOK)
	body, err := json.Marshal(map[string]any{"revisions": preview.Revisions})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, `UPDATE skill_instances SET enabled=enabled WHERE bot_id=$1 AND chat_id=-951 AND skill_id='welcome'`, bot); err != nil {
		t.Fatal(err)
	}
	request("POST", base+"/apply", string(body), http.StatusConflict)
	if err := json.Unmarshal(request("POST", base+"/preview", "{}", http.StatusOK), &preview); err != nil {
		t.Fatal(err)
	}
	var applied struct {
		RunID string `json:"run_id"`
	}
	body, err = json.Marshal(map[string]any{"revisions": preview.Revisions, "captcha_timeout": 180})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, "UPDATE workspace_members SET can_edit=false WHERE user_id=$1", user); err != nil {
		t.Fatal(err)
	}
	request("POST", base+"/apply", string(body), http.StatusForbidden)
	if _, err = db.Exec(ctx, "UPDATE workspace_members SET can_edit=true WHERE user_id=$1", user); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(request("POST", base+"/apply", string(body), http.StatusOK), &applied); err != nil {
		t.Fatal(err)
	}
	var timeout int
	if err = db.QueryRow(ctx, "SELECT (config->>'timeout')::int FROM skill_instances WHERE bot_id=$1 AND chat_id=-951 AND skill_id='captcha'", bot).Scan(&timeout); err != nil || timeout != 180 {
		t.Fatalf("new captcha should use selected timeout: %d %v", timeout, err)
	}
	request("POST", base+"/preview", `{"captcha_timeout":300}`, http.StatusConflict)
	var beforeSnapshot, afterSnapshot string
	if err = db.QueryRow(ctx, `SELECT before_state::text,after_state::text FROM skill_composition_runs WHERE id=$1`, applied.RunID).Scan(&beforeSnapshot, &afterSnapshot); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(beforeSnapshot+afterSnapshot, `"config"`) || !strings.Contains(afterSnapshot, `"config_hash"`) || !strings.Contains(beforeSnapshot, `"rules_join"`) || strings.Contains(beforeSnapshot, "keep this private") {
		t.Fatalf("composition snapshots should store only state and a config hash: before=%s after=%s", beforeSnapshot, afterSnapshot)
	}
	var forceAccept bool
	var rulesText string
	if err = db.QueryRow(ctx, `SELECT (config->>'force_accept')::boolean,config->>'rules_text' FROM skill_instances WHERE bot_id=$1 AND chat_id=-951 AND skill_id='rules'`, bot).Scan(&forceAccept, &rulesText); err != nil || !forceAccept || rulesText != "keep this private" {
		t.Fatalf("onboarding should require confirmation and preserve existing rules: enabled=%t text=%q err=%v", forceAccept, rulesText, err)
	}
	var enabled int
	if err = db.QueryRow(ctx, `SELECT count(*) FROM skill_instances WHERE bot_id=$1 AND chat_id=-951 AND skill_id IN ('captcha','rules','welcome') AND enabled`, bot).Scan(&enabled); err != nil || enabled != 3 {
		t.Fatalf("composition did not enable both skills: count=%d err=%v", enabled, err)
	}
	runBase := "/api/bots/" + bot + "/chats/-951/skill-compositions/runs/" + applied.RunID + "/revert"
	request("POST", runBase, "{}", http.StatusOK)
	if err = db.QueryRow(ctx, `SELECT count(*) FROM skill_instances WHERE bot_id=$1 AND chat_id=-951 AND skill_id IN ('captcha','welcome') AND enabled`, bot).Scan(&enabled); err != nil || enabled != 0 {
		t.Fatalf("revert did not restore newly enabled skills: count=%d err=%v", enabled, err)
	}
	var exists bool
	if err = db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM skill_instances WHERE bot_id=$1 AND chat_id=-951 AND skill_id='captcha' AND NOT enabled)`, bot).Scan(&exists); err != nil || !exists {
		t.Fatalf("new instance should remain disabled after safe revert: exists=%t err=%v", exists, err)
	}
	if err = db.QueryRow(ctx, `SELECT (config->>'force_accept')::boolean,config->>'rules_text' FROM skill_instances WHERE bot_id=$1 AND chat_id=-951 AND skill_id='rules'`, bot).Scan(&forceAccept, &rulesText); err != nil || forceAccept || rulesText != "keep this private" {
		t.Fatalf("revert should restore prior rules settings without changing content: enabled=%t text=%q err=%v", forceAccept, rulesText, err)
	}
	request("POST", runBase, "{}", http.StatusConflict)
	if err := json.Unmarshal(request("POST", base+"/preview", "{}", http.StatusOK), &preview); err != nil {
		t.Fatal(err)
	}
	body, err = json.Marshal(map[string]any{"revisions": preview.Revisions})
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(request("POST", base+"/apply", string(body), http.StatusOK), &applied); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, `UPDATE skill_instances SET enabled=false WHERE bot_id=$1 AND chat_id=-951 AND skill_id='welcome'`, bot); err != nil {
		t.Fatal(err)
	}
	request("POST", "/api/bots/"+bot+"/chats/-951/skill-compositions/runs/"+applied.RunID+"/revert", "{}", http.StatusConflict)
	if err = db.QueryRow(ctx, `SELECT count(*) FROM skill_instances WHERE bot_id=$1 AND chat_id=-951 AND skill_id='captcha' AND enabled`, bot).Scan(&enabled); err != nil || enabled != 1 {
		t.Fatalf("conflicting revert should not partially alter other skills: count=%d err=%v", enabled, err)
	}
	if _, err = db.Exec(ctx, "UPDATE chats SET id=-952 WHERE bot_id=$1 AND id=-951", bot); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(ctx, "SELECT count(*) FROM skill_composition_runs WHERE bot_id=$1 AND chat_id=-952", bot).Scan(&enabled); err != nil || enabled != 2 {
		t.Fatalf("expected both runs after group upgrade: %d %v", enabled, err)
	}
}
