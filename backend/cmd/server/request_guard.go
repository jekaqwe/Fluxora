package main

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

type requestRateWindow struct {
	started  time.Time
	lastSeen time.Time
	count    int
}

var requestRateState = struct {
	sync.Mutex
	entries map[string]requestRateWindow
	calls   uint64
}{entries: make(map[string]requestRateWindow)}

func allowRequestRate(key string, limit int, window time.Duration, now time.Time) (bool, time.Duration) {
	requestRateState.Lock()
	defer requestRateState.Unlock()

	requestRateState.calls++
	entry, exists := requestRateState.entries[key]
	if !exists || now.Sub(entry.started) >= window {
		entry = requestRateWindow{started: now, lastSeen: now, count: 1}
		requestRateState.entries[key] = entry
	} else if entry.count >= limit {
		entry.lastSeen = now
		requestRateState.entries[key] = entry
		retryAfter := entry.started.Add(window).Sub(now)
		if retryAfter < time.Second {
			retryAfter = time.Second
		}
		return false, retryAfter
	} else {
		entry.count++
		entry.lastSeen = now
		requestRateState.entries[key] = entry
	}

	if requestRateState.calls%256 == 0 || len(requestRateState.entries) > 8192 {
		cutoff := now.Add(-10 * time.Minute)
		for candidate, value := range requestRateState.entries {
			if value.lastSeen.Before(cutoff) {
				delete(requestRateState.entries, candidate)
			}
		}
		if len(requestRateState.entries) > 8192 {
			var oldestKey string
			var oldest time.Time
			for candidate, value := range requestRateState.entries {
				if oldestKey == "" || value.lastSeen.Before(oldest) {
					oldestKey, oldest = candidate, value.lastSeen
				}
			}
			delete(requestRateState.entries, oldestKey)
		}
	}

	return true, 0
}

func requestClientIP(r *http.Request) string {
	forwarded := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
	for i := len(forwarded) - 1; i >= 0; i-- {
		candidate := strings.TrimSpace(forwarded[i])
		if parsed := net.ParseIP(candidate); parsed != nil {
			return parsed.String()
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		if parsed := net.ParseIP(host); parsed != nil {
			return parsed.String()
		}
	}
	return r.RemoteAddr
}

func hasSameOrigin(r *http.Request) bool {
	rawOrigin := strings.TrimSpace(r.Header.Get("Origin"))
	if rawOrigin == "" {
		rawOrigin = strings.TrimSpace(r.Header.Get("Referer"))
	}
	if rawOrigin == "" {
		return false
	}

	origin, err := url.Parse(rawOrigin)
	if err != nil || origin.Host == "" || origin.User != nil {
		return false
	}
	if !strings.EqualFold(origin.Host, r.Host) {
		return false
	}

	expectedScheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		expectedScheme = "https"
	}
	return strings.EqualFold(origin.Scheme, expectedScheme)
}

func apiRequestGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
				// Safe methods do not change application state.
			default:
				if !hasSameOrigin(r) {
					w.Header().Set("Content-Type", "application/json; charset=utf-8")
					w.Header().Set("Cache-Control", "no-store")
					http.Error(w, `{"error":"Недопустимый источник запроса"}`, http.StatusForbidden)
					return
				}
			}

			limit := 240
			window := time.Minute
			switch r.URL.Path {
			case "/api/login":
				limit = 10
			case "/api/register":
				limit = 5
				window = 10 * time.Minute
			case "/api/register/verify":
				limit = 10
				window = 10 * time.Minute
			case "/api/ai/chat":
				limit = 10
			}

			allowed, retryAfter := allowRequestRate(requestClientIP(r)+"|"+r.URL.Path, limit, window, time.Now())
			if !allowed {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.Header().Set("Cache-Control", "no-store")
				w.Header().Set("Retry-After", strconv.Itoa(max(1, int(retryAfter.Seconds()))))
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = fmt.Fprint(w, `{"error":"Слишком много запросов. Попробуйте позже."}`)
				return
			}
		}

		if r.URL.Path != "/api/notifications/events" {
			deadline := time.Now().Add(120 * time.Second)
			if r.URL.Path == "/api/ai/chat" {
				deadline = time.Now().Add(110 * time.Second)
			} else if r.URL.Path == "/api/reports" {
				deadline = time.Now().Add(180 * time.Second)
			}
			_ = http.NewResponseController(w).SetWriteDeadline(deadline)
		}

		next.ServeHTTP(w, r)
	})
}
