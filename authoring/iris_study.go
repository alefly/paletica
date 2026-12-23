//go:build ignore

// A material-aware authoring study of irises on terracotta. Reads the selected master; writes native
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

func segmented(labels, objects []int, n int) ([]component, []int) {
	keys := make([]int, len(labels))
	for i, k := range labels {
		keys[i] = k*100 + objects[i]
	}
	c, ids := components(keys, n)
	for i := range c {
		c[i].Color /= 100
	}
	return c, ids
}

type guide struct {
	Name   string
	Points []point
}

var leaves = []guide{
	{"upper_stem", []point{{646, 248}, {668, 350}, {695, 520}, {725, 730}, {735, 1000}}},
	{"middle_stem", []point{{790, 443}, {765, 580}, {746, 780}, {740, 1000}}},
	{"lower_stem", []point{{597, 596}, {638, 704}, {684, 865}, {718, 1000}}},
	{"bud", []point{{765, 95}, {778, 185}, {760, 310}, {745, 500}, {740, 720}}},
	{"bent_left_leaf", []point{{480, 758}, {546, 795}, {615, 865}, {676, 947}, {705, 1000}}},
	{"slender_left_leaf", []point{{651, 716}, {673, 810}, {704, 920}, {724, 1000}}},
	{"upright_leaf", []point{{821, 593}, {798, 722}, {769, 874}, {751, 1000}}},
	{"long_right_leaf", []point{{947, 554}, {895, 655}, {838, 810}, {788, 1000}}},
	{"curved_right_leaf", []point{{944, 723}, {898, 743}, {856, 797}, {812, 909}, {787, 1000}}},
}
var throats = []point{{646, 246}, {790, 443}, {597, 596}, {765, 133}}
var flowerCenters = []point{{645, 220}, {790, 430}, {595, 590}, {765, 135}}
var flowerRadii = []point{{155, 140}, {160, 140}, {112, 105}, {28, 60}}
var beards = []point{{610, 235}, {698, 229}, {741, 425}, {840, 440}, {561, 595}, {615, 578}}

func nearestLeaf(x, y float64) (int, int, float64, float64) {
	best := math.Inf(1)
	pick, part, angle := 0, 0, 90.0
	for i, g := range leaves {
		for j := 0; j < len(g.Points)-1; j++ {
			a, b := g.Points[j], g.Points[j+1]
			dx, dy := b.X-a.X, b.Y-a.Y
			t := math.Max(0, math.Min(1, ((x-a.X)*dx+(y-a.Y)*dy)/(dx*dx+dy*dy)))
			d := math.Hypot(x-a.X-t*dx, y-a.Y-t*dy)
			if d < best {
				best = d
				pick = i
				part = j
				angle = math.Atan2(dy, dx) * 180 / math.Pi
			}
		}
	}
	return pick, part, best, angle
}
func flowerAt(x, y float64) (int, float64) {
	pick := 0
	best := math.Inf(1)
	for i, p := range flowerCenters {
		r := flowerRadii[i]
		d := math.Pow((x-p.X)/r.X, 2) + math.Pow((y-p.Y)/r.Y, 2)
		if d < best {
			best = d
			pick = i
		}
	}
	return pick, best
}

type brush struct{ Angle, Min, Max, Factor float64 }

