package tui

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"lazynoodle/loop"
)

// Keep the original target even if a refresh moves the selection.
type nodeControl struct {
	id, order, agent, title, mode, input string
	team                                 *teamRun
	choices                              []string
	choice                               int
	canSteer, simulation                 bool
}

func exactLive(s Snapshot, id, agent string) bool {
	if id == "" || strings.TrimSpace(id) != id || strings.EqualFold(id, loop.ScheduleTaskKey()) {
		return false
	}
	count := 0
	for _, a := range s.Active {
		if a.ID == id {
			if !isActiveStatus(a.Status) || a.Provider != agent {
				return false
			}
			count++
		} else if a.WorktreeName == id {
			return false
		}
	}
	return count == 1
}

func (w *Workspace) openNodeControl() {
	if len(w.rows) == 0 || w.err != nil || w.client == nil {
		w.statusLine = tr("需要在线调度器", "Connect to a scheduler first")
		return
	}
	r := w.rows[w.pos]
	c := &nodeControl{id: r.ID, order: r.Order, agent: r.Agent, title: dependencyLabel(r)}
	c.canSteer = exactLive(w.snapshot, r.ID, r.Agent)
	if t := w.team; t != nil && w.dependencyGraph() && (t.Phase == executing || t.Phase == planning) && t.Scheduler == w.client.pid {
		c.team = t
		if t.Phase == executing && t.Paused && t.Failure == nil && t.Strict && t.PolicyHash == "" && t.Template != builtinCount && t.Factory == nil && t.Ticket == nil && t.Custom == (workflow{}) && t.Sending == "" && w.client.review != unknownReview {
			for _, x := range t.Steps {
				if x.Work.ID != r.Order || x.Work.Sent || x.Work.Done || x.Review.Sent || x.Review.Done || len(x.Rounds) != 0 {
					continue
				}
				for _, p := range providers {
					if p != x.Work.Agent && p != x.Review.Agent && w.available[p] && w.issue(p, true) == "" && (w.client.review != managedReview || p == "codex" || p == "claude") {
						c.choices = append(c.choices, p)
					}
				}
			}
		}
	}
	w.controlNode = c
}

func (w Workspace) nodeScreen() string {
	c := w.controlNode
	w.controlNode = nil
	width := w.modalWidth()
	inner := width - 4
	lines := []string{titleStyle.Render(fill(c.title, inner))}
	hint := tr("Esc 返回", "Esc Back")
	confirm := tr("Enter 确认  Esc 取消", "Enter Confirm  Esc Cancel")
	switch c.mode {
	case "steer":
		lines = append(lines, blue.Render(one(c.agent)+" · "+one(c.id)), warnStyle.Render(tr("可能中断并重启此会话", "May restart this session")))
		text := strings.Split(ansi.Hardwrap(c.input+"▏", inner, true), "\n")
		lines = append(lines, text[max(0, len(text)-max(1, w.height-7)):]...)
		hint = tr("Enter 发送  Esc 取消", "Enter Send  Esc Cancel")
	case "pause":
		if c.team.Paused {
			lines = append(lines, tr("恢复团队派发？", "Resume Team dispatch?"), tr("可能启动新的付费任务", "New tasks may incur costs"))
		} else {
			lines = append(lines, tr("暂停团队后续派发？", "Pause Team dispatch?"), tr("运行中的任务将继续", "Running tasks continue"))
		}
		hint = confirm
	case "reassign":
		lines = append(lines, blue.Render(c.agent+" → "+c.choices[c.choice]), tr("使用默认模型，保留审核人", "Default model, same reviewer"), tr("改派后仍暂停", "Dispatch stays paused"), tr("← → 切换执行者", "← → Change worker"))
		hint = confirm
	default:
		if c.canSteer {
			lines = append(lines, tr("s  追加指令", "s  Send instruction"))
		}
		if c.team != nil {
			if c.team.Paused {
				lines = append(lines, tr("p  恢复团队派发", "p  Resume Team"))
			} else {
				lines = append(lines, tr("p  暂停团队派发", "p  Pause Team dispatch"))
			}
			if len(c.choices) > 0 {
				lines = append(lines, tr("r  改派未开始的任务", "r  Reassign worker"))
			}
		}
		if len(lines) == 1 {
			lines = append(lines, tr("当前节点无可用操作", "No available actions"), tr("失败任务请按 F8 查看", "F8 for failed tasks"))
		}
	}
	for i, l := range lines {
		lines[i] = " " + fill(l, inner)
	}
	title := tr("─ 节点操作 ", "─ Node actions ")
	if c.simulation {
		title = tr("─ 演示 · 仅模拟 ", "─ Demo · Simulation ")
	}
	return w.overlay(w.panel(title, "", lines, width, len(lines)+2, true), width, hint)
}

