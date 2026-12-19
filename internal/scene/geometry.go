package scene

import (
	"math"
	"strconv"
	"strings"
)

// PathOp identifies a single 2D vector drawing command in Y-down scene coordinates.
type PathOp uint8

const (
	CmdMoveTo PathOp = iota
	CmdLineTo
	CmdCubeTo
	CmdQuadTo
	CmdArcTo
	CmdClose
)

// PathCmd is one segment of a vector path in Y-down scene coordinates.
type PathCmd struct {
	Op       PathOp
	X, Y     float64
	X1, Y1   float64
	X2, Y2   float64
	RX, RY   float64
	XRot     float64 // degrees
	LargeArc bool
	Sweep    bool // true = clockwise in Y-down SVG coordinates
}

// FormatSVGPath converts a slice of PathCmd into a compact, deterministic SVG path string.
func FormatSVGPath(cmds []PathCmd) string {
	if len(cmds) == 0 {
		return ""
	}
	var b strings.Builder
	b.Grow(len(cmds) * 16)
	for i, c := range cmds {
		if i > 0 {
			b.WriteByte(' ')
		}
		switch c.Op {
		case CmdMoveTo:
			b.WriteByte('M')
			b.WriteString(FmtNum(c.X))
			b.WriteByte(',')
			b.WriteString(FmtNum(c.Y))
		case CmdLineTo:
			b.WriteByte('L')
			b.WriteString(FmtNum(c.X))
			b.WriteByte(',')
			b.WriteString(FmtNum(c.Y))
		case CmdCubeTo:
			b.WriteByte('C')
			b.WriteString(FmtNum(c.X1))
			b.WriteByte(',')
			b.WriteString(FmtNum(c.Y1))
			b.WriteByte(' ')
			b.WriteString(FmtNum(c.X2))
			b.WriteByte(',')
			b.WriteString(FmtNum(c.Y2))
			b.WriteByte(' ')
			b.WriteString(FmtNum(c.X))
			b.WriteByte(',')
			b.WriteString(FmtNum(c.Y))
		case CmdQuadTo:
			b.WriteByte('Q')
			b.WriteString(FmtNum(c.X1))
			b.WriteByte(',')
			b.WriteString(FmtNum(c.Y1))
			b.WriteByte(' ')
			b.WriteString(FmtNum(c.X))
			b.WriteByte(',')
			b.WriteString(FmtNum(c.Y))
		case CmdArcTo:
			la := byte('0')
			if c.LargeArc {
				la = '1'
			}
			sw := byte('0')
			if c.Sweep {
				sw = '1'
			}
			b.WriteByte('A')
			b.WriteString(FmtNum(c.RX))
			b.WriteByte(',')
			b.WriteString(FmtNum(c.RY))
			b.WriteByte(' ')
			b.WriteString(FmtNum(c.XRot))
			b.WriteByte(' ')
			b.WriteByte(la)
			b.WriteByte(',')
			b.WriteByte(sw)
			b.WriteByte(' ')
			b.WriteString(FmtNum(c.X))
			b.WriteByte(',')
			b.WriteString(FmtNum(c.Y))
		case CmdClose:
			b.WriteByte('Z')
		}
	}
	return b.String()
}

// FmtNum formats a float64 cleanly for SVG attributes and path coordinates
// (up to 3 decimal places, stripping trailing zeros and "-0").
func FmtNum(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) < 1e-9 {
		return "0"
	}
	s := strconv.FormatFloat(v, 'f', 3, 64)
	if strings.ContainsRune(s, '.') {
		s = strings.TrimRight(s, "0")
		s = strings.TrimRight(s, ".")
	}
	if s == "-0" || s == "" {
		return "0"
	}
	return s
}

