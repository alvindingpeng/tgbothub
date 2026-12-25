package middleware

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/telegrambothub/backend/internal/skillmetrics"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

type metric struct {
	Count   atomic.Uint64
	Micros  atomic.Uint64
	Buckets [6]atomic.Uint64
}

var latencyBuckets = [...]float64{0.05, 0.1, 0.25, 0.5, 1, 2.5}

var requestMetrics sync.Map

type WorkerMetric struct {
	Status        string
	RestartCount  int
	UptimeSeconds int
}

var workerMetricsProvider func() []WorkerMetric

func RegisterWorkerMetrics(provider func() []WorkerMetric) { workerMetricsProvider = provider }

func Observability() gin.HandlerFunc {
	return func(c *gin.Context) {
		parent := otel.GetTextMapPropagator().Extract(c.Request.Context(), propagation.HeaderCarrier(c.Request.Header))
		spanName := c.Request.Method + " " + c.Request.URL.Path
		ctx, span := otel.Tracer("telegrambothub/http").Start(parent, spanName, trace.WithSpanKind(trace.SpanKindServer))
		defer span.End()
		c.Request = c.Request.WithContext(ctx)
		id := strings.TrimSpace(c.GetHeader("X-Request-ID"))
		if id == "" {
			id = uuid.NewString()
		}
		c.Set("request_id", id)
		c.Header("X-Request-ID", id)
		start := time.Now()
		c.Next()
		elapsed := time.Since(start)
		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		span.SetName(c.Request.Method + " " + route)
		span.SetAttributes(attribute.String("http.request.method", c.Request.Method), attribute.String("http.route", route), attribute.Int("http.response.status_code", c.Writer.Status()), attribute.String("request.id", id))
		if c.Writer.Status() >= 500 {
			span.SetStatus(codes.Error, http.StatusText(c.Writer.Status()))
		}
		key := c.Request.Method + " " + route + " " + strconv.Itoa(c.Writer.Status()/100) + "xx"
		v, _ := requestMetrics.LoadOrStore(key, &metric{})
		m := v.(*metric)
		m.Count.Add(1)
		m.Micros.Add(uint64(elapsed.Microseconds()))
		seconds := elapsed.Seconds()
		for i, boundary := range latencyBuckets {
			if seconds <= boundary {
				m.Buckets[i].Add(1)
			}
		}
		record := map[string]interface{}{"level": "info", "message": "http_request", "request_id": id, "method": c.Request.Method, "route": route, "status": c.Writer.Status(), "duration_ms": float64(elapsed.Microseconds()) / 1000, "client_ip": c.ClientIP()}
		if tenant := GetTenantID(c); tenant != "" {
			record["tenant_id"] = tenant
			span.SetAttributes(attribute.String("tenant.id", tenant))
		}
		raw, _ := json.Marshal(record)
		log.Print(string(raw))
	}
}

func MetricsHandler(pool *pgxpool.Pool, rdb *redis.Client) gin.HandlerFunc {
	return func(c *gin.Context) {
		if token := strings.TrimSpace(c.GetHeader("Authorization")); MetricsToken != "" && token != "Bearer "+MetricsToken {
			c.Status(http.StatusUnauthorized)
			return
		}
		c.Header("Content-Type", "text/plain; version=0.0.4")
		var b strings.Builder
		requestMetrics.Range(func(k, v interface{}) bool {
			parts := strings.Split(k.(string), " ")
			m := v.(*metric)
			count := m.Count.Load()
			fmt.Fprintf(&b, "tbh_http_requests_total{method=%q,route=%q,status_class=%q} %d\n", parts[0], parts[1], parts[2], count)
			for i, boundary := range latencyBuckets {
				fmt.Fprintf(&b, "tbh_http_request_duration_seconds_bucket{method=%q,route=%q,le=%q} %d\n", parts[0], parts[1], strconv.FormatFloat(boundary, 'f', -1, 64), m.Buckets[i].Load())
			}
			fmt.Fprintf(&b, "tbh_http_request_duration_seconds_bucket{method=%q,route=%q,le=\"+Inf\"} %d\n", parts[0], parts[1], count)
			fmt.Fprintf(&b, "tbh_http_request_duration_seconds_sum{method=%q,route=%q} %.6f\n", parts[0], parts[1], float64(m.Micros.Load())/1e6)
			fmt.Fprintf(&b, "tbh_http_request_duration_seconds_count{method=%q,route=%q} %d\n", parts[0], parts[1], count)
			if count > 0 {
				fmt.Fprintf(&b, "tbh_http_request_duration_seconds_avg{method=%q,route=%q} %.6f\n", parts[0], parts[1], float64(m.Micros.Load())/float64(count)/1e6)
			}
			return true
		})
		if pool != nil {
			s := pool.Stat()
			fmt.Fprintf(&b, "tbh_db_pool_acquired %d\ntbh_db_pool_idle %d\ntbh_db_pool_total %d\n", s.AcquiredConns(), s.IdleConns(), s.TotalConns())
			rows, err := pool.Query(c.Request.Context(), `SELECT status,COUNT(*),COALESCE(AVG(EXTRACT(EPOCH FROM (completed_at-created_at))),0) FROM worker_tasks GROUP BY status`)
			if err == nil {
				defer rows.Close()
				for rows.Next() {
					var status string
					var count int64
					var duration float64
					if rows.Scan(&status, &count, &duration) == nil {
						fmt.Fprintf(&b, "tbh_worker_tasks{status=%q} %d\ntbh_worker_task_duration_seconds_avg{status=%q} %.6f\n", status, count, status, duration)
					}
				}
			}
			var cpu, memory float64
			var processes int64
			if pool.QueryRow(c.Request.Context(), `SELECT COALESCE(SUM(cpu_percent),0),COALESCE(SUM(mem_used_mb),0),COALESCE(SUM(worker_count),0) FROM nodes WHERE status='online'`).Scan(&cpu, &memory, &processes) == nil {
				fmt.Fprintf(&b, "tbh_worker_cpu_percent %.3f\ntbh_worker_memory_megabytes %.3f\ntbh_worker_processes %d\n", cpu, memory, processes)
			}
		}
		if workerMetricsProvider != nil {
			counts := map[string]int{}
			restarts := 0
			for _, worker := range workerMetricsProvider() {
				counts[worker.Status]++
				restarts += worker.RestartCount
				fmt.Fprintf(&b, "tbh_worker_uptime_seconds{status=%q} %d\n", worker.Status, worker.UptimeSeconds)
			}
			for status, count := range counts {
				fmt.Fprintf(&b, "tbh_workers{status=%q} %d\n", status, count)
			}
			fmt.Fprintf(&b, "tbh_worker_restarts_total %d\n", restarts)
		}
		skillmetrics.Write(c.Request.Context(), &b, rdb)
		c.String(200, b.String())
	}
}

var MetricsToken string

func RequestID(c *gin.Context) string { v, _ := c.Get("request_id"); s, _ := v.(string); return s }
