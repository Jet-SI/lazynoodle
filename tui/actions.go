package tui

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var routes map[string]string
var templates = []string{"", "build", "ui", "test", "review"}

func routeKind(prompt, task string) string {
	if task == "review" {
		return "review"
	}
	p := strings.ToLower(prompt)
	for _, rule := range []struct {
		role  string
		words []string
	}{
		{"review", []string{"审查", "审核", "review", "audit"}},
		{"test", []string{"测试", "回归", "test", "regression"}},
		{"ui", []string{"界面", "交互", "浮窗", "frontend", "layout", "dialog", " ui "}},
	} {
		for _, s := range rule.words {
			if strings.Contains(" "+p+" ", s) {
				return rule.role
			}
		}
	}
	return "build"
}
func (e *TaskEditor) route() {
	if e.manual || e.edit || len(routes) == 0 {
		return
	}
	kind := routeKind(e.prompt, taskTypes[e.taskType])
	if e.preset > 0 {
		kind = templates[e.preset]
	}
	i := indexOfOrZero(providers, routes[kind])
	if i != e.provider {
		e.provider = i
		e.resetModel()
	}
}
func (e *TaskEditor) template() {
	if e.edit {
		return
	}
	e.preset = (e.preset + 1) % len(templates)
	e.manual = false
	e.prompt = []string{"", tr("实现并验证：", "Implement and verify: "), tr("改进界面交互并测试：", "Improve UI and verify: "), tr("补充回归测试：", "Add regression tests for: "), tr("只读审查，列出证据和风险：", "Read-only review with evidence and risks: ")}[e.preset] + e.original
	e.route()
}
func (w *Workspace) handoff(review bool) {
	if len(w.rows) == 0 {
		return
	}
	r := w.rows[w.pos]
	prompt := ""
	if review {
		if r.review < 0 || r.review >= len(w.snapshot.PendingReviews) {
			return
		}
		item := w.snapshot.PendingReviews[r.review]
		prompt = fmt.Sprintf(tr("只读交叉审核 %s。检查分支 %s 相对当前基线的 git diff，报告风险与测试缺口。禁止修改、合并或推送。", "Read-only review of %s. Inspect branch %s against the current base with git diff. Report risks and test gaps. Do not modify, merge or push."), one(item.OrderID), one(item.WorktreeName))
	} else {
		if r.queue >= 0 && r.queue < len(w.snapshot.Queue) {
			prompt = w.snapshot.Queue[r.queue].Prompt
		}
		if prompt == "" && r.ID != "" && filepath.Base(r.ID) == r.ID && r.ID != ".." && r.ID != "." && !filepath.IsAbs(r.ID) {
			root, err := os.OpenRoot(filepath.Join(w.runtimeDir, "sessions"))
			if err == nil {
				defer root.Close()
				f, err := root.Open(filepath.Join(r.ID, "input.txt"))
				if err == nil {
					defer f.Close()
					if st, err := f.Stat(); err == nil && st.Mode().IsRegular() && st.Size() <= 65536 {
						b, _ := io.ReadAll(io.LimitReader(f, 65536))
						prompt = plain(string(b))
						if strings.HasPrefix(prompt, "[order:") {
							if _, rest, ok := strings.Cut(prompt, "for methodology.\n\n"); ok {
								prompt = rest
							} else {
								prompt = ""
							}
						}
					}
				}
			}
		}
		if prompt == "" {
			prompt = r.Title
		}
	}
	e := &w.taskEditor
	e.OpenNew()
	e.prompt = plain(prompt)
	e.route()
	if review && providers[e.provider] == r.Agent && len(providers) > 1 {
		e.provider = (e.provider + 1) % len(providers)
		e.manual = true
		e.resetModel()
	}
}

var MultipleProjects bool
