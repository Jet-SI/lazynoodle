package tui

import (
	"errors"
	"slices"
)

func (t *teamRun) togglePrerequisite(step, dep int) error {
	if t == nil || t.Phase != preview {
		return errors.New(tr("只能在预览时编辑依赖", "Dependencies can only be edited in preview"))
	}
	if step < 1 || step > len(t.Steps) || dep < 1 || dep >= step {
		return errors.New(tr("任务编号从 1 开始，只能依赖更早的任务", "Steps start at 1 and can only depend on earlier steps"))
	}
	required := tr("写入范围重叠或未知，不能移除串行依赖", "Overlapping or unknown write scopes require this dependency")
	if slices.Contains(t.Steps[step-1].Serialized, dep) {
		return errors.New(required)
	}

	// Rebuild from manual edges on a copy. A change in reachability can
	// invalidate generated edges on later steps, and serialization sorts in place.
	next := *t
	next.Steps = slices.Clone(t.Steps)
	for i := range next.Steps {
		x := &next.Steps[i]
		x.After = slices.DeleteFunc(slices.Clone(x.After), func(n int) bool {
			return slices.Contains(x.Serialized, n)
		})
		x.Serialized = nil
	}

	x := &next.Steps[step-1]
	idx := slices.Index(x.After, dep)
	if idx >= 0 {
		x.After = slices.Delete(x.After, idx, idx+1)
	} else {
		x.After = append(x.After, dep)
	}
	if next.Strict && next.Template != 2 {
		next.serializeWrites()
		if idx >= 0 && slices.Contains(x.Serialized, dep) {
			return errors.New(required)
		}
	}
	for i, s := range next.Steps {
		t.Steps[i].After = s.After
		t.Steps[i].Serialized = s.Serialized
	}
	return nil
}
