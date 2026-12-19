package color

import (
	"fmt"
	"math"
	"slices"
)

// Space selects the color interpolation space.
type Space string

const (
	SpaceRGB   Space = "rgb"
	SpaceLab   Space = "lab"
	SpaceOKLab Space = "oklab"
)

// RampStop represents a color stop along a [0, 1] gradient.
type RampStop struct {
	Offset float64
	Color  RGBA
}

// Ramp performs piecewise interpolation across an ordered sequence of colors.
type Ramp struct {
	colors []RGBA
	space  Space
}

// NewRamp builds a piecewise color ramp in the specified color space (default SpaceLab).
func NewRamp(colors []RGBA, space Space) (*Ramp, error) {
	if len(colors) == 0 {
		return nil, fmt.Errorf("color ramp requires at least one color")
	}
	if space == "" {
		space = SpaceLab
	}
	return &Ramp{
		colors: slices.Clone(colors),
		space:  space,
	}, nil
}

// ParseRamp parses CSS color strings into a piecewise Ramp.
func ParseRamp(specs []string, space Space) (*Ramp, error) {
	if len(specs) == 0 {
		return nil, fmt.Errorf("color ramp requires at least one color")
	}
	colors := make([]RGBA, len(specs))
	for i, s := range specs {
		c, err := Parse(s)
		if err != nil {
			return nil, fmt.Errorf("color ramp index %d: %w", i, err)
		}
		colors[i] = c
	}
	return NewRamp(colors, space)
}

// At evaluates the ramp at t clamped to [0, 1].
func (r *Ramp) At(t float64) RGBA {
	if len(r.colors) == 0 {
		return RGBA{}
	}
	if len(r.colors) == 1 {
		return r.colors[0]
	}
	t = clamp01(t)
	n := len(r.colors) - 1
	pos := t * float64(n)
	idx := int(math.Floor(pos))
	if idx >= n {
		return r.colors[n]
	}
	frac := pos - float64(idx)
	return Interpolate(r.colors[idx], r.colors[idx+1], frac, r.space)
}

// Stops samples the ramp at n evenly spaced offsets in [0, 1] (minimum 2 stops).
func (r *Ramp) Stops(n int) []RampStop {
	if n < 2 {
		n = max(2, len(r.colors))
	}
	stops := make([]RampStop, n)
	for i := range n {
		t := float64(i) / float64(n-1)
		stops[i] = RampStop{Offset: t, Color: r.At(t)}
	}
	return stops
}

// Interpolate interpolates between a and b at t in [0, 1] in the chosen space.
func Interpolate(a, b RGBA, t float64, space Space) RGBA {
	switch space {
	case SpaceRGB:
		return InterpolateRGB(a, b, t)
	case SpaceOKLab:
		return InterpolateOKLab(a, b, t)
	default:
		return InterpolateLab(a, b, t)
	}
}

// InterpolateRGB linearly interpolates two sRGB colors.
func InterpolateRGB(a, b RGBA, t float64) RGBA {
	t = clamp01(t)
	return RGBA{
		R: clampByte(lerp(float64(a.R), float64(b.R), t)),
		G: clampByte(lerp(float64(a.G), float64(b.G), t)),
		B: clampByte(lerp(float64(a.B), float64(b.B), t)),
		A: clampByte(lerp(float64(a.A), float64(b.A), t)),
	}
}

// InterpolateLab interpolates two colors in CIE L*a*b* (D65) space.
func InterpolateLab(a, b RGBA, t float64) RGBA {
	t = clamp01(t)
	la, aa, ba := rgbToLab(a)
	lb, ab, bb := rgbToLab(b)
	c := labToRGB(lerp(la, lb, t), lerp(aa, ab, t), lerp(ba, bb, t))
	c.A = clampByte(lerp(float64(a.A), float64(b.A), t))
	return c
}

