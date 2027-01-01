package tui

import (
	tea "charm.land/bubbletea/v2"
	"encoding/json"
	"github.com/charmbracelet/x/ansi"
	"lazynoodle/internal/acceptance"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func workFixture(t *testing.T) (string, runStore, workSpec) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	dir := filepath.Join(root, ".noodle")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	s, err := storeFor(dir)
	if err != nil {
		t.Fatal(err)
	}
	var a workSpec
	if err = json.Unmarshal([]byte(workExample), &a); err != nil {
		t.Fatal(err)
	}
	return root, s, a
}
func TestWorkLifecycle(t *testing.T) {
	root, s, a := workFixture(t)
	d, err := s.add(root, a)
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.tickets()
	if err != nil || len(list) != 1 {
		t.Fatal(err, list)
	}
	run := list[0]
	run.Phase = executing
	run.Scheduler = "123"
	if err = s.change(run, proposed); err != nil {
		t.Fatal(err)
	}
	x := &run.Steps[0]
	board := supervisedBoard()
	if run.next(board) != &x.Work || !strings.Contains(x.Work.Prompt, a.Criteria[0]) {
		t.Fatal(x)
	}
	x.Work.Sent = true
	x.Head = "abc"
	x.Review.Sent = true
	x.Review.Done = true
	board.History.Index = map[string]record{"r": {Body: `{"head":"abc","verdict":"changes","summary":"fix"}`}}
	for i := range 2 {
		x.Work.Sent = true
		x.Head = "abc"
		x.Review.Sent = true
		x.Review.Done = true
		report := board.History.Index["r"]
		report.Agent = a.Reviewer
		report.Order = x.Review.ID
		board.History.Index["r"] = report
		board.History.events.terminal[x.Review.ID] = terminalEvent{session: "r"}
		run.assess(board, x, true)
		if i == 0 && len(x.Rounds) != 1 {
			t.Fatal(x)
		}
	}
	if run.Phase != halted || len(x.Rounds) != 1 {
		t.Fatal(run)
	}
	if err = s.save(run); err != nil {
		t.Fatal(err)
	}
	if _, err = managedOrder(root, d.Plan.ID+"-1"); err == nil {
		t.Fatal("superseded")
	}
	if _, err = managedOrder(root, x.Work.ID); err != nil {
		t.Fatal(err)
	}
	d.Phase = executing
	d.Scheduler = "123"
	if s.change(d, proposed) == nil {
		t.Fatal("replayed")
	}
	next := newTeam("other")
	next.Phase = planning
	if err = s.change(next, proposed); err != nil {
		t.Fatal(err)
	}
	got, err := s.readTicket(d.Plan.ID)
	if err != nil || got.Phase != halted || len(got.Steps[0].Rounds) != 1 {
		t.Fatal(got, err)
	}
}
func TestWorkLimits(t *testing.T) {
	root, s, a := workFixture(t)
	for _, edit := range []func(*workSpec){func(v *workSpec) { v.Worker = v.Reviewer }, func(v *workSpec) { v.Scope = []string{"../src"} }, func(v *workSpec) { v.Checks = []string{"unknown"} }, func(v *workSpec) { v.Attempts = 4 }} {
		b := a
		edit(&b)
		if _, err := s.add(root, b); err == nil {
			t.Fatal(b)
		}
	}
	if _, err := a.policy(&acceptance.Profile{Allow: []string{"src/"}}); err == nil {
		t.Fatal("widened")
	}
	d, err := s.add(root, a)
	if err != nil {
		t.Fatal(err)
	}
	d.Started = time.Now().Add(-time.Hour)
	d.Phase = executing
	w := NewWorkspace(Options{RuntimeDir: filepath.Join(root, ".noodle")})
	w.client = &Client{review: jetReview}
	w.team = d
	w.snapshot = supervisedBoard()
	if w.dispatchTeam() != nil || d.Phase != halted || d.Steps[0].Work.Sent {
		t.Fatal("expired")
	}
}
func TestWorkPoolScreens(t *testing.T) {
	root, s, a := workFixture(t)
	a.Goal = strings.Repeat("中文长标题", 12)
	if _, err := s.add(root, a); err != nil {
		t.Fatal(err)
	}
	for _, size := range [][2]int{{28, 10}, {39, 24}, {58, 42}, {120, 35}} {
		w := NewWorkspace(Options{RuntimeDir: filepath.Join(root, ".noodle")})
		w.width, w.height = size[0], size[1]
		w.rebuild()
		for _, key := range []rune{'b', tea.KeyEnter, 'y'} {
			next, _ := w.Update(tea.KeyPressMsg{Code: key})
			w = next.(Workspace)
			if w.pool == nil || len(w.pool.items) != 1 || w.team != nil {
				t.Fatal(key, w.pool)
			}
			lines := strings.Split(ansi.Strip(w.screen()), "\n")
			if len(lines) != w.height {
				t.Fatal(size, len(lines))
			}
			for _, line := range lines {
				if ansi.StringWidth(line) > w.width {
					t.Fatal(size, line)
				}
			}
		}
	}
}

