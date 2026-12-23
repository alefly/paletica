//go:build ignore

// A material-aware authoring study of a small lighthouse in rolling sea. Reads the selected master; writes native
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

var frontWall = []point{{676, 247}, {721, 207}, {762, 264}, {762, 328}, {686, 322}}
var sideWall = []point{{760, 264}, {846, 230}, {846, 294}, {762, 328}}
var tower = []point{{823, 161}, {869, 161}, {871, 274}, {855, 288}, {827, 280}}
var mainRoof = []point{{721, 202}, {806, 181}, {849, 235}, {762, 266}}
var gableRoof = []point{{671, 248}, {720, 199}, {727, 206}, {678, 253}}
var lanternCap = []point{{820, 121}, {833, 107}, {845, 92}, {856, 108}, {866, 122}}
var lanternGlass = []point{{826, 124}, {861, 123}, {861, 148}, {827, 149}}
var balcony = []point{{814, 145}, {871, 145}, {873, 163}, {819, 166}}
var chimney = []point{{752, 176}, {764, 172}, {774, 175}, {774, 201}, {765, 205}, {754, 200}}
var steps = []point{{723, 324}, {748, 324}, {750, 334}, {736, 341}, {714, 334}}
var footing = []point{{574, 322}, {611, 295}, {666, 279}, {685, 296}, {707, 316}, {760, 337}, {814, 321}, {851, 288}, {873, 253}, {895, 254}, {936, 286}, {948, 313}, {920, 339}, {891, 349}, {845, 365}, {780, 367}, {731, 351}, {682, 357}, {629, 348}}
var openings = [][]point{
	{{709, 238}, {726, 242}, {727, 268}, {710, 265}},
	{{733, 277}, {752, 280}, {752, 323}, {734, 320}},
	{{801, 257}, {817, 251}, {818, 278}, {801, 285}},
	{{855, 183}, {862, 182}, {862, 204}, {855, 206}},
}

type tensor struct{ XX, YY, XY float64 }

