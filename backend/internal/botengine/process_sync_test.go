package botengine

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestIPCSyncCommandsRequiresSuccessfulWorkerAcknowledgement(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		response   IPCSyncCommandsResponse
		wantError  bool
	}{
		{name: "applied", statusCode: http.StatusOK, response: IPCSyncCommandsResponse{Success: true, Version: 4, Checksum: "sum"}},
		{name: "telegram rejected", statusCode: http.StatusBadGateway, response: IPCSyncCommandsResponse{Success: false, Message: "telegram rejected"}, wantError: true},
		{name: "worker reported failure", statusCode: http.StatusOK, response: IPCSyncCommandsResponse{Success: false, Message: "not applied"}, wantError: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.statusCode)
				_ = json.NewEncoder(w).Encode(tt.response)
			}))
			defer server.Close()
			_, portText, err := net.SplitHostPort(server.Listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			port, _ := strconv.Atoi(portText)
			pm := NewProcessManager("", "")
			pm.processes["bot"] = &BotProcess{BotID: "bot", WorkerPort: port}
			got, err := pm.IPCSyncCommands("bot", IPCSyncCommandsRequest{ChatID: -1001, Version: 4, Checksum: "sum"})
			if (err != nil) != tt.wantError {
				t.Fatalf("error=%v, wantError=%v", err, tt.wantError)
			}
			if !tt.wantError && (got.Version != 4 || got.Checksum != "sum") {
				t.Fatalf("unexpected acknowledgement: %#v", got)
			}
		})
	}
}

func TestInvalidateStudioConfig(t *testing.T) {
	key := "bot:-1001"
	studioConfigCache.Store(key, studioCacheEntry{})
	InvalidateStudioConfig("bot", -1001)
	if _, ok := studioConfigCache.Load(key); ok {
		t.Fatal("studio cache entry was not invalidated")
	}
}
