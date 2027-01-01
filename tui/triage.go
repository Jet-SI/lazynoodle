package tui

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"lazynoodle/internal/snapshot"
)

// Store only identities and dispositions, never prompts or reports.
type triageMark struct {
	Order    string `json:"order"`
	Ignored  bool   `json:"ignored"`
	Resolved bool   `json:"resolved,omitempty"`
	At       int64  `json:"at,omitempty"`
}
type triageState map[string]triageMark

func (w Workspace) triageFile() (runStore, error) {
	root, err := filepath.Abs(filepath.Dir(w.runtimeDir))
	if err != nil {
		return runStore{}, err
	}
	store, err := storeFor(root)
	if err != nil {
		return runStore{}, err
	}
	store.path = filepath.Join(filepath.Dir(filepath.Dir(store.path)), "triage", filepath.Base(store.path))
	return store, nil
}

func readTriage(path string) (triageState, error) {
	state := triageState{}
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return state, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(b, &state); err != nil {
		return nil, err
	}
	if state == nil {
		state = triageState{}
	}
	return state, nil
}

func (w *Workspace) loadTriage() {
	w.triage = nil
	file, err := w.triageFile()
	if err == nil {
		w.triage, err = readTriage(file.path)
	}
	if err != nil {
		w.statusLine = tr("无法读取本地失败归档", "Cannot read local failure archive")
	}
}

func (w *Workspace) saveTriage(r record, key string) error {
	file, err := w.triageFile()
	if err != nil {
		return err
	}
	lock, err := file.lock(".lock")
	if err != nil {
		return err
	}
	defer lock.Close()
	state, err := readTriage(file.path)
	if err != nil {
		return err
	}
	if key == "r" {
		delete(state, r.ID)
	} else {
		state[r.ID] = triageMark{Order: r.Order, Ignored: key == "i", Resolved: key == "s", At: time.Now().Unix()}
	}
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(file.path), ".triage-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(tmp.Name(), file.path); err != nil {
		return err
	}
	w.triage = state
	return nil
}

func protectedFailure(s Snapshot, order, id string) bool {
	if id == "" || slices.Contains(s.ActiveOrderIDs, order) || slices.Contains(s.ActionNeeded, order) {
		return true
	}
	for _, p := range s.PendingReviews {
		if p.OrderID == order || p.SessionID == id {
			return true
		}
	}
	for _, a := range s.Active {
		if a.ID == id || order != "" && strings.HasPrefix(a.ID, order+"-") {
			return true
		}
	}
	for _, a := range s.Sessions {
		if a.ID == id && isActiveStatus(a.Status) {
			return true
		}
	}
	return false
}

// A changed or ambiguous stage cannot identify the original prompt.
func failedStage(s Snapshot, o snapshot.Order) (snapshot.Stage, bool) {
	if o.Status != "failed" || o.ID == "" {
		return snapshot.Stage{}, false
	}
	var found snapshot.Stage
	for i, a := range o.Stages {
		if isActiveStatus(a.Status) || a.Status == "review" || a.Status == "pending_review" {
			return snapshot.Stage{}, false
		}
		if a.Status != "failed" && a.SessionID != "" && protectedFailure(s, o.ID, a.SessionID) {
			return snapshot.Stage{}, false
		}
		if a.Status != "failed" {
			continue
		}
		if found.Status != "" {
			return snapshot.Stage{}, false
		}
		if e, ok := s.History.events.terminal[o.ID]; i == 0 && ok {
			if !e.failed || e.rejected || e.session != "" && a.SessionID != "" && a.SessionID != e.session {
				return snapshot.Stage{}, false
			}
			if a.SessionID == "" {
				a.SessionID = e.session
			}
		}
		found = a
	}
	if found.Status == "" || protectedFailure(s, o.ID, found.SessionID) {
		return snapshot.Stage{}, false
	}
	rec := s.History.Index[found.SessionID]
	return found, rec.Decision == "" && !isActiveStatus(rec.State) && s.History.events.decisions["session:"+found.SessionID] == ""
}

func (t triageState) marked(order, id string) bool {
	m, ok := t[id]
	return ok && m.Order == order
}

// Display copy only. Keep the raw snapshot for controls, F8 and history.
func (w Workspace) visibleOrders(s Snapshot) Snapshot {
	orders, queue := s.Orders, s.Queue
	s.Orders = make([]snapshot.Order, 0, len(orders))
	s.Queue = make([]QueueItem, 0, len(queue))
	for i, o := range orders {
		if len(w.triage) > 0 {
			if a, ok := failedStage(s, o); ok && w.triage.marked(o.ID, a.SessionID) {
				continue
			}
		}
		o.Stages = slices.Clone(o.Stages)
		o.Plan = slices.Clone(o.Plan)
		s.Orders = append(s.Orders, o)
		if i < len(queue) {
			q := queue[i]
			q.Plan = slices.Clone(q.Plan)
			s.Queue = append(s.Queue, q)
		}
	}
	if len(queue) > len(orders) {
		s.Queue = append(s.Queue, queue[len(orders):]...)
	}
	return s
}

// Apply to rowsFor(visibleOrders(...), page) before choose/edit uses the
// original queue. Missing or duplicate identities must never select a neighbor.
func (w Workspace) originalQueueRows(rows []row) []row {
	indices := map[string]int{}
	for i, q := range w.snapshot.Queue {
		if _, exists := indices[q.ID]; exists || q.ID == "" {
			indices[q.ID] = -1
		} else {
			indices[q.ID] = i
		}
	}
	for i, r := range rows {
		if r.queue < 0 {
			continue
		}
		rows[i].queue = -1
		if j, ok := indices[r.Order]; ok {
			rows[i].queue = j
		}
	}
	return rows
}

// Include marked sessions even after the scheduler drops an order, the
// history window advances, or historicalIssues excludes a live handoff.
func (w Workspace) issueRows() []record {
	var rows []record
	titles := map[string]string{}
	if len(w.triage) > 0 {
		for _, o := range w.snapshot.Orders {
			titles[o.ID] = o.Title
		}
	}
	for _, id := range slices.Sorted(maps.Keys(w.triage)) {
		mark := w.triage[id]
		r := w.snapshot.History.Index[id]
		if r.ID == "" {
			r = record{ID: id, Order: mark.Order, State: "failed"}
		}
		r.Order = mark.Order
		r.Title = nonEmpty(r.Title, titles[r.Order])
		rows = append(rows, r)
	}
	for _, r := range historicalIssues(w.snapshot) {
		if e := w.snapshot.History.events.terminal[r.Order]; e.session == r.ID && e.failed {
			r.State = "failed"
		}
		if !w.triage.marked(r.Order, r.ID) {
			rows = append(rows, r)
		}
	}
	return rows
}
