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
)

type metric struct {
	Count  atomic.Uint64
	Micros atomic.Uint64
}

var requestMetrics sync.Map

func Observability() gin.HandlerFunc {
	return func(c *gin.Context) {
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
		key := c.Request.Method + " " + route + " " + strconv.Itoa(c.Writer.Status()/100) + "xx"
		v, _ := requestMetrics.LoadOrStore(key, &metric{})
		m := v.(*metric)
		m.Count.Add(1)
		m.Micros.Add(uint64(elapsed.Microseconds()))
		record := map[string]interface{}{"level": "info", "message": "http_request", "request_id": id, "method": c.Request.Method, "route": route, "status": c.Writer.Status(), "duration_ms": float64(elapsed.Microseconds()) / 1000, "client_ip": c.ClientIP()}
		if tenant := GetTenantID(c); tenant != "" {
			record["tenant_id"] = tenant
		}
		raw, _ := json.Marshal(record)
		log.Print(string(raw))
	}
}

func MetricsHandler(pool *pgxpool.Pool) gin.HandlerFunc {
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
			if count > 0 {
				fmt.Fprintf(&b, "tbh_http_request_duration_seconds_avg{method=%q,route=%q} %.6f\n", parts[0], parts[1], float64(m.Micros.Load())/float64(count)/1e6)
			}
			return true
		})
		if pool != nil {
			s := pool.Stat()
			fmt.Fprintf(&b, "tbh_db_pool_acquired %d\ntbh_db_pool_idle %d\ntbh_db_pool_total %d\n", s.AcquiredConns(), s.IdleConns(), s.TotalConns())
		}
		c.String(200, b.String())
	}
}

var MetricsToken string

func RequestID(c *gin.Context) string { v, _ := c.Get("request_id"); s, _ := v.(string); return s }