// RectPath builds the vector path for Rect r, supporting independent per-corner
// rounding matching Vega's bezier circle approximation (C = 0.448084975506).
func RectPath(r *Rect) []PathCmd {
	if r == nil {
		return nil
	}
	x1, y1, w, h := r.NormalizedRect()
	if w <= 0 || h <= 0 {
		return nil
	}
	x2, y2 := x1+w, y1+h
	tl, tr, br, bl := r.EffectiveCornerRadii()
	if tl <= 0 && tr <= 0 && br <= 0 && bl <= 0 {
		return []PathCmd{
			{Op: CmdMoveTo, X: x1, Y: y1},
			{Op: CmdLineTo, X: x2, Y: y1},
			{Op: CmdLineTo, X: x2, Y: y2},
			{Op: CmdLineTo, X: x1, Y: y2},
			{Op: CmdClose},
		}
	}

	const c = 0.448084975506
	cmds := make([]PathCmd, 0, 10)
	cmds = append(cmds,
		PathCmd{Op: CmdMoveTo, X: x1 + tl, Y: y1},
		PathCmd{Op: CmdLineTo, X: x2 - tr, Y: y1},
	)
	if tr > 0 {
		cmds = append(cmds, PathCmd{
			Op: CmdCubeTo,
			X1: x2 - c*tr, Y1: y1,
			X2: x2, Y2: y1 + c*tr,
			X: x2, Y: y1 + tr,
		})
	}
	cmds = append(cmds, PathCmd{Op: CmdLineTo, X: x2, Y: y2 - br})
	if br > 0 {
		cmds = append(cmds, PathCmd{
			Op: CmdCubeTo,
			X1: x2, Y1: y2 - c*br,
			X2: x2 - c*br, Y2: y2,
			X: x2 - br, Y: y2,
		})
	}
	cmds = append(cmds, PathCmd{Op: CmdLineTo, X: x1 + bl, Y: y2})
	if bl > 0 {
		cmds = append(cmds, PathCmd{
			Op: CmdCubeTo,
			X1: x1 + c*bl, Y1: y2,
			X2: x1, Y2: y2 - c*bl,
			X: x1, Y: y2 - bl,
		})
	}
	cmds = append(cmds, PathCmd{Op: CmdLineTo, X: x1, Y: y1 + tl})
	if tl > 0 {
		cmds = append(cmds, PathCmd{
			Op: CmdCubeTo,
			X1: x1, Y1: y1 + c*tl,
			X2: x1 + c*tl, Y2: y1,
			X: x1 + tl, Y: y1,
		})
	}
	cmds = append(cmds, PathCmd{Op: CmdClose})
	return cmds
}

// LinePath builds the vector path for a polyline/spline across pts, honoring Gap breaks
// and Vega/d3-shape interpolation modes: linear, linear-closed, monotone, monotone-x,
// monotone-y, step, step-before, step-after, basis, cardinal.
func LinePath(pts []Point, interpolate string, tension float64) []PathCmd {
	if len(pts) == 0 {
		return nil
	}
	mode := strings.ToLower(strings.TrimSpace(interpolate))
	var out []PathCmd
	var seg []Point
	flush := func() {
		if len(seg) >= 2 {
			out = appendCurve(out, seg, mode, tension, true)
			if mode == "linear-closed" || mode == "basis-closed" || mode == "cardinal-closed" {
				out = append(out, PathCmd{Op: CmdClose})
			}
		}
		seg = seg[:0]
	}
	for _, p := range pts {
		if p.Gap || !isFinite(p.X) || !isFinite(p.Y) {
			flush()
			continue
		}
		seg = append(seg, p)
	}
	flush()
	return out
}

// AreaPath builds the closed vector path for an Area mark, splitting cleanly on gaps
// and interpolating both top (X, Y) and baseline (X2, Y2) contours.
func AreaPath(pts []AreaPoint, orient, interpolate string, tension float64) []PathCmd {
	if len(pts) == 0 {
		return nil
	}
	mode := strings.ToLower(strings.TrimSpace(interpolate))
	revMode := reverseInterpolateMode(mode)
	_ = orient

	var out []PathCmd
	var seg []AreaPoint
	flush := func() {
		n := len(seg)
		if n >= 2 {
			top := make([]Point, n)
			bot := make([]Point, n)
			for i, p := range seg {
				top[i] = Point{X: p.X, Y: p.Y}
				bot[n-1-i] = Point{X: p.X2, Y: p.Y2}
			}
			out = appendCurve(out, top, mode, tension, true)
			out = append(out, PathCmd{Op: CmdLineTo, X: bot[0].X, Y: bot[0].Y})
			out = appendCurve(out, bot, revMode, tension, false)
			out = append(out, PathCmd{Op: CmdClose})
		}
		seg = seg[:0]
	}
	for _, p := range pts {
		if p.Gap || !isFinite(p.X) || !isFinite(p.Y) || !isFinite(p.X2) || !isFinite(p.Y2) {
			flush()
			continue
		}
		seg = append(seg, p)
	}
	flush()
	return out
}

func reverseInterpolateMode(mode string) string {
	switch mode {
	case "step-before":
		return "step-after"
	case "step-after":
		return "step-before"
	default:
		return mode
	}
}

