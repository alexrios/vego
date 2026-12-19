package color

import (
	"fmt"
	stdcolor "image/color"
	"math"
	"strconv"
	"strings"
)

// RGBA represents a non-premultiplied sRGB color with 8-bit channels.
// When None is true, the color represents CSS/SVG "none" (no paint).
type RGBA struct {
	R, G, B, A uint8
	None       bool
}

// Transparent is fully transparent black rgba(0,0,0,0).
func Transparent() RGBA { return RGBA{} }

// NoColor represents SVG/Vega "none".
func NoColor() RGBA { return RGBA{None: true} }

// IsNone reports whether this color represents SVG/Vega "none".
func (c RGBA) IsNone() bool { return c.None }

// IsTransparent reports whether this color is completely transparent or "none".
func (c RGBA) IsTransparent() bool { return c.None || c.A == 0 }

// ToNRGBA converts c to stdlib image/color.NRGBA.
func (c RGBA) ToNRGBA() stdcolor.NRGBA {
	if c.None {
		return stdcolor.NRGBA{}
	}
	return stdcolor.NRGBA{R: c.R, G: c.G, B: c.B, A: c.A}
}

// ToRGBA converts c to alpha-premultiplied stdlib image/color.RGBA.
func (c RGBA) ToRGBA() stdcolor.RGBA {
	if c.None || c.A == 0 {
		return stdcolor.RGBA{}
	}
	if c.A == 255 {
		return stdcolor.RGBA{R: c.R, G: c.G, B: c.B, A: 255}
	}
	a := uint32(c.A)
	return stdcolor.RGBA{
		R: uint8((uint32(c.R)*a + 127) / 255),
		G: uint8((uint32(c.G)*a + 127) / 255),
		B: uint8((uint32(c.B)*a + 127) / 255),
		A: c.A,
	}
}

// WithOpacity returns a copy of c with its alpha channel multiplied by opacity in [0, 1].
func (c RGBA) WithOpacity(opacity float64) RGBA {
	if c.None {
		return c
	}
	opacity = clamp01(opacity)
	c.A = uint8(math.Round(float64(c.A) * opacity))
	return c
}

// FormatHex formats c as #RRGGBB (when opaque) or #RRGGBBAA (when translucent),
// or "none" if c.None is true.
func (c RGBA) FormatHex() string {
	if c.None {
		return "none"
	}
	if c.A == 255 {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}

// FormatHexUpper formats c as uppercase #RRGGBB (or #RRGGBBAA when translucent).
func (c RGBA) FormatHexUpper() string {
	if c.None {
		return "none"
	}
	if c.A == 255 {
		return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
	}
	return fmt.Sprintf("#%02X%02X%02X%02X", c.R, c.G, c.B, c.A)
}

// FormatCSS formats c as #RRGGBB when opaque, rgba(r,g,b,a) when translucent, or "none".
func (c RGBA) FormatCSS() string {
	if c.None {
		return "none"
	}
	if c.A == 255 {
		return c.FormatHex()
	}
	alpha := float64(c.A) / 255.0
	return fmt.Sprintf("rgba(%d,%d,%d,%s)", c.R, c.G, c.B, strconv.FormatFloat(alpha, 'f', -1, 64))
}

// Luminance returns WCAG relative luminance in [0, 1].
func (c RGBA) Luminance() float64 {
	r := srgbToLinear(float64(c.R) / 255.0)
	g := srgbToLinear(float64(c.G) / 255.0)
	b := srgbToLinear(float64(c.B) / 255.0)
	return 0.2126*r + 0.7152*g + 0.0722*b
}

// Parse parses a CSS color string: hex (#RGB/#RGBA/#RRGGBB/#RRGGBBAA),
// rgb()/rgba(), hsl()/hsla(), named CSS colors, "transparent", or "none".
func Parse(s string) (RGBA, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return RGBA{}, fmt.Errorf("empty color string")
	}
	lower := strings.ToLower(s)
	switch lower {
	case "none":
		return NoColor(), nil
	case "transparent":
		return Transparent(), nil
	}

	if strings.HasPrefix(lower, "#") {
		return parseHex(lower[1:])
	}
	if strings.HasPrefix(lower, "rgba(") && strings.HasSuffix(lower, ")") {
		return parseRGBFunc(lower[5 : len(lower)-1])
	}
	if strings.HasPrefix(lower, "rgb(") && strings.HasSuffix(lower, ")") {
		return parseRGBFunc(lower[4 : len(lower)-1])
	}
	if strings.HasPrefix(lower, "hsla(") && strings.HasSuffix(lower, ")") {
		return parseHSLFunc(lower[5 : len(lower)-1])
	}
	if strings.HasPrefix(lower, "hsl(") && strings.HasSuffix(lower, ")") {
		return parseHSLFunc(lower[4 : len(lower)-1])
	}

	if rgb, ok := lookupNamedColor(lower); ok {
		return RGBA{R: rgb[0], G: rgb[1], B: rgb[2], A: 255}, nil
	}

	return RGBA{}, fmt.Errorf("invalid CSS color %q", s)
}

