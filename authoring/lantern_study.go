//go:build ignore

// A material-aware authoring study of a freestanding lantern. Reads the selected master; writes native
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

type brush struct{ Angle, Min, Max, Factor float64 }

var roof = []point{{609, 246}, {700, 196}, {799, 245}, {747, 248}, {662, 251}}
var housing = []point{{626, 246}, {778, 244}, {756, 376}, {658, 377}}
var front = []point{{667, 250}, {743, 248}, {733, 364}, {679, 365}}
var leafAxes = []struct{ X, Y, Angle float64 }{
	{504, 25, 0}, {620, 30, -30}, {744, 20, 55}, {838, 25, -50}, {911, 45, 75}, {974, 130, -25},
	{456, 121, 15}, {534, 136, 0}, {632, 115, 30}, {678, 156, -40}, {788, 142, 30}, {837, 184, -50}, {875, 211, 60}, {901, 244, -15}, {871, 294, 45}, {834, 325, -25}, {823, 370, -45},
	{457, 203, -30}, {510, 219, 15}, {559, 252, 35}, {624, 241, -25}, {589, 286, 30}, {543, 308, 0}, {501, 337, 15}, {438, 326, 40}, {392, 310, -5}, {395, 380, -55},
	{587, 370, 25}, {614, 412, -40}, {675, 435, 10}, {748, 397, -20}, {802, 434, 45}, {847, 463, 10}, {774, 505, -50}, {719, 527, 45}, {657, 488, 10}, {605, 482, -40}, {542, 460, 20}, {475, 471, -35}, {413, 464, 20},
	{468, 520, -50}, {505, 555, -20}, {580, 542, 30}, {621, 580, -20}, {658, 622, -40}, {741, 586, 35}, {778, 625, -25}, {717, 640, 10}, {652, 665, -20}, {596, 641, -45}, {545, 635, -20}, {602, 686, 20}, {485, 654, -30},
}

