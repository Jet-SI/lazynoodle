// Package acceptance stores local review policies and the latest result per order.
package acceptance

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/BurntSushi/toml"
)

const Example = `version = 1
# Empty allows any changed file. A trailing slash denotes a directory.
allow = []
# Uncomment only for a trusted project. Each command runs in a fresh temporary checkout.
# [[checks]]
# name = "Go tests"
# argv = ["go", "test", "./..."]
# timeout_seconds = 120
`

type Check struct {
	Name    string
	Argv    []string
	Timeout int `toml:"timeout_seconds"`
}
type Profile struct {
	Version int
	Allow   []string
	Checks  []Check
	Digest  string `toml:"-"`
}

func digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

func Path(config, root string) (string, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(config) {
		return "", errors.New("expected absolute config path")
	}
	return filepath.Join(config, "verification", digest([]byte(root)), "contract.toml"), nil
}

func Init(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(Example)
	return errors.Join(err, f.Close())
}

// A missing profile is opt-out. Broken links and malformed files fail closed.
func Load(path string) (*Profile, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 64<<10 {
		return nil, errors.New("invalid contract file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var p Profile
	meta, err := toml.Decode(string(data), &p)
	if err != nil {
		return nil, err
	}
	if len(meta.Undecoded()) != 0 || p.Version != 1 {
		return nil, errors.New("unknown contract keys or version")
	}
	for _, s := range p.Allow {
		name := strings.TrimSuffix(s, "/")
		if !filepath.IsLocal(name) || filepath.Clean(name) != name || name == "." {
			return nil, fmt.Errorf("invalid allowed path %q", s)
		}
	}
	for _, c := range p.Checks {
		if strings.TrimSpace(c.Name) == "" || len(c.Argv) == 0 || c.Argv[0] == "" || c.Timeout < 1 || c.Timeout > 3600 {
			return nil, errors.New("check requires name, argv and timeout_seconds (1–3600)")
		}
	}
	p.Digest = digest(data)
	return &p, nil
}

func (p Profile) Allows(file string) bool {
	for _, s := range p.Allow {
		if s == file || strings.HasSuffix(s, "/") && strings.HasPrefix(file, s) {
			return true
		}
	}
	return len(p.Allow) == 0
}

type Identity struct {
	Isolation                                   int
	Order, Session                              string
	Stage                                       int
	Tree, Branch, BaseRef, Base, Head, Contract string
}
type Evidence struct {
	CandidateTree string
	Finished      time.Time
	Identity
	At      time.Time
	State   string
	Passed  []string
	Problem string
}

func resultPath(path, order string) string {
	return filepath.Join(filepath.Dir(path), digest([]byte(order))+".json")
}

func Save(path string, e Evidence) error {
	return writeResult(resultPath(path, e.Order), e)
}

func writeResult(target string, e Evidence) error {
	b, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(target), ".result-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), target)
}

func (p Profile) Read(path string, id Identity) (Evidence, error) {
	b, err := os.ReadFile(resultPath(path, id.Order))
	if os.IsNotExist(err) {
		return Evidence{Identity: id, State: "missing"}, nil
	}
	if err != nil {
		return Evidence{}, err
	}
	var e Evidence
	if err = json.Unmarshal(b, &e); err != nil {
		return Evidence{}, err
	}
	if e.Identity != id {
		return Evidence{Identity: id, State: "stale"}, nil
	}
	if e.State == "passed" {
		expected := []string{"scope", "git diff --check"}
		for _, c := range p.Checks {
			expected = append(expected, c.Name)
		}
		if (id.Isolation >= 2 && (len(e.CandidateTree) != len(id.Head) || e.CandidateTree == "")) || !slices.Equal(expected, e.Passed) || e.Problem != "" || e.At.IsZero() {
			return Evidence{}, errors.New("inconsistent verification record")
		}
	}
	return e, nil
}

// Lock prevents overlapping reruns from replacing a newer failure with an older pass.
func Lock(path, order string) (*os.File, error) {
	f, err := os.OpenFile(resultPath(path, order)+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("verification busy: %w", err)
	}
	return f, nil
}
