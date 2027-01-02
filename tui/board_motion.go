package tui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	logoSpan    = 650 * time.Millisecond
	focusSpan   = 320 * time.Millisecond
	outcomeSpan = 950 * time.Millisecond
)

// All board effects share the graph's ticket. A tick changes presentation only.
type boardEffects struct {
	started              bool
	logo, focus, outcome time.Duration
	failed, pulse        bool
	deferred             bool
	awaiting             map[string]int
}

func (e *boardEffects) advance(step time.Duration) {
	e.logo = max(0, e.logo-step)
	e.focus = max(0, e.focus-step)
	e.outcome = max(0, e.outcome-step)
}
func (e boardEffects) active() bool { return e.logo > 0 || e.focus > 0 || e.outcome > 0 || e.pulse }

func (w *Workspace) observeBoard(before Workspace, msg tea.Msg) {
	e := &w.motion.effects
	if _, ok := msg.(tea.WindowSizeMsg); ok && !e.started && !w.tooSmall() {
		e.started = true
		if w.navHeight() == 2 {
			e.logo = logoSpan
		}
	}
	if !e.started {
		return
	}
	if before.page != w.page || before.focus != w.focus {
		e.focus = focusSpan
	}
	if _, ok := msg.(snapshotMsg); !ok || w.err != nil {
		return
	}
	// A disappearing session alone is not evidence of success. Require its
	// archived final state. A failure takes precedence in a mixed batch.
	// Allow a short archive lag without starting a timer or replaying history.
	const archivePolls = 5
	pending := make(map[string]int, len(e.awaiting))
	for id, left := range e.awaiting {
		pending[id] = left
	}
	for _, a := range before.snapshot.Active {
		if a.ID == "" || !(runningState(a.Status) || isActiveStatus(a.Status)) {
			continue
		}
		old := before.snapshot.History.Index[a.ID].State
		if old == "" || old == "unknown" || runningState(old) || isActiveStatus(old) {
			pending[a.ID] = archivePolls
		}
	}
	for _, a := range w.snapshot.Active {
		delete(pending, a.ID)
	}
	done, failed := false, false
	for id, left := range pending {
		switch w.snapshot.History.Index[id].State {
		case "failed", "error":
			failed = true
		case "done", "completed":
			done = true
		case "", "unknown", "exited", "active", "running", "spawning", "stuck":
			if left > 1 {
				pending[id] = left - 1
				continue
			}
		}
		delete(pending, id)
	}
	e.awaiting = pending
	if done || failed {
		e.failed = failed || (e.deferred && e.failed)
		if w.help {
			e.deferred = true
		} else {
			e.outcome = outcomeSpan
		}
	}
}

func (w Workspace) boardPulse() bool {
	if !w.motion.effects.started || w.page != 0 || w.navHeight() != 2 {
		return false
	}
	for _, a := range w.snapshot.Active {
		if a.ID != "" && runningState(a.Status) {
			if stats, _ := w.navigationStats(); stats != "" {
				return true
			}
			if left, _, _ := w.cols(); left == 0 {
				return false
			}
			for _, pane := range w.panes() {
				_, rows := pane.visibleRows(w)
				for _, item := range rows {
					if item.canPulse(item.badge()) && !(pane.page == 3 && w.triage.marked(item.Order, item.ID)) {
						return true
					}
				}
			}
			return false
		}
	}
	return false
}

func (w Workspace) brand() string {
	const name = "LazyNoodle"
	left := w.motion.effects.logo
	if left == 0 {
		return titleStyle.Render(name)
	}
	// A short highlight traverses the existing wordmark without shifting it.
	x := int((logoSpan - left) * time.Duration(len(name)+2) / logoSpan)
	var b strings.Builder
	for i, letter := range name {
		style := titleStyle
		switch x - i {
		case 0:
			style = style.Foreground(theme.Text)
		case 1, 2:
			style = style.Foreground(theme.Success)
		}
		b.WriteString(style.Render(string(letter)))
	}
	return b.String()
}

func (w Workspace) resultMark() string {
	e := w.motion.effects
	if e.outcome == 0 {
		return " "
	}
	mark, style := "✓", successStyle
	if e.failed {
		mark, style = "×", errorStyle
	}
	return style.Reverse(e.outcome > outcomeSpan-260*time.Millisecond).Render(mark)
}

func (w Workspace) liveStyle() lipgloss.Style {
	if !w.motion.effects.pulse || w.motion.interval == 0 {
		return blue
	}
	// An eight-step two-second breath, independent of rendering frequency.
	phase := w.motion.frame / uint64((time.Second/4+w.motion.interval-1)/w.motion.interval) % 8
	switch phase {
	case 1, 7:
		return blue.Bold(true)
	case 2, 6:
		return blue.Foreground(theme.Success)
	case 3, 5:
		return blue.Foreground(theme.Success).Bold(true)
	case 4:
		return blue.Foreground(theme.Text).Bold(true)
	}
	return blue
}

func (w Workspace) panel(title, counter string, lines []string, width, height int, focused bool) []string {
	color := theme.Success
	if left := w.motion.effects.focus; left > 0 {
		color = theme.Brand
		if left > focusSpan/2 {
			color = theme.Text
		}
	}
	return coloredFrame(title, counter, lines, width, height, focused, 0, color)
}
