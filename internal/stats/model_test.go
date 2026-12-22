package stats

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

func example(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("../../examples/stats/batch.json")
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
func TestDecodeContractAndFutureEvents(t *testing.T) {
	raw := example(t)
	b, err := Decode(strings.NewReader(raw))
	if err != nil || len(b.Events) != 5 {
		t.Fatalf("contract example: %v %+v", err, b)
	}
	if b.Events[2].Score == nil || *b.Events[2].Score != 98.41 || *b.Events[2].Stars != 2 {
		t.Fatal("check result changed")
	}
	var wire map[string]any
	if err = json.Unmarshal([]byte(raw), &wire); err != nil {
		t.Fatal(err)
	}
	wire["playerId"] = strings.Repeat("A", 64)
	wire["newField"] = map[string]any{"ignored": true}
	wire["events"] = append(wire["events"].([]any), map[string]any{"type": "future_event", "anything": true})
	encoded, _ := json.Marshal(wire)
	b, err = Decode(strings.NewReader(string(encoded)))
	if err != nil || len(b.Events) != 5 || b.PlayerID != strings.Repeat("a", 64) {
		t.Fatal("Android/future fields", err, b)
	}
	wire["events"] = []any{map[string]any{"type": "future_event"}}
	encoded, _ = json.Marshal(wire)
	b, err = Decode(strings.NewReader(string(encoded)))
	if err != nil || len(b.Events) != 0 {
		t.Fatal("future types must be skipped", err)
	}
}
func TestDecodeInvalidBatches(t *testing.T) {
	cases := []struct {
		name   string
		change func(map[string]any)
	}{
		{"schema", func(b map[string]any) { b["schema"] = 2 }},
		{"player", func(b map[string]any) { b["playerId"] = "bad/id" }},
		{"platform", func(b map[string]any) { b["platform"] = "unknown" }},
		{"version", func(b map[string]any) { b["appVersion"] = "" }},
		{"empty", func(b map[string]any) { b["events"] = []any{} }},
		{"too many", func(b map[string]any) {
			e := b["events"].([]any)[0]
			list := make([]any, 101)
			for i := range list {
				list[i] = e
			}
			b["events"] = list
		}},
		{"event id", func(b map[string]any) { b["events"].([]any)[0].(map[string]any)["id"] = "not-uuid" }},
		{"timestamp", func(b map[string]any) { delete(b["events"].([]any)[0].(map[string]any), "at") }},
		{"missing replay", func(b map[string]any) { delete(b["events"].([]any)[1].(map[string]any), "replay") }},
		{"score", func(b map[string]any) { b["events"].([]any)[2].(map[string]any)["score"] = 100.01 }},
		{"score precision", func(b map[string]any) { b["events"].([]any)[2].(map[string]any)["score"] = 98.419 }},
		{"stars", func(b map[string]any) { b["events"].([]any)[2].(map[string]any)["stars"] = 3 }},
		{"negative duration", func(b map[string]any) { b["events"].([]any)[2].(map[string]any)["seconds"] = -1 }},
		{"message", func(b map[string]any) { b["events"].([]any)[3].(map[string]any)["message"] = strings.Repeat("я", 201) }},
		{"stage", func(b map[string]any) { b["events"].([]any)[3].(map[string]any)["stage"] = "unknown" }},
		{"list with level", func(b map[string]any) { b["events"].([]any)[4].(map[string]any)["stage"] = "list" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var wire map[string]any
			json.Unmarshal([]byte(example(t)), &wire)
			tc.change(wire)
			raw, _ := json.Marshal(wire)
			if _, err := Decode(strings.NewReader(string(raw))); err == nil {
				t.Fatal("invalid batch accepted")
			}
		})
	}
	for _, raw := range []string{"", "invalid JSON", example(t) + "{}"} {
		if _, err := Decode(strings.NewReader(raw)); err == nil {
			t.Fatal("invalid JSON accepted")
		}
	}
}
func TestPlayerIDsAndOrdinaryLevels(t *testing.T) {
	for _, id := range []string{"0B8F6C1E-5D0A-4F0E-9A53-3C1D5A7E2F10", strings.Repeat("a", 64), "opaque-player_1"} {
		if _, err := NormalizePlayerID(id); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"", "a/b", "with space", strings.Repeat("x", 129), "a\x00"} {
		if _, err := NormalizePlayerID(id); err == nil {
			t.Fatal("bad identifier accepted")
		}
	}
	var wire map[string]any
	json.Unmarshal([]byte(example(t)), &wire)
	e := wire["events"].([]any)[2].(map[string]any)
	e["parts"] = 1
	e["partId"] = nil
	e["levelId"] = "gen1_3"
	e["stars"] = 3
	e["score"] = 100
	wire["events"] = []any{e}
	raw, _ := json.Marshal(wire)
	if _, err := Decode(strings.NewReader(string(raw))); err != nil {
		t.Fatal(err)
	}
	e["score"] = 94.99
	e["stars"] = 0
	e["seconds"] = 0
	raw, _ = json.Marshal(wire)
	if _, err := Decode(strings.NewReader(string(raw))); err != nil {
		t.Fatal(err)
	}
	_, err := Decode(strings.NewReader(`{"schema":1}`))
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatal("semantic error must be identifiable")
	}
}
