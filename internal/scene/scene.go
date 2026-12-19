// Package scene defines the typed Vega-compatible Scenegraph IR, bounding-box
// calculations, deterministic JSON serialization, and shared vector path builders
// consumed identically by both SVG and PNG renderers.
package scene

import (
	"cmp"
	"encoding/json/v2"
	"math"
)

// Padding defines outer canvas padding in scene pixels.
type Padding struct {
	Top    float64 `json:"top,omitempty"`
	Right  float64 `json:"right,omitempty"`
	Bottom float64 `json:"bottom,omitempty"`
	Left   float64 `json:"left,omitempty"`
}

// Bounds represents an axis-aligned 2D bounding box in scene coordinates.
type Bounds struct {
	X1    float64 `json:"x1"`
	Y1    float64 `json:"y1"`
	X2    float64 `json:"x2"`
	Y2    float64 `json:"y2"`
	Valid bool    `json:"valid"`
}

// Width returns the horizontal extent of b, or 0 if invalid.
func (b Bounds) Width() float64 {
	if !b.Valid {
		return 0
	}
	return b.X2 - b.X1
}

// Height returns the vertical extent of b, or 0 if invalid.
func (b Bounds) Height() float64 {
	if !b.Valid {
		return 0
	}
	return b.Y2 - b.Y1
}

// AddPoint expands b to include (x, y).
func (b *Bounds) AddPoint(x, y float64) {
	if math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) {
		return
	}
	if !b.Valid {
		b.X1, b.Y1, b.X2, b.Y2 = x, y, x, y
		b.Valid = true
		return
	}
	b.X1 = min(b.X1, x)
	b.Y1 = min(b.Y1, y)
	b.X2 = max(b.X2, x)
	b.Y2 = max(b.Y2, y)
}

// AddRect expands b to include the rectangle (x1, y1, x2, y2).
func (b *Bounds) AddRect(x1, y1, x2, y2 float64) {
	if x1 > x2 {
		x1, x2 = x2, x1
	}
	if y1 > y2 {
		y1, y2 = y2, y1
	}
	b.AddPoint(x1, y1)
	b.AddPoint(x2, y2)
}

// Union expands b to include other.
func (b *Bounds) Union(other Bounds) {
	if !other.Valid {
		return
	}
	b.AddRect(other.X1, other.Y1, other.X2, other.Y2)
}

// Translate returns a copy of b shifted by (dx, dy).
func (b Bounds) Translate(dx, dy float64) Bounds {
	if !b.Valid {
		return b
	}
	return Bounds{
		X1:    b.X1 + dx,
		Y1:    b.Y1 + dy,
		X2:    b.X2 + dx,
		Y2:    b.Y2 + dy,
		Valid: true,
	}
}

// Rotate returns the axis-aligned bounding box of b rotated by deg degrees
// clockwise around (cx, cy).
func (b Bounds) Rotate(deg, cx, cy float64) Bounds {
	if !b.Valid || deg == 0 {
		return b
	}
	rad := deg * math.Pi / 180.0
	cosA := math.Cos(rad)
	sinA := math.Sin(rad)
	var out Bounds
	corners := [4][2]float64{
		{b.X1, b.Y1},
		{b.X2, b.Y1},
		{b.X2, b.Y2},
		{b.X1, b.Y2},
	}
	for _, pt := range corners {
		dx := pt[0] - cx
		dy := pt[1] - cy
		out.AddPoint(cx+dx*cosA-dy*sinA, cy+dx*sinA+dy*cosA)
	}
	return out
}

// EffectiveOpacity converts a scene opacity field to [0, 1].
// Convention: 0 means unset (defaults to 1.0 opaque); values in (0, 1] are used
// directly; values < 0 mean fully transparent (0.0).
func EffectiveOpacity(v float64) float64 {
	if v == 0 {
		return 1.0
	}
	if v < 0 {
		return 0.0
	}
	if v > 1.0 {
		return 1.0
	}
	return v
}

// GradientStop is a single color stop along a LinearGradient.
type GradientStop struct {
	Offset  float64 `json:"offset"`            // [0, 1]
	Color   string  `json:"color"`             // CSS color
	Opacity float64 `json:"opacity,omitempty"` // 0 -> 1.0, <0 -> 0.0
}

