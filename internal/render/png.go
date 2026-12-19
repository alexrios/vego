package render

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"image"
	stdcolor "image/color"
	"image/png"
	"math"
	"strings"

	"github.com/alexrios/vego/internal/fonts"
	"github.com/alexrios/vego/internal/scene"
	"github.com/tdewolff/canvas"
	"github.com/tdewolff/canvas/renderers/rasterizer"
	"golang.org/x/image/draw"
)

// ptPerPx converts CSS/canvas pixels (1px = 1mm at DPMM=1.0) to typographic points
// expected by tdewolff/canvas FontFamily.Face(sizePt, ...).
const ptPerPx = 72.0 / 25.4

// pngTarget wraps an *image.RGBA and its rasterizer anchored at global pixel offset (offX, offY).
type pngTarget struct {
	img  *image.RGBA
	ras  *rasterizer.Rasterizer
	offX int
	offY int
	w    int
	h    int
}

func newPNGTarget(w, h, offX, offY int) *pngTarget {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	ras := rasterizer.FromImage(img, canvas.DPMM(1.0), canvas.DefaultColorSpace)
	return &pngTarget{
		img:  img,
		ras:  ras,
		offX: offX,
		offY: offY,
		w:    w,
		h:    h,
	}
}

func (t *pngTarget) close() {
	if t != nil && t.ras != nil {
		t.ras.Close()
		t.ras = nil
	}
}

// pngRenderer holds per-render state (including a fresh, unshared *canvas.FontFamily cache).
type pngRenderer struct {
	ctx       context.Context
	fonts     *fonts.Registry
	gradients map[string]scene.LinearGradient
	scale     float64
	fontCache map[string]*canvas.FontFamily
}

