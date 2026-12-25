package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/telegrambothub/backend/internal/botengine"
	"github.com/telegrambothub/backend/internal/database"
	"github.com/telegrambothub/backend/internal/middleware"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

var version = "dev"

func validControl(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Hostname() == "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	return u.Scheme == "https" || (u.Scheme == "http" && net.ParseIP(u.Hostname()).IsLoopback())
}

func heartbeat(ctx context.Context, base, token string, s botengine.NodeHeartbeatSnapshot) error {
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", base+"/api/internal/nodes/"+s.NodeID+"/heartbeat", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("X-Node-Token", token)
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var receipt struct{ OK bool }
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return errRejected
	}
	if resp.StatusCode != 200 || json.NewDecoder(resp.Body).Decode(&receipt) != nil || !receipt.OK {
		return errors.New("invalid lease receipt")
	}
	return nil
}

var errRejected = errors.New("node authentication rejected")

type sampler struct{ total, idle uint64 }

func (m *sampler) sample(s *botengine.NodeHeartbeatSnapshot) {
	stat, _ := os.ReadFile("/proc/stat")
	var user, nice, sys, idle, wait, irq, soft, steal uint64
	if n, _ := fmt.Sscanf(string(stat), "cpu %d %d %d %d %d %d %d %d", &user, &nice, &sys, &idle, &wait, &irq, &soft, &steal); n == 8 {
		total := user + nice + sys + idle + wait + irq + soft + steal
		if total > m.total && idle >= m.idle {
			s.CPU = 100 * (1 - float64(idle-m.idle)/float64(total-m.total))
		}
		m.total, m.idle = total, idle
	}
	data, _ := os.ReadFile("/proc/meminfo")
	var total, available int64
	for _, line := range strings.Split(string(data), "\n") {
		fmt.Sscanf(line, "MemTotal: %d", &total)
		fmt.Sscanf(line, "MemAvailable: %d", &available)
	}
	if total > 0 {
		s.Total = total / 1024
		s.Used = (total - available) / 1024
		s.Memory = 100 * float64(total-available) / float64(total)
	}
	load, _ := os.ReadFile("/proc/loadavg")
	fmt.Sscan(string(load), &s.Load)
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println(version)
		return
	}
	if os.Getenv("TBH_SKIP_WORKERS") == "1" {
		return
	}
	id, token := os.Getenv("TBH_NODE_ID"), os.Getenv("TBH_NODE_TOKEN")
	base, worker := strings.TrimRight(os.Getenv("TBH_CONTROL_URL"), "/"), os.Getenv("TBH_WORKER_BIN")
	dsn, key := os.Getenv("DATABASE_URL"), os.Getenv("ENCRYPTION_KEY")
	info, err := os.Stat(worker)
	if uuid.Validate(id) != nil || token == "" || !validControl(base) || err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 || dsn == "" || len(key) < 32 || os.Getenv("REDIS_HOST") == "" || os.Getenv("REDIS_PORT") == "" {
		log.Fatal("incomplete trusted node configuration")
	}
	middleware.InitEncryption(key)
	if database.Connect(dsn) != nil || database.ConnectRedis(net.JoinHostPort(os.Getenv("REDIS_HOST"), os.Getenv("REDIS_PORT"))) != nil {
		log.Fatal("node storage unavailable")
	}
	defer database.Close()
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal("cannot bind worker listener")
	}
	pm := botengine.NewProcessManager(worker, "http://"+listener.Addr().String())
	defer pm.StopAll()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/internal/heartbeat", func(w http.ResponseWriter, r *http.Request) {
		var req botengine.HeartbeatRequest
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) != nil {
			w.WriteHeader(400)
			return
		}
		pm.HandleHeartbeat(req)
	})
	server := http.Server{Handler: mux, ReadTimeout: 5 * time.Second}
	defer server.Close()
	go func() {
		if err := server.Serve(listener); err != nil {
			cancel()
		}
	}()
	s := botengine.NodeHeartbeatSnapshot{NodeID: id, Address: os.Getenv("TBH_NODE_ADDRESS"), Version: version, Ready: true}
	var metrics sampler
	var last time.Time
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		metrics.sample(&s)
		s.Workers = len(pm.ListProcessStatus())
		probe, stop := context.WithTimeout(ctx, 3*time.Second)
		s.Ready = database.Pool.Ping(probe) == nil && database.Redis.Ping(probe).Err() == nil
		stop()
		err := heartbeat(ctx, base, token, s)
		if !s.Ready || err != nil {
			if !s.Ready || errors.Is(err, errRejected) || time.Since(last) > 50*time.Second {
				log.Print("node lease unavailable; stopping workers")
				cancel()
				return
			}
		} else {
			if last.IsZero() {
				go pm.Run(ctx)
				go pm.ServeRequests(ctx)
			}
			last = time.Now()
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