// LinearGradient defines a linear color gradient in normalized objectBoundingBox
// coordinates [0, 1] x [0, 1], used for continuous/diverging legend bars and fills.
type LinearGradient struct {
	ID    string         `json:"id"`
	X1    float64        `json:"x1"`
	Y1    float64        `json:"y1"`
	X2    float64        `json:"x2"`
	Y2    float64        `json:"y2"`
	Stops []GradientStop `json:"stops"`
}

// Scene is the top-level scenegraph produced by the layout compiler and rendered
// by the SVG and PNG renderers.
type Scene struct {
	Width      float64          `json:"width"`
	Height     float64          `json:"height"`
	Background string           `json:"background,omitempty"`
	Padding    Padding          `json:"padding,omitzero"`
	Gradients  []LinearGradient `json:"gradients,omitempty"`
	Root       *Group           `json:"root"`
}

// TotalWidth returns Width + Padding.Left + Padding.Right.
func (s *Scene) TotalWidth() float64 {
	if s == nil {
		return 0
	}
	return s.Width + s.Padding.Left + s.Padding.Right
}

// TotalHeight returns Height + Padding.Top + Padding.Bottom.
func (s *Scene) TotalHeight() float64 {
	if s == nil {
		return 0
	}
	return s.Height + s.Padding.Top + s.Padding.Bottom
}

// Bounds computes the tight bounding box of all items in Scene.Root, shifted by Padding.
func (s *Scene) Bounds() Bounds {
	if s == nil || s.Root == nil {
		return Bounds{}
	}
	b := s.Root.ItemBounds()
	if !b.Valid {
		return Bounds{}
	}
	return b.Translate(s.Padding.Left, s.Padding.Top)
}

// ToJSON serializes the Scene to deterministic, indented JSON with explicit "type"
// discriminators on every mark item.
func (s *Scene) ToJSON() ([]byte, error) {
	return json.Marshal(s)
}

// Item is implemented by every mark node in a scenegraph.
type Item interface {
	itemType() string
	ItemBounds() Bounds
}

// Group is a coordinate-space container that optionally draws a frame background/border
// and clips its child items to [0, Width] x [0, Height].
type Group struct {
	X             float64 `json:"x,omitempty"`
	Y             float64 `json:"y,omitempty"`
	Width         float64 `json:"width,omitempty"`
	Height        float64 `json:"height,omitempty"`
	Clip          bool    `json:"clip,omitempty"`
	Fill          string  `json:"fill,omitempty"`
	FillOpacity   float64 `json:"fillOpacity,omitempty"`
	Stroke        string  `json:"stroke,omitempty"`
	StrokeWidth   float64 `json:"strokeWidth,omitempty"`
	StrokeOpacity float64 `json:"strokeOpacity,omitempty"`
	Opacity       float64 `json:"opacity,omitempty"` // 0 -> 1.0, <0 -> 0.0
	Role          string  `json:"role,omitempty"`
	Class         string  `json:"class,omitempty"`
	AriaLabel     string  `json:"ariaLabel,omitempty"`
	Items         []Item  `json:"items,omitempty"`
}

func (*Group) itemType() string { return "group" }

// ItemBounds returns the bounding box of g in its parent's coordinate system.
func (g *Group) ItemBounds() Bounds {
	if g == nil {
		return Bounds{}
	}
	var b Bounds
	if g.Width > 0 && g.Height > 0 && (g.Fill != "" || g.Stroke != "" || g.Clip) {
		b.AddRect(0, 0, g.Width, g.Height)
	}
	if g.Clip && g.Width > 0 && g.Height > 0 {
		// Clipped children cannot extend outside the clip rectangle.
		return b.Translate(g.X, g.Y)
	}
	for _, it := range g.Items {
		if it != nil {
			b.Union(it.ItemBounds())
		}
	}
	return b.Translate(g.X, g.Y)
}

