package tui

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func rawOutcome(path string) (status, info string) {
	f, e := os.Open(path)
	if e != nil {
		return
	}
	defer f.Close()
	// Bound refresh work, even for long sessions with large tool results.
	if st, e := f.Stat(); e == nil && st.Size() > 65536 {
		f.Seek(-65536, io.SeekEnd)
	}
	b, _ := io.ReadAll(io.LimitReader(f, 65536))
	for _, line := range strings.Split(string(b), "\n") {
		var x struct {
			Type, Message string
			Error         struct{ Message string }
			Item          struct{ Type, Text string }
		}
		if json.Unmarshal([]byte(line), &x) != nil {
			continue
		}
		switch x.Type {
		case "error":
			info = x.Message
			status = "failed"
		case "turn.failed":
			status = "failed"
			if x.Error.Message != "" {
				info = x.Error.Message
			}
		case "item.completed":
			if x.Item.Type == "agent_message" {
				info = x.Item.Text
			}
		case "turn.completed":
			status = "completed"
		}
	}
	info = strings.Join(strings.Fields(info), " ")
	return
}

func enrich(dir string, s *Session) {
	if s.ID == "" || s.ID == ".." || filepath.Base(s.ID) != s.ID {
		return
	}
	base := filepath.Join(dir, "sessions", s.ID)
	var sp struct{ Title, Provider, Model string }
	if b, e := os.ReadFile(filepath.Join(base, "spawn.json")); e == nil {
		json.Unmarshal(b, &sp)
	}
	if sp.Title != "" {
		s.DisplayName = strings.Join(strings.Fields(sp.Title), " ")
	}
	if s.Provider == "" {
		s.Provider = sp.Provider
	}
	if s.Model == "" {
		s.Model = sp.Model
	}
	if isActiveStatus(s.Status) {
		return
	}
	var meta Session
	if b, e := os.ReadFile(filepath.Join(base, "meta.json")); e == nil && json.Unmarshal(b, &meta) == nil {
		s.DurationSeconds = meta.DurationSeconds
		s.LastActivity = meta.LastActivity
	}
	if s.Provider == "codex" {
		status, info := rawOutcome(filepath.Join(base, "raw.ndjson"))
		if status == "failed" || (s.Status == "exited" && status != "") {
			s.Status = status
		}
		if info != "" {
			s.CurrentAction = info
		}
	}
}

func annotate(dir string, s *Snapshot, detail string) {
	for i := range s.Active {
		enrich(dir, &s.Active[i])
	}
	for i := range s.Recent {
		enrich(dir, &s.Recent[i])
	}
	for i := range s.Sessions {
		a := &s.Sessions[i]
		if a.ID != detail {
			continue
		}
		enrich(dir, a)
		if a.Status == "failed" && a.CurrentAction != "" {
			at := a.LastActivity
			if at.IsZero() {
				at = time.Now()
			}
			s.EventsBySession[a.ID] = append(s.EventsBySession[a.ID], EventLine{At: at, Label: tr("失败", "Failed"), Body: a.CurrentAction})
		}
	}
}