func appendCurve(out []PathCmd, pts []Point, mode string, tension float64, emitMove bool) []PathCmd {
	if len(pts) == 0 {
		return out
	}
	if emitMove {
		out = append(out, PathCmd{Op: CmdMoveTo, X: pts[0].X, Y: pts[0].Y})
	}
	if len(pts) == 1 {
		return out
	}

	switch mode {
	case "step":
		return appendStep(out, pts, 0.5)
	case "step-before":
		return appendStep(out, pts, 0.0)
	case "step-after":
		return appendStep(out, pts, 1.0)
	case "monotone", "monotone-x":
		return appendMonotoneX(out, pts)
	case "monotone-y":
		return appendMonotoneY(out, pts)
	case "basis", "basis-open", "basis-closed":
		return appendBasis(out, pts)
	case "cardinal", "cardinal-open", "cardinal-closed", "catmull-rom":
		return appendCardinal(out, pts, tension)
	default:
		for i := 1; i < len(pts); i++ {
			out = append(out, PathCmd{Op: CmdLineTo, X: pts[i].X, Y: pts[i].Y})
		}
		return out
	}
}

func appendStep(out []PathCmd, pts []Point, t float64) []PathCmd {
	for i := 1; i < len(pts); i++ {
		p0, p1 := pts[i-1], pts[i]
		switch {
		case t <= 0: // step-before
			out = append(out,
				PathCmd{Op: CmdLineTo, X: p0.X, Y: p1.Y},
				PathCmd{Op: CmdLineTo, X: p1.X, Y: p1.Y},
			)
		case t >= 1: // step-after
			out = append(out,
				PathCmd{Op: CmdLineTo, X: p1.X, Y: p0.Y},
				PathCmd{Op: CmdLineTo, X: p1.X, Y: p1.Y},
			)
		default: // step (midpoint)
			mx := p0.X*(1-t) + p1.X*t
			out = append(out,
				PathCmd{Op: CmdLineTo, X: mx, Y: p0.Y},
				PathCmd{Op: CmdLineTo, X: mx, Y: p1.Y},
				PathCmd{Op: CmdLineTo, X: p1.X, Y: p1.Y},
			)
		}
	}
	return out
}

// appendMonotoneX implements Steffen's / Fritsch-Carlson monotone cubic Hermite
// interpolation matching d3-shape curveMonotoneX.
func appendMonotoneX(out []PathCmd, pts []Point) []PathCmd {
	n := len(pts)
	if n == 2 {
		return append(out, PathCmd{Op: CmdLineTo, X: pts[1].X, Y: pts[1].Y})
	}
	slopes := make([]float64, n)
	h := make([]float64, n-1)
	s := make([]float64, n-1)
	for i := range n - 1 {
		h[i] = pts[i+1].X - pts[i].X
		if h[i] != 0 {
			s[i] = (pts[i+1].Y - pts[i].Y) / h[i]
		}
	}
	for i := 1; i < n-1; i++ {
		if h[i-1] == 0 || h[i] == 0 {
			slopes[i] = 0
			continue
		}
		p := (s[i-1]*h[i] + s[i]*h[i-1]) / (h[i-1] + h[i])
		slopes[i] = (sign(s[i-1]) + sign(s[i])) * min(math.Abs(s[i-1]), math.Abs(s[i]), 0.5*math.Abs(p))
	}
	// Endpoint one-sided slopes (d3-shape slope2).
	if h[0] != 0 {
		slopes[0] = (3*s[0] - slopes[1]) / 2
	}
	if h[n-2] != 0 {
		slopes[n-1] = (3*s[n-2] - slopes[n-2]) / 2
	}

	for i := range n - 1 {
		dx := h[i] / 3.0
		out = append(out, PathCmd{
			Op: CmdCubeTo,
			X1: pts[i].X + dx,
			Y1: pts[i].Y + dx*slopes[i],
			X2: pts[i+1].X - dx,
			Y2: pts[i+1].Y - dx*slopes[i+1],
			X:  pts[i+1].X,
			Y:  pts[i+1].Y,
		})
	}
	return out
}

func appendMonotoneY(out []PathCmd, pts []Point) []PathCmd {
	swapped := make([]Point, len(pts))
	for i, p := range pts {
		swapped[i] = Point{X: p.Y, Y: p.X}
	}
	tmp := appendMonotoneX(nil, swapped)
	for _, c := range tmp {
		c.X, c.Y = c.Y, c.X
		c.X1, c.Y1 = c.Y1, c.X1
		c.X2, c.Y2 = c.Y2, c.X2
		out = append(out, c)
	}
	return out
}

