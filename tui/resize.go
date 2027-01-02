package tui

import tea "charm.land/bubbletea/v2"

// resizeInput consumes only divider gestures and normal-mode resize keys.
func (w *Workspace) resizeInput(msg tea.Msg) bool {
	if w.devBlocked() || w.dev.trends || w.dev.editing || w.zoom || w.compactTerminal() {
		w.draggingSplit = false
		w.graph.dragging = false
		return false
	}
	if w.resizeGraph(msg) {
		return true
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

func (w *Workspace) resizeGraph(msg tea.Msg) bool {
	if !w.graphOpen() || !w.dependencyGraph() || w.zoom || w.compactTerminal() {
		w.graph.dragging = false
		return false
	}
	left, width, h := w.cols()
	switch m := msg.(type) {
	case tea.MouseClickMsg:
		w.graph.dragging = false
		if m.Button != tea.MouseLeft || m.X < left+3 || m.X >= w.width-2 || width < 38 || h < 13 {
			return false
		}
		g, cards := w.cardLayout(width, h)
		w.graph.dragging = m.Y == w.navHeight()+1+w.depGraphHeight(g, cards, h)
		if w.graph.dragging {
			w.draggingSplit = false
		}
		return w.graph.dragging
	case tea.MouseMotionMsg:
		if w.graph.dragging && m.Button == tea.MouseLeft {
			y := max(5, min(h-4, m.Y-w.navHeight()-1))
			w.graph.split = (100*y + h/2) / h
			w.graph.dy = 0
			return true
		}
	case tea.MouseReleaseMsg:
		if w.graph.dragging {
			w.graph.dragging = false
			return true
		}
	case tea.KeyPressMsg, tea.WindowSizeMsg:
		w.graph.dragging = false
	}
	return false
}
