package tui

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"lazynoodle/tui/components"
)

// AgentCard represents one agent's current state in the feed dashboard.
type AgentCard struct {
	Session    Session
	LastAction string // most recent event body
	LastLabel  string // most recent event label
}

// renderAgentCard renders a single agent's dashboard card.
func renderAgentCard(card AgentCard, width int, now time.Time, selected bool) string {
	t := components.DefaultTheme
	s := card.Session

	done := !isActiveStatus(s.Status)
	borderColor := taskTypeBorderColor(inferTaskType(s.ID))
	if done {
		borderColor = t.Dim
	}

	// Title: health dot + name + task type + model
	name := s.DisplayName
	if name == "" {
		name = s.ID
	}

	var titlePrefix string
	if selected {
		borderColor = t.Brand
		titlePrefix = "▸ "
	}

	var icon string
	if done {
		icon = components.StatusIcon(s.Status)
	} else {
		icon = healthDot(s.Health)
	}

	badge := components.TaskTypeBadge(nonEmpty(s.TaskKey, inferTaskType(s.ID)))
	model := shortModelName(nonEmpty(s.Model, "-"))
	if s.Model == "default" {
		model = "默认模型"
	}
	if s.Provider != "" {
		model = s.Provider + " / " + model
	}
	name = components.TrimTo(name, max(12, width-52))

	titleParts := icon + " " + name +
		" " + dimStyle.Render("──") + " " + badge +
		" " + dimStyle.Render("──") + " " + dimStyle.Render(model)
	if done {
		switch s.Status {
		case "failed":
			titleParts += " " + errorStyle.Render("── 失败")
			borderColor = t.Error
		case "completed":
			titleParts += " " + successStyle.Render("── 已完成")
		default:
			titleParts += " " + dimStyle.Render("── "+s.Status)
		}
	}
	title := titlePrefix + titleParts

	innerWidth := width - 4 // card border + padding
	if innerWidth < 20 {
		innerWidth = 20
	}

	// Body line 1: last action.
	var bodyLines []string
	if s.Status == "failed" {
		reason := nonEmpty(s.CurrentAction, "执行失败，按 Enter 查看详情")
		bodyLines = append(bodyLines, errorStyle.Render(components.TrimTo(reason, innerWidth-2)))
	} else if card.LastAction != "" {
		label := eventLabel(card.LastLabel)
		maxBody := innerWidth - lipgloss.Width(card.LastLabel) - 2
		if maxBody < 10 {
			maxBody = 10
		}
		actionText := components.TrimTo(card.LastAction, maxBody)
		if done {
			bodyLines = append(bodyLines, dimStyle.Render(card.LastLabel+" "+actionText))
		} else {
			bodyLines = append(bodyLines, label+" "+lipgloss.NewStyle().Foreground(t.Dim).Render(actionText))
		}
	} else {
		if done {
			bodyLines = append(bodyLines, dimStyle.Render("按 Enter 查看执行记录"))
		} else {
			bodyLines = append(bodyLines, dimStyle.Render("等待输出…"))
		}
	}

	// Body line 2: context bar + duration + cost.
	dur := durationLabel(s.DurationSeconds)
	var metaParts []string
	barWidth := 24
	if s.ContextWindowUsagePct > 0 {
		metaParts = append(metaParts, "ctx", components.ProgressBar(s.ContextWindowUsagePct, 1.0, barWidth))
	} else if !done {
		metaParts = append(metaParts, "ctx", components.ProgressBar(0, 1.0, barWidth))
	}
	metaParts = append(metaParts, dimStyle.Render(dur))
	if s.TotalCostUSD > 0 {
		metaParts = append(metaParts, costStyle.Render(fmt.Sprintf("$%.2f", s.TotalCostUSD)))
	}
	bodyLines = append(bodyLines, strings.Join(metaParts, "  "))

	c := &components.Card{
		Title:       title,
		Body:        strings.Join(bodyLines, "\n"),
		BorderColor: borderColor,
	}
	return c.Render(width)
}

func taskTypeBorderColor(taskType string) color.Color {
	return components.TaskTypeColor(taskType)
}
