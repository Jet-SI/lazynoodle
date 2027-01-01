package tui

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var routes map[string]string
var templates = []string{"", "build", "ui", "test", "review"}

var routeRules = []struct {
	role  string
	match *regexp.Regexp
}{
	{"review", regexp.MustCompile(`(?i)审查|审核|\b(reviews?|reviewing|audits?|auditing)\b`)},
	{"test", regexp.MustCompile(`(?i)测试|回归|\b(tests?|testing|regressions?|pytest)\b`)},
	{"ui", regexp.MustCompile(`(?i)界面|交互|浮窗|布局|\b(frontend|layouts?|dialogs?|ui|swiftui)\b`)},
}

func routeKind(prompt, task string) string {
	if task == "review" {
		return "review"
	}
	for _, rule := range routeRules {
		if rule.match.MatchString(prompt) {
			return rule.role
		}
	}
	return "build"
}
func (e *TaskEditor) route() {
	if e.manual || e.edit || len(routes) == 0 {
		return
	}
	var kind string
	if e.preset > 0 {
		kind = templates[e.preset]
	} else {
		kind = routeKind(e.prompt, taskTypes[e.taskType])
	}
	i := indexOfOrZero(providers, routes[kind])
	if i != e.provider {
		e.provider = i
		e.resetModel()
	}
}
func templatePrefix(i int) string {
	return []string{"", tr("实现并验证：", "Implement and verify: "), tr("改进界面交互并测试：", "Improve UI and verify: "), tr("补充回归测试：", "Add regression tests for: "), tr("只读审查，列出证据和风险：", "Read-only review with evidence and risks: ")}[i]
}
func (e *TaskEditor) template() {
	e.prompt = strings.TrimPrefix(e.prompt, templatePrefix(e.preset))
	e.preset = (e.preset + 1) % len(templates)
	e.prompt = templatePrefix(e.preset) + e.prompt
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

// Drafts belong to this client process. Save names rather than indices since
// each project can list providers and models in a different order.
type Drafts map[string]savedDraft
type savedDraft struct {
	editor          TaskEditor
	provider, model string
}

func (w Workspace) SaveDraft(d Drafts) {
	if w.draft == nil {
		delete(d, w.runtimeDir)
		return
	}
	e := *w.draft
	d[w.runtimeDir] = savedDraft{e, providers[e.provider], models[e.model]}
}
func (w *Workspace) LoadDraft(d Drafts) {
	if x, ok := d[w.runtimeDir]; ok {
		e := x.editor
		e.provider = indexOfOrZero(providers, x.provider)
		e.model = indexOfOrZero(models, x.model)
		if providers[e.provider] != x.provider || models[e.model] != x.model {
			w.statusLine = tr("草稿使用的执行者或模型已变化，请确认", "Check the draft's provider and model before sending")
		}
		w.draft = &e
	}
}

// OpenDraft only populates an editor. Submission still uses the normal confirmation path.
func (w *Workspace) OpenDraft(prompt string) {
	w.taskEditor.OpenNew()
	w.taskEditor.prompt = prompt
	w.taskEditor.route()
}
