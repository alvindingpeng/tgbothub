package main

import (
	"context"
	"errors"
	"github.com/telegrambothub/backend/internal/botengine"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIdleAgent(t *testing.T) {
	if validControl("http://example.org") || !validControl("https://example.org") {
		t.Fatal("control transport")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Node-Token") != "test" {
			w.WriteHeader(401)
			return
		}
		if r.URL.Path != "/api/internal/nodes/remote/heartbeat" {
			t.Error(r.URL.Path)
		}
		w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	s := botengine.NodeHeartbeatSnapshot{NodeID: "remote", Ready: true}
	ctx := context.Background()
	if err := heartbeat(ctx, srv.URL, "test", s); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(heartbeat(ctx, srv.URL, "bad", s), errRejected) {
		t.Fatal("not fenced")
	}
}
