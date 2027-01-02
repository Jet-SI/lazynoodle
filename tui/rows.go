package tui

import (
	"fmt"
	"sort"
	"strings"
)

type row struct {
	graphData    nodeData
	reason       string
	alert        activityAlert
	promptOnly   bool
	shortTitle   string
	group        string
	deps         []int
	audit        delivery
	path, parent string
	record
	key, prefix   string
	queue, review int
}

func entry(r record) row { return row{record: r, key: r.ID, queue: -1, review: -1} }
func rowsFor(s Snapshot, page int) []row {
	var rows []row
	if page == 3 {
		for _, r := range s.History.Records {
			rows = append(rows, entry(r))
		}
		return rows
	}
	seen := map[string]bool{}
	inQueue := map[string]bool{}
	active := map[string]record{}
	for _, v := range s.Active {
		r := record{ID: v.ID, Title: nonEmpty(v.Title, nonEmpty(v.DisplayName, v.ID)), Step: v.TaskKey, Agent: v.Provider, Model: v.Model, State: v.Status, Action: visibleAction(v.CurrentAction), Seconds: v.DurationSeconds}
		active[r.ID] = r
		if page == 0 {
			rows = append(rows, entry(r))
			seen[r.ID] = true
		}
	}
	var pending []row
	for i, v := range s.PendingReviews {
		r := s.History.Index[v.SessionID]
		r.ID = v.SessionID
		if v.WorktreeName != "" {
			r.Tree = v.WorktreeName
		}
		r.Order = v.OrderID
		r.Title = one(nonEmpty(v.Title, nonEmpty(r.Title, v.OrderID)))
		r.Step = v.TaskKey
		r.State = "review"
		r.Agent = v.Provider
		r.Model = v.Model
		if r.Body == "" {
			r.Body = plain(nonEmpty(v.Reason, v.Prompt))
		}
		x := entry(r)
		x.key = "review:" + v.OrderID
		x.review = i
		pending = append(pending, x)
		seen[r.ID] = true
	}
	if page == 2 {
		return pending
	}
	if page == 0 {
		rows = append(rows, pending...)
	}
	nodes := []treeEntry{}
	add := func(x row, parent string) {
		x.parent = parent
		nodes = append(nodes, treeEntry{Key: x.key, Parent: parent, Label: x.Title})
		rows = append(rows, x)
	}
	if page == 1 {
		add(entry(record{ID: "root", Title: tr("调度器", "Scheduler"), State: s.LoopState, Body: fmt.Sprintf(tr("%d 个工单 · %d 个执行中 · %d 个待审核", "Orders: %d · Running: %d · Pending review: %d"), len(s.Orders), len(s.Active), len(pending))}), "")
	}
	for i, o := range s.Orders {
		inQueue[o.ID] = true
		x := entry(record{Order: o.ID, Title: one(nonEmpty(o.Title, o.ID)), State: o.Status, Body: plain(o.Rationale)})
		x.key = "order:" + o.ID
		x.queue = i
		if i < len(s.Queue) {
			q := s.Queue[i]
			x.Agent = q.Provider
			x.Step = q.TaskKey
			if x.Body == "" {
				x.Body = plain(q.Prompt)
				x.promptOnly = x.Body != ""
			}
		}
		if page == 0 {
			busy := false
			for _, id := range s.ActiveOrderIDs {
				if id == o.ID {
					busy = true
				}
			}
			for _, v := range pending {
				if v.Order == o.ID {
					busy = true
				}
			}
			if !busy {
				rows = append(rows, x)
			}
			continue
		}
		for _, pr := range pending {
			if pr.Order == o.ID {
				x.State = "review"
			}
		}
		add(x, "root")
		for j, st := range o.Stages {
			r := s.History.Index[st.SessionID]
			if a, ok := active[st.SessionID]; ok {
				r = a
			}
			r.ID = st.SessionID
			r.Step = nonEmpty(st.TaskKey, st.Skill)
			if j > 0 && st.Group > o.Stages[j-1].Group {
				r.Step = fmt.Sprintf("G%d → G%d · %s", o.Stages[j-1].Group, st.Group, r.Step)
			}
			r.Title = fmt.Sprintf("%d · %s", j+1, r.Step)
			r.State = st.Status
			r.Agent = nonEmpty(r.Agent, st.Provider)
			r.Model = nonEmpty(r.Model, st.Model)
			promptOnly := r.Body == "" && st.Prompt != ""
			if promptOnly {
				r.Body = plain(st.Prompt)
			}
			for _, p := range pending {
				if p.Order == o.ID && s.PendingReviews[p.review].StageIndex == j {
					r.State = "review"
				}
			}
			if r.Agent != "" {
				r.Title += " · " + r.Agent
			}
			y := entry(r)
			y.promptOnly = promptOnly
			y.key = fmt.Sprintf("%s:%d", x.key, j)
			add(y, x.key)
		}
	}
	if page == 0 {
		for _, r := range s.History.Records {
			if !seen[r.ID] {
				rows = append(rows, entry(r))
			}
		}
		return rows
	}
	for _, x := range pending {
		if !inQueue[x.Order] {
			add(x, "root")
			inQueue[x.Order] = true
		}
	}
	var keys []string
	groups := map[string][]record{}
	for _, r := range s.History.Records {
		if inQueue[r.Order] {
			continue
		}
		if _, ok := groups[r.Order]; !ok {
			keys = append(keys, r.Order)
		}
		groups[r.Order] = append(groups[r.Order], r)
	}
	for _, id := range keys {
		group := groups[id]
		parent := entry(group[0])
		parent.key = "past:" + id
		add(parent, "root")
		sort.SliceStable(group, func(i, j int) bool { return group[i].Index < group[j].Index })
		for _, r := range group {
			child := entry(r)
			child.Title = strings.TrimSpace(fmt.Sprintf("%d · %s  %s", r.Index+1, r.Step, r.Agent))
			add(child, parent.key)
		}
	}
	for i, p := range treePrefixes(nodes) {
		rows[i].prefix = p
	}
	return rows
}
