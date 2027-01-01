package ofstats

import (
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestParseUsage(t *testing.T) {
	data := []byte(`{"version":1,"days":7,"extra":{"version":2},"accounts":[
  {"name":"z","partial":true,"unknown":null,"days":[
   {"day":"2024-03-01","tokens":9223372036854775807,"other":[]},
   {"day":"2024-02-29","tokens":0}
  ]},
  {"name":"a","partial":false,"days":[{"day":"2024-03-01","tokens":42}]},
  {"name":"empty","partial":false,"days":[]}
 ]}`)
	want := []Usage{
		{Name: "z", Partial: true, Days: []Day{{"2024-02-29", 0}, {"2024-03-01", math.MaxInt64}}},
		{Name: "a", Days: []Day{{"2024-03-01", 42}}},
		{Name: "empty", Days: []Day{}},
	}
	got, err := ParseUsage(data)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, %v; want %#v", got, err, want)
	}
	got, err = ParseUsage([]byte(`{"version":1,"days":1,"accounts":[]}`))
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("empty accounts: %#v, %v", got, err)
	}
}

func TestParseUsageInvalid(t *testing.T) {
	const row = `{"day":"2024-02-29","tokens":0}`
	const account = `{"name":"PRIVATE","partial":false,"days":[` + row + `]}`
	const report = `{"version":1,"days":2,"accounts":[` + account + `]}`
	reject := func(t *testing.T, input string) {
		t.Helper()
		got, err := ParseUsage([]byte(input))
		if got != nil || err == nil {
			t.Fatalf("expected nil result and error, got %#v, %v", got, err)
		}
		if strings.Contains(err.Error(), "PRIVATE") || strings.Contains(err.Error(), "2024-02-29") ||
			strings.Contains(err.Error(), "9223372036854775808") {
			t.Fatalf("input leaked: %v", err)
		}
	}
	for _, tc := range []struct {
		key, value string
		invalid    []string
	}{
		{"version", "1", []string{"0", "2", "-1", "1.0", "1e0", `"1"`, "true"}},
		{"days", "2", []string{"0", "-1", "1.5", "1e2", "9223372036854775808", `"2"`, "[]"}},
		{"accounts", "[" + account + "]", []string{"{}", "[null]", "[1]", "[" + account + "," + account + "]"}},
		{"name", `"PRIVATE"`, []string{`""`, `"  "`, "1", "false"}},
		{"partial", "false", []string{`"false"`, "0", "{}"}},
		{"days", "[" + row + "]", []string{"{}", "[null]", "[true]", "[" + row + "," + row + "]"}},
		{"day", `"2024-02-29"`, []string{`"2023-02-29"`, `"2024-2-01"`, `"2024-04-31"`, `"2024-02-29T00:00:00Z"`, `"PRIVATE"`, "1"}},
		{"tokens", "0", []string{"-1", "0.1", "1.0", "1e2", "9223372036854775808", `"0"`, "true"}},
	} {
		t.Run(tc.key, func(t *testing.T) {
			field := `"` + tc.key + `":` + tc.value
			if strings.Count(report, field) != 1 {
				t.Fatal("ambiguous fixture")
			}
			reject(t, strings.Replace(report, field, `"unknown":0`, 1))
			for _, bad := range append(tc.invalid, "null") {
				t.Run(bad, func(t *testing.T) {
					reject(t, strings.Replace(report, field, `"`+tc.key+`":`+bad, 1))
				})
			}
		})
	}
	for _, input := range []string{"", "null", "[]", "PRIVATE", report + " {}", report[:len(report)-1], strings.Replace(report, "PRIVATE", "\xff", 1)} {
		reject(t, input)
	}
}
