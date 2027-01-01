package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestPhoneResolvedIncident(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		w := triageFixture(t)
		w.available = map[string]bool{"codex": true}
		r := w.snapshot.History.Records[0]
		r.Started = time.Date(2026, 12, 31, 21, 6, 0, 0, time.Local)
		r.Body = "interrupted"
		w.snapshot.History.Records[0] = r
		w.snapshot.History.Index[r.ID] = r
		w.monitor = nil
		w.EnableStudio()
		for _, size := range [][2]int{{28, 10}, {32, 16}, {38, 30}, {45, 39}, {49, 44}, {67, 39}, {96, 20}} {
			w.width, w.height = size[0], size[1]
			w.switchTo(0)
			checkTerminalSize(t, w)
			if w.height >= 24 {
				panes := w.panes()
				if len(panes) != 4 || panes[0].h != 3 || panes[1].h != len(panes[1].list)+2 {
					t.Fatal(panes)
				}
				w.point(tea.Mouse{X: 2, Y: w.navHeight() + panes[3].y + 1}, 0)
				if w.page != 3 || !w.focus {
					t.Fatal("recent tap")
				}
			}
			w.ShowWorkflow()
			w.choose(len(w.rows) - 1)
			checkTerminalSize(t, w)
			w.monitor = &monitor{}
			checkTerminalSize(t, w)
			if w.height >= 24 {
				screen := ansi.Strip(w.screen())
				if !strings.Contains(screen, "21:06") || !strings.Contains(screen, tr("执行中断", "Interrupted")) || !strings.Contains(screen, tr("中断前", "last entry")) {
					t.Fatal(screen)
				}
			}
			w.monitor = nil
		}
		w.width, w.height = 45, 39
		w.monitor = &monitor{}
		tap := func(i int) {
			w.alertPointer(tea.MouseClickMsg{X: (2*i + 1) * w.width / 10, Y: w.height - 1, Button: tea.MouseLeft})
		}
		tap(0)
		w.loadTriage()
		if len(w.incidents()) != 0 || !w.triage[r.ID].Resolved || w.triage[r.ID].At == 0 {
			t.Fatal("not resolved")
		}
		w.monitorKey("h")
		if !strings.Contains(w.screen(), tr("已解决", "Resolved")) {
			t.Fatal("missing disposition")
		}
		tap(2)
		if w.monitor.detail == nil {
			t.Fatal("missing restored history action")
		}
		tap(2)
		if len(w.incidents()) != 1 {
			t.Fatal("missing restored incident")
		}
	}
}
