package tui

import "slices"

// Keep only order-to-role bindings. Archive outcomes are recomputed, so a
// later merge or rejection does not leave a stale success counter behind.
type roleBinding struct{ Order, Role string }

func (t *teamRun) rememberRoles() []roleBinding {
	var recent []roleBinding
	for i, x := range t.Steps {
		if x.Work.Sent {
			recent = append(recent, roleBinding{x.Work.ID, x.Role})
		}
		for _, round := range x.Rounds {
			recent = append(recent, roleBinding{round.Work.ID, x.Role})
		}
		if t.Factory != nil && t.Factory.Routes[i].Source != nil {
			recent = append(recent, roleBinding{t.Factory.Routes[i].Source.Work.ID, x.Role})
		}
	}
	recent = append(recent, t.Roles...)
	return recent[:min(128, len(recent))]
}

func (t *teamRun) projectSamples(s Snapshot) Snapshot {
	if len(t.Roles) == 0 {
		return s
	}
	roles := make(map[string]string, len(t.Roles))
	for _, m := range t.Roles {
		roles[m.Order] = m.Role
	}
	s.History.Records = slices.Clone(s.History.Records)
	for i, r := range s.History.Records {
		if role := roles[r.Order]; role != "" && r.Index == 0 {
			s.History.Records[i].Step = role
		}
	}
	return s
}

func (t *teamRun) reviewMatches(order, session, provider string) bool {
	if t == nil || t.Factory == nil {
		return true
	}
	for _, x := range t.Steps {
		if x.Work.ID == order {
			return session != "" && session == x.WorkSession && provider == x.Work.Agent && x.ReviewSession != "" && x.ReviewSession != session && x.ReviewedBy == x.Review.Agent && provider != x.ReviewedBy
		}
	}
	return true
}
