package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"lazynoodle/internal/acceptance"
	"lazynoodle/internal/checkout"
	"lazynoodle/loop"
)

func ContractPath(root string) (string, error) {
	cfg, err := configDir()
	if err != nil {
		return "", err
	}
	return acceptance.Path(cfg, root)
}

func reviewFor(root, order string) (loop.PendingReviewItem, error) {
	items, err := loop.ReadPendingReview(filepath.Join(root, ".noodle"))
	if err != nil {
		return loop.PendingReviewItem{}, err
	}
	var found loop.PendingReviewItem
	count := 0
	for _, r := range items {
		if r.OrderID == order {
			found = r
			count++
		}
	}
	if order == "" || count != 1 {
		return found, errors.New(tr("需要唯一的待审工单", "Expected one pending review for this order"))
	}
	return found, nil
}

func fingerprint(r loop.PendingReviewItem, t gitTree, ref, base string, p *acceptance.Profile) acceptance.Identity {
	return acceptance.Identity{Isolation: 2, Order: r.OrderID, Session: r.SessionID, Stage: r.StageIndex, Tree: t.Name, Branch: t.Branch, BaseRef: ref, Base: base, Head: t.Head, Contract: p.Digest}
}

type candidate struct {
	id     acceptance.Identity
	tree   gitTree
	path   string
	policy *acceptance.Profile
}

func matchesTree(root string, r loop.PendingReviewItem, t gitTree) bool {
	if t.Name != r.WorktreeName || t.Head == "" || t.Branch != t.Name {
		return false
	}
	if r.WorktreePath == "" {
		return true
	}
	path := r.WorktreePath
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	real, err := filepath.EvalSymlinks(path)
	return err == nil && real == t.Path
}