// MustParse parses s or panics. Intended for package-internal constant tables and tests.
func MustParse(s string) RGBA {
	c, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return c
}

func parseHex(hex string) (RGBA, error) {
	switch len(hex) {
	case 3:
		r, err1 := parseHexByte(hex[0:1] + hex[0:1])
		g, err2 := parseHexByte(hex[1:2] + hex[1:2])
		b, err3 := parseHexByte(hex[2:3] + hex[2:3])
		if err1 != nil || err2 != nil || err3 != nil {
			return RGBA{}, fmt.Errorf("invalid hex color #%s", hex)
		}
		return RGBA{R: r, G: g, B: b, A: 255}, nil
	case 4:
		r, err1 := parseHexByte(hex[0:1] + hex[0:1])
		g, err2 := parseHexByte(hex[1:2] + hex[1:2])
		b, err3 := parseHexByte(hex[2:3] + hex[2:3])
		a, err4 := parseHexByte(hex[3:4] + hex[3:4])
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
			return RGBA{}, fmt.Errorf("invalid hex color #%s", hex)
		}
		return RGBA{R: r, G: g, B: b, A: a}, nil
	case 6:
		r, err1 := parseHexByte(hex[0:2])
		g, err2 := parseHexByte(hex[2:4])
		b, err3 := parseHexByte(hex[4:6])
		if err1 != nil || err2 != nil || err3 != nil {
			return RGBA{}, fmt.Errorf("invalid hex color #%s", hex)
		}
		return RGBA{R: r, G: g, B: b, A: 255}, nil
	case 8:
		r, err1 := parseHexByte(hex[0:2])
		g, err2 := parseHexByte(hex[2:4])
		b, err3 := parseHexByte(hex[4:6])
		a, err4 := parseHexByte(hex[6:8])
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
			return RGBA{}, fmt.Errorf("invalid hex color #%s", hex)
		}
		return RGBA{R: r, G: g, B: b, A: a}, nil
	default:
		return RGBA{}, fmt.Errorf("invalid hex color length #%s", hex)
	}
}

func parseHexByte(s string) (uint8, error) {
	v, err := strconv.ParseUint(s, 16, 8)
	return uint8(v), err
}

func splitColorArgs(body string) ([]string, string, error) {
	body = strings.TrimSpace(body)
	if strings.Contains(body, ",") {
		parts := strings.Split(body, ",")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		if len(parts) == 3 {
			return parts, "", nil
		}
		if len(parts) == 4 {
			return parts[:3], parts[3], nil
		}
		return nil, "", fmt.Errorf("expected 3 or 4 components, got %d", len(parts))
	}

	// CSS Color 4 space-separated syntax with optional "/ alpha".
	alphaPart := ""
	if before, after, ok := strings.Cut(body, "/"); ok {
		body = strings.TrimSpace(before)
		alphaPart = strings.TrimSpace(after)
	}
	fields := strings.Fields(body)
	if len(fields) != 3 {
		return nil, "", fmt.Errorf("expected 3 components, got %d", len(fields))
	}
	return fields, alphaPart, nil
}

func parseRGBFunc(body string) (RGBA, error) {
	channels, alphaStr, err := splitColorArgs(body)
	if err != nil {
		return RGBA{}, fmt.Errorf("invalid rgb(): %w", err)
	}
	r, err := parseRGBChannel(channels[0])
	if err != nil {
		return RGBA{}, err
	}
	g, err := parseRGBChannel(channels[1])
	if err != nil {
		return RGBA{}, err
	}
	b, err := parseRGBChannel(channels[2])
	if err != nil {
		return RGBA{}, err
	}
	a := uint8(255)
	if alphaStr != "" {
		a, err = parseAlpha(alphaStr)
		if err != nil {
			return RGBA{}, err
		}
	}
	return RGBA{R: r, G: g, B: b, A: a}, nil
}

