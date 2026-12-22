//go:build ignore

// A material-aware authoring study. Reads the selected master; writes native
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

var leafHints = [][]point{
	{{120, 120}, {150, 65}, {230, 32}, {330, 30}, {410, 65}, {475, 130}, {565, 175}, {475, 200}, {350, 201}, {260, 170}, {185, 130}},
	{{70, 460}, {95, 340}, {160, 245}, {275, 170}, {365, 160}, {440, 180}, {500, 180}, {492, 255}, {450, 310}, {400, 352}, {300, 380}, {180, 425}},
	{{635, 215}, {700, 165}, {800, 155}, {900, 200}, {960, 300}, {980, 405}, {920, 375}, {855, 325}, {780, 255}, {700, 230}},
	{{105, 724}, {180, 755}, {270, 730}, {355, 747}, {420, 795}, {470, 876}, {550, 938}, {450, 940}, {340, 925}, {220, 890}, {150, 840}},
}
var fruitHints = [][]point{
	{{105, 635}, {110, 555}, {145, 423}, {185, 350}, {295, 307}, {430, 310}, {510, 360}, {570, 450}, {572, 514}, {495, 609}, {465, 704}, {340, 719}, {235, 700}, {170, 663}},
	{{470, 412}, {478, 306}, {510, 241}, {570, 198}, {658, 185}, {760, 200}, {820, 252}, {866, 328}, {880, 395}, {910, 440}, {860, 500}, {805, 532}, {715, 550}, {637, 533}, {548, 492}},
	{{440, 630}, {448, 545}, {487, 476}, {555, 436}, {625, 425}, {701, 440}, {765, 487}, {800, 548}, {823, 620}, {818, 690}, {770, 750}, {690, 789}, {610, 800}, {528, 770}, {473, 723}},
}

func material(p cielab, x, y float64) string {
	if p.A < -3 && p.B > 12 && p.L < 84 {
		return "leaf"
	}
	x *= 1000
	y *= 1000
	for _, hint := range leafHints {
		if inside(x, y, hint) && p.A < 9 && p.B > 9 && p.B < 55 && p.L < 87 {
			return "leaf"
		}
	}
	for _, hint := range fruitHints {
		if inside(x, y, hint) && p.B > 15 {
			return "fruit"
		}
	}
	// A warm narrow twig is part of the still life, not a cloth shadow.
	if y < 245 && x > 530 && p.B > 23 && p.L < 73 {
		return "fruit"
	}
	return "linen"
}
func main() {
	dir := flag.String("study", "authoring/studies/lemon-linen-v2", "Isolated study directory")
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
	for p, c := range labs {
		m := material(c, float64(p%n)/float64(n), float64(p/n)/float64(n))
		best := math.Inf(1)
		for k, s := range palette {
			if s.Material != m {
				continue
			}
			d := distance(c, refs[k])
			if d < best {
				best = d
				labels[p] = k
			}
		}
	}
	// Remove isolated texture, but never merge a leaf/fruit into the fabric.
	for pass := 0; pass < 6; pass++ {
		comps, ids := components(labels, n)
		changes := 0
		order := make([]int, len(comps))
		for i := range order {
			order[i] = i
		}
		sort.Slice(order, func(i, j int) bool { return len(comps[order[i]].Pixels) < len(comps[order[j]].Pixels) })
		for _, id := range order {
			c := comps[id]
			limit := int(140 * areaScale)
			if palette[c.Color].Material == "linen" {
				limit = int(270 * areaScale)
			}
			if palette[c.Color].ID == "lemon_light" {
				limit = int(35 * areaScale)
			}
			if len(c.Pixels) >= limit {
				continue
			}
			votes := map[int]int{}
			for _, p := range c.Pixels {
				for _, q := range neighbors(p, n) {
					other := ids[q]
					if other != id && palette[comps[other].Color].Material == palette[c.Color].Material {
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
					if palette[k].Material == palette[labels[p]].Material {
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
	// Split broad fruit masses where the painting direction changes; these stay
	// the same shade/task. Half-lemon strokes radiate out from the pulp centre.
	paintIDs := make([]int, len(labels))
	for p, k := range labels {
		x, y := float64(p%n)*1000/float64(n), float64(p/n)*1000/float64(n)
		sector := 0
		if palette[k].Material == "linen" {
			switch {
			case y < 240:
				sector = 1
			case x < 240:
				sector = 2
			case y > 760 && x > 650:
				sector = 3
			case y > 760:
				sector = 4
			default:
				sector = 5
			}
		}
		if palette[k].Material == "leaf" {
			anchors := []point{{340, 115}, {280, 310}, {800, 260}, {330, 835}}
			best := math.Inf(1)
			for i, a := range anchors {
				d := math.Hypot(x-a.X, y-a.Y)
				if d < best {
					best = d
					sector = i + 1
				}
			}
		}
		if palette[k].Material == "fruit" {
			cx, cy := 340.0, 510.0
			cut := math.Pow((x-638)/180, 2)+math.Pow((y-612)/182, 2) < 1
			if cut {
				cx, cy = 638, 612
				sector = 10
			} else if x > 490 && y < 510 {
				cx, cy = 690, 350
				sector = 20
			}
			a := math.Atan2(y-cy, x-cx)
			sector += 1 + int((a+math.Pi)/(2*math.Pi)*8)%8
		}
		paintIDs[p] = k*100 + sector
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
		var cx, cy float64
		deepest := all[0]
		for _, p := range all {
			cx += float64(p%n) * 1000 / float64(n)
			cy += float64(p/n) * 1000 / float64(n)
			if depth[p] > depth[deepest] {
				deepest = p
			}
		}
		cx /= float64(len(all))
		cy /= float64(len(all))
		angle := -40.0
		width := math.Max(10, math.Min(34, float64(depth[deepest])*1000/float64(n)*.9))
		switch palette[k].Material {
		case "leaf":
			angle = []float64{15, -25, 35, 25}[key%100-1]
			width = math.Max(5, math.Min(16, width*.65))
		case "fruit":
			s := key % 100
			angle = (float64((s-1)%10)+.5)*45 - 180
			if s >= 10 && s < 20 {
				width = math.Max(5, math.Min(14, width*.65))
			} else {
				angle += 90
				width = math.Max(8, math.Min(24, width))
			}
		case "linen":
			// The same colour is split into local fold-flow regions.
			angle = []float64{-58, -36, -54, -28, -43}[key%100-1]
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
	write(filepath.Join(*dir, "images/lemon_linen_002_v2.json"), map[string]any{"viewBox": []int{0, 0, 1000, 1000}, "regions": regions, "lines": []any{}})
	colors := []map[string]any{}
	for _, s := range palette {
		if len(s.Regions) == 0 {
			panic("empty shade " + s.ID)
		}
		colors = append(colors, map[string]any{"id": s.ID, "target": s.Target, "pigments": s.Pigments, "recipe": s.Recipe, "regions": s.Regions})
	}
	write(filepath.Join(*dir, "levels.json"), map[string]any{"schema": 1, "levels": []any{map[string]any{"id": "lemon_linen_002_v2", "number": 2, "image": map[string]string{"url": "images/lemon_linen_002_v2.json"}, "colors": colors}}})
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
