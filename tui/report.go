package tui

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

func readReport(dir string) (status, text string) {
	return readReportUsage(dir, nil)
}

// Recover structured usage in the same bounded pass as the final report.
// No prompt text, tool output or assistant prose is used for billing.
func readReportUsage(dir string, totals *usageSession) (status, text string) {
	const limit = 256 << 10
	f, err := os.Open(filepath.Join(dir, "raw.ndjson"))
	if err != nil {
		return "", ""
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "", ""
	}
	size := min(info.Size(), limit)
	data, err := io.ReadAll(io.NewSectionReader(f, info.Size()-size, size))
	if err != nil {
		return "", ""
	}

	// A partial first line or an unfinished last event normally fails JSON decoding.
	for line := range bytes.SplitSeq(data, []byte("\n")) {
		var e struct {
			Type, Event, Message string
			Item                 struct{ Type, Text string }
			Error                json.RawMessage
			Result               json.RawMessage
			IsError              bool `json:"is_error"`
		}
		if json.Unmarshal(line, &e) != nil {
			continue
		}
		if totals != nil && (e.Type == "turn.completed" || e.Event == "result" || e.Type == "result") {
			label := "result"
			if e.Type == "turn.completed" {
				label = e.Type
			}
			x := parseUsageEvent(label, string(line))
			// A truncated prefix cannot establish the full sum of per-turn usage.
			if info.Size() <= limit {
				totals.eventTokensInc += x.tokensInc
				totals.eventCostInc += x.costInc
			}
			totals.eventTokensCum = max(totals.eventTokensCum, x.tokensCum)
			totals.eventCostCum = max(totals.eventCostCum, x.costCum)
			totals.hasEventTokens = totals.eventTokensCum > 0 || totals.eventTokensInc > 0
			totals.hasEventCost = totals.eventCostCum > 0 || totals.eventCostInc > 0
		}
		switch {
		case e.Type == "turn.started":
			status, text = "", ""
		case e.Type == "item.completed" && e.Item.Type == "agent_message":
			status, text = "", e.Item.Text
		case e.Type == "turn.completed":
			status = "completed"
		case e.Type == "turn.failed" || e.Type == "error":
			status = "failed"
			if msg := reportError(e.Error); msg != "" {
				text = msg
			} else if e.Message != "" {
				text = e.Message
			}
		case e.Type == "result":
			var result *string
			json.Unmarshal(e.Result, &result)
			if e.IsError {
				status, text = "failed", reportError(e.Error)
				if result != nil && *result != "" {
					text = *result
				}
			} else if result != nil {
				status, text = "completed", *result
			}
		case e.Event == "result":
			var r struct {
				Status, Response, Error string
				Finished                string `json:"finished_reason"`
			}
			if json.Unmarshal(e.Result, &r) != nil {
				continue
			}
			status, text = "", r.Response
			switch strings.ToUpper(r.Status) {
			case "SUCCESS", "COMPLETED", "OK", "DONE":
				status = "completed"
			case "":
			default:
				status = "failed"
			}
			if r.Error != "" || strings.EqualFold(r.Finished, "error") {
				status, text = "failed", r.Error
			}
		}
	}
	return status, strings.Map(func(r rune) rune {
		if r != '\n' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, ansi.Strip(text))
}

func reportError(raw json.RawMessage) string {
	var err struct{ Message string }
	if json.Unmarshal(raw, &err) != nil {
		json.Unmarshal(raw, &err.Message)
	}
	return err.Message
}
