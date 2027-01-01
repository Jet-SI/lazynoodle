package tui

import (
	"lazynoodle/loop"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDispatchRequiresVerifiedScheduler(t *testing.T) {
	dir := t.TempDir()
	c := supervisedClient(t, dir)
	c.review = unknownReview
	c.MarkManaged(17)
	for _, action := range []string{"enqueue", "requeue", "request-changes", "resume", "edit-item", "steer", "skip"} {
		cmd := loop.ControlCommand{Action: action}
		if c.post(cmd, "supervised") == nil {
			t.Fatal(action, "unverified scheduler")
		}
		if sendControlCmd(dir, time.Now, nil, cmd)().(controlResultMsg).err == nil {
			t.Fatal(action, "file fallback")
		}
	}
	c.MarkManaged(41)
	cmd := loop.ControlCommand{ID: "t", Action: "enqueue"}
	if c.post(cmd, "auto") == nil {
		t.Fatal("mode changed")
	}
	if _, e := os.Stat(filepath.Join(dir, "control.ndjson")); !os.IsNotExist(e) {
		t.Fatal("command leaked")
	}
	if e := c.post(cmd, "supervised"); e != nil {
		t.Fatal(e)
	}
}

func TestRecentBootstrapFailure(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(dir, "loop-events.ndjson")
	for _, tc := range []struct {
		events string
		want   bool
	}{
		{"{\"type\":\"bootstrap.exhausted\",\"at\":\"2027-01-01T11:59:58Z\"}\n", true},
		{"{\"type\":\"bootstrap.exhausted\",\"at\":\"2027-01-01T10:00:00Z\"}\n", false},
		{"{\"type\":\"bootstrap.exhausted\",\"at\":\"2027-01-01T11:59:58Z\"}\n{\"type\":\"bootstrap.completed\"}\n", false},
	} {
		if e := os.WriteFile(path, []byte(tc.events), 0600); e != nil {
			t.Fatal(e)
		}
		if (dispatchFailure(dir, now) != "") != tc.want {
			t.Fatal(tc.events)
		}
	}
}

func TestFailedReviewRegistration(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(dir, "sessions", "job")
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "stderr.log"), []byte("Cannot register manual review. Worker not started."), 0600); err != nil {
		t.Fatal(err)
	}
	log := `{"type":"stage.failed","at":"2027-01-01T11:59:55Z","payload":{"session_id":"job"}}
{"type":"schedule.completed","at":"2027-01-01T11:59:56Z"}`
	if err := os.WriteFile(filepath.Join(dir, "loop-events.ndjson"), []byte(log), 0600); err != nil {
		t.Fatal(err)
	}
	if dispatchFailure(dir, now) == "" {
		t.Fatal("missed failed hold")
	}
}
