package ofstats

import (
	"reflect"
	"strings"
	"testing"
)

const quotaSample = `{"version":1,"accounts":[{"name":"SECRET-name","agent":"cli","state":"ready","plan":"pro","limits":[{"title":"daily","used":45.5,"resets":null}]}]}`

func TestParseQuota(t *testing.T) {
	data := []byte(`{
		"version": 1, "extra": true,
		"accounts": [
			{"name":"z","agent":"cli","state":"ready","plan":"pro","extra":{},
			 "limits":[
				{"title":"hour","used":0,"resets":null,"left":"ignored"},
				{"title":"day","used":45.5,"resets":"tomorrow","extra":[1]},
				{"title":"week","used":1e2,"resets":""}
			 ]},
			{"name":"a","agent":"app","state":"idle","plan":"free","limits":[]}
		]
	}`)
	want := []Account{
		{Name: "z", Agent: "cli", State: "ready", Plan: "pro", Limits: []Limit{
			{Title: "hour"}, {Title: "day", Used: 45.5, Resets: "tomorrow"}, {Title: "week", Used: 100},
		}},
		{Name: "a", Agent: "app", State: "idle", Plan: "free", Limits: []Limit{}},
	}
	got, err := ParseQuota(data)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, %v; want %#v", got, err, want)
	}
	got, err = ParseQuota([]byte(`{"version":1,"accounts":[]}`))
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("empty accounts: got %#v, %v", got, err)
	}
}

func quotaReject(t *testing.T, data string) {
	t.Helper()
	got, err := ParseQuota([]byte(data))
	if err == nil || got != nil {
		t.Fatalf("expected error without partial results, got %#v, %v", got, err)
	}
	if strings.Contains(err.Error(), "SECRET") || strings.Contains(err.Error(), "1e999") {
		t.Fatalf("input leaked in error: %v", err)
	}
}

func TestParseQuotaRequiredFields(t *testing.T) {
	for _, key := range []string{"version", "accounts", "name", "agent", "state", "plan", "limits", "title", "used", "resets"} {
		t.Run(key, func(t *testing.T) {
			field := `"` + key + `":`
			quotaReject(t, strings.Replace(quotaSample, field, `"unknown":`, 1))
			invalid := []string{"{}", "false"}
			if key == "plan" {
				invalid = append(invalid, `""`)
			} else if key != "resets" {
				invalid = append(invalid, "null", `""`)
			}
			for _, value := range invalid {
				quotaReject(t, strings.Replace(quotaSample, field, field+value+`,"unknown":`, 1))
			}
		})
	}
}

func TestParseQuotaInvalidNumbers(t *testing.T) {
	for _, v := range []string{"0", "2", "1.0", "1e0", `"1"`} {
		quotaReject(t, strings.Replace(quotaSample, `"version":1`, `"version":`+v, 1))
	}
	for _, v := range []string{"-1", "101", "100.000000000000001", "-1e-400", "1e-400", "1e999", "NaN", "Infinity", `"45.5"`} {
		quotaReject(t, strings.Replace(quotaSample, "45.5", v, 1))
	}
}

func TestParseQuotaInvalidInput(t *testing.T) {
	account := quotaSample[strings.Index(quotaSample, "[")+1 : len(quotaSample)-2]
	for _, data := range []string{
		"", "null", "[]", `{"SECRET":`, quotaSample + " SECRET", quotaSample + " {}",
		strings.Replace(quotaSample, account, account+","+account, 1),
		strings.Replace(quotaSample, account, account+",null", 1),
		strings.Replace(quotaSample, `"limits":[`, `"limits":[null,`, 1),
		strings.Replace(quotaSample, `"SECRET-name"`, `"   "`, 1),
		strings.Replace(quotaSample, `"resets":null`, `"resets":123`, 1),
	} {
		quotaReject(t, data)
	}
}
