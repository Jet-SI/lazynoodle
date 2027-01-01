package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"lazynoodle/internal/snapshot"
	"lazynoodle/loop"
)

// Demo owns only a synthetic snapshot. It never starts Workspace.Init, loads
// project documents, or forwards input to the live control handlers.
type Demo struct{ board Workspace }

func NewDemo(studio bool) Demo {
	w := Workspace{Model: NewModel(Options{RuntimeDir: "relay/.noodle"}), cache: &reportCache{}}
	w.width, w.height = 90, 24
	w.studio.on = studio
	s := &w.snapshot
	s.Branch = "main"
	s.LoopState = "running"
	s.Mode = "supervised"
	task := tr("断线重连", "Reconnect after disconnect")
	s.Active = []Session{{ID: "stream", Provider: "codex", Title: task, Status: "running", DurationSeconds: 83, TaskKey: "execute", CurrentAction: tr("验证离线后重连能否恢复未读消息", "Checking unread messages after reconnecting")}}
	s.ActiveOrderIDs = []string{"stream"}
	s.Orders = []snapshot.Order{{ID: "stream", Title: task, Status: "active", Stages: []snapshot.Stage{{SessionID: "stream", Provider: "codex", TaskKey: "execute", Status: "active"}}}}
	review := record{ID: "readme", Order: "docs", Title: tr("完善安装说明", "Improve installation guide"), Agent: "claude", State: "done", Seconds: 42, Body: tr("已补充校验下载文件的步骤。按 d 检查示例差异。", "Added a download verification step. Press d for the sample diff.")}
	s.PendingReviews = []loop.PendingReviewItem{{OrderID: review.Order, Title: review.Title, Provider: review.Agent, SessionID: review.ID}}
	s.History.Records = []record{review, {ID: "search", Order: "search", Title: tr("搜索筛选", "Search filters"), Agent: "agy", Seconds: 65, State: "done", Decision: "merged", Body: tr("搜索结果已按状态筛选，12 项测试通过。", "Filtered results by status. All 12 tests passed.")}}
	s.History.Index = map[string]record{review.ID: review}
	w.ShowWorkflow()
	return Demo{board: w}
}

func (Demo) Init() tea.Cmd { return nil }

func (d Demo) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	w := &d.board
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		w.width, w.height = m.Width, m.Height
	case tea.KeyPressMsg:
		key := m.String()
		if key == "q" || key == "ctrl+c" {
			return d, tea.Quit
		}
		if w.tooSmall() {
			return d, nil
		}
		switch key {
		case "esc", "left":
			if w.patch != "" {
				w.closePatch()
			} else {
				w.leaveReading()
			}
		case "d":
			if w.patch != "" {
				w.closePatch()
			} else if w.page == 2 && len(w.rows) > 0 && w.rows[w.pos].review >= 0 {
				w.patchTitle = "README.md"
				w.patch = "--- a/README.md\n+++ b/README.md\n@@ -1 +1,2 @@\n Download the archive.\n+Verify the SHA-256 checksum before installation."
				w.focus = true
				w.scroll = 0
			}
		case "1", "2", "3", "4", "5", "tab", "shift+tab":
			if w.patch != "" {
				w.closePatch()
			}
			if w.studio.on {
				w.studioKey(key)
				break
			}
			page := (w.page + 1) % 5
			if key == "shift+tab" {
				page = (w.page + 4) % 5
			} else if len(key) == 1 {
				page = (int(key[0]-'1') + 4) % 5
			}
			w.switchTo(page)
		case "enter", "right":
			if !w.focus && len(w.rows) > 0 {
				w.readSelection()
			}
		case "j", "k", "up", "down", "shift+left", "shift+right":
			if w.graphOpen() && w.graphKey(key) {
				break
			}
			if key == "shift+left" || key == "shift+right" {
				break
			}
			delta := 1
			if key == "k" || key == "up" {
				delta = -1
			}
			if w.focus {
				w.scroll = max(0, min(w.scroll+delta, w.maxOffset()))
			} else {
				w.choose(w.pos + delta)
			}
		}
	}
	return d, nil
}

func (d Demo) View() tea.View {
	w := d.board
	lines := strings.Split(w.screen(), "\n")
	if !w.tooSmall() {
		hint := tr("演示 · 只读", "Demo · read only")
		if w.width < 54 {
			hint = tr("演示", "Demo")
		}
		review := "4"
		if w.studio.on {
			review = "5"
		}
		action := review + tr(" 审核", " Review")
		if w.page == 2 {
			action = tr("d 差异", "d Diff")
		}
		if w.focus {
			action = tr("Esc 返回", "Esc Back")
		}
		help := hint + "  " + action + tr("  q 退出", "  q Quit")
		more := tr("  1–5 切页  ↑↓ 选择  → 阅读", "  1–5 Pages  ↑↓ Select  → Read")
		if ansi.StringWidth(help+more) <= w.width {
			help += more
		}
		lines[len(lines)-1] = warnStyle.Render(fill(help, w.width))
	}
	v := tea.NewView(strings.Join(lines, "\n"))
	v.AltScreen = true
	return v
}
