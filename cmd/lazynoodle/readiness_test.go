package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestSetupDelivery(t *testing.T) {
	for _, rule := range []string{"", ".worktrees/\n", ".worktrees\n"} {
		t.Run(rule, func(t *testing.T) {
			b, _ := bootstrapFixture(t, "y\n")
			if err := b.run(false); err != nil {
				t.Fatal(err)
			}
			p := filepath.Join(b.root, ".git", "info", "exclude")
			if rule != "" {
				// Simulate an existing ignore rule, including a directory that doesn't yet exist.
				bootstrapWrite(t, p, rule)
			}
			if err := b.prepareGit(); err != nil {
				t.Fatal(err)
			}
			first, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			if err = b.prepareGit(); err != nil {
				t.Fatal(err)
			}
			second, err := os.ReadFile(p)
			if err != nil || string(first) != string(second) || strings.Count(string(second), ".worktrees") != 1 {
				t.Fatal(string(second), err)
			}
			if _, err = os.Stat(filepath.Join(b.root, ".gitignore")); !os.IsNotExist(err) {
				t.Fatal("tracked ignore file changed")
			}
			bootstrapWrite(t, filepath.Join(b.root, "unrelated"), "keep")
			if err = b.prepareGit(); err == nil {
				t.Fatal("dirty checkout accepted")
			}
		})
	}
}

func TestReadinessAndProviderFallback(t *testing.T) {
	b, _ := bootstrapFixture(t, "y\n")
	if err := os.Remove(b.tool("codex")); err != nil {
		t.Fatal(err)
	}
	if err := b.run(false); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(b.root, ".noodle.toml"))
	if err != nil || !strings.Contains(string(data), `provider = "claude"`) || b.readiness(data) != nil {
		t.Fatal(string(data), err)
	}
	if err = os.Remove(b.tool("claude")); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(b.root, ".noodle", "skills", "schedule", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	lines, ok := projectChecks(b.root, true)
	out := strings.Join(lines, "\n")
	if ok || !strings.Contains(out, "routing.defaults.provider") || !strings.Contains(out, "schedule/SKILL.md") {
		t.Fatal(out)
	}
}

func TestSetupRefusesLinkedSkills(t *testing.T) {
	b, _ := bootstrapFixture(t, "y\n")
	target := t.TempDir()
	if e := os.Symlink(target, filepath.Join(b.root, ".noodle")); e != nil {
		t.Fatal(e)
	}
	if b.run(false) == nil {
		t.Fatal("accepted linked runtime")
	}
	if files, e := os.ReadDir(target); e != nil || len(files) != 0 {
		t.Fatal(files, e)
	}
}

func TestReviewGuardHoldsBeforeWorker(t *testing.T) {
	for _, fail := range []bool{false, true} {
		dir := t.TempDir()
		root, e := filepath.EvalSymlinks(dir)
		if e != nil {
			t.Fatal(e)
		}
		wt := filepath.Join(root, ".worktrees", "job")
		sessions := filepath.Join(root, ".noodle", "sessions", "test")
		for _, path := range []string{wt, sessions} {
			if e = os.MkdirAll(path, 0700); e != nil {
				t.Fatal(e)
			}
		}
		shim := filepath.Join(root, "codex")
		bootstrapWrite(t, shim, reviewShim)
		engine := filepath.Join(root, "engine")
		bootstrapWrite(t, engine, `#!/bin/sh
[ "$FAIL" = false ] || exit 45
printf '{"type":"stage_message","payload":%s}\n' "$9" >> "$LN_ROOT/.noodle/sessions/test/events.ndjson"
`)
		cli := filepath.Join(root, "worker")
		bootstrapWrite(t, cli, `#!/bin/sh
test -s "$LN_ROOT/.noodle/sessions/test/events.ndjson" || exit 46
printf '%s' "$*" > called
exit 17
`)
		cmd := exec.Command(shim, "exec", "--dangerously-bypass-approvals-and-sandbox", "--model", "default", "--json")
		cmd.Dir = wt
		cmd.Env = []string{"PATH=/bin:/usr/bin", "LN_PATH=/bin:/usr/bin", "PWD=" + wt, "NOODLE_WORKTREE=" + wt, "NOODLE_SESSION_ID=test", "LN_CODEX=" + cli, "LN_ROOT=" + root, "LN_ENGINE=" + engine, "FAIL=" + strconv.FormatBool(fail)}
		out, e := cmd.CombinedOutput()
		if e == nil {
			t.Fatal("lost failure", string(out))
		}
		data, e := os.ReadFile(filepath.Join(wt, "called"))
		if fail && !os.IsNotExist(e) || !fail && (e != nil || string(data) != "exec --json") {
			t.Fatal(fail, e, string(data), string(out))
		}
	}
}
