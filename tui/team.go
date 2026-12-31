package tui

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"lazynoodle/loop"
)

// The planner proposes work, never scheduler commands. Only the local client
// chooses providers, order IDs, models, and when to release dependencies.
type proposal struct {
	Role   string `json:"role"`
	Prompt string `json:"prompt"`
	After  []int  `json:"after"`
}

func parsePlan(body string) ([]proposal, error) {
	body = strings.TrimSpace(body)
	if strings.HasPrefix(body, "\x60\x60\x60json\n") && strings.HasSuffix(body, "\x60\x60\x60") {
		body = strings.TrimSuffix(strings.TrimPrefix(body, "\x60\x60\x60json\n"), "\x60\x60\x60")
	}
	var plan struct {
		Tasks []proposal `json:"tasks"`
	}
	dec := json.NewDecoder(strings.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&plan); err != nil {
		return nil, err
	}
	if dec.Decode(new(any)) != io.EOF || len(plan.Tasks) < 1 || len(plan.Tasks) > 6 {
		return nil, fmt.Errorf("%s", tr("需要 1–6 个任务，且只能返回一份计划", "Expected one plan with 1–6 tasks"))
	}
	seen := map[string]bool{}
	for i, p := range plan.Tasks {
		if (p.Role != "build" && p.Role != "ui" && p.Role != "test") || one(p.Prompt) == "" || len(p.Prompt) > 4096 || seen[one(p.Prompt)] || plain(p.Prompt) != p.Prompt {
			return nil, fmt.Errorf(tr("第 %d 项角色或内容无效", "Invalid role or prompt at step %d"), i+1)
		}
		seen[one(p.Prompt)] = true
		deps := map[int]bool{}
		for _, n := range p.After {
			if n < 1 || n > i || deps[n] {
				return nil, fmt.Errorf(tr("第 %d 项依赖无效", "Invalid dependency at step %d"), i+1)
			}
			deps[n] = true
		}
	}
	return plan.Tasks, nil
}

func teamAgent(role string) string {
	if v := routes[role]; v != "" {
		return v
	}
	return map[string]string{"build": "codex", "ui": "claude", "test": "agy", "review": "claude"}[role]
}
func reviewer(agent string) string {
	for _, v := range []string{teamAgent("review"), "codex", "claude"} {
		if v != agent {
			return v
		}
	}
	return "agy"
}

type teamPhase int

const (
	proposed teamPhase = iota
	planning
	preview
	executing
	finished
	halted
)

type job struct {
	id, agent, prompt string
	sent, done        bool
}
type teamStep struct {
	proposal
	work, review job
	head         string
	wasPending   bool
}
type teamRun struct {
	goal             string
	template         int
	phase            teamPhase
	plan             job
	steps            []teamStep
	sending, problem string
}

func newTeam(goal string) *teamRun {
	id := "ln-" + strings.ToLower(rand.Text()[:13])
	prompt := tr("只读规划，不改文件、不执行任务。按原需求语言输出 JSON。", "Plan only. Do not edit files or execute tasks. Use the request language for task descriptions.") +
		` Return ONLY {"tasks":[{"role":"build","prompt":"...","after":[]},{"role":"test","prompt":"...","after":[1]}]}. Use 1-6 self-contained tasks. Roles: build, ui, test. after contains earlier 1-based indices. Parallel tasks MUST own disjoint files. Serialize overlaps and tests that need earlier changes. No review tasks (handled separately), no merge, no push. Request:
` + goal
	return &teamRun{goal: goal, plan: job{id: id, agent: teamAgent("build"), prompt: prompt}}
}
func (t *teamRun) templateName() string {
	return []string{tr("开发", "Develop"), tr("修复", "Fix"), tr("发版检查", "Release audit")}[t.template]
}
func (t *teamRun) planPrompt() string {
	return t.plan.prompt + []string{"", "\nPlan a bug fix with reproduction and regression checks.", "\nRead-only release audit only. Split checks by risk. No modifications, releases or uploads."}[t.template]
}
func (t *teamRun) stop(reason string) { t.phase = halted; t.problem = reason }
func (t *teamRun) acceptPlan(body string) {
	tasks, err := parsePlan(body)
	if err != nil {
		t.stop(tr("计划校验失败 · ", "Invalid plan · ") + one(err.Error()))
		return
	}
	for i, p := range tasks {
		id := fmt.Sprintf("%s-%d", t.plan.id, i+1)
		agent := teamAgent(p.Role)
		instruction := tr("仅在本任务工作树内完成上面范围，遵守原需求的限制。若有修改，验证后仅提交本次修改。禁止合并、推送或派发其他任务。", "Stay in scope and honor request constraints. Verify and commit only your changes if any. No merge, push or delegation.")
		if t.template == 2 {
			instruction = tr("仅做只读发版检查。禁止修改、提交、合并、推送或发布。", "Read-only release audit. Do not edit, commit, merge, push or publish.")
		}
		prompt := p.Prompt + "\n\n" + tr("原始需求（仅作上下文）", "Original request (context only)") + "\n" + t.goal + "\n\n" + instruction
		t.steps = append(t.steps, teamStep{proposal: p, work: job{id: id, agent: agent, prompt: prompt}, review: job{id: id + "-check", agent: reviewer(agent)}})
	}
	t.phase = preview
}

