package tui

import "fmt"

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
			if len(x.After) > 0 {
				add(fmt.Sprintf("    ← %v", x.After))
			}
			add(tr("    执行模型 ", "    Worker model ") + x.model())
		}
	}
	add(tr("各节点依赖满足即可执行。复核使用默认模型。", "Each step starts when ready. Reviews use the default model."))
}
