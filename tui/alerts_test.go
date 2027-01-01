package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"strings"
	"testing"
)

func TestAlertBoardAndGraph(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{true, false} {
		SetEnglish(en)
		w := phoneFixture(t)
		s := &w.snapshot
		s.Orders[0].Status = "running"
		s.Orders[0].Stages[0].Status = "running"
		s.ActiveOrderIDs = []string{"execute-42"}
		s.Active = []Session{{ID: "ok", Status: "running", IdleSeconds: 119}, {ID: "slow", Status: "running", IdleSeconds: 129}, {ID: "s1", Status: "running", Health: "red"}, {ID: "stuck", Status: "stuck"}}
		w.rebuild()
		if w.rows[0].alert.level != 0 || w.rows[1].alert.level != unhealthy || w.rows[2].alert.level != unhealthy {
			t.Fatalf("graph: %+v", w.rows)
		}
		if !strings.Contains(strings.Join(w.graphCard(2, w.network(110, 40)), ""), errorStyle.Render("╭")) {
			t.Fatal("missing alert border")
		}
		if !strings.Contains(ansi.Strip(strings.Join(w.phoneGraph(38, 30), "")), tr("异常", "Red")) {
			t.Fatal("phone graph")
		}
		w.studio.on = true
		for _, w.width = range []int{28, 35, 45, 80, 140} {
			line := w.navigation()[0]
			if ansi.StringWidth(line) != w.width || !strings.Contains(line, "!3") {
				t.Fatalf("header %q", line)
			}
		}
		w.point(tea.Mouse{X: w.width - 1, Y: 0, Button: tea.MouseLeft}, 0)
		if w.monitor == nil {
			t.Fatal("header did not open monitor")
		}
		w.monitor = nil
		w.page = 0
		w.rebuild()
		for i, id := range []string{"stuck", "s1", "slow", "ok"} {
			if w.rows[i].ID != id {
				t.Fatalf("priority %d: %s", i, w.rows[i].ID)
			}
		}
		if !strings.Contains(w.rows[2].badge(), "2m") {
			t.Fatal("idle duration")
		}
		w.choose(2)
		s.Active[2].Health = "green"
		w.rebuild()
		if w.rows[w.pos].ID != "slow" || w.pos != 1 {
			t.Fatal("lost selection")
		}
	}
}

func TestAlertTransitions(t *testing.T) {
	w := phoneFixture(t)
	if w.newAlerts() != 0 {
		t.Fatal("notified on attach")
	}
	w.snapshot.Active = []Session{{ID: "other", Status: "running", IdleSeconds: 120}}
	if w.newAlerts() != 1 || w.newAlerts() != 0 {
		t.Fatal("repeat")
	}
	w.snapshot.Active[0].IdleSeconds = 220
	if w.newAlerts() != 0 {
		t.Fatal("duration changed")
	}
	w.snapshot.Active[0].IdleSeconds = 1
	if w.newAlerts() != 0 {
		t.Fatal("recovery")
	}
	w.snapshot.Active[0].Health = "red"
	if w.newAlerts() != 1 {
		t.Fatal("new alert")
	}
	t.Setenv("LAZYNOODLE_NOTIFY", "")
	w.client = &Client{}
	if w.notifyAlerts() != nil {
		t.Fatal("not opt-in")
	}
}
