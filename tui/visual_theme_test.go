package tui

import (
	"strings"
	"testing"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

func TestVisualTheme(t *testing.T) {
	oldTheme, oldBlue, oldRow, oldKeys := theme, blue, selectedRow, bindings
	t.Cleanup(func() { theme, blue, selectedRow, bindings = oldTheme, oldBlue, oldRow, oldKeys })
	if titleStyle.GetForeground() != lipgloss.Color("#b69aff") || selectedRow.GetForeground() != lipgloss.Color("#55dff5") {
		t.Fatal("expected violet brand and cyan selection")
	}
	for _, p := range []struct{ name, focus, accent, background string }{
		{"ocean", "#56e1cb", "#7dcfff", "#153e58"},
		{"ember", "#ffd08a", "#ffab91", "#583430"},
		{"contrast", "#00ff99", "#75eaff", "#272766"},
	} {
		if err := (Defaults{Palette: p.name}).ApplyAppearance(); err != nil {
			t.Fatal(err)
		}
		if theme.Success != lipgloss.Color(p.focus) || blue.GetForeground() != lipgloss.Color(p.accent) || selectedRow.GetBackground() != lipgloss.Color(p.background) {
			t.Errorf("palette %s lost its overrides", p.name)
		}
		if successStyle.GetForeground() != lipgloss.Color("#4ade80") {
			t.Fatal("focus changed completion")
		}
	}
}

func TestVisualThemeStatuses(t *testing.T) {
	old := english
	t.Cleanup(func() { SetEnglish(old) })
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		for _, tc := range []struct{ state, zh, en, color string }{
			{"running", "● 运行", "● Active", "#60a5fa"},
			{"completed", "✓ 完成", "✓ Done", "#4ade80"},
			{"pending_review", "◆ 待审", "◆ Review", "#fbbf24"},
			{"failed", "× 失败", "× Failed", "#fb557f"},
		} {
			label := statusLabel(tc.state)
			want := tr(tc.zh, tc.en)
			style := lipgloss.NewStyle().Foreground(lipgloss.Color(tc.color)).Bold(tc.state != "running")
			if label != style.Render(want) {
				t.Fatalf("%s: %q", tc.state, label)
			}
			for _, profile := range []colorprofile.Profile{colorprofile.ANSI, colorprofile.ASCII, colorprofile.NoTTY} {
				var b strings.Builder
				w := colorprofile.Writer{Forward: &b, Profile: profile}
				if _, err := w.WriteString(label); err != nil {
					t.Fatal(err)
				}
				if ansi.Strip(b.String()) != want || strings.Contains(b.String(), "38;2;") {
					t.Errorf("%v: %q", profile, b.String())
				}
			}
		}
	}
}

func TestVisualThemeDashboard(t *testing.T) {
	old := english
	t.Cleanup(func() { SetEnglish(old) })
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		for _, size := range [][2]int{{28, 10}, {48, 40}, {100, 30}} {
			var w Workspace
			w.width, w.height = size[0], size[1]
			for _, state := range []string{"running", "completed", "pending_review", "failed"} {
				w.rows = append(w.rows, entry(record{ID: state, State: state, Title: strings.Repeat("测试 Build ", 15), Body: strings.Repeat("说明 report ", 25)}))
			}
			for _, focus := range []bool{false, true} {
				w.focus = focus
				screen := w.screen()
				lines := strings.Split(screen, "\n")
				if !utf8.ValidString(screen) || len(lines) != w.height || strings.Contains(strings.ReplaceAll(screen, "48;2;32;52;71", ""), "48;2;") {
					t.Fatalf("%v focus=%v invalid size, encoding or background: %q", size, focus, screen)
				}
				for _, line := range lines {
					if ansi.StringWidth(line) > w.width {
						t.Fatalf("%v overflow %q", size, line)
					}
				}
				plain := ansi.Strip(screen)
				if !strings.Contains(plain, "╭▸") {
					t.Fatalf("%v missing focus: %s", size, plain)
				}
				if !focus {
					for _, mark := range []string{"›", "●", "✓", "◆", "×"} {
						if !strings.Contains(plain, mark) {
							t.Fatalf("%v missing %s: %s", size, mark, plain)
						}
					}
				}
			}
		}
	}
}

func TestPhoneGraphFocusWithoutColor(t *testing.T) {
	w := motionBoard(t, false)
	w.width, w.height = 48, 40
	w.graph.compact = true
	for _, pos := range []int{0, 1} {
		w.pos = pos
		rows := w.phoneGraph(46, 30)
		for i := 0; i < 2; i++ {
			if strings.HasPrefix(ansi.Strip(rows[i]), "›") != (pos == i) {
				t.Fatal(pos, i, rows[i])
			}
		}
	}
}
