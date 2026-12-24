package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/ruleengine"
)

func studioTestDatabase(t *testing.T) (string, func()) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	ctx := context.Background()
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := "studio_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		_, _ = admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
		t.Fatal(err)
	}
	_, err = db.Exec(ctx, `CREATE TABLE workspace_members(tenant_id UUID,user_id UUID,can_edit BOOLEAN);
		CREATE TABLE rules(id UUID,tenant_id UUID);`)
	if err != nil {
		db.Close()
		_, _ = admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
		t.Fatal(err)
	}
	oldDB := database.Pool
	database.Pool = db
	return schema, func() {
		database.Pool = oldDB
		db.Close()
		_, _ = admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
	}
}

func TestSimulateEndpointAcceptsUnnamedDefinitionAndReportsPlan(t *testing.T) {
	_, cleanup := studioTestDatabase(t)
	defer cleanup()
	ctx := context.Background()
	tenantID, userID := uuid.NewString(), uuid.NewString()
	if _, err := database.Pool.Exec(ctx, `INSERT INTO workspace_members(tenant_id,user_id,can_edit) VALUES($1,$2,true)`, tenantID, userID); err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("tenant_id", tenantID)
		c.Set("user_id", userID)
		c.Next()
	})
	router.POST("/simulate", NewAutomationHandler().Simulate)

	request := httptest.NewRequest(http.MethodPost, "/simulate", strings.NewReader(`{"definition":{"trigger":{"type":"message"},"conditions":[{"field":"text","operator":"equals","value":"go"}],"actions":[{"type":"reply","config":{"node_id":"reply","text":"ready"}}]},"event":{"text":"stop"}}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("simulate status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var response struct {
		Matched bool   `json:"matched"`
		Status  string `json:"status"`
		Steps   []struct {
			Status string `json:"status"`
		} `json:"steps"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Matched || response.Status != "not_matched" || len(response.Steps) != 1 || response.Steps[0].Status != "skipped" {
		t.Fatalf("unexpected simulation response: %+v", response)
	}
}

func TestCreateDraftStillRequiresName(t *testing.T) {
	_, cleanup := studioTestDatabase(t)
	defer cleanup()
	ctx := context.Background()
	tenantID, userID, ruleID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	if _, err := database.Pool.Exec(ctx, `INSERT INTO workspace_members(tenant_id,user_id,can_edit) VALUES($1,$2,true)`, tenantID, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Pool.Exec(ctx, `INSERT INTO rules(id,tenant_id) VALUES($1,$2)`, ruleID, tenantID); err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("tenant_id", tenantID)
		c.Set("user_id", userID)
		c.Set("workspace_role", "owner")
		c.Next()
	})
	router.POST("/rules/:id/drafts", func(c *gin.Context) {
		c.Set("tenant_id", tenantID)
		c.Set("user_id", userID)
		c.Set("workspace_role", "owner")
		NewAutomationHandler().CreateDraft(c)
	})
	request := httptest.NewRequest(http.MethodPost, "/rules/"+ruleID+"/drafts", strings.NewReader(`{"definition":{"trigger":{"type":"message"},"actions":[{"type":"reply","config":{"text":"ready"}}]}}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("draft without a name status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestSanitizeEventValue(t *testing.T) {
	in := map[string]interface{}{"text": "hello", "user_id": float64(42), "token": "secret", "from": map[string]interface{}{"username": "alice"}}
	out := sanitizeEventValue("", in).(map[string]interface{})
	if out["text"] != "hello" || out["token"] != "[REDACTED]" {
		t.Fatalf("unexpected sanitized event: %#v", out)
	}
	if out["user_id"] == float64(42) || out["from"].(map[string]interface{})["username"] != "[REDACTED]" {
		t.Fatalf("identity was not sanitized: %#v", out)
	}
}

func TestAdvanceDebugHonorsBreakpoint(t *testing.T) {
	s := debugSession{Definition: automationDefinition{Trigger: ruleengine.TriggerConfig{Type: ruleengine.TriggerMessage}, Actions: []ruleengine.Action{{Type: "reply", Config: map[string]interface{}{"node_id": "first", "text": "x"}}, {Type: "webhook", Config: map[string]interface{}{"node_id": "second", "url": "https://example.com"}}}}, Event: map[string]interface{}{"text": "x", "chat_id": -1, "message_id": 1}, Breakpoints: []string{"second"}, Status: "paused"}
	advanceDebug(context.Background(), "", &s, true)
	if s.Cursor != 1 || len(s.Steps) != 1 || s.Status != "paused" {
		t.Fatalf("expected pause before second node: %#v", s)
	}
	advanceDebug(context.Background(), "", &s, false)
	if s.Cursor != 2 || s.Status != "completed" {
		t.Fatalf("expected completed session: %#v", s)
	}
}

func TestSimulationStepsAreDeterministic(t *testing.T) {
	d := automationDefinition{Actions: []ruleengine.Action{{Type: "reply", Config: map[string]interface{}{}}}}
	_, a := simulationSteps(context.Background(), "", d, map[string]interface{}{"text": "x"})
	_, b := simulationSteps(context.Background(), "", d, map[string]interface{}{"text": "x"})
	if toString(a) != toString(b) {
		t.Fatalf("steps differ: %#v %#v", a, b)
	}
}

func TestAnalyzeAutomationRequiresLockedSubflowReference(t *testing.T) {
	issues := analyzeAutomation(automationDefinition{Actions: []ruleengine.Action{{Type: "call_subflow", Config: map[string]interface{}{}}}})
	codes := map[interface{}]bool{}
	for _, issue := range issues {
		codes[issue["code"]] = true
	}
	if !codes["subflow_version_required"] || !codes["subflow_reference_required"] {
		t.Fatalf("missing subflow issues: %#v", issues)
	}
}
