package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"lazynoodle/internal/ofstats"
)

func visualHub() *ProjectHub {
	h := &ProjectHub{width: 28, height: 10}
	p := projectSummary{Root: "/demo/" + strings.Repeat("项目", 24)}
	for _, kind := range []string{"order", "review", "agent"} {
		p.tasks = append(p.tasks, hubTask{hubKey: hubKey{Root: p.Root, Kind: kind}, Title: "Demo", State: "running"})
	}
	h.picker.items = []projectSummary{p}
	reset := time.Date(2030, 4, 5, 6, 7, 0, 0, time.Local)
	h.resources = &resourceBook{entries: []resourceEntry{
		{account: ofstats.Account{Name: "alpha", Agent: "Codex", Limits: []ofstats.Limit{{Title: "5h", Used: 25, Resets: reset.Format(time.RFC3339)}}},
			usage: ofstats.Usage{Days: []ofstats.Day{{Day: "2026-01-01", Tokens: 0}, {Day: "2026-01-03", Tokens: 70}, {Day: "2026-01-04", Tokens: 30}}}},
		{account: ofstats.Account{Name: "gamma", Agent: "Claude"}},
		{account: ofstats.Account{Name: "beta", Agent: "Codex"}},
	}}
	return h
}

func visualLines(t *testing.T, h *ProjectHub) []string {
	t.Helper()
	lines := strings.Split(ansi.Strip(h.View().Content), "\n")
	if len(lines) != h.height {
		t.Fatalf("height %d: %q", len(lines), lines)
	}
	for _, line := range lines {
		if ansi.StringWidth(line) > h.width {
			t.Fatalf("overflow %q", line)
		}
	}
	return lines
}

func TestHubVisualPages(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		for _, size := range [][2]int{{28, 10}, {48, 40}, {100, 30}} {
			h := visualHub()
			h.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			for page := 1; page <= 5; page++ {
				h.Update(tea.KeyPressMsg{Code: rune('0' + page)})
				lines := visualLines(t, h)
				view := strings.Join(lines, "\n")
				footer := lines[h.height-1]
				if !strings.Contains(lines[0], fmt.Sprintf("[%d", page)) || !strings.Contains(lines[0], tr("5用量", "5Usage")) || !strings.Contains(footer, "r") || !strings.Contains(footer, "q") || strings.Contains(footer, "…") {
					t.Fatal(view)
				}
				if strings.Contains(view, " │ ") != (h.width == 100) {
					t.Fatal(view)
				}
				if page != 5 {
					continue
				}
				for _, want := range []string{"Codex", "alpha", "beta", "75%", "█", "░", tr("重置", "Reset"), "2030-04-05 06:07", "▁█▄"} {
					if !strings.Contains(view, want) {
						t.Fatalf("missing %q\n%s", want, view)
					}
				}
				if h.width > 28 && (strings.Index(view, "gamma") < strings.Index(view, "beta") || strings.Count(view, "Codex") != 1) {
					t.Fatal(view)
				}
				h.Update(tea.KeyPressMsg{Code: tea.KeyRight})
				if h.resources.pos != 2 {
					t.Fatal("account order")
				}
			}
			h.Update(tea.KeyPressMsg{Code: tea.KeyTab})
			if h.tab != 0 {
				t.Fatal(h.tab)
			}
		}
	}
}

func TestHubVisualScrollAndMissing(t *testing.T) {
	h := visualHub()
	h.tab = 4
	initial := visualLines(t, h)
	h.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	last := visualLines(t, h)
	if initial[9] != last[9] || !strings.Contains(last[8], "2026-01-01") || strings.Contains(strings.Join(last, " "), "2026-01-02") {
		t.Fatal(last)
	}
	h.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if strings.Contains(visualLines(t, h)[8], "2026-01-01") {
		t.Fatal("scroll up")
	}
	h.Update(tea.KeyPressMsg{Code: tea.KeyHome})
	if strings.Join(visualLines(t, h), "") != strings.Join(initial, "") {
		t.Fatal("scroll home")
	}
	h.resources.entries = h.resources.entries[1:]
	view := strings.Join(visualLines(t, h), " ")
	if strings.ContainsAny(view, "%█░▁━") || strings.Contains(view, "0001") || !strings.Contains(view, tr("暂无用量", "No usage")) {
		t.Fatal(view)
	}
}

func TestHubVisualRoutePreview(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{true, false} {
		SetEnglish(en)
		h := visualHub()
		h.tab = 4
		h.ConfigureRoutes("demo", RouteDraft{Profiles: []RouteProfile{{Name: "alpha", Provider: "codex"}}}, func(_ RouteDraft, save bool) ([]string, error) {
			if save {
				t.Fatal("unexpected save")
			}
			return []string{"codex → alpha"}, nil
		})
		view := strings.Join(visualLines(t, h), " ")
		if !strings.Contains(view, tr("实际未知", "Actual unknown")) || !strings.Contains(view, tr("预览", "Preview")) {
			t.Fatal(view)
		}
		h.Update(tea.KeyPressMsg{Code: 'e'})
		lines := visualLines(t, h)
		if !strings.Contains(lines[0], tr("实际未执行", "Actual: no launch")) || !strings.Contains(strings.Join(lines, " "), "codex → alpha") || !strings.Contains(lines[9], "Esc") {
			t.Fatal(lines)
		}
	}
}

func TestHubTightestWindow(t *testing.T) {
	h := visualHub()
	h.tab = 4
	a := &h.resources.entries[0].account
	a.Limits = []ofstats.Limit{{Title: "5h", Used: 15}, {Title: "Week", Used: 97}}
	for _, width := range []int{28, 48, 100} {
		h.width = width
		row := visualLines(t, h)[2]
		if !strings.Contains(row, "3%") || strings.Contains(row, "85%") {
			t.Fatal(row)
		}
	}
}

func TestHubPathPaging(t *testing.T) {
	for _, width := range []int{80, 81, 100, 101} {
		for _, tab := range []int{0, 1} {
			h := visualHub()
			h.width = width
			path := strings.Repeat("a", h.detailWidth()) + "XYZ" + strings.Repeat("b", width)
			h.picker.items[0].Root = path
			h.picker.items[0].tasks[0].Root = path
			h.tab = tab
			h.move(0)
			h.Update(tea.KeyPressMsg{Code: tea.KeyRight})
			if !strings.Contains(h.pathLine(path), "XYZ") {
				t.Fatal(width, tab, h.offset)
			}
			h.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
			if h.offset != 0 {
				t.Fatal(h.offset)
			}
		}
	}
}