// MarshalJSON encodes Group with a leading "type": "group" field.
func (g Group) MarshalJSON() ([]byte, error) {
	type alias Group
	return json.Marshal(struct {
		Type string `json:"type"`
		alias
	}{Type: "group", alias: alias(g)})
}

// Rect is an axis-aligned rectangle mark with optional per-corner rounding and
// solid or linear-gradient fill.
type Rect struct {
	X                       float64         `json:"x,omitempty"`
	Y                       float64         `json:"y,omitempty"`
	Width                   float64         `json:"width,omitempty"`
	Height                  float64         `json:"height,omitempty"`
	CornerRadius            float64         `json:"cornerRadius,omitempty"`
	CornerRadiusTopLeft     float64         `json:"cornerRadiusTopLeft,omitempty"`
	CornerRadiusTopRight    float64         `json:"cornerRadiusTopRight,omitempty"`
	CornerRadiusBottomRight float64         `json:"cornerRadiusBottomRight,omitempty"`
	CornerRadiusBottomLeft  float64         `json:"cornerRadiusBottomLeft,omitempty"`
	Fill                    string          `json:"fill,omitempty"`
	FillGradient            *LinearGradient `json:"fillGradient,omitempty"`
	FillOpacity             float64         `json:"fillOpacity,omitempty"`
	Stroke                  string          `json:"stroke,omitempty"`
	StrokeWidth             float64         `json:"strokeWidth,omitempty"`
	StrokeOpacity           float64         `json:"strokeOpacity,omitempty"`
	StrokeDash              []float64       `json:"strokeDash,omitempty"`
	Opacity                 float64         `json:"opacity,omitempty"`
	Class                   string          `json:"class,omitempty"`
	AriaLabel               string          `json:"ariaLabel,omitempty"`
}

func (*Rect) itemType() string { return "rect" }

// NormalizedRect returns (x, y, w, h) with non-negative width and height.
func (r *Rect) NormalizedRect() (x, y, w, h float64) {
	x, y, w, h = r.X, r.Y, r.Width, r.Height
	if w < 0 {
		x += w
		w = -w
	}
	if h < 0 {
		y += h
		h = -h
	}
	return x, y, w, h
}

// EffectiveCornerRadii returns clamped (tl, tr, br, bl) corner radii.
func (r *Rect) EffectiveCornerRadii() (tl, tr, br, bl float64) {
	_, _, w, h := r.NormalizedRect()
	maxR := min(w, h) / 2.0
	if maxR <= 0 {
		return 0, 0, 0, 0
	}
	clampR := func(v float64) float64 {
		if v <= 0 {
			return 0
		}
		return min(v, maxR)
	}
	tl = clampR(cmp.Or(r.CornerRadiusTopLeft, r.CornerRadius))
	tr = clampR(cmp.Or(r.CornerRadiusTopRight, r.CornerRadius))
	br = clampR(cmp.Or(r.CornerRadiusBottomRight, r.CornerRadius))
	bl = clampR(cmp.Or(r.CornerRadiusBottomLeft, r.CornerRadius))
	return tl, tr, br, bl
}

// ItemBounds returns the bounding box of r.
func (r *Rect) ItemBounds() Bounds {
	if r == nil {
		return Bounds{}
	}
	x, y, w, h := r.NormalizedRect()
	var b Bounds
	b.AddRect(x, y, x+w, y+h)
	return b
}

// MarshalJSON encodes Rect with a leading "type": "rect" field.
func (r Rect) MarshalJSON() ([]byte, error) {
	type alias Rect
	return json.Marshal(struct {
		Type string `json:"type"`
		alias
	}{Type: "rect", alias: alias(r)})
}

// Rule is a straight line segment between (X, Y) and (X2, Y2).
type Rule struct {
	X             float64   `json:"x,omitempty"`
	Y             float64   `json:"y,omitempty"`
	X2            float64   `json:"x2,omitempty"`
	Y2            float64   `json:"y2,omitempty"`
	Stroke        string    `json:"stroke,omitempty"`
	StrokeWidth   float64   `json:"strokeWidth,omitempty"`
	StrokeOpacity float64   `json:"strokeOpacity,omitempty"`
	StrokeDash    []float64 `json:"strokeDash,omitempty"`
	StrokeCap     string    `json:"strokeCap,omitempty"`
	Opacity       float64   `json:"opacity,omitempty"`
	Class         string    `json:"class,omitempty"`
	AriaLabel     string    `json:"ariaLabel,omitempty"`
}

