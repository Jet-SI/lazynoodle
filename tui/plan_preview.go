package tui

import (
	"fmt"
	"slices"
	"strings"
)

// Waves show earliest availability, not barriers between unrelated branches.
func (t *teamRun) planWaves() [][]int {
	var waves [][]int
	depth := make([]int, len(t.Steps))
	for i, step := range t.Steps {
		for _, dep := range step.After {
			depth[i] = max(depth[i], depth[dep-1]+1)
		}
		if depth[i] == len(waves) {
			waves = append(waves, nil)
		}
		waves[depth[i]] = append(waves[depth[i]], i+1)
	}
	return waves
}

func (t *teamRun) previewDependencies(n int, add func(string)) {
	x := &t.Steps[n-1]
	var manual []int
	seen := make(map[int]bool)
	for _, dep := range x.After {
		if seen[dep] {
			continue
		}
		seen[dep] = true
		// Explicit and transitive dependencies may also overlap. Only explain
		// direct edges that the scheduler actually added.
		if !slices.Contains(x.Serialized, dep) {
			manual = append(manual, dep)
			continue
		}
		reason := t.writeReason(n, dep)
		if reason == "" {
			manual = append(manual, dep)
			continue
		}
		add(warnStyle.Render(fmt.Sprintf("    #%d ← #%d · %s · %s", n, dep, tr("自动串行", "Auto-serial"), reason)))
	}
	if len(manual) > 0 {
		add(fmt.Sprintf("    ← %v", manual))
	}
}

func (t *teamRun) previewLines(add func(string)) {
	add(blue.Render(tr("最终分工 · 执行 → 复核", "Assignments · Worker → Reviewer")))
	for i, wave := range t.planWaves() {
		mode := tr("串行", "Serial")
		if len(wave) > 1 {
			mode = tr("可并行", "Parallel")
		}
		add(blue.Render(fmt.Sprintf(tr("第 %d 波 · %s", "Wave %d · %s"), i+1, mode)))
		for _, n := range wave {
			x := t.Steps[n-1]
			add(fmt.Sprintf("  #%d %s → %s", n, x.Work.Agent, x.Review.Agent))
			t.previewDependencies(n, add)
			add(tr("    执行模型 ", "    Worker model ") + x.model())
		}
	}
	add(tr("各节点依赖满足即可执行。复核使用默认模型。", "Each step starts when ready. Reviews use the default model."))
}

func (t *teamRun) writeReason(n, dep int) string {
	x := t.Steps[n-1]
	prior := t.Steps[dep-1].Files
	pair, ok := firstWriteConflict(x.Files, prior)
	if !ok {
		return ""
	}
	var reason string
	switch {
	case x.Files == nil && prior == nil:
		reason = tr("双方写入范围未知", "Both write scopes unknown")
	case x.Files == nil:
		reason = fmt.Sprintf(tr("#%d 写入范围未知", "#%d write scope unknown"), n)
	case prior == nil:
		reason = fmt.Sprintf(tr("#%d 写入范围未知", "#%d write scope unknown"), dep)
	case strings.ToLower(pair.current) == strings.ToLower(pair.prior):
		reason = tr("同一路径 ", "Same path ") + pair.current
		if pair.current != pair.prior {
			reason += " / " + pair.prior
		}
	default:
		reason = tr("父目录冲突 ", "Parent directory conflict ") + pair.current + " ↔ " + pair.prior
	}
	return reason
}
