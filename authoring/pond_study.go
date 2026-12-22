//go:build ignore

// A material-aware authoring study of three ducks on water. Reads the selected master; writes native
// schema=1 vector regions, never a replacement bitmap or client shader.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type point struct{ X, Y float64 }
type rgb struct{ R, G, B float64 }
type cielab struct{ L, A, B float64 }
type swatch struct {
	ID        string   `json:"id"`
	Reference string   `json:"reference"`
	Target    string   `json:"target"`
	Material  string   `json:"material"`
	Pigments  []string `json:"pigments"`
	Recipe    []int    `json:"recipe"`
	Regions   []string `json:"regions"`
}
type region struct {
	ID    string    `json:"id"`
	D     string    `json:"d"`
	Label []float64 `json:"label,omitempty"`
	Angle float64   `json:"strokeAngle"`
	Width float64   `json:"strokeWidth"`
}
type component struct {
	Color  int
	Pixels []int
}

func must(e error) {
	if e != nil {
		panic(e)
	}
}
func write(path string, v any) {
	b, e := json.MarshalIndent(v, "", "  ")
	must(e)
	must(os.WriteFile(path, append(b, '\n'), 0644))
}
func lab(c rgb) cielab {
	f := func(v float64) float64 {
		if v <= .04045 {
			return v / 12.92
		}
		return math.Pow((v+.055)/1.055, 2.4)
	}
	r, g, b := f(c.R), f(c.G), f(c.B)
	t := func(v float64) float64 {
		if v > 216.0/24389 {
			return math.Cbrt(v)
		}
		return (24389.0/27*v + 16) / 116
	}
	x, y, z := t((.4124564*r+.3575761*g+.1804375*b)/.95047), t(.2126729*r+.7151522*g+.0721750*b), t((.0193339*r+.1191920*g+.9503041*b)/1.08883)
	return cielab{116*y - 16, 500 * (x - y), 200 * (y - z)}
}
func hexlab(h string) cielab {
	var r, g, b uint8
	_, e := fmt.Sscanf(h, "#%02x%02x%02x", &r, &g, &b)
	must(e)
	return lab(rgb{float64(r) / 255, float64(g) / 255, float64(b) / 255})
}
func distance(a, b cielab) float64 {
	return math.Pow(a.L-b.L, 2) + .6*math.Pow(a.A-b.A, 2) + .6*math.Pow(a.B-b.B, 2)
}
func neighbors(p, n int) []int {
	x, y := p%n, p/n
	v := make([]int, 0, 4)
	if x > 0 {
		v = append(v, p-1)
	}
	if x < n-1 {
		v = append(v, p+1)
	}
	if y > 0 {
		v = append(v, p-n)
	}
	if y < n-1 {
		v = append(v, p+n)
	}
	return v
}
func components(labels []int, n int) ([]component, []int) {
	ids := make([]int, len(labels))
	for i := range ids {
		ids[i] = -1
	}
	out := []component{}
	for start := range labels {
		if ids[start] >= 0 {
			continue
		}
		id := len(out)
		c := component{Color: labels[start], Pixels: []int{start}}
		ids[start] = id
		for head := 0; head < len(c.Pixels); head++ {
			for _, q := range neighbors(c.Pixels[head], n) {
				if ids[q] < 0 && labels[q] == c.Color {
					ids[q] = id
					c.Pixels = append(c.Pixels, q)
				}
			}
		}
		out = append(out, c)
	}
	return out, ids
}
func inside(x, y float64, polygon []point) bool {
	hit := false
	for i, a := range polygon {
		b := polygon[(i+1)%len(polygon)]
		if (a.Y > y) != (b.Y > y) && x < (b.X-a.X)*(y-a.Y)/(b.Y-a.Y)+a.X {
			hit = !hit
		}
	}
	return hit
}

