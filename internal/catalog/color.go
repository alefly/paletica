package catalog

import (
	"math"
	"strconv"
)

// sRGB (D65) to CIELAB; CIEDE2000 uses kL=kC=kH=1.
// Reference and verification data: Sharma, Wu, Dalal (2005),
// https://www.hajim.rochester.edu/ece/sites/gsharma/ciede2000/
func rgbLab(hex string) [3]float64 {
	rgb := [3]float64{}
	for i := range rgb {
		v, _ := strconv.ParseUint(hex[1+2*i:3+2*i], 16, 8)
		c := float64(v) / 255
		if c <= .04045 {
			c /= 12.92
		} else {
			c = math.Pow((c+.055)/1.055, 2.4)
		}
		rgb[i] = c
	}
	r, g, b := rgb[0], rgb[1], rgb[2]
	x := (.4124564*r + .3575761*g + .1804375*b) / .95047
	y := .2126729*r + .7151522*g + .0721750*b
	z := (.0193339*r + .1191920*g + .9503041*b) / 1.08883
	f := func(v float64) float64 {
		if v > 216.0/24389 {
			return math.Cbrt(v)
		}
		return (24389.0/27*v + 16) / 116
	}
	return [3]float64{116*f(y) - 16, 500 * (f(x) - f(y)), 200 * (f(y) - f(z))}
}
func deltaE00(a, b [3]float64) float64 {
	rad := math.Pi / 180
	c1, c2 := math.Hypot(a[1], a[2]), math.Hypot(b[1], b[2])
	meanC := (c1 + c2) / 2
	p7 := math.Pow(meanC, 7)
	g := .5 * (1 - math.Sqrt(p7/(p7+math.Pow(25, 7))))
	a1, a2 := (1+g)*a[1], (1+g)*b[1]
	cp1, cp2 := math.Hypot(a1, a[2]), math.Hypot(a2, b[2])
	hue := func(x, y float64) float64 {
		if x == 0 && y == 0 {
			return 0
		}
		h := math.Atan2(y, x) / rad
		if h < 0 {
			h += 360
		}
		return h
	}
	h1, h2 := hue(a1, a[2]), hue(a2, b[2])
	dl := b[0] - a[0]
	dc := cp2 - cp1
	dh := h2 - h1
	if cp1*cp2 == 0 {
		dh = 0
	} else if dh > 180+1e-12 {
		dh -= 360
	} else if dh < -180-1e-12 {
		dh += 360
	}
	dH := 2 * math.Sqrt(cp1*cp2) * math.Sin(dh*rad/2)
	lm := (a[0] + b[0]) / 2
	cm := (cp1 + cp2) / 2
	hm := h1 + h2
	if cp1*cp2 != 0 {
		// Angles that are mathematically 180 degrees apart can differ by a
		// few floating-point ulps after atan2. Preserve the reference branch.
		if math.Abs(h1-h2) <= 180+1e-12 {
			hm /= 2
		} else if hm < 360 {
			hm = (hm + 360) / 2
		} else {
			hm = (hm - 360) / 2
		}
	}
	t := 1 - .17*math.Cos((hm-30)*rad) + .24*math.Cos(2*hm*rad) + .32*math.Cos((3*hm+6)*rad) - .20*math.Cos((4*hm-63)*rad)
	sl := 1 + .015*math.Pow(lm-50, 2)/math.Sqrt(20+math.Pow(lm-50, 2))
	sc := 1 + .045*cm
	sh := 1 + .015*cm*t
	theta := 30 * math.Exp(-math.Pow((hm-275)/25, 2))
	cm7 := math.Pow(cm, 7)
	rt := -2 * math.Sqrt(cm7/(cm7+math.Pow(25, 7))) * math.Sin(2*theta*rad)
	l, c, h := dl/sl, dc/sc, dH/sh
	return math.Sqrt(math.Max(0, l*l+c*c+h*h+rt*c*h))
}
