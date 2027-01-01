package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

type projectSummary struct {
	tasks                            []hubTask
	Root, State                      string
	Running, Orders, Reviews, Alerts int
	Starred, Recent                  bool
	Current, Offline, Loading        bool
}

func projectPickerLines(items []projectSummary, selected, width, height int) []string {
	if len(items) == 0 || height < 4 || width < 1 {
		return nil
	}
	selected = max(0, min(selected, len(items)-1))
	visible := height - 3
	start := max(0, min(selected-visible/2, len(items)-visible))
	name := max(6, width-41)
	head := fill(tr("  项目", "  Project"), name) + fill(tr("状态", "State"), 14) + fill(tr("运行", "Running"), 9) + fill(tr("工单", "Orders"), 9) + tr("待审", "Reviews")
	compact := width < 54
	if compact {
		name = max(6, width-16)
		head = fill(tr("  项目", "  Project"), name) + tr("状态", "State")
	}
	out := []string{blue.Render(fill(head, width))}
	for i := start; i < min(len(items), start+visible); i++ {
		item := items[i]
		prefix := "  "
		if item.Current {
			prefix = "● "
		}
		status := stateBadge(item.State)
		counts := fmt.Sprintf("%-9d%-9d%d", item.Running, item.Orders, item.Reviews)
		if item.Loading {
			status = muted.Render(tr("读取中", "Loading"))
			counts = ""
		}
		if item.Offline {
			status = warnStyle.Render(tr("离线", "Offline"))
			counts = ""
		}
		line := fill(prefix+one(filepath.Base(item.Root)), name) + fill(status, 14)
		if !compact {
			line += counts
		}
		line = fill(line, width)
		if i == selected {
			line = selectedRow.Render(ansi.Strip(line))
		}
		out = append(out, line)
	}
	item := items[selected]
	detail := one(item.Root)
	if compact && !item.Loading && !item.Offline {
		detail = fmt.Sprintf(tr("运行 %d 工单 %d 待审 %d", "Run %d Jobs %d Rev %d"), item.Running, item.Orders, item.Reviews) + " · " + detail
	}
	return append(out, muted.Render(strings.Repeat("─", width)), fill(detail, width))
}

func projectHubRow(item projectSummary, selected bool, width int) string {
	cursor, mark := " ", " "
	if selected {
		cursor = ">"
	}
	if item.Starred {
		mark = "*"
	} else if item.Recent {
		mark = "+"
	}
	state := tr("在线", "Online")
	if item.Loading {
		state = tr("读取中", "Loading")
	} else if item.Offline {
		state = tr("离线", "Offline")
	} else if n := item.Alerts; n > 0 {
		state += fmt.Sprintf(" !%d", n)
	}
	line := fill(cursor+mark+" "+one(filepath.Base(item.Root)), max(1, width-12)) + " " + state
	if selected {
		return selectedRow.Render(fill(line, width))
	}
	return line
}
