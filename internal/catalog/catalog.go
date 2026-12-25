// Package catalog validates Paletica bundles with immutable level content.
package catalog

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"sort"
	"strings"
)

const (
	MaxFileBytes   = 32 << 20
	MaxBundleBytes = 256 << 20
)

var imageFile = regexp.MustCompile(`^images/[A-Za-z0-9][A-Za-z0-9._-]{0,120}\.json$`)
var targetColor = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
var pigments = map[string]bool{"white": true, "lemon": true, "yellow": true, "orange": true, "red": true, "magenta": true, "violet": true, "ultramarine": true, "phthalo_blue": true, "cerulean": true, "phthalo_green": true, "black": true}

type Image struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Bytes  int    `json:"bytes"`
}
type Color struct {
	ID       string   `json:"id"`
	Target   string   `json:"target"`
	Pigments []string `json:"pigments"`
	Recipe   []int    `json:"recipe"`
	Regions  []string `json:"regions"`
}
type Level struct {
	ID     string  `json:"id"`
	Number int     `json:"number"`
	Image  Image   `json:"image"`
	Colors []Color `json:"colors"`
}
type Bundle struct {
	Schema           int      `json:"schema"`
	Levels           []Level  `json:"levels"`
	ArchivedLevelIDs []string `json:"archivedLevelIds,omitempty"`
}
type Region struct {
	ID          string    `json:"id"`
	D           string    `json:"d"`
	Label       []float64 `json:"label"`
	StrokeAngle *float64  `json:"strokeAngle"`
	StrokeWidth *float64  `json:"strokeWidth"`
}
type Drawing struct {
	ViewBox []float64 `json:"viewBox"`
	Regions []Region  `json:"regions"`
	Lines   []struct {
		D string `json:"d"`
	} `json:"lines"`
}

// Snapshot contains the exact drawing bytes advertised by its API levels.
// It is treated as read-only after loading. File keys are authoring paths;
// Images keys are content-addressed public filenames.
type Snapshot struct {
	Levels   []Level
	Archived map[string]bool
	Images   map[string][]byte
	Files    map[string][]byte
	Manifest []byte
	Release  string
}

func readLimited(root *os.Root, name string) ([]byte, error) {
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", name)
	}
	b, err := io.ReadAll(io.LimitReader(f, MaxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > MaxFileBytes {
		return nil, fmt.Errorf("%s exceeds %d bytes", name, MaxFileBytes)
	}
	return b, nil
}

func decode(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	if err := d.Decode(v); err != nil {
		return err
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return fmt.Errorf("expected exactly one JSON value")
	}
	return nil
}

func Load(dir string) (*Snapshot, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return loadFromRoot(root)
}

func loadFromRoot(root *os.Root) (*Snapshot, error) {
	manifest, err := readLimited(root, "levels.json")
	if err != nil {
		return nil, err
	}
	var bundle Bundle
	if err := decode(manifest, &bundle); err != nil {
		return nil, fmt.Errorf("levels.json: %w", err)
	}
	if bundle.Schema != 1 || bundle.Levels == nil {
		return nil, fmt.Errorf("levels.json requires schema=1 and a levels array")
	}
	s := &Snapshot{Levels: make([]Level, 0, len(bundle.Levels)), Images: map[string][]byte{}, Files: map[string][]byte{}, Manifest: manifest}
	ids := map[string]bool{}
	numbers := map[int]bool{}
	total := len(manifest)
	for _, level := range bundle.Levels {
		if strings.TrimSpace(level.ID) == "" || len(level.ID) > 256 || ids[level.ID] {
			return nil, fmt.Errorf("empty, oversized or duplicate level id %q", level.ID)
		}
		if level.Number < 1 || numbers[level.Number] {
			return nil, fmt.Errorf("level %s: number must be positive and unique", level.ID)
		}
		ids[level.ID] = true
		numbers[level.Number] = true
		if !imageFile.MatchString(level.Image.URL) {
			return nil, fmt.Errorf("level %s: authoring image.url must be images/<filename>.json", level.ID)
		}
		b, ok := s.Files[level.Image.URL]
		if !ok {
			b, err = readLimited(root, level.Image.URL)
			if err != nil {
				return nil, fmt.Errorf("level %s: %w", level.ID, err)
			}
			total += len(b)
			if total > MaxBundleBytes {
				return nil, fmt.Errorf("bundle exceeds %d bytes", MaxBundleBytes)
			}
			s.Files[level.Image.URL] = b
		}
		if err := validateLevel(level, b); err != nil {
			return nil, fmt.Errorf("level %s: %w", level.ID, err)
		}
		hash := sha256.Sum256(b)
		digest := hex.EncodeToString(hash[:])
		name := digest + ".json"
		s.Images[name] = b
		level.Image = Image{URL: "/v1/images/" + name, SHA256: digest, Bytes: len(b)}
		s.Levels = append(s.Levels, level)
	}
	s.Archived = make(map[string]bool)
	for _, id := range bundle.ArchivedLevelIDs {
		if !ids[id] || s.Archived[id] {
			return nil, fmt.Errorf("archivedLevelIds contains unknown or duplicate id %q", id)
		}
		s.Archived[id] = true
	}
	sort.Slice(s.Levels, func(i, j int) bool { return s.Levels[i].Number < s.Levels[j].Number })
	h := sha256.New()
	h.Write(manifest)
	names := make([]string, 0, len(s.Files))
	for name := range s.Files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		fmt.Fprintf(h, "\x00%s\x00%d\x00", name, len(s.Files[name]))
		h.Write(s.Files[name])
	}
	s.Release = hex.EncodeToString(h.Sum(nil))
	return s, nil
}

