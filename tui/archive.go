package tui

import (
	"bufio"
	"encoding/json"
	"github.com/charmbracelet/x/ansi"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type record struct {
	Tree, Decision                                            string
	ID, Order, Title, Step, Agent, Model, State, Body, Action string
	Index                                                     int
	Started                                                   time.Time
	Seconds                                                   int64
	stamp                                                     [3]int64
}
type archive struct {
	Records []record
	Index   map[string]record
}

func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, ansi.Strip(strings.ReplaceAll(s, "\t", "  ")))
}
func one(s string) string { return strings.Join(strings.Fields(plain(s)), " ") }
func stamp(path string) int64 {
	if f, e := os.Stat(path); e == nil {
		return f.ModTime().UnixNano()
	}
	return 0
}

var workName = regexp.MustCompile(`^(.+)-(\d+)-([^/]+)$`)

type stageRef struct {
	Reason  string `json:"reason"`
	Tree    string `json:"worktree_name"`
	Order   string `json:"order_id"`
	Index   int    `json:"stage_index"`
	Session string `json:"session_id"`
	Task    string `json:"task_key"`
}

func refs(dir string, decisions map[string]string) map[string]stageRef {
	out := map[string]stageRef{}
	pendingMerge := map[string]string{}
	f, e := os.Open(filepath.Join(dir, "loop-events.ndjson"))
	if e != nil {
		return out
	}
	defer f.Close()
	scan := bufio.NewScanner(f)
	scan.Buffer(nil, 2<<20)
	for scan.Scan() {
		var v struct {
			Type    string
			Payload stageRef
		}
		if json.Unmarshal(scan.Bytes(), &v) != nil {
			continue
		}
		if v.Type == "worktree.merged" && v.Payload.Tree != "" {
			decisions["tree:"+v.Payload.Tree] = "merged"
			if v.Payload.Order != "" {
				pendingMerge[v.Payload.Order+"#"+strconv.Itoa(v.Payload.Index)] = v.Payload.Tree
			}
		}
		if v.Type == "stage.failed" && v.Payload.Reason == "rejected by user" && v.Payload.Session != "" {
			decisions["session:"+v.Payload.Session] = "rejected"
		}
		if v.Payload.Session != "" && v.Payload.Order != "" {
			key := v.Payload.Order + "#" + strconv.Itoa(v.Payload.Index)
			if tree := pendingMerge[key]; tree != "" && v.Type == "stage.completed" {
				decisions["session:"+v.Payload.Session] = "merged"
				delete(decisions, "tree:"+tree)
				delete(pendingMerge, key)
			}
			out[v.Payload.Session] = v.Payload
		}
	}
	return out
}
func past(dir string, id string, old record) record {
	base := filepath.Join(dir, "sessions", id)
	sig := [3]int64{stamp(filepath.Join(base, "spawn.json")), stamp(filepath.Join(base, "meta.json")), stamp(filepath.Join(base, "raw.ndjson"))}
	if old.ID == id && sig == old.stamp {
		return old
	}
	var sp struct {
		Title, Provider, Model, Skill string
		Path                          string    `json:"worktree_path"`
		Time                          time.Time `json:"created_at"`
	}
	b, err := os.ReadFile(filepath.Join(base, "spawn.json"))
	if err != nil || json.Unmarshal(b, &sp) != nil {
		return record{}
	}
	var meta Session
	if b, e := os.ReadFile(filepath.Join(base, "meta.json")); e == nil {
		json.Unmarshal(b, &meta)
	}
	state, body := readReport(base)
	if state == "" || meta.Status == "failed" || meta.Status == "cancelled" {
		state = meta.Status
	}
	if state == "" || isActiveStatus(state) {
		state = "unknown"
	}
	r := record{Tree: filepath.Base(sp.Path), ID: id, Order: id, Title: one(sp.Title), Agent: sp.Provider, Model: sp.Model, Step: nonEmpty(sp.Skill, "execute"), Started: sp.Time, Seconds: meta.DurationSeconds, State: state, Body: plain(body), stamp: sig}
	if parts := workName.FindStringSubmatch(filepath.Base(sp.Path)); len(parts) > 0 {
		r.Order = parts[1]
		r.Index, _ = strconv.Atoi(parts[2])
		r.Step = parts[3]
	}
	return r
}
func loadArchive(dir string, old archive, s Snapshot) archive {
	a := archive{Index: map[string]record{}}
	live := map[string]bool{}
	for _, v := range s.Active {
		live[v.ID] = true
	}
	recent := map[string]Session{}
	for _, v := range s.Recent {
		recent[v.ID] = v
	}
	paths, _ := os.ReadDir(filepath.Join(dir, "sessions"))
	decisions := map[string]string{}
	lookup := refs(dir, decisions)
	for _, p := range paths {
		if !p.IsDir() || live[p.Name()] {
			continue
		}
		r := past(dir, p.Name(), old.Index[p.Name()])
		if r.ID == "" {
			continue
		}
		if ref, ok := lookup[r.ID]; ok {
			r.Order = ref.Order
			r.Index = ref.Index
			r.Step = nonEmpty(ref.Task, r.Step)
		}
		if v, ok := recent[r.ID]; ok && (v.Status == "failed" || r.State == "unknown" || r.State == "exited") {
			r.State = v.Status
		}
		r.Decision = decisions["session:"+r.ID]

		r.Title = nonEmpty(r.Title, r.Order)
		a.Records = append(a.Records, r)
		a.Index[r.ID] = r
	}
	sort.SliceStable(a.Records, func(i, j int) bool { return a.Records[i].Started.After(a.Records[j].Started) })
	counts := map[string]int{}
	for _, r := range a.Records {
		counts[r.Tree]++
	}
	for i, r := range a.Records {
		if r.Decision == "" && counts[r.Tree] == 1 && decisions["tree:"+r.Tree] != "" {
			r.Decision = "merged"
			delete(decisions, "tree:"+r.Tree)
			a.Records[i] = r
			a.Index[r.ID] = r
		}
	}
	return a
}
