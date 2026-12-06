package main

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestAllowRequestRateBlocksAndResets(t *testing.T) {
	key := "request-guard-test-" + time.Now().Format("150405.000000000")
	now := time.Now()

	if allowed, _ := allowRequestRate(key, 2, time.Minute, now); !allowed {
		t.Fatal("first request should be allowed")
	}
	if allowed, _ := allowRequestRate(key, 2, time.Minute, now.Add(time.Second)); !allowed {
		t.Fatal("second request should be allowed")
	}
	if allowed, retry := allowRequestRate(key, 2, time.Minute, now.Add(2*time.Second)); allowed || retry <= 0 {
		t.Fatal("third request should be limited with a retry delay")
	}
	if allowed, _ := allowRequestRate(key, 2, time.Minute, now.Add(time.Minute)); !allowed {
		t.Fatal("request should be allowed after the window resets")
	}
}

func TestAllowRequestRateCacheStaysBounded(t *testing.T) {
	requestRateState.Lock()
	previousEntries := requestRateState.entries
	previousCalls := requestRateState.calls
	previousOrder := make([]string, 0, requestRateState.order.Len())
	for element := requestRateState.order.Front(); element != nil; element = element.Next() {
		previousOrder = append(previousOrder, element.Value.(string))
	}
	requestRateState.entries = make(map[string]requestRateWindow)
	requestRateState.order.Init()
	requestRateState.calls = 0
	requestRateState.Unlock()
	t.Cleanup(func() {
		requestRateState.Lock()
		requestRateState.entries = previousEntries
		requestRateState.order.Init()
		for _, key := range previousOrder {
			entry := previousEntries[key]
			entry.order = requestRateState.order.PushBack(key)
			previousEntries[key] = entry
		}
		requestRateState.calls = previousCalls
		requestRateState.Unlock()
	})

	now := time.Now()
	for i := 0; i < 8193; i++ {
		allowRequestRate("cache-"+strconv.Itoa(i), 10, time.Minute, now)
	}

	requestRateState.Lock()
	defer requestRateState.Unlock()
	if got := len(requestRateState.entries); got != 8192 {
		t.Fatalf("rate-limit cache has %d entries, want 8192", got)
	}
	if got := requestRateState.order.Len(); got != 8192 {
		t.Fatalf("rate-limit eviction queue has %d entries, want 8192", got)
	}
	if _, exists := requestRateState.entries["cache-0"]; exists {
		t.Fatal("least-recently-used entry was not evicted")
	}
	if _, exists := requestRateState.entries["cache-8192"]; !exists {
		t.Fatal("newest request was unexpectedly evicted")
	}
}

func TestRequestClientIPUsesLastForwardedAddress(t *testing.T) {
	r := httptest.NewRequest("GET", "https://fluxora.su/api/health", nil)
	r.RemoteAddr = "172.20.0.4:8080"
	r.Header.Set("X-Forwarded-For", "198.51.100.10, 203.0.113.20")

	if got := requestClientIP(r); got != "203.0.113.20" {
		t.Fatalf("requestClientIP() = %q, want last forwarded client IP", got)
	}
}

func TestRequestClientIPFallsBackToRemoteAddress(t *testing.T) {
	r := httptest.NewRequest("GET", "https://fluxora.su/api/health", nil)
	r.RemoteAddr = "192.0.2.44:443"

	if got := requestClientIP(r); got != "192.0.2.44" {
		t.Fatalf("requestClientIP() = %q, want remote IP", got)
	}
}

func TestAPIRequestGuardLimitsLoginAttempts(t *testing.T) {
	handler := apiRequestGuard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	for i := 0; i < 10; i++ {
		r := httptest.NewRequest("POST", "/api/login", nil)
		r.Header.Set("X-Forwarded-For", "203.0.113.77")
		r.Header.Set("Origin", "http://example.com")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != http.StatusNoContent {
			t.Fatalf("request %d returned %d, want %d", i+1, w.Code, http.StatusNoContent)
		}
	}
	r := httptest.NewRequest("POST", "/api/login", nil)
	r.Header.Set("X-Forwarded-For", "203.0.113.77")
	r.Header.Set("Origin", "http://example.com")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("11th login request returned %d, want %d", w.Code, http.StatusTooManyRequests)
	}
	if w.Header().Get("Retry-After") == "" {
		t.Fatal("rate-limit response should include Retry-After")
	}
}

func TestHasSameOrigin(t *testing.T) {
	r := httptest.NewRequest("POST", "https://fluxora.su/api/profile", nil)
	r.Header.Set("Origin", "https://fluxora.su")
	if !hasSameOrigin(r) {
		t.Fatal("same-origin request should be accepted")
	}

	r.Header.Set("Origin", "https://fluxora.su.attacker.example")
	if hasSameOrigin(r) {
		t.Fatal("lookalike host should be rejected")
	}

	r.Header.Set("Origin", "http://fluxora.su")
	if hasSameOrigin(r) {
		t.Fatal("different scheme should be rejected")
	}

	r.Header.Set("Origin", "null")
	if hasSameOrigin(r) {
		t.Fatal("opaque origin should be rejected")
	}
}

func TestAPIRequestGuardRejectsCrossOriginMutation(t *testing.T) {
	handler := apiRequestGuard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	r := httptest.NewRequest("POST", "https://fluxora.su/api/profile", nil)
	r.Header.Set("Origin", "https://attacker.example")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusForbidden {
		t.Fatalf("cross-origin mutation returned %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestAPIRequestGuardRejectsMutationWithoutOrigin(t *testing.T) {
	handler := apiRequestGuard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	r := httptest.NewRequest("POST", "https://fluxora.su/api/profile", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusForbidden {
		t.Fatalf("request without origin returned %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestAPIRequestGuardAllowsSameOriginMutation(t *testing.T) {
	handler := apiRequestGuard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	r := httptest.NewRequest("POST", "https://fluxora.su/api/profile", nil)
	r.Header.Set("Origin", "https://fluxora.su")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)

	if w.Code != http.StatusNoContent {
		t.Fatalf("same-origin mutation returned %d, want %d", w.Code, http.StatusNoContent)
	}
}
