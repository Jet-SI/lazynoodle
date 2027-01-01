package tui

import tea "charm.land/bubbletea/v2"

// resizeInput consumes only divider gestures and normal-mode resize keys.
func (w *Workspace) resizeInput(msg tea.Msg) bool {
	if w.devBlocked() || w.dev.trends || w.dev.editing || w.zoom || w.compactTerminal() {
		w.draggingSplit = false
		return false
	}
	left := w.sidebarWidth()
	var target int
	switch m := msg.(type) {
	case tea.MouseClickMsg:
		w.draggingSplit = m.Button == tea.MouseLeft && m.Y >= w.navHeight() &&
			m.Y < w.height-1 && m.X >= left-1 && m.X <= left+1
		return w.draggingSplit
	case tea.MouseMotionMsg:
		if !w.draggingSplit || m.Button != tea.MouseLeft {
			return false
		}
		target = m.X
	case tea.MouseReleaseMsg:
		if !w.draggingSplit {
			return false
		}
		w.draggingSplit = false
		return true
	case tea.KeyPressMsg:
		w.draggingSplit = false
		if bindings[m.String()] != "" {
			return false
		}
		step := max(2, w.width*3/100)
		switch m.String() {
		case "<":
			target = left - step
		case ">":
			target = left + step
		default:
			return false
		}
	default:
		return false
	}
	target = w.clampSidebar(target)
	if target != left {
		w.splitPercent = (100*target + w.width/2) / w.width
		w.graph.dx, w.graph.dy = 0, 0
	}
	return true
}
