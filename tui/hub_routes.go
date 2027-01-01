package tui

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type RouteProfile struct {
	Name     string `toml:"name"`
	Provider string `toml:"provider"`
	Home     string `toml:"home"`
}
type RouteDraft struct {
	Snapshot string            `toml:"snapshot"`
	Profiles []RouteProfile    `toml:"profiles"`
	Pin      map[string]string `toml:"pin"`
}
type routeEditor struct {
	path                string
	saved, draft        RouteDraft
	apply               func(RouteDraft, bool) ([]string, error)
	open, edit, confirm bool
	rows                []RouteProfile
	pos                 int
	input               string
	result              []string
}

func (h *ProjectHub) ConfigureRoutes(path string, d RouteDraft, apply func(RouteDraft, bool) ([]string, error)) {
	h.routes = &routeEditor{path: path, saved: d, apply: apply}
}

// Freeze the list during edits so a background reload never retargets a key.
func (h *ProjectHub) openRoutes() {
	r := h.routes
	r.draft = r.saved
	r.draft.Profiles = slices.Clone(r.saved.Profiles)
	r.draft.Pin = maps.Clone(r.saved.Pin)
	if r.draft.Pin == nil {
		r.draft.Pin = map[string]string{}
	}
	r.rows = slices.Clone(r.saved.Profiles)
	r.pos = 0
	for i, e := range h.resources.entries {
		a := e.account
		provider := strings.ToLower(a.Agent)
		if provider == "claude code" {
			provider = "claude"
		}
		if provider != "codex" && provider != "claude" {
			continue
		}
		idx := slices.IndexFunc(r.rows, func(p RouteProfile) bool { return p.Name == a.Name })
		if idx < 0 {
			idx = len(r.rows)
			r.rows = append(r.rows, RouteProfile{Name: a.Name, Provider: provider})
		}
		if i == h.resources.pos {
			r.pos = idx
		}
	}
	r.open = true
	r.result = nil
	if len(r.draft.Profiles) > 0 {
		r.preview(false)
	}
}

func (r *routeEditor) preview(save bool) bool {
	lines, err := r.apply(r.draft, save)
	if err != nil {
		message := one(err.Error())
		if en, zh, ok := strings.Cut(message, " / "); ok {
			message = tr(zh, en)
		}
		r.result = []string{warnStyle.Render(message)}
		return false
	}
	r.result = lines
	return true
}

func (r *routeEditor) insert(text string) {
	if len(r.input)+len(text) <= 4096 && strings.IndexFunc(text, unicode.IsControl) < 0 {
		r.input += text
	}
}

func (r *routeEditor) key(key, text string) {
	if r.confirm {
		r.confirm = false
		if key == "y" && r.preview(true) {
			r.saved = r.draft
			r.saved.Pin = maps.Clone(r.draft.Pin)
			r.saved.Profiles = slices.Clone(r.draft.Profiles)
			r.result = append(r.result, blue.Render(tr("已保存，未启动任务", "Saved · no launch")))
		}
		return
	}
	if r.edit {
		switch key {
		case "esc":
			r.edit = false
		case "ctrl+u":
			r.input = ""
		case "backspace":
			if s := []rune(r.input); len(s) > 0 {
				r.input = string(s[:len(s)-1])
			}
		case "enter":
			p := &r.rows[r.pos]
			p.Home = r.input
			idx := slices.IndexFunc(r.draft.Profiles, func(q RouteProfile) bool { return q.Name == p.Name })
			if p.Home == "" {
				if idx >= 0 {
					r.draft.Profiles = slices.Delete(r.draft.Profiles, idx, idx+1)
				}
				if r.draft.Pin[p.Provider] == p.Name {
					delete(r.draft.Pin, p.Provider)
				}
			} else if idx >= 0 {
				r.draft.Profiles[idx] = *p
			} else {
				r.draft.Profiles = append(r.draft.Profiles, *p)
			}
			r.edit = false
			r.result = nil
		default:
			r.insert(text)
		}
		return
	}
	if key == "esc" || key == "q" {
		r.open = false
		return
	}
	if len(r.rows) == 0 {
		return
	}
	p := r.rows[r.pos]
	switch key {
	case "left", "up", "k":
		r.pos = (r.pos + len(r.rows) - 1) % len(r.rows)
	case "right", "down", "j":
		r.pos = (r.pos + 1) % len(r.rows)
	case "enter":
		r.input = p.Home
		r.edit = true
	case "f":
		if p.Home == "" {
			r.result = []string{tr("请先填写目录", "Set home first")}
			return
		}
		r.draft.Pin[p.Provider] = p.Name
		r.preview(false)
	case "a":
		delete(r.draft.Pin, p.Provider)
		r.preview(false)
	case "p":
		r.preview(false)
	case "s":
		r.confirm = r.preview(false)
	}
}

func routeTail(s string, w int) string {
	s = strings.Map(func(c rune) rune {
		if unicode.IsControl(c) {
			return '�'
		}
		return c
	}, s)
	if n := ansi.StringWidth(s); n > w {
		return "…" + ansi.Cut(s, n-w+1, n)
	}
	return s
}

func (r *routeEditor) view(w int) tea.View {
	lines := []string{blue.Render(tr("账号路由 · 不执行", "Routes · no execution"))}
	if len(r.rows) == 0 {
		lines = append(lines, tr("没有可配置的账号", "No supported accounts"), "Esc")
	} else {
		p := r.rows[r.pos]
		mode := r.draft.Pin[p.Provider]
		if mode == "" {
			mode = tr("自动", "Auto")
		} else {
			mode = tr("固定 ", "Pin ") + mode
		}
		lines = append(lines, selectedRow.Render(fill(fmt.Sprintf("%d/%d %s · %s", r.pos+1, len(r.rows), p.Provider, one(p.Name)), w)), one(mode))
		switch {
		case r.edit:
			lines = append(lines, tr("配置目录绝对路径", "Absolute profile path"), routeTail(r.input+"▏", w), tr("清空后确认可移除映射", "Empty removes mapping"), "Ctrl+U "+tr("清空", "Clear")+"  Enter OK  Esc")
		case r.confirm:
			lines = append(lines, r.result...)
			lines = append(lines, routeTail(r.path, w), tr("重写 TOML，注释会丢失", "Rewrite TOML, lose comments"), tr("y 保存 · 其他键取消", "y Save · other keys cancel"))
		default:
			home := p.Home
			if home == "" {
				home = tr("未配置目录", "No home set")
			}
			lines = append(lines, routeTail(home, w))
			lines = append(lines, r.result...)
			lines = append(lines, tr("←→ 账号  Enter 编辑", "←→ Account  Enter Edit"), tr("f 固定 a 自动 p 预览", "f Pin a Auto p Preview"), tr("s 保存  Esc 返回并弃草稿", "s Save  Esc Discard draft"))
		}
	}
	for i := range lines {
		lines[i] = fill(lines[i], w)
	}
	v := tea.NewView(strings.Join(lines, "\n"))
	v.AltScreen = true
	return v
}