func parseRGBChannel(tok string) (uint8, error) {
	if before, ok := strings.CutSuffix(tok, "%"); ok {
		pct, err := strconv.ParseFloat(before, 64)
		if err != nil {
			return 0, fmt.Errorf("invalid rgb percentage %q: %w", tok, err)
		}
		return clampByte((pct / 100.0) * 255.0), nil
	}
	v, err := strconv.ParseFloat(tok, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid rgb channel %q: %w", tok, err)
	}
	return clampByte(v), nil
}

func parseHSLFunc(body string) (RGBA, error) {
	channels, alphaStr, err := splitColorArgs(body)
	if err != nil {
		return RGBA{}, fmt.Errorf("invalid hsl(): %w", err)
	}
	h, err := parseAngleDeg(channels[0])
	if err != nil {
		return RGBA{}, err
	}
	sat, err := parsePercent01(channels[1])
	if err != nil {
		return RGBA{}, err
	}
	lit, err := parsePercent01(channels[2])
	if err != nil {
		return RGBA{}, err
	}
	a := uint8(255)
	if alphaStr != "" {
		a, err = parseAlpha(alphaStr)
		if err != nil {
			return RGBA{}, err
		}
	}
	r, g, b := hslToRGB(h, sat, lit)
	return RGBA{R: r, G: g, B: b, A: a}, nil
}

func parseAngleDeg(tok string) (float64, error) {
	scale := 1.0
	switch {
	case strings.HasSuffix(tok, "deg"):
		tok = tok[:len(tok)-3]
	case strings.HasSuffix(tok, "grad"):
		tok = tok[:len(tok)-4]
		scale = 0.9
	case strings.HasSuffix(tok, "rad"):
		tok = tok[:len(tok)-3]
		scale = 180.0 / math.Pi
	case strings.HasSuffix(tok, "turn"):
		tok = tok[:len(tok)-4]
		scale = 360.0
	}
	v, err := strconv.ParseFloat(tok, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid hue angle %q: %w", tok, err)
	}
	deg := math.Mod(v*scale, 360)
	if deg < 0 {
		deg += 360
	}
	return deg, nil
}

func parsePercent01(tok string) (float64, error) {
	before, ok := strings.CutSuffix(tok, "%")
	if !ok {
		return 0, fmt.Errorf("expected percentage, got %q", tok)
	}
	v, err := strconv.ParseFloat(before, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid percentage %q: %w", tok, err)
	}
	return clamp01(v / 100.0), nil
}

func parseAlpha(tok string) (uint8, error) {
	if before, ok := strings.CutSuffix(tok, "%"); ok {
		v, err := strconv.ParseFloat(before, 64)
		if err != nil {
			return 0, fmt.Errorf("invalid alpha %q: %w", tok, err)
		}
		return clampByte(clamp01(v/100.0) * 255.0), nil
	}
	v, err := strconv.ParseFloat(tok, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid alpha %q: %w", tok, err)
	}
	return clampByte(clamp01(v) * 255.0), nil
}

func hslToRGB(hDeg, s, l float64) (uint8, uint8, uint8) {
	c := (1 - math.Abs(2*l-1)) * s
	hp := hDeg / 60.0
	x := c * (1 - math.Abs(math.Mod(hp, 2)-1))
	var r1, g1, b1 float64
	switch {
	case hp < 1:
		r1, g1, b1 = c, x, 0
	case hp < 2:
		r1, g1, b1 = x, c, 0
	case hp < 3:
		r1, g1, b1 = 0, c, x
	case hp < 4:
		r1, g1, b1 = 0, x, c
	case hp < 5:
		r1, g1, b1 = x, 0, c
	default:
		r1, g1, b1 = c, 0, x
	}
	m := l - c/2
	return clampByte((r1 + m) * 255), clampByte((g1 + m) * 255), clampByte((b1 + m) * 255)
}

func clamp01(v float64) float64 {
	if math.IsNaN(v) || v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

func clampByte(v float64) uint8 {
	if math.IsNaN(v) || v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}
