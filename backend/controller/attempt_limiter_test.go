package controller

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestLoginAccountLimit(t *testing.T) {
	var c AuthController
	now := time.Now()
	for i, name := range []string{"alice", "alice@example.org", "alice", "alice", "alice", "ALICE@example.org"} {
		if c.allowLoginAccount("id1", name, now) != (i < 5) {
			t.Fatalf("unexpected result on attempt %d", i+1)
		}
	}
	if !c.allowLoginAccount("id2", "bob", now) || !c.allowLoginAccount("id1", "alice", now.Add(time.Minute)) {
		t.Fatal("other account or next window blocked")
	}
}

func TestLoginIPLimitBeforeLookup(t *testing.T) {
	var c AuthController
	for i := 0; i < 60; i++ {
		if !c.loginIPs.allow(peerIP("192.0.2.1:1234"), 60, time.Now()) {
			t.Fatal("early limit")
		}
	}
	r := httptest.NewRequest("POST", "/auth/login", nil)
	r.RemoteAddr = "192.0.2.1:5678"
	r.Header.Set("X-Forwarded-For", "192.0.2.2")
	w := httptest.NewRecorder()
	c.Login(w, r)
	if w.Code != 429 || w.Header().Get("Retry-After") != "60" {
		t.Fatalf("unexpected response %v", w)
	}
}
