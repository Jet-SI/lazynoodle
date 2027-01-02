package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"lazynoodle/tui"
)

func bootstrapWrite(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0700); err != nil {
		t.Fatal(err)
	}
}

func bootstrapFixture(t *testing.T, input string) (bootstrap, *bytes.Buffer) {
	t.Helper()
	root, bin := t.TempDir(), t.TempDir()
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"-c", "user.name=test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "seed"}} {
		cmd := exec.Command(git, args...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null")
		if out, e := cmd.CombinedOutput(); e != nil {
			t.Fatal(e, string(out))
		}
	}
	if err = os.Symlink(git, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)

	for _, name := range []string{"lsof", "codex", "claude", "agy", "noodle"} {
		bootstrapWrite(t, filepath.Join(bin, name), "#!/bin/sh\necho unexpected >> invoked\nexit 1\n")
	}
	out := new(bytes.Buffer)
	return bootstrap{root: root, en: true, in: bufio.NewReader(strings.NewReader(input)), out: out, timeout: 2 * time.Second,
		probe: func(string, int) (*tui.Client, error) { return nil, errors.New("offline") },
		board: func(context.Context, *tui.Client, connectionConfig) error {
			t.Fatal("unexpected dashboard")
			return nil
		}}, out
}

func TestBootstrapInit(t *testing.T) {
	b, out := bootstrapFixture(t, "是\ny\n")
	b.en = false
	if err := b.run(false); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"已创建", "noodle", "codex", "claude", "agy"} {
		if !strings.Contains(out.String(), s) {
			t.Fatal(out.String())
		}
	}
	if err := b.run(false); err == nil {
		t.Fatal("overwrite")
	}
	path := filepath.Join(b.root, ".noodle.toml")
	data, err := os.ReadFile(path)
	if err != nil || !strings.HasPrefix(string(data), manualHeader+bootstrapConfig) || !strings.Contains(string(data), `provider = "codex"`) || b.readiness(data) != nil {
		t.Fatal(string(data), err)
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0600 {
		t.Fatal(fi, err)
	}
	if _, err = os.Stat(filepath.Join(b.root, "invoked")); !os.IsNotExist(err) {
		t.Fatal("ran a tool")
	}
}

func TestBootstrapCancel(t *testing.T) {
	for _, input := range []string{"", "y", "\n", "no\n", "yes\nn\n"} {
		b, _ := bootstrapFixture(t, input)
		if err := b.run(true); err != nil {
			t.Fatal(err)
		}
		_, err := os.Stat(filepath.Join(b.root, ".noodle.toml"))
		if (err == nil) != strings.HasPrefix(input, "yes") {
			t.Fatal(input, err)
		}
		if _, err = os.Stat(filepath.Join(b.root, "invoked")); !os.IsNotExist(err) {
			t.Fatal("ran a tool")
		}
	}
}

func TestBootstrapOnline(t *testing.T) {
	b, out := bootstrapFixture(t, "")
	bootstrapWrite(t, filepath.Join(b.root, ".noodle.toml"), "mode='auto'\n[server]\nport=3123")
	dir := filepath.Join(b.root, ".noodle")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(dir, "noodle.lock")
	bootstrapWrite(t, lock, fmt.Sprint(os.Getpid()))
	if err := b.run(true); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatal(err)
	}
	b.probe = func(d string, p int) (*tui.Client, error) {
		if d != dir || p != 3123 {
			t.Fatal(d, p)
		}
		return &tui.Client{}, nil
	}
	attached := false
	b.board = func(context.Context, *tui.Client, connectionConfig) error { attached = true; return nil }
	if err := b.run(true); err != nil || !attached || strings.Contains(out.String(), "[y/N]") {
		t.Fatal(err, out)
	}
}

func TestBootstrapVersionDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		en           bool
		script, want string
	}{
		{true, "echo v0.1.5-jet.5", "v0.1.5-jet.5"},
		{false, "echo v0.1.5-jet.5", "检测到 Noodle v0.1.5-jet.5"},
		{true, "echo private-secret; exit 1", "noodle --version"},
		{false, "printf 'v0.1.5\\nprivate-secret'", "noodle --version"},
		{true, "printf 'v0.1.5\\033[31mprivate-secret'", "noodle --version"},
	} {
		b, _ := bootstrapFixture(t, "y\ny\n")
		b.en = tc.en
		bootstrapWrite(t, filepath.Join(os.Getenv("PATH"), "noodle"), "#!/bin/sh\nif [ \"$1\" = --version ]; then "+tc.script+"; exit 0; fi\necho started > invoked; exit 1\n")
		err := b.run(true)
		if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "private-secret") {
			t.Fatalf("%s: %v", tc.script, err)
		}
		if _, e := os.Stat(filepath.Join(b.root, "invoked")); !os.IsNotExist(e) {
			t.Fatal("unexpected start")
		}
	}
}

