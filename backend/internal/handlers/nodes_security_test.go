package handlers

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestNodeRuntimeStatusDistinguishesHeartbeatAndWireGuard(t *testing.T) {
	now := time.Now()
	recent := now.Add(-10 * time.Second)
	stale := now.Add(-10 * time.Minute)
	freshLease := now.Add(90 * time.Second)
	staleLease := now.Add(-time.Minute)

	cases := []struct {
		name        string
		heartbeat   *time.Time
		lease       *time.Time
		handshake   *time.Time
		want        string
		schedulable bool
	}{
		{"healthy", &recent, &freshLease, &recent, "online", true},
		{"lease_lost", &recent, &staleLease, &recent, "degraded", false},
		{"heartbeat_without_lease", &recent, nil, &recent, "degraded", false},
		{"wg_only", &stale, &staleLease, &recent, "wg_connected_only", false},
		{"offline", &stale, &staleLease, &stale, "offline", false},
		{"never_connected", nil, nil, nil, "offline", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _, schedulable := nodeRuntimeStatus("online", true, tc.heartbeat, tc.lease, tc.handshake, now)
			if got != tc.want || schedulable != tc.schedulable {
				t.Fatalf("status=%q schedulable=%v, want %q/%v", got, schedulable, tc.want, tc.schedulable)
			}
		})
	}
}

func TestNodeRuntimeStatusDoesNotRequireWireGuardWhenDisabled(t *testing.T) {
	now := time.Now()
	heartbeat := now.Add(-10 * time.Second)
	lease := now.Add(90 * time.Second)
	got, _, schedulable := nodeRuntimeStatus("online", false, &heartbeat, &lease, nil, now)
	if got != "online" || !schedulable {
		t.Fatalf("status=%q schedulable=%v, want online/true", got, schedulable)
	}
}

func TestNodeControlPlaneIPUsesExactWGAndLoopbackBoundaries(t *testing.T) {
	for _, ip := range []string{"127.0.0.1", "::1", "10.66.0.1", "10.66.0.2"} {
		if !nodeControlPlaneIP(ip) {
			t.Fatalf("expected %s to be accepted", ip)
		}
	}
	for _, ip := range []string{"", "203.0.113.10", "10.66.evil", "10.67.0.2"} {
		if nodeControlPlaneIP(ip) {
			t.Fatalf("expected %s to be rejected", ip)
		}
	}
}

func TestRegisterResponseCannotExposeControlPlaneSecrets(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/internal/nodes/register", strings.NewReader(`{"token":"bad"}`))
	c.Request.RemoteAddr = "203.0.113.10:1234"

	// The unauthenticated path must never return credentials. This is also a
	// regression guard for any future registration implementation.
	h := &NodeHandler{}
	h.Register(c)
	if rec.Code != http.StatusUnauthorized && rec.Code != http.StatusForbidden {
		t.Fatalf("unexpected status %d", rec.Code)
	}
	body := rec.Body.String()
	for _, secret := range []string{"db_url", "encryption_key", "DB_PASSWORD", "DATABASE_URL"} {
		if strings.Contains(body, secret) {
			t.Fatalf("registration error leaked %q: %s", secret, body)
		}
	}
}

func TestBootstrapAttemptsTokenValidationBeforeWireGuardEnrollment(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/internal/node-bootstrap", strings.NewReader(`{"bootstrap_token":"bad"}`))
	c.Request.RemoteAddr = "203.0.113.10:1234"

	h := &NodeHandler{}
	h.Bootstrap(c)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("public one-time token must reach validation, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestBootstrapRejectsInvalidClientAddress(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/internal/node-bootstrap", strings.NewReader(`{"bootstrap_token":"bad"}`))
	c.Request.RemoteAddr = "not-an-ip:1234"

	h := &NodeHandler{}
	h.Bootstrap(c)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("invalid client address status=%d, want 403", rec.Code)
	}
}

func TestNodeTokenHashMatchesWireFormat(t *testing.T) {
	token := strings.Repeat("a", 64)
	sum := sha256.Sum256([]byte(token))
	if got, want := nodeTokenHash(token), hex.EncodeToString(sum[:]); got != want {
		t.Fatalf("node token hash = %s, want %s", got, want)
	}
}
