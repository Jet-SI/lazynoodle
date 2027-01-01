package tui

import (
	tea "charm.land/bubbletea/v2"
	"strings"
)

// Draw and hit-test the same four cells. Dispatch requires a second tap in a
// different cell so a double tap never starts a paid run.
func (w Workspace) workButtons() [4]string {
	p := w.pool
	if p.editor != nil {
		next := tr("下一项", "Next")
		if p.editor.field == len(p.editor.values)-1 {
			next = tr("存草稿", "Save")
		}
		return [4]string{tr("返回", "Back"), "↑", tr("清空", "Clear"), next}
	}
	if !p.detail {
		button := tr("刷新", "Reload")
		if len(p.items) > w.checkHeight() {
			button = "↓"
		}
		return [4]string{tr("返回", "Back"), "↑", button, tr("新建", "New")}
	}
	if p.armed {
		return [4]string{tr("取消", "Cancel"), tr("确认", "Send"), "", ""}
	}
	last := "↓"
	if p.items[p.pos].Phase == preview && p.offset+w.checkHeight() >= len(w.workLines()) {
		last = tr("派发", "Run")
	}
	return [4]string{tr("返回", "Back"), "↑", "↓", last}
}
func (w Workspace) workBar() string {
	var b strings.Builder
	for i, label := range w.workButtons() {
		b.WriteString(fill(" "+label, (i+1)*w.width/4-i*w.width/4))
	}
	return b.String()
}
func (w *Workspace) workTap(v tea.MouseClickMsg) {
	if v.Button != tea.MouseLeft || v.X < 0 || v.X >= w.width {
		return
	}
	p := w.pool
	if v.Y == w.height-1 {
		i := min(3, ((v.X+1)*4-1)/w.width)
		if p.editor != nil {
			w.editWork(tea.KeyPressMsg{Code: []rune{tea.KeyEsc, tea.KeyUp, 'u', tea.KeyEnter}[i], Mod: []tea.KeyMod{0, 0, tea.ModCtrl, 0}[i]})
			return
		}
		if p.armed {
			p.armed = false
			if i == 1 {
				w.workKey("y")
			}
			return
		}
		if !p.detail {
			if i == 2 && len(p.items) > w.checkHeight() {
				w.workKey("down")
				return
			}
			w.workKey([]string{"esc", "up", "r", "n"}[i])
			return
		}
		if i == 3 && p.items[p.pos].Phase == preview && p.offset+w.checkHeight() >= len(w.workLines()) {
			p.armed = true
			return
		}
		w.workKey([]string{"esc", "up", "down", "down"}[i])
		return
	}
	p.armed = false
	x := v.X - (w.width-w.modalWidth())/2
	y := v.Y - (w.height-1-(w.checkHeight()+2))/2 - 1
	if x < 1 || x >= w.modalWidth()-1 || y < 0 || y >= w.checkHeight() {
		return
	}
	if p.editor != nil {
		_, fields := w.editorRows()
		if y < len(fields) {
			p.editor.field = fields[y]
			p.note = ""
		}
		return
	}
	if p.detail {
		if y < w.checkHeight()/2 {
			w.workKey("up")
		} else {
			w.workKey("down")
		}
		return
	}
	i := max(0, p.pos-w.checkHeight()+1) + y
	if i < len(p.items) {
		p.pos = i
		w.workKey("enter")
	}
}