// Re-read live state for both CLI verification and the final human merge.
func currentCandidate(root, order string) (candidate, error) {
	var c candidate
	path, err := ContractPath(root)
	if err != nil {
		return c, err
	}
	p, err := policyFor(root, order, path)
	if err != nil || p == nil {
		return c, err
	}
	r, err := reviewFor(root, order)
	if err != nil {
		return c, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ref, base := integration(ctx, root)
	_, trees := worktrees(root)
	for _, t := range trees {
		if base == "" || !matchesTree(root, r, t) {
			continue
		}
		real, err := filepath.EvalSymlinks(t.Path)
		if err != nil || real != t.Path {
			return c, errors.New("invalid worktree path")
		}
		head, headErr := readGit(ctx, t.Path, "rev-parse", "--verify", "HEAD")
		branch, branchErr := readGit(ctx, t.Path, "symbolic-ref", "HEAD")
		if headErr != nil || branchErr != nil || strings.TrimSpace(head) != t.Head || strings.TrimSpace(branch) != "refs/heads/"+t.Branch {
			return c, errors.New(tr("工作树与分支记录不匹配", "Worktree does not match the recorded branch"))
		}
		audit := inspectTree(ctx, t, ref, base)
		if audit.dirty() || audit.Problem != "" || audit.Conflict {
			return c, errors.New(tr("待审工作树不干净或无法核验", "Review worktree is dirty or unavailable"))
		}
		return candidate{fingerprint(r, t, ref, base, p), t, path, p}, nil
	}
	return c, errors.New(tr("无法匹配待审分支或基线", "Cannot match review branch or base"))
}

func (c candidate) check(e *acceptance.Evidence, out io.Writer) error {
	base, head := c.id.Base, c.id.Head
	dir := c.tree.Path
	err := checkout.WithMerge(dir, base, head, func(dir, tree string) error {
		e.CandidateTree = tree
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		files, err := readGit(ctx, dir, "diff", "--no-ext-diff", "--no-renames", "--name-only", "-z", base, tree, "--")
		if err != nil {
			return err
		}
		if files == "" {
			return errors.New(tr("没有文件变化", "No changed files"))
		}
		for _, file := range strings.Split(strings.TrimSuffix(files, "\x00"), "\x00") {
			if !c.policy.Allows(file) {
				return fmt.Errorf("outside contract scope: %q", file)
			}
		}
		e.Passed = append(e.Passed, "scope")
		if _, err := readGit(ctx, dir, "diff", "--no-ext-diff", "--check", base, tree, "--"); err != nil {
			return fmt.Errorf("git diff --check: %w", err)
		}
		e.Passed = append(e.Passed, "git diff --check")
		return nil
	})
	if err != nil {
		return err
	}
	for _, check := range c.policy.Checks {
		fmt.Fprintf(out, "→ %s\n", one(check.Name))
		err := checkout.WithMerge(dir, base, head, func(isolated, tree string) error {
			if tree != e.CandidateTree {
				return errors.New("candidate tree changed")
			}
			ctx, stop := context.WithTimeout(context.Background(), time.Duration(check.Timeout)*time.Second)
			cmd := exec.CommandContext(ctx, check.Argv[0], check.Argv[1:]...)
			cmd.Dir = isolated
			cmd.Env = append(checkout.Environment(), "PWD="+isolated)
			cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
			cmd.WaitDelay = time.Second
			cmd.Stdout, cmd.Stderr = out, out
			err := cmd.Run()
			if ctx.Err() != nil {
				err = ctx.Err()
			}
			stop()
			return err
		})
		if err != nil {
			return fmt.Errorf("%s: %w", one(check.Name), err)
		}
		e.Passed = append(e.Passed, check.Name)
	}
	return nil
}

// Only an explicit run or a confirmed queue action may execute checks.
func VerifyOrder(root, order string, run bool, out io.Writer) (acceptance.Evidence, error) {
	c, err := currentCandidate(root, order)
	if err != nil {
		return acceptance.Evidence{}, err
	}
	if c.policy == nil {
		return acceptance.Evidence{}, errors.New("run lazynoodle verify init first")
	}
	if !run {
		return c.policy.Read(c.path, c.id)
	}
	return runCandidate(root, c, out, directRun)
}

// VerificationQueue preserves scheduler order and removes only confirmed prior attempts.
// Missing or unreadable state must never allow a queue jump.
func VerificationQueue(root string) ([]loop.PendingReviewItem, error) {
	items, err := loop.ReadPendingReview(filepath.Join(root, ".noodle"))
	if err != nil {
		return nil, err
	}
	out := items[:0]
	for _, r := range items {
		if _, err := managedOrder(root, r.OrderID); !errors.Is(err, errSuperseded) {
			out = append(out, r)
		}
	}
	return out, nil
}

type checkMode uint8

const (
	directRun checkMode = iota // Explicit verify run, even for previously passed checks.
	queueRun                   // Confirmed retry or CLI queue operation.
	autoRun                    // Only start when evidence is missing or stale.
)

// VerifyNext never advances the queue. A TUI confirmation also pins the exact
// candidate and policy displayed before the user approved running local code.
func VerifyNext(root, order string, expected *acceptance.Identity, out io.Writer) (acceptance.Evidence, error) {
	return verifyNext(root, order, expected, out, queueRun)
}

func verifyNext(root, order string, expected *acceptance.Identity, out io.Writer, mode checkMode) (acceptance.Evidence, error) {
	var empty acceptance.Evidence
	path, err := ContractPath(root)
	if err != nil {
		return empty, err
	}
	lock, err := acceptance.Lock(path, "")
	if err != nil {
		return empty, err
	}
	defer lock.Close()
	c, err := currentCandidate(root, order)
	if err != nil {
		return empty, err
	}
	if c.policy == nil {
		return empty, errors.New("lazynoodle verify init")
	}
	items, err := VerificationQueue(root)
	if err != nil {
		return empty, err
	}
	if len(items) == 0 || items[0].OrderID != order || expected != nil && *expected != c.id {
		return empty, errors.New(tr("队首、提交或配置已变化，请重新查看", "Queue, commit or policy changed. Review again."))
	}
	return runCandidate(root, c, out, mode)
}

func runCandidate(root string, c candidate, out io.Writer, mode checkMode) (acceptance.Evidence, error) {
	order := c.id.Order
	lock, err := acceptance.Lock(c.path, order)
	if err != nil {
		return acceptance.Evidence{}, err
	}
	defer lock.Close()
	// The queue lock alone does not exclude a direct verify run. Check the
	// latest result under the order lock before replacing it with "running".
	if mode != directRun {
		latest, err := c.policy.Read(c.path, c.id)
		if err != nil || latest.State == "passed" {
			return latest, err
		}
		if mode == autoRun && latest.State != "missing" && latest.State != "stale" {
			return latest, errors.New(tr("验收记录已更新，自动验收已停。请在 v 中核对后手动重试", "Verification changed. Auto checks stopped. Inspect with v before retrying manually."))
		}
	}
	e := acceptance.Evidence{Identity: c.id, At: time.Now().UTC(), State: "running"}
	if err = acceptance.Record(c.path, e); err != nil {
		return e, err
	}
	err = c.check(&e, out)
	if err == nil {
		after, recheck := currentCandidate(root, order)
		if recheck != nil {
			err = recheck
		} else if after.id != c.id {
			err = errors.New(tr("验收期间工单、提交或配置已变化", "Review, commit or contract changed during verification"))
		}
	}
	e.Finished = time.Now().UTC()
	e.State = "passed"
	if err != nil {
		e.State = "failed"
		e.Problem = one(err.Error())
	}
	return e, errors.Join(err, acceptance.Record(c.path, e))
}

func requireVerification(root string, r loop.PendingReviewItem, t gitTree, enabled bool) error {
	c, err := currentCandidate(root, r.OrderID)
	if err != nil {
		return err
	}
	if c.policy == nil {
		if enabled {
			return errors.New(tr("验收配置已移除，请重新审核", "Contract removed. Reopen review."))
		}
		return nil
	}
	ticket, err := managedOrder(root, r.OrderID)
	if err != nil {
		return err
	}
	if ticket != nil {
		x := ticket.Steps[0]
		if x.ReviewedBy != ticket.Ticket.Reviewer || x.ReviewSession == "" || x.ReviewSession == r.SessionID || x.WorkSession != r.SessionID || r.Provider != ticket.Ticket.Worker || !x.Review.Done || x.Verdict.Result != "pass" || x.Head != t.Head || x.Verdict.Head != t.Head {
			return errors.New(tr("当前提交需独立审核通过", "Independent approval required for this commit"))
		}
	}
	if c.id != fingerprint(r, t, c.id.BaseRef, c.id.Base, c.policy) || t.Path != c.tree.Path {
		return errors.New(tr("审核对象已变化", "Review changed"))
	}
	e, err := c.policy.Read(c.path, c.id)
	if err != nil {
		return err
	}
	if e.State != "passed" {
		return errors.New(verificationLabel(e) + " · " + verifyHint(r.OrderID))
	}
	return nil
}

func verificationLabel(e acceptance.Evidence) string {
	label := map[string]string{"passed": tr("通过", "Passed"), "failed": tr("失败", "Failed"), "running": tr("进行中", "Running"), "missing": tr("未运行", "Not run"), "superseded": tr("已被返工替代", "Superseded"), "stale": tr("已过期", "Stale")}[e.State]
	return tr("验收 · ", "Checks · ") + nonEmpty(label, tr("不可用", "Unavailable"))
}

// Reuse the dashboard Git audit. Rendering never starts a check or a Git process.
func (s *Snapshot) loadEvidence(root, ref, base string) {
	if len(s.PendingReviews) == 0 {
		return
	}
	path, err := ContractPath(root)
	s.evidence = make(map[string]acceptance.Evidence)
	for _, r := range s.PendingReviews {
		var p *acceptance.Profile
		err := err
		if err == nil {
			p, err = policyFor(root, r.OrderID, path)
		}
		if err == nil && p == nil {
			continue
		}
		e := acceptance.Evidence{State: "unavailable"}
		if errors.Is(err, errSuperseded) {
			e.State = "superseded"
		} else if err != nil {
			e.Problem = one(err.Error())
		} else {
			for _, t := range s.Trees {
				if base != "" && matchesTree(root, r, t) && !t.audit.dirty() && t.audit.Problem == "" && !t.audit.Conflict {
					var readErr error
					e, readErr = p.Read(path, fingerprint(r, t, ref, base, p))
					if readErr != nil {
						e = acceptance.Evidence{State: "unavailable", Problem: one(readErr.Error())}
					}
					break
				}
			}
		}
		s.evidence[r.OrderID] = e
	}
}

func (s Snapshot) verificationLines(order string) []string {
	e, ok := s.evidence[order]
	if !ok {
		return nil
	}
	lines := []string{blue.Render(verificationLabel(e))}
	if e.State != "passed" {
		lines = append(lines, verifyHint(order))
	}
	if e.Problem != "" {
		lines = append(lines, errorStyle.Render(one(e.Problem)))
	}
	if len(e.Passed) > 0 {
		lines = append(lines, muted.Render(fmt.Sprintf("%.9s + %.9s → %.9s", e.Base, e.Head, e.CandidateTree)), one(strings.Join(e.Passed, " · ")))
	}
	return lines
}

func verifyHint(order string) string {
	if order == "" || strings.Trim(order, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_.") != "" {
		return "lazynoodle verify list"
	}
	return "lazynoodle verify run " + order
}
