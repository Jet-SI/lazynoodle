package tui

import (
	"fmt"
	"regexp"
	"strings"
)

var teamOrder = regexp.MustCompile(`^(lnw?-[a-z0-9]{13,16})(?:-([1-6])((?:-retry)?(?:-r[12])?)(-check)?)?$`)

func groupKey(r row) string {
	if m := teamOrder.FindStringSubmatch(r.Order); m != nil {
		return m[1]
	}
	return nonEmpty(r.Order, r.ID)
}
func (w Workspace) historyGroups(rows []row) []row {
	groups := map[string][]row{}
	var keys []string
	for _, r := range rows {
		id := groupKey(r)
		if len(groups[id]) == 0 {
			keys = append(keys, id)
		}
		groups[id] = append(groups[id], r)
	}
	var out []row
	for _, id := range keys {
		list := groups[id]
		if len(list) < 2 {
			out = append(out, list[0])
			continue
		}
		r := list[0]
		r.key = "group:" + id
		r.group = id
		title := r.Title
		for _, t := range []*teamRun{w.team, w.lastTeam} {
			if t != nil && t.Plan.ID == id {
				title = one(t.Goal)
				break
			}
		}
		if teamOrder.MatchString(id) && title == r.Title {
			title = tr("团队 · ", "Team · ") + title
		}
		mark := "▸ "
		if w.expanded[id] {
			mark = "▾ "
		}
		r.Title = fmt.Sprintf("%s%d · %s", mark, len(list), title)
		r.ID = ""
		r.Tree = ""
		r.path = ""
		r.audit = delivery{}
		r.Decision = ""
		r.Agent = ""
		r.State = "group"
		var details []string
		for _, x := range list {
			details = append(details, x.Agent+" · "+one(x.Title))
			if x.State == "failed" || x.State == "error" {
				details = append(details, one(x.Body))
			}
			if x.State == "failed" || x.Decision == "rejected" {
				r.State = "failed"
			}
		}
		r.Body = strings.Join(details, "\n")
		out = append(out, r)
		if w.expanded[id] {
			for _, x := range list {
				x.prefix = "  "
				out = append(out, x)
			}
		}
	}
	return out
}
