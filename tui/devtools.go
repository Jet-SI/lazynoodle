package tui

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

type devState struct {
	quality, allQuality bool
	qualityOffset       int
	trends              bool
	toolSession         string
	seq                 int
	editing             bool
	query, before       string
	previousScroll      int
	index               *devPatchCache
}

type devPatchCache struct {
	raw, query string
	width      int
	english    bool
	patchIndex
}

func (w *Workspace) devPatch(width int) patchIndex {
	d := &w.dev
	c := d.index
	if c == nil || c.raw != w.patch || c.query != d.query || c.width != width || c.english != english {
		d.index = &devPatchCache{w.patch, d.query, width, english, indexPatch(w.patch, width, d.query)}
	}
	return d.index.patchIndex
}

func (w Workspace) devBlocked() bool {
	return w.tooSmall() || w.settings != nil || w.studio.menu != "" ||
		w.monitor != nil || w.picker.open || w.teamOpen || w.steerOpen ||
		w.confirm != "" || w.help || w.taskEditor.open || w.searching || w.quitPending || w.deletePending
}

func (w Workspace) logID() string {
	if w.logs && w.pos >= 0 && w.pos < len(w.rows) {
		return w.rows[w.pos].ID
	}
	return ""
}

// Call before global shortcuts and the patch key whitelist.
func (w *Workspace) devKey(k string) bool {
	if w.devBlocked() || k == "ctrl+c" {
		return false
	}
	d := &w.dev
	if d.trends {
		switch k {
		case "esc", "q", "f10", "left", "h":
			d.trends = false
			d.quality = false
		case "tab", "shift+tab":
			d.quality = !d.quality
			d.qualityOffset = 0
		default:
			if d.quality {
				switch k {
				case "r":
					d.allQuality = !d.allQuality
					d.qualityOffset = 0
				case "j", "down":
					w.scrollQuality(1)
				case "k", "up":
					w.scrollQuality(-1)
				case "pgdown":
					w.scrollQuality(w.height - 2)
				case "pgup":
					w.scrollQuality(2 - w.height)
				case "g":
					d.qualityOffset = 0
				case "G":
					w.scrollQuality(1 << 30)
				}
			}
		}
		return true
	}
	if k == "f10" {
		d.trends = true
		return true
	}
	if w.patch != "" {
		if d.seq != w.patchSeq {
			*d = devState{seq: w.patchSeq}
		}
		return w.patchKey(k)
	}
	id := w.logID()
	if id == "" || d.toolSession != id {
		d.toolSession = ""
	}
	if id == "" {
		return false
	}
	if k == "t" {
		if d.toolSession == "" {
			d.toolSession = id
		} else {
			d.toolSession = ""
		}
		if !w.follow {
			if d.toolSession == "" {
				w.scroll = w.maxOffset()
			} else {
				_, width, h := w.cols()
				w.scroll = max(0, len(w.toolLines(width))-h)
			}
		}
		return true
	}
	if d.toolSession == "" {
		return false
	}
	switch shortcut(k) {
	case "l", "esc", "left", "h":
		d.toolSession = ""
		return false
	case "down", "j", "pgdown", "G":
		if w.follow {
			return true
		}
	case "up", "k", "pgup", "g", "f":
		if k == "f" && !w.follow {
			return false
		} // Resume through the normal log handler.
	default:
		return false
	}
	_, width, h := w.cols()
	n := len(w.toolLines(width))
	if w.follow {
		w.pauseLog()
		w.scroll = max(0, n-h)
		if k == "f" {
			return true
		}
	}
	return w.devScroll(k, n, h)
}

func (w *Workspace) devScroll(k string, n, h int) bool {
	end := max(0, n-h)
	// A jump can place even the last hunk at the top of the viewport.
	if w.scroll > end {
		switch k {
		case "j", "down", "pgdown":
			return true
		case "k", "up":
			w.scroll--
			return true
		}
	}
	step := max(1, h-1)
	switch k {
	case "down", "j":
		w.scroll++
	case "up", "k":
		w.scroll--
	case "pgdown":
		w.scroll += step
	case "pgup":
		w.scroll -= step
	case "g":
		w.scroll = 0
	case "G":
		w.scroll = end
	default:
		return false
	}
	w.scroll = max(0, min(end, w.scroll))
	return true
}

// Parse a paste as text and rebuild the diff once, regardless of its length.
func (w *Workspace) pasteFilter(text string) {
	for _, r := range text {
		if len(w.dev.query)+utf8.RuneLen(r) > 512 {
			break
		}
		if unicode.IsPrint(r) {
			w.dev.query += string(r)
		}
	}
	w.scroll = 0
	_, width, _ := w.cols()
	w.devPatch(width)
}
func (w *Workspace) patchKey(k string) bool {
	d := &w.dev
	_, width, h := w.cols()
	if d.editing {
		switch k {
		case "esc":
			d.query, d.editing, w.scroll = d.before, false, d.previousScroll
			w.devPatch(width)
			return true
		case "enter":
			d.editing = false
			return true
		case "ctrl+u":
			d.query = ""
		case "backspace":
			_, n := utf8.DecodeLastRuneInString(d.query)
			d.query = d.query[:len(d.query)-n]
		default:
			if k == "space" {
				k = " "
			}
			if r, n := utf8.DecodeRuneInString(k); n == len(k) && unicode.IsPrint(r) && len(d.query)+n <= 512 {
				d.query += k
			}
		}
		w.scroll = 0
		w.devPatch(width)
		return true
	}
	switch k {
	case "/":
		d.editing, d.before, d.previousScroll = true, d.query, w.scroll
	case "esc":
		if d.query == "" {
			return false
		}
		d.query, w.scroll, d.index = "", 0, nil
	case "[", "]", "{", "}":
		idx := w.devPatch(width)
		marks := idx.files
		if k == "{" || k == "}" {
			marks = idx.hunks
		}
		if len(marks) == 0 {
			return true
		}
		i := sort.SearchInts(marks, w.scroll+1)
		if k == "[" || k == "{" {
			i = sort.SearchInts(marks, w.scroll) + len(marks) - 1
		}
		w.scroll = marks[i%len(marks)]
	case "j", "k", "up", "down", "pgup", "pgdown", "g", "G":
		return w.devScroll(k, len(w.devPatch(width).lines), h)
	default:
		d.index = nil
		return false
	}

	return true
}

