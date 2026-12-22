// Package stats validates and persists anonymous game telemetry, not game progress.
package stats

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

const MaxBodyBytes = 128 * 1024

type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return e.Message }
func invalid(message string) error       { return &ValidationError{message} }

type Batch struct {
	PlayerID   string
	Platform   string
	AppVersion string
	SentAt     time.Time
	Events     []Event
}
type Event struct {
	ID      string    `json:"id"`
	Type    string    `json:"type"`
	At      time.Time `json:"at"`
	Level   *int32    `json:"level"`
	LevelID *string   `json:"levelId"`
	PartID  *string   `json:"partId"`
	Parts   *int32    `json:"parts"`
	Replay  *bool     `json:"replay"`
	Score   *float64  `json:"score"`
	Stars   *int16    `json:"stars"`
	Seconds *int32    `json:"seconds"`
	Stage   *string   `json:"stage"`
	Code    *int32    `json:"code"`
	Message *string   `json:"message"`
}

// Player IDs are opaque, including UUIDs and Android-derived hashes. UUIDs and
// 64-character hex hashes are normalized; other valid identifiers retain case.
func NormalizePlayerID(id string) (string, error) {
	if len(id) < 1 || len(id) > 128 {
		return "", invalid("Invalid playerId")
	}
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return "", invalid("Invalid playerId")
		}
	}
	if validUUID(id) || len(id) == 64 && allHex(id) {
		id = strings.ToLower(id)
	}
	return id, nil
}
func allHex(s string) bool {
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}
func validUUID(id string) bool {
	if len(id) != 36 {
		return false
	}
	for _, pos := range []int{8, 13, 18, 23} {
		if id[pos] != '-' {
			return false
		}
	}
	return allHex(strings.ReplaceAll(id, "-", "")) && len(strings.ReplaceAll(id, "-", "")) == 32
}
func text(s string, max int) bool {
	return s != "" && utf8.ValidString(s) && utf8.RuneCountInString(s) <= max && !strings.ContainsRune(s, 0)
}
func utc(t time.Time) bool { return !t.IsZero() && t.Year() >= 1 && t.Year() <= 9999 }

// Decode ignores unknown fields and skips unknown event types. The whole known
// batch is validated before any writes. Syntax errors and semantic errors differ.
func Decode(reader io.Reader) (Batch, error) {
	var wire struct {
		Schema     int               `json:"schema"`
		PlayerID   string            `json:"playerId"`
		Platform   string            `json:"platform"`
		AppVersion string            `json:"appVersion"`
		SentAt     time.Time         `json:"sentAt"`
		Events     []json.RawMessage `json:"events"`
	}
	decoder := json.NewDecoder(reader)
	if err := decoder.Decode(&wire); err != nil {
		return Batch{}, err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return Batch{}, errors.New("multiple JSON values")
		}
		return Batch{}, err
	}
	if wire.Schema != 1 {
		return Batch{}, invalid("schema=1 is required")
	}
	player, err := NormalizePlayerID(wire.PlayerID)
	if err != nil {
		return Batch{}, err
	}
	if wire.Platform != "ios" && wire.Platform != "android" {
		return Batch{}, invalid("Invalid platform")
	}
	if !text(wire.AppVersion, 128) || !utc(wire.SentAt) {
		return Batch{}, invalid("Invalid appVersion or sentAt")
	}
	if len(wire.Events) < 1 || len(wire.Events) > 100 {
		return Batch{}, invalid("events must contain 1 to 100 items")
	}
	result := Batch{PlayerID: player, Platform: wire.Platform, AppVersion: wire.AppVersion, SentAt: wire.SentAt.UTC(), Events: make([]Event, 0, len(wire.Events))}
	for _, raw := range wire.Events {
		var kind struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(raw, &kind); err != nil {
			return Batch{}, invalid("Invalid event object")
		}
		switch kind.Type {
		case "app_open", "level_start", "level_check", "ad_error", "level_error":
		case "":
			return Batch{}, invalid("Event type is required")
		default:
			continue
		}
		var e Event
		if err := json.Unmarshal(raw, &e); err != nil {
			return Batch{}, invalid("Invalid event fields")
		}
		if err := validateEvent(e); err != nil {
			return Batch{}, err
		}
		e.ID = strings.ToLower(e.ID)
		e.At = e.At.UTC()
		result.Events = append(result.Events, e)
	}
	return result, nil
}
func validateEvent(e Event) error {
	if !validUUID(e.ID) || !utc(e.At) {
		return invalid("Invalid event id or at")
	}
	if e.LevelID != nil && !text(*e.LevelID, 256) || e.PartID != nil && !text(*e.PartID, 256) {
		return invalid("Invalid levelId or partId")
	}
	if e.Level != nil && *e.Level < 1 {
		return invalid("Invalid level")
	}
	if e.Message != nil && (!utf8.ValidString(*e.Message) || utf8.RuneCountInString(*e.Message) > 200 || strings.ContainsRune(*e.Message, 0)) {
		return invalid("message must contain at most 200 characters")
	}
	switch e.Type {
	case "level_start", "level_check":
		if e.Level == nil || e.LevelID == nil || e.Parts == nil || *e.Parts < 1 || e.Replay == nil {
			return invalid("Missing level fields")
		}
		if *e.Parts > 1 && e.PartID == nil {
			return invalid("partId is required for a picture")
		}
		if e.Type == "level_check" {
			if e.Score == nil || e.Stars == nil || e.Seconds == nil || *e.Seconds < 0 {
				return invalid("Missing check result")
			}
			score := *e.Score
			if math.IsNaN(score) || math.IsInf(score, 0) || score < 0 || score > 100 || math.Abs(score*100-math.Round(score*100)) > 1e-7 {
				return invalid("Invalid score")
			}
			stars := int16(0)
			switch {
			case score == 100:
				stars = 3
			case score >= 98:
				stars = 2
			case score >= 95:
				stars = 1
			}
			if *e.Stars != stars {
				return invalid("stars do not match score")
			}
		}
	case "ad_error":
		if e.Stage == nil || (*e.Stage != "init" && *e.Stage != "load" && *e.Stage != "show") || e.Message == nil {
			return invalid("Invalid ad error")
		}
	case "level_error":
		if e.Stage == nil || e.Message == nil {
			return invalid("Invalid level error")
		}
		switch *e.Stage {
		case "list":
			if e.Level != nil || e.LevelID != nil {
				return invalid("List errors must not identify a level")
			}
		case "image":
			if e.Level == nil || e.LevelID == nil {
				return invalid("Image errors must identify a level")
			}
		default:
			return invalid("Invalid level error stage")
		}
	}
	return nil
}
