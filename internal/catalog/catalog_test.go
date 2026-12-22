package catalog

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func fixture(t *testing.T, count int) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "images"), 0755); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../examples/demo/levels.json")
	if err != nil {
		t.Fatal(err)
	}
	var b Bundle
	if err := json.Unmarshal(raw, &b); err != nil {
		t.Fatal(err)
	}
	base := b.Levels[0]
	b.Levels = nil
	for i := 1; i <= count; i++ {
		level := base
		level.ID = fmt.Sprintf("test_%d", i)
		level.Number = i
		b.Levels = append(b.Levels, level)
	}
	if count == 0 {
		b.Levels = []Level{}
	}
	encoded, _ := json.Marshal(b)
	if err := os.WriteFile(filepath.Join(dir, "levels.json"), encoded, 0644); err != nil {
		t.Fatal(err)
	}
	drawing, err := os.ReadFile("../../examples/demo/images/demo_sun_01.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "images", "demo_sun_01.json"), drawing, 0644); err != nil {
		t.Fatal(err)
	}
	return dir
}
func mutate(t *testing.T, dir string, fn func(*Bundle)) {
	t.Helper()
	path := filepath.Join(dir, "levels.json")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var bundle Bundle
	if err := json.Unmarshal(b, &bundle); err != nil {
		t.Fatal(err)
	}
	fn(&bundle)
	b, _ = json.Marshal(bundle)
	if err := os.WriteFile(path, b, 0644); err != nil {
		t.Fatal(err)
	}
}
func TestLoadAndValidate(t *testing.T) {
	s, err := Load(fixture(t, 2))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Levels) != 2 || len(s.Images) != 1 {
		t.Fatalf("levels=%d images=%d", len(s.Levels), len(s.Images))
	}
	for _, level := range s.Levels {
		b := s.Images[strings.TrimPrefix(level.Image.URL, "/v1/images/")]
		digest := sha256.Sum256(b)
		if level.Image.Bytes != len(b) || level.Image.SHA256 != hex.EncodeToString(digest[:]) {
			t.Fatal("image metadata differs from exact response bytes")
		}
	}
}
func TestInvalidBundles(t *testing.T) {
	cases := map[string]func(*Bundle){
		"schema":                   func(b *Bundle) { b.Schema = 2 },
		"missing array":            func(b *Bundle) { b.Levels = nil },
		"duplicate level id":       func(b *Bundle) { b.Levels[1].ID = b.Levels[0].ID },
		"duplicate number":         func(b *Bundle) { b.Levels[1].Number = 1 },
		"negative number":          func(b *Bundle) { b.Levels[0].Number = -1 },
		"unknown pigment":          func(b *Bundle) { b.Levels[0].Colors[0].Pigments[0] = "new_pigment" },
		"empty colors":             func(b *Bundle) { b.Levels[0].Colors = nil },
		"one color":                func(b *Bundle) { b.Levels[0].Colors = b.Levels[0].Colors[:1] },
		"duplicate color":          func(b *Bundle) { b.Levels[0].Colors[1].ID = "s1" },
		"recipe length":            func(b *Bundle) { b.Levels[0].Colors[0].Recipe = []int{1} },
		"recipe negative":          func(b *Bundle) { b.Levels[0].Colors[0].Recipe = []int{-1, 2} },
		"recipe overflow":          func(b *Bundle) { b.Levels[0].Colors[0].Recipe = []int{30, 1} },
		"bad hex":                  func(b *Bundle) { b.Levels[0].Colors[0].Target = "orange" },
		"indistinguishable shades": func(b *Bundle) { b.Levels[0].Colors[0].Target = b.Levels[0].Colors[1].Target },
		"missing region":           func(b *Bundle) { b.Levels[0].Colors[0].Regions = []string{"missing"} },
		"unassigned region":        func(b *Bundle) { b.Levels[0].Colors[0].Regions = []string{"sun"} },
		"duplicate region":         func(b *Bundle) { b.Levels[0].Colors[0].Regions = []string{"sun", "sun"} },
		"no label": func(b *Bundle) {
			b.Levels[0].Colors[0].Regions = []string{"sun_reflection"}
			b.Levels[0].Colors[1].Regions = []string{"sky", "sun"}
		},
		"traversal":     func(b *Bundle) { b.Levels[0].Image.URL = "images/../../secret.json" },
		"external file": func(b *Bundle) { b.Levels[0].Image.URL = "https://example.org/image.json" },
	}
	for name, fn := range cases {
		t.Run(name, func(t *testing.T) {
			dir := fixture(t, 2)
			mutate(t, dir, fn)
			if _, err := Load(dir); err == nil {
				t.Fatal("invalid bundle accepted")
			}
		})
	}
}
func TestDrawingValidation(t *testing.T) {
	cases := map[string]func(*Drawing){
		"viewBox length": func(d *Drawing) { d.ViewBox = []float64{0, 0, 100} },
		"not square":     func(d *Drawing) { d.ViewBox[3] = 999 },
		"empty regions":  func(d *Drawing) { d.Regions = nil },
		"too many regions": func(d *Drawing) {
			for len(d.Regions) < 255 {
				d.Regions = append(d.Regions, d.Regions[0])
			}
		},
		"duplicate region": func(d *Drawing) { d.Regions[1].ID = d.Regions[0].ID },
		"missing label":    func(d *Drawing) { d.Regions[1].Label = nil },
		"label size":       func(d *Drawing) { d.Regions[0].Label = []float64{1} },
		"label outside":    func(d *Drawing) { d.Regions[0].Label = []float64{-1, 10} },
		"negative brush":   func(d *Drawing) { v := -1.0; d.Regions[0].StrokeWidth = &v },
		"bad path":         func(d *Drawing) { d.Regions[0].D = "M0 0 N1 2" },
		"bad line":         func(d *Drawing) { d.Lines[0].D = "L0 0" },
	}
	for name, fn := range cases {
		t.Run(name, func(t *testing.T) {
			dir := fixture(t, 1)
			path := filepath.Join(dir, "images", "demo_sun_01.json")
			b, _ := os.ReadFile(path)
			var d Drawing
			json.Unmarshal(b, &d)
			fn(&d)
			b, _ = json.Marshal(d)
			os.WriteFile(path, b, 0644)
			if _, err := Load(dir); err == nil {
				t.Fatal("invalid drawing accepted")
			}
		})
	}
}
func TestPublicationCompatibilityAndRefresh(t *testing.T) {
	source := fixture(t, 1)
	content := filepath.Join(t.TempDir(), "content")
	first, err := Publish(source, content)
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(content)
	if err != nil {
		t.Fatal(err)
	}
	same, err := Publish(source, content)
	if err != nil || same != first {
		t.Fatal("identical publication must be idempotent", err)
	}
	// A changed recipe must not alter the live pointer.
	mutate(t, source, func(b *Bundle) { b.Levels[0].Colors[0].Recipe = []int{3, 1} })
	if _, err := Publish(source, content); err == nil {
		t.Fatal("mutated existing level accepted")
	}
	name, _ := currentName(content)
	if name != first {
		t.Fatal("failed publication changed current")
	}
	secondSource := fixture(t, 2)
	second, err := Publish(secondSource, content)
	if err != nil {
		t.Fatal(err)
	}
	if second == first {
		t.Fatal("new level did not change release")
	}
	s, err := store.Current()
	if err != nil || len(s.Levels) != 2 {
		t.Fatal("hot catalog refresh failed", err)
	}
	// Bad data keeps serving the last good snapshot and reports unhealthy.
	os.WriteFile(filepath.Join(content, "current"), []byte(strings.Repeat("0", 64)), 0644)
	s, err = store.Current()
	if err == nil || s.Release != second {
		t.Fatal("bad pointer must retain the last good release")
	}
	os.WriteFile(filepath.Join(content, "current"), []byte(first), 0644)
	s, err = store.Current()
	if err == nil || s.Release != second {
		t.Fatal("catalog rollback removing levels must be rejected")
	}
}
func TestPublishedDeletionAndNumberReuseRejected(t *testing.T) {
	previous, err := Load(fixture(t, 2))
	if err != nil {
		t.Fatal(err)
	}
	shorter, err := Load(fixture(t, 1))
	if err != nil {
		t.Fatal(err)
	}
	if Compatible(previous, shorter) == nil {
		t.Fatal("published deletion accepted")
	}
	source := fixture(t, 3)
	mutate(t, source, func(b *Bundle) { b.Levels[0].Number = 10; b.Levels[1].Number = 20; b.Levels[2].Number = 15 })
	next, err := Load(source)
	if err != nil {
		t.Fatal(err)
	}
	oldDir := fixture(t, 2)
	mutate(t, oldDir, func(b *Bundle) { b.Levels[0].Number = 10; b.Levels[1].Number = 20 })
	old, _ := Load(oldDir)
	if Compatible(old, next) == nil {
		t.Fatal("insertion before the last published number accepted")
	}
}
func TestPublicationLock(t *testing.T) {
	content := t.TempDir()
	os.Mkdir(filepath.Join(content, ".publish-lock"), 0700)
	if _, err := Publish(fixture(t, 1), content); err == nil {
		t.Fatal("concurrent publisher lock ignored")
	}
}
func TestConcurrentReaders(t *testing.T) {
	content := t.TempDir()
	Publish(fixture(t, 1), content)
	store, err := NewStore(content)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				s, err := store.Current()
				if err != nil || len(s.Levels) != 1 {
					t.Errorf("snapshot read: %v", err)
					return
				}
			}
		}()
	}
	wg.Wait()
}
func TestSVGPaths(t *testing.T) {
	valid := []string{"M0 0H1000V1000H0Z", "m.5 -.2 10 20z", "M0,0 C1 2 3 4 5 6 S7 8 9 10 Q1 2 3 4 T5 6", "M0 0 A30 40 0 1 0 50 60", "M0 0l1e2 -2.5e-2"}
	for _, p := range valid {
		if err := validatePath(p); err != nil {
			t.Errorf("valid path %q: %v", p, err)
		}
	}
	invalid := []string{"", "L0 0", "M0", "M0 0Z1", "M0,,0", "M0 0,", "M0 0X1 2", "M0 0A1 1 0 2 0 1 1", "M0 0A-1 1 0 1 0 1 1", "M0 0A1 1 0 10 1 1", "M0 0L1e999 2"}
	for _, p := range invalid {
		if validatePath(p) == nil {
			t.Errorf("invalid path accepted: %q", p)
		}
	}
}
func TestCIEDE2000ReferencePairs(t *testing.T) {
	// Sharma et al. supplemental dataset (2005); checks hue wrap, zero chroma,
	// direction and the implementation's reference precision.
	pairs := []struct {
		a, b [3]float64
		want float64
	}{
		{[3]float64{50, 2.6772, -79.7751}, [3]float64{50, 0, -82.7485}, 2.0425},
		{[3]float64{50, 3.1571, -77.2803}, [3]float64{50, 0, -82.7485}, 2.8615},
		{[3]float64{50, 2.8361, -74.0200}, [3]float64{50, 0, -82.7485}, 3.4412},
		{[3]float64{50, -1.3802, -84.2814}, [3]float64{50, 0, -82.7485}, 1},
		{[3]float64{50, 0, 0}, [3]float64{50, -1, 2}, 2.3669},
		{[3]float64{50, 2.49, -.001}, [3]float64{50, -2.49, .001}, 7.1792},
		{[3]float64{50, 2.49, -.001}, [3]float64{50, -2.49, .0011}, 7.2195},
		{[3]float64{50, -.001, 2.49}, [3]float64{50, .0010, -2.49}, 4.8045},
		{[3]float64{50, -.001, 2.49}, [3]float64{50, .0011, -2.49}, 4.7461},
	}
	for _, p := range pairs {
		got := deltaE00(p.a, p.b)
		if math.Abs(got-p.want) > .0001 {
			t.Errorf("deltaE00=%f, want %f", got, p.want)
		}
		if math.Abs(got-deltaE00(p.b, p.a)) > 1e-10 {
			t.Error("distance is not symmetric")
		}
	}
	black, white := rgbLab("#000000"), rgbLab("#FFFFFF")
	if math.Abs(black[0]) > 1e-9 || math.Abs(white[0]-100) > 1e-4 {
		t.Fatal("sRGB to Lab conversion failed")
	}
}

func TestBundleCannotReadSymlinkOutsideRoot(t *testing.T) {
	dir := fixture(t, 1)
	outside := t.TempDir()
	drawing, err := os.ReadFile(filepath.Join(dir, "images", "demo_sun_01.json"))
	if err != nil {
		t.Fatal(err)
	}
	external := filepath.Join(outside, "image.json")
	if err := os.WriteFile(external, drawing, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(external, filepath.Join(dir, "images", "outside.json")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	mutate(t, dir, func(b *Bundle) { b.Levels[0].Image.URL = "images/outside.json" })
	if _, err := Load(dir); err == nil {
		t.Fatal("bundle escaped its resource root through a symlink")
	}
}
