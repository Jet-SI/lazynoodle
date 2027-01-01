package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// The Noodle local AGY transport expects a single user event and a terminal
// result. Only run an explicit absolute executable and forward --sandbox.
func runAdapter(args []string, in io.Reader, out io.Writer) error {
	const usage = "usage: lazynoodle adapter /absolute/path/to/agent --sandbox --input-format stream-json --output-format stream-json --print="
	if wantsHelp(args) {
		_, err := io.WriteString(out, usage+"\n")
		return err
	}
	if len(args) < 1 || !filepath.IsAbs(args[0]) {
		return errors.New(usage)
	}
	want := []string{"--sandbox", "--input-format", "stream-json", "--output-format", "stream-json", "--print="}
	flags := args[1:]
	if len(flags) < len(want) || len(flags) > len(want)+1 {
		return errors.New("expected Noodle AGY flags")
	}
	for i, k := range want {
		if flags[i] != k {
			return errors.New("expected sandboxed AGY stream-json")
		}
	}
	argv := []string{"--sandbox"}
	if len(flags) > len(want) {
		model := flags[len(want)]
		if !regexp.MustCompile(`^--model=[a-zA-Z0-9][a-zA-Z0-9_.:/@+-]{0,127}$`).MatchString(model) {
			return errors.New("invalid adapter model")
		}
		argv = append(argv, model)
	}
	var ev struct {
		Event   string
		Message struct{ Role, Content string }
	}
	b, err := io.ReadAll(io.LimitReader(in, 4<<20+1))
	if err != nil || len(b) > 4<<20 || !utf8.Valid(b) || json.Unmarshal(b, &ev) != nil || ev.Event != "user" || ev.Message.Role != "user" || strings.TrimSpace(ev.Message.Content) == "" {
		return errors.New("expected one user prompt under 4 MiB")
	}
	c := exec.Command(args[0], argv...)
	c.Stdin = strings.NewReader(ev.Message.Content)
	c.Stderr = os.Stderr
	var response boundedOutput
	c.Stdout = &response
	c.WaitDelay = 3 * time.Second
	enc := json.NewEncoder(out)
	if err = enc.Encode(map[string]string{"event": "init"}); err != nil {
		return err
	}
	err = c.Run()
	result := map[string]string{"status": "SUCCESS"}
	if err != nil || response.over || !utf8.Valid(response.Bytes()) || len(bytes.TrimSpace(response.Bytes())) == 0 {
		result = map[string]string{"status": "ERROR", "error": "agent failed or returned empty, oversized or invalid text"}
		if err == nil {
			err = errors.New(result["error"])
		}
	} else {
		result["response"] = response.String()
	}
	if e := enc.Encode(map[string]any{"event": "result", "result": result}); e != nil {
		return e
	}
	return err
}

type boundedOutput struct {
	buf  bytes.Buffer
	over bool
}

func (b *boundedOutput) Write(p []byte) (int, error) {
	if b.over || len(p) > (4<<20)-b.buf.Len() {
		b.over = true
		return len(p), nil
	}
	return b.buf.Write(p)
}
func (b *boundedOutput) Bytes() []byte  { return b.buf.Bytes() }
func (b *boundedOutput) String() string { return b.buf.String() }
