package tui

func historicalIssues(s Snapshot) []record {
	var rows []record
	skip, seen := map[string]bool{}, map[string]bool{}
	for _, id := range s.ActiveOrderIDs {
		skip[id] = true
	}
	for _, r := range s.PendingReviews {
		skip[r.OrderID] = true
	}
	for _, v := range s.Active {
		seen[v.ID] = true
	}
	for _, r := range s.History.Records {
		if seen[r.ID] || r.ID == "" {
			continue
		}
		seen[r.ID] = true
		if skip[r.Order] || isActiveStatus(r.State) || r.Decision != "" {
			continue
		}
		e := s.History.events.terminal[r.Order]
		failed := r.State == "failed"
		if e.session == r.ID {
			if e.rejected {
				continue
			}
			failed = e.failed
		}
		if !failed && !blockedWriteReport(r) {
			continue
		}
		if live, ok := failedOrder(s, r.Order); ok && live.session == r.ID {
			continue
		}
		rows = append(rows, r)
		if len(rows) == 20 {
			break
		}
	}
	return rows
}
