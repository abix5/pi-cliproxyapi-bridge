package main

import (
	"encoding/json"
	"testing"
)

func TestWeeklyResetSelection(t *testing.T) {
	const whole = "2026-12-17T11:47:45Z"
	const offset = "2026-12-17T12:47:45+01:00"
	for _, tc := range []struct {
		name, buckets string
		count         int
		fraction      float64
		reset         string
	}{
		{"whole before fractional", `{"bucketId":"a-weekly","remainingFraction":0.3,"resetTime":"2026-12-17T11:47:45.100Z"},
		{"bucketId":"b-weekly","remainingFraction":0.3,"resetTime":"2026-12-17T11:47:45Z"}`, 2, 0.3, whole},
		{"equal instants use stable ID", `{"bucketId":"z-weekly","remainingFraction":0.3,"resetTime":"2026-12-17T11:47:45Z"},
		{"bucketId":"a-weekly","remainingFraction":0.3,"resetTime":"2026-12-17T12:47:45+01:00"}`, 2, 0.3, offset},
		{"known before unknown", `{"window":"weekly","remainingFraction":0.2},
		{"window":" WEEKLY ","remainingFraction":0.2,"resetTime":"2026-12-17T11:47:45Z"}`, 2, 0.2, whole},
		{"omitted requires evidence", `{"window":"weekly"},{"window":"weekly","resetTime":"invalid"},
		{"bucketId":" Gemini-WEEKLY ","resetTime":"2026-12-17T11:47:45Z"}`, 1, 0, whole},
		{"invalid and absent", `{"window":"weekly"},{"window":"weekly","resetTime":"invalid"}`, 0, 0, ""},
		{"fraction retained without reset", `{"window":"weekly","remainingFraction":0.3,"resetTime":"invalid"},
		{"window":"weekly","remainingFraction":0.4,"resetTime":"2026-12-17T11:47:45Z"}`, 2, 0.3, ""},
		{"lower clamp", `{"window":"weekly","remainingFraction":-0.1}`, 1, 0, ""},
		{"upper clamp", `{"window":"weekly","remainingFraction":1.2}`, 1, 1, ""},
		{"explicit nonweekly wins over suffix", `{"window":"5h","bucketId":"x-weekly","remainingFraction":0.1},{"bucketId":"weekly-x","remainingFraction":0.1}`, 0, 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var payload antigravitySummaryPayload
			if err := json.Unmarshal([]byte(`{"groups":[{"buckets":[`+tc.buckets+`]}]}`), &payload); err != nil {
				t.Fatal(err)
			}
			g, ok := antigravityWeeklyGroup(payload)
			if ok != (tc.count > 0) || len(g.Models) != tc.count || g.RemainingFraction != tc.fraction || g.ResetTime != tc.reset {
				t.Fatalf("weekly group: %+v ok=%v", g, ok)
			}
			for _, m := range g.Models {
				if m.ResetTime == "invalid" || m.RemainingFraction < 0 || m.RemainingFraction > 1 {
					t.Errorf("invalid row: %+v", m)
				}
			}
		})
	}
}
