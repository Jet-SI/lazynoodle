package tui

import (
	"testing"
	"time"
)

func TestStallReason(t *testing.T) {
	defer SetEnglish(english)
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name   string
		s      Session
		zh, en string
	}{
		{"completed", Session{Status: "completed", Health: "red", IdleSeconds: 300}, "", ""},
		{"unknown", Session{Status: "active", IdleSeconds: 120}, "", ""},
		{"stuck", Session{Status: "stuck"}, "已标记为卡住", "Marked as stuck"},
		{"red", Session{Status: "spawning", Health: "red", IdleSeconds: 1}, "健康状态为红色", "Health is red"},
		{"long run without activity data", Session{Status: "running", DurationSeconds: 86400}, "", ""},
		{"positive idle wins", Session{Status: "running", IdleSeconds: 119, LastActivity: now.Add(-time.Hour)}, "", ""},
		{"threshold", Session{Status: "running", IdleSeconds: 120, LastActivity: now}, "已有 2m 00s 没有新输出", "No new output for 2m 00s"},
		{"fallback", Session{Status: "spawning", LastActivity: now.Add(-125 * time.Second)}, "已有 2m 05s 没有新输出", "No new output for 2m 05s"},
		{"negative idle", Session{Status: "running", IdleSeconds: -1, LastActivity: now.Add(-2 * time.Minute)}, "已有 2m 00s 没有新输出", "No new output for 2m 00s"},
		{"just below threshold", Session{Status: "running", LastActivity: now.Add(-2*time.Minute + time.Nanosecond)}, "", ""},
		{"future", Session{Status: "running", LastActivity: now.Add(time.Hour)}, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, en := range []bool{false, true} {
				SetEnglish(en)
				want := tc.zh
				if en {
					want = tc.en
				}
				if got := stallReason(tc.s, now); got != want {
					t.Errorf("english=%t: got %q, want %q", en, got, want)
				}
			}
		})
	}
}
