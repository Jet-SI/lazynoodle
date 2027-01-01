package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const routeData = `{"version":1,"accounts":[
 {"name":"a","agent":"Codex","plan":"Plus","state":"in","limits":[{"title":"5h","used":20,"resets":null},{"title":"weekly","used":96,"resets":null}]},
 {"name":"b","agent":"Codex","plan":"Pro","state":"in","limits":[{"title":"weekly","used":40,"resets":null}]},
 {"name":"c","agent":"Claude Code","plan":"Pro","state":"in","limits":[{"title":"5h","used":10,"resets":null}]}
]}`

func routeFixture(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "routes.toml")
	snapshot := filepath.Join(dir, "accounts.json")
	var conf strings.Builder
	fmt.Fprintf(&conf, "snapshot=%q\n", snapshot)
	for _, id := range []string{"a", "b", "c"} {
		provider := "codex"
		if id == "c" {
			provider = "claude"
		}
		home := filepath.Join(dir, "profile "+id)
		if err := os.Mkdir(home, 0700); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&conf, "[[profiles]]\nname=%q\nprovider=%q\nhome=%q\n", id, provider, home)
	}
	bootstrapWrite(t, path, conf.String())
	bootstrapWrite(t, snapshot, routeData)
	return path, snapshot
}

func TestAccountRoutePreview(t *testing.T) {
	path, snapshot := routeFixture(t)
	var out bytes.Buffer
	check := func(want string, args ...string) {
		t.Helper()
		out.Reset()
		err := runAccountRoute(append([]string{"--config", path}, args...), &out)
		if want == "" {
			if err == nil || out.Len() != 0 || strings.Contains(err.Error(), filepath.Dir(path)) {
				t.Fatal(out.String(), err)
			}
		} else if err != nil || !strings.Contains(out.String(), want) {
			t.Fatal(out.String(), err)
		}
	}
	check("codex → b", "codex")
	check("claude → c", "claude")
	check("codex → a", "--account", "a", "codex")
	check("", "--account", "c", "codex")
	check("", "--account", "", "codex")
	check("", "--account", "absent", "codex")
	check("", "agy")
	check("", "codex", "exec")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	bootstrapWrite(t, path, string(raw)+"\n[pin]\ncodex='a'\n")
	check("codex → a", "codex")
	check("codex → b", "--account", "b", "codex")
	bootstrapWrite(t, snapshot, strings.Replace(routeData, "96", "100", 1))
	check("", "codex")
	old := time.Now().Add(-16 * time.Minute)
	if err := os.Chtimes(snapshot, old, old); err != nil {
		t.Fatal(err)
	}
	check("", "claude")
	bootstrapWrite(t, snapshot, routeData)
	bootstrapWrite(t, path, string(raw)+"\n[pin]\nunknown='b'\n")
	check("", "codex")
	bootstrapWrite(t, path, string(raw))
	if err := os.Chmod(path, 0666); err != nil {
		t.Fatal(err)
	}
	check("", "codex")
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	root, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = readRoutes(root, path); err == nil {
		t.Fatal("untrusted configuration")
	}
}

func TestRouteSubprocess(t *testing.T) {
	if os.Getenv("LAZYNOODLE_ROUTE_TEST") != "run" {
		return
	}
	i := slices.Index(os.Args, "--")
	if i < 0 || os.Args[i+1] != "route" {
		t.Fatal("route missing")
	}
	if err := runAccountRoute(os.Args[i+2:], os.Stdout); err != nil {
		t.Fatal(err)
	}
	t.Fatal("expected exec")
}

