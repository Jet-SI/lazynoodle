package tui

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
)

func panelFrame(title, counter string, lines []string, width, height int, focused bool) []string {
	return alertFrame(title, counter, lines, width, height, focused, 0)
}
func alertFrame(title, counter string, lines []string, width, height int, focused bool, level int) []string {
	return coloredFrame(title, counter, lines, width, height, focused, level, theme.Success)
}
func coloredFrame(title, counter string, lines []string, width, height int, focused bool, level int, focusColor color.Color) []string {
	if height <= 0 {
		return nil
	}
	rows := make([]string, height)
	if width <= 0 {
		return rows
	}
	style := dimStyle
	if level >= unhealthy {
		style = errorStyle
	} else if level == quiet {
		style = warnStyle
	} else if focused {
		style = style.Foreground(focusColor)
	}
	heading := style.Bold(true)
	if level == 0 && !focused {
		heading = sectionStyle
	}
	// Keep the first cell reserved for the rule or focus pointer so tab hitboxes stay aligned.
	if focused && strings.HasPrefix(title, "─") {
		title = "▸" + strings.TrimPrefix(title, "─")
	}
	inner := max(0, width-2)
	edge := func(left, label, right string, alignRight bool) string {
		if width == 1 {
			return style.Render(left)
		}
		n := min(inner, lipgloss.Width(label))
		rule := style.Render(strings.Repeat("─", inner-n))
		text := fill(label, n)
		if alignRight {
			return style.Render(left) + rule + style.Render(text) + style.Render(right)
		}
		return style.Render(left) + heading.Render(text) + rule + style.Render(right)
	}
	rows[0] = edge("╭", title, "╮", false)
	if height > 1 {
		rows[height-1] = edge("╰", counter, "╯", true)
	}
	side := style.Render("│")
	for i := 1; i < height-1; i++ {
		rows[i] = side
		if width > 1 {
			line := ""
			if i-1 < len(lines) {
				line = lines[i-1]
			}
			rows[i] += fill(line, inner) + side
		}
	}
	return rows
}
