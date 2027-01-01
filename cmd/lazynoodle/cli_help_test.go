package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIHelpAndPreferences(t *testing.T) {
	if os.Getenv("LN_TEST_CLI") == "1" {
		os.Args = append([]string{"lazynoodle"}, os.Args[3:]...)
		main()
		os.Exit(0)
	}
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("LAZYNOODLE_LANG", "")
	t.Setenv("LC_ALL", "en_US.UTF-8")
	t.Setenv("LN_TEST_CLI", "1")
	cli := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestCLIHelpAndPreferences$", "--"}, args...)...)
		cmd.Dir = dir
		b, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatal(args, e, string(b))
		}
		return string(b)
	}
	if out := cli("--help"); strings.Contains(out, "team-worker") || !strings.Contains(out, "-project-dir") {
		t.Fatal(out)
	}
	for _, name := range []string{"demo", "guide", "settings", "welcome", "doctor", "resume"} {
		out := cli(name, "--help")
		if !strings.Contains(out, "lazynoodle "+name) || strings.Contains(out, "-clean-merged") || strings.Contains(out, "-retry-once") || strings.Contains(out, "-project-dir") != (name == "doctor") {
			t.Fatal(out)
		}
	}
	for _, name := range []string{"templates", "adapter", "factory", "work", "verify", "init", "up", "check-update", "projects"} {
		for _, arg := range []string{"-h", "--help"} {
			if out := cli(name, arg); !strings.Contains(out, name) {
				t.Fatal(name, out)
			}
		}
	}
	folder := filepath.Join(dir, "lazynoodle")
	if err := os.MkdirAll(folder, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "defaults.toml"), []byte("language = 'zh'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if out := cli("guide"); !strings.Contains(out, "启动的调度器会停止") {
		t.Fatal(out)
	}
	if out := cli("demo"); !strings.Contains(out, "演示") {
		t.Fatal(out)
	}
	if out := cli("demo", "--lang", "en"); !strings.Contains(out, "Demo") {
		t.Fatal(out)
	}
}
