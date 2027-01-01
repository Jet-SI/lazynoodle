package tui

import "charm.land/lipgloss/v2"

// joinLayout places the rail on the left and the pane on the right with a gap.
func joinLayout(rail, pane string) string {
	return lipgloss.JoinHorizontal(lipgloss.Top, rail, " ", pane)
}

// The five reserved cells are the divider and the detail frame with padding.
func (w Workspace) sidebarWidth() int {
	if w.splitPercent == 0 {
		return min(58, max(28, w.width*sidebarPercent/100))
	}
	return w.clampSidebar((w.width*w.splitPercent + 50) / 100)
}

func (w Workspace) clampSidebar(x int) int {
	return max(24, min(x, w.width-5-30, w.width*65/100))
}
