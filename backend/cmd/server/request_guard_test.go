package main

import (
	"net/http/httptest"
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
