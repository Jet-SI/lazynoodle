package tui

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func retrySwitchBoard(t *testing.T) Workspace {
	t.Helper()
	w := recoveryFixture(t)
	w.client.review = jetReview
	w.available = map[string]bool{"codex": true, "claude": true, "agy": true}
	w.snapshot.History.Index = map[string]record{"session": {Body: "permission denied"}}
	w.runtimeDir = t.TempDir()
	t.Setenv("HOME", t.TempDir())
	if err := os.MkdirAll(filepath.Join(os.Getenv("HOME"), ".local", "state", "lazynoodle", "teams"), 0700); err != nil {
		t.Fatal(err)
	}
	return w
}

func TestRetrySwitch(t *testing.T) {
	w := retrySwitchBoard(t)
	s, err := storeFor(w.runtimeDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.save(w.team); err != nil {
		t.Fatal(err)
	}
	x := w.team.failedStep()
	original := x.Work.Prompt
	first := w.team.Steps[0]
	reviewer := x.Review.Agent
	if w.retrySuggestion() != "agy" || !strings.Contains(strings.Join(w.teamLines(), " "), tr("权限受限", "Permission denied")) {
		t.Fatal(w.teamLines())
	}
	w.teamKey(tea.KeyPressMsg{Code: 'r'})
	w.teamKey(tea.KeyPressMsg{Code: tea.KeyF7})
	w.syncTeam()
	if w.team.retryChoice != "agy" || !w.team.confirmRetry || w.team.Phase != halted || w.team.failedStep().Work.Agent != "codex" {
		t.Fatal("changed before confirmation or lost choice")
	}
	if !w.confirmRecovery() {
		t.Fatal("cannot confirm")
	}
	if err := s.change(w.team, halted); err != nil {
		t.Fatal(err)
	}
	w.team, err = s.load()
	if err != nil {
		t.Fatal(err)
	}
	old := providers
	defer func() { providers = old }()
	providers = []string{"claude", "codex"}
	if w.dispatchTeam() == nil {
		t.Fatal("missing dispatch")
	}
	x = &w.team.Steps[1]
	if x.Work.Agent != "agy" || x.model() != "default" || x.Work.Prompt != original || x.Review.Agent != reviewer || !reflect.DeepEqual(w.team.Steps[0], first) || w.team.RetryAgent != "" || !strings.HasSuffix(x.Work.ID, "-retry") || w.dispatchTeam() != nil {
		t.Fatal("unexpected retry", x)
	}
}

func TestRetrySwitchGuards(t *testing.T) {
	w := retrySwitchBoard(t)
	key := func(k rune) { w.teamKey(tea.KeyPressMsg{Code: k}) }
	key('r')
	key(tea.KeyF7)
	key(tea.KeyF7)
	if w.team.retryChoice != "" {
		t.Fatal("undo")
	}
	key(tea.KeyF7)
	key(tea.KeyEsc)
	if w.team.retryChoice != "" || w.team.confirmRetry {
		t.Fatal("cancel")
	}
	key('r')
	key(tea.KeyF7)
	w.client.review = managedReview
	if w.confirmRecovery() || w.team.Phase != halted || w.retrySuggestion() != "" {
		t.Fatal("managed review")
	}
	w.client.review = unknownReview
	if w.retrySuggestion() != "" {
		t.Fatal("unknown review")
	}
	w.client.review = jetReview
	key('r')
	key(tea.KeyF7)
	if !w.confirmRecovery() {
		t.Fatal("confirmation")
	}
	w.available["agy"] = false
	if w.dispatchTeam() != nil || w.team.Phase != halted || w.team.Failure == nil || w.team.failedStep().model() != "org/m" {
		t.Fatal("stale switch dispatched")
	}
}

func TestRetrySwitchStaleCheckpoint(t *testing.T) {
	w := retrySwitchBoard(t)
	s, err := storeFor(w.runtimeDir)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.save(w.team); err != nil {
		t.Fatal(err)
	}
	w.team.Phase, w.team.Problem = executing, ""
	for _, bad := range []string{"claude", "codex", "other"} {
		w.team.RetryAgent = bad
		if s.change(w.team, halted) == nil {
			t.Fatal(bad)
		}
	}
	w.team.RetryAgent = "agy"
	w.team.Steps[1].Work.Prompt += " changed"
	if s.change(w.team, halted) == nil {
		t.Fatal("stale prompt")
	}
}

func TestRetrySwitchPhone(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		for _, width := range []int{28, 34, 40, 60} {
			w := retrySwitchBoard(t)
			w.width, w.height = width, 16
			tap := func() { w.teamTouch(tea.MouseClickMsg{X: width * 5 / 8, Y: w.height - 1, Button: tea.MouseLeft}) }
			tap()
			if !w.team.confirmRetry || !strings.Contains(w.teamTouchFooter(), tr("改派", "Swap")) {
				t.Fatal(w.teamTouchFooter())
			}
			tap()
			if w.team.retryChoice != "agy" || !strings.Contains(w.teamTouchFooter(), tr("撤销", "Undo")) || !strings.Contains(w.teamScreen(), "agy") {
				t.Fatal(w.teamScreen())
			}
			tap()
			if w.team.retryChoice != "" || w.team.Phase != halted || w.team.Sending != "" {
				t.Fatal("touch dispatched")
			}
		}
	}
}
