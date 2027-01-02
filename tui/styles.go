package tui

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
)

// Theme holds the semantic color palette for the TUI.
type Theme struct {
	Brand     color.Color
	Border    color.Color
	Surface   color.Color
	CardBG    color.Color
	Success   color.Color // Legacy focus setting used by LoadPreferences.
	Warning   color.Color
	Error     color.Color
	Info      color.Color
	Text      color.Color
	Dim       color.Color
	Secondary color.Color
	Execute   color.Color
	Plan      color.Color
	Quality   color.Color
	Reflect   color.Color
	Schedule  color.Color
}

var theme = Theme{
	Brand:     lipgloss.Color("#b69aff"),
	Border:    lipgloss.Color("#59647c"),
	Surface:   lipgloss.NoColor{},
	CardBG:    lipgloss.NoColor{},
	Success:   lipgloss.Color("#55dff5"),
	Warning:   lipgloss.Color("#fbbf24"),
	Error:     lipgloss.Color("#fb557f"),
	Info:      lipgloss.Color("#60a5fa"),
	Text:      lipgloss.Color("#e5e9f4"),
	Dim:       lipgloss.Color("#78849e"),
	Secondary: lipgloss.Color("#acb6cd"),
	Execute:   lipgloss.Color("#86efac"),
	Plan:      lipgloss.Color("#93c5fd"),
	Quality:   lipgloss.Color("#fde68a"),
	Reflect:   lipgloss.Color("#f9a8d4"),
	Schedule:  lipgloss.Color("#fdba74"),
}

var (
	titleStyle   = lipgloss.NewStyle().Foreground(theme.Brand).Bold(true)
	accentStyle  = lipgloss.NewStyle().Foreground(theme.Brand)
	dimStyle     = lipgloss.NewStyle().Foreground(theme.Dim)
	mutedStyle   = lipgloss.NewStyle().Foreground(theme.Secondary)
	infoStyle    = lipgloss.NewStyle().Foreground(theme.Info)
	costStyle    = lipgloss.NewStyle().Foreground(theme.Brand)
	successStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#4ade80")).Bold(true)
	warnStyle    = lipgloss.NewStyle().Foreground(theme.Warning).Bold(true)
	errorStyle   = lipgloss.NewStyle().Foreground(theme.Error).Bold(true)
	sectionStyle = lipgloss.NewStyle().Foreground(theme.Secondary).Bold(true)
	labelStyle   = lipgloss.NewStyle().Foreground(theme.Secondary)
	keybarStyle  = lipgloss.NewStyle().Foreground(theme.Brand)

	selectedRowStyle = lipgloss.NewStyle().Foreground(theme.Success).Background(lipgloss.Color("#203447")).Bold(true)

	railStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(theme.Border).
			Foreground(theme.Text).
			Padding(0, 1)
)

func sectionLine(label string, width int) string {
	if width <= lipgloss.Width(label)+3 {
		return sectionStyle.Render(fill(label, width))
	}
	return sectionStyle.Render(label) + " " + dimStyle.Render(strings.Repeat("─", width-lipgloss.Width(label)-1))
}

func loopStateLabel(state string) string {
	return statusLabel(state)
}

func statusLabel(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "draining":
		return warnStyle.Render(tr("Ⅱ 排空中", "Ⅱ Draining"))
	case "stuck":
		return errorStyle.Render(tr("! 卡住", "! Stuck"))
	default:
		return stateBadge(strings.ToLower(strings.TrimSpace(status)))
	}
}

func eventLabel(label string) string {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "cost":
		return costStyle.Render(label)
	case "ticket":
		return accentStyle.Render(label)
	case "read", "edit", "bash", "glob", "grep":
		return mutedStyle.Render(label)
	case "think":
		return dimStyle.Render(label)
	case "dropped":
		return warnStyle.Render(label)
	case "rebuild":
		return dimStyle.Render(label)
	case "bootstrap":
		return accentStyle.Render(label)
	default:
		return dimStyle.Render(label)
	}
}