// appendBasis implements uniform cubic B-spline interpolation matching d3-shape curveBasis.
func appendBasis(out []PathCmd, pts []Point) []PathCmd {
	n := len(pts)
	if n == 2 {
		return append(out, PathCmd{Op: CmdLineTo, X: pts[1].X, Y: pts[1].Y})
	}
	out = append(out, PathCmd{
		Op: CmdLineTo,
		X:  (5*pts[0].X + pts[1].X) / 6.0,
		Y:  (5*pts[0].Y + pts[1].Y) / 6.0,
	})
	for i := 2; i < n; i++ {
		p0, p1, p2 := pts[i-2], pts[i-1], pts[i]
		out = append(out, PathCmd{
			Op: CmdCubeTo,
			X1: (2*p0.X + p1.X) / 3.0,
			Y1: (2*p0.Y + p1.Y) / 3.0,
			X2: (p0.X + 2*p1.X) / 3.0,
			Y2: (p0.Y + 2*p1.Y) / 3.0,
			X:  (p0.X + 4*p1.X + p2.X) / 6.0,
			Y:  (p0.Y + 4*p1.Y + p2.Y) / 6.0,
		})
	}
	p0, p1 := pts[n-2], pts[n-1]
	out = append(out,
		PathCmd{
			Op: CmdCubeTo,
			X1: (2*p0.X + p1.X) / 3.0,
			Y1: (2*p0.Y + p1.Y) / 3.0,
			X2: (p0.X + 2*p1.X) / 3.0,
			Y2: (p0.Y + 2*p1.Y) / 3.0,
			X:  (p0.X + 5*p1.X) / 6.0,
			Y:  (p0.Y + 5*p1.Y) / 6.0,
		},
		PathCmd{Op: CmdLineTo, X: p1.X, Y: p1.Y},
	)
	return out
}

// appendCardinal implements cardinal spline interpolation matching d3-shape curveCardinal.
func appendCardinal(out []PathCmd, pts []Point, tension float64) []PathCmd {
	n := len(pts)
	if n == 2 {
		return append(out, PathCmd{Op: CmdLineTo, X: pts[1].X, Y: pts[1].Y})
	}
	k := (1.0 - tension) / 6.0
	for i := range n - 1 {
		p0 := pts[max(0, i-1)]
		p1 := pts[i]
		p2 := pts[i+1]
		p3 := pts[min(n-1, i+2)]
		out = append(out, PathCmd{
			Op: CmdCubeTo,
			X1: p1.X + k*(p2.X-p0.X),
			Y1: p1.Y + k*(p2.Y-p0.Y),
			X2: p2.X - k*(p3.X-p1.X),
			Y2: p2.Y - k*(p3.Y-p1.Y),
			X:  p2.X,
			Y:  p2.Y,
		})
	}
	return out
}

