package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func doctorFile(t *testing.T, path, data string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), mode); err != nil {
		t.Fatal(err)
	}
}

func doctorFixture(t *testing.T) string {
	t.Helper()
	root, bin := t.TempDir(), t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("DOCTOR_MARKER", filepath.Join(root, "executed"))
	for _, name := range []string{"git", "lsof", "noodle"} {
		doctorFile(t, filepath.Join(bin, name), "#!/bin/sh\n: > \"$DOCTOR_MARKER\"\n", 0755)
	}
	t.Cleanup(func() {
		if _, err := os.Stat(filepath.Join(root, "executed")); !os.IsNotExist(err) {
			t.Error("doctor executed a command")
		}
	})
	return root
}

func TestDoctorLocalWorktree(t *testing.T) {
	root := doctorFixture(t)
	doctorFile(t, filepath.Join(root, ".git"), "gitdir: ../private\n", 0644)
	for _, name := range []string{"codex", "claude", "agy"} {
		doctorFile(t, filepath.Join(os.Getenv("PATH"), name), "#!/bin/sh\n: > \"$DOCTOR_MARKER\"\n", 0755)
	}
	doctorFile(t, filepath.Join(root, "private script"), "#!/bin/sh\n: > \"$DOCTOR_MARKER\"\n", 0755)
	doctorFile(t, filepath.Join(root, ".noodle.toml"), `mode = "supervised"
token = "private"
[adapters.backlog.scripts]
sync = "./private script"
add = "`+filepath.Join(os.Getenv("PATH"), "git")+` --private"
`, 0600)
	for _, en := range []bool{true, false} {
		lines, ok := doctorLocal(root, en)
		out := strings.Join(lines, "\n")
		status := "[通过]"
		if en {
			status = "[OK]"
		}
		if !ok || strings.Contains(out, "private") || strings.Count(out, status) != 11 ||
			strings.Index(out, "scripts.add") >= strings.Index(out, "scripts.sync") {
			t.Fatal(out)
		}
		for _, name := range []string{"git", "lsof", "noodle", "codex", "claude", "agy"} {
			if !strings.Contains(out, filepath.Join(os.Getenv("PATH"), name)) {
				t.Errorf("missing path for %s in %s", name, out)
			}
		}
	}
}

func TestDoctorLocalWarnings(t *testing.T) {
	root := doctorFixture(t)
	if err := os.Mkdir(filepath.Join(root, ".git"), 0755); err != nil {
		t.Fatal(err)
	}
	doctorFile(t, filepath.Join(root, ".noodle.toml"), `mode = "private"
[adapters.backlog.scripts]
sync = "gh issue list --private"
`, 0600)
	for _, en := range []bool{true, false} {
		lines, ok := doctorLocal(root, en)
		out := strings.Join(lines, "\n")
		warn := "[警告] "
		if en {
			warn = "[WARN] "
		}
		if !ok || strings.Contains(out, "private") {
			t.Fatal(out)
		}
		for _, key := range []string{"codex", "claude", "agy", "mode", "adapters.backlog.scripts.sync"} {
			if !strings.Contains(out, warn+key) {
				t.Errorf("missing warning for %s in %s", key, out)
			}
		}
	}
}

func TestDoctorLocalErrors(t *testing.T) {
	const prefix = "mode = \"supervised\"\n[adapters.backlog.scripts]\nsync = "
	for _, tc := range []struct{ name, config, key string }{
		{"missing git marker", "", ".git"},
		{"missing config", "", ".noodle.toml"},
		{"malformed", "token = private", ".noodle.toml"},
		{"wrong type", prefix + "123", ".noodle.toml"},
		{"bad port type", "[server]\nport = 'private'", ".noodle.toml"},
		{"invalid port", "[server]\nport = 65536", ".noodle.toml"},
		{"invalid provider", "[routing.defaults]\nprovider = 42", ".noodle.toml"},
		{"missing script", prefix + `"./private-missing"`, "adapters.backlog.scripts.sync"},
		{"empty script", prefix + `""`, "adapters.backlog.scripts.sync"},
		{"directory", prefix + `"."`, "adapters.backlog.scripts.sync"},
		{"no execute bit", prefix + `"private"`, "adapters.backlog.scripts.sync"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := doctorFixture(t)
			if tc.key != ".git" {
				doctorFile(t, filepath.Join(root, ".git"), "gitdir: ../private", 0644)
			}
			if tc.config != "" {
				doctorFile(t, filepath.Join(root, ".noodle.toml"), tc.config, 0600)
			}
			doctorFile(t, filepath.Join(root, "private"), "", 0644)
			lines, ok := doctorLocal(root, true)
			out := strings.Join(lines, "\n")
			if ok || !strings.Contains(out, "[ERROR] "+tc.key) || strings.Contains(out, "private") {
				t.Fatal(out)
			}
		})
	}
}

func TestDoctorLocalMissingTools(t *testing.T) {
	root := doctorFixture(t)
	t.Setenv("PATH", t.TempDir())
	doctorFile(t, filepath.Join(root, ".git"), "gitdir: ../private", 0644)
	doctorFile(t, filepath.Join(root, ".noodle.toml"), `mode = "supervised"`, 0600)
	lines, ok := doctorLocal(root, false)
	out := strings.Join(lines, "\n")
	if ok || !strings.Contains(out, "[警告] adapters.backlog.scripts") {
		t.Fatal(out)
	}
	for _, name := range []string{"git", "lsof", "noodle"} {
		if !strings.Contains(out, "[错误] "+name) {
			t.Fatal(out)
		}
	}
}

func TestDoctorOnboarding(t *testing.T) {
	root := doctorFixture(t)
	doctorFile(t, filepath.Join(root, ".git"), "gitdir: ../example", 0644)
	for _, en := range []bool{false, true} {
		lines, ok := projectChecks(root, en)
		if ok || !strings.Contains(strings.Join(lines, " "), "lazynoodle init") {
			t.Fatal(lines)
		}
	}
	cfg := filepath.Join(root, ".noodle.toml")
	doctorFile(t, cfg, "[server]\nenabled=false\n", 0600)
	lines, _ := doctorLocal(root, true)
	if !strings.Contains(strings.Join(lines, " "), "[WARN] server.enabled") {
		t.Fatal(lines)
	}
	doctorFile(t, filepath.Join(root, "noodle"), "#!/bin/sh\nexit 1", 0755)
	t.Setenv("PATH", root+":"+os.Getenv("PATH"))
	lines, ok := doctorLocal(root, true)
	if ok || !strings.Contains(strings.Join(lines, " "), "[ERROR] noodle") {
		t.Fatal(lines)
	}
}

func TestPreflightBeforeStartPrompt(t *testing.T) {
	b, out := bootstrapFixture(t, "y\n")
	bootstrapWrite(t, filepath.Join(b.root, ".noodle.toml"), bootstrapConfig)
	err := b.run(true)
	if err == nil || !strings.Contains(err.Error(), "schedule/SKILL.md") || strings.Contains(out.String(), "Start?") {
		t.Fatal(err, out)
	}
}
