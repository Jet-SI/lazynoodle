package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	"charm.land/lipgloss/v2"
	"lazynoodle/loop"
)

// ReviewsTab renders pending review items and selection state.
type ReviewsTab struct {
	items     []loop.PendingReviewItem
	selection int
}

func (r *ReviewsTab) SetPendingReviews(items []loop.PendingReviewItem) {
	r.items = items
	if r.selection >= len(r.items) {
		r.selection = len(r.items) - 1
	}
	if r.selection < 0 {
		r.selection = 0
	}
}

func (r *ReviewsTab) SelectUp() {
	if r.selection > 0 {
		r.selection--
	}
}

func (r *ReviewsTab) SelectDown() {
	if r.selection < len(r.items)-1 {
		r.selection++
	}
}

func (r *ReviewsTab) SelectedItem() (loop.PendingReviewItem, bool) {
	if r.selection < 0 || r.selection >= len(r.items) {
		return loop.PendingReviewItem{}, false
	}
	return r.items[r.selection], true
}

func (r *ReviewsTab) Render(width, height int) string {
	if len(r.items) == 0 {
		return renderEmptyState("暂无待审核任务", width, height)
	}

	var rows []string
	start := max(0, r.selection-max(1, (height-1)/4)+1)
	for j, item := range r.items[start:] {
		i := start + j
		if j >= max(1, (height-1)/4) {
			break
		}
		prefix := "  "
		style := dimStyle
		if i == r.selection {
			prefix = "▸ "
			style = successStyle
		}
		line1 := fmt.Sprintf("%s%s  %s  %s", prefix, item.OrderID, nonEmpty(item.TaskKey, "review"), nonEmpty(item.Model, "model"))
		summary := strings.TrimSpace(item.Title)
		if summary == "" {
			summary = strings.TrimSpace(item.Prompt)
		}
		if summary == "" {
			summary = "(no summary)"
		}
		line2 := "  " + trimTo(strings.Join(strings.Fields(summary), " "), max(8, width-3))
		path := ""
		if item.WorktreeName != "" {
			path = filepath.Join(".worktrees", item.WorktreeName)
		}
		line3 := dimStyle.Render("  " + path)
		rows = append(rows, style.Render(line1), line2, line3, "")
	}

	footer := dimStyle.Render("Enter 差异   m 合并   x 拒绝   c 返工")
	rows = append(rows, footer)
	return lipgloss.NewStyle().Width(width).Render(strings.Join(rows, "\n"))
}