// SymbolPath builds the centered vector path for a Vega symbol of area size (px^2)
// around (0, 0). Supports all 12 built-in Vega symbol shapes.
// If shape is an unrecognized custom SVG path string, returns (nil, shape) so callers
// can parse/emit it as a scaled custom SVG path.
func SymbolPath(shape string, size float64) ([]PathCmd, string) {
	if size <= 0 {
		size = 30
	}
	r := math.Sqrt(size) / 2.0
	const (
		halfSqrt3 = 0.8660254037844386
		tan30     = 0.5773502691896257
	)

	switch strings.ToLower(strings.TrimSpace(shape)) {
	case "", "circle":
		return []PathCmd{
			{Op: CmdMoveTo, X: r, Y: 0},
			{Op: CmdArcTo, RX: r, RY: r, LargeArc: true, Sweep: true, X: -r, Y: 0},
			{Op: CmdArcTo, RX: r, RY: r, LargeArc: true, Sweep: true, X: r, Y: 0},
			{Op: CmdClose},
		}, ""

	case "square":
		return []PathCmd{
			{Op: CmdMoveTo, X: -r, Y: -r},
			{Op: CmdLineTo, X: r, Y: -r},
			{Op: CmdLineTo, X: r, Y: r},
			{Op: CmdLineTo, X: -r, Y: r},
			{Op: CmdClose},
		}, ""

	case "cross":
		s := r / 2.5
		return []PathCmd{
			{Op: CmdMoveTo, X: -r, Y: -s},
			{Op: CmdLineTo, X: -r, Y: s},
			{Op: CmdLineTo, X: -s, Y: s},
			{Op: CmdLineTo, X: -s, Y: r},
			{Op: CmdLineTo, X: s, Y: r},
			{Op: CmdLineTo, X: s, Y: s},
			{Op: CmdLineTo, X: r, Y: s},
			{Op: CmdLineTo, X: r, Y: -s},
			{Op: CmdLineTo, X: s, Y: -s},
			{Op: CmdLineTo, X: s, Y: -r},
			{Op: CmdLineTo, X: -s, Y: -r},
			{Op: CmdLineTo, X: -s, Y: -s},
			{Op: CmdClose},
		}, ""

	case "diamond":
		return []PathCmd{
			{Op: CmdMoveTo, X: -r, Y: 0},
			{Op: CmdLineTo, X: 0, Y: -r},
			{Op: CmdLineTo, X: r, Y: 0},
			{Op: CmdLineTo, X: 0, Y: r},
			{Op: CmdClose},
		}, ""

	case "triangle":
		h := halfSqrt3 * r
		o := h - r*tan30
		return []PathCmd{
			{Op: CmdMoveTo, X: 0, Y: -h - o},
			{Op: CmdLineTo, X: -r, Y: h - o},
			{Op: CmdLineTo, X: r, Y: h - o},
			{Op: CmdClose},
		}, ""

	case "triangle-up":
		h := halfSqrt3 * r
		return []PathCmd{
			{Op: CmdMoveTo, X: 0, Y: -h},
			{Op: CmdLineTo, X: -r, Y: h},
			{Op: CmdLineTo, X: r, Y: h},
			{Op: CmdClose},
		}, ""

	case "triangle-down":
		h := halfSqrt3 * r
		return []PathCmd{
			{Op: CmdMoveTo, X: 0, Y: h},
			{Op: CmdLineTo, X: -r, Y: -h},
			{Op: CmdLineTo, X: r, Y: -h},
			{Op: CmdClose},
		}, ""

	case "triangle-right":
		h := halfSqrt3 * r
		return []PathCmd{
			{Op: CmdMoveTo, X: h, Y: 0},
			{Op: CmdLineTo, X: -h, Y: -r},
			{Op: CmdLineTo, X: -h, Y: r},
			{Op: CmdClose},
		}, ""

	case "triangle-left":
		h := halfSqrt3 * r
		return []PathCmd{
			{Op: CmdMoveTo, X: -h, Y: 0},
			{Op: CmdLineTo, X: h, Y: -r},
			{Op: CmdLineTo, X: h, Y: r},
			{Op: CmdClose},
		}, ""

	case "wedge":
		h := halfSqrt3 * r
		o := h - r*tan30
		b := r / 4.0
		return []PathCmd{
			{Op: CmdMoveTo, X: 0, Y: -h - o},
			{Op: CmdLineTo, X: -b, Y: h - o},
			{Op: CmdLineTo, X: b, Y: h - o},
			{Op: CmdClose},
		}, ""

	case "arrow":
		s := r / 7.0
		t := r / 2.5
		v := r / 8.0
		return []PathCmd{
			{Op: CmdMoveTo, X: -s, Y: r},
			{Op: CmdLineTo, X: s, Y: r},
			{Op: CmdLineTo, X: s, Y: -v},
			{Op: CmdLineTo, X: t, Y: -v},
			{Op: CmdLineTo, X: 0, Y: -r},
			{Op: CmdLineTo, X: -t, Y: -v},
			{Op: CmdLineTo, X: -s, Y: -v},
			{Op: CmdClose},
		}, ""

	case "stroke":
		return []PathCmd{
			{Op: CmdMoveTo, X: -r, Y: 0},
			{Op: CmdLineTo, X: r, Y: 0},
		}, ""

	default:
		// Custom SVG path string.
		return nil, shape
	}
}

