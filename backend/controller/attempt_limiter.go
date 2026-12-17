package controller

import (
	"net"
	"sync"
	"time"
)

type attemptLimiter struct {
	mu     sync.Mutex
	until  time.Time
	counts map[string]int
}

// Fixed one-minute window per direct TCP peer. Forwarding headers aren't trusted;
// clients behind a reverse proxy deliberately share its quota. Fail closed at capacity.
func peerIP(addr string) string {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = "unknown"
	}
	return host
}

func (l *attemptLimiter) allow(key string, limit int, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !now.Before(l.until) {
		l.until = now.Add(time.Minute)
		l.counts = make(map[string]int)
	}
	n := l.counts[key]
	if n >= limit || n == 0 && len(l.counts) >= 4096 {
		return false
	}
	l.counts[key] = n + 1
	return true
}