// RenderToImage rasterizes s into an *image.RGBA at opts.Scale (default 1.0).
// Enforces ctx.Err() and MaxWidth/MaxHeight/MaxPixels before allocating pixel buffers.
func RenderToImage(ctx context.Context, s *scene.Scene, opts Options) (*image.RGBA, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s == nil {
		return nil, errors.New("render PNG: scene is nil")
	}

	totalW := max(1.0, s.TotalWidth())
	totalH := max(1.0, s.TotalHeight())
	pxW, pxH, err := ValidateDimensions(totalW, totalH, opts)
	if err != nil {
		return nil, fmt.Errorf("render PNG: %w", err)
	}

	reg, err := opts.resolveFonts()
	if err != nil {
		return nil, fmt.Errorf("render PNG: resolve fonts: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	mainTarget := newPNGTarget(pxW, pxH, 0, 0)
	defer mainTarget.close()

	if bg, ok := parseCSSColor(s.Background); ok && bg.A > 0 {
		draw.Draw(mainTarget.img, mainTarget.img.Bounds(), &image.Uniform{C: toPremulRGBA(bg)}, image.Point{}, draw.Src)
	}

	grads := make(map[string]scene.LinearGradient, len(s.Gradients))
	for _, g := range s.Gradients {
		if g.ID != "" {
			grads[g.ID] = g
		}
	}

	r := &pngRenderer{
		ctx:       ctx,
		fonts:     reg,
		gradients: grads,
		scale:     opts.effectiveScale(),
		fontCache: make(map[string]*canvas.FontFamily),
	}

	if s.Root != nil {
		if err := r.drawGroup(mainTarget, s.Root, s.Padding.Left, s.Padding.Top, 1.0); err != nil {
			return nil, err
		}
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	mainTarget.close()
	return mainTarget.img, nil
}

// RenderPNG rasterizes s and encodes it as a PNG byte slice using stdlib image/png.
func RenderPNG(ctx context.Context, s *scene.Scene, opts Options) ([]byte, error) {
	img, err := RenderToImage(ctx, s, opts)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("render PNG: encode: %w", err)
	}
	return buf.Bytes(), nil
}

// worldToCanvas maps Y-down scene coordinates (wx, wy) to Y-up canvas coordinates
// relative to target t.
func (r *pngRenderer) worldToCanvas(t *pngTarget, wx, wy float64) (cx, cy float64) {
	bx := wx*r.scale - float64(t.offX)
	by := wy*r.scale - float64(t.offY)
	return bx, float64(t.h) - by
}

// worldToCanvasMatrix returns the affine transform mapping Y-down local coordinates
// anchored at world point (wx, wy) into Y-up canvas coordinates on target t.
func (r *pngRenderer) worldToCanvasMatrix(t *pngTarget, wx, wy float64) canvas.Matrix {
	cx, cy := r.worldToCanvas(t, wx, wy)
	return canvas.Identity.Translate(cx, cy).Scale(r.scale, -r.scale)
}

func (r *pngRenderer) drawGroup(t *pngTarget, g *scene.Group, parentX, parentY, parentOpacity float64) error {
	if err := r.ctx.Err(); err != nil {
		return err
	}
	if g == nil {
		return nil
	}
	groupOp := scene.EffectiveOpacity(g.Opacity) * parentOpacity
	if groupOp <= 0 {
		return nil
	}

	gx := parentX + g.X
	gy := parentY + g.Y

	// Optional group frame background fill before children.
	if g.Width > 0 && g.Height > 0 {
		if bg, ok := parseCSSColor(g.Fill); ok {
			fillCol := applyOpacity(bg, scene.EffectiveOpacity(g.FillOpacity)*groupOp)
			if fillCol.A > 0 {
				p := r.cmdsToCanvasPath(t, scene.RectPath(&scene.Rect{Width: g.Width, Height: g.Height}), gx, gy, 0)
				r.renderSolidFill(t, p, fillCol)
			}
		}
	}

	// Render children — into an offscreen panel-sized *image.RGBA when g.Clip is true.
	if g.Clip && g.Width > 0 && g.Height > 0 {
		clipRect := r.clipPixelRect(t, gx, gy, g.Width, g.Height)
		if !clipRect.Empty() {
			off := newPNGTarget(clipRect.Dx(), clipRect.Dy(), t.offX+clipRect.Min.X, t.offY+clipRect.Min.Y)
			for _, it := range g.Items {
				if err := r.drawItem(off, it, gx, gy, groupOp); err != nil {
					off.close()
					return err
				}
			}
			off.close()
			draw.Draw(t.img, clipRect, off.img, image.Point{}, draw.Over)
		}
	} else {
		for _, it := range g.Items {
			if err := r.drawItem(t, it, gx, gy, groupOp); err != nil {
				return err
			}
		}
	}

	// Optional group frame border drawn on top of children.
	if g.Width > 0 && g.Height > 0 {
		if sc, ok := parseCSSColor(g.Stroke); ok {
			strokeCol := applyOpacity(sc, scene.EffectiveOpacity(g.StrokeOpacity)*groupOp)
			if strokeCol.A > 0 {
				sw := g.StrokeWidth
				if sw <= 0 {
					sw = 1
				}
				p := r.cmdsToCanvasPath(t, scene.RectPath(&scene.Rect{Width: g.Width, Height: g.Height}), gx, gy, 0)
				r.renderStroke(t, p, strokeCol, sw, nil, "", "")
			}
		}
	}
	return nil
}

func (r *pngRenderer) clipPixelRect(t *pngTarget, gx, gy, gw, gh float64) image.Rectangle {
	x0 := clampInt(int(math.Floor(gx*r.scale))-t.offX, 0, t.w)
	y0 := clampInt(int(math.Floor(gy*r.scale))-t.offY, 0, t.h)
	x1 := clampInt(int(math.Ceil((gx+gw)*r.scale))-t.offX, 0, t.w)
	y1 := clampInt(int(math.Ceil((gy+gh)*r.scale))-t.offY, 0, t.h)
	return image.Rect(x0, y0, x1, y1)
}

func (r *pngRenderer) drawItem(t *pngTarget, item scene.Item, ox, oy, parentOpacity float64) error {
	if err := r.ctx.Err(); err != nil {
		return err
	}
	switch it := item.(type) {
	case nil:
		return nil
	case *scene.Group:
		return r.drawGroup(t, it, ox, oy, parentOpacity)
	case *scene.Rect:
		r.drawRect(t, it, ox, oy, parentOpacity)
	case *scene.Rule:
		r.drawRule(t, it, ox, oy, parentOpacity)
	case *scene.Line:
		r.drawLine(t, it, ox, oy, parentOpacity)
	case *scene.Area:
		r.drawArea(t, it, ox, oy, parentOpacity)
	case *scene.Symbol:
		r.drawSymbol(t, it, ox, oy, parentOpacity)
	case *scene.Text:
		return r.drawText(t, it, ox, oy, parentOpacity)
	case *scene.Arc:
		r.drawArc(t, it, ox, oy, parentOpacity)
	case *scene.Path:
		r.drawPath(t, it, ox, oy, parentOpacity)
	}
	return nil
}

func (r *pngRenderer) resolveGradient(fill string, inline *scene.LinearGradient) *scene.LinearGradient {
	if inline != nil {
		return inline
	}
	s := strings.TrimSpace(fill)
	if strings.HasPrefix(s, "url(#") && strings.HasSuffix(s, ")") {
		id := strings.TrimSuffix(strings.TrimPrefix(s, "url(#"), ")")
		if g, ok := r.gradients[id]; ok {
			return &g
		}
	}
	return nil
}

func (r *pngRenderer) renderFill(t *pngTarget, p *canvas.Path, fill string, inlineGrad *scene.LinearGradient, bounds scene.Bounds, opacity float64) {
	if p == nil || p.Empty() || opacity <= 0 {
		return
	}
	if grad := r.resolveGradient(fill, inlineGrad); grad != nil && len(grad.Stops) > 0 {
		r.renderLinearGradientFill(t, p, grad, bounds, opacity)
		return
	}
	if col, ok := parseCSSColor(fill); ok {
		col = applyOpacity(col, opacity)
		if col.A > 0 {
			r.renderSolidFill(t, p, col)
		}
	}
}

func (r *pngRenderer) renderSolidFill(t *pngTarget, p *canvas.Path, col stdcolor.NRGBA) {
	if p == nil || p.Empty() || col.A == 0 {
		return
	}
	style := canvas.DefaultStyle
	style.Fill = canvas.Paint{Color: toPremulRGBA(col)}
	style.Stroke = canvas.Paint{}
	t.ras.RenderPath(p, style, canvas.Identity)
}

func (r *pngRenderer) renderLinearGradientFill(t *pngTarget, p *canvas.Path, g *scene.LinearGradient, b scene.Bounds, opacity float64) {
	if len(g.Stops) == 0 || !b.Valid {
		return
	}
	sx, sy := r.worldToCanvas(t, b.X1+g.X1*b.Width(), b.Y1+g.Y1*b.Height())
	ex, ey := r.worldToCanvas(t, b.X1+g.X2*b.Width(), b.Y1+g.Y2*b.Height())

	// Guard against degenerate zero-length gradient vectors (avoid NaN in canvas.LinearGradient.At).
	if math.Hypot(ex-sx, ey-sy) < 1e-6 || len(g.Stops) == 1 {
		last := g.Stops[len(g.Stops)-1]
		if col, ok := parseCSSColor(last.Color); ok {
			col = applyOpacity(col, scene.EffectiveOpacity(last.Opacity)*opacity)
			r.renderSolidFill(t, p, col)
		}
		return
	}

	lg := canvas.NewLinearGradient(canvas.Point{X: sx, Y: sy}, canvas.Point{X: ex, Y: ey})
	added := 0
	for _, st := range g.Stops {
		col, ok := parseCSSColor(st.Color)
		if !ok {
			continue
		}
		col = applyOpacity(col, scene.EffectiveOpacity(st.Opacity)*opacity)
		lg.Add(clamp01(st.Offset), toPremulRGBA(col))
		added++
	}
	if added == 0 {
		return
	}

	style := canvas.DefaultStyle
	style.Fill = canvas.Paint{Gradient: lg}
	style.Stroke = canvas.Paint{}
	t.ras.RenderPath(p, style, canvas.Identity)
}

func (r *pngRenderer) renderStroke(t *pngTarget, p *canvas.Path, col stdcolor.NRGBA, width float64, dash []float64, capMode, joinMode string) {
	if p == nil || p.Empty() || col.A == 0 {
		return
	}
	if width <= 0 {
		width = 1
	}
	strokePath := p
	if len(dash) > 0 {
		scaled := make([]float64, len(dash))
		for i, v := range dash {
			scaled[i] = v * r.scale
		}
		strokePath = strokePath.Dash(0, scaled...)
	}
	style := canvas.DefaultStyle
	style.Fill = canvas.Paint{}
	style.Stroke = canvas.Paint{Color: toPremulRGBA(col)}
	style.StrokeWidth = width * r.scale
	style.StrokeCapper = toCanvasCapper(capMode)
	style.StrokeJoiner = toCanvasJoiner(joinMode)
	t.ras.RenderPath(strokePath, style, canvas.Identity)
}

func (r *pngRenderer) drawRect(t *pngTarget, rect *scene.Rect, ox, oy, parentOpacity float64) {
	op := scene.EffectiveOpacity(rect.Opacity) * parentOpacity
	if op <= 0 {
		return
	}
	cmds := scene.RectPath(rect)
	if len(cmds) == 0 {
		return
	}
	p := r.cmdsToCanvasPath(t, cmds, ox, oy, 0)
	wb := rect.ItemBounds().Translate(ox, oy)
	r.renderFill(t, p, rect.Fill, rect.FillGradient, wb, scene.EffectiveOpacity(rect.FillOpacity)*op)
	if sc, ok := parseCSSColor(rect.Stroke); ok {
		sc = applyOpacity(sc, scene.EffectiveOpacity(rect.StrokeOpacity)*op)
		r.renderStroke(t, p, sc, rect.StrokeWidth, rect.StrokeDash, "", "")
	}
}

func (r *pngRenderer) drawRule(t *pngTarget, rule *scene.Rule, ox, oy, parentOpacity float64) {
	op := scene.EffectiveOpacity(rule.Opacity) * parentOpacity
	if op <= 0 {
		return
	}
	sc, ok := parseCSSColor(rule.Stroke)
	if !ok {
		return
	}
	sc = applyOpacity(sc, scene.EffectiveOpacity(rule.StrokeOpacity)*op)
	if sc.A == 0 {
		return
	}
	p := &canvas.Path{}
	x1, y1 := r.worldToCanvas(t, ox+rule.X, oy+rule.Y)
	x2, y2 := r.worldToCanvas(t, ox+rule.X2, oy+rule.Y2)
	p.MoveTo(x1, y1)
	p.LineTo(x2, y2)
	r.renderStroke(t, p, sc, rule.StrokeWidth, rule.StrokeDash, rule.StrokeCap, "")
}

func (r *pngRenderer) drawLine(t *pngTarget, l *scene.Line, ox, oy, parentOpacity float64) {
	op := scene.EffectiveOpacity(l.Opacity) * parentOpacity
	if op <= 0 {
		return
	}
	sc, ok := parseCSSColor(l.Stroke)
	if !ok {
		return
	}
	sc = applyOpacity(sc, scene.EffectiveOpacity(l.StrokeOpacity)*op)
	if sc.A == 0 {
		return
	}
	cmds := scene.LinePath(l.Points, l.Interpolate, l.Tension)
	if len(cmds) == 0 {
		return
	}
	p := r.cmdsToCanvasPath(t, cmds, ox, oy, 0)
	r.renderStroke(t, p, sc, l.StrokeWidth, l.StrokeDash, l.StrokeCap, l.StrokeJoin)
}

func (r *pngRenderer) drawArea(t *pngTarget, a *scene.Area, ox, oy, parentOpacity float64) {
	op := scene.EffectiveOpacity(a.Opacity) * parentOpacity
	if op <= 0 {
		return
	}
	cmds := scene.AreaPath(a.Points, a.Orient, a.Interpolate, a.Tension)
	if len(cmds) == 0 {
		return
	}
	p := r.cmdsToCanvasPath(t, cmds, ox, oy, 0)
	wb := a.ItemBounds().Translate(ox, oy)
	r.renderFill(t, p, a.Fill, a.FillGradient, wb, scene.EffectiveOpacity(a.FillOpacity)*op)
	if sc, ok := parseCSSColor(a.Stroke); ok {
		sc = applyOpacity(sc, scene.EffectiveOpacity(a.StrokeOpacity)*op)
		r.renderStroke(t, p, sc, a.StrokeWidth, a.StrokeDash, "", "")
	}
}

func (r *pngRenderer) drawSymbol(t *pngTarget, s *scene.Symbol, ox, oy, parentOpacity float64) {
	op := scene.EffectiveOpacity(s.Opacity) * parentOpacity
	if op <= 0 {
		return
	}
	size := s.EffectiveSize()
	cmds, custom := scene.SymbolPath(s.Shape, size)
	var p *canvas.Path
	if custom != "" {
		parsed, err := canvas.ParseSVGPath(custom)
		if err != nil || parsed.Empty() {
			return
		}
		symScale := math.Sqrt(size) / 2.0
		m := r.worldToCanvasMatrix(t, ox+s.X, oy+s.Y)
		if s.Angle != 0 {
			m = m.Rotate(s.Angle)
		}
		m = m.Scale(symScale, symScale)
		p = parsed.Transform(m)
	} else {
		p = r.cmdsToCanvasPath(t, cmds, ox+s.X, oy+s.Y, s.Angle)
	}
	if p == nil || p.Empty() {
		return
	}

	wb := s.ItemBounds().Translate(ox, oy)
	r.renderFill(t, p, s.Fill, nil, wb, scene.EffectiveOpacity(s.FillOpacity)*op)
	if sc, ok := parseCSSColor(s.Stroke); ok {
		sc = applyOpacity(sc, scene.EffectiveOpacity(s.StrokeOpacity)*op)
		r.renderStroke(t, p, sc, s.StrokeWidth, s.StrokeDash, "", "")
	}
}

func (r *pngRenderer) drawArc(t *pngTarget, a *scene.Arc, ox, oy, parentOpacity float64) {
	op := scene.EffectiveOpacity(a.Opacity) * parentOpacity
	if op <= 0 {
		return
	}
	cmds := scene.ArcPath(a)
	if len(cmds) == 0 {
		return
	}
	p := r.cmdsToCanvasPath(t, cmds, ox, oy, 0)
	wb := a.ItemBounds().Translate(ox, oy)
	r.renderFill(t, p, a.Fill, a.FillGradient, wb, scene.EffectiveOpacity(a.FillOpacity)*op)
	if sc, ok := parseCSSColor(a.Stroke); ok {
		sc = applyOpacity(sc, scene.EffectiveOpacity(a.StrokeOpacity)*op)
		r.renderStroke(t, p, sc, a.StrokeWidth, nil, "", "")
	}
}

func (r *pngRenderer) drawPath(t *pngTarget, pm *scene.Path, ox, oy, parentOpacity float64) {
	op := scene.EffectiveOpacity(pm.Opacity) * parentOpacity
	if op <= 0 || strings.TrimSpace(pm.D) == "" {
		return
	}
	parsed, err := canvas.ParseSVGPath(pm.D)
	if err != nil || parsed.Empty() {
		return
	}
	sx := cmp.Or(pm.ScaleX, 1.0)
	sy := cmp.Or(pm.ScaleY, 1.0)
	m := r.worldToCanvasMatrix(t, ox+pm.X, oy+pm.Y)
	if pm.Angle != 0 {
		m = m.Rotate(pm.Angle)
	}
	if sx != 1.0 || sy != 1.0 {
		m = m.Scale(sx, sy)
	}
	p := parsed.Transform(m)
	wb := pm.ItemBounds().Translate(ox, oy)
	r.renderFill(t, p, pm.Fill, pm.FillGradient, wb, scene.EffectiveOpacity(pm.FillOpacity)*op)
	if sc, ok := parseCSSColor(pm.Stroke); ok {
		sc = applyOpacity(sc, scene.EffectiveOpacity(pm.StrokeOpacity)*op)
		r.renderStroke(t, p, sc, pm.StrokeWidth, pm.StrokeDash, pm.StrokeCap, pm.StrokeJoin)
	}
}

func (r *pngRenderer) drawText(t *pngTarget, txt *scene.Text, ox, oy, parentOpacity float64) error {
	op := scene.EffectiveOpacity(txt.Opacity) * parentOpacity
	if op <= 0 {
		return nil
	}
	lines := txt.EffectiveLines()
	if len(lines) == 0 {
		return nil
	}

	fillCol, hasFill := parseCSSColor(txt.Fill)
	if hasFill {
		fillCol = applyOpacity(fillCol, scene.EffectiveOpacity(txt.FillOpacity)*op)
		if fillCol.A == 0 {
			hasFill = false
		}
	}
	strokeCol, hasStroke := parseCSSColor(txt.Stroke)
	if hasStroke {
		strokeCol = applyOpacity(strokeCol, scene.EffectiveOpacity(txt.StrokeOpacity)*op)
		if strokeCol.A == 0 {
			hasStroke = false
		}
	}
	if !hasFill && !hasStroke {
		return nil
	}

	fontFamily := cmp.Or(strings.TrimSpace(txt.Font), "sans-serif")
	fontSize := txt.EffectiveFontSize()
	lineHeight := txt.EffectiveLineHeight()
	weight := txt.FontWeight
	if weight <= 0 {
		weight = 400
	}
	italic := strings.EqualFold(strings.TrimSpace(txt.FontStyle), "italic") ||
		strings.EqualFold(strings.TrimSpace(txt.FontStyle), "oblique")

	face := r.fonts.Resolve(fontFamily, weight, italic)
	cfFam, err := r.canvasFontFamily(face)
	if err != nil {
		return err
	}

	scaledSize := fontSize * r.scale
	sizePt := scaledSize * ptPerPx
	cfFace := cfFam.Face(sizePt, toPremulRGBA(fillCol))

	ax, ay := txt.AnchorPoint()
	worldAX := ox + ax
	worldAY := oy + ay
	baseOff := fonts.BaselineOffset(txt.Baseline, fontSize, lineHeight)
	align := strings.ToLower(strings.TrimSpace(txt.Align))

	for i, rawLine := range lines {
		if err := r.ctx.Err(); err != nil {
			return err
		}
		line := rawLine
		if txt.Limit > 0 {
			line = r.fonts.Truncate(fontFamily, weight, italic, fontSize, line, txt.Limit, txt.Ellipsis)
		}
		if line == "" {
			continue
		}
		if strings.ContainsRune(line, '\u00a0') && !face.HasRune('\u00a0') {
			line = strings.ReplaceAll(line, "\u00a0", " ")
		}

		path, advPx := cfFace.ToPath(line)
		if path == nil || path.Empty() {
			continue
		}

		var alignOffPx float64
		switch align {
		case "center":
			alignOffPx = -advPx / 2.0
		case "right":
			alignOffPx = -advPx
		}

		localY := txt.DY + baseOff + float64(i)*lineHeight
		var m canvas.Matrix
		if txt.Angle != 0 {
			acx, acy := r.worldToCanvas(t, worldAX, worldAY)
			m = canvas.Identity.
				Translate(acx, acy).
				Rotate(-txt.Angle).
				Translate(txt.DX*r.scale+alignOffPx, -localY*r.scale)
		} else {
			lx, ly := r.worldToCanvas(t, worldAX+txt.DX, worldAY+localY)
			m = canvas.Identity.Translate(lx+alignOffPx, ly)
		}

		if hasFill {
			style := canvas.DefaultStyle
			style.Fill = canvas.Paint{Color: toPremulRGBA(fillCol)}
			style.Stroke = canvas.Paint{}
			t.ras.RenderPath(path, style, m)
		}
		if hasStroke {
			sw := txt.StrokeWidth
			if sw <= 0 {
				sw = 1
			}
			style := canvas.DefaultStyle
			style.Fill = canvas.Paint{}
			style.Stroke = canvas.Paint{Color: toPremulRGBA(strokeCol)}
			style.StrokeWidth = sw * r.scale
			style.StrokeCapper = canvas.RoundCap
			style.StrokeJoiner = canvas.RoundJoin
			t.ras.RenderPath(path, style, m)
		}
	}
	return nil
}

func (r *pngRenderer) cmdsToCanvasPath(t *pngTarget, cmds []scene.PathCmd, ox, oy, angleDeg float64) *canvas.Path {
	if len(cmds) == 0 {
		return nil
	}
	p := &canvas.Path{}
	for _, c := range cmds {
		switch c.Op {
		case scene.CmdMoveTo:
			p.MoveTo(c.X, c.Y)
		case scene.CmdLineTo:
			p.LineTo(c.X, c.Y)
		case scene.CmdCubeTo:
			p.CubeTo(c.X1, c.Y1, c.X2, c.Y2, c.X, c.Y)
		case scene.CmdQuadTo:
			p.QuadTo(c.X1, c.Y1, c.X, c.Y)
		case scene.CmdArcTo:
			p.ArcTo(c.RX, c.RY, c.XRot, c.LargeArc, c.Sweep, c.X, c.Y)
		case scene.CmdClose:
			p.Close()
		}
	}
	if p.Empty() {
		return p
	}
	m := r.worldToCanvasMatrix(t, ox, oy)
	if angleDeg != 0 {
		m = m.Rotate(angleDeg)
	}
	return p.Transform(m)
}

func (r *pngRenderer) canvasFontFamily(face *fonts.Face) (*canvas.FontFamily, error) {
	if fam, ok := r.fontCache[face.Key]; ok {
		return fam, nil
	}
	fam, err := face.NewCanvasFamily()
	if err != nil {
		return nil, err
	}
	r.fontCache[face.Key] = fam
	return fam, nil
}

func toCanvasCapper(mode string) canvas.Capper {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "round":
		return canvas.RoundCap
	case "square":
		return canvas.SquareCap
	default:
		return canvas.ButtCap
	}
}

func toCanvasJoiner(mode string) canvas.Joiner {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "round":
		return canvas.RoundJoin
	case "bevel":
		return canvas.BevelJoin
	default:
		return canvas.MiterJoin
	}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
