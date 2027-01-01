// Package ofstats parses OpenFactory resource reports.
package ofstats

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// Usage contains one account's daily token usage.
type Usage struct {
	Name    string
	Partial bool
	Days    []Day
}

// Day records the token count for a calendar date.
type Day struct {
	Day    string
	Tokens int64
}

type usageObject map[string]json.RawMessage

// ParseUsage parses an OpenFactory usage --json v1 report in account order.
func ParseUsage(data []byte) ([]Usage, error) {
	var report usageObject
	if !utf8.Valid(data) || json.Unmarshal(data, &report) != nil || report == nil {
		return nil, errors.New("invalid usage report")
	}
	var version, window int64
	var accounts []usageObject
	if !usageField(report, "version", &version) || version != 1 {
		return nil, errors.New("invalid usage version")
	}
	if !usageField(report, "days", &window) || window <= 0 {
		return nil, errors.New("invalid usage window")
	}
	if !usageField(report, "accounts", &accounts) {
		return nil, errors.New("invalid usage accounts")
	}

	result := make([]Usage, len(accounts))
	seen := make(map[string]bool, len(accounts))
	for i, account := range accounts {
		u := &result[i]
		if !usageField(account, "name", &u.Name) || strings.TrimSpace(u.Name) == "" {
			return nil, errors.New("invalid usage account name")
		}
		if seen[u.Name] {
			return nil, errors.New("duplicate usage account")
		}
		seen[u.Name] = true
		// Custom workers report incomplete instead of partial. A worker without a snapshot only has an empty days array.
		flag := "partial"
		if string(account["source"]) == `"worker"` {
			flag = "incomplete"
		}
		_, present := account[flag]
		if present && !usageField(account, flag, &u.Partial) {
			return nil, errors.New("invalid usage partial flag")
		}
		var err error
		u.Days, err = usageDays(account)
		if !present && len(u.Days) > 0 {
			return nil, errors.New("missing usage completeness flag")
		}
		if err != nil {
			return nil, err
		}
	}
	return result, nil
}

// Match keys exactly and distinguish missing or null fields from false and zero.
// Decoder errors can quote input, so callers return fixed diagnostics.
func usageField(obj usageObject, key string, dst any) bool {
	raw, ok := obj[key]
	return ok && string(raw) != "null" && json.Unmarshal(raw, dst) == nil
}

func usageDays(account usageObject) ([]Day, error) {
	var rows []usageObject
	if !usageField(account, "days", &rows) {
		return nil, errors.New("invalid usage days")
	}
	days := make([]Day, len(rows))
	for i, row := range rows {
		d := &days[i]
		if !usageField(row, "day", &d.Day) {
			return nil, errors.New("invalid usage date")
		}
		if _, err := time.Parse(time.DateOnly, d.Day); err != nil {
			return nil, errors.New("invalid usage date")
		}
		if !usageField(row, "tokens", &d.Tokens) || d.Tokens < 0 {
			return nil, errors.New("invalid usage token count")
		}
	}
	sort.Slice(days, func(i, j int) bool { return days[i].Day < days[j].Day })
	for i := 1; i < len(days); i++ {
		if days[i-1].Day == days[i].Day {
			return nil, errors.New("duplicate usage date")
		}
	}
	return days, nil
}