func TestTicketEditorDoesNotSend(t *testing.T) {
	root, s, _ := workFixture(t)
	w := NewWorkspace(Options{RuntimeDir: filepath.Join(root, ".noodle")})
	w.width, w.height = 28, 10
	w.EnableStudio()
	w.rebuild()
	send := func(m tea.Msg) {
		t.Helper()
		next, _ := w.Update(m)
		w = next.(Workspace)
		for _, line := range strings.Split(ansi.Strip(w.screen()), "\n") {
			if ansi.StringWidth(line) > w.width {
				t.Fatal("overflow", line)
			}
		}
	}
	send(tea.KeyPressMsg{Code: 'b'})
	send(tea.KeyPressMsg{Code: 'n'})
	if w.pool == nil || w.pool.editor == nil {
		t.Fatal("editor unavailable")
	}
	for _, v := range []string{"测试建单", "tui/, README.md", "测试通过", "", "", "", "", "", ""} {
		if v != "" {
			send(tea.PasteMsg{Content: v})
		}
		send(tea.KeyPressMsg{Code: tea.KeyEnter})
	}
	list, err := s.tickets()
	if err != nil || len(list) != 1 || list[0].Phase != preview || len(list[0].Ticket.Scope) != 2 || list[0].Steps[0].Work.Sent {
		t.Fatal(list, err)
	}
	if active, err := s.load(); err != nil || active != nil {
		t.Fatal("saved draft started")
	}
}

func TestTicketReviewerIdentity(t *testing.T) {
	for _, tc := range []struct {
		provider, session, order string
		pass                     bool
	}{
		{"claude", "review", "expected", true},
		{"codex", "review", "expected", false},
		{"claude", "worker", "expected", false},
		{"claude", "review", "other", false},
		{"", "review", "expected", false},
	} {
		root, s, a := workFixture(t)
		d, err := s.add(root, a)
		if err != nil {
			t.Fatal(err)
		}
		x := &d.Steps[0]
		d.Phase = executing
		x.Review.Done = true
		x.Review.Sent = true
		x.Head = "abc"
		x.WorkSession = "worker"
		b := supervisedBoard()
		b.History.events.terminal[x.Review.ID] = terminalEvent{session: tc.session}
		order := tc.order
		if order == "expected" {
			order = x.Review.ID
		}
		b.History.Index = map[string]record{tc.session: {Order: order, Agent: tc.provider, Body: `{"head":"abc","verdict":"pass","summary":"ok"}`}}
		d.assess(b, x, true)
		if (x.Verdict.Result == "pass") != tc.pass || (!tc.pass && d.Phase != halted) {
			t.Fatal(tc, x.Verdict)
		}
	}
}
func TestTicketCheckpointWriteFailure(t *testing.T) {
	root, s, a := workFixture(t)
	d, err := s.add(root, a)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(s.path, 0700); err != nil {
		t.Fatal(err)
	}
	d.Phase = executing
	d.Started = time.Now()
	if err = s.save(d); err == nil {
		t.Fatal("expected rename failure")
	}
	if err = os.Remove(s.path); err != nil {
		t.Fatal(err)
	}
	got, err := s.readTicket(d.Plan.ID)
	if err != nil || got.Phase != preview || !got.Started.IsZero() {
		t.Fatal(got, err)
	}
}
func TestTicketManagedRouting(t *testing.T) {
	root, s, a := workFixture(t)
	for _, review := range []bool{true, false} {
		spec := a
		if review {
			spec.Reviewer = "agy"
		} else {
			spec.Worker = "agy"
		}
		d, err := s.add(root, spec)
		if err != nil {
			t.Fatal(err)
		}
		w := NewWorkspace(Options{RuntimeDir: filepath.Join(root, ".noodle")})
		w.client = &Client{review: managedReview, pid: "123"}
		w.snapshot = supervisedBoard()
		w.pool = &workPanel{detail: true, items: []*teamRun{d}}
		w.width = 120
		w.height = 40
		w.pool.offset = 100
		w.workKey("y")
		if w.pool == nil || w.pool.note == "" || w.team != nil || d.Phase != preview {
			t.Fatal("invalid managed route accepted")
		}
		w.client.review = jetReview
		if err = w.client.checkRouting(&spec); err != nil {
			t.Fatal(err)
		}
	}
}
func TestTicketPolicyAtDispatch(t *testing.T) {
	root, s, a := workFixture(t)
	d, err := s.add(root, a)
	if err != nil {
		t.Fatal(err)
	}
	d.Phase = executing
	d.Scheduler = "test"
	if err = s.change(d, proposed); err != nil {
		t.Fatal(err)
	}
	w := NewWorkspace(Options{RuntimeDir: filepath.Join(root, ".noodle")})
	w.team = d
	w.snapshot = supervisedBoard()
	w.client = &Client{review: jetReview}
	cmd := w.dispatchTeam()
	if cmd == nil {
		t.Fatal("expected dispatch command")
	}
	path, err := ContractPath(root)
	if err != nil {
		t.Fatal(err)
	}
	if err = acceptance.Init(path); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte("version=1\nallow=['other/']\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if cmd().(teamAck).err == nil {
		t.Fatal("policy not checked at send")
	}
	w.team, err = s.load()
	if err != nil {
		t.Fatal(err)
	}
	if w.dispatchTeam() != nil || w.team.Phase != halted || w.team.Steps[0].Work.Sent {
		t.Fatal("policy not checked at admission")
	}
}