// These broad spatial hints identify the three subjects. Their final outlines
// come from the master colours, not geometric duck templates.
var birds = [][]point{
	{{180, 470}, {210, 480}, {265, 494}, {328, 460}, {425, 447}, {520, 454}, {610, 475}, {685, 515}, {677, 480}, {647, 433}, {640, 385}, {655, 340}, {700, 300}, {755, 286}, {812, 302}, {852, 345}, {868, 397}, {900, 430}, {939, 467}, {914, 481}, {862, 455}, {843, 486}, {844, 540}, {875, 600}, {898, 660}, {886, 711}, {810, 749}, {688, 767}, {532, 773}, {386, 758}, {290, 731}, {234, 690}, {209, 625}, {193, 555}},
	{{12, 371}, {21, 320}, {46, 265}, {40, 224}, {52, 173}, {76, 129}, {115, 98}, {155, 89}, {191, 102}, {215, 127}, {228, 158}, {224, 198}, {215, 229}, {206, 251}, {254, 242}, {298, 249}, {337, 275}, {351, 315}, {338, 350}, {281, 371}, {193, 387}, {96, 391}},
	{{412, 122}, {445, 140}, {489, 141}, {540, 146}, {590, 160}, {597, 134}, {595, 111}, {610, 86}, {634, 72}, {656, 75}, {669, 98}, {666, 113}, {692, 133}, {688, 143}, {659, 129}, {659, 158}, {674, 183}, {680, 212}, {645, 227}, {566, 228}, {491, 219}, {446, 197}, {423, 166}},
}
var bills = [][]point{
	{{832, 369}, {854, 374}, {875, 406}, {908, 438}, {935, 461}, {929, 478}, {900, 472}, {861, 451}, {815, 416}, {813, 395}},
	{{177, 184}, {214, 174}, {216, 211}, {203, 249}, {190, 244}, {187, 221}},
	{{652, 95}, {665, 101}, {675, 117}, {694, 131}, {686, 141}, {663, 128}, {649, 117}},
}
var eyes = []point{{791, 351}, {195, 156}, {642, 94}}