// ArcPath builds the vector path for a pie or donut Arc mark centered at (a.X, a.Y).
// Follows Vega/d3-shape conventions: 0 radians is 12 o'clock (0, -R), increasing clockwise.
// Supports InnerRadius, OuterRadius, StartAngle, EndAngle, PadAngle, CornerRadius, and
// full-circle rings (>= 2π).
func ArcPath(a *Arc) []PathCmd {
	if a == nil {
		return nil
	}
	r0 := max(0, a.InnerRadius)
	r1 := max(0, a.OuterRadius)
	if r0 > r1 {
		r0, r1 = r1, r0
	}
	if r1 <= 1e-9 {
		return nil
	}

	a0 := a.StartAngle
	a1 := a.EndAngle
	if a1 < a0 {
		a0, a1 = a1, a0
	}
	da := a1 - a0
	if da <= 1e-9 {
		return nil
	}

	cx, cy := a.X, a.Y
	const tau = 2 * math.Pi
	const eps = 1e-6

	// Full circle or full donut ring.
	if da >= tau-eps {
		cmds := []PathCmd{
			{Op: CmdMoveTo, X: cx, Y: cy - r1},
			{Op: CmdArcTo, RX: r1, RY: r1, LargeArc: true, Sweep: true, X: cx, Y: cy + r1},
			{Op: CmdArcTo, RX: r1, RY: r1, LargeArc: true, Sweep: true, X: cx, Y: cy - r1},
			{Op: CmdClose},
		}
		if r0 > eps {
			// Inner hole wound counter-clockwise so non-zero winding punches out the center.
			cmds = append(cmds,
				PathCmd{Op: CmdMoveTo, X: cx, Y: cy - r0},
				PathCmd{Op: CmdArcTo, RX: r0, RY: r0, LargeArc: true, Sweep: false, X: cx, Y: cy + r0},
				PathCmd{Op: CmdArcTo, RX: r0, RY: r0, LargeArc: true, Sweep: false, X: cx, Y: cy - r0},
				PathCmd{Op: CmdClose},
			)
		}
		return cmds
	}

	// Apply angular padding (d3-shape linear gap approximation).
	a01, a11 := a0, a1
	a00, a10 := a0, a1
	if a.PadAngle > 0 {
		ap := min(da/2.0, a.PadAngle/2.0)
		rp := math.Sqrt(r0*r0 + r1*r1)
		p := rp * ap
		if p > eps {
			if r1 > p {
				pa1 := math.Asin(min(1, p/r1))
				if 2*pa1 < da {
					a01 = a0 + pa1
					a11 = a1 - pa1
				} else {
					mid := (a0 + a1) / 2
					a01, a11 = mid, mid
				}
			}
			if r0 > p {
				pa0 := math.Asin(min(1, p/r0))
				if 2*pa0 < da {
					a00 = a0 + pa0
					a10 = a1 - pa0
				} else {
					mid := (a0 + a1) / 2
					a00, a10 = mid, mid
				}
			} else if r0 > eps {
				mid := (a0 + a1) / 2
				a00, a10 = mid, mid
			}
		}
	}

	da1 := a11 - a01
	da0 := a10 - a00
	if da1 <= eps {
		return nil
	}

	// Convert Vega clockwise-from-top angle to screen point (x, y).
	pt := func(r, ang float64) (float64, float64) {
		return cx + r*math.Sin(ang), cy - r*math.Cos(ang)
	}

	// Clamp corner radius safely.
	rc := min(max(0, a.CornerRadius), (r1-r0)/2.0)
	if rc > eps {
		// Limit corner radius to half the outer chord so corners never overlap.
		maxOuterRC := r1 * math.Sin(min(da1/2.0, math.Pi/2.0))
		rc = min(rc, maxOuterRC*0.95)
	}

	if rc <= eps {
		x01, y01 := pt(r1, a01)
		x11, y11 := pt(r1, a11)
		large1 := da1 > math.Pi
		cmds := []PathCmd{
			{Op: CmdMoveTo, X: x01, Y: y01},
			{Op: CmdArcTo, RX: r1, RY: r1, LargeArc: large1, Sweep: true, X: x11, Y: y11},
		}
		if r0 > eps && da0 > eps {
			x10, y10 := pt(r0, a10)
			x00, y00 := pt(r0, a00)
			large0 := da0 > math.Pi
			cmds = append(cmds,
				PathCmd{Op: CmdLineTo, X: x10, Y: y10},
				PathCmd{Op: CmdArcTo, RX: r0, RY: r0, LargeArc: large0, Sweep: false, X: x00, Y: y00},
			)
		} else {
			cmds = append(cmds, PathCmd{Op: CmdLineTo, X: cx, Y: cy})
		}
		cmds = append(cmds, PathCmd{Op: CmdClose})
		return cmds
	}

	// Rounded-corner arc sector (matching d3-shape cornerTangents geometry).
	rc1 := rc
	if r1-rc1 <= eps {
		rc1 = 0
	}
	outerInset := 0.0
	if rc1 > eps {
		outerInset = math.Asin(min(1, rc1/(r1-rc1)))
		if 2*outerInset > da1 {
			outerInset = da1 / 2.0
			rc1 = r1 * math.Sin(outerInset) / (1 + math.Sin(outerInset))
		}
	}

	rc0 := 0.0
	innerInset := 0.0
	if r0 > eps && da0 > eps {
		rc0 = min(rc, r0*math.Sin(min(da0/2.0, math.Pi/2.0))*0.95)
		if rc0 > eps {
			innerInset = math.Asin(min(1, rc0/(r0+rc0)))
			if 2*innerInset > da0 {
				innerInset = da0 / 2.0
				rc0 = r0 * math.Sin(innerInset) / (1 - math.Sin(innerInset))
			}
		}
	}

	// Outer arc start/end after corner inset.
	oa0 := a01 + outerInset
	oa1 := a11 - outerInset
	ox0, oy0 := pt(r1, oa0)
	ox1, oy1 := pt(r1, oa1)
	// Radial outer corner points (distance r1-rc1 along radial edges).
	ro0x, ro0y := pt(r1-rc1, a01)
	ro1x, ro1y := pt(r1-rc1, a11)

	cmds := make([]PathCmd, 0, 10)
	cmds = append(cmds, PathCmd{Op: CmdMoveTo, X: ox0, Y: oy0})
	if oa1-oa0 > eps {
		cmds = append(cmds, PathCmd{
			Op: CmdArcTo, RX: r1, RY: r1,
			LargeArc: (oa1 - oa0) > math.Pi, Sweep: true,
			X: ox1, Y: oy1,
		})
	}
	if rc1 > eps {
		cmds = append(cmds, PathCmd{
			Op: CmdArcTo, RX: rc1, RY: rc1,
			LargeArc: false, Sweep: true,
			X: ro1x, Y: ro1y,
		})
	}

	if r0 > eps && da0 > eps {
		ia0 := a00 + innerInset
		ia1 := a10 - innerInset
		ix1, iy1 := pt(r0, ia1)
		ix0, iy0 := pt(r0, ia0)
		ri1x, ri1y := pt(r0+rc0, a10)
		ri0x, ri0y := pt(r0+rc0, a00)

		cmds = append(cmds, PathCmd{Op: CmdLineTo, X: ri1x, Y: ri1y})
		if rc0 > eps {
			cmds = append(cmds, PathCmd{
				Op: CmdArcTo, RX: rc0, RY: rc0,
				LargeArc: false, Sweep: true,
				X: ix1, Y: iy1,
			})
		}
		if ia1-ia0 > eps {
			cmds = append(cmds, PathCmd{
				Op: CmdArcTo, RX: r0, RY: r0,
				LargeArc: (ia1 - ia0) > math.Pi, Sweep: false,
				X: ix0, Y: iy0,
			})
		}
		if rc0 > eps {
			cmds = append(cmds, PathCmd{
				Op: CmdArcTo, RX: rc0, RY: rc0,
				LargeArc: false, Sweep: true,
				X: ri0x, Y: ri0y,
			})
		}
	} else {
		cmds = append(cmds, PathCmd{Op: CmdLineTo, X: cx, Y: cy})
	}

	cmds = append(cmds, PathCmd{Op: CmdLineTo, X: ro0x, Y: ro0y})
	if rc1 > eps {
		cmds = append(cmds, PathCmd{
			Op: CmdArcTo, RX: rc1, RY: rc1,
			LargeArc: false, Sweep: true,
			X: ox0, Y: oy0,
		})
	}
	cmds = append(cmds, PathCmd{Op: CmdClose})
	return cmds
}