func (*Rule) itemType() string { return "rule" }

// ItemBounds returns the bounding box of r.
func (r *Rule) ItemBounds() Bounds {
	if r == nil {
		return Bounds{}
	}
	var b Bounds
	b.AddPoint(r.X, r.Y)
	b.AddPoint(r.X2, r.Y2)
	return b
}

// MarshalJSON encodes Rule with a leading "type": "rule" field.
func (r Rule) MarshalJSON() ([]byte, error) {
	type alias Rule
	return json.Marshal(struct {
		Type string `json:"type"`
		alias
	}{Type: "rule", alias: alias(r)})
}

// Point is a vertex in a Line mark. Set Gap=true to break the line across missing data.
type Point struct {
	X   float64 `json:"x"`
	Y   float64 `json:"y"`
	Gap bool    `json:"gap,omitempty"`
}

// Line is a polyline/spline mark connecting Points using Interpolate.
type Line struct {
	Points        []Point   `json:"points"`
	Interpolate   string    `json:"interpolate,omitempty"` // linear, monotone, monotone-x, monotone-y, step, step-before, step-after, basis, cardinal
	Tension       float64   `json:"tension,omitempty"`
	Stroke        string    `json:"stroke,omitempty"`
	StrokeWidth   float64   `json:"strokeWidth,omitempty"`
	StrokeOpacity float64   `json:"strokeOpacity,omitempty"`
	StrokeDash    []float64 `json:"strokeDash,omitempty"`
	StrokeCap     string    `json:"strokeCap,omitempty"`  // butt, round, square
	StrokeJoin    string    `json:"strokeJoin,omitempty"` // miter, round, bevel
	Opacity       float64   `json:"opacity,omitempty"`
	Class         string    `json:"class,omitempty"`
	AriaLabel     string    `json:"ariaLabel,omitempty"`
}

func (*Line) itemType() string { return "line" }

// ItemBounds returns the bounding box of l.
func (l *Line) ItemBounds() Bounds {
	if l == nil {
		return Bounds{}
	}
	var b Bounds
	for _, p := range l.Points {
		if !p.Gap {
			b.AddPoint(p.X, p.Y)
		}
	}
	return b
}

// MarshalJSON encodes Line with a leading "type": "line" field.
func (l Line) MarshalJSON() ([]byte, error) {
	type alias Line
	return json.Marshal(struct {
		Type string `json:"type"`
		alias
	}{Type: "line", alias: alias(l)})
}

// AreaPoint is a paired top/baseline vertex in an Area mark.
type AreaPoint struct {
	X   float64 `json:"x"`
	Y   float64 `json:"y"`
	X2  float64 `json:"x2"`
	Y2  float64 `json:"y2"`
	Gap bool    `json:"gap,omitempty"`
}

// Area is a filled region between (X, Y) and baseline (X2, Y2).
type Area struct {
	Points        []AreaPoint     `json:"points"`
	Orient        string          `json:"orient,omitempty"` // vertical (default) or horizontal
	Interpolate   string          `json:"interpolate,omitempty"`
	Tension       float64         `json:"tension,omitempty"`
	Fill          string          `json:"fill,omitempty"`
	FillGradient  *LinearGradient `json:"fillGradient,omitempty"`
	FillOpacity   float64         `json:"fillOpacity,omitempty"`
	Stroke        string          `json:"stroke,omitempty"`
	StrokeWidth   float64         `json:"strokeWidth,omitempty"`
	StrokeOpacity float64         `json:"strokeOpacity,omitempty"`
	StrokeDash    []float64       `json:"strokeDash,omitempty"`
	Opacity       float64         `json:"opacity,omitempty"`
	Class         string          `json:"class,omitempty"`
	AriaLabel     string          `json:"ariaLabel,omitempty"`
}

func (*Area) itemType() string { return "area" }