func leafAxis(x, y float64) float64 {
	best := math.Inf(1)
	a := 0.0
	for _, p := range leafAxes {
		d := math.Hypot(x-p.X, y-p.Y)
		if d < best {
			best = d
			a = p.Angle
		}
	}
	return a
}
func field(x, y float64, k, obj int, axis float64) (int, brush) {
	switch obj {
	case 0:
		if y < 550 && k == 2 {
			return 1, brush{25, 18, 48, .85}
		}
		return 0, brush{90, 26, 62, .9}
	case 1:
		a := math.Round(axis/15) * 15
		return 100 + int((a+90)/15), brush{a, 5, 22, .75}
	case 2:
		return 30, brush{90, 10, 34, .8}
	case 3:
		return 40, brush{-28, 5, 16, .8}
	case 4:
		return 41, brush{28, 5, 16, .8}
	case 5:
		return 50, brush{90, 7, 22, .8}
	case 6:
		return 51, brush{82, 5, 13, .75}
	case 7:
		if x < 700 {
			return 60, brush{82, 2.8, 6, .7}
		}
		return 61, brush{98, 2.8, 6, .7}
	case 8:
		return 62, brush{0, 3, 8, .7}
	case 9:
		return 70, brush{90, 6, 11, .75}
	case 10:
		return 80, brush{90, 1.7, 3.5, .7}
	}
	panic("unknown material")
}
func main() {
	dir := flag.String("study", "authoring/studies/garden-lantern-v2", "Isolated study directory")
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
	rawLabs := append([]cielab(nil), labs...)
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
		labels[p], _ = nearest(c, []int{0, 1, 2, 3})
		objects[p] = 0
		if c.B > 13 && c.A < 7 && (x > 330 || y < 250) {
			labels[p], _ = nearest(c, []int{4, 5, 6, 7, 8, 9, 10})
			objects[p] = 1
		}
		if x > 880-.09*y && c.B > 7 && c.A < 14 && c.L < 64 {
			labels[p], _ = nearest(c, []int{4, 5, 6, 7})
			objects[p] = 2
		}
		if inside(x, y, roof) && c.A < 10 && c.B > 5 && c.L < 73 {
			labels[p], _ = nearest(c, []int{4, 6, 7})
			objects[p] = 3
			if x > 700 {
				objects[p] = 4
			}
		}
		if inside(x, y, housing) && c.B > 12 && c.A < 25 && c.L > 66 {
			labels[p] = 12
			objects[p] = 6
			if inside(x, y, front) {
				objects[p] = 5
				if c.L > 83 {
					labels[p] = 11
				}
			}
		}
		if inside(x, y, housing) && c.A < 10 && c.B > 5 && c.L < 70 {
			labels[p], _ = nearest(c, []int{4, 6, 7})
			objects[p] = 7
		}
		if x > 657 && x < 755 && y > 363 && y < 382 && c.A < 10 && c.B > 5 && c.L < 73 {
			labels[p], _ = nearest(c, []int{4, 6, 7})
			objects[p] = 8
		}
		if x > 680 && x < 734 && y > 377 && y < 398 && c.A < 10 && c.B > 5 && c.L < 70 {
			labels[p], _ = nearest(c, []int{4, 6, 7})
			objects[p] = 8
		}
		if x > 693 && x < 729 && y > 392 && c.A < 8 && c.B > 8 && c.L < 70 {
			labels[p], _ = nearest(c, []int{4, 6, 7})
			objects[p] = 9
		}
	}
	// Preserve only long narrow source rain marks, not arbitrary warm flecks.
	rainMask := make([]int, len(labs))
	for p := range labs {
		x, y := p%n, p/n
		xx, yy := float64(x)*1000/float64(n), float64(y)*1000/float64(n)
		if objects[p] != 0 || !(xx < 350 || yy > 720) || x < 6 || x >= n-6 || y < 6 || y >= n-6 {
			continue
		}
		var centreL, centreB, sideL, sideB float64
		for dy := -5; dy <= 5; dy++ {
			c := rawLabs[(y+dy)*n+x]
			a, b := rawLabs[(y+dy)*n+x-5], rawLabs[(y+dy)*n+x+5]
			centreL += c.L
			centreB += c.B
			sideL += (a.L + b.L) / 2
			sideB += (a.B + b.B) / 2
		}
		if (centreL-sideL)/11 > .5 && (centreB-sideB)/11 > 1.5 {
			rainMask[p] = 1
		}
	}
	rainComps, _ := components(rainMask, n)
	type rainCandidate struct {
		pixels []int
		height float64
	}
	candidates := []rainCandidate{}
	for _, c := range rainComps {
		if c.Color != 1 {
			continue
		}
		minx, miny, maxx, maxy := n, n, 0, 0
		for _, p := range c.Pixels {
			minx = min(minx, p%n)
			maxx = max(maxx, p%n)
			miny = min(miny, p/n)
			maxy = max(maxy, p/n)
		}
		w, h := float64(maxx-minx+1)*1000/float64(n), float64(maxy-miny+1)*1000/float64(n)
		if h > 12 && w < 7 && h > 5*w {
			candidates = append(candidates, rainCandidate{c.Pixels, h})
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].height > candidates[j].height })
	rainCount := min(12, len(candidates))
	for _, c := range candidates[:rainCount] {
		for _, p := range c.pixels {
			objects[p] = 10
			labels[p] = 3
		}
	}
	// Clean brush-grain inside each material while preserving the frame/post.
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
			limit := int(90 * areaScale)
			switch obj {
			case 0:
				limit = int(500 * areaScale)
			case 2:
				limit = int(180 * areaScale)
			case 3, 4, 7, 8, 9:
				limit = int(12 * areaScale)
			case 5, 6:
				limit = int(50 * areaScale)
			case 10:
				limit = 0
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
	// Each painted leaf mass gets a source-shape axis guided by authored leaves.
	axes := make([]float64, len(labels))
	leafComps, _ := segmented(labels, objects, n)
	for _, c := range leafComps {
		if objects[c.Pixels[0]] != 1 {
			continue
		}
		var cx, cy, xx, yy, xy float64
		minx, miny, maxx, maxy := n, n, 0, 0
		for _, p := range c.Pixels {
			cx += float64(p % n)
			cy += float64(p / n)
			minx = min(minx, p%n)
			maxx = max(maxx, p%n)
			miny = min(miny, p/n)
			maxy = max(maxy, p/n)
		}
		cx /= float64(len(c.Pixels))
		cy /= float64(len(c.Pixels))
		for _, p := range c.Pixels {
			x, y := float64(p%n)-cx, float64(p/n)-cy
			xx += x * x
			yy += y * y
			xy += x * y
		}
		a := leafAxis(cx*1000/float64(n), cy*1000/float64(n))
		pca := .5 * math.Atan2(2*xy, xx-yy) * 180 / math.Pi
		diff := pca - a
		for diff > 90 {
			diff -= 180
		}
		for diff < -90 {
			diff += 180
		}
		anisotropy := math.Hypot(xx-yy, 2*xy) / math.Max(1, xx+yy)
		if anisotropy > .25 && math.Abs(diff) < 25 && float64(maxx-minx)*1000/float64(n) < 95 && float64(maxy-miny)*1000/float64(n) < 95 {
			a += .4 * diff
		}
		for _, p := range c.Pixels {
			axes[p] = a
		}
	}
	paintIDs := make([]int, len(labels))
	flows := map[int]brush{}
	for p, k := range labels {
		x, y := float64(p%n)*1000/float64(n), float64(p/n)*1000/float64(n)
		sector, setting := field(x, y, k, objects[p], axes[p])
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
	write(filepath.Join(*dir, "images/garden_lantern_005_v2.json"), map[string]any{"viewBox": []int{0, 0, 1000, 1000}, "regions": regions, "lines": []any{}})
	colors := []map[string]any{}
	for _, s := range palette {
		if len(s.Regions) == 0 {
			continue
		}
		colors = append(colors, map[string]any{"id": s.ID, "target": s.Target, "pigments": s.Pigments, "recipe": s.Recipe, "regions": s.Regions})
	}
	write(filepath.Join(*dir, "levels.json"), map[string]any{"schema": 1, "levels": []any{map[string]any{"id": "garden_lantern_005_v2", "number": 5, "image": map[string]string{"url": "images/garden_lantern_005_v2.json"}, "colors": colors}}})
	write(filepath.Join(*dir, "report.json"), map[string]any{"shades": len(colors), "nativeRegions": len(regions), "connectedPatches": len(comps), "grid": n, "sharedBoundaryVertices": len(adj), "clientRendererChecked": false, "retainedRainMarks": rainCount})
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