func validateLevel(level Level, b []byte) error {
	var drawing Drawing
	if err := decode(b, &drawing); err != nil {
		return fmt.Errorf("invalid drawing JSON: %w", err)
	}
	if len(drawing.ViewBox) != 4 {
		return fmt.Errorf("viewBox must contain four numbers")
	}
	for _, v := range drawing.ViewBox {
		if !finite(v) {
			return fmt.Errorf("non-finite viewBox")
		}
	}
	if drawing.ViewBox[2] <= 0 || drawing.ViewBox[2] != drawing.ViewBox[3] {
		return fmt.Errorf("viewBox must be a positive square")
	}
	if len(drawing.Regions) < 1 || len(drawing.Regions) > 254 {
		return fmt.Errorf("drawing requires 1..254 regions")
	}
	regions := map[string]Region{}
	for _, region := range drawing.Regions {
		if strings.TrimSpace(region.ID) == "" {
			return fmt.Errorf("region id is empty")
		}
		if _, ok := regions[region.ID]; ok {
			return fmt.Errorf("duplicate region %q", region.ID)
		}
		if err := validatePath(region.D); err != nil {
			return fmt.Errorf("region %s path: %w", region.ID, err)
		}
		if region.Label != nil {
			if len(region.Label) != 2 || !finite(region.Label[0]) || !finite(region.Label[1]) {
				return fmt.Errorf("region %s: label must contain two finite numbers", region.ID)
			}
			if region.Label[0] < drawing.ViewBox[0] || region.Label[0] > drawing.ViewBox[0]+drawing.ViewBox[2] || region.Label[1] < drawing.ViewBox[1] || region.Label[1] > drawing.ViewBox[1]+drawing.ViewBox[3] {
				return fmt.Errorf("region %s: label outside viewBox", region.ID)
			}
		}
		if region.StrokeAngle != nil && !finite(*region.StrokeAngle) {
			return fmt.Errorf("invalid strokeAngle")
		}
		if region.StrokeWidth != nil && (!finite(*region.StrokeWidth) || *region.StrokeWidth <= 0) {
			return fmt.Errorf("strokeWidth must be positive")
		}
		regions[region.ID] = region
	}
	for _, line := range drawing.Lines {
		if err := validatePath(line.D); err != nil {
			return fmt.Errorf("line path: %w", err)
		}
	}
	if len(level.Colors) < 2 || len(level.Colors) > 50 {
		return fmt.Errorf("colors requires 2..50 entries")
	}
	colorIDs := map[string]bool{}
	owners := map[string]bool{}
	for i, color := range level.Colors {
		if strings.TrimSpace(color.ID) == "" || colorIDs[color.ID] {
			return fmt.Errorf("empty or duplicate color id %q", color.ID)
		}
		colorIDs[color.ID] = true
		if !targetColor.MatchString(color.Target) {
			return fmt.Errorf("color %s: target must be #RRGGBB", color.ID)
		}
		if len(color.Pigments) < 2 || len(color.Pigments) > 5 || len(color.Recipe) != len(color.Pigments) {
			return fmt.Errorf("color %s: expected 2..5 pigments and matching recipe", color.ID)
		}
		sum := 0
		for j, pigment := range color.Pigments {
			if !pigments[pigment] {
				return fmt.Errorf("color %s: unknown pigment %q", color.ID, pigment)
			}
			if color.Recipe[j] < 1 || color.Recipe[j] > 30 {
				return fmt.Errorf("color %s: recipe portions must be 1..30", color.ID)
			}
			sum += color.Recipe[j]
		}
		if sum > 30 {
			return fmt.Errorf("color %s: recipe sum exceeds 30", color.ID)
		}
		if len(color.Regions) == 0 {
			return fmt.Errorf("color %s has no regions", color.ID)
		}
		hasLabel := false
		for _, id := range color.Regions {
			region, ok := regions[id]
			if !ok || owners[id] {
				return fmt.Errorf("color %s: missing or already assigned region %q", color.ID, id)
			}
			owners[id] = true
			hasLabel = hasLabel || region.Label != nil
		}
		if !hasLabel {
			return fmt.Errorf("color %s needs a region label", color.ID)
		}
		for j := 0; j < i; j++ {
			if deltaE00(rgbLab(color.Target), rgbLab(level.Colors[j].Target)) <= 3 {
				return fmt.Errorf("colors %s and %s must have deltaE00 > 3", color.ID, level.Colors[j].ID)
			}
		}
	}
	if len(owners) != len(regions) {
		return fmt.Errorf("every drawing region must belong to exactly one color")
	}
	return nil
}
func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// Compatible preserves level identity/content and the set of published numbers.
// Existing levels may exchange numbers; new levels still append above the old maximum.
func Compatible(previous, next *Snapshot) error {
	if previous == nil {
		return nil
	}
	incoming := map[string]Level{}
	for _, level := range next.Levels {
		incoming[level.ID] = level
	}
	maxNumber := 0
	oldNumbers := map[int]bool{}
	for _, level := range previous.Levels {
		oldNumbers[level.Number] = true
	}
	oldIDs := map[string]bool{}
	for _, level := range previous.Levels {
		oldIDs[level.ID] = true
		if level.Number > maxNumber {
			maxNumber = level.Number
		}
		current, ok := incoming[level.ID]
		if !ok {
			return fmt.Errorf("published level %q cannot be removed", level.ID)
		}
		if !oldNumbers[current.Number] {
			return fmt.Errorf("published level %q must use an existing published number", level.ID)
		}
		// number is the mutable map position; progress and content are keyed by id.
		level.Number = current.Number
		a, _ := json.Marshal(level)
		b, _ := json.Marshal(current)
		if !bytes.Equal(a, b) {
			return fmt.Errorf("published level %q changed; use a new id and append a new number", level.ID)
		}
	}
	for _, level := range next.Levels {
		if !oldIDs[level.ID] && level.Number <= maxNumber {
			return fmt.Errorf("new level %q must have a number above %d", level.ID, maxNumber)
		}
	}
	return nil
}