// ItemBounds returns the bounding box of a.
func (a *Area) ItemBounds() Bounds {
	if a == nil {
		return Bounds{}
	}
	var b Bounds
	for _, p := range a.Points {
		if !p.Gap {
			b.AddPoint(p.X, p.Y)
			b.AddPoint(p.X2, p.Y2)
		}
	}
	return b
}

// MarshalJSON encodes Area with a leading "type": "area" field.
func (a Area) MarshalJSON() ([]byte, error) {
	type alias Area
	return json.Marshal(struct {
		Type string `json:"type"`
		alias
	}{Type: "area", alias: alias(a)})
}

// Symbol is a point/legend glyph centered at (X, Y) with area Size (px^2).
type Symbol struct {
	X             float64   `json:"x,omitempty"`
	Y             float64   `json:"y,omitempty"`
	Shape         string    `json:"shape,omitempty"` // circle, square, cross, diamond, triangle, triangle-up/down/left/right, stroke, wedge, arrow, or SVG path
	Size          float64   `json:"size,omitempty"`  // area in px^2 (default 30)
	Angle         float64   `json:"angle,omitempty"` // degrees clockwise
	Fill          string    `json:"fill,omitempty"`
	FillOpacity   float64   `json:"fillOpacity,omitempty"`
	Stroke        string    `json:"stroke,omitempty"`
	StrokeWidth   float64   `json:"strokeWidth,omitempty"`
	StrokeOpacity float64   `json:"strokeOpacity,omitempty"`
	StrokeDash    []float64 `json:"strokeDash,omitempty"`
	Opacity       float64   `json:"opacity,omitempty"`
	Class         string    `json:"class,omitempty"`
	AriaLabel     string    `json:"ariaLabel,omitempty"`
}

func (*Symbol) itemType() string { return "symbol" }

// EffectiveSize returns Size, defaulting to 30 px^2 if <= 0.
func (s *Symbol) EffectiveSize() float64 {
	if s == nil || s.Size <= 0 {
		return 30
	}
	return s.Size
}

// ItemBounds returns the bounding box of s.
func (s *Symbol) ItemBounds() Bounds {
	if s == nil {
		return Bounds{}
	}
	r := math.Sqrt(s.EffectiveSize()) / 2.0
	var b Bounds
	b.AddRect(s.X-r, s.Y-r, s.X+r, s.Y+r)
	return b
}

// MarshalJSON encodes Symbol with a leading "type": "symbol" field.
func (s Symbol) MarshalJSON() ([]byte, error) {
	type alias Symbol
	return json.Marshal(struct {
		Type string `json:"type"`
		alias
	}{Type: "symbol", alias: alias(s)})
}

// Text is a single- or multi-line text mark anchored at (X, Y).
type Text struct {
	X             float64  `json:"x,omitempty"`
	Y             float64  `json:"y,omitempty"`
	DX            float64  `json:"dx,omitempty"`
	DY            float64  `json:"dy,omitempty"`
	Text          string   `json:"text,omitempty"`       // convenience single-line when Lines is empty
	Lines         []string `json:"lines,omitempty"`      // multi-line text
	LineHeight    float64  `json:"lineHeight,omitempty"` // default FontSize + 2
	Align         string   `json:"align,omitempty"`      // left (default), center, right
	Baseline      string   `json:"baseline,omitempty"`   // alphabetic (default), top, middle, bottom, line-top, line-bottom
	Angle         float64  `json:"angle,omitempty"`      // degrees clockwise around anchor
	Radius        float64  `json:"radius,omitempty"`     // polar offset radius
	Theta         float64  `json:"theta,omitempty"`      // polar offset angle (radians, 0 = top, clockwise)
	Limit         float64  `json:"limit,omitempty"`      // max width in px (0 = unlimited)
	Ellipsis      string   `json:"ellipsis,omitempty"`   // default "…"
	Font          string   `json:"font,omitempty"`       // CSS font-family stack
	FontSize      float64  `json:"fontSize,omitempty"`   // default 11
	FontWeight    int      `json:"fontWeight,omitempty"` // 100..900 (0 -> 400)
	FontStyle     string   `json:"fontStyle,omitempty"`  // normal or italic
	Fill          string   `json:"fill,omitempty"`
	FillOpacity   float64  `json:"fillOpacity,omitempty"`
	Stroke        string   `json:"stroke,omitempty"`
	StrokeWidth   float64  `json:"strokeWidth,omitempty"`
	StrokeOpacity float64  `json:"strokeOpacity,omitempty"`
	Opacity       float64  `json:"opacity,omitempty"`
	Class         string   `json:"class,omitempty"`
	AriaLabel     string   `json:"ariaLabel,omitempty"`
}