func field(x, y float64, k, object int) (int, brush) {
	switch {
	case k <= 2:
		return 0, brush{15, 28, 58, .9}
	case k == 3:
		if y > 760 {
			a := 55.0
			if x < 450 {
				a = 36
			}
			return 100 + int(a), brush{a, 6, 28, .8}
		}
		centres := []point{{450, 430}, {345, 570}, {425, 705}}
		pick := 0
		best := math.Inf(1)
		for i, p := range centres {
			d := math.Hypot(x-p.X, y-p.Y)
			if d < best {
				best = d
				pick = i
			}
		}
		p := centres[pick]
		a := math.Round(math.Atan2(y-p.Y, x-p.X)*180/math.Pi/45) * 45
		return 110 + pick*9 + int((a+180)/45), brush{a, 6, 28, .8}
	case k >= 9 && k <= 11:
		i, j, _, a := nearestLeaf(x, y)
		return 200 + i*5 + j, brush{math.Round(a*10) / 10, 3.5, 17, .7}
	case k == 12:
		f := object - 30
		if f < 0 || f >= len(throats) {
			f, _ = flowerAt(x, y)
		}
		p := throats[f]
		a := math.Round(math.Atan2(y-p.Y, x-p.X)*180/math.Pi/30) * 30
		return 300 + f*13 + int((a+180)/30), brush{a, 2.8, 5, .65}
	default:
		f := object - 10
		if f < 0 || f >= len(throats) {
			f, _ = flowerAt(x, y)
		}
		if f == 3 {
			return 90, brush{90, 4, 9, .7}
		}
		p := throats[f]
		a := math.Atan2(y-p.Y, x-p.X) * 180 / math.Pi
		bin := int(math.Floor((a+180)/45)) % 8
		return 20 + f*8 + bin, brush{float64(bin)*45 - 157.5, 4.5, 18, .75}
	}
}
func main() {
	dir := flag.String("study", "authoring/studies/terracotta-iris-v2", "Isolated study directory")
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

	// Match the petal value range globally before assigning shades. This keeps
	// source light/dark ordering while using the full confirmed pigment family.
	petalValues := []float64{}
	for p, c := range labs {
		x, y := float64(p%n)*1000/float64(n), float64(p/n)*1000/float64(n)
		_, f := flowerAt(x, y)
		if f < 1.25 && c.B < 7 && c.A > -14 {
			petalValues = append(petalValues, c.L)
		}
	}
	sort.Float64s(petalValues)
	if len(petalValues) == 0 {
		panic("no petal samples")
	}
	low, high := petalValues[len(petalValues)*3/100], petalValues[len(petalValues)*97/100]
	targetLow, targetHigh := refs[4].L, refs[8].L
	nearestPetal := func(c cielab) int {
		c.L = targetLow + math.Max(0, math.Min(1, (c.L-low)/(high-low)))*(targetHigh-targetLow)
		pick := 4
		best := math.Inf(1)
		for k := 4; k <= 8; k++ {
			r := refs[k]
			d := 2*math.Pow(c.L-r.L, 2) + .25*math.Pow(c.A-r.A, 2) + .25*math.Pow(c.B-r.B, 2)
			if d < best {
				best = d
				pick = k
			}
		}
		return pick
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
		flower, fd := flowerAt(x, y)
		leaf, _, ld, _ := nearestLeaf(x, y)
		// Cool blue/violet colour cues are restricted to the real flower/bud area.
		if fd < 1.25 && c.B < 7 && c.A > -14 {
			labels[p] = nearestPetal(c)
			objects[p] = 10 + flower
		} else if (c.A < 9 && c.B > 8 && c.L < 83) || (ld < 12 && c.A < 24 && c.B > 8 && c.L < 82) {
			labels[p], _ = nearest(c, []int{9, 10, 11})
			objects[p] = 20 + leaf
		} else if c.L < 53 && c.A > 10 && c.B < 31 {
			labels[p] = 3
			objects[p] = 1
		} else {
			labels[p], _ = nearest(c, []int{0, 1, 2})
			objects[p] = 0
		}
		for _, b := range beards {
			if math.Pow((x-b.X)/27, 2)+math.Pow((y-b.Y)/14, 2) < 1 && c.B > 31 && c.A < 28 && c.L > 54 {
				labels[p] = 12
				objects[p] = 30 + flower
				break
			}
		}
	}
	// Merge grain within the same subject; long narrow leaves/stems are not
	// removed merely because their area is small.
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
			obj := objects[c.Pixels[0]]
			limit := int(110 * areaScale)
			if obj == 0 {
				limit = int(650 * areaScale)
			}
			if obj == 1 {
				limit = int(90 * areaScale)
			}
			if obj >= 20 {
				limit = int(35 * areaScale)
			}
			if c.Color == 12 {
				limit = int(12 * areaScale)
			}
			if len(c.Pixels) >= limit {
				continue
			}
			votes := map[int]int{}
			for _, p := range c.Pixels {
				for _, q := range neighbors(p, n) {
					other := ids[q]
					if other != id && objects[q] == obj {
						votes[other]++
					}
				}
			}
			keys := []int{}
			for k := range votes {
				keys = append(keys, k)
			}
			sort.Ints(keys)
			best, score := -1, -1.0
			for _, other := range keys {
				if len(comps[other].Pixels) < len(c.Pixels) {
					continue
				}
				v := float64(votes[other]) / (1 + math.Sqrt(distance(refs[c.Color], refs[comps[other].Color]))/12)
				if v > score {
					best = other
					score = v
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
					q := (y+dy)*n + x + dx
					if objects[q] == objects[p] {
						votes[labels[q]]++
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
	paintIDs := make([]int, len(labels))
	flows := map[int]brush{}
	for p, k := range labels {
		x, y := float64(p%n)*1000/float64(n), float64(p/n)*1000/float64(n)
		sector, setting := field(x, y, k, objects[p])
		paintIDs[p] = k*1000 + sector
		flows[sector] = setting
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
	regions := []region{}
	keys := []int{}
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	for _, key := range keys {
		k := key / 1000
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
		name := fmt.Sprintf("%s_flow_%03d", palette[k].ID, key%1000)
		deepest := all[0]
		for _, p := range all {
			if depth[p] > depth[deepest] {
				deepest = p
			}
		}
		spec := flows[key%1000]
		angle := spec.Angle
		width := math.Max(spec.Min, math.Min(spec.Max, float64(depth[deepest])*1000/float64(n)*spec.Factor))

		r := region{ID: name, D: strings.TrimSpace(d.String()), Angle: angle, Width: math.Round(width*10) / 10}
		marker := markers[k]
		if marker >= 0 && paintIDs[marker] == key {
			r.Label = []float64{(float64(marker%n) + .5) * 1000 / float64(n), (float64(marker/n) + .5) * 1000 / float64(n)}
		}
		regions = append(regions, r)
		palette[k].Regions = append(palette[k].Regions, name)
	}
	must(os.MkdirAll(filepath.Join(*dir, "images"), 0755))
	write(filepath.Join(*dir, "images/terracotta_iris_004_v2.json"), map[string]any{"viewBox": []int{0, 0, 1000, 1000}, "regions": regions, "lines": []any{}})
	colors := []map[string]any{}
	for _, s := range palette {
		if len(s.Regions) == 0 {
			continue
		}
		colors = append(colors, map[string]any{"id": s.ID, "target": s.Target, "pigments": s.Pigments, "recipe": s.Recipe, "regions": s.Regions})
	}
	write(filepath.Join(*dir, "levels.json"), map[string]any{"schema": 1, "levels": []any{map[string]any{"id": "terracotta_iris_004_v2", "number": 4, "image": map[string]string{"url": "images/terracotta_iris_004_v2.json"}, "colors": colors}}})
	write(filepath.Join(*dir, "report.json"), map[string]any{"shades": len(colors), "nativeRegions": len(regions), "connectedPatches": len(comps), "grid": n, "sharedBoundaryVertices": len(adj), "clientRendererChecked": false, "petalValueNormalization": map[string]float64{"sourceLowL": low, "sourceHighL": high, "targetLowL": targetLow, "targetHighL": targetHigh}})
	fmt.Printf("Study: %d shades, %d native regions, %d visible patches\n", len(colors), len(regions), len(comps))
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