// wrapText wraps s to maxWidth using word boundaries. Long words that exceed
// maxWidth are broken at the width boundary. Returns a slice of lines.
func wrapText(s string, maxWidth int) []string {
	if maxWidth <= 0 {
		return []string{s}
	}
	var lines []string
	for _, paragraph := range strings.Split(s, "\n") {
		if strings.TrimSpace(paragraph) == "" {
			lines = append(lines, "")
			continue
		}
		// Preserve leading whitespace so indented content (JSON, code)
		// keeps its structure.
		trimmed := strings.TrimLeft(paragraph, " \t")
		indent := paragraph[:len(paragraph)-len(trimmed)]
		indentWidth := len(indent)

		words := strings.Fields(trimmed)
		wrapWidth := maxWidth - indentWidth
		if wrapWidth < 10 {
			wrapWidth = 10
		}
		var line string
		for _, word := range words {
			// Break long words.
			for len(word) > wrapWidth {
				if line != "" {
					lines = append(lines, indent+line)
					line = ""
				}
				lines = append(lines, indent+word[:wrapWidth])
				word = word[wrapWidth:]
			}
			if line == "" {
				line = word
			} else if len(line)+1+len(word) <= wrapWidth {
				line += " " + word
			} else {
				lines = append(lines, indent+line)
				line = word
			}
		}
		if line != "" {
			lines = append(lines, indent+line)
		}
	}
	if len(lines) == 0 {
		lines = []string{""}
	}
	return lines
}

// renderEmptyState renders the noodle bowl art with a message, centered
// horizontally and vertically within the given dimensions.
// Falls back to text-only when the viewport is too short for the bowl art.
func renderEmptyState(msg string, width, height int) string {
	bowl := dimStyle.Render(noodleBowl)
	text := dimStyle.Render(msg)
	content := bowl + "\n\n" + text
	if lipgloss.Width(bowl) > width || strings.Count(content, "\n")+1 > height {
		content = text
	}
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, content)
}