func (*Text) itemType() string { return "text" }

// EffectiveLines returns Lines if non-empty, otherwise a 1-element slice with Text
// (or nil if both are empty).
func (t *Text) EffectiveLines() []string {
	if t == nil {
		return nil
	}
	if len(t.Lines) > 0 {
		return t.Lines
	}
	if t.Text != "" {
		return []string{t.Text}
	}
	return nil
}

// EffectiveFontSize returns FontSize, defaulting to 11 if <= 0.
func (t *Text) EffectiveFontSize() float64 {
	if t == nil || t.FontSize <= 0 {
		return 11
	}
	return t.FontSize
}

// EffectiveLineHeight returns LineHeight, defaulting to FontSize + 2.
func (t *Text) EffectiveLineHeight() float64 {
	if t == nil {
		return 13
	}
	if t.LineHeight > 0 {
		return t.LineHeight
	}
	return t.EffectiveFontSize() + 2
}

// AnchorPoint returns the resolved anchor point (including optional Radius/Theta polar offset).
func (t *Text) AnchorPoint() (x, y float64) {
	if t == nil {
		return 0, 0
	}
	x, y = t.X, t.Y
	if t.Radius != 0 {
		a := t.Theta - math.Pi/2.0
		x += t.Radius * math.Cos(a)
		y += t.Radius * math.Sin(a)
	}
	return x, y
}

// ItemBounds returns an approximate bounding box for t (for exact font-aware bounds,
// callers with a *fonts.Registry can measure each line directly).
func (t *Text) ItemBounds() Bounds {
	if t == nil {
		return Bounds{}
	}
	lines := t.EffectiveLines()
	if len(lines) == 0 {
		return Bounds{}
	}
	h := t.EffectiveFontSize()
	lh := t.EffectiveLineHeight()
	totalH := h + lh*float64(len(lines)-1)

	maxChars := 0
	for _, line := range lines {
		if n := len([]rune(line)); n > maxChars {
			maxChars = n
		}
	}
	estW := float64(maxChars) * h * 0.6
	if t.Limit > 0 && estW > t.Limit {
		estW = t.Limit
	}

	ax, ay := t.AnchorPoint()
	dx := t.DX
	switch t.Align {
	case "center":
		dx -= estW / 2.0
	case "right":
		dx -= estW
	}
	var baseOff float64
	switch t.Baseline {
	case "top":
		baseOff = math.Round(0.79 * h)
	case "middle":
		baseOff = math.Round(0.30 * h)
	case "bottom":
		baseOff = math.Round(-0.21 * h)
	case "line-top":
		baseOff = math.Round(0.29*h + 0.5*lh)
	case "line-bottom":
		baseOff = math.Round(0.29*h - 0.5*lh)
	}
	dy := t.DY + baseOff - math.Round(0.8*h)

	var b Bounds
	b.AddRect(ax+dx, ay+dy, ax+dx+estW, ay+dy+totalH)
	if t.Angle != 0 {
		b = b.Rotate(t.Angle, ax, ay)
	}
	return b
}

// MarshalJSON encodes Text with a leading "type": "text" field.
func (t Text) MarshalJSON() ([]byte, error) {
	type alias Text
	return json.Marshal(struct {
		Type string `json:"type"`
		alias
	}{Type: "text", alias: alias(t)})
}