// SVGPathBounds computes a conservative axis-aligned bounding box by scanning
// coordinate commands in an SVG path string (M/m, L/l, H/h, V/v, C/c, S/s, Q/q, T/t, A/a, Z/z).
func SVGPathBounds(d string) Bounds {
	var b Bounds
	var curX, curY, startX, startY float64
	i := 0
	n := len(d)
	var cmd byte

	skipSep := func() {
		for i < n && (d[i] == ' ' || d[i] == '\t' || d[i] == '\n' || d[i] == '\r' || d[i] == ',') {
			i++
		}
	}
	readFloat := func() (float64, bool) {
		skipSep()
		if i >= n {
			return 0, false
		}
		start := i
		if d[i] == '+' || d[i] == '-' {
			i++
		}
		hasDigit := false
		for i < n && d[i] >= '0' && d[i] <= '9' {
			i++
			hasDigit = true
		}
		if i < n && d[i] == '.' {
			i++
			for i < n && d[i] >= '0' && d[i] <= '9' {
				i++
				hasDigit = true
			}
		}
		if !hasDigit {
			i = start
			return 0, false
		}
		if i < n && (d[i] == 'e' || d[i] == 'E') {
			expStart := i
			i++
			if i < n && (d[i] == '+' || d[i] == '-') {
				i++
			}
			expDigits := false
			for i < n && d[i] >= '0' && d[i] <= '9' {
				i++
				expDigits = true
			}
			if !expDigits {
				i = expStart
			}
		}
		v, err := strconv.ParseFloat(d[start:i], 64)
		if err != nil {
			return 0, false
		}
		return v, true
	}
	readFlag := func() (float64, bool) {
		skipSep()
		if i >= n || (d[i] != '0' && d[i] != '1') {
			return 0, false
		}
		v := float64(d[i] - '0')
		i++
		return v, true
	}

	for {
		skipSep()
		if i >= n {
			break
		}
		ch := d[i]
		if (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') {
			cmd = ch
			i++
		} else if cmd == 0 {
			break
		}

		switch cmd {
		case 'M', 'm':
			x, ok1 := readFloat()
			y, ok2 := readFloat()
			if !ok1 || !ok2 {
				return b
			}
			if cmd == 'm' {
				x += curX
				y += curY
				cmd = 'l'
			} else {
				cmd = 'L'
			}
			curX, curY = x, y
			startX, startY = x, y
			b.AddPoint(curX, curY)
		case 'L', 'l', 'T', 't':
			x, ok1 := readFloat()
			y, ok2 := readFloat()
			if !ok1 || !ok2 {
				return b
			}
			if cmd == 'l' || cmd == 't' {
				x += curX
				y += curY
			}
			curX, curY = x, y
			b.AddPoint(curX, curY)
		case 'H', 'h':
			x, ok := readFloat()
			if !ok {
				return b
			}
			if cmd == 'h' {
				x += curX
			}
			curX = x
			b.AddPoint(curX, curY)
		case 'V', 'v':
			y, ok := readFloat()
			if !ok {
				return b
			}
			if cmd == 'v' {
				y += curY
			}
			curY = y
			b.AddPoint(curX, curY)
		case 'C', 'c':
			x1, ok1 := readFloat()
			y1, ok2 := readFloat()
			x2, ok3 := readFloat()
			y2, ok4 := readFloat()
			x, ok5 := readFloat()
			y, ok6 := readFloat()
			if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 {
				return b
			}
			if cmd == 'c' {
				x1 += curX
				y1 += curY
				x2 += curX
				y2 += curY
				x += curX
				y += curY
			}
			b.AddPoint(x1, y1)
			b.AddPoint(x2, y2)
			curX, curY = x, y
			b.AddPoint(curX, curY)
		case 'S', 's', 'Q', 'q':
			x1, ok1 := readFloat()
			y1, ok2 := readFloat()
			x, ok3 := readFloat()
			y, ok4 := readFloat()
			if !ok1 || !ok2 || !ok3 || !ok4 {
				return b
			}
			if cmd == 's' || cmd == 'q' {
				x1 += curX
				y1 += curY
				x += curX
				y += curY
			}
			b.AddPoint(x1, y1)
			curX, curY = x, y
			b.AddPoint(curX, curY)
		case 'A', 'a':
			rx, ok1 := readFloat()
			ry, ok2 := readFloat()
			_, ok3 := readFloat() // rot
			_, ok4 := readFlag()  // large
			_, ok5 := readFlag()  // sweep
			x, ok6 := readFloat()
			y, ok7 := readFloat()
			if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 || !ok7 {
				return b
			}
			if cmd == 'a' {
				x += curX
				y += curY
			}
			mx, my := (curX+x)/2, (curY+y)/2
			b.AddPoint(mx-math.Abs(rx), my-math.Abs(ry))
			b.AddPoint(mx+math.Abs(rx), my+math.Abs(ry))
			curX, curY = x, y
			b.AddPoint(curX, curY)
		case 'Z', 'z':
			curX, curY = startX, startY
			cmd = 0
		default:
			return b
		}
	}
	return b
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func sign(v float64) float64 {
	if v < 0 {
		return -1
	}
	if v > 0 {
		return 1
	}
	return 0
}