// InterpolateOKLab interpolates two colors in Björn Ottosson's OKLab space.
func InterpolateOKLab(a, b RGBA, t float64) RGBA {
	t = clamp01(t)
	la, aa, ba := rgbToOKLab(a)
	lb, ab, bb := rgbToOKLab(b)
	c := okLabToRGB(lerp(la, lb, t), lerp(aa, ab, t), lerp(ba, bb, t))
	c.A = clampByte(lerp(float64(a.A), float64(b.A), t))
	return c
}

func lerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func srgbToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func linearToSRGB(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

// CIE Lab D65 conversion.
const (
	xn = 0.950470
	yn = 1.000000
	zn = 1.088830
)

func rgbToLab(c RGBA) (float64, float64, float64) {
	r := srgbToLinear(float64(c.R) / 255.0)
	g := srgbToLinear(float64(c.G) / 255.0)
	b := srgbToLinear(float64(c.B) / 255.0)

	x := (0.4124564*r + 0.3575761*g + 0.1804375*b) / xn
	y := (0.2126729*r + 0.7151522*g + 0.0721750*b) / yn
	z := (0.0193339*r + 0.1191920*g + 0.9503041*b) / zn

	fx := labF(x)
	fy := labF(y)
	fz := labF(z)

	return 116*fy - 16, 500 * (fx - fy), 200 * (fy - fz)
}

func labToRGB(l, a, b float64) RGBA {
	fy := (l + 16) / 116
	fx := fy + a/500
	fz := fy - b/200

	x := xn * labInvF(fx)
	y := yn * labInvF(fy)
	z := zn * labInvF(fz)

	r := 3.2404542*x - 1.5371385*y - 0.4985314*z
	g := -0.9692660*x + 1.8760108*y + 0.0415560*z
	bl := 0.0556434*x - 0.2040259*y + 1.0572252*z

	return RGBA{
		R: clampByte(linearToSRGB(r) * 255),
		G: clampByte(linearToSRGB(g) * 255),
		B: clampByte(linearToSRGB(bl) * 255),
		A: 255,
	}
}

func labF(t float64) float64 {
	const eps = 216.0 / 24389.0
	if t > eps {
		return math.Cbrt(t)
	}
	return (841.0/108.0)*t + 4.0/29.0
}

func labInvF(t float64) float64 {
	const delta = 6.0 / 29.0
	if t > delta {
		return t * t * t
	}
	return (108.0 / 841.0) * (t - 4.0/29.0)
}

// OKLab conversion (Ottosson 2020).
func rgbToOKLab(c RGBA) (float64, float64, float64) {
	r := srgbToLinear(float64(c.R) / 255.0)
	g := srgbToLinear(float64(c.G) / 255.0)
	b := srgbToLinear(float64(c.B) / 255.0)

	l := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	m := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	s := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)

	L := 0.2104542553*l + 0.7936177850*m - 0.0040720468*s
	A := 1.9779984951*l - 2.4285922050*m + 0.4505937099*s
	B := 0.0259040371*l + 0.7827717662*m - 0.8086757660*s
	return L, A, B
}

func okLabToRGB(L, A, B float64) RGBA {
	l := L + 0.3963377774*A + 0.2158037573*B
	m := L - 0.1055613458*A - 0.0638541728*B
	s := L - 0.0894841775*A - 1.2914855480*B

	l3 := l * l * l
	m3 := m * m * m
	s3 := s * s * s

	r := +4.0767416621*l3 - 3.3077115913*m3 + 0.2309699292*s3
	g := -1.2684380046*l3 + 2.6097574011*m3 - 0.3413193965*s3
	b := -0.0041960863*l3 - 0.7034186147*m3 + 1.7076147010*s3

	return RGBA{
		R: clampByte(linearToSRGB(r) * 255),
		G: clampByte(linearToSRGB(g) * 255),
		B: clampByte(linearToSRGB(b) * 255),
		A: 255,
	}
}