const noodleBowl = "" +
	"⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⢀⣤⣦⣤⣤⣤⣤⣤⣶⣶⡄⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀\n" +
	"⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⣸⡿⠛⢻⠛⢻⠛⢻⣿⡟⠁⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀\n" +
	"⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⢀⣿⡇⠀⡿⠀⣼⠀⢸⣿⡅⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀\n" +
	"⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠘⣿⡇⠀⣿⠀⢹⠀⢸⣿⡇⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⢀⣀⣠⣤⣤⡀\n" +
	"⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠸⣿⡀⠸⡆⠘⣇⠀⢿⣷⠀⠀⠀⠀⣀⣠⣤⣶⣶⣾⣿⠿⠿⠛⠋⢻⡆\n" +
	"⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⣿⡇⠀⣿⠀⢿⣄⣸⣿⣦⣤⣴⠿⠿⠛⠛⠉⠁⢀⣀⣀⣀⣄⣤⣼⣿\n" +
	"⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⢀⣿⡇⠀⡿⠀⣼⣿⣿⣯⣿⣦⣤⣤⣶⣶⣶⣿⢿⠿⠟⠿⠛⠛⠛⠛⠋\n" +
	"⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⢸⣿⠁⣸⠃⢠⡟⢻⣿⣿⣿⣿⣿⣭⣭⣭⣵⣶⣤⣀⣄⣠⣤⣤⣴⣶⣦\n" +
	"⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⢠⣿⡇⠀⣿⠀⣸⠀⢸⣿⣶⣦⣤⣤⣄⣀⣀⣀⠀⠀⠉⠈⠉⠈⠉⠉⢽⣿\n" +
	"⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⣀⣸⣿⡇⠀⣿⠀⢸⠀⢸⣿⡿⣿⣿⣿⣿⡟⠛⠻⠿⠿⠿⣿⣶⣶⣶⣶⣿⣿\n" +
	"⠀⠀⠀⠀⠀⠀⠀⢀⣤⣶⣿⡿⣿⣿⣿⣷⠀⠹⡆⠘⣇⠈⣿⡟⠛⠛⠛⠾⣿⡳⣄⠀⠀⠀⠀⠀⠀⠈⠉⠉⠁\n" +
	"⠀⠀⠀⠀⠀⠀⣰⣿⢟⡭⠒⢀⣐⣲⣿⣿⡇⠀⣷⠀⢿⠀⢸⣏⣈⣁⣉⣳⣬⣻⣿⣷⣀⠀⠀⠀⠀⠀⠀⠀⠀\n" +
	"⠀⠀⣀⣤⣾⣿⡿⠟⠛⠛⠿⣿⣋⣡⠤⢺⡇⠀⡿⠀⣼⠀⢸⣿⠟⠋⣉⢉⡉⣉⠙⠻⢿⣯⣿⣦⣄⠀⠀⠀⠀\n" +
	"⢠⣾⡿⢋⣽⠋⣠⠊⣉⠉⢲⣈⣿⣧⣶⣿⠁⢠⣇⣠⣯⣀⣾⠧⠖⣁⣠⣤⣤⣤⣭⣷⣄⠙⢿⡙⢿⣷⡀⠀⠀\n" +
	"⢸⣿⣄⠸⣧⣼⣁⡎⣠⡾⠛⣉⠀⠄⣈⣉⠻⢿⣋⠁⠌⣉⠻⣧⡾⢋⡡⠔⠒⠒⠢⢌⣻⣶⣾⠇⣸⣿⡇⠀⠀\n" +
	"⣹⣿⣿⣷⣦⣍⣛⠻⠿⠶⢾⣤⣤⣦⣤⣬⣷⣬⣿⣦⣤⣬⣷⣼⣿⣧⣴⣾⠿⠿⠿⢛⣛⣩⣴⣾⣿⣿⡇⠀⠀\n" +
	"⣸⣿⣟⡾⣽⣻⢿⡿⣷⣶⣦⣤⣤⣤⣬⣭⣉⣍⣉⣉⣩⣩⣭⣭⣤⣤⣤⣴⣶⣶⣿⡿⣿⣟⣿⣽⣿⣿⡇⠀⠀\n" +
	"⢸⣿⡍⠉⠛⠛⠿⠽⣷⣯⣿⣽⣻⣻⣟⢿⣻⢿⡿⣿⣟⣿⣻⢟⣿⣻⢯⣿⣽⣾⣷⠿⠗⠛⠉⠁⢸⣿⡇⠀⠀\n" +
	"⠘⣿⣧⠀⠀⠀⠀⠀⠀⠀⠈⠉⠉⠉⠉⠛⠙⠛⠛⠛⠛⠋⠛⠋⠉⠉⠉⠉⠁⠀⠀⠀⠀⠀⠀⠀⣿⡿⠀⠀⠀\n" +
	"⠀⠹⣿⣆⠀⠀⠀⠀⠀⠀⠀⠀⣴⣿⣷⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⣴⣿⣦⡀⠀⠀⠀⠀⠀⠀⣼⣿⠇⠀⠀⠀\n" +
	"⠀⠀⠹⣿⣆⠀⠀⠀⠀⠀⠀⠀⠻⠿⠟⠀⠀⠀⠿⣦⣤⠞⠀⠀⠀⠻⠿⠟⠀⠀⠀⠀⠀⢀⣼⣿⠋⠀⠀⠀⠀\n" +
	"⠀⠀⠀⠘⢿⣷⣶⣶⣤⣤⣤⣀⣀⣀⡀⣀⠀⡀⠀⠀⠀⡀⣀⡀⣀⣀⣀⣠⣤⣤⣴⣶⣶⣿⡿⠃⠀⠀⠀⠀⠀\n" +
	"⠀⠀⠀⠀⠀⠙⢿⣿⣾⡙⠯⠿⠽⢿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⠿⠿⠿⠙⢋⣿⣿⡿⠋⠀⠀⠀⠀⠀⠀⠀\n" +
	"⠀⠀⠀⠀⠀⠀⠀⠙⠻⢿⣶⣤⣀⣀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⣀⣀⣤⣾⣿⠿⠋⠀⠀⠀⠀⠀⠀⠀⠀⠀\n" +
	"⠀⠀⠀⠀⠀⠀⠀⠀⠀⢀⣈⠙⠻⠿⡿⠷⠶⡶⠶⠶⠶⠶⠶⣾⢿⣿⢿⠛⣉⣡⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀"
