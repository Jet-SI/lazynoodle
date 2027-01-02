package tui

import (
	tea "charm.land/bubbletea/v2"
	"strings"
	"testing"
)

func TestMonitorTeamSwitchPreview(t *testing.T) {
	for _, width := range []int{34, 110} {
		w := retrySwitchBoard(t)
		w.width, w.height = width, 25
		w.teamOpen = false
		press := func(key rune) {
			m, cmd := w.Update(tea.KeyPressMsg{Code: key})
			if cmd != nil {
				t.Fatalf("unexpected dispatch %v", key)
			}
			w = m.(Workspace)
		}
		press(tea.KeyF8)
		if w.monitor == nil {
			t.Fatal("monitor closed")
		}
		if !strings.Contains(w.monitorScreen(), "agy") {
			t.Fatal(w.monitorScreen())
		}
		if width == 34 && !strings.Contains(w.alertFooter(), tr("改派", "Switch")) {
			t.Fatal(w.alertFooter())
		}
		press(tea.KeyEnter)
		if w.monitor != nil || !w.teamOpen || !w.team.confirmRetry || w.team.retryChoice != "agy" || w.team.Phase != halted || w.team.failedStep().Work.Agent != "codex" {
			t.Fatal("expected preview only")
		}
		press(tea.KeyEsc)
		if w.team.confirmRetry || w.team.retryChoice != "" || w.team.Phase != halted {
			t.Fatal("cancel did not reset")
		}
	}
}

func TestMonitorRecoveryRejectsStale(t *testing.T) {
	w := retrySwitchBoard(t)
	w.teamOpen = false
	w.monitor = &monitor{}
	w.snapshot.Orders[0].Stages[0].Prompt += " changed"
	if w.monitorKey("enter") != nil || w.team.confirmRetry || w.teamOpen {
		t.Fatal("stale job")
	}
}

func TestProviderFailureHints(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		for _, tc := range []struct{ text, reason string }{
			{"429 Too Many Requests", tr("请求限流", "Rate limited")},
			{"insufficient_quota", tr("额度不足", "Quota exhausted")},
			{"401 Unauthorized", tr("认证失败", "Authentication failed")},
			{"connect ECONNREFUSED", tr("连接失败", "Connection failed")},
			{"context_length_exceeded", tr("上下文过长", "Context too long")},
			{"HTTP 503 Service Unavailable", tr("服务不可用", "Service unavailable")},
			{"version 429, task 503", tr("异常退出", "Abnormal exit")},
		} {
			got := failureLabel(Snapshot{}, record{Body: tc.text})
			if got != tc.reason || got != tr("异常退出", "Abnormal exit") && failureAdvice(got) == failureAdvice("") {
				t.Errorf("%s: %q", tc.text, got)
			}
		}
	}
}

func TestMonitorLiveSignal(t *testing.T) {
	w := NewWorkspace(Options{})
	w.width, w.height = 100, 28
	w.monitor = &monitor{}
	w.snapshot.Active = []Session{{ID: "busy", Status: "spawning", IdleSeconds: 150}}
	if !strings.Contains(w.monitorScreen(), tr("启动中", "Starting")) {
		t.Fatal(w.monitorScreen())
	}
	w.snapshot.Active[0].Status = "stuck"
	if !strings.Contains(w.monitorScreen(), "2m 30s") {
		t.Fatal(w.monitorScreen())
	}
	if w.monitorKey("enter") != nil || w.monitor.confirm != nil {
		t.Fatal("live agent was retried")
	}
}

func TestMonitorTouchRechecksBeforeSwitch(t *testing.T) {
	w := retrySwitchBoard(t)
	w.width, w.height = 28, 10
	w.teamOpen = false
	w.monitor = &monitor{}
	w.alertPointer(tea.MouseClickMsg{Button: tea.MouseLeft, X: w.width / 2, Y: w.height - 1})
	if w.monitor != nil || !w.team.confirmRetry || w.team.retryChoice != "agy" {
		t.Fatal("missing touch preview")
	}
	w.snapshot.Orders[0].Stages[0].Prompt += " changed"
	if w.teamKey(tea.KeyPressMsg{Code: tea.KeyEnter}) != nil || w.team.Phase != halted || w.team.confirmRetry || w.team.failedStep().Work.Agent != "codex" {
		t.Fatal("stale switch accepted")
	}
}
