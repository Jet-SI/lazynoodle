package tui

import (
	"fmt"
	"strings"
	"time"
)

type activityAlert struct {
	level int
	idle  int64
}

const (
	quiet     = 1
	unhealthy = 2
	stalled   = 3
)

func activity(s Session, now time.Time) activityAlert {
	if isActiveStatus(s.Status) {
		idle := s.IdleSeconds
		if idle <= 0 && !s.LastActivity.IsZero() && !s.LastActivity.After(now) {
			idle = int64(now.Sub(s.LastActivity) / time.Second)
		}
		switch {
		case s.Status == "stuck":
			return activityAlert{level: stalled, idle: idle}
		case strings.EqualFold(strings.TrimSpace(s.Health), "red"):
			return activityAlert{level: unhealthy, idle: idle}
		}
		if idle >= 120 {
			return activityAlert{quiet, idle}
		}
	}
	return activityAlert{}
}

func stallReason(s Session, now time.Time) string {
	a := activity(s, now)
	switch a.level {
	case stalled:
		return tr("已标记为卡住", "Marked as stuck")
	case unhealthy:
		return tr("健康状态为红色", "Health is red")
	case quiet:
		return fmt.Sprintf(tr("已有 %s 没有新输出", "No new output for %s"), durationLabel(a.idle))
	}
	return ""
}

func (a activityAlert) badge() string {
	switch a.level {
	case stalled:
		return errorStyle.Render(tr("× 卡住", "× Stuck"))
	case unhealthy:
		return errorStyle.Render(tr("× 异常", "× Red"))
	case quiet:
		return warnStyle.Render(fmt.Sprintf(tr("! 静默 %dm", "! Idle %dm"), a.idle/60))
	}
	return ""
}

func (w Workspace) alertTime() time.Time {
	if w.now != nil {
		return w.now()
	}
	return time.Now()
}

func (w Workspace) applyAlerts(items []row, page, tab int) {
	if page != 0 && page != 1 || page == 1 && tab == 2 {
		return
	}
	now := w.alertTime()
	alerts := map[string]activityAlert{}
	for _, s := range w.snapshot.Active {
		if s.ID != "" {
			alerts[s.ID] = activity(s, now)
		}
	}
	parents := map[string]activityAlert{}
	for i := range items {
		r := &items[i]
		r.alert = alerts[r.ID]
		if strings.HasPrefix(r.parent, "order:") && parents[r.parent].level < r.alert.level {
			parents[r.parent] = r.alert
		}
	}
	for i := range items {
		if a, ok := parents[items[i].key]; ok {
			items[i].alert = a
		}
	}
}