// Arc is a circular sector or annular donut wedge centered at (X, Y).
// StartAngle and EndAngle follow the Vega/d3-shape convention: 0 radians is
// 12 o'clock (top) and angles increase clockwise.
type Arc struct {
	X             float64         `json:"x,omitempty"`
	Y             float64         `json:"y,omitempty"`
	InnerRadius   float64         `json:"innerRadius,omitempty"`
	OuterRadius   float64         `json:"outerRadius,omitempty"`
	StartAngle    float64         `json:"startAngle,omitempty"`
	EndAngle      float64         `json:"endAngle,omitempty"`
	PadAngle      float64         `json:"padAngle,omitempty"`
	CornerRadius  float64         `json:"cornerRadius,omitempty"`
	Fill          string          `json:"fill,omitempty"`
	FillGradient  *LinearGradient `json:"fillGradient,omitempty"`
	FillOpacity   float64         `json:"fillOpacity,omitempty"`
	Stroke        string          `json:"stroke,omitempty"`
	StrokeWidth   float64         `json:"strokeWidth,omitempty"`
	StrokeOpacity float64         `json:"strokeOpacity,omitempty"`
	Opacity       float64         `json:"opacity,omitempty"`
	Class         string          `json:"class,omitempty"`
	AriaLabel     string          `json:"ariaLabel,omitempty"`
}

func (*Arc) itemType() string { return "arc" }

// ItemBounds returns the bounding box of a.
func (a *Arc) ItemBounds() Bounds {
	if a == nil {
		return Bounds{}
	}
	r := max(a.InnerRadius, a.OuterRadius)
	if r <= 0 {
		return Bounds{}
	}
	var b Bounds
	b.AddRect(a.X-r, a.Y-r, a.X+r, a.Y+r)
	return b
}

// MarshalJSON encodes Arc with a leading "type": "arc" field.
func (a Arc) MarshalJSON() ([]byte, error) {
	type alias Arc
	return json.Marshal(struct {
		Type string `json:"type"`
		alias
	}{Type: "arc", alias: alias(a)})
}

// Path renders an arbitrary SVG path data string D (used for GeoJSON/TopoJSON
// geoshape marks and custom vector shapes).
type Path struct {
	X             float64         `json:"x,omitempty"`
	Y             float64         `json:"y,omitempty"`
	D             string          `json:"d"`
	Angle         float64         `json:"angle,omitempty"`
	ScaleX        float64         `json:"scaleX,omitempty"` // 0 -> 1
	ScaleY        float64         `json:"scaleY,omitempty"` // 0 -> 1
	Fill          string          `json:"fill,omitempty"`
	FillGradient  *LinearGradient `json:"fillGradient,omitempty"`
	FillOpacity   float64         `json:"fillOpacity,omitempty"`
	Stroke        string          `json:"stroke,omitempty"`
	StrokeWidth   float64         `json:"strokeWidth,omitempty"`
	StrokeOpacity float64         `json:"strokeOpacity,omitempty"`
	StrokeDash    []float64       `json:"strokeDash,omitempty"`
	StrokeCap     string          `json:"strokeCap,omitempty"`
	StrokeJoin    string          `json:"strokeJoin,omitempty"`
	Opacity       float64         `json:"opacity,omitempty"`
	Class         string          `json:"class,omitempty"`
	AriaLabel     string          `json:"ariaLabel,omitempty"`
}

func (*Path) itemType() string { return "path" }

// ItemBounds returns the bounding box derived from parsing Path.D.
func (p *Path) ItemBounds() Bounds {
	if p == nil || p.D == "" {
		return Bounds{}
	}
	b := SVGPathBounds(p.D)
	if !b.Valid {
		return Bounds{}
	}
	sx := cmp.Or(p.ScaleX, 1.0)
	sy := cmp.Or(p.ScaleY, 1.0)
	var out Bounds
	out.AddRect(b.X1*sx+p.X, b.Y1*sy+p.Y, b.X2*sx+p.X, b.Y2*sy+p.Y)
	if p.Angle != 0 {
		out = out.Rotate(p.Angle, p.X, p.Y)
	}
	return out
}

// MarshalJSON encodes Path with a leading "type": "path" field.
func (p Path) MarshalJSON() ([]byte, error) {
	type alias Path
	return json.Marshal(struct {
		Type string `json:"type"`
		alias
	}{Type: "path", alias: alias(p)})
}