func subject(x, y float64) int {
	for i, p := range birds {
		if inside(x, y, p) {
			return i + 1
		}
	}
	return 0
}
func eyeAt(x, y float64) int {
	for i, p := range eyes {
		r := []float64{13, 7, 5}[i]
		if math.Hypot(x-p.X, y-p.Y) < r {
			return i + 1
		}
	}
	return 0
}
func segmented(labels, objects []int, n int) ([]component, []int) {
	keys := make([]int, len(labels))
	for i, k := range labels {
		keys[i] = k*10 + objects[i]
	}
	c, ids := components(keys, n)
	for i := range c {
		c[i].Color /= 10
	}
	return c, ids
}
func flow(x, y float64, obj, k int) (int, float64) {
	if obj == 0 {
		for _, v := range []struct{ x, y, rx, ry float64 }{{580, 690, 420, 180}, {175, 340, 230, 100}, {570, 211, 190, 60}} {
			dx, dy := (x-v.x)/v.rx, (y-v.y)/v.ry
			r := math.Hypot(dx, dy)
			if r > .85 && r < 1.32 {
				theta := math.Atan2(dy, dx)
				angle := math.Atan2(v.ry*math.Cos(theta), -v.rx*math.Sin(theta)) * 180 / math.Pi
				for angle > 90 {
					angle -= 180
				}
				for angle < -90 {
					angle += 180
				}
				angle = math.Round(math.Max(-75, math.Min(75, angle))/15) * 15
				return 1 + int((angle+75)/15), angle
			}
		}
		return 0, 0
	}
	if k == 3 {
		return 90 + obj, 0
	}
	if k >= 8 {
		return 80 + obj, []float64{35, 80, 35}[obj-1]
	}
	base := obj * 20
	if obj == 1 {
		switch {
		case y < 340:
			return base + 1, -25
		case y < 405:
			return base + 2, 20
		case x > 705 && y < 490:
			return base + 3, 110
		case x > 735 && y < 645:
			return base + 4, 72
		case x < 330:
			return base + 5, 48
		case y < 565:
			return base + 6, -8
		case y < 660:
			return base + 7, 32
		default:
			return base + 8, 12
		}
	}
	if obj == 2 {
		switch {
		case y < 160:
			return base + 1, -30
		case x < 125 && y < 270:
			return base + 2, 80
		case y < 240:
			return base + 3, 65
		case x < 135:
			return base + 4, -45
		case y < 315:
			return base + 5, -18
		default:
			return base + 6, 18
		}
	}
	switch {
	case y < 125:
		return base + 1, 20
	case x > 600 && y < 193:
		return base + 2, 80
	case x < 480:
		return base + 3, 40
	default:
		return base + 4, 5
	}
}
func main() {
	dir := flag.String("study", "authoring/studies/quiet-pond-v2", "Isolated study directory")
	flag.Parse()
	grid := flag.Int("grid", 0, "Optional processing grid; 0 keeps source resolution, unrelated to viewBox")
	raw, e := os.ReadFile(filepath.Join(*dir, "palette.json"))
	must(e)
	var palette []swatch
	must(json.Unmarshal(raw, &palette))
	refs := []cielab{}
	for _, s := range palette {
		refs = append(refs, hexlab(s.Reference))
	}
	f, e := os.Open(filepath.Join(*dir, "master.png"))
	must(e)
	source, _, e := image.Decode(f)
	must(e)
	f.Close()
	bounds := source.Bounds()
	n := bounds.Dx()
	if *grid > 0 {
		n = *grid
	}
	areaScale := float64(n*n) / (640 * 640)
	pixels := make([]rgb, n*n)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			var c rgb
			for dy := 0; dy < 2; dy++ {
				for dx := 0; dx < 2; dx++ {
					r, g, b, _ := source.At(bounds.Min.X+(2*x+dx)*bounds.Dx()/(2*n), bounds.Min.Y+(2*y+dy)*bounds.Dy()/(2*n)).RGBA()
					c.R += float64(r) / 65535 / 4
					c.G += float64(g) / 65535 / 4
					c.B += float64(b) / 65535 / 4
				}
			}
			pixels[y*n+x] = c
		}
	}
	labs := make([]cielab, n*n)
	for i, c := range pixels {
		labs[i] = lab(c)
	}
	// Bilateral smoothing suppresses painted grain while retaining material edges.
	for pass := 0; pass < 2; pass++ {
		next := make([]cielab, len(labs))
		for p, c := range labs {
			x, y := p%n, p/n
			var a cielab
			weight := 0.0
			for dy := -3; dy <= 3; dy++ {
				for dx := -3; dx <= 3; dx++ {
					q := max(0, min(n-1, y+dy))*n + max(0, min(n-1, x+dx))
					v := labs[q]
					w := math.Exp(-float64(dx*dx+dy*dy)/10 - distance(c, v)/120)
					a.L += v.L * w
					a.A += v.A * w
					a.B += v.B * w
					weight += w
				}
			}
			next[p] = cielab{a.L / weight, a.A / weight, a.B / weight}
		}
		labs = next
	}
	labels := make([]int, len(labs))
	objects := make([]int, len(labs))
	nearest := func(c cielab, ks []int) (int, float64) {
		pick := ks[0]
		best := math.Inf(1)
		for _, k := range ks {
			d := distance(c, refs[k])
			if d < best {
				best = d
				pick = k
			}
		}
		return pick, best
	}
	for p, c := range labs {
		x, y := float64(p%n)*1000/float64(n), float64(p/n)*1000/float64(n)
		water, wd := nearest(c, []int{0, 1, 2, 3})
		feather, fd := nearest(c, []int{4, 5, 6, 7})
		obj := subject(x, y)
		if obj > 0 && fd < wd+25 {
			objects[p] = obj
			labels[p] = feather
		} else {
			objects[p] = 0
			labels[p] = water
			reflection, rd := nearest(c, []int{4, 5, 6})
			if c.B > 8 && rd < wd {
				labels[p] = reflection
			}
		}
		for i, bill := range bills {
			if inside(x, y, bill) && c.A > 4 && c.B > 24 {
				labels[p], _ = nearest(c, []int{8, 9})
				objects[p] = i + 1
			}
		}
		if obj := eyeAt(x, y); obj > 0 && c.L < 57 {
			labels[p] = 3
			objects[p] = obj
		}
	}
	// Suppress painted grain within each subject/material; preserve small eyes and bills.
	for pass := 0; pass < 6; pass++ {
		comps, ids := segmented(labels, objects, n)
		changes := 0
		order := make([]int, len(comps))
		for i := range order {
			order[i] = i
		}
		sort.Slice(order, func(i, j int) bool { return len(comps[order[i]].Pixels) < len(comps[order[j]].Pixels) })
		for _, id := range order {
			c := comps[id]
			object := objects[c.Pixels[0]]
			limit := int(110 * areaScale)
			if object == 0 {
				limit = int(400 * areaScale)
			}
			if object > 0 && c.Color == 3 {
				limit = 0
			}
			if c.Color >= 8 {
				limit = int(25 * areaScale)
			}
			if len(c.Pixels) >= limit {
				continue
			}
			votes := map[int]int{}
			for _, p := range c.Pixels {
				for _, q := range neighbors(p, n) {
					other := ids[q]
					if other != id && objects[q] == object {
						votes[other]++
					}
				}
			}
			best, score := -1, -1.0
			keys := []int{}
			for k := range votes {
				keys = append(keys, k)
			}
			sort.Ints(keys)
			for _, other := range keys {
				if len(comps[other].Pixels) < len(c.Pixels) {
					continue
				}
				s := float64(votes[other]) / (1 + math.Sqrt(distance(refs[c.Color], refs[comps[other].Color]))/12)
				if s > score {
					best = other
					score = s
				}
			}
			if best >= 0 {
				for _, p := range c.Pixels {
					labels[p] = comps[best].Color
				}
				changes++
			}
		}
		if changes == 0 {
			break
		}
	}
	// Local same-material majority pass rounds pixel staircases without erasing silhouettes.
	for pass := 0; pass < 2; pass++ {
		next := append([]int(nil), labels...)
		for p := range labels {
			x, y := p%n, p/n
			if x == 0 || y == 0 || x == n-1 || y == n-1 {
				continue
			}
			votes := make([]int, len(palette))
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					k := labels[(y+dy)*n+x+dx]
					if objects[(y+dy)*n+x+dx] == objects[p] {
						votes[k]++
					}
				}
			}
			winner := labels[p]
			for k, v := range votes {
				if v > votes[winner] {
					winner = k
				}
			}
			next[p] = winner
		}
		labels = next
	}
	// A small contact shadow follows each extracted body/water boundary. It shares
	// the dark navy eye pigment rather than introducing a tiny extra colour task.
	bodies, bodyIDs := components(objects, n)
	largest := map[int]int{}
	for id, b := range bodies {
		if b.Color > 0 {
			previous, ok := largest[b.Color]
			if !ok || len(b.Pixels) > len(bodies[previous].Pixels) {
				largest[b.Color] = id
			}
		}
	}
	for obj := 1; obj <= 3; obj++ {
		last := make([]int, n)
		for x := range last {
			last[x] = -1
		}
		for p, o := range objects {
			if o == obj && bodyIDs[p] == largest[obj] {
				last[p%n] = max(last[p%n], p/n)
			}
		}
		for x, yy := range last {
			xx := float64(x) * 1000 / float64(n)
			y := float64(yy) * 1000 / float64(n)
			lo, hi, miny := 220.0, 870.0, 560.0
			if obj == 2 {
				lo, hi, miny = 40, 340, 320
			}
			if obj == 3 {
				lo, hi, miny = 450, 660, 195
			}
			if xx < lo || xx > hi || y < miny {
				continue
			}
			t := (xx - lo) / (hi - lo)
			width := int(math.Sin(math.Pi*t) * []float64{8, 4, 2.5}[obj-1] * float64(n) / 1000)
			for dy := 1; dy <= width; dy++ {
				if yy+dy >= n {
					break
				}
				p := (yy+dy)*n + x
				if objects[p] == 0 {
					labels[p] = 3
				}
			}
		}
	}
	// One shade can have multiple local brush directions without adding tasks.
	paintIDs := make([]int, len(labels))
	angles := map[int]float64{}
	for p, k := range labels {
		x, y := float64(p%n)*1000/float64(n), float64(p/n)*1000/float64(n)
		sector, angle := flow(x, y, objects[p], k)
		paintIDs[p] = k*100 + sector
		angles[sector] = angle
	}
	comps, ids := components(paintIDs, n)
	// Tiny disconnected fragments share a native region with the same material,
	// shade and direction; they never become separate numbered tasks.
	groups := map[int][]int{}
	for id, c := range comps {
		groups[c.Color] = append(groups[c.Color], id)
	}
	// Shared grid vertices are relaxed ONCE for all regions. Adjacent contours use
	// identical vertices in reverse order: no independent cubic overshoot/gaps.
	stride := n + 1
	points := make([]point, stride*stride)
	adj := map[int][]int{}
	add := func(a, b int) { adj[a] = append(adj[a], b); adj[b] = append(adj[b], a) }
	for y := 0; y <= n; y++ {
		for x := 0; x <= n; x++ {
			p := y*stride + x
			points[p] = point{float64(x), float64(y)}
			if x < n && (y == 0 || y == n || ids[(y-1)*n+x] != ids[y*n+x]) {
				add(p, p+1)
			}
			if y < n && (x == 0 || x == n || ids[y*n+x-1] != ids[y*n+x]) {
				add(p, p+stride)
			}
		}
	}
	for pass := 0; pass < 24; pass++ {
		next := append([]point(nil), points...)
		for p, ns := range adj {
			if len(ns) != 2 || p%stride == 0 || p%stride == n || p/stride == 0 || p/stride == n {
				continue
			}
			a, b := points[ns[0]], points[ns[1]]
			v := points[p]
			next[p] = point{v.X*.5 + (a.X+b.X)*.25, v.Y*.5 + (a.Y+b.Y)*.25}
		}
		points = next
	}
	// A distance transform gives a safe visible label and a local brush width.
	depth := make([]int, n*n)
	for p := range labels {
		depth[p] = 10000
		x, y := p%n, p/n
		if x == 0 || y == 0 || x == n-1 || y == n-1 {
			depth[p] = 0
		}
		for _, q := range neighbors(p, n) {
			if paintIDs[q] != paintIDs[p] {
				depth[p] = 0
			}
		}
		if x > 0 {
			depth[p] = min(depth[p], depth[p-1]+1)
		}
		if y > 0 {
			depth[p] = min(depth[p], depth[p-n]+1)
		}
	}
	for p := len(labels) - 1; p >= 0; p-- {
		if p%n < n-1 {
			depth[p] = min(depth[p], depth[p+1]+1)
		}
		if p/n < n-1 {
			depth[p] = min(depth[p], depth[p+n]+1)
		}
	}
	markers := make([]int, len(palette))
	for i := range markers {
		markers[i] = -1
	}
	for p, k := range labels {
		if markers[k] < 0 || depth[p] > depth[markers[k]] {
			markers[k] = p
		}
	}
	{
		preferred := -1
		for p, k := range labels {
			if k == 3 && objects[p] == 0 && (preferred < 0 || depth[p] > depth[preferred]) {
				preferred = p
			}
		}
		if preferred >= 0 && depth[preferred] >= 2 {
			markers[3] = preferred
		}
	}
	regions := []region{}
	keys := []int{}
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	for _, key := range keys {
		k := key / 100
		var all []int
		var d strings.Builder
		for _, id := range groups[key] {
			c := comps[id]
			all = append(all, c.Pixels...)
			d.WriteString(contour(c, ids, id, n, points))
			d.WriteByte(' ')
		}
		if len(all) == 0 {
			continue
		}
		name := fmt.Sprintf("%s_flow_%02d", palette[k].ID, key%100)
		deepest := all[0]
		for _, p := range all {
			if depth[p] > depth[deepest] {
				deepest = p
			}
		}
		sector := key % 100
		angle := angles[sector]
		width := math.Max(5, math.Min(32, float64(depth[deepest])*1000/float64(n)*.85))
		switch {
		case sector >= 90:
			width = 2.4
		case sector >= 80:
			width = 4.5
		case sector >= 20:
			width = math.Max(5, math.Min(18, width))
		default:
			width = math.Max(5, math.Min(36, width))
		}

		r := region{ID: name, D: strings.TrimSpace(d.String()), Angle: angle, Width: math.Round(width*10) / 10}
		marker := markers[k]
		if marker >= 0 && paintIDs[marker] == key {
			r.Label = []float64{(float64(marker%n) + .5) * 1000 / float64(n), (float64(marker/n) + .5) * 1000 / float64(n)}
		}
		regions = append(regions, r)
		palette[k].Regions = append(palette[k].Regions, name)
	}
	must(os.MkdirAll(filepath.Join(*dir, "images"), 0755))
	write(filepath.Join(*dir, "images/quiet_pond_003_v2.json"), map[string]any{"viewBox": []int{0, 0, 1000, 1000}, "regions": regions, "lines": []any{}})
	colors := []map[string]any{}
	for _, s := range palette {
		if len(s.Regions) == 0 {
			panic("empty shade " + s.ID)
		}
		colors = append(colors, map[string]any{"id": s.ID, "target": s.Target, "pigments": s.Pigments, "recipe": s.Recipe, "regions": s.Regions})
	}
	write(filepath.Join(*dir, "levels.json"), map[string]any{"schema": 1, "levels": []any{map[string]any{"id": "quiet_pond_003_v2", "number": 3, "image": map[string]string{"url": "images/quiet_pond_003_v2.json"}, "colors": colors}}})
	write(filepath.Join(*dir, "report.json"), map[string]any{"shades": len(palette), "nativeRegions": len(regions), "connectedPatches": len(comps), "grid": n, "sharedBoundaryVertices": len(adj), "clientRendererChecked": false})
	fmt.Printf("Study: %d shades, %d native regions, %d visible patches\n", len(palette), len(regions), len(comps))
}
func contour(c component, ids []int, id, n int, points []point) string {
	stride := n + 1
	edges := map[int][]int{}
	add := func(x, y, xx, yy int) { a, b := y*stride+x, yy*stride+xx; edges[a] = append(edges[a], b) }
	for _, p := range c.Pixels {
		x, y := p%n, p/n
		if y == 0 || ids[p-n] != id {
			add(x, y, x+1, y)
		}
		if x == n-1 || ids[p+1] != id {
			add(x+1, y, x+1, y+1)
		}
		if y == n-1 || ids[p+n] != id {
			add(x+1, y+1, x, y+1)
		}
		if x == 0 || ids[p-1] != id {
			add(x, y+1, x, y)
		}
	}
	keys := []int{}
	for p := range edges {
		keys = append(keys, p)
	}
	sort.Ints(keys)
	var out strings.Builder
	direction := func(a, b int) int {
		if b-a == 1 {
			return 0
		}
		if b-a == stride {
			return 1
		}
		if b-a == -1 {
			return 2
		}
		return 3
	}
	for _, start := range keys {
		for len(edges[start]) > 0 {
			p := start
			prev := 0
			first := true
			for steps := 0; steps < 200000; steps++ {
				v := points[p]
				if first {
					fmt.Fprintf(&out, "M%.3f %.3f", v.X*1000/float64(n), v.Y*1000/float64(n))
					first = false
				} else {
					fmt.Fprintf(&out, "L%.3f %.3f", v.X*1000/float64(n), v.Y*1000/float64(n))
				}
				ns := edges[p]
				if len(ns) == 0 {
					panic("open boundary")
				}
				pick := 0
				priority := func(d int) int {
					switch (d - prev + 4) % 4 {
					case 1:
						return 0
					case 0:
						return 1
					case 3:
						return 2
					}
					return 3
				}
				for j := 1; j < len(ns); j++ {
					if priority(direction(p, ns[j])) < priority(direction(p, ns[pick])) {
						pick = j
					}
				}
				next := ns[pick]
				edges[p] = append(ns[:pick], ns[pick+1:]...)
				prev = direction(p, next)
				p = next
				if p == start {
					break
				}
			}
			out.WriteString("Z ")
		}
	}
	return out.String()
}
