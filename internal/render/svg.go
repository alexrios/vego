package render

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/alexrios/vego/internal/fonts"
	"github.com/alexrios/vego/internal/scene"
)

type svgAttr struct {
	k string
	v string
}

type svgClipDef struct {
	id string
	w  float64
	h  float64
}

type svgEmitter struct {
	ctx       context.Context
	fonts     *fonts.Registry
	gradients map[string]scene.LinearGradient
	gradSeq   int
	clips     []svgClipDef
	clipSeq   int
}

// RenderSVG serializes s into a deterministic, strictly XML-valid SVG 1.1 document.
// Text items are emitted as real <text font-family="..."> elements (never outlined
// to <path>) so downstream scanners (e.g. leakcheck) can inspect rendered text.
func RenderSVG(ctx context.Context, s *scene.Scene, opts Options) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s == nil {
		return nil, errors.New("render SVG: scene is nil")
	}

	reg, err := opts.resolveFonts()
	if err != nil {
		return nil, fmt.Errorf("render SVG: resolve fonts: %w", err)
	}

	totalW := max(1.0, s.TotalWidth())
	totalH := max(1.0, s.TotalHeight())

	em := &svgEmitter{
		ctx:       ctx,
		fonts:     reg,
		gradients: make(map[string]scene.LinearGradient, len(s.Gradients)),
	}
	for _, g := range s.Gradients {
		if g.ID != "" {
			em.gradients[g.ID] = g
		}
	}

	var body strings.Builder

	// Background rectangle preserves exact caller color string (e.g., "#ABCDEF").
	if bg := strings.TrimSpace(s.Background); bg != "" && !isNoneColor(bg) {
		writeSelfClosingTag(&body, "  ", "rect", []svgAttr{
			{k: "fill", v: bg},
			{k: "height", v: scene.FmtNum(totalH)},
			{k: "width", v: scene.FmtNum(totalW)},
			{k: "x", v: "0"},
			{k: "y", v: "0"},
		})
	}

	if s.Root != nil {
		hasPad := s.Padding.Left != 0 || s.Padding.Top != 0
		indent := "  "
		if hasPad {
			writeOpenTag(&body, indent, "g", []svgAttr{
				{k: "transform", v: fmt.Sprintf("translate(%s,%s)", scene.FmtNum(s.Padding.Left), scene.FmtNum(s.Padding.Top))},
			})
			indent += "  "
		}
		if err := em.writeGroup(&body, indent, s.Root); err != nil {
			return nil, err
		}
		if hasPad {
			body.WriteString("  </g>\n")
		}
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var out strings.Builder
	out.Grow(body.Len() + 512)
	writeOpenTag(&out, "", "svg", []svgAttr{
		{k: "height", v: scene.FmtNum(totalH)},
		{k: "version", v: "1.1"},
		{k: "viewBox", v: fmt.Sprintf("0 0 %s %s", scene.FmtNum(totalW), scene.FmtNum(totalH))},
		{k: "width", v: scene.FmtNum(totalW)},
		{k: "xmlns", v: "http://www.w3.org/2000/svg"},
	})

	if len(em.gradients) > 0 || len(em.clips) > 0 {
		out.WriteString("  <defs>\n")
		em.writeDefs(&out)
		out.WriteString("  </defs>\n")
	}

	out.WriteString(body.String())
	out.WriteString("</svg>\n")
	return []byte(out.String()), nil
}

