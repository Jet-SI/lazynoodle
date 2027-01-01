package ofstats

import (
	"encoding/json"
	"errors"
	"math/big"
	"strings"
)

type Account struct {
	Name, Agent, State, Plan string
	Limits                   []Limit
}

type Limit struct {
	Title  string
	Used   float64
	Resets string
}

type quotaObject map[string]json.RawMessage

// ParseQuota decodes accounts --json v1, preserving account and limit order.
func ParseQuota(data []byte) ([]Account, error) {
	var root quotaObject
	if json.Unmarshal(data, &root) != nil {
		return nil, errors.New("quota: invalid JSON object")
	}
	if string(root["version"]) != "1" {
		return nil, errors.New("quota: invalid version")
	}
	var rows []quotaObject
	if json.Unmarshal(root["accounts"], &rows) != nil || rows == nil {
		return nil, errors.New("quota: expected accounts array")
	}

	accounts := make([]Account, 0, len(rows))
	seen := make(map[string]bool, len(rows))
	for _, row := range rows {
		var a Account
		if !quotaText(row["name"], &a.Name) || !quotaText(row["agent"], &a.Agent) ||
			!quotaText(row["state"], &a.State) || (string(row["plan"]) != "null" && !quotaText(row["plan"], &a.Plan)) {
			return nil, errors.New("quota: invalid account fields")
		}
		if seen[a.Name] {
			return nil, errors.New("quota: duplicate account name")
		}
		seen[a.Name] = true
		var err error
		a.Limits, err = quotaLimits(row["limits"])
		if err != nil {
			return nil, err
		}
		accounts = append(accounts, a)
	}
	return accounts, nil
}

func quotaText(raw json.RawMessage, dst *string) bool {
	return json.Unmarshal(raw, dst) == nil && strings.TrimSpace(*dst) != ""
}

func quotaLimits(raw json.RawMessage) ([]Limit, error) {
	var rows []quotaObject
	if json.Unmarshal(raw, &rows) != nil || rows == nil {
		return nil, errors.New("quota: expected limits array")
	}
	limits := make([]Limit, 0, len(rows))
	for _, row := range rows {
		var l Limit
		if !quotaText(row["title"], &l.Title) {
			return nil, errors.New("quota: invalid limit title")
		}
		if !quotaPercent(row["used"], &l.Used) {
			return nil, errors.New("quota: invalid used percentage")
		}
		// JSON null leaves the zero string unchanged. A missing key fails decoding.
		if json.Unmarshal(row["resets"], &l.Resets) != nil {
			return nil, errors.New("quota: invalid resets")
		}
		limits = append(limits, l)
	}
	return limits, nil
}

func quotaPercent(raw json.RawMessage, dst *float64) bool {
	if string(raw) == "null" || json.Unmarshal(raw, dst) != nil || *dst < 0 || *dst > 100 {
		return false
	}
	// Decimal values just outside the range can round to either endpoint.
	if *dst == 0 {
		// Reject nonzero decimal mantissas that underflowed to zero.
		mantissa, _, _ := strings.Cut(strings.ToLower(string(raw)), "e")
		return !strings.ContainsAny(mantissa, "123456789")
	}
	if *dst == 100 {
		n, ok := new(big.Rat).SetString(string(raw))
		return ok && n.Sign() >= 0 && n.Cmp(big.NewRat(100, 1)) <= 0
	}
	return true
}