// A disappearing queue item, an exited CLI or a pending review is not evidence
// of completion. Require the scheduler's terminal event for this exact order.
func (t *teamRun) observe(s Snapshot, j *job) {
	if !j.sent || j.done {
		return
	}
	for _, o := range s.Orders {
		if o.ID == j.id && (o.Status == "failed" || o.Status == "cancelled") {
			t.stop(j.id + tr(" 执行失败", " failed"))
			return
		}
	}
	e, ok := s.History.events.terminal[j.id]
	if !ok {
		return
	}
	if e.failed {
		t.stop(j.id + tr(" 已失败或拒绝", " failed or rejected"))
		return
	}
	if j == &t.plan {
		r, ok := s.History.Index[e.session]
		if !ok && slices.ContainsFunc(s.Active, func(a Session) bool { return a.ID == e.session }) {
			return
		}
		if !ok || r.Body == "" {
			t.stop(tr("未找到规划报告，请检查历史", "Planner report unavailable. Check history."))
			return
		}
		t.acceptPlan(r.Body)
	}
	j.done = true
}

func (t *teamRun) next(s Snapshot) *job {
	if t.sending != "" || (t.phase != planning && t.phase != executing) {
		return nil
	}
	if s.Mode != "supervised" {
		t.stop(tr("需要监督模式", "Supervised mode required"))
		return nil
	}
	if s.LoopState != "idle" && s.LoopState != "running" {
		return nil
	}
	if t.phase == planning {
		if !t.plan.sent {
			return &t.plan
		}
		for _, r := range s.PendingReviews {
			if r.OrderID == t.plan.id {
				t.stop(tr("规划产生了修改，请人工检查", "Planner produced changes. Inspect manually."))
				return nil
			}
		}
		t.observe(s, &t.plan)
		return nil
	}
	pending := map[string]loop.PendingReviewItem{}
	for _, p := range s.PendingReviews {
		pending[p.OrderID] = p
	}
	var candidate *job
	complete := true
	for i := range t.steps {
		x := &t.steps[i]
		p, waiting := pending[x.work.id]
		if _, ok := pending[x.review.id]; ok {
			t.stop(tr("审查产生了修改，请人工检查", "Reviewer produced changes. Inspect manually."))
			return nil
		}
		if waiting {
			x.wasPending = true
		}
		if !waiting {
			if t.tryFallback(s, x) {
				complete = false
				continue
			}
			t.observe(s, &x.work)
		}
		t.observe(s, &x.review)
		if t.phase == halted {
			return nil
		}
		if x.work.done && (!x.review.sent || x.review.done) {
			continue
		}
		complete = false
		if waiting && x.work.sent {
			for _, tree := range s.Trees {
				if tree.Name != p.WorktreeName || tree.Head == "" || (p.WorktreePath != "" && tree.Path != p.WorktreePath) {
					continue
				}
				if x.head != "" && x.head != tree.Head {
					t.stop(tr("待审提交已变化，请重新审核", "Review commit changed. Inspect again."))
					return nil
				}
				if !x.review.sent {
					x.head = tree.Head
					x.review.prompt = fmt.Sprintf(tr("只读审查提交 %s，使用 git diff HEAD...%s，报告风险、测试缺口。禁止修改文件、提交、合并或推送。", "Read-only review of %s. Inspect git diff HEAD...%s and report risks and missing tests. Do not edit, commit, merge or push."), tree.Head, tree.Head)
					candidate = &x.review
				}
			}
		}
	}
	if complete {
		t.phase = finished
		return nil
	}
	if candidate != nil {
		return candidate
	}
	busy := map[string]int{}
	for _, a := range s.Active {
		busy[a.Provider]++
	}
	for i := range t.steps {
		x := &t.steps[i]
		if x.work.sent {
			continue
		}
		ready := true
		for _, dep := range x.After {
			d := t.steps[dep-1]
			if !d.work.done || (d.review.sent && !d.review.done) {
				ready = false
				break
			}
		}
		if ready && (candidate == nil || busy[x.work.agent] < busy[candidate.agent]) {
			candidate = &x.work
		}
	}
	return candidate
}

// Fallback is limited to explicitly opted-in, unchanged failed work. Never
// retry planning, reviews, rejected work or ambiguous acknowledgements.
func (t *teamRun) tryFallback(s Snapshot, x *teamStep) bool {
	j := &x.work
	if !RetryOnce || Fallback == "" || !j.sent || j.done || j.agent == Fallback || x.wasPending || x.review.sent || slices.Contains(s.ActiveOrderIDs, j.id) {
		return false
	}
	for _, o := range s.Orders {
		if o.ID != j.id || o.Status != "failed" || len(o.Stages) != 1 {
			continue
		}
		a := o.Stages[0]
		if a.Status != "failed" || a.TaskKey != "execute" || a.Provider != j.agent || a.Prompt != j.prompt || a.Model != "default" || a.Skill != "" {
			return false
		}
		if ev := s.History.events.terminal[j.id]; !ev.failed || ev.rejected {
			return false
		}
		j.id += "-retry"
		j.agent = Fallback
		j.sent = false
		x.review.id = j.id + "-check"
		x.review.agent = reviewer(Fallback)
		return true
	}
	return false
}

type teamAck struct {
	id  string
	err error
}

func (w *Workspace) dispatchTeam() tea.Cmd {
	t := w.team
	if t == nil || w.err != nil {
		return nil
	}
	j := t.next(w.snapshot)
	if j == nil {
		return nil
	}
	j.sent = true
	t.sending = j.id
	c := loop.ControlCommand{Action: "enqueue", TaskKey: "execute", Provider: j.agent, Model: "default", Prompt: j.prompt, OrderID: j.id}
	if j == &t.plan {
		c.Prompt = t.planPrompt()
	}
	send := sendControlCmd(w.runtimeDir, w.now, w.client, c)
	return func() tea.Msg {
		r := send().(controlResultMsg)
		return teamAck{c.OrderID, r.err}
	}
}
