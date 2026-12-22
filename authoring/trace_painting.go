//go:build ignore

// Converts the selected painting's broad colour masses to native game geometry.
// It reads bitmap references; output is vector JSON, never a substituted bitmap.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	_ "image/png"
	"math"
	"os"
	"sort"
	"strings"
)

type Vec struct{ X, Y float64 }
type RGB struct{ R, G, B float64 }
type Lab struct{ L, A, B float64 }

func lab(c RGB) Lab {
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
	return Lab{116*y - 16, 500 * (x - y), 200 * (y - z)}
}
func distance(a, b Lab) float64 {
	return (a.L-b.L)*(a.L-b.L) + (a.A-b.A)*(a.A-b.A) + (a.B-b.B)*(a.B-b.B)
}

type Component struct {
	Color                  int
	Pixels                 []int
	MinX, MinY, MaxX, MaxY int
}

func components(labels []int, n int) ([]Component, []int) {
	ids := make([]int, len(labels))
	for i := range ids {
		ids[i] = -1
	}
	var result []Component
	for start := range labels {
		if ids[start] >= 0 {
			continue
		}
		id := len(result)
		c := Component{Color: labels[start], MinX: n, MinY: n}
		queue := []int{start}
		ids[start] = id
		for head := 0; head < len(queue); head++ {
			p := queue[head]
			x, y := p%n, p/n
			c.Pixels = append(c.Pixels, p)
			c.MinX = min(c.MinX, x)
			c.MaxX = max(c.MaxX, x)
			c.MinY = min(c.MinY, y)
			c.MaxY = max(c.MaxY, y)
			for _, q := range []int{p - 1, p + 1, p - n, p + n} {
				if q < 0 || q >= len(labels) || ids[q] >= 0 || labels[q] != c.Color || math.Abs(float64(q%n-x))+math.Abs(float64(q/n-y)) != 1 {
					continue
				}
				ids[q] = id
				queue = append(queue, q)
			}
		}
		result = append(result, c)
	}
	return result, ids
}
func simplify(p []Vec, epsilon float64) []Vec {
	if len(p) < 3 {
		return p
	}
	a, b := p[0], p[len(p)-1]
	dx, dy := b.X-a.X, b.Y-a.Y
	den := dx*dx + dy*dy
	index := -1
	best := epsilon * epsilon
	for i := 1; i < len(p)-1; i++ {
		t := 0.0
		if den > 0 {
			t = max(0, min(1, ((p[i].X-a.X)*dx+(p[i].Y-a.Y)*dy)/den))
		}
		d := math.Pow(p[i].X-a.X-t*dx, 2) + math.Pow(p[i].Y-a.Y-t*dy, 2)
		if d > best {
			best = d
			index = i
		}
	}
	if index < 0 {
		return []Vec{a, b}
	}
	left, right := simplify(p[:index+1], epsilon), simplify(p[index:], epsilon)
	return append(left[:len(left)-1], right...)
}
func path(c Component, ids []int, id, n int) string {
	edges := map[int][]int{}
	stride := n + 1
	edge := func(x, y, xx, yy int) { a, b := y*stride+x, yy*stride+xx; edges[a] = append(edges[a], b) }
	for _, p := range c.Pixels {
		x, y := p%n, p/n
		if y == 0 || ids[p-n] != id {
			edge(x, y, x+1, y)
		}
		if x == n-1 || ids[p+1] != id {
			edge(x+1, y, x+1, y+1)
		}
		if y == n-1 || ids[p+n] != id {
			edge(x+1, y+1, x, y+1)
		}
		if x == 0 || ids[p-1] != id {
			edge(x, y+1, x, y)
		}
	}
	direction := func(a, b int) int {
		switch b - a {
		case 1:
			return 0
		case -1:
			return 2
		case stride:
			return 1
		default:
			return 3
		}
	}
	var keys []int
	for key := range edges {
		keys = append(keys, key)
	}
	sort.Ints(keys)
	var out strings.Builder
	scale := 1000 / float64(n)
	for _, start := range keys {
		for len(edges[start]) > 0 {
			current := start
			previousDir := 0
			var points []Vec
			for steps := 0; steps < 200000; steps++ {
				points = append(points, Vec{float64(current % stride), float64(current / stride)})
				nexts := edges[current]
				if len(nexts) == 0 {
					break
				}
				pick := 0
				if len(nexts) > 1 {
					priority := func(d int) int {
						switch (d - previousDir + 4) % 4 {
						case 1:
							return 0
						case 0:
							return 1
						case 3:
							return 2
						default:
							return 3
						}
					}
					for i := 1; i < len(nexts); i++ {
						if priority(direction(current, nexts[i])) < priority(direction(current, nexts[pick])) {
							pick = i
						}
					}
				}
				next := nexts[pick]
				edges[current] = append(nexts[:pick], nexts[pick+1:]...)
				previousDir = direction(current, next)
				current = next
				if current == start {
					break
				}
			}
			if len(points) < 3 {
				continue
			}
			points = append(points, points[0])
			points = simplify(points, .42)
			if len(points) < 4 {
				continue
			}
			ring := points[:len(points)-1]
			fmt.Fprintf(&out, "M%.2f %.2f ", ring[0].X*scale, ring[0].Y*scale)
			for i, a := range ring {
				previous, b, next := ring[(i+len(ring)-1)%len(ring)], ring[(i+1)%len(ring)], ring[(i+2)%len(ring)]
				c1 := Vec{a.X + (b.X-previous.X)/8, a.Y + (b.Y-previous.Y)/8}
				c2 := Vec{b.X - (next.X-a.X)/8, b.Y - (next.Y-a.Y)/8}
				fmt.Fprintf(&out, "C%.2f %.2f %.2f %.2f %.2f %.2f ", c1.X*scale, c1.Y*scale, c2.X*scale, c2.Y*scale, b.X*scale, b.Y*scale)
			}
			out.WriteString("Z ")
		}
	}
	return strings.TrimSpace(out.String())
}

