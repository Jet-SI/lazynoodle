package tui

import (
	"math"
	"testing"
)

func TestTeamSpend(t *testing.T) {
	tests := []struct {
		name, plan         string
		records            []record
		usd                float64
		reported, sessions int
	}{
		{"empty plan", "", []record{
			{Order: "", ReportedUSD: 1},
			{Order: "-child", ReportedUSD: 2},
		}, 0, 0, 0},
		{"empty history", "p", nil, 0, 0, 0},
		{"order boundary before deduplication", "p", []record{
			{Order: "p2", ID: "a", ReportedUSD: 99},
			{Order: "p", ID: "a", ReportedUSD: 0.25},
			{Order: "p-build-review", ID: "b", ReportedUSD: 1},
			{Order: "other-p", ReportedUSD: 3},
		}, 1.25, 2, 2},
		{"highest valid report across orders", "p", []record{
			{Order: "p", ID: "a"},
			{Order: "p-build", ID: "a", ReportedUSD: 1},
			{Order: "p-build", ID: "a", ReportedUSD: 4},
			{Order: "p", ID: "a", ReportedUSD: 2},
			{Order: "p", ID: "a", ReportedUSD: math.Inf(1)},
			{Order: "p", ID: "b", ReportedUSD: math.NaN()},
			{Order: "p", ID: "b", ReportedUSD: 0.5},
		}, 4.5, 2, 2},
		{"missing reports still count", "p", []record{
			{Order: "p", ID: "a"},
			{Order: "p", ID: "a", ReportedUSD: -1},
			{Order: "p", ID: "b", ReportedUSD: math.Inf(-1)},
			{Order: "p", ID: "c", ReportedUSD: math.Inf(1)},
			{Order: "p", ID: "d", ReportedUSD: math.NaN()},
		}, 0, 0, 4},
		{"anonymous sessions are independent", "p", []record{
			{Order: "p", ReportedUSD: 1},
			{Order: "p", ReportedUSD: 1},
			{Order: "p"},
		}, 2, 2, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			usd, reported, sessions := teamSpend(tt.plan, archive{Records: tt.records})
			if usd != tt.usd || reported != tt.reported || sessions != tt.sessions {
				t.Fatalf("got (%g, %d, %d), want (%g, %d, %d)", usd, reported, sessions, tt.usd, tt.reported, tt.sessions)
			}
		})
	}
}
