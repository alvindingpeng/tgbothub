package skills

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestProviderSafeRetryAndCircuit(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		if r.Method == http.MethodPost || n == 1 {
			w.WriteHeader(503)
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()
	req, _ := http.NewRequest("GET", server.URL, nil)
	if b, err := providerRequest("weather", req, time.Second); err != nil || string(b) != "ok" || hits.Load() != 2 {
		t.Fatalf("transient GET: %s, %v, hits=%d", b, err, hits.Load())
	}
	for i := 0; i < 3; i++ {
		post, _ := http.NewRequest("POST", server.URL, strings.NewReader("body"))
		if _, err := providerRequest("ai-assistant", post, time.Second); err == nil {
			t.Fatal("POST should fail")
		}
	}
	if _, err := providerRequest("ai-assistant", req, time.Second); !errors.Is(err, errCircuitOpen) || hits.Load() != 5 {
		t.Fatalf("POST was replayed or circuit failed: hits %d err %v", hits.Load(), err)
	}
	if _, err := providerRequest("weather", req, time.Second); err != nil {
		t.Fatal("unrelated skill blocked", err)
	}
	key := "ai-assistant:" + req.URL.Host
	later := time.Now().Add(time.Minute)
	if !allowProvider(key, later) || allowProvider(key, later) {
		t.Fatal("expected exactly one probe")
	}
	recordProvider(key, false, later)
	if !allowProvider(key, later) {
		t.Fatal("probe did not reset circuit")
	}
}

func TestProviderDeadlineAndBodyLimit(t *testing.T) {
	cancelled := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/slow":
			<-r.Context().Done()
			cancelled <- struct{}{}
		case "/large":
			_, _ = w.Write([]byte(strings.Repeat("x", maxProviderBody+1)))
		case "/redirect":
			http.Redirect(w, r, "/", 307)
		default:
			t.Error("credentialed request followed a redirect")
		}
	}))
	defer server.Close()
	for _, path := range []string{"/slow", "/large", "/redirect"} {
		req, _ := http.NewRequest("POST", server.URL+path, nil)
		timeout := time.Second
		if path == "/slow" {
			timeout = 150 * time.Millisecond
		}
		if _, err := providerRequest("fixture", req, timeout); err == nil {
			t.Errorf("%s accepted", path)
		}
	}
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("request continued in the background")
	}
}
