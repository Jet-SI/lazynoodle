package tui

import (
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"lazynoodle/internal/acceptance"
)

// Authorization lives only in this dashboard. Never deserialize it from a
// checkpoint, inherit it in another project, or extend it to replacement IDs.
type checkWatch struct {
	dir, plan, digest string
	orders            []string
}

func (w Workspace) checkTargets() checkWatch {
	t := w.team
	if t == nil || !t.Strict || t.Ticket != nil || t.Phase != executing || t.Plan.ID == "" || w.snapshot.Mode != "supervised" {
		return checkWatch{}
	}
	watch := checkWatch{dir: w.runtimeDir, plan: t.Plan.ID}
	for _, s := range t.Steps {
		if !s.Work.Done && s.Work.ID != "" && (s.Files == nil || len(s.Files) > 0) {
			watch.orders = append(watch.orders, s.Work.ID)
		}
	}
	return watch
}

func (w *Workspace) previewWatch() {
	p := &w.checks
	if w.watch != nil {
		w.watch = nil
		p.note = tr("自动验收已关闭，已启动的检查继续运行", "Auto checks off. Started checks continue.")
		return
	}
	watch := w.checkTargets()
	if len(watch.orders) == 0 || p.busy != "" {
		p.note = tr("需要正在执行的监督团队及待交付写任务", "Requires a running supervised Team with unfinished writes")
		return
	}
	path, err := ContractPath(filepath.Dir(w.runtimeDir))
	if err != nil {
		p.note = one(err.Error())
		return
	}
	profile, err := acceptance.Load(path)
	if err != nil {
		p.note = one(err.Error())
		return
	}
	if profile == nil {
		p.note = "lazynoodle verify init"
		return
	}
	watch.digest = profile.Digest
	p.mode, p.offset, p.arm = "auto", 0, watch
	p.lines = []string{tr("仅本看板、本轮列出的工单", "Only these orders in this dashboard"), one(watch.plan)}
	for _, order := range watch.orders {
		p.lines = append(p.lines, one(order))
	}
	p.lines = append(p.lines, checkCommands(profile)...)
	p.lines = append(p.lines, warnStyle.Render(tr("仅限可信项目。交叉审核通过后，按队首顺序以你的权限自动运行项目代码，使用届时的合并基线。失败即停，不会合并。Shift+A 关闭。", "Trusted projects only. Run project code with your permissions after peer approval at the queue head, against the base at that time. Stop on failure. No merge. Shift+A disables.")))
}

func checkCommands(p *acceptance.Profile) []string {
	lines := []string{"", tr("允许修改", "Allowed paths") + " · " + nonEmpty(one(strings.Join(p.Allow, ", ")), tr("全部", "All")), "git diff --check"}
	for _, step := range p.Checks {
		lines = append(lines, blue.Render(one(step.Name))+fmt.Sprintf(" · %ds", step.Timeout), fmt.Sprintf("%q", step.Argv))
	}
	if len(p.Checks) == 0 {
		lines = append(lines, tr("仅范围和空白检查，未配置测试", "Scope and whitespace only. No tests configured."))
	}
	return lines
}

func (w *Workspace) stopWatch() {
	w.watch = nil
	w.statusLine = tr("自动验收已停，请在 v 核对队列", "Auto checks stopped. Inspect queue with v")
	if w.checks.open {
		w.checks.note = w.statusLine
	}
}

func (w *Workspace) pollWatch() tea.Cmd {
	a := w.watch
	if a == nil {
		return nil
	}
	targets := w.checkTargets()
	if a.dir != targets.dir || a.plan != targets.plan || len(targets.orders) == 0 {
		w.stopWatch()
		return nil
	}
	if !slices.ContainsFunc(a.orders, func(order string) bool { return slices.Contains(targets.orders, order) }) {
		w.stopWatch()
		return nil
	}
	if w.team.Paused || w.team.Failure != nil || w.checks.busy != "" || w.checks.open && w.checks.mode != "" || (w.snapshot.LoopState != "running" && w.snapshot.LoopState != "idle") {
		return nil
	}
	queue := w.queueItems()
	if len(queue) == 0 {
		return nil
	}
	r := queue[0]
	if !slices.Contains(a.orders, r.OrderID) || !slices.Contains(targets.orders, r.OrderID) {
		return nil
	}
	e := w.snapshot.evidence[r.OrderID]
	if e.Contract != a.digest || e.Order != r.OrderID || e.Session == "" || e.Session != r.SessionID || e.Stage != r.StageIndex || e.Tree != r.WorktreeName || e.Head == "" || e.Base == "" {
		w.stopWatch()
		return nil
	}
	switch e.State {
	case "passed", "running":
		return nil
	case "missing", "stale":
	default:
		w.stopWatch()
		return nil
	}
	for _, s := range w.team.Steps {
		if s.Work.ID != r.OrderID {
			continue
		}
		if !s.Work.Sent || !s.Review.Sent || !s.Review.Done {
			return nil
		}
		if s.Head != e.Head || s.Verdict.Head != s.Head || s.Verdict.Result != "pass" || s.WorkSession != "" && s.WorkSession != e.Session || s.Work.Agent == "" || s.Review.Agent == "" || normalizeProvider(s.Work.Agent) == normalizeProvider(s.Review.Agent) {
			w.stopWatch()
			return nil
		}
		// Consume the permission before scheduling. Never loop on an old snapshot.
		a.orders = slices.DeleteFunc(slices.Clone(a.orders), func(id string) bool { return id == r.OrderID })
		if len(a.orders) == 0 {
			w.watch = nil
		}
		return w.runChecks(e.Identity, autoRun)
	}
	return nil
}

func (w *Workspace) runChecks(id acceptance.Identity, mode checkMode) tea.Cmd {
	root := filepath.Dir(w.runtimeDir)
	p := &w.checks
	p.mode, p.busy, p.note = "", id.Order, ""
	return func() tea.Msg {
		_, err := verifyNext(root, id.Order, &id, io.Discard, mode)
		return verificationResult{mode: "run", order: id.Order, err: err}
	}
}
