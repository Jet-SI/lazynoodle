// Package loop defines the Noodle control protocol used by LazyNoodle.
package loop

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type ControlCommand struct {
	ID       string    `json:"id"`
	Action   string    `json:"action"`
	OrderID  string    `json:"order_id,omitempty"`
	Name     string    `json:"name,omitempty"`
	Target   string    `json:"target,omitempty"`
	Prompt   string    `json:"prompt,omitempty"`
	Value    string    `json:"value,omitempty"`
	TaskKey  string    `json:"task_key,omitempty"`
	Provider string    `json:"provider,omitempty"`
	Model    string    `json:"model,omitempty"`
	Skill    string    `json:"skill,omitempty"`
	At       time.Time `json:"at,omitempty"`
}

type ControlAck struct {
	ID      string    `json:"id"`
	Action  string    `json:"action"`
	Status  string    `json:"status"`
	Message string    `json:"message,omitempty"`
	At      time.Time `json:"at"`
}
type PendingReviewItem struct {
	OrderID      string   `json:"order_id"`
	StageIndex   int      `json:"stage_index"`
	TaskKey      string   `json:"task_key,omitempty"`
	Title        string   `json:"title,omitempty"`
	Prompt       string   `json:"prompt,omitempty"`
	Provider     string   `json:"provider,omitempty"`
	Model        string   `json:"model,omitempty"`
	Runtime      string   `json:"runtime,omitempty"`
	Skill        string   `json:"skill,omitempty"`
	Plan         []string `json:"plan,omitempty"`
	Rationale    string   `json:"rationale,omitempty"`
	WorktreeName string   `json:"worktree_name"`
	WorktreePath string   `json:"worktree_path"`
	SessionID    string   `json:"session_id,omitempty"`
	Reason       string   `json:"reason,omitempty"`
}

type pendingReviewFile struct {
	Items []PendingReviewItem `json:"items"`
}

func pendingReviewFilePath(runtimeDir string) string {
	return filepath.Join(runtimeDir, "pending-review.json")
}

func ReadPendingReview(runtimeDir string) ([]PendingReviewItem, error) {
	path := pendingReviewFilePath(runtimeDir)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []PendingReviewItem{}, nil
		}
		return nil, err
	}

	var payload pendingReviewFile
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("pending review file unreadable at %s: %w", path, err)
	}
	if payload.Items == nil {
		return []PendingReviewItem{}, nil
	}
	return payload.Items, nil
}

func ScheduleTaskKey() string { return "schedule" }
