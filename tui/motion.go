package tui

import (
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type motionTick uint64
type motionCell struct{ x, y int }
type motionPath []motionCell

// Paths are immutable between input/snapshot updates. A frame only advances
// the cursor and arms one new ticket, never entering Model.Update or refresh.
type motionClock struct {
	effects  boardEffects
	ticket   motionTick
	interval time.Duration
	frame    uint64
	paths    []motionPath
}

func (m *motionClock) next() tea.Cmd {
	m.ticket++
	ticket := m.ticket
	return tea.Tick(m.interval, func(time.Time) tea.Msg { return ticket })
}

func (w Workspace) motionInterval() time.Duration {
	if w.controlNode != nil || w.showActivity || w.err != nil || w.tooSmall() || w.pool != nil || w.checks.open || w.dev.trends ||
		w.settings != nil || w.studio.menu != "" || w.monitor != nil || w.picker.open || w.teamOpen ||
		w.steerOpen || w.confirm != "" || w.help || w.taskEditor.open || strings.EqualFold(strings.TrimSpace(os.Getenv("LAZYNOODLE_MOTION")), "off") {
		return 0
	}
	// Steady status pulses only change every quarter second.
	e := w.motion.effects
	if w.page == 0 && e.pulse && e.logo == 0 && e.focus == 0 && e.outcome == 0 {
		return time.Second / 4
	}
	if w.compactTerminal() || w.width < 80 || os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_CLIENT") != "" || os.Getenv("SSH_TTY") != "" {
		return time.Second / 4
	}
	return (time.Second + 11) / 12
}

func (w Workspace) scheduleAnimation(cmd tea.Cmd) (tea.Model, tea.Cmd) {
	e := &w.motion.effects
	e.pulse = w.boardPulse()
	if w.navHeight() != 2 {
		e.logo = 0
		e.outcome = 0
	}
	if e.deferred && !w.help && w.navHeight() == 2 && w.motionInterval() > 0 {
		e.deferred = false
		e.outcome = outcomeSpan
	}
	delay := w.motionInterval()
	w.motion.paths = nil
	w.animationPending = false
	if delay == 0 {
		// Pausing presentation must not discard outstanding archive lookups.
		*e = boardEffects{started: e.started, awaiting: e.awaiting, deferred: e.deferred, failed: e.deferred && e.failed}
	}
	if delay > 0 && w.graphOpen() && len(w.rows) > 0 && len(w.snapshot.Active) > 0 {
		live := w.runningRows()
		_, width, h := w.cols()
		switch {
		case w.portrait():
			start, n, _ := w.phoneWindow(h)
			for i := start; i < start+n; i++ {
				if live[i] && width > ansi.StringWidth(w.rows[i].badge()) {
					w.motion.paths = append(w.motion.paths, motionPath{{y: i}})
				}
			}
		case w.dependencyGraph():
			w.motion.paths = w.dependencyPaths(width, h, live)
		default:
			w.motion.paths = w.graphPaths(width, h, live)
		}
		// A session may arrive before its order. Keep the pending indication
		// until the next snapshot, without scheduling a timer for a bare root.
		w.animationPending = len(w.motion.paths) > 0 || len(w.rows) == 1 && w.rows[0].ID == "root"
	}
	if len(w.motion.paths) == 0 && !e.active() {
		w.motion.interval = 0
		w.motion.frame = 0
	} else if w.motion.interval != delay {
		w.motion.interval = delay
		cmd = tea.Batch(cmd, w.motion.next())
	}
	return w, cmd
}

func runningState(state string) bool { return state == "running" || state == "active" }

// An order's status alone can lag a completed stage. Only propagate live
// session IDs through their own order, never through archived rows.
func (w Workspace) runningRows() []bool {
	sessions := map[string]bool{}
	for _, a := range w.snapshot.Active {
		if a.ID != "" && runningState(a.Status) {
			sessions[a.ID] = true
		}
	}
	orders := map[string]bool{}
	for _, o := range w.snapshot.Orders {
		for _, s := range o.Stages {
			if sessions[s.SessionID] && runningState(s.Status) {
				orders[o.ID] = true
				break
			}
		}
	}
	live := make([]bool, len(w.rows))
	for i, r := range w.rows {
		if !runningState(r.State) || r.ID == "root" || strings.HasPrefix(r.key, "past:") || strings.HasPrefix(r.parent, "past:") {
			continue
		}
		live[i] = sessions[r.ID] || r.ID == "" && orders[r.Order]
	}
	return live
}

func (m motionClock) lights() map[motionCell]bool {
	if len(m.paths) == 0 || m.interval == 0 {
		return nil
	}
	lights := make(map[motionCell]bool, len(m.paths))
	// Blink short connectors at most twice per second.
	pulse := max(1, uint64((time.Second/4+m.interval-1)/m.interval))
	for _, path := range m.paths {
		if len(path) == 1 && m.frame/pulse%2 != 0 {
			continue
		}
		lights[path[m.frame%uint64(len(path))]] = true
	}
	return lights
}

// Reverse just one cell, keeping even the single-column vertical wire intact.
func motionLight(wire string) string { return blue.Bold(true).Reverse(true).Render(wire) }
