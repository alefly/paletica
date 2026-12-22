package web

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"paletica/internal/stats"
)

type StatisticsStore interface {
	Insert(context.Context, stats.Batch) error
	Delete(context.Context, string) error
}
type Option func(*Server)

func WithStatistics(store StatisticsStore) Option {
	return func(s *Server) { s.statistics = store; s.statsLimiter = newIPLimiter() }
}

func statisticsMethod(path string) string {
	if path == "/v1/events" {
		return http.MethodPost
	}
	const prefix = "/v1/players/"
	if strings.HasPrefix(path, prefix) {
		id := strings.TrimPrefix(path, prefix)
		if id != "" && !strings.Contains(id, "/") {
			return http.MethodDelete
		}
	}
	return ""
}
func (s *Server) handleStatistics(w http.ResponseWriter, r *http.Request) {
	// Preserve the previous explicit mock mode until a DB URL is configured.
	if s.statistics == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if !s.statsLimiter.allow(statisticsClientIP(r), time.Now()) {
		w.Header().Set("Retry-After", "60")
		failure(w, r, 429, "rate_limited", "Too many requests")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	var err error
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, stats.MaxBodyBytes)
		defer r.Body.Close()
		var batch stats.Batch
		batch, err = stats.Decode(r.Body)
		if err != nil {
			var size *http.MaxBytesError
			var validation *stats.ValidationError
			switch {
			case errors.As(err, &size):
				failure(w, r, 413, "payload_too_large", "Body must not exceed 128 KiB")
			case errors.As(err, &validation):
				failure(w, r, 422, "bad_event", validation.Message)
			default:
				failure(w, r, 400, "bad_event", "Invalid JSON batch")
			}
			return
		}
		if len(batch.Events) > 0 {
			err = s.statistics.Insert(ctx, batch)
		}
	} else {
		var player string
		player, err = stats.NormalizePlayerID(strings.TrimPrefix(r.URL.Path, "/v1/players/"))
		if err != nil {
			failure(w, r, 422, "bad_player", "Invalid playerId")
			return
		}
		err = s.statistics.Delete(ctx, player)
	}
	if err != nil {
		// Driver errors can include credentials or row values. Never log them,
		// the request body, player identifiers, remote addresses or forwarded headers.
		s.log.Error("statistics storage unavailable")
		failure(w, r, 503, "stats_unavailable", "Statistics temporarily unavailable")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Caddy is on loopback. Only trust its rightmost X-Forwarded-For value;
// direct remote callers cannot choose their own rate-limit bucket.
func statisticsClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return "unknown"
	}
	if ip.IsLoopback() {
		forwarded := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
		if client := net.ParseIP(strings.TrimSpace(forwarded[len(forwarded)-1])); client != nil {
			return client.String()
		}
	}
	return ip.String()
}

type ipBucket struct {
	tokens float64
	at     time.Time
}
type ipLimiter struct {
	mu      sync.Mutex
	entries map[string]ipBucket
	cleaned time.Time
}

func newIPLimiter() *ipLimiter { return &ipLimiter{entries: make(map[string]ipBucket)} }
func (l *ipLimiter) allow(ip string, now time.Time) bool {
	const burst = 120.0
	const capacity = 16384
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.cleaned) >= time.Minute {
		for address, b := range l.entries {
			if now.Sub(b.at) > 10*time.Minute {
				delete(l.entries, address)
			}
		}
		l.cleaned = now
	}
	bucket, exists := l.entries[ip]
	if !exists {
		if len(l.entries) >= capacity {
			return false
		}
		bucket = ipBucket{tokens: burst, at: now}
	}
	elapsed := max(0, now.Sub(bucket.at).Seconds())
	bucket.tokens = min(burst, bucket.tokens+elapsed*burst/60)
	bucket.at = now
	if bucket.tokens < 1 {
		l.entries[ip] = bucket
		return false
	}
	bucket.tokens--
	l.entries[ip] = bucket
	return true
}
