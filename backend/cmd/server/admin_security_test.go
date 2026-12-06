package main

import (
	"net/http/httptest"
	"strconv"
	"testing"
)

func resetAdminRateState(t *testing.T) {
	t.Helper()
	adminRateMu.Lock()
	previous := adminRate
	previousCalls := adminRateCalls
	adminRate = make(map[string]adminRateEntry)
	adminRateCalls = 0
	adminRateMu.Unlock()
	t.Cleanup(func() {
		adminRateMu.Lock()
		adminRate = previous
		adminRateCalls = previousCalls
		adminRateMu.Unlock()
	})
}

func TestAdminClientIPUsesForwardedClientAddress(t *testing.T) {
	r := httptest.NewRequest("POST", "https://admin.tool.fluxora.su/api/admin/login", nil)
	r.RemoteAddr = "172.20.0.4:8080"
	r.Header.Set("X-Forwarded-For", "198.51.100.10, 203.0.113.20")
	if got := adminClientIP(r); got != "203.0.113.20" {
		t.Fatalf("adminClientIP() = %q, want forwarded client IP", got)
	}
}

func TestAdminLoginRateLimitIsPerClient(t *testing.T) {
	resetAdminRateState(t)
	for i := 0; i < 8; i++ {
		if !adminLoginAllowed("198.51.100.10") {
			t.Fatalf("attempt %d from first client unexpectedly blocked", i+1)
		}
	}
	if adminLoginAllowed("198.51.100.10") {
		t.Fatal("ninth attempt from first client should be blocked")
	}
	if !adminLoginAllowed("203.0.113.20") {
		t.Fatal("attempt from a different client should be allowed")
	}
}

func TestAdminRateCacheStaysBoundedAndFailsClosed(t *testing.T) {
	resetAdminRateState(t)
	for i := 0; i < adminRateCacheLimit; i++ {
		adminLoginAllowed("client-" + strconv.Itoa(i))
	}
	if adminLoginAllowed("new-client") {
		t.Fatal("new client should be denied when the bounded cache is full")
	}
	adminRateMu.Lock()
	defer adminRateMu.Unlock()
	if got := len(adminRate); got != adminRateCacheLimit {
		t.Fatalf("admin rate cache has %d entries, want %d", got, adminRateCacheLimit)
	}
	if _, exists := adminRate["new-client"]; exists {
		t.Fatal("cache inserted a new client after reaching its limit")
	}
}
