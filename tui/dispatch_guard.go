package tui

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

type reviewMode int

const (
	unknownReview reviewMode = iota
	managedReview
	jetReview
)

// A lock and supervised mode alone do not prove the scheduler parks commits.
// Recognize the tested native Jet.8 build by the running image, never PATH.
func nativeReview(pid string) reviewMode {
	out, err := exec.Command("lsof", "-nP", "-a", "-p", pid, "-d", "txt", "-Fn").Output()
	if err != nil {
		return unknownReview
	}
	for _, line := range strings.Split(string(out), "\n") {
		if !strings.HasPrefix(line, "n/") {
			continue
		}
		f, err := os.Open(line[1:])
		if err != nil {
			return unknownReview
		}
		defer f.Close()
		h := sha256.New()
		if _, err = io.Copy(h, io.LimitReader(f, 64<<20)); err != nil {
			return unknownReview
		}
		if fmt.Sprintf("%x", h.Sum(nil)) == "da42eb282bbd8f8f535f0279168401f288a0bec6e31e77e105cf144cfbf030fc" {
			return jetReview
		}
		return unknownReview
	}
	return unknownReview
}

func (c *Client) MarkManaged(pid int) {
	if pid > 0 && c.pid == strconv.Itoa(pid) {
		c.review = managedReview
	}
}
func dispatchAction(action string) bool {
	switch action {
	case "enqueue", "requeue", "edit-item", "request-changes", "resume", "steer", "skip":
		return true
	}
	return false
}
func reviewError() error {
	return fmt.Errorf("%s", tr("派发受阻，无法确认人工审核。lazynoodle up 需上游 Noodle v0.1.5", "Dispatch blocked: review unverified. lazynoodle up requires stock Noodle v0.1.5"))
}
