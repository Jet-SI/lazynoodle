package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"strings"
	"testing"
)

func TestFloatingPanels(t *testing.T) {
	for _, size := range [][2]int{{34, 10}, {68, 16}, {97, 28}, {107, 55}, {136, 45}} {
		w := NewWorkspace(Options{RuntimeDir: t.TempDir()})
		w.width, w.height = size[0], size[1]
		w.snapshot.History.Records = []record{{ID: "job", Title: "中文任务", Body: strings.Repeat("中文测量 Test 中文行宽\n", 65)}}
		w.switchTo(1)
		parts := w.panes()
		last := parts[len(parts)-1]
		if last.y+last.h != w.height-1-w.navHeight() || len(parts) != 1 {
			t.Fatal(parts)
		}
		before := w.screen()
		for _, key := range []string{"?", "n"} {
			press12(&w, key)
			lines := strings.Split(ansi.Strip(w.screen()), "\n")
			if len(lines) != w.height {
				t.Fatal("height")
			}
			for i, line := range lines {
				if ansi.StringWidth(line) != w.width {
					t.Fatalf("%v %d %q", size, i, line)
				}
			}
			if w.width > 68 && w.height > 27 && !strings.HasPrefix(lines[0], "LazyNoodle") {
				t.Fatal("lost background")
			}
			if key == "?" {
				press12(&w, "G")
				all, n := w.helpContent()
				if w.helpScroll != len(all)-n || !strings.Contains(ansi.Strip(w.screen()), ansi.Strip(all[len(all)-1])) {
					t.Fatal(size, ansi.Strip(w.screen()))
				}
			}
			v, _ := w.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
			w = v.(Workspace)
			if before != w.screen() {
				t.Fatal("did not restore board")
			}
		}
	}
}
