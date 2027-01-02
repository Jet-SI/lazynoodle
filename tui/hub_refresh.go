package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

type importState struct {
	needs, accounts, usage          string
	needsTime, quotaTime, usageTime time.Time
	tasks, resources                importStatus
}

type importStatus struct {
	pending, failed, watching bool
	generation                uint64
}

type importTick struct {
	resources  bool
	generation uint64
}

func (h *ProjectHub) importStatus(resources bool) *importStatus {
	if resources {
		return &h.imports.resources
	}
	return &h.imports.tasks
}

func (tick importTick) next() tea.Cmd {
	return tea.Tick(15*time.Second, func(time.Time) tea.Msg { return tick })
}

func (h *ProjectHub) toggleWatch() tea.Cmd {
	resources := h.tab == 4
	if !resources && (h.tab != 2 || h.imports.needs == "") {
		return nil
	}
	s := h.importStatus(resources)
	s.generation++
	s.watching = !s.watching
	if !s.watching {
		return nil
	}
	return importTick{resources, s.generation}.next()
}

func (h *ProjectHub) watchTick(tick importTick) tea.Cmd {
	s := h.importStatus(tick.resources)
	if !s.watching || s.generation != tick.generation {
		return nil
	}
	return tea.Batch(tick.next(), h.refreshImport(tick.resources))
}

type importResult struct {
	resources bool
	fresh     *ProjectHub
	err       error
}

// Each command reads only captured paths. Never mutate the live model from a worker.
func (h *ProjectHub) refreshImport(resources bool) tea.Cmd {
	state := h.imports
	status := h.importStatus(resources)
	if status.pending {
		return nil
	}
	status.pending = true
	return func() tea.Msg {
		fresh := &ProjectHub{}
		var err error
		if resources {
			err = fresh.ImportResources(state.accounts, state.usage)
		} else {
			err = fresh.ImportNeeds(state.needs)
		}
		return importResult{resources, fresh, err}
	}
}

func (h *ProjectHub) finishImport(result importResult) tea.Cmd {
	status := h.importStatus(result.resources)
	if !status.pending {
		return nil
	}
	status.pending = false
	status.failed = result.err != nil
	if status.failed {
		if result.resources && h.resources != nil {
			h.quota.stop()
			for i := range h.resources.entries {
				h.resources.entries[i].history = nil
			}
		}
		return nil
	}
	fresh := result.fresh
	if !result.resources {
		h.external = fresh.external
		h.imports.needsTime = fresh.imports.needsTime
		if h.tab == 2 && h.cursor == (hubKey{}) {
			h.move(0)
		}
		return nil
	}
	// Both exports form one view. Keep the account selected at completion,
	// even if the user moved while reading or the export changed order.
	old, next := h.resources, fresh.resources
	next.observe(old, fresh.imports.quotaTime, time.Now())
	if old != nil && len(old.entries) > 0 {
		name := old.entries[old.pos].account.Name
		for i, e := range next.entries {
			if e.account.Name == name {
				next.pos = i
				next.scroll = old.scroll
				break
			}
		}
	}
	h.resources = next
	if next.scroll > 0 {
		h.clampResourceScroll()
	}
	h.imports.quotaTime, h.imports.usageTime = fresh.imports.quotaTime, fresh.imports.usageTime
	return h.startQuotaMotion(old, time.Now())
}

func (s importState) header(resources bool, width int) string {
	status, stamp := s.tasks, s.needsTime
	if resources {
		status, stamp = s.resources, s.quotaTime
		if stamp.IsZero() || !s.usageTime.IsZero() && s.usageTime.Before(stamp) {
			stamp = s.usageTime
		}
	}
	mode := tr("w 自动关", "w Auto off")
	if width < 40 {
		mode = tr("w 手动", "w Off")
	}
	if status.watching {
		mode = tr("w 自动15s", "w Auto 15s")
		if width < 40 {
			mode = "w 15s"
		}
	}
	if status.pending {
		return mode + "  " + tr("正在读取快照…", "Loading snapshot…")
	}
	if status.failed {
		return mode + "  " + warnStyle.Render(tr("刷新失败·旧数据", "Failed · kept data"))
	}
	if stamp.IsZero() {
		return mode
	}
	label := tr("OF 文件 ", "OF file ")
	if resources && s.accounts != "" && s.usage != "" {
		label = tr("OF 最早 ", "OF oldest ")
	}
	format := "01-02 15:04"
	if width >= 40 {
		format = "2006-01-02 15:04:05"
	}
	return mode + " " + label + stamp.Local().Format(format)
}