func (e *svgEmitter) writeDefs(w *strings.Builder) {
	if len(e.gradients) > 0 {
		ids := make([]string, 0, len(e.gradients))
		for id := range e.gradients {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		for _, id := range ids {
			g := e.gradients[id]
			writeOpenTag(w, "    ", "linearGradient", []svgAttr{
				{k: "id", v: id},
				{k: "x1", v: scene.FmtNum(g.X1)},
				{k: "x2", v: scene.FmtNum(g.X2)},
				{k: "y1", v: scene.FmtNum(g.Y1)},
				{k: "y2", v: scene.FmtNum(g.Y2)},
			})
			for _, st := range g.Stops {
				attrs := []svgAttr{
					{k: "offset", v: scene.FmtNum(clamp01(st.Offset))},
					{k: "stop-color", v: st.Color},
				}
				if op := scene.EffectiveOpacity(st.Opacity); op < 0.9999 {
					attrs = append(attrs, svgAttr{k: "stop-opacity", v: scene.FmtNum(op)})
				}
				writeSelfClosingTag(w, "      ", "stop", attrs)
			}
			w.WriteString("    </linearGradient>\n")
		}
	}

	for _, c := range e.clips {
		writeOpenTag(w, "    ", "clipPath", []svgAttr{{k: "id", v: c.id}})
		writeSelfClosingTag(w, "      ", "rect", []svgAttr{
			{k: "height", v: scene.FmtNum(c.h)},
			{k: "width", v: scene.FmtNum(c.w)},
			{k: "x", v: "0"},
			{k: "y", v: "0"},
		})
		w.WriteString("    </clipPath>\n")
	}
}

func (e *svgEmitter) registerGradient(g *scene.LinearGradient) string {
	if g == nil {
		return ""
	}
	id := strings.TrimSpace(g.ID)
	if id == "" {
		e.gradSeq++
		id = fmt.Sprintf("vego-grad-%d", e.gradSeq)
	}
	cp := *g
	cp.ID = id
	e.gradients[id] = cp
	return id
}

func (e *svgEmitter) registerClip(w, h float64) string {
	e.clipSeq++
	id := fmt.Sprintf("vego-clip-%d", e.clipSeq)
	e.clips = append(e.clips, svgClipDef{id: id, w: w, h: h})
	return id
}

func (e *svgEmitter) writeGroup(w *strings.Builder, indent string, g *scene.Group) error {
	if err := e.ctx.Err(); err != nil {
		return err
	}
	if g == nil {
		return nil
	}
	op := scene.EffectiveOpacity(g.Opacity)
	if op <= 0 {
		return nil
	}

	var attrs []svgAttr
	if g.AriaLabel != "" {
		attrs = append(attrs, svgAttr{k: "aria-label", v: g.AriaLabel})
	}
	if g.Class != "" {
		attrs = append(attrs, svgAttr{k: "class", v: g.Class})
	}
	if g.Role != "" {
		attrs = append(attrs, svgAttr{k: "data-role", v: g.Role})
	}
	if op < 0.9999 {
		attrs = append(attrs, svgAttr{k: "opacity", v: scene.FmtNum(op)})
	}
	if g.X != 0 || g.Y != 0 {
		attrs = append(attrs, svgAttr{k: "transform", v: fmt.Sprintf("translate(%s,%s)", scene.FmtNum(g.X), scene.FmtNum(g.Y))})
	}

	writeOpenTag(w, indent, "g", attrs)
	childIndent := indent + "  "

	// Optional group frame fill before children.
	if g.Width > 0 && g.Height > 0 && strings.TrimSpace(g.Fill) != "" && !isNoneColor(g.Fill) {
		fillAttrs := []svgAttr{
			{k: "fill", v: strings.TrimSpace(g.Fill)},
			{k: "height", v: scene.FmtNum(g.Height)},
			{k: "width", v: scene.FmtNum(g.Width)},
			{k: "x", v: "0"},
			{k: "y", v: "0"},
		}
		if fo := scene.EffectiveOpacity(g.FillOpacity); fo < 0.9999 {
			fillAttrs = append(fillAttrs, svgAttr{k: "fill-opacity", v: scene.FmtNum(fo)})
		}
		writeSelfClosingTag(w, childIndent, "rect", fillAttrs)
	}

	itemIndent := childIndent
	clipped := g.Clip && g.Width > 0 && g.Height > 0
	if clipped {
		clipID := e.registerClip(g.Width, g.Height)
		writeOpenTag(w, childIndent, "g", []svgAttr{
			{k: "clip-path", v: fmt.Sprintf("url(#%s)", clipID)},
		})
		itemIndent = childIndent + "  "
	}

	for _, it := range g.Items {
		if err := e.writeItem(w, itemIndent, it); err != nil {
			return err
		}
	}

	if clipped {
		w.WriteString(childIndent)
		w.WriteString("</g>\n")
	}

	// Optional group frame stroke drawn on top of children (matching Vega frame borders).
	if g.Width > 0 && g.Height > 0 && strings.TrimSpace(g.Stroke) != "" && !isNoneColor(g.Stroke) {
		sw := g.StrokeWidth
		if sw <= 0 {
			sw = 1
		}
		strokeAttrs := []svgAttr{
			{k: "fill", v: "none"},
			{k: "height", v: scene.FmtNum(g.Height)},
			{k: "stroke", v: strings.TrimSpace(g.Stroke)},
			{k: "stroke-width", v: scene.FmtNum(sw)},
			{k: "width", v: scene.FmtNum(g.Width)},
			{k: "x", v: "0"},
			{k: "y", v: "0"},
		}
		if so := scene.EffectiveOpacity(g.StrokeOpacity); so < 0.9999 {
			strokeAttrs = append(strokeAttrs, svgAttr{k: "stroke-opacity", v: scene.FmtNum(so)})
		}
		writeSelfClosingTag(w, childIndent, "rect", strokeAttrs)
	}

	w.WriteString(indent)
	w.WriteString("</g>\n")
	return nil
}

func (e *svgEmitter) writeItem(w *strings.Builder, indent string, item scene.Item) error {
	if err := e.ctx.Err(); err != nil {
		return err
	}
	switch it := item.(type) {
	case nil:
		return nil
	case *scene.Group:
		return e.writeGroup(w, indent, it)
	case *scene.Rect:
		e.writeRect(w, indent, it)
	case *scene.Rule:
		e.writeRule(w, indent, it)
	case *scene.Line:
		e.writeLine(w, indent, it)
	case *scene.Area:
		e.writeArea(w, indent, it)
	case *scene.Symbol:
		e.writeSymbol(w, indent, it)
	case *scene.Text:
		e.writeText(w, indent, it)
	case *scene.Arc:
		e.writeArc(w, indent, it)
	case *scene.Path:
		e.writePath(w, indent, it)
	}
	return nil
}

func (e *svgEmitter) resolveSVGFill(fill string, grad *scene.LinearGradient) string {
	if grad != nil {
		id := e.registerGradient(grad)
		if id != "" {
			return fmt.Sprintf("url(#%s)", id)
		}
	}
	f := strings.TrimSpace(fill)
	if f == "" || isNoneColor(f) {
		return "none"
	}
	return f
}

func (e *svgEmitter) writeRect(w *strings.Builder, indent string, r *scene.Rect) {
	op := scene.EffectiveOpacity(r.Opacity)
	if op <= 0 {
		return
	}
	x, y, rw, rh := r.NormalizedRect()
	if rw <= 0 || rh <= 0 {
		return
	}

	fillVal := e.resolveSVGFill(r.Fill, r.FillGradient)
	strokeVal := strings.TrimSpace(r.Stroke)
	if isNoneColor(strokeVal) {
		strokeVal = ""
	}
	if fillVal == "none" && strokeVal == "" {
		return
	}

	tl, tr, br, bl := r.EffectiveCornerRadii()
	attrs := make([]svgAttr, 0, 13)
	if r.AriaLabel != "" {
		attrs = append(attrs, svgAttr{k: "aria-label", v: r.AriaLabel})
	}
	if r.Class != "" {
		attrs = append(attrs, svgAttr{k: "class", v: r.Class})
	}
	attrs = append(attrs, svgAttr{k: "fill", v: fillVal})
	if fillVal != "none" {
		if fo := scene.EffectiveOpacity(r.FillOpacity); fo < 0.9999 {
			attrs = append(attrs, svgAttr{k: "fill-opacity", v: scene.FmtNum(fo)})
		}
	}
	if op < 0.9999 {
		attrs = append(attrs, svgAttr{k: "opacity", v: scene.FmtNum(op)})
	}
	attrs = appendStrokeAttrs(attrs, strokeVal, r.StrokeWidth, r.StrokeOpacity, r.StrokeDash, "", "")

	// Use clean <rect> when corners are sharp or uniform; use <path> for asymmetric corners.
	if tl == tr && tr == br && br == bl {
		attrs = append(attrs,
			svgAttr{k: "height", v: scene.FmtNum(rh)},
			svgAttr{k: "width", v: scene.FmtNum(rw)},
			svgAttr{k: "x", v: scene.FmtNum(x)},
			svgAttr{k: "y", v: scene.FmtNum(y)},
		)
		if tl > 0 {
			attrs = append(attrs,
				svgAttr{k: "rx", v: scene.FmtNum(tl)},
				svgAttr{k: "ry", v: scene.FmtNum(tl)},
			)
		}
		writeSelfClosingTag(w, indent, "rect", attrs)
		return
	}

	d := scene.FormatSVGPath(scene.RectPath(r))
	if d == "" {
		return
	}
	attrs = append(attrs, svgAttr{k: "d", v: d})
	writeSelfClosingTag(w, indent, "path", attrs)
}

func (e *svgEmitter) writeRule(w *strings.Builder, indent string, r *scene.Rule) {
	op := scene.EffectiveOpacity(r.Opacity)
	if op <= 0 {
		return
	}
	strokeVal := strings.TrimSpace(r.Stroke)
	if strokeVal == "" || isNoneColor(strokeVal) {
		return
	}
	attrs := []svgAttr{
		{k: "x1", v: scene.FmtNum(r.X)},
		{k: "x2", v: scene.FmtNum(r.X2)},
		{k: "y1", v: scene.FmtNum(r.Y)},
		{k: "y2", v: scene.FmtNum(r.Y2)},
	}
	if r.AriaLabel != "" {
		attrs = append(attrs, svgAttr{k: "aria-label", v: r.AriaLabel})
	}
	if r.Class != "" {
		attrs = append(attrs, svgAttr{k: "class", v: r.Class})
	}
	if op < 0.9999 {
		attrs = append(attrs, svgAttr{k: "opacity", v: scene.FmtNum(op)})
	}
	attrs = appendStrokeAttrs(attrs, strokeVal, r.StrokeWidth, r.StrokeOpacity, r.StrokeDash, r.StrokeCap, "")
	writeSelfClosingTag(w, indent, "line", attrs)
}

func (e *svgEmitter) writeLine(w *strings.Builder, indent string, l *scene.Line) {
	op := scene.EffectiveOpacity(l.Opacity)
	if op <= 0 {
		return
	}
	strokeVal := strings.TrimSpace(l.Stroke)
	if strokeVal == "" || isNoneColor(strokeVal) {
		return
	}
	d := scene.FormatSVGPath(scene.LinePath(l.Points, l.Interpolate, l.Tension))
	if d == "" {
		return
	}
	attrs := []svgAttr{
		{k: "d", v: d},
		{k: "fill", v: "none"},
	}
	if l.AriaLabel != "" {
		attrs = append(attrs, svgAttr{k: "aria-label", v: l.AriaLabel})
	}
	if l.Class != "" {
		attrs = append(attrs, svgAttr{k: "class", v: l.Class})
	}
	if op < 0.9999 {
		attrs = append(attrs, svgAttr{k: "opacity", v: scene.FmtNum(op)})
	}
	attrs = appendStrokeAttrs(attrs, strokeVal, l.StrokeWidth, l.StrokeOpacity, l.StrokeDash, l.StrokeCap, l.StrokeJoin)
	writeSelfClosingTag(w, indent, "path", attrs)
}

func (e *svgEmitter) writeArea(w *strings.Builder, indent string, a *scene.Area) {
	op := scene.EffectiveOpacity(a.Opacity)
	if op <= 0 {
		return
	}
	d := scene.FormatSVGPath(scene.AreaPath(a.Points, a.Orient, a.Interpolate, a.Tension))
	if d == "" {
		return
	}
	fillVal := e.resolveSVGFill(a.Fill, a.FillGradient)
	strokeVal := strings.TrimSpace(a.Stroke)
	if isNoneColor(strokeVal) {
		strokeVal = ""
	}
	if fillVal == "none" && strokeVal == "" {
		return
	}
	attrs := []svgAttr{
		{k: "d", v: d},
		{k: "fill", v: fillVal},
	}
	if a.AriaLabel != "" {
		attrs = append(attrs, svgAttr{k: "aria-label", v: a.AriaLabel})
	}
	if a.Class != "" {
		attrs = append(attrs, svgAttr{k: "class", v: a.Class})
	}
	if fillVal != "none" {
		if fo := scene.EffectiveOpacity(a.FillOpacity); fo < 0.9999 {
			attrs = append(attrs, svgAttr{k: "fill-opacity", v: scene.FmtNum(fo)})
		}
	}
	if op < 0.9999 {
		attrs = append(attrs, svgAttr{k: "opacity", v: scene.FmtNum(op)})
	}
	attrs = appendStrokeAttrs(attrs, strokeVal, a.StrokeWidth, a.StrokeOpacity, a.StrokeDash, "", "")
	writeSelfClosingTag(w, indent, "path", attrs)
}

func (e *svgEmitter) writeSymbol(w *strings.Builder, indent string, s *scene.Symbol) {
	op := scene.EffectiveOpacity(s.Opacity)
	if op <= 0 {
		return
	}
	fillVal := strings.TrimSpace(s.Fill)
	if fillVal == "" || isNoneColor(fillVal) {
		fillVal = "none"
	}
	strokeVal := strings.TrimSpace(s.Stroke)
	if isNoneColor(strokeVal) {
		strokeVal = ""
	}
	if fillVal == "none" && strokeVal == "" {
		return
	}

	size := s.EffectiveSize()
	cmds, custom := scene.SymbolPath(s.Shape, size)
	var d string
	var transform string
	if custom != "" {
		d = custom
		scale := math.Sqrt(size) / 2.0
		transform = fmt.Sprintf("translate(%s,%s)", scene.FmtNum(s.X), scene.FmtNum(s.Y))
		if s.Angle != 0 {
			transform += fmt.Sprintf(" rotate(%s)", scene.FmtNum(s.Angle))
		}
		transform += fmt.Sprintf(" scale(%s)", scene.FmtNum(scale))
	} else {
		d = scene.FormatSVGPath(cmds)
		transform = fmt.Sprintf("translate(%s,%s)", scene.FmtNum(s.X), scene.FmtNum(s.Y))
		if s.Angle != 0 {
			transform += fmt.Sprintf(" rotate(%s)", scene.FmtNum(s.Angle))
		}
	}
	if d == "" {
		return
	}

	attrs := []svgAttr{
		{k: "d", v: d},
		{k: "fill", v: fillVal},
		{k: "transform", v: transform},
	}
	if s.AriaLabel != "" {
		attrs = append(attrs, svgAttr{k: "aria-label", v: s.AriaLabel})
	}
	if s.Class != "" {
		attrs = append(attrs, svgAttr{k: "class", v: s.Class})
	}
	if fillVal != "none" {
		if fo := scene.EffectiveOpacity(s.FillOpacity); fo < 0.9999 {
			attrs = append(attrs, svgAttr{k: "fill-opacity", v: scene.FmtNum(fo)})
		}
	}
	if op < 0.9999 {
		attrs = append(attrs, svgAttr{k: "opacity", v: scene.FmtNum(op)})
	}
	attrs = appendStrokeAttrs(attrs, strokeVal, s.StrokeWidth, s.StrokeOpacity, s.StrokeDash, "", "")
	writeSelfClosingTag(w, indent, "path", attrs)
}

func (e *svgEmitter) writeText(w *strings.Builder, indent string, t *scene.Text) {
	op := scene.EffectiveOpacity(t.Opacity)
	if op <= 0 {
		return
	}
	lines := t.EffectiveLines()
	if len(lines) == 0 {
		return
	}

	fillVal := strings.TrimSpace(t.Fill)
	if fillVal == "" || isNoneColor(fillVal) {
		fillVal = "none"
	}
	strokeVal := strings.TrimSpace(t.Stroke)
	if isNoneColor(strokeVal) {
		strokeVal = ""
	}
	if fillVal == "none" && strokeVal == "" {
		return
	}

	fontFamily := cmp.Or(strings.TrimSpace(t.Font), "sans-serif")
	fontSize := t.EffectiveFontSize()
	lineHeight := t.EffectiveLineHeight()
	weight := t.FontWeight
	if weight <= 0 {
		weight = 400
	}
	italic := strings.EqualFold(strings.TrimSpace(t.FontStyle), "italic") ||
		strings.EqualFold(strings.TrimSpace(t.FontStyle), "oblique")

	anchor := "start"
	switch strings.ToLower(strings.TrimSpace(t.Align)) {
	case "center":
		anchor = "middle"
	case "right":
		anchor = "end"
	}

	ax, ay := t.AnchorPoint()
	baseOff := fonts.BaselineOffset(t.Baseline, fontSize, lineHeight)
	dx := t.DX
	dy := t.DY + baseOff

	attrs := make([]svgAttr, 0, 15)
	if t.AriaLabel != "" {
		attrs = append(attrs, svgAttr{k: "aria-label", v: t.AriaLabel})
	}
	if t.Class != "" {
		attrs = append(attrs, svgAttr{k: "class", v: t.Class})
	}
	attrs = append(attrs,
		svgAttr{k: "fill", v: fillVal},
		svgAttr{k: "font-family", v: fontFamily},
		svgAttr{k: "font-size", v: scene.FmtNum(fontSize) + "px"},
		svgAttr{k: "text-anchor", v: anchor},
	)
	if weight != 400 {
		attrs = append(attrs, svgAttr{k: "font-weight", v: strconv.Itoa(weight)})
	}
	if italic {
		attrs = append(attrs, svgAttr{k: "font-style", v: "italic"})
	}
	if fillVal != "none" {
		if fo := scene.EffectiveOpacity(t.FillOpacity); fo < 0.9999 {
			attrs = append(attrs, svgAttr{k: "fill-opacity", v: scene.FmtNum(fo)})
		}
	}
	if op < 0.9999 {
		attrs = append(attrs, svgAttr{k: "opacity", v: scene.FmtNum(op)})
	}
	attrs = appendStrokeAttrs(attrs, strokeVal, t.StrokeWidth, t.StrokeOpacity, nil, "", "")

	if t.Angle != 0 {
		tf := fmt.Sprintf("translate(%s,%s) rotate(%s)", scene.FmtNum(ax), scene.FmtNum(ay), scene.FmtNum(t.Angle))
		if dx != 0 || dy != 0 {
			tf += fmt.Sprintf(" translate(%s,%s)", scene.FmtNum(dx), scene.FmtNum(dy))
		}
		attrs = append(attrs, svgAttr{k: "transform", v: tf})
	} else {
		attrs = append(attrs,
			svgAttr{k: "x", v: scene.FmtNum(ax + dx)},
			svgAttr{k: "y", v: scene.FmtNum(ay + dy)},
		)
	}

	formatLine := func(s string) string {
		if t.Limit > 0 && e.fonts != nil {
			return e.fonts.Truncate(fontFamily, weight, italic, fontSize, s, t.Limit, t.Ellipsis)
		}
		return s
	}

	if len(lines) == 1 {
		writeElementTag(w, indent, "text", attrs, xmlTextEscape(formatLine(lines[0])))
		return
	}

	// Multi-line text via <tspan> elements.
	writeOpenTagInline(w, indent, "text", attrs)
	baseX := "0"
	if t.Angle == 0 {
		baseX = scene.FmtNum(ax + dx)
	}
	for i, line := range lines {
		dyStr := "0"
		if i > 0 {
			dyStr = scene.FmtNum(lineHeight)
		}
		writeElementTagInline(w, "tspan", []svgAttr{
			{k: "dy", v: dyStr},
			{k: "x", v: baseX},
		}, xmlTextEscape(formatLine(line)))
	}
	w.WriteString("</text>\n")
}

func (e *svgEmitter) writeArc(w *strings.Builder, indent string, a *scene.Arc) {
	op := scene.EffectiveOpacity(a.Opacity)
	if op <= 0 {
		return
	}
	d := scene.FormatSVGPath(scene.ArcPath(a))
	if d == "" {
		return
	}
	fillVal := e.resolveSVGFill(a.Fill, a.FillGradient)
	strokeVal := strings.TrimSpace(a.Stroke)
	if isNoneColor(strokeVal) {
		strokeVal = ""
	}
	if fillVal == "none" && strokeVal == "" {
		return
	}
	attrs := []svgAttr{
		{k: "d", v: d},
		{k: "fill", v: fillVal},
	}
	if a.AriaLabel != "" {
		attrs = append(attrs, svgAttr{k: "aria-label", v: a.AriaLabel})
	}
	if a.Class != "" {
		attrs = append(attrs, svgAttr{k: "class", v: a.Class})
	}
	if fillVal != "none" {
		if fo := scene.EffectiveOpacity(a.FillOpacity); fo < 0.9999 {
			attrs = append(attrs, svgAttr{k: "fill-opacity", v: scene.FmtNum(fo)})
		}
	}
	if op < 0.9999 {
		attrs = append(attrs, svgAttr{k: "opacity", v: scene.FmtNum(op)})
	}
	attrs = appendStrokeAttrs(attrs, strokeVal, a.StrokeWidth, a.StrokeOpacity, nil, "", "")
	writeSelfClosingTag(w, indent, "path", attrs)
}

func (e *svgEmitter) writePath(w *strings.Builder, indent string, p *scene.Path) {
	op := scene.EffectiveOpacity(p.Opacity)
	if op <= 0 || strings.TrimSpace(p.D) == "" {
		return
	}
	fillVal := e.resolveSVGFill(p.Fill, p.FillGradient)
	strokeVal := strings.TrimSpace(p.Stroke)
	if isNoneColor(strokeVal) {
		strokeVal = ""
	}
	if fillVal == "none" && strokeVal == "" {
		return
	}
	attrs := []svgAttr{
		{k: "d", v: p.D},
		{k: "fill", v: fillVal},
	}
	if p.AriaLabel != "" {
		attrs = append(attrs, svgAttr{k: "aria-label", v: p.AriaLabel})
	}
	if p.Class != "" {
		attrs = append(attrs, svgAttr{k: "class", v: p.Class})
	}
	if fillVal != "none" {
		if fo := scene.EffectiveOpacity(p.FillOpacity); fo < 0.9999 {
			attrs = append(attrs, svgAttr{k: "fill-opacity", v: scene.FmtNum(fo)})
		}
	}
	if op < 0.9999 {
		attrs = append(attrs, svgAttr{k: "opacity", v: scene.FmtNum(op)})
	}

	var tParts []string
	if p.X != 0 || p.Y != 0 {
		tParts = append(tParts, fmt.Sprintf("translate(%s,%s)", scene.FmtNum(p.X), scene.FmtNum(p.Y)))
	}
	if p.Angle != 0 {
		tParts = append(tParts, fmt.Sprintf("rotate(%s)", scene.FmtNum(p.Angle)))
	}
	sx := cmp.Or(p.ScaleX, 1.0)
	sy := cmp.Or(p.ScaleY, 1.0)
	if sx != 1.0 || sy != 1.0 {
		tParts = append(tParts, fmt.Sprintf("scale(%s,%s)", scene.FmtNum(sx), scene.FmtNum(sy)))
	}
	if len(tParts) > 0 {
		attrs = append(attrs, svgAttr{k: "transform", v: strings.Join(tParts, " ")})
	}

	attrs = appendStrokeAttrs(attrs, strokeVal, p.StrokeWidth, p.StrokeOpacity, p.StrokeDash, p.StrokeCap, p.StrokeJoin)
	writeSelfClosingTag(w, indent, "path", attrs)
}

func appendStrokeAttrs(attrs []svgAttr, stroke string, width, opacity float64, dash []float64, capMode, joinMode string) []svgAttr {
	if stroke == "" || isNoneColor(stroke) {
		return attrs
	}
	attrs = append(attrs, svgAttr{k: "stroke", v: stroke})
	sw := width
	if sw <= 0 {
		sw = 1
	}
	attrs = append(attrs, svgAttr{k: "stroke-width", v: scene.FmtNum(sw)})
	if so := scene.EffectiveOpacity(opacity); so < 0.9999 {
		attrs = append(attrs, svgAttr{k: "stroke-opacity", v: scene.FmtNum(so)})
	}
	if len(dash) > 0 {
		parts := make([]string, len(dash))
		for i, v := range dash {
			parts[i] = scene.FmtNum(v)
		}
		attrs = append(attrs, svgAttr{k: "stroke-dasharray", v: strings.Join(parts, ",")})
	}
	if c := strings.ToLower(strings.TrimSpace(capMode)); c == "butt" || c == "round" || c == "square" {
		attrs = append(attrs, svgAttr{k: "stroke-linecap", v: c})
	}
	if j := strings.ToLower(strings.TrimSpace(joinMode)); j == "miter" || j == "round" || j == "bevel" {
		attrs = append(attrs, svgAttr{k: "stroke-linejoin", v: j})
	}
	return attrs
}

func writeAttrsSorted(w *strings.Builder, attrs []svgAttr) {
	slices.SortFunc(attrs, func(a, b svgAttr) int {
		return cmp.Compare(a.k, b.k)
	})
	for _, a := range attrs {
		w.WriteByte(' ')
		w.WriteString(a.k)
		w.WriteString(`="`)
		w.WriteString(xmlAttrEscape(a.v))
		w.WriteByte('"')
	}
}

func writeOpenTag(w *strings.Builder, indent, name string, attrs []svgAttr) {
	w.WriteString(indent)
	w.WriteByte('<')
	w.WriteString(name)
	writeAttrsSorted(w, attrs)
	w.WriteString(">\n")
}

func writeOpenTagInline(w *strings.Builder, indent, name string, attrs []svgAttr) {
	w.WriteString(indent)
	w.WriteByte('<')
	w.WriteString(name)
	writeAttrsSorted(w, attrs)
	w.WriteByte('>')
}

func writeSelfClosingTag(w *strings.Builder, indent, name string, attrs []svgAttr) {
	w.WriteString(indent)
	w.WriteByte('<')
	w.WriteString(name)
	writeAttrsSorted(w, attrs)
	w.WriteString("/>\n")
}

func writeElementTag(w *strings.Builder, indent, name string, attrs []svgAttr, escapedBody string) {
	w.WriteString(indent)
	w.WriteByte('<')
	w.WriteString(name)
	writeAttrsSorted(w, attrs)
	w.WriteByte('>')
	w.WriteString(escapedBody)
	w.WriteString("</")
	w.WriteString(name)
	w.WriteString(">\n")
}

func writeElementTagInline(w *strings.Builder, name string, attrs []svgAttr, escapedBody string) {
	w.WriteByte('<')
	w.WriteString(name)
	writeAttrsSorted(w, attrs)
	w.WriteByte('>')
	w.WriteString(escapedBody)
	w.WriteString("</")
	w.WriteString(name)
	w.WriteByte('>')
}

func isNoneColor(s string) bool {
	ls := strings.ToLower(strings.TrimSpace(s))
	return ls == "" || ls == "none" || ls == "transparent"
}

// xmlTextEscape escapes XML text strictly using standard XML entities while
// preserving valid UTF-8 characters (never emitting &nbsp;).
func xmlTextEscape(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		default:
			if isValidXMLRune(r) {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

// xmlAttrEscape escapes XML attribute values strictly using the 5 XML entities.
func xmlAttrEscape(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		case '\'':
			b.WriteString("&apos;")
		default:
			if isValidXMLRune(r) {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

func isValidXMLRune(r rune) bool {
	return r == 0x09 || r == 0x0A || r == 0x0D ||
		(r >= 0x20 && r <= 0xD7FF) ||
		(r >= 0xE000 && r <= 0xFFFD) ||
		(r >= 0x10000 && r <= 0x10FFFF)
}
