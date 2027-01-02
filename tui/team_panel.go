package tui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func (t *teamRun) label() string {
	return []string{tr("确认规划", "Confirm plan request"), tr("规划中", "Planning"), tr("检查分工", "Check assignments"), tr("执行中", "Running"), tr("已结束", "Finished"), tr("已停止", "Stopped")}[t.Phase]
}
func (w *Workspace) teamKey(k tea.KeyPressMsg) tea.Cmd {
	t := w.team
	if w.editing() {
		if !w.editor.rosterKey(k.String()) {
			w.editAssignment(k.String(), k.Text)
		}
		return nil
	}
	w.editor = nil
	from := t.Phase
	switch k.String() {
	case "a":
		if t.Phase == preview {
			if t.Factory != nil {
				t.Factory = nil
			} else {
				t.Factory = w.factoryDraft()
			}
			w.teamScroll = 0
		}
	case "c", "l", "y", "m":
		if t.Phase == preview && t.Factory != nil {
			f := t.Factory
			if k.String() == "m" {
				f.Minutes = map[int]int{120: 240, 240: 30, 30: 60, 60: 120}[f.Minutes]
			} else {
				p := map[string]string{"c": "codex", "l": "claude", "y": "agy"}[k.String()]
				if n := f.Limits[p]; n > 0 {
					f.Limits[p] = n%6 + 1
				}
			}
			w.teamScroll = 0
		}
	case "v":
		if t.Phase == executing {
			w.openChecks()
		}
	case "s":
		w.singleDraft()
	case "r":
		if t.Phase == halted && !t.confirmRetry && w.canRecover() {
			t.confirmRetry = true
			if t.Factory != nil {
				t.retryChoice = t.handoffHead(w.snapshot)
			}
			w.teamScroll = 0
		}
	case "e":
		if t.Factory != nil {
			return nil
		}
		w.startEditing()
		if w.editing() {
			w.editor.notice = tr("预设 ABC 存 abc 取", "Slots ABC save abc load")
		}
	case "f4":
		if t.Phase == proposed || t.Phase == preview {
			t.cycleBudget()
			w.teamScroll = 0
		}
	case "f7":
		if t.Phase == halted && t.confirmRetry && t.Factory == nil {
			if t.retryChoice != "" {
				t.retryChoice = ""
			} else {
				t.retryChoice = w.retrySuggestion()
			}
			w.teamScroll = 0
		}
		if t.Phase == preview {
			if t.Factory != nil {
				return nil
			}
			w.acceptAdvice()
		}
		if t.Phase == proposed {
			if t.undoPlanner != "" {
				t.Plan.Agent, t.undoPlanner = t.undoPlanner, ""
			} else if alt := w.workerAdvice(w.assignmentData(), t.Plan.Agent, "plan", "", false).alternative; alt != "" {
				t.undoPlanner = t.Plan.Agent
				t.Plan.Agent = alt
			}
		}
	case "f3":
		if t.Phase == proposed && t.Template != 2 {
			t.Rework = !t.Rework
		}
	case "f2":
		if t.Phase == proposed {
			t.cycleWorkflow()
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
		if t.confirmRetry {
			t.confirmRetry, t.retryChoice = false, ""
			return nil
		}
		w.teamOpen = false
		if t.Failure != nil {
			return nil
		}
		if t.Phase == proposed || t.Phase >= finished {
			w.dismissed = t.Plan.ID
			w.team = nil
		}
	case "X":
		if t.Phase < finished && from != proposed {
			t.stop(tr("不再派发。已提交任务继续运行。", "No further dispatch. Submitted jobs keep running."))
			if w.client != nil {
				w.persistTeam(from)
			}
		}
	case "enter":
		if w.err != nil || w.snapshot.Mode != "supervised" || (w.snapshot.LoopState != "running" && w.snapshot.LoopState != "idle") {
			t.confirmRetry, t.retryChoice = false, ""
			return nil
		}
		switch t.Phase {
		case halted:
			if !w.confirmRecovery() {
				return nil
			}
		case proposed:
			t.undoPlanner = ""
			t.Phase = planning
			w.taskEditor.Close()
		case preview:
			if t.budgetReached(w.snapshot.History) {
				w.teamScroll = 0
				return nil
			}
			if t.Factory != nil {
				t.Started = time.Now().UTC()
				if !t.validFactory() {
					return nil
				}
			}
			t.undoRoster = nil
			t.Phase = executing
		default:
			return nil
		}
		w.teamScroll = 0
		if w.client != nil {
			w.persistTeam(from)
			return nil
		}
		return w.dispatchTeam()
	}
	return nil
}

// Use session metadata only. Project totals can include unrelated work.
func (t *teamRun) usage(history archive) []string {
	totals := map[string]*providerUsage{}
	var names []string
	for _, r := range history.Records {
		if r.Order != t.Plan.ID && !strings.HasPrefix(r.Order, t.Plan.ID+"-") {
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
	var advice []stepRecommendation
	t := w.team
	width := max(8, min(96, w.width-2))
	var lines []string
	add := func(text string) { lines = append(lines, strings.Split(ansi.Hardwrap(text, width-4, true), "\n")...) }
	if t.Phase == halted && t.Failure != nil {
		x := t.failedStep()
		if x != nil {
			reason := sessionFailure(w.snapshot, t.Failure.Session)
			add(fmt.Sprintf("#%d %s · %s · %s", t.Failure.Step, x.Work.Agent, x.model(), reason))
			if !t.confirmRetry {
				add(failureAdvice(reason))
			}
		}
		switch {
		case t.Factory != nil && w.canRecover():
			r := t.Factory.Routes[t.Failure.Step-1]
			add(blue.Render(fmt.Sprintf(tr("接续 → %s/%s · 审核 %s", "Continue → %s/%s · reviewer %s"), r.Alternate, r.NextModel, r.NextReviewer)))
			if t.confirmRetry {
				add(tr("Enter 发送原任务和只读参考提交 · Esc 取消", "Enter sends prompt and read-only commit reference · Esc cancels"))
				add(t.retryChoice)
			} else {
				add(tr("r 预览接续 · 保留原工作树", "r Preview handoff · original tree retained"))
			}
		case !w.canRecover():
			add(warnStyle.Render(tr("无法安全重试，请核对调度器、失败记录和费用。", "Retry blocked. Check scheduler, failure and budget.")))
		case t.confirmRetry:
			if t.retryChoice != "" {
				if w.retrySuggestion() != t.retryChoice {
					add(warnStyle.Render(tr("改派已失效 · F7 撤销", "Switch unavailable · F7 Undo")))
				} else {
					add(blue.Render("→ " + t.retryChoice + " · default · " + tr("F7 撤销", "F7 Undo")))
				}
				add(tr("原任务及上游交接将发送给新执行者。", "The new provider receives the prompt and upstream handoff."))
			} else if alt := w.retrySuggestion(); alt != "" {
				add(blue.Render(tr("F7 建议改派 → ", "F7 Suggested switch → ") + alt))
			}
			add(warnStyle.Render(tr("Enter 确认 · Esc 取消", "Enter Confirm · Esc Cancel")))
			add(tr("重试后继续依赖任务，可能重复操作或计费。", "Resumes dependencies. Actions and charges may repeat."))
		default:
			add(tr("r 查看重试 · 保留已完成结果", "r Review retry · Keep completed work"))
		}
		add(t.Failure.Order)
		add(w.snapshot.recoveryPreview(t.Failure.Order, t.Failure.Session))
		if t.confirmRetry && x != nil {
			peer := x.Review.Agent
			if t.Factory != nil {
				peer = t.Factory.Routes[t.Failure.Step-1].NextReviewer
			}
			add(blue.Render(tr("原任务及交接 · ", "Prompt and handoff · ") + peer + tr(" 审核", " reviews")))
			add(plain(x.Work.Prompt))
		}
	}
	if (t.Phase == executing || t.Phase == planning || t.Phase == preview) && w.snapshot.MaxConcurrency > 0 {
		add(blue.Render(t.capacity(w.snapshot).label()))
	}
	if t.Factory != nil {
		t.factoryLines(add)
	} else if t.Phase == preview {
		if w.factoryDraft() != nil {
			add(blue.Render(tr("a 启用 Agent Factory · 预览自动重排与并发", "a Agent Factory · preview replanning and limits")))
		} else {
			add(muted.Render(tr("Factory 需标准计划、明确路径及可用的独立审核组合", "Factory needs built-in plan, declared scopes and supported review pair")))
		}
	}
	if w.singleSuggested() {
		add(blue.Render(tr("范围集中 · s 转单任务草稿，跳过规划与交叉审核", "Focused edit · s opens a single draft without planning or peer review")))
	}
	if hint := w.interventionHint(); hint != "" {
		add(blue.Render(hint))
	}
	if t.Phase == preview {
		if t.Factory == nil && t.undoRoster != nil {
			add(blue.Render(tr("F7 撤销分配 · 恢复原模型", "F7 Undo assignments and restore models")))
		} else if t.Factory == nil {
			advice = w.planAdvice()
		}
		t.previewLines(add)
		add(blue.Render(tr("历史中位数 · 同执行者与任务类型，近 20 次完成记录。括号内为上报数/样本数。少于 3 条不估算。", "Medians · same provider and role, latest 20 completions. Reported/sample count. Minimum 3 per metric.")))
	}
	add(blue.Render(t.templateName() + " · " + t.Plan.Agent + " · " + t.Plan.ID))
	if t.Phase == proposed {
		add(muted.Render(tr("规划预估 · 近 20 次中位数 · ", "Planning estimate · median of last 20 · ") + w.snapshot.estimate(t.Plan.Agent, "plan", "default").label()))
		if t.undoPlanner != "" {
			add(blue.Render(tr("F7 撤销 → ", "F7 Undo → ") + t.undoPlanner))
		} else if a := w.workerAdvice(w.assignmentData(), t.Plan.Agent, "plan", "", false); a.reason != "" {
			add(warnStyle.Render(a.label()))
		}
	}
	if t.BudgetUSD > 0 || t.Phase == proposed || t.Phase == preview {
		add(t.budgetLine(w.snapshot.History))
		if t.Phase == preview && t.budgetReached(w.snapshot.History) {
			add(warnStyle.Render(tr("已达阈值，Enter 不会派发。F4 调整或 X 放弃。", "Threshold reached. Enter disabled. F4 Adjust or X Discard.")))
		}
		if t.BudgetUSD > 0 {
			add(tr("仅按归档费用停止新派单，未报和在途费用可能超额。", "Stops new dispatch on archived costs. Missing or in-flight costs may exceed limit."))
		}
	}
	if t.Problem != "" {
		add(t.Problem)
	}
	if t.Strict {
		if t.Rework {
			add(warnStyle.Render(tr("自动返工开启 · 最多两轮 · 保留旧稿", "Auto revision on · two rounds max · keeps old orders")))
		} else if t.Phase == proposed && t.Template != 2 {
			add(tr("F3 启用自动返工 · 默认关闭", "F3 Enable auto revisions · off by default"))
		}
	}
	if t.Template == builtinCount {
		add(plain(t.Custom.Guide))
	}
	add(plain(t.Goal))
	fallback := t.Backup
	if t.Phase == proposed && RetryOnce {
		fallback = Fallback
	}
	if t.Factory == nil && fallback != "" {
		add(tr("失败接管 · ", "Fallback · ") + fallback)
	}
	if t.Phase == executing {
		if w.checks.busy != "" {
			add(blue.Render(tr("验收中 · ", "Checking · ") + one(w.checks.busy)))
		} else if w.watch != nil {
			add(blue.Render(tr("自动验收已开启 · v → Shift+A 关闭", "Auto checks on · v → Shift+A to disable")))
		} else if len(w.checkTargets().orders) > 0 {
			add(tr("v → Shift+A 配置本轮自动验收", "v → Shift+A for Team auto checks"))
		}
	}
	if t.Phase == preview || t.Phase == executing {
		add(tr("每个执行者都会收到原始需求及自己的分工。", "Each worker receives the original request and its assignment."))
	}
	add("")
	if t.Phase == proposed {
		add(tr("先发送需求给规划者。检查计划后再次按 Enter 才会派发任务。", "Send the request to the planner first. Inspect its plan and press Enter again to dispatch."))
		add(tr("规划和审核使用默认模型，预览时可修改执行模型。", "Planning and review use defaults. Edit worker models in preview."))
	} else if t.Phase == planning {
		add(tr("等待规划结果。Esc 回到看板，F5 查看进度。", "Waiting for plan. Esc returns to the board. F5 shows progress."))
	}
	for i, x := range t.Steps {
		dep := tr("可并行", "Independent")
		if len(x.After) > 0 {
			dep = fmt.Sprintf(tr("依赖 %v", "After %v"), x.After)
		}
		state := tr("等待", "Waiting")
		if t.Failure != nil && t.Failure.Order == x.Work.ID {
			state = tr("失败", "Failed")
		} else if x.Work.Done {
			state = tr("完成", "Done")
		} else if x.Head != "" {
			state = tr("待人工合并", "Manual merge")
		} else if x.Work.Sent {
			state = tr("已派发", "Sent")
		}
		add(blue.Render(fmt.Sprintf("%d · %s / %s · %s · %s", i+1, x.Role, x.Work.Agent, dep, state)))
		add(tr("执行模型 · ", "Worker model · ") + x.model())
		if t.Phase == preview {
			add(muted.Render(tr("执行预估 · ", "Work estimate · ") + w.snapshot.estimate(x.Work.Agent, x.Role, x.model()).label()))
			if x.Files == nil || len(x.Files) > 0 {
				add(muted.Render(tr("如需审核 · ", "If reviewed · ") + x.Review.Agent + " · " + w.snapshot.estimate(x.Review.Agent, "review", "default").label()))
			}
		}
		if i < len(advice) {
			a, b := advice[i].worker, advice[i].review
			if a.reason != "" {
				add(warnStyle.Render(tr("执行 · ", "Work · ") + a.label()))
			}
			if b.reason != "" {
				add(warnStyle.Render(tr("审核 · ", "Review · ") + b.label()))
			}
		}
		add(x.Prompt)
		if t.Strict {
			if t.Phase != preview && len(x.Serialized) > 0 {
				add(warnStyle.Render(fmt.Sprintf(tr("范围重叠或未知，排在 %v 后", "Overlap or unknown scope. After %v"), x.Serialized)))
			}
			if len(x.Files) > 0 {
				add(tr("修改 · ", "Writes · ") + strings.Join(x.Files, ", "))
			} else if x.Files != nil {
				add(tr("只读", "Read-only"))
			}
			for _, old := range x.Rounds {
				add(tr("保留旧稿 · ", "Retained · ") + old.Work.ID + " · " + old.Verdict.Summary)
			}
		}
		review := tr("有待审提交时交叉审核", "Peer review on pending commit")
		if x.Work.Done && !x.Review.Sent {
			review = tr("未触发交叉审核", "No peer review triggered")
		}
		if x.WasPending && x.Head == "" && !x.Work.Done {
			review = tr("未定位本地提交，请手动核对", "Local commit unavailable. Inspect manually.")
		}
		if x.Review.Sent {
			review = tr("审查已派发", "Review sent")
		}
		if x.Review.Done {
			review = tr("审查结束，请阅读报告", "Review finished. Read report")
		}
		if x.Verdict.Result != "" {
			review = x.Verdict.label() + " · " + x.Verdict.Summary
		}
		add(muted.Render(" ↳ " + x.Review.Agent + " · " + review))
		add("")
	}

	for _, line := range t.usage(w.snapshot.History) {
		add(muted.Render(line))
	}
	if t.Phase < finished {
		add(tr("仅监督模式。提交由你合并。退出看板后仍会后台派发，X 停止。", "Supervised only. Merge manually. Dispatch continues in background. X stops it."))
	}
	return lines
}
func (w Workspace) teamMaxScroll() int {
	return max(0, len(w.teamLines())-max(1, w.height-5))
}
func (w Workspace) teamScreen() string {
	if w.editing() {
		return w.assignmentScreen()
	}
	t := w.team
	width := min(96, w.width-2)
	lines := w.teamLines()
	h := min(w.height-5, max(5, len(lines)))
	start := min(w.teamScroll, max(0, len(lines)-h))
	end := min(len(lines), start+h)
	top := " F5 " + tr("团队 · ", "Team · ") + t.label() + " "
	footer := tr("j/k 滚动  Esc 返回  X 停止后续派发", "j/k Scroll  Esc Back  X Stop dispatch")
	if t.Phase == proposed {
		footer = tr("Enter 请求规划  F4 费用  F2 模板  Esc 返回", "Enter Request plan  F4 Budget  F2 Template  Esc Back")
	}
	if t.Phase == preview {
		footer = tr("e 编辑  Enter 确认  F7 采用全部建议  F4 费用  j/k 滚动  X 放弃  Esc 返回", "e Edit  Enter Dispatch  F7 Apply all  F4 Budget  j/k Scroll  X Discard  Esc Back")
	}
	if t.Factory != nil && t.Phase == preview {
		footer = tr("a 关闭工厂  Enter 确认  F4 费用  j/k 滚动  Esc 返回", "a Disable Factory  Enter Dispatch  F4 Budget  j/k Scroll  Esc Back")
	}
	if t.Factory == nil && t.Phase == preview && t.undoRoster != nil {
		footer = tr("F7 撤销分配  e 编辑  Enter 确认  F4 费用  j/k 滚动  Esc 返回", "F7 Undo  e Edit  Enter Dispatch  F4 Budget  j/k Scroll  Esc Back")
	}
	if t.Phase >= finished {
		footer = tr("Esc 关闭  j/k 滚动", "Esc Close  j/k Scroll")
	}
	if t.Phase == halted && t.confirmRetry {
		footer = tr("Enter 确认重试  Esc 取消", "Enter Confirm retry  Esc Cancel")
	}
	if t.Phase < finished && (w.err != nil || w.snapshot.Mode != "supervised" || (w.snapshot.LoopState != "running" && w.snapshot.LoopState != "idle")) {
		footer = tr("需连接运行中的监督模式调度器  Esc 返回", "Requires live supervised scheduler  Esc Back")
	}
	if w.compactTerminal() {
		footer = w.teamTouchFooter()
		top = " " + t.label() + " "
		switch {
		case t.Phase < finished && (w.err != nil || w.snapshot.Mode != "supervised" || (w.snapshot.LoopState != "running" && w.snapshot.LoopState != "idle")):
			top = tr(" 需运行中的监督模式 ", " Live supervised mode required ")
		case t.Phase == halted && t.confirmRetry:
			top = tr(" Enter 确认重试 ", " Enter Retry ")
		case t.Phase == proposed:
			top = tr(" Enter 请求规划 ", " Enter Request plan ")
		case t.Phase == preview && t.budgetReached(w.snapshot.History):
			top = tr(" 达到费用阈值 ", " Budget reached ")
		case t.Phase == preview:
			top = tr(" 分工 · Enter 确认派发 ", " Enter Dispatch team ")
		case t.Phase < finished:
			top += tr("· X 停止后续派发", "· X Stop dispatch")
		}
	}
	if hint := w.interventionHint(); hint != "" && !w.compactTerminal() {
		top += "· " + hint + " "
	}
	w.teamOpen = false
	return w.overlay(panelFrame(top, fmt.Sprintf("%d/%d", end, len(lines)), lines[start:end], width, h+2, true), width, footer)
}
