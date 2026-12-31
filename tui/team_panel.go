package tui

import (
	"fmt"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func (t *teamRun) label() string {
	return []string{tr("确认规划", "Confirm plan request"), tr("规划中", "Planning"), tr("检查分工", "Check assignments"), tr("执行中", "Running"), tr("已结束", "Finished"), tr("已停止", "Stopped")}[t.phase]
}
func (w *Workspace) teamKey(k tea.KeyPressMsg) tea.Cmd {
	t := w.team
	switch k.String() {
	case "f2":
		if t.phase == proposed {
			t.template = (t.template + 1) % 3
		}
	case "j", "down":
		w.teamScroll = min(w.teamScroll+1, w.teamMaxScroll())
	case "k", "up":
		w.teamScroll = max(0, w.teamScroll-1)
	case "g":
		w.teamScroll = 0
	case "G":
		w.teamScroll = w.teamMaxScroll()
	case "esc", "f5", "q":
		w.teamOpen = false
		if t.phase == proposed || t.phase >= finished {
			w.team = nil
		}
	case "X":
		if t.phase < finished {
			t.stop(tr("不再派发。已提交任务继续运行。", "No further dispatch. Submitted jobs keep running."))
		}
	case "enter":
		if w.err != nil || w.snapshot.Mode != "supervised" || (w.snapshot.LoopState != "running" && w.snapshot.LoopState != "idle") {
			return nil
		}
		switch t.phase {
		case proposed:
			t.phase = planning
			w.taskEditor.Close()
		case preview:
			t.phase = executing
		default:
			return nil
		}
		w.teamScroll = 0
		return w.dispatchTeam()
	}
	return nil
}

// Use session metadata only. Project totals can include unrelated work.
func (t *teamRun) usage(history archive) []string {
	totals := map[string]*providerUsage{}
	var names []string
	for _, r := range history.Records {
		if r.Order != t.plan.id && !strings.HasPrefix(r.Order, t.plan.id+"-") {
			continue
		}
		name := normalizeProvider(r.Agent)
		if totals[name] == nil {
			totals[name] = &providerUsage{}
			names = append(names, name)
		}
		p := totals[name]
		p.sessions++
		p.durationSeconds += r.Seconds
		if isValidPositiveFloat(r.ReportedUSD) {
			p.costUSD += r.ReportedUSD
			p.reportedCost++
		}
	}
	sort.Strings(names)
	var lines []string
	for _, n := range names {
		p := totals[n]
		cost := tr("费用未上报", "Cost unavailable")
		if p.reportedCost > 0 {
			cost = fmt.Sprintf("$%.4f (%d/%d)", p.costUSD, p.reportedCost, p.sessions)
		}
		lines = append(lines, fmt.Sprintf("%s · %ds · %s", n, p.durationSeconds, cost))
	}
	return lines
}

func (w Workspace) teamLines() []string {
	t := w.team
	width := max(8, min(96, w.width-2))
	var lines []string
	add := func(text string) { lines = append(lines, strings.Split(ansi.Hardwrap(text, width-4, true), "\n")...) }
	add(blue.Render(t.templateName() + " · " + t.plan.agent + " · " + t.plan.id))
	if t.problem != "" {
		add(t.problem)
	}
	add(plain(t.goal))
	if RetryOnce && Fallback != "" {
		add(tr("失败接管 · ", "Fallback · ") + Fallback)
	}
	if t.phase == preview || t.phase == executing {
		add(tr("每个执行者都会收到原始需求及自己的分工。", "Each worker receives the original request and its assignment."))
	}
	add("")
	if t.phase == proposed {
		add(tr("先发送需求给规划者。检查计划后再次按 Enter 才会派发任务。", "Send the request to the planner first. Inspect its plan and press Enter again to dispatch."))
		add(tr("仅使用任务描述与团队路由，模型使用各自默认值。", "Uses the description and team routes with provider defaults."))
	} else if t.phase == planning {
		add(tr("等待规划结果。Esc 回到看板，F5 查看进度。", "Waiting for plan. Esc returns to the board. F5 shows progress."))
	}
	for i, x := range t.steps {
		dep := tr("可并行", "Independent")
		if len(x.After) > 0 {
			dep = fmt.Sprintf(tr("依赖 %v", "After %v"), x.After)
		}
		state := tr("等待", "Waiting")
		if x.work.done {
			state = tr("完成", "Done")
		} else if x.head != "" {
			state = tr("待人工合并", "Manual merge")
		} else if x.work.sent {
			state = tr("已派发", "Sent")
		}
		add(blue.Render(fmt.Sprintf("%d · %s / %s · %s · %s", i+1, x.Role, x.work.agent, dep, state)))
		add(x.Prompt)
		review := tr("有待审提交时交叉审核", "Peer review on pending commit")
		if x.work.done && !x.review.sent {
			review = tr("未触发交叉审核", "No peer review triggered")
		}
		if x.wasPending && x.head == "" && !x.work.done {
			review = tr("未定位本地提交，请手动核对", "Local commit unavailable. Inspect manually.")
		}
		if x.review.sent {
			review = tr("审查已派发", "Review sent")
		}
		if x.review.done {
			review = tr("审查结束，请阅读报告", "Review finished. Read report")
		}
		add(muted.Render(" ↳ " + x.review.agent + " · " + review))
		add("")
	}

	for _, line := range t.usage(w.snapshot.History) {
		add(muted.Render(line))
	}
	if t.phase < finished {
		add(tr("仅监督模式。提交由你合并。退出或切换项目会停止后续派发。", "Supervised only. Merge manually. Quitting or switching projects ends further dispatch."))
	}
	return lines
}
func (w Workspace) teamMaxScroll() int {
	return max(0, len(w.teamLines())-max(1, w.height-5))
}
func (w Workspace) teamScreen() string {
	t := w.team
	width := min(96, w.width-2)
	lines := w.teamLines()
	h := min(w.height-5, max(5, len(lines)))
	start := min(w.teamScroll, max(0, len(lines)-h))
	end := min(len(lines), start+h)
	top := " F5 " + tr("团队 · ", "Team · ") + t.label() + " "
	footer := tr("j/k 滚动  Esc 返回  X 停止后续派发", "j/k Scroll  Esc Back  X Stop dispatch")
	if t.phase == proposed {
		footer = tr("Enter 请求规划  F2 模板  Esc 返回", "Enter Request plan  F2 Template  Esc Back")
	}
	if t.phase == preview {
		footer = tr("Enter 确认分工  j/k 滚动  X 放弃  Esc 返回", "Enter Dispatch  j/k Scroll  X Discard  Esc Back")
	}
	if t.phase >= finished {
		footer = tr("Esc 关闭  j/k 滚动", "Esc Close  j/k Scroll")
	}
	if t.phase < finished && (w.err != nil || w.snapshot.Mode != "supervised" || (w.snapshot.LoopState != "running" && w.snapshot.LoopState != "idle")) {
		footer = tr("需连接运行中的监督模式调度器  Esc 返回", "Requires live supervised scheduler  Esc Back")
	}
	w.teamOpen = false
	return w.overlay(panelFrame(top, fmt.Sprintf("%d/%d", end, len(lines)), lines[start:end], width, h+2, true), width, footer)
}