func TestManagedAccountRoute(t *testing.T) {
	path, snapshot := routeFixture(t)
	b, _ := bootstrapFixture(t, "")
	b.routes = path
	bin := os.Getenv("PATH")
	t.Setenv("PATH", bin+":/bin:/usr/bin")
	engine := filepath.Join(bin, "noodle")
	bootstrapWrite(t, engine, `#!/bin/sh
if [ "$1" = "--version" ]; then echo v0.1.5; exit; fi
printf '{"type":"stage_message","payload":%s}\n' "$9" >> "$LN_ROOT/.noodle/sessions/test/events.ndjson"
`)
	for _, name := range []string{"codex", "claude"} {
		bootstrapWrite(t, filepath.Join(bin, name), `#!/bin/sh
test -s "$LN_ROOT/.noodle/sessions/test/events.ndjson" || exit 51
test -z "$ANTHROPIC_API_KEY$OPENAI_API_KEY$LN_ROUTES" || exit 52
printf '%s|%s|%s|%s' "$CODEX_HOME" "$CLAUDE_CONFIG_DIR" "$#" "$2"
exit 19
`)
	}
	wt := filepath.Join(b.root, ".worktrees", "test")
	for _, d := range []string{wt, filepath.Join(b.root, ".noodle", "sessions", "test")} {
		if err := os.MkdirAll(d, 0700); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(engine, "start")
	cmd.Dir = b.root
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	clean, err := b.guard(cmd, []byte("mode='supervised'"))
	if err != nil {
		t.Fatal(err)
	}
	defer clean()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	wrapper := filepath.Join(bin, "router")
	bootstrapWrite(t, wrapper, `#!/bin/sh
exec "$TEST_EXE" -test.run '^TestRouteSubprocess$' -- "$@"
`)
	run := func(provider, want string) {
		t.Helper()
		var shim string
		for _, v := range cmd.Env {
			if strings.HasPrefix(v, "PATH=") {
				shim = filepath.Join(strings.Split(v[5:], ":")[0], provider)
			}
		}
		c := exec.Command(shim, "exec", "--model", "default", "--dangerously-bypass-approvals-and-sandbox", "a b")
		c.Dir = wt
		c.Env = append(slices.Clone(cmd.Env), "LN_ROUTE_BIN="+wrapper, "LAZYNOODLE_ROUTE_TEST=run", "TEST_EXE="+exe, "NOODLE_SESSION_ID=test", "NOODLE_WORKTREE="+wt, "PWD="+wt, "CODEX_HOME=old", "CLAUDE_CONFIG_DIR=old", "OPENAI_API_KEY=sentinel", "ANTHROPIC_API_KEY=sentinel")
		out, err := c.CombinedOutput()
		if want == "" {
			if err == nil || c.ProcessState.ExitCode() == 19 || !strings.Contains(string(out), "eligible") {
				t.Fatal(string(out), err)
			}
			return
		}
		if c.ProcessState.ExitCode() != 19 || string(out) != want+"|2|a b" {
			t.Fatal(string(out), err, want)
		}
	}
	home := filepath.Dir(path) + "/profile "
	run("codex", home+"b|")
	run("claude", "|"+home+"c")
	bootstrapWrite(t, snapshot, strings.Replace(routeData, "96", "10", 1))
	run("codex", home+"a|")
	bootstrapWrite(t, snapshot, strings.ReplaceAll(routeData, `"in"`, `"out"`))
	run("codex", "")
}

func TestAccountRouteJetWorker(t *testing.T) {
	path, snapshot := routeFixture(t)
	b, _ := bootstrapFixture(t, "")
	bin := os.Getenv("PATH")
	wt := filepath.Join(b.root, ".worktrees", "task")
	guards := filepath.Join(b.root, ".noodle", "bin")
	for _, dir := range []string{wt, guards} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"codex", "claude"} {
		bootstrapWrite(t, filepath.Join(guards, name), "#!/bin/sh\nexit 77\n")
		bootstrapWrite(t, filepath.Join(bin, name), `#!/bin/sh
printf '%s|%s|%s|%s' "$CODEX_HOME" "$CLAUDE_CONFIG_DIR" "$(command -v git)" "$1"
`)
	}
	bootstrapWrite(t, filepath.Join(guards, "git"), "#!/bin/sh\nexit 78\n")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	run := func(provider, want string, overrides ...string) {
		t.Helper()
		c := exec.Command(exe, "-test.run", "^TestRouteSubprocess$", "--", "route", "--config", path, "--exec", "--jet-worker", provider, "a b")
		c.Dir = wt
		c.Env = append([]string{"LAZYNOODLE_ROUTE_TEST=run", "PATH=" + guards + ":" + bin, "JET_ROOT=" + b.root, "JET_CODEX=" + filepath.Join(bin, "codex"), "JET_CLAUDE=" + filepath.Join(bin, "claude"), "NOODLE_WORKTREE=" + wt, "NOODLE_SESSION_ID=test", "NOODLE_PROVIDER=" + provider}, overrides...)
		out, err := c.CombinedOutput()
		if want == "" {
			if err == nil || c.ProcessState.ExitCode() != 1 {
				t.Fatalf("expected rejection: %s %v", out, err)
			}
		} else if err != nil || string(out) != want+"|"+filepath.Join(guards, "git")+"|a b" {
			t.Fatal(string(out), err)
		}
	}
	home := filepath.Dir(path) + "/profile "
	run("codex", home+"b|")
	run("claude", "|"+home+"c")
	run("codex", "", "JET_CODEX="+filepath.Join(guards, "codex"))
	run("codex", "", "JET_CODEX=")
	run("codex", "", "NOODLE_WORKTREE="+b.root)
	run("codex", "", "NOODLE_SESSION_ID=")
	run("codex", "", "NOODLE_PROVIDER=claude")
	bootstrapWrite(t, snapshot, strings.Replace(routeData, "96", "10", 1))
	run("codex", home+"a|")
}
