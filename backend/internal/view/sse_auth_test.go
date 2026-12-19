package view

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestSSEClientWriteThrottlesAuthorization(t *testing.T) {
	rec := httptest.NewRecorder()
	c := newSSEClient("org-1", rec, rec)
	c.lastAuthAt = time.Now()

	authCalls := 0
	c.authorize = func() bool {
		authCalls++
		return true
	}

	// Regular writes within sseReauthInterval should not re-run authorize().
	if err := c.write([]byte("event: ping\ndata: {}\n\n"), false); err != nil {
		t.Fatalf("write 1: %v", err)
	}
	if err := c.write([]byte("event: ping\ndata: {}\n\n"), false); err != nil {
		t.Fatalf("write 2: %v", err)
	}
	if authCalls != 0 {
		t.Fatalf("expected 0 authorize calls within interval, got %d", authCalls)
	}

	// Keepalive (forceAuth=true) always re-runs authorize().
	if err := c.write(ssePing, true); err != nil {
		t.Fatalf("keepalive write: %v", err)
	}
	if authCalls != 1 {
		t.Fatalf("expected 1 authorize call on forced keepalive, got %d", authCalls)
	}

	// Once sseReauthInterval elapses, regular writes re-run authorize().
	c.lastAuthAt = time.Now().Add(-sseReauthInterval - time.Second)
	if err := c.write([]byte("event: ping\ndata: {}\n\n"), false); err != nil {
		t.Fatalf("write after interval: %v", err)
	}
	if authCalls != 2 {
		t.Fatalf("expected 2 authorize calls after interval, got %d", authCalls)
	}
}
