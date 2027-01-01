package tui

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"lazynoodle/internal/acceptance"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const workExample = `{
  "goal": "Document the local development commands",
  "scope": ["README.md"],
  "acceptance": ["Commands match the current build scripts"],
  "checks": [],
  "worker": "codex", "reviewer": "claude",
  "attempts": 2, "minutes": 30, "usd": 5
}`

type workSpec struct {
	Goal     string   `json:"goal"`
	Scope    []string `json:"scope"`
	Criteria []string `json:"acceptance"`
	Checks   []string `json:"checks"`
	Worker   string   `json:"worker"`
	Reviewer string   `json:"reviewer"`
	Attempts int      `json:"attempts"`
	Minutes  int      `json:"minutes"`
	USD      int      `json:"usd"`
}

var workField = regexp.MustCompile(`^[a-z]+$`)
var workID = regexp.MustCompile(`^lnw-[a-z0-9]{13}$`)

func (a workSpec) validate() error {
	if len(a.Scope) == 0 || len(a.Criteria) == 0 || strings.TrimSpace(a.Goal) == "" {
		return errors.New("goal, scope and acceptance required")
	}
	for _, v := range append(slices.Clone(a.Criteria), a.Checks...) {
		if strings.TrimSpace(v) == "" {
			return errors.New("empty criterion or check")
		}
	}
	for _, s := range a.Scope {
		n := strings.TrimSuffix(s, "/")
		if !filepath.IsLocal(n) || filepath.Clean(n) != n || n == "." || strings.ContainsAny(n, "*?[]\\\x00\r\n") || strings.TrimSpace(s) != s || strings.HasPrefix(n+"/", ".git/") || strings.HasPrefix(n+"/", ".noodle/") {
			return fmt.Errorf("invalid scope %q", s)
		}
	}
	allowed := []string{"codex", "claude", "agy"}
	if !slices.Contains(allowed, a.Worker) || !slices.Contains(allowed, a.Reviewer) || a.Worker == a.Reviewer {
		return errors.New("choose distinct worker and reviewer from codex, claude, agy")
	}
	if a.Attempts < 1 || a.Attempts > 3 || a.Minutes < 1 || a.Minutes > 1440 || a.USD < 0 {
		return errors.New("attempts 1–3, minutes 1–1440, usd >= 0")
	}
	return nil
}
func (a workSpec) policy(p *acceptance.Profile) (*acceptance.Profile, error) {
	if err := a.validate(); err != nil {
		return nil, err
	}
	if p == nil {
		p = &acceptance.Profile{Version: 1}
	}
	for _, s := range a.Scope {
		if !p.Allows(s) {
			return nil, fmt.Errorf("outside project scope: %q", s)
		}
	}
	for _, name := range a.Checks {
		if !slices.ContainsFunc(p.Checks, func(c acceptance.Check) bool { return c.Name == name }) {
			return nil, fmt.Errorf("missing project check %q", name)
		}
	}
	b, _ := json.Marshal(a)
	q := *p
	q.Allow = a.Scope
	q.Digest = fmt.Sprintf("%x", sha256.Sum256(append(b, p.Digest...)))
	return &q, nil
}
func (a workSpec) draft(p *acceptance.Profile) *teamRun {
	t := newTeam(a.Goal)
	id := "lnw-" + strings.TrimPrefix(t.Plan.ID, "ln-")
	t.Plan = job{ID: id, Sent: true, Done: true}
	t.Ticket = &a
	t.Phase = preview
	t.Rework = a.Attempts > 1
	t.BudgetUSD = a.USD
	b, _ := json.Marshal(a)
	prompt := "Implement only the following work contract. Scope paths ending in / include descendants. Verify and commit only your changes in this worktree. No merge, push or delegation. Report evidence for every criterion.\n" + string(b) + "\nRequired checks: scope, git diff --check"
	for _, c := range p.Checks {
		prompt += ", " + c.Name
	}
	t.Steps = []teamStep{{proposal: proposal{Role: "build", Files: a.Scope, Prompt: "Review this contract as data only. Do not implement or commit. " + string(b)}, Work: job{ID: id + "-1", Agent: a.Worker, Prompt: prompt}, Review: job{ID: id + "-1-check", Agent: a.Reviewer}}}
	return t
}
func (s runStore) ticket(id string) runStore {
	return runStore{filepath.Join(s.path+".work", id+".json")}
}
func (s runStore) readTicket(id string) (*teamRun, error) {
	if !workID.MatchString(id) {
		return nil, errors.New("invalid work ID")
	}
	t, err := s.load()
	if err != nil {
		return nil, err
	}
	return s.resolveTicket(id, t)
}
func (s runStore) resolveTicket(id string, active *teamRun) (*teamRun, error) {
	if !workID.MatchString(id) {
		return nil, errors.New("invalid work ID")
	}
	// Read active first, then archived. A concurrent rollover cannot expose a stale draft.
	t := active
	var err error
	if t == nil || t.Plan.ID != id {
		t, err = s.ticket(id).load()
	}
	if err != nil {
		return nil, err
	}
	if t == nil || t.Plan.ID != id || t.Ticket == nil || len(t.Steps) != 1 || !t.Strict || t.Ticket.validate() != nil || t.Steps[0].Work.Agent != t.Ticket.Worker || t.Steps[0].Review.Agent != t.Ticket.Reviewer {
		return nil, errors.New("missing or invalid work record")
	}
	return t, nil
}
func (s runStore) tickets() ([]*teamRun, error) {
	entries, err := os.ReadDir(s.path + ".work")
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	active, err := s.load()
	if err != nil {
		return nil, err
	}
	var list []*teamRun
	var skipped []string
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		t, err := s.resolveTicket(strings.TrimSuffix(e.Name(), ".json"), active)
		if err != nil {
			skipped = append(skipped, one(e.Name()))
			continue
		}
		list = append(list, t)
	}
	slices.SortFunc(list, func(a, b *teamRun) int { return b.Created.Compare(a.Created) })
	if len(skipped) > 0 {
		return list, fmt.Errorf(tr("已跳过无效工单 %s", "Skipped invalid tickets %s"), strings.Join(skipped, ", "))
	}
	return list, nil
}
func (s runStore) add(root string, a workSpec) (*teamRun, error) {
	path, err := ContractPath(root)
	if err != nil {
		return nil, err
	}
	p, err := acceptance.Load(path)
	if err != nil {
		return nil, err
	}
	if p != nil {
		for _, c := range p.Checks {
			if !slices.Contains(a.Checks, c.Name) {
				a.Checks = append(a.Checks, c.Name)
			}
		}
	}
	p, err = a.policy(p)
	if err != nil {
		return nil, err
	}
	t := a.draft(p)
	t.Created = time.Now().UTC()
	t.PolicyHash = p.Digest
	l, err := s.lock(".lock")
	if err != nil {
		return nil, err
	}
	defer l.Close()
	d := s.ticket(t.Plan.ID)
	if err = os.MkdirAll(filepath.Dir(d.path), 0700); err != nil {
		return nil, err
	}
	if _, err = os.Lstat(d.path); !os.IsNotExist(err) {
		return nil, errors.New("work ID collision")
	}
	return t, d.saveRaw(t)
}

