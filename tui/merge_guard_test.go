package tui

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"lazynoodle/loop"
)

func TestMergeRootPreflight(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	if rootMergeBlock(root) == "" {
		t.Fatal("missing checkout accepted")
	}
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.email=test@example.invalid", "-c", "user.name=Test"}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	git("init", "-qb", "main")
	put := func(s string) {
		if err := os.WriteFile(filepath.Join(root, "tracked"), []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put("base")
	git("add", "tracked")
	git("commit", "-qm", "initial")
	if err := os.WriteFile(filepath.Join(root, "untracked"), []byte("other"), 0600); err != nil {
		t.Fatal(err)
	}
	if why := rootMergeBlock(root); why != "" {
		t.Fatal(why)
	}
	dir := filepath.Join(root, ".noodle")
	w := NewWorkspace(Options{RuntimeDir: dir})
	w.width, w.height = 110, 30
	w.confirm = "merge"
	w.snapshot.PendingReviews = []loop.PendingReviewItem{{OrderID: "pending"}}
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("sent blocked merge") }))
	defer srv.Close()
	c := &Client{dir, "41", srv.URL, srv.Client(), jetReview}
	put("changed")
	for _, stage := range []bool{false, true} {
		if stage {
			git("add", "tracked")
		}
		auditTrees(dir, &w.snapshot)
		if w.snapshot.mergeBlock == "" || !strings.Contains(w.dialog(), tr("保留待审", "Review retained")) {
			t.Fatal(w.dialog())
		}
		if err := c.post(loop.ControlCommand{Action: "merge"}, "supervised"); err == nil {
			t.Fatal("dirty merge accepted")
		}
	}
	git("restore", "--staged", "tracked")
	put("base")
	auditTrees(dir, &w.snapshot)
	if w.snapshot.mergeBlock != "" {
		t.Fatal("warning after recovery")
	}
}
