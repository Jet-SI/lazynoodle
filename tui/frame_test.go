package tui

import (
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestPanelFrame(t *testing.T) {
	want := []string{"╭任务────╮", "│中文abcd│", "│x       │", "│        │", "╰─────1/2╯"}
	got := panelFrame("任务", "1/2", []string{"中文abcd", "x"}, 10, 5, false)
	if len(got) != len(want) {
		t.Fatalf("got %d rows, want %d", len(got), len(want))
	}
	for i, row := range got {
		if plain := ansi.Strip(row); plain != want[i] {
			t.Errorf("row %d = %q, want %q", i, plain, want[i])
		}
	}
}

func TestPanelFrameFocusAndTruncation(t *testing.T) {
	line := "\x1b[31m中文测试\x1b[0m"
	for _, focused := range []bool{false, true} {
		got := panelFrame("", "", []string{line, "overflow"}, 7, 3, focused)
		style := dimStyle
		if focused {
			style = style.Foreground(theme.Success)
		}
		side := style.Render("│")
		if got[1] != side+fill(line, 5)+side || ansi.Strip(got[1]) != "│中文…│" {
			t.Errorf("focused=%t: %q", focused, got[1])
		}
		if ansi.Strip(got[0]) != "╭─────╮" || ansi.Strip(got[2]) != "╰─────╯" {
			t.Errorf("empty labels: %q", got)
		}
	}
}

func TestPanelFrameSmallSizes(t *testing.T) {
	label := "\x1b[34m中文标题\x1b[0m"
	for width := 0; width <= 10; width++ {
		for height := 0; height <= 4; height++ {
			got := panelFrame(label, label, []string{label}, width, height, true)
			if len(got) != height {
				t.Fatalf("got %d rows, want %d", len(got), height)
			}
			for _, row := range got {
				if n := lipgloss.Width(row); n != width {
					t.Errorf("width of %q = %d, want %d", row, n, width)
				}
			}
		}
	}
}