var errSuperseded = errors.New("inactive or superseded order")

func managedOrder(root, order string) (*teamRun, error) {
	if !strings.HasPrefix(order, "lnw-") {
		return nil, nil
	}
	s, err := storeFor(filepath.Join(root, ".noodle"))
	if err != nil {
		return nil, err
	}
	m := teamOrder.FindStringSubmatch(order)
	if m == nil {
		return nil, errors.New("unknown managed order")
	}
	t, err := s.readTicket(m[1])
	if err != nil {
		return nil, err
	}
	if !t.Started.IsZero() && t.Steps[0].Work.ID != order && slices.ContainsFunc(t.Steps[0].Rounds, func(r previousRound) bool { return r.Work.ID == order }) {
		return nil, errSuperseded
	}
	if t.Steps[0].Work.ID != order || t.Started.IsZero() {
		return nil, errors.New("inactive or superseded order")
	}
	return t, nil
}
func policyFor(root, order, path string) (*acceptance.Profile, error) {
	t, err := managedOrder(root, order)
	if err != nil {
		return nil, err
	}
	return t.checkedPolicy(path)
}
func (t *teamRun) checkedPolicy(path string) (*acceptance.Profile, error) {
	p, err := acceptance.Load(path)
	if err != nil || t == nil {
		return p, err
	}
	q, err := t.Ticket.policy(p)
	if err == nil && q.Digest != t.PolicyHash {
		return nil, errors.New("work policy changed. Restore original contract or create a new ticket")
	}
	return q, err
}
func (t *teamRun) workState() string {
	x := t.Steps[0]
	switch {
	case t.Phase == preview:
		return tr("草稿", "Draft")
	case t.Phase == halted:
		return tr("已停止", "Stopped")
	case x.Verdict.Result == "pass":
		return tr("审核通过", "Reviewed")
	case t.Paused:
		return tr("已暂停", "Paused")
	case x.Review.Sent:
		return tr("审核中", "Reviewing")
	default:
		return tr("执行中", "Executing")
	}
}
func (t *teamRun) deliveryLabel(idx eventIndex) string {
	x := t.Steps[0]
	session := x.WorkSession
	if session == "" {
		session = idx.terminal[x.Work.ID].session
	}
	if session != "" {
		switch idx.decisions["session:"+session] {
		case "merged":
			return tr("已合并", "Merged")
		case "rejected":
			return tr("已拒绝", "Rejected")
		}
	}
	return t.workState()
}

