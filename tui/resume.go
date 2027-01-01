package tui

import (
	"errors"
	"path/filepath"
	"slices"
)

// Keep only navigation metadata. Never restore an active modal, confirmation,
// task prompt, or an in-flight command.
type viewBookmark struct {
	Studio           bool
	Page, Tab, Split int
	Selection        string
	History          bool
}

func LastProject() (string, bool, error) {
	h, _, err := readProjects()
	if err != nil {
		return "", false, err
	}
	if len(h.Recent) == 0 || !configuredProject(h.Recent[0]) {
		return "", false, errors.New(tr("上次项目不可用，请用 projects 选择", "Last project unavailable. Use projects to choose one"))
	}
	return h.Recent[0], h.Views[h.Recent[0]].Studio, nil
}

func (w *Workspace) RestoreView() {
	w.loadTriage()
	h, _, err := readProjects()
	if err != nil {
		return
	}
	b, ok := h.Views[filepath.Dir(w.runtimeDir)]
	if !ok || b.Studio != w.studio.on || b.Page < 0 || b.Page >= len(w.tabs) || b.Tab < 0 || b.Tab >= len(views(b.Page)) {
		return
	}
	if b.Split > 0 && b.Split <= 65 {
		w.splitPercent = b.Split
	}
	w.graph.withHistory = b.History
	w.tabs[b.Page] = b.Tab
	w.switchTo(b.Page)
	w.resumeKey = b.Selection
}
func (w *Workspace) restoreSelection() {
	if w.resumeKey == "" {
		return
	}
	for i, r := range w.rows {
		if r.key == w.resumeKey {
			w.choose(i)
			break
		}
	}
	w.resumeKey = ""
}
func (w Workspace) SaveView() error {
	root := filepath.Dir(w.runtimeDir)
	b := viewBookmark{Studio: w.studio.on, Page: w.page, Tab: w.tabs[w.page], Split: w.splitPercent, History: w.graph.withHistory}
	if w.pos >= 0 && w.pos < len(w.rows) {
		b.Selection = w.rows[w.pos].key
	}
	return updateProjects(func(h *projectHistory) {
		if h.Views == nil {
			h.Views = make(map[string]viewBookmark)
		}
		for p := range h.Views {
			if !slices.Contains(h.Recent, p) && !slices.Contains(h.Stars, p) {
				delete(h.Views, p)
			}
		}
		h.Views[root] = b
	})
}