func waveAtlas(labs []cielab, n int) ([]tensor, int) {
	const grid = 42
	out := make([]tensor, grid*grid)
	for gy := 0; gy < grid; gy++ {
		for gx := 0; gx < grid; gx++ {
			cx, cy := (2*gx+1)*n/(2*grid), (2*gy+1)*n/(2*grid)
			v := tensor{}
			radius := max(12, n*28/1000)
			for dy := -radius; dy <= radius; dy += 3 {
				for dx := -radius; dx <= radius; dx += 3 {
					x, y := max(5, min(n-6, cx+dx)), max(5, min(n-6, cy+dy))
					a, b, c, d := labs[y*n+x-4], labs[y*n+x+4], labs[(y-4)*n+x], labs[(y+4)*n+x]
					lx, ly := b.L-a.L, d.L-c.L
					ax, ay := b.A-a.A, d.A-c.A
					bx, by := b.B-a.B, d.B-c.B
					weight := math.Exp(-float64(dx*dx+dy*dy) / float64(radius*radius))
					v.XX += (lx*lx + .2*(ax*ax+bx*bx)) * weight
					v.YY += (ly*ly + .2*(ay*ay+by*by)) * weight
					v.XY += (lx*ly + .2*(ax*ay+bx*by)) * weight
				}
			}
			out[gy*grid+gx] = v
		}
	}
	return out, grid
}
func waveAngle(x, y float64, atlas []tensor, g int) float64 {
	fx, fy := x*float64(g)/1000-.5, y*float64(g)/1000-.5
	ix, iy := int(math.Floor(fx)), int(math.Floor(fy))
	tx, ty := fx-math.Floor(fx), fy-math.Floor(fy)
	v := tensor{}
	for dy := 0; dy <= 1; dy++ {
		for dx := 0; dx <= 1; dx++ {
			w := []float64{1 - tx, tx}[dx] * []float64{1 - ty, ty}[dy]
			q := atlas[max(0, min(g-1, iy+dy))*g+max(0, min(g-1, ix+dx))]
			v.XX += q.XX * w
			v.YY += q.YY * w
			v.XY += q.XY * w
		}
	}
	coherence := math.Hypot(v.XX-v.YY, 2*v.XY) / math.Max(1, v.XX+v.YY)
	if coherence < .12 {
		return 15
	}
	a := .5*math.Atan2(2*v.XY, v.XX-v.YY)*180/math.Pi + 90
	for a > 90 {
		a -= 180
	}
	for a < -90 {
		a += 180
	}
	return math.Round(a/15) * 15
}
func field(x, y float64, k, obj int, atlas []tensor, g int) (int, brush) {
	switch obj {
	case 0:
		a := waveAngle(x, y, atlas, g)
		return 100 + int((a+90)/15), brush{a, 7, 38, .85}
	case 1:
		return 20, brush{90, 4, 11, .8}
	case 2:
		return 21, brush{90, 4, 12, .8}
	case 3:
		if x > 850 {
			return 23, brush{90, 3, 9, .8}
		}
		return 22, brush{90, 3, 9, .8}
	case 4:
		return 30, brush{56, 4, 13, .8}
	case 5:
		return 31, brush{-46, 2.5, 6, .75}
	case 6:
		return 40, brush{90, 1.7, 3.5, .7}
	case 7:
		if x < 845 {
			return 41, brush{-40, 2, 5, .75}
		}
		return 42, brush{40, 2, 5, .75}
	case 8:
		return 43, brush{0, 1.8, 3.2, .7}
	case 9:
		return 44, brush{90, 2, 4.5, .7}
	case 10:
		a := []float64{-25, 25, 55}[int(math.Abs(x-770)/55)%3]
		return 50 + int((a+25)/5), brush{a, 3.5, 12, .75}
	case 11:
		return 45, brush{-18, 2, 4, .7}
	}
	panic("unknown material")
}
func main() {
	dir := flag.String("study", "authoring/studies/sea-lighthouse", "Isolated study directory")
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

	atlas, atlasGrid := waveAtlas(labs, n)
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
		labels[p], _ = nearest(c, []int{0, 1, 2, 3, 4, 5, 6, 7, 8})
		objects[p] = 0
		if inside(x, y, footing) && c.L < 63 && c.B < 8 {
			labels[p], _ = nearest(c, []int{0, 1, 2, 3, 5, 8})
			objects[p] = 10
		}
		if inside(x, y, tower) && (c.B > 0 || (c.L > 48 && c.B > -12)) {
			labels[p], _ = nearest(c, []int{8, 9})
			objects[p] = 3
		}
		if inside(x, y, frontWall) && (c.B > 0 || (c.L > 48 && c.B > -12)) {
			labels[p], _ = nearest(c, []int{5, 8, 9})
			objects[p] = 1
		}
		if inside(x, y, sideWall) && (c.B > 0 || (c.L > 48 && c.B > -12)) {
			labels[p], _ = nearest(c, []int{5, 8, 9})
			objects[p] = 2
		}
		if inside(x, y, mainRoof) && c.A > 7 {
			labels[p], _ = nearest(c, []int{10, 11, 12})
			objects[p] = 4
		}
		if inside(x, y, gableRoof) && c.A > 7 {
			labels[p], _ = nearest(c, []int{10, 11, 12})
			objects[p] = 5
		}
		if inside(x, y, lanternGlass) {
			labels[p], _ = nearest(c, []int{8, 9})
			objects[p] = 9
		}
		if inside(x, y, lanternCap) {
			labels[p], _ = nearest(c, []int{0, 1, 2})
			objects[p] = 7
		}
		if inside(x, y, balcony) && c.L < 64 {
			labels[p], _ = nearest(c, []int{0, 1, 2})
			objects[p] = 8
		}
		if inside(x, y, chimney) {
			labels[p], _ = nearest(c, []int{8, 9})
			objects[p] = 9
		}
		if inside(x, y, steps) && (c.B > 0 || (c.L > 48 && c.B > -12)) {
			labels[p], _ = nearest(c, []int{8, 9})
			objects[p] = 11
		}
		for _, w := range openings {
			if inside(x, y, w) && c.L < 65 {
				labels[p], _ = nearest(c, []int{0, 1, 2})
				objects[p] = 6
			}
		}
	}
	// Remove isolated painted grain while keeping thin architecture and foam crests.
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
			limit := int(190 * areaScale)
			if c.Color >= 6 && c.Color <= 8 {
				limit = int(55 * areaScale)
			}
			if obj > 0 {
				limit = int(20 * areaScale)
			}
			if obj == 6 || obj == 7 || obj == 8 || obj == 9 || obj == 11 {
				limit = int(5 * areaScale)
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
		sector, setting := field(x, y, k, objects[p], atlas, atlasGrid)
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
	write(filepath.Join(*dir, "images/sea_lighthouse_006.json"), map[string]any{"viewBox": []int{0, 0, 1000, 1000}, "regions": regions, "lines": []any{}})
	colors := []map[string]any{}
	for _, s := range palette {
		if len(s.Regions) == 0 {
			continue
		}
		colors = append(colors, map[string]any{"id": s.ID, "target": s.Target, "pigments": s.Pigments, "recipe": s.Recipe, "regions": s.Regions})
	}
	write(filepath.Join(*dir, "levels.json"), map[string]any{"schema": 1, "levels": []any{map[string]any{"id": "sea_lighthouse_006", "number": 6, "image": map[string]string{"url": "images/sea_lighthouse_006.json"}, "colors": colors}}})
	write(filepath.Join(*dir, "report.json"), map[string]any{"shades": len(colors), "nativeRegions": len(regions), "connectedPatches": len(comps), "grid": n, "sharedBoundaryVertices": len(adj), "clientRendererChecked": false, "waveDirectionGrid": atlasGrid, "waveDirectionMethod": "local_structure_tensor"})

	var audit strings.Builder
	audit.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1000 1000"><defs><marker id="arrow" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="5" markerHeight="5" orient="auto-start-reverse"><path d="M0 0L10 5L0 10Z" fill="#fff"/></marker></defs>`)
	owners := map[string]string{}
	for _, c := range palette {
		for _, id := range c.Regions {
			owners[id] = c.Target
		}
	}
	for _, r := range regions {
		fmt.Fprintf(&audit, `<path d="%s" fill="%s"/>`, r.D, owners[r.ID])
	}
	for y := 90.0; y < 1000; y += 160 {
		for x := 90.0; x < 1000; x += 160 {
			p := min(n-1, int(y*float64(n)/1000))*n + min(n-1, int(x*float64(n)/1000))
			if objects[p] != 0 {
				continue
			}
			_, b := field(x, y, labels[p], 0, atlas, atlasGrid)
			r := b.Angle * math.Pi / 180
			dx, dy := 22*math.Cos(r), 22*math.Sin(r)
			fmt.Fprintf(&audit, `<path d="M%.2f %.2fL%.2f %.2f" stroke="#153859" stroke-width="5"/><path d="M%.2f %.2fL%.2f %.2f" stroke="#fff" stroke-width="2" marker-end="url(#arrow)"/>`, x-dx, y-dy, x+dx, y+dy, x-dx, y-dy, x+dx, y+dy)
		}
	}
	audit.WriteString(`</svg>`)
	must(os.WriteFile(filepath.Join(*dir, "brush-directions.svg"), []byte(audit.String()), 0644))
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
