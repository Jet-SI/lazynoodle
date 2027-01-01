package ofstats

import (
	"math"
	"reflect"
	"testing"
	"time"
)

var routeNow = time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)

func routeAccount(name, agent string, used float64) Account {
	return Account{Name: name, Agent: agent, State: "in", Limits: []Limit{{Used: used}}}
}

func TestSelectAccountMapping(t *testing.T) {
	for _, tc := range []struct {
		provider, agent string
		want            bool
	}{
		{"codex", "Codex", true},
		{"CoDeX", "cOdEx", true},
		{"claude", "Claude Code", true},
		{"CLAUDE", "cLaUdE", true},
		{"Claude", "CLAUDE CODE", true},
		{"claude", "Codex", false},
		{"codex", "Claude Code", false},
		{"codex", "Claude", false},
		{"Claude Code", "Claude Code", false},
		{"codex", "codex-cli", false},
		{"unknown", "unknown", false},
	} {
		a := routeAccount("a", tc.agent, 0)
		name, left, err := SelectAccount([]Account{a}, tc.provider, "", []string{"a"}, routeNow)
		if (err == nil) != tc.want || (tc.want && (name != "a" || left != 100)) {
			t.Errorf("%s/%s: got %q, %v, %v", tc.provider, tc.agent, name, left, err)
		}
	}
}

func TestSelectAccountRanking(t *testing.T) {
	accounts := []Account{
		routeAccount("A", "Codex", 0),
		routeAccount("a", "Codex", 1),
		routeAccount("b", "Codex", 30),
		routeAccount("c", "Codex", 30),
		routeAccount("low", "Codex", 95),
		routeAccount("lower", "Codex", 99.75),
		routeAccount("edge", "Codex", 94.75),
	}
	accounts[1].Limits = append(accounts[1].Limits, Limit{Used: 80.5}, Limit{Used: 5})
	before := append([]Account(nil), accounts...)
	for i := range before {
		before[i].Limits = append([]Limit(nil), accounts[i].Limits...)
	}
	for _, tc := range []struct {
		allowed   []string
		pin, want string
		left      float64
	}{
		{[]string{"a", "c", "b"}, "", "c", 70},
		{[]string{"b", "c"}, "", "b", 70},
		{[]string{"missing", "a"}, "", "a", 19.5},
		{[]string{"a", "A"}, "", "A", 100},
		{[]string{"low", "lower", "edge"}, "", "edge", 5.25},
		{[]string{"A", "low"}, "low", "low", 5},
		{[]string{"lower", "A"}, "lower", "lower", 0.25},
	} {
		order := append([]string(nil), tc.allowed...)
		name, left, err := SelectAccount(accounts, "codex", tc.pin, tc.allowed, routeNow)
		if err != nil || name != tc.want || left != tc.left {
			t.Errorf("%+v: got %q, %v, %v", tc, name, left, err)
		}
		if !reflect.DeepEqual(accounts, before) || !reflect.DeepEqual(tc.allowed, order) {
			t.Fatal("inputs modified")
		}
	}
}

func TestSelectAccountWindows(t *testing.T) {
	for _, tc := range []struct {
		window Limit
		want   string
	}{
		{Limit{Used: math.NaN()}, "backup"},
		{Limit{Used: math.Inf(1)}, "backup"},
		{Limit{Used: math.Inf(-1)}, "backup"},
		{Limit{Used: -0.01}, "backup"},
		{Limit{Used: 100}, "backup"},
		{Limit{Used: 101}, "backup"},
		{Limit{Resets: "2027-01-01T23:59:59Z"}, "backup"},
		{Limit{Resets: "2027-01-02T08:00:00+08:00"}, "backup"},
		{Limit{Resets: "2027-01-02T00:00:00.001Z"}, "first"},
		{Limit{Resets: "yesterday"}, "first"},
	} {
		a := routeAccount("first", "Codex", 1)
		a.Limits = append(a.Limits, tc.window)
		accounts := []Account{a, routeAccount("backup", "Codex", 50)}
		name, _, err := SelectAccount(accounts, "codex", "", []string{"first", "backup"}, routeNow)
		if err != nil || name != tc.want {
			t.Errorf("%+v: got %q, %v", tc, name, err)
		}
	}
}

func TestSelectAccountErrors(t *testing.T) {
	a := routeAccount("SECRET", "Codex", 0)
	b := routeAccount("backup", "Codex", 10)
	out := a
	out.State = "IN"
	empty := a
	empty.Limits = nil
	both := []string{"SECRET", "backup"}
	const unavailable = "route: no eligible account"
	for _, tc := range []struct {
		accounts      []Account
		provider, pin string
		allowed       []string
		want          string
	}{
		{[]Account{a}, "SECRET-provider", "", both, "route: unsupported provider"},
		{[]Account{a}, "codex", "", nil, unavailable},
		{[]Account{a, b}, "codex", "  ", both, unavailable},
		{[]Account{a}, "codex", "", []string{"   "}, "route: invalid allowlist"},
		{[]Account{routeAccount("SECRET", "Codex", math.NaN()), b}, "codex", "SECRET", both, unavailable},
		{[]Account{a}, "codex", "", []string{"secret"}, unavailable},
		{[]Account{a, b}, "codex", "secret", both, unavailable},
		{[]Account{a, b}, "codex", "SECRET", []string{"backup"}, unavailable},
		{[]Account{b}, "codex", "SECRET", both, unavailable},
		{[]Account{out, b}, "codex", "SECRET", both, unavailable},
		{[]Account{empty, b}, "codex", "SECRET", both, unavailable},
		{[]Account{routeAccount("SECRET", "Claude", 0), b}, "codex", "SECRET", both, unavailable},
		{[]Account{routeAccount("SECRET", "Codex", 100), b}, "codex", "SECRET", both, unavailable},
		{[]Account{routeAccount("SECRET", "Codex", 95)}, "codex", "", both, unavailable},
		{[]Account{a, b, a}, "codex", "backup", both, "route: invalid account names"},
		{[]Account{a, {}}, "codex", "", both, "route: invalid account names"},
		{[]Account{a, {Name: "  "}}, "codex", "", both, "route: invalid account names"},
		{[]Account{a}, "codex", "SECRET", []string{"SECRET", "SECRET"}, "route: invalid allowlist"},
		{[]Account{a}, "codex", "", []string{"SECRET", ""}, "route: invalid allowlist"},
	} {
		name, left, err := SelectAccount(tc.accounts, tc.provider, tc.pin, tc.allowed, routeNow)
		if name != "" || left != 0 || err == nil || err.Error() != tc.want {
			t.Errorf("%+v: got %q, %v, %v", tc, name, left, err)
		}
	}
}