func TestBootstrapManaged(t *testing.T) {
	b, out := bootstrapFixture(t, "y\ny\n")
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(b.root, alias); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PWD", alias)
	bootstrapWrite(t, filepath.Join(os.Getenv("PATH"), "noodle"), `#!/bin/sh
[ "$PWD" = "$(pwd -P)" ] || exit 77
if [ "$1" = --version ]; then echo v0.1.5; exit 0; fi
[ "$#" = 1 ] && [ "$1" = start ] || exit 2
trap 'exit 0' INT
/bin/mkdir -p .noodle || exit 3
echo $$ > .noodle/noodle.lock
while :; do /bin/sleep 0.1; done
`)
	b.probe = func(string, int) (*tui.Client, error) { return &tui.Client{}, nil }
	boardErr := errors.New("board failure")
	b.board = func(context.Context, *tui.Client, connectionConfig) error {
		if err := b.startGuardTest(); err == nil {
			t.Fatal("missing startup guard")
		}
		return boardErr
	}
	if err := b.run(true); !errors.Is(err, boardErr) {
		t.Fatal(err, out)
	}
	data, err := os.ReadFile(filepath.Join(b.root, ".noodle", "noodle.lock"))
	var pid int
	if err != nil {
		t.Fatal(err)
	}
	if _, err = fmt.Sscan(string(data), &pid); err != nil || pid <= 0 || syscall.Kill(pid, 0) != syscall.ESRCH {
		t.Fatal("child still running", pid)
	}
}

func (b bootstrap) startGuardTest() error {
	f, err := os.Open(b.root)
	if err != nil {
		return err
	}
	defer f.Close()
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
}

func TestBootstrapFailure(t *testing.T) {
	for _, tc := range []struct{ script, want string }{{"exit 17", "exit status 17"}, {"trap 'exit 0' INT\nwhile :; do /bin/sleep 0.1; done", "timed out"}} {
		b, _ := bootstrapFixture(t, "y\ny\n")
		b.timeout = 500 * time.Millisecond
		bootstrapWrite(t, filepath.Join(os.Getenv("PATH"), "noodle"), "#!/bin/sh\nif [ $1 = --version ]; then echo v0.1.5; exit 0; fi\n"+tc.script+"\n")
		if err := b.run(true); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatal(err)
		}
	}
}

func TestBootstrapUnsafe(t *testing.T) {
	for _, name := range []string{".noodle.toml", ".noodle", ".noodle/noodle.lock", "mode", "syntax", "port", "local"} {
		t.Run(name, func(t *testing.T) {
			b, _ := bootstrapFixture(t, "yes\nyes\n")
			cfg := bootstrapConfig
			switch name {
			case "mode":
				cfg = "mode='auto'"
			case "syntax":
				cfg = "password = private-secret"
			case "port":
				cfg += "[server]\nport=70000"
			case "local":
				bootstrapWrite(t, filepath.Join(b.root, "noodle"), "#!/bin/sh\ntouch invoked\n")
				t.Setenv("PATH", b.root+":"+os.Getenv("PATH"))
			default:
				if strings.Contains(name, "/") {
					if err := os.Mkdir(filepath.Join(b.root, ".noodle"), 0700); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.Symlink(t.TempDir(), filepath.Join(b.root, name)); err != nil {
					t.Fatal(err)
				}
			}
			if name != ".noodle.toml" {
				bootstrapWrite(t, filepath.Join(b.root, ".noodle.toml"), cfg)
			}
			if err := b.run(true); err == nil || strings.Contains(err.Error(), "private-secret") {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(b.root, "invoked")); !os.IsNotExist(err) {
				t.Fatal("ran a tool")
			}
		})
	}
}

func TestBootstrapArgs(t *testing.T) {
	for _, args := range [][]string{nil, {"bad"}, {"up", "--lang", "other"}, {"init", "--v2"}, {"up", "--v2"}, {"up", "--v2=false"}, {"up", "--project-dir", "a", "--project-dir", "b"}, {"up", "extra"}} {
		if runBootstrap(args) == nil {
			t.Fatal(args)
		}
	}
}

// Run a competing change exactly when the wizard reads the startup answer.
type bootstrapAnswer func()

func (answer bootstrapAnswer) Read(p []byte) (int, error) {
	answer()
	return copy(p, "y\n"), io.EOF
}

func TestBootstrapRecheck(t *testing.T) {
	for _, change := range []string{"online", "config", "locked"} {
		t.Run(change, func(t *testing.T) {
			b, _ := bootstrapFixture(t, "")
			path := filepath.Join(b.root, ".noodle.toml")
			bootstrapWrite(t, path, bootstrapConfig)
			// Reach confirmation before simulating the concurrent change.
			for _, skill := range []string{"schedule", "execute"} {
				dir := filepath.Join(b.root, ".agents", "skills", skill)
				if err := os.MkdirAll(dir, 0700); err != nil {
					t.Fatal(err)
				}
				bootstrapWrite(t, filepath.Join(dir, "SKILL.md"), "fixture")
			}
			b.in = bufio.NewReader(bootstrapAnswer(func() {
				if change == "config" {
					bootstrapWrite(t, path, "mode='auto'")
					return
				}
				dir := filepath.Join(b.root, ".noodle")
				if err := os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
				f, err := os.Create(filepath.Join(dir, "noodle.lock"))
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { f.Close() })
				if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
					t.Fatal(err)
				}
			}))
			b.probe = func(string, int) (*tui.Client, error) {
				if change == "online" {
					return &tui.Client{}, nil
				}
				return nil, errors.New("unavailable")
			}
			attached := false
			b.board = func(context.Context, *tui.Client, connectionConfig) error { attached = true; return nil }
			err := b.run(true)
			if (err == nil) != (change == "online") || attached != (change == "online") {
				t.Fatal(err, attached)
			}
			if _, err = os.Stat(filepath.Join(b.root, "invoked")); !os.IsNotExist(err) {
				t.Fatal("ran a tool")
			}
		})
	}
}