type Region struct {
	ID    string    `json:"id"`
	D     string    `json:"d"`
	Label []float64 `json:"label,omitempty"`
	Angle float64   `json:"strokeAngle"`
	Width float64   `json:"strokeWidth"`
}
type Output struct {
	ViewBox []int    `json:"viewBox"`
	Regions []Region `json:"regions"`
	Lines   []any    `json:"lines"`
}
type Swatch struct {
	ID        string   `json:"id"`
	Reference string   `json:"reference"`
	Pixels    int      `json:"pixels"`
	Regions   []string `json:"regions"`
}

func main() {
	input := flag.String("input", "", "Master painting PNG")
	output := flag.String("output", "", "Native geometry JSON")
	meta := flag.String("meta", "", "Quantized colour families JSON")
	count := flag.Int("colors", 10, "Number of shades")
	number := flag.Int("level", 2, "Picture number")
	flag.Parse()
	file, err := os.Open(*input)
	if err != nil {
		panic(err)
	}
	source, _, err := image.Decode(file)
	file.Close()
	if err != nil {
		panic(err)
	}
	const n = 320
	pixels := make([]RGB, n*n)
	bounds := source.Bounds()
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			var c RGB
			samples := 0.0
			for yy := 0; yy < 3; yy++ {
				for xx := 0; xx < 3; xx++ {
					sx := min(bounds.Dx()-1, (x*3+xx)*bounds.Dx()/(n*3))
					sy := min(bounds.Dy()-1, (y*3+yy)*bounds.Dy()/(n*3))
					r, g, b, _ := source.At(sx+bounds.Min.X, sy+bounds.Min.Y).RGBA()
					c.R += float64(r) / 65535
					c.G += float64(g) / 65535
					c.B += float64(b) / 65535
					samples++
				}
			}
			pixels[y*n+x] = RGB{c.R / samples, c.G / samples, c.B / samples}
		}
	}
	// A broad blur removes raster brush texture, which the client will paint itself.
	for iteration := 0; iteration < 3; iteration++ {
		next := make([]RGB, len(pixels))
		for y := 0; y < n; y++ {
			for x := 0; x < n; x++ {
				var c RGB
				w := 0.0
				for dy := -2; dy <= 2; dy++ {
					for dx := -2; dx <= 2; dx++ {
						p := pixels[max(0, min(n-1, y+dy))*n+max(0, min(n-1, x+dx))]
						weight := float64(3-int(math.Abs(float64(dx)))) * float64(3-int(math.Abs(float64(dy))))
						c.R += p.R * weight
						c.G += p.G * weight
						c.B += p.B * weight
						w += weight
					}
				}
				next[y*n+x] = RGB{c.R / w, c.G / w, c.B / w}
			}
		}
		pixels = next
	}
	labs := make([]Lab, len(pixels))
	var mean Lab
	for i, p := range pixels {
		labs[i] = lab(p)
		mean.L += labs[i].L
		mean.A += labs[i].A
		mean.B += labs[i].B
	}
	mean.L /= float64(len(pixels))
	mean.A /= float64(len(pixels))
	mean.B /= float64(len(pixels))
	centers := []Lab{mean}
	for len(centers) < *count {
		best := -1.0
		index := 0
		for i, p := range labs {
			d := math.Inf(1)
			for _, c := range centers {
				d = min(d, distance(p, c))
			}
			if d > best {
				best = d
				index = i
			}
		}
		centers = append(centers, labs[index])
	}
	labels := make([]int, len(pixels))
	averages := make([]RGB, *count)
	for iteration := 0; iteration < 24; iteration++ {
		sums := make([]Lab, *count)
		rgb := make([]RGB, *count)
		counts := make([]int, *count)
		for i, p := range labs {
			best := math.Inf(1)
			index := 0
			for k, c := range centers {
				d := distance(p, c)
				if d < best {
					best = d
					index = k
				}
			}
			labels[i] = index
			sums[index].L += p.L
			sums[index].A += p.A
			sums[index].B += p.B
			rgb[index].R += pixels[i].R
			rgb[index].G += pixels[i].G
			rgb[index].B += pixels[i].B
			counts[index]++
		}
		for k := range centers {
			if counts[k] > 0 {
				v := float64(counts[k])
				centers[k] = Lab{sums[k].L / v, sums[k].A / v, sums[k].B / v}
				averages[k] = RGB{rgb[k].R / v, rgb[k].G / v, rgb[k].B / v}
			}
		}
	}
	for pass := 0; pass < 3; pass++ {
		next := append([]int(nil), labels...)
		for y := 1; y < n-1; y++ {
			for x := 1; x < n-1; x++ {
				votes := make([]int, *count)
				for dy := -1; dy <= 1; dy++ {
					for dx := -1; dx <= 1; dx++ {
						votes[labels[(y+dy)*n+x+dx]]++
					}
				}
				winner := labels[y*n+x]
				for k := range votes {
					if votes[k] > votes[winner] {
						winner = k
					}
				}
				next[y*n+x] = winner
			}
		}
		labels = next
	}

	if *number == 2 {
		darkest := 0
		for k := range centers {
			if centers[k].L < centers[darkest].L {
				darkest = k
			}
		}
		fruit := 0
		best := math.Inf(1)
		for k, c := range centers {
			d := distance(c, lab(RGB{.60, .36, .06}))
			if d < best {
				best = d
				fruit = k
			}
		}
		leafLight := len(averages)
		averages = append(averages, RGB{.47, .57, .28})
		averages[darkest] = RGB{.20, .37, .24}
		*count = len(averages)
		for p, k := range labels {
			x, y := float64(p%n)/n, float64(p/n)/n
			leaf := (y < .20 && x > .10 && x < .58) || (y > .18 && y < .44 && x > .065 && x < .47) || (y > .16 && y < .40 && x > .64 && x < .97) || (y > .735 && y < .94 && x > .10 && x < .57)
			if leaf && labs[p].L < 61 {
				if labs[p].L < 36 {
					labels[p] = darkest
				} else {
					labels[p] = leafLight
				}
			} else if k == darkest {
				labels[p] = fruit
			}
		}
	}
	var comps []Component
	var ids []int
	for pass := 0; pass < 20; pass++ {
		comps, ids = components(labels, n)
		if len(comps) <= 210 {
			break
		}
		order := make([]int, len(comps))
		for i := range order {
			order[i] = i
		}
		sort.Slice(order, func(i, j int) bool { return len(comps[order[i]].Pixels) > len(comps[order[j]].Pixels) })
		keep := map[int]bool{}
		for _, id := range order[:min(185, len(order))] {
			keep[id] = true
		}
		for _, id := range order {
			if keep[id] {
				continue
			}
			c := comps[id]
			votes := map[int]int{}
			for _, p := range c.Pixels {
				x := p % n
				for _, q := range []int{p - 1, p + 1, p - n, p + n} {
					if q >= 0 && q < len(labels) && ids[q] != id && math.Abs(float64(q%n-x)) <= 1 {
						votes[ids[q]]++
					}
				}
			}
			best, score := -1, -1
			for other, votes := range votes {
				s := votes
				if keep[other] {
					s += 10000
				}
				if s > score || s == score && other < best {
					best, score = other, s
				}
			}
			if best >= 0 {
				for _, p := range c.Pixels {
					labels[p] = comps[best].Color
				}
			}
		}
	}
	comps, ids = components(labels, n)
	if len(comps) > 250 {
		panic(fmt.Sprintf("too many regions: %d", len(comps)))
	}
	// Manhattan distance to all boundaries provides labels well inside visible areas.
	depth := make([]int, n*n)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			p := y*n + x
			if x == 0 || y == 0 || x == n-1 || y == n-1 || labels[p-1] != labels[p] || labels[p+1] != labels[p] || labels[p-n] != labels[p] || labels[p+n] != labels[p] {
				depth[p] = 0
			} else {
				depth[p] = 10000
				if x > 0 {
					depth[p] = min(depth[p], depth[p-1]+1)
				}
				if y > 0 {
					depth[p] = min(depth[p], depth[p-n]+1)
				}
			}
		}
	}
	for y := n - 1; y >= 0; y-- {
		for x := n - 1; x >= 0; x-- {
			p := y*n + x
			if x < n-1 {
				depth[p] = min(depth[p], depth[p+1]+1)
			}
			if y < n-1 {
				depth[p] = min(depth[p], depth[p+n]+1)
			}
		}
	}
	markers := make([]int, *count)
	for k := range markers {
		markers[k] = -1
	}
	for p, k := range labels {
		if markers[k] < 0 || depth[p] > depth[markers[k]] {
			markers[k] = p
		}
	}
	out := Output{ViewBox: []int{0, 0, 1000, 1000}, Lines: []any{}}
	swatches := make([]Swatch, *count)
	for k, c := range averages {
		swatches[k] = Swatch{ID: fmt.Sprintf("shade_%02d", k+1), Reference: fmt.Sprintf("#%02X%02X%02X", int(c.R*255+.5), int(c.G*255+.5), int(c.B*255+.5))}
	}
	for id, c := range comps {
		d := path(c, ids, id, n)
		if d == "" {
			continue
		}
		name := fmt.Sprintf("shade_%02d_area_%03d", c.Color+1, id+1)
		swatches[c.Color].Regions = append(swatches[c.Color].Regions, name)
		swatches[c.Color].Pixels += len(c.Pixels)
		var xx, yy, xy, cx, cy float64
		for _, p := range c.Pixels {
			cx += float64(p % n)
			cy += float64(p / n)
		}
		cx /= float64(len(c.Pixels))
		cy /= float64(len(c.Pixels))
		for _, p := range c.Pixels {
			x, y := float64(p%n)-cx, float64(p/n)-cy
			xx += x * x
			yy += y * y
			xy += x * y
		}
		angle := .5 * math.Atan2(2*xy, xx-yy) * 180 / math.Pi
		color := averages[c.Color]
		if *number == 3 && color.G > color.R*1.06 && color.B > color.R {
			angle = 0
		}
		if *number == 5 && cx > n*.67 && cy > n*.4 && color.R+color.G+color.B < 1.2 {
			angle = 90
		}
		if len(c.Pixels) > n*n/10 && *number == 5 {
			angle = 90
		}
		width := max(4, min(42, float64(min(c.MaxX-c.MinX+1, c.MaxY-c.MinY+1))*1000/n/3))
		region := Region{ID: name, D: d, Angle: math.Round(angle*100) / 100, Width: math.Round(width*100) / 100}
		if marker := markers[c.Color]; marker >= 0 && ids[marker] == id {
			region.Label = []float64{(float64(marker%n) + .5) * 1000 / n, (float64(marker/n) + .5) * 1000 / n}
		}
		out.Regions = append(out.Regions, region)
	}
	raw, _ := json.MarshalIndent(out, "", "  ")
	if err = os.WriteFile(*output, append(raw, '\n'), 0644); err != nil {
		panic(err)
	}
	raw, _ = json.MarshalIndent(swatches, "", "  ")
	if err = os.WriteFile(*meta, append(raw, '\n'), 0644); err != nil {
		panic(err)
	}
	fmt.Println(*output, len(out.Regions), "regions", *count, "shades")
}