func (w *Workspace) nodeInput(msg tea.Msg, apply func(*nodeControl) tea.Cmd) (tea.Cmd, bool) {
	c := w.controlNode
	if c == nil {
		return nil, false
	}
	switch k := msg.(type) {
	case tea.PasteMsg:
		if c.mode == "steer" {
			c.input += plain(k.Content)
		}
	case tea.MouseClickMsg, tea.MouseWheelMsg, tea.MouseMotionMsg, tea.MouseReleaseMsg:
	case tea.KeyPressMsg:
		key := k.String()
		if key == "esc" || key == "ctrl+c" {
			w.controlNode = nil
			return nil, true
		}
		if c.mode == "" {
			switch key {
			case "s":
				if c.canSteer {
					c.mode = "steer"
				}
			case "p":
				if c.team != nil {
					c.mode = "pause"
				}
			case "r":
				if len(c.choices) > 0 {
					c.mode = "reassign"
				}
			case "q", "left":
				w.controlNode = nil
			}
		} else if key == "enter" {
			if c.mode == "steer" && strings.TrimSpace(c.input) == "" {
				return nil, true
			}
			w.controlNode = nil
			return apply(c), true
		} else if c.mode == "steer" {
			if key == "backspace" {
				_, n := utf8.DecodeLastRuneInString(c.input)
				c.input = c.input[:len(c.input)-n]
			} else {
				c.input += plain(k.Text)
			}
		} else if c.mode == "reassign" {
			switch key {
			case "left":
				c.choice = (c.choice + len(c.choices) - 1) % len(c.choices)
			case "right", "tab":
				c.choice = (c.choice + 1) % len(c.choices)
			}
		}
	default:
		return nil, false
	}
	return nil, true
}

func (w *Workspace) applyNode(c *nodeControl) tea.Cmd {
	w.statusLine = tr("目标已变化，请刷新后重试", "Target changed. Refresh first.")
	if w.err != nil || w.client == nil {
		return nil
	}
	if c.mode == "steer" {
		if !exactLive(w.snapshot, c.id, c.agent) {
			return nil
		}
		client := w.client
		cmd := loop.ControlCommand{Action: "steer", Target: c.id, Prompt: strings.TrimSpace(c.input), At: w.alertTime().UTC()}
		cmd.ID = fmt.Sprintf("tui-%d", cmd.At.UnixNano())
		w.statusLine = tr("核对目标中", "Checking target")
		return func() tea.Msg {
			s, err := client.snapshotOnly()
			if err == nil && !exactLive(s, cmd.Target, c.agent) {
				err = fmt.Errorf("%s", tr("目标会话已变化", "Session changed"))
			}
			if err == nil {
				err = client.post(cmd, s.Mode)
			}
			return controlResultMsg{command: cmd, action: cmd.Action, err: err}
		}
	}
	if w.team == nil || c.team == nil || w.team.Plan.ID != c.team.Plan.ID || w.team.Paused != c.team.Paused {
		return nil
	}
	store, err := storeFor(w.runtimeDir)
	var updated *teamRun
	if err == nil {
		if c.mode == "pause" {
			updated, err = store.togglePause(c.team, w.client.pid)
		} else {
			p := c.choices[c.choice]
			if !slices.Contains(providers, p) || !w.available[p] || w.issue(p, true) != "" {
				return nil
			}
			updated, err = store.reassign(c.team, w.client.pid, c.order, p)
		}
	}
	if err != nil {
		w.statusLine = one(err.Error())
		return nil
	}
	w.team = updated
	w.observeExecution(w.alertTime())
	w.rebuild()
	w.statusLine = tr("团队派发已恢复", "Team dispatch resumed")
	if updated.Paused {
		w.statusLine = tr("团队派发已暂停", "Team dispatch paused")
	}
	if c.mode == "reassign" {
		w.statusLine = tr("已改派，仍暂停 · ", "Reassigned, still paused · ") + c.choices[c.choice]
	}
	return nil
}
