package tui

import (
	"fmt"
	"strings"
	"time"
)

func stallReason(s Session, now time.Time) string {
	if !isActiveStatus(s.Status) {
		return ""
	}
	if s.Status == "stuck" {
		return tr("已标记为卡住", "Marked as stuck")
	}
	if strings.EqualFold(strings.TrimSpace(s.Health), "red") {
		return tr("健康状态为红色", "Health is red")
	}

	idle := s.IdleSeconds
	if idle <= 0 {
		if s.LastActivity.IsZero() || s.LastActivity.After(now) {
			return ""
		}
		idle = int64(now.Sub(s.LastActivity) / time.Second)
	}
	if idle < 120 {
		return ""
	}
	return fmt.Sprintf(tr("已有 %s 没有新输出", "No new output for %s"), durationLabel(idle))
}
