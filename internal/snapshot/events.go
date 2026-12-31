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
)

// ReadSessionEvents tails local event records; never request a log by arbitrary path.
func ReadSessionEvents(root, id string) ([]EventLine, error) {
	if id == "" || id == "." || id == ".." || filepath.Base(id) != id {
		return nil, fmt.Errorf("invalid session ID")
	}
	f, err := os.Open(filepath.Join(root, "sessions", id, "events.ndjson"))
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
		if json.Unmarshal(scan.Bytes(), &ev) != nil {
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