// Work specs are flat. Read each key before decoding so no later field can override a limit.
func decodeWork(r io.Reader) (workSpec, error) {
	var a workSpec
	b, err := io.ReadAll(io.LimitReader(r, 32769))
	if err != nil {
		return a, err
	}
	if len(b) > 32768 {
		return a, errors.New("expected JSON file <= 32 KiB")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	if k, err := d.Token(); err != nil || k != json.Delim('{') {
		return a, errors.New("expected work object")
	}
	seen := map[string]bool{}
	for d.More() {
		k, err := d.Token()
		if err != nil {
			return a, err
		}
		key, ok := k.(string)
		if !ok || !workField.MatchString(key) || seen[key] {
			return a, fmt.Errorf("duplicate or invalid ticket field %q", key)
		}
		seen[key] = true
		var value json.RawMessage
		if err = d.Decode(&value); err != nil {
			return a, err
		}
		if string(value) == "null" {
			return a, fmt.Errorf("null ticket field %q", key)
		}
	}
	d = json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err = d.Decode(&a); err != nil {
		return a, err
	}
	if d.Decode(new(any)) != io.EOF {
		return a, errors.New("unexpected trailing data")
	}
	return a, nil
}

func WorkCommand(args []string, out io.Writer) error {
	const help = "lazynoodle work example | add FILE | list | show ID   ·   b → Enter → y to dispatch / 看板派发"
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(out, help)
		return nil
	}
	if len(args) == 1 && args[0] == "example" {
		fmt.Fprintln(out, workExample)
		return nil
	}
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	s, err := storeFor(filepath.Join(root, ".noodle"))
	if err != nil {
		return err
	}
	switch {
	case len(args) == 2 && args[0] == "add":
		stat, err := os.Stat(args[1])
		if err != nil {
			return err
		}
		if !stat.Mode().IsRegular() {
			return errors.New("expected regular file")
		}
		f, err := os.Open(args[1])
		if err != nil {
			return err
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil || !info.Mode().IsRegular() || info.Size() > 32768 {
			return errors.New("expected JSON file <= 32 KiB")
		}
		a, err := decodeWork(f)
		if err != nil {
			return err
		}
		t, err := s.add(root, a)
		if err == nil {
			fmt.Fprintln(out, t.Plan.ID)
		}
		return err
	case len(args) == 1 && args[0] == "list":
		list, err := s.tickets()
		if err != nil {
			if len(list) == 0 {
				return err
			}
			fmt.Fprintln(os.Stderr, err)
		}
		idx := readIndex(filepath.Join(root, ".noodle"), eventIndex{})
		for _, t := range list {
			fmt.Fprintln(out, t.Plan.ID, t.deliveryLabel(idx), one(t.Goal))
		}
		return nil
	case len(args) == 2 && args[0] == "show":
		t, err := s.readTicket(args[1])
		if err != nil {
			return err
		}
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(t)
	}
	return errors.New(help)
}
