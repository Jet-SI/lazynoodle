package snapshot

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Open each directory as a new boundary so a relative link cannot reach
// another session or a file elsewhere in the workspace.
func openSessionLog(root, id string) (*os.File, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	sessions, err := dir.OpenRoot("sessions")
	if err != nil {
		return nil, err
	}
	defer sessions.Close()
	info, err := sessions.Lstat(id)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("invalid session ID: symbolic link")
	}
	session, err := sessions.OpenRoot(id)
	if err != nil {
		return nil, err
	}
	defer session.Close()
	return session.Open("events.ndjson")
}

// ReadSessionEvents tails local event records; never request a log by arbitrary path.
func ReadSessionEvents(root, id string) ([]EventLine, error) {
	if !filepath.IsLocal(id) || id == "." || strings.ContainsAny(id, `/\:`) ||
		!utf8.ValidString(id) || strings.IndexFunc(id, unicode.IsSpace) >= 0 ||
		strings.IndexFunc(id, unicode.IsControl) >= 0 {
		return nil, fmt.Errorf("invalid session ID")
	}
	f, err := openSessionLog(root, id)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	const limit = 1 << 20
	if st, err := f.Stat(); err == nil && st.Size() > limit {
		if _, err = f.Seek(-limit, io.SeekEnd); err != nil {
			return nil, err
		}
	}
	scan := bufio.NewScanner(f)
	scan.Buffer(nil, limit+1)
	var lines []EventLine
	for scan.Scan() {
		var ev struct {
			Type      string
			Timestamp time.Time
			Payload   json.RawMessage
		}
		if json.Unmarshal(scan.Bytes(), &ev) != nil || strings.TrimSpace(ev.Type) == "" {
			continue
		}
		var data struct{ Tool, Message, Summary, Action string }
		_ = json.Unmarshal(ev.Payload, &data)
		label, body := ev.Type, data.Message
		if data.Tool != "" {
			label = data.Tool
		}
		if data.Action == "prompt_injected" {
			label = "Prompt"
		}
		if strings.EqualFold(label, "spawned") {
			label = "Spawned"
		}
		if body == "" {
			body = data.Summary
		}
		if body == "" {
			body = string(ev.Payload)
		}
		lines = append(lines, EventLine{At: ev.Timestamp, Label: label, Body: body})
	}
	if len(lines) > 500 {
		lines = lines[len(lines)-500:]
	}
	return lines, scan.Err()
}