func toolEvent(e EventLine) bool {
	if e.Category != "" && e.Category != traceFilterAll {
		return e.Category == traceFilterTools
	}
	// Local tails replace the event type with payload.tool. Never search prose.
	label := strings.ToLower(strings.TrimSpace(e.Label))
	switch label {
	case "tool", "tools", "tool_call", "tool_use", "tool.call", "function_call", "command_execution",
		"bash", "shell", "exec_command", "write_stdin", "apply_patch", "read", "write", "edit", "multiedit", "glob", "grep", "webfetch", "websearch", "task", "todowrite",
		"read_file", "write_file", "run_shell_command", "list_directory", "search_file_content":
		return true
	}
	return strings.HasPrefix(label, "mcp__") || strings.HasPrefix(label, "functions.")
}

func (w Workspace) toolLines(width int) []string {
	id := w.logID()
	events := w.snapshot.EventsBySession[id]
	if !w.follow && w.pausedID == id {
		events = w.pausedLog
	}
	var lines []string
	for _, e := range events {
		if !toolEvent(e) {
			continue
		}
		stamp := ""
		if !e.At.IsZero() {
			stamp = muted.Render(e.At.Local().Format("15:04:05")) + " "
		}
		lines = append(lines, reportWrap(stamp+blue.Render(one(e.Label))+" "+plain(e.Body), width)...)
	}
	if len(lines) == 0 {
		return []string{muted.Render(tr("暂无工具调用", "No tool calls yet"))}
	}
	return lines
}

func (w Workspace) devScreen() string {
	if w.devBlocked() {
		return ""
	}
	if w.dev.trends {
		if w.dev.quality {
			return w.qualityScreen()
		}
		return w.trendScreen()
	}
	id := w.logID()
	if w.patch == "" && id == "" {
		return ""
	}
	l, width, h := w.cols()
	if width <= 0 {
		return ""
	}
	var lines []string
	var title, hint string
	off := w.scroll
	if w.patch != "" {
		title = "Diff · " + one(w.patchTitle)
		hint = tr("[]文件 {}块 /过滤 Esc返回", "[]file {}hunk /filter Esc")
		if w.dev.seq == w.patchSeq && (w.dev.editing || w.dev.query != "") {
			lines = w.devPatch(width).lines
			if len(lines) == 0 {
				lines = []string{muted.Render(tr("无匹配", "No matches"))}
			}
			title = "Diff /" + w.dev.query
			if w.dev.editing {
				tail := tr("▏ Enter确定 Esc取消", "▏ Enter OK Esc Cancel")
				hint = "/" + ansi.TruncateLeft(w.dev.query, max(0, ansi.StringWidth(w.dev.query)+ansi.StringWidth(tail)+1-w.width), "") + tail
			} else {
				hint = tr("[]文件 {}块 /过滤 Esc清除", "[]file {}hunk /edit Esc clr")
			}
		} else if w.dev.seq == w.patchSeq && w.dev.index != nil {
			lines = w.devPatch(width).lines
		} else {
			lines = w.text(width)
		}
		off = min(off, max(0, len(lines)-1))
	} else {
		title = tr("会话日志", "Session logs")
		hint = tr("t 只看工具  f 跟随  Esc返回", "t tools  f follow  Esc back")
		if w.dev.toolSession == id {
			lines = w.toolLines(width)
			title = tr("工具调用", "Tool calls")
			hint = tr("t 全部  f 跟随  Esc返回", "t all  f follow  Esc back")
		} else {
			lines = w.text(width)
		}
		end := max(0, len(lines)-h)
		if w.follow {
			off = end
			title += tr(" · 跟随", " · Live")
		} else {
			off = min(off, end)
			title += tr(" · 暂停", " · Paused")
		}
	}
	end := min(len(lines), off+h)
	counter := ""
	if len(lines) > h {
		counter = fmt.Sprintf(" %d–%d/%d ", off+1, end, len(lines))
	}
	panel := panelFrame(" "+title+" ", counter, lines[off:end], width+4, h+2, true)
	if l > 0 {
		side := w.sidebar(l)
		for i := range panel {
			panel[i] = side[i] + " " + panel[i]
		}
	}
	out := append(w.navigation(), panel...)
	return strings.Join(append(out, blue.Render(fill(hint, w.width))), "\n")
}
