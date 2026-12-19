package layout

import (
	"cmp"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/alexrios/vego/internal/data"
	"github.com/alexrios/vego/internal/expr"
	"github.com/alexrios/vego/internal/fonts"
	"github.com/alexrios/vego/internal/format"
	"github.com/alexrios/vego/internal/scene"
	"github.com/alexrios/vego/internal/spec"
)

// titleLayout holds a rendered title+subtitle group and its measured dimensions.
type titleLayout struct {
	group  *scene.Group
	width  float64
	height float64
	offset float64
	orient string
	anchor string
}

// buildTitleGroup constructs the chart title + subtitle scene group and measures its exact box.
func buildTitleGroup(
	t *spec.Title,
	cfg *spec.Config,
	freg *fonts.Registry,
	anchorWidth float64,
) *titleLayout {
	if t == nil || t.Null || (len(t.Text) == 0 && len(t.Subtitle) == 0) {
		return nil
	}
	tc := cfg.ResolveTitle(t)

	titleSize := 13.0
	if tc.FontSize != nil {
		titleSize = *tc.FontSize
	}
	titleWeight := 700
	if tc.FontWeight.Set {
		titleWeight = tc.FontWeight.Value
	}
	subSize := 12.0
	if tc.SubtitleFontSize != nil {
		subSize = *tc.SubtitleFontSize
	}
	subWeight := 400
	if tc.SubtitleFontWeight.Set {
		subWeight = tc.SubtitleFontWeight.Value
	}
	subPad := 3.0
	if tc.SubtitlePadding != nil {
		subPad = *tc.SubtitlePadding
	}
	offset := 10.0
	if tc.Offset != nil {
		offset = *tc.Offset
	}
	anchor := cmp.Or(tc.Anchor, "middle")
	orient := cmp.Or(tc.Orient, "top")
	titleItalic := strings.EqualFold(tc.FontStyle, "italic")
	subItalic := strings.EqualFold(tc.SubtitleFontStyle, "italic")

	var maxW float64
	for _, line := range t.Text {
		w := freg.MeasureWidth(tc.Font, titleWeight, titleItalic, titleSize, line)
		maxW = max(maxW, w)
	}
	for _, line := range t.Subtitle {
		w := freg.MeasureWidth(tc.SubtitleFont, subWeight, subItalic, subSize, line)
		maxW = max(maxW, w)
	}

	align := "left"
	xPos := 0.0
	switch anchor {
	case "middle":
		align = "center"
		xPos = max(anchorWidth, maxW) / 2.0
	case "end":
		align = "right"
		xPos = max(anchorWidth, maxW)
	default:
		align = "left"
		xPos = 0
	}
	if tc.Align != "" {
		align = tc.Align
	}

	var dx, dy float64
	if tc.DX != nil {
		dx = *tc.DX
	}
	if tc.DY != nil {
		dy = *tc.DY
	}

	g := &scene.Group{Role: "title", Class: "role-title"}
	curY := 0.0

	if len(t.Text) > 0 {
		lh := titleSize * 1.25
		g.Items = append(g.Items, &scene.Text{
			X:          xPos,
			Y:          curY,
			DX:         dx,
			DY:         dy,
			Lines:      []string(t.Text),
			LineHeight: lh,
			Align:      align,
			Baseline:   "top",
			Font:       tc.Font,
			FontSize:   titleSize,
			FontWeight: titleWeight,
			FontStyle:  tc.FontStyle,
			Fill:       cmp.Or(tc.Color, "#000000"),
			Class:      "role-title-text",
		})
		curY += titleSize + lh*float64(len(t.Text)-1)
	}

	if len(t.Subtitle) > 0 {
		if len(t.Text) > 0 {
			curY += subPad
		}
		lh := subSize * 1.25
		g.Items = append(g.Items, &scene.Text{
			X:          xPos,
			Y:          curY,
			DX:         dx,
			DY:         dy,
			Lines:      []string(t.Subtitle),
			LineHeight: lh,
			Align:      align,
			Baseline:   "top",
			Font:       tc.SubtitleFont,
			FontSize:   subSize,
			FontWeight: subWeight,
			FontStyle:  tc.SubtitleFontStyle,
			Fill:       cmp.Or(tc.SubtitleColor, "#444444"),
			Class:      "role-title-subtitle",
		})
		curY += subSize + lh*float64(len(t.Subtitle)-1)
	}

	return &titleLayout{
		group:  g,
		width:  maxW,
		height: curY,
		offset: offset,
		orient: orient,
		anchor: anchor,
	}
}

// axisLayout holds the rendered axis group, background gridlines, and measured outer extents.
type axisLayout struct {
	orient        string
	group         *scene.Group
	gridItems     []scene.Item
	extent        float64 // thickness perpendicular to plot edge
	overhangStart float64 // extra space needed before start (left for X, top for Y)
	overhangEnd   float64 // extra space needed past end (right for X, bottom for Y)
}

type axisTick struct {
	pos   float64
	raw   any
	label string
}

// buildAxis builds a Cartesian axis (bottom/top/left/right) with gridlines, domain, ticks,
// formatted labels, overlap filtering, flush alignment, and axis title.
func buildAxis(
	channel string,
	rs *resolvedScale,
	plotW, plotH float64,
	cfg *spec.Config,
	freg *fonts.Registry,
	numLoc format.FormatLocale,
	timeLoc format.TimeFormatLocale,
	env expr.Env,
) *axisLayout {
	if rs == nil || rs.primaryCh == nil || rs.primaryCh.AxisNull {
		return nil
	}

	defaultOrient := "bottom"
	if channel == "y" {
		defaultOrient = "left"
	}
	scaleKind := axisScaleKind(rs)
	encAxis := rs.primaryCh.Axis
	orient := defaultOrient
	if encAxis != nil && encAxis.Orient != "" {
		orient = encAxis.Orient
	}
	ax := cfg.ResolveAxis(channel, orient, scaleKind, encAxis)
	if ax.Orient != "" {
		orient = ax.Orient
	}

	isHorizontal := orient == "bottom" || orient == "top"
	axisSpan := plotW
	if !isHorizontal {
		axisSpan = plotH
	}

	ticks := computeAxisTicks(rs, ax, axisSpan, numLoc, timeLoc, env)

	// Measure label typography.
	labelFont := cmp.Or(ax.LabelFont, cfg.Font, spec.DefaultFont)
	labelSize := 10.0
	if ax.LabelFontSize != nil {
		labelSize = *ax.LabelFontSize
	}
	labelWeight := 400
	if ax.LabelFontWeight.Set {
		labelWeight = ax.LabelFontWeight.Value
	}
	labelItalic := strings.EqualFold(ax.LabelFontStyle, "italic")
	labelColor := cmp.Or(ax.LabelColor, "#000000")
	labelLimit := 180.0
	if ax.LabelLimit != nil {
		labelLimit = *ax.LabelLimit
	}
	labelPad := 4.0
	if ax.LabelPadding != nil {
		labelPad = *ax.LabelPadding
	}
	labelAngle := 0.0
	if ax.LabelAngle != nil {
		labelAngle = *ax.LabelAngle
	}

	// Truncate labels exceeding labelLimit.
	if labelLimit > 0 {
		for i := range ticks {
			ticks[i].label = freg.Truncate(labelFont, labelWeight, labelItalic, labelSize, ticks[i].label, labelLimit, "…")
		}
	}

	// Apply labelOverlap filtering.
	overlapMode := ""
	if ax.LabelOverlap.Set {
		overlapMode = ax.LabelOverlap.Mode
	} else if isHorizontal && (rs.kind == "continuous" || rs.kind == "time") {
		overlapMode = "greedy"
	}
	labelSep := 4.0
	if ax.LabelSeparation != nil {
		labelSep = *ax.LabelSeparation
	}
	visibleTicks := filterOverlappingTicks(ticks, isHorizontal, overlapMode, labelAngle, labelSep, labelFont, labelWeight, labelItalic, labelSize, freg)

	showDomain := ax.Domain == nil || *ax.Domain
	showTicks := ax.Ticks == nil || *ax.Ticks
	showLabels := ax.Labels == nil || *ax.Labels
	showGrid := ax.Grid != nil && *ax.Grid

	tickSize := 5.0
	if ax.TickSize != nil {
		tickSize = *ax.TickSize
	}
	if !showTicks {
		tickSize = 0
	}
	tickWidth := 1.0
	if ax.TickWidth != nil {
		tickWidth = *ax.TickWidth
	}
	domainWidth := 1.0
	if ax.DomainWidth != nil {
		domainWidth = *ax.DomainWidth
	}
	gridWidth := 1.0
	if ax.GridWidth != nil {
		gridWidth = *ax.GridWidth
	}

	var gridItems []scene.Item
	if showGrid {
		gridColor := cmp.Or(ax.GridColor, "#dddddd")
		gridOp := 0.0
		if ax.GridOpacity != nil {
			gridOp = *ax.GridOpacity
		}
		for _, tk := range ticks {
			if isHorizontal {
				gridItems = append(gridItems, &scene.Rule{
					X:           tk.pos,
					Y:           0,
					X2:          tk.pos,
					Y2:          plotH,
					Stroke:      gridColor,
					StrokeWidth: gridWidth,
					StrokeDash:  ax.GridDash,
					Opacity:     gridOp,
					Class:       "role-axis-grid",
				})
			} else {
				gridItems = append(gridItems, &scene.Rule{
					X:           0,
					Y:           tk.pos,
					X2:          plotW,
					Y2:          tk.pos,
					Stroke:      gridColor,
					StrokeWidth: gridWidth,
					StrokeDash:  ax.GridDash,
					Opacity:     gridOp,
					Class:       "role-axis-grid",
				})
			}
		}
	}

	g := &scene.Group{Role: "axis", Class: "role-axis"}
	switch orient {
	case "bottom":
		g.X, g.Y = 0, plotH
	case "top":
		g.X, g.Y = 0, 0
	case "left":
		g.X, g.Y = 0, 0
	case "right":
		g.X, g.Y = plotW, 0
	}

	// Domain line.
	if showDomain {
		domColor := cmp.Or(ax.DomainColor, "#888888")
		if isHorizontal {
			g.Items = append(g.Items, &scene.Rule{
				X:           0,
				Y:           0,
				X2:          plotW,
				Y2:          0,
				Stroke:      domColor,
				StrokeWidth: domainWidth,
				StrokeDash:  ax.DomainDash,
				Class:       "role-axis-domain",
			})
		} else {
			g.Items = append(g.Items, &scene.Rule{
				X:           0,
				Y:           0,
				X2:          0,
				Y2:          plotH,
				Stroke:      domColor,
				StrokeWidth: domainWidth,
				StrokeDash:  ax.DomainDash,
				Class:       "role-axis-domain",
			})
		}
	}

	// Tick marks.
	sign := 1.0
	if orient == "top" || orient == "left" {
		sign = -1.0
	}
	if showTicks && tickSize > 0 {
		tickColor := cmp.Or(ax.TickColor, "#888888")
		for _, tk := range visibleTicks {
			if isHorizontal {
				g.Items = append(g.Items, &scene.Rule{
					X:           tk.pos,
					Y:           0,
					X2:          tk.pos,
					Y2:          sign * tickSize,
					Stroke:      tickColor,
					StrokeWidth: tickWidth,
					Class:       "role-axis-tick",
				})
			} else {
				g.Items = append(g.Items, &scene.Rule{
					X:           0,
					Y:           tk.pos,
					X2:          sign * tickSize,
					Y2:          tk.pos,
					Stroke:      tickColor,
					StrokeWidth: tickWidth,
					Class:       "role-axis-tick",
				})
			}
		}
	}

	// Tick labels.
	maxLabelExtent := 0.0
	overhangStart := 0.0
	overhangEnd := 0.0
	if showLabels {
		rad := math.Abs(labelAngle) * math.Pi / 180.0
		cosA := math.Abs(math.Cos(rad))
		sinA := math.Abs(math.Sin(rad))

		labelFlush := false
		if ax.LabelFlush.Set {
			labelFlush = !ax.LabelFlush.IsBool || ax.LabelFlush.Bool
		} else if isHorizontal && (rs.kind == "continuous" || rs.kind == "time") {
			labelFlush = true
		}

		for i, tk := range visibleTicks {
			if tk.label == "" {
				continue
			}
			w := freg.MeasureWidth(labelFont, labelWeight, labelItalic, labelSize, tk.label)
			h := labelSize

			var lx, ly float64
			var align, baseline string

			if isHorizontal {
				lx = tk.pos
				ly = sign * (tickSize + labelPad)
				align = "center"
				if orient == "bottom" {
					baseline = "top"
				} else {
					baseline = "bottom"
				}
				if labelAngle != 0 {
					if labelAngle < 0 {
						align = "right"
						baseline = "middle"
					} else {
						align = "left"
						baseline = "middle"
					}
				} else if labelFlush && len(visibleTicks) > 1 {
					if i == 0 && tk.pos < w/2 {
						align = "left"
					} else if i == len(visibleTicks)-1 && tk.pos+w/2 > plotW {
						align = "right"
					}
				}
				if ax.LabelAlign != "" {
					align = ax.LabelAlign
				}
				if ax.LabelBaseline != "" {
					baseline = ax.LabelBaseline
				}
				rotH := h*cosA + w*sinA
				maxLabelExtent = max(maxLabelExtent, rotH)

				// Track horizontal overhang past [0, plotW].
				var leftEdge, rightEdge float64
				rotW := w*cosA + h*sinA
				switch align {
				case "left":
					leftEdge = lx
					rightEdge = lx + rotW
				case "right":
					leftEdge = lx - rotW
					rightEdge = lx
				default:
					leftEdge = lx - rotW/2
					rightEdge = lx + rotW/2
				}
				if leftEdge < 0 {
					overhangStart = max(overhangStart, -leftEdge)
				}
				if rightEdge > plotW {
					overhangEnd = max(overhangEnd, rightEdge-plotW)
				}
			} else {
				lx = sign * (tickSize + labelPad)
				ly = tk.pos
				baseline = "middle"
				if orient == "left" {
					align = "right"
				} else {
					align = "left"
				}
				if ax.LabelAlign != "" {
					align = ax.LabelAlign
				}
				if ax.LabelBaseline != "" {
					baseline = ax.LabelBaseline
				}
				rotW := w*cosA + h*sinA
				maxLabelExtent = max(maxLabelExtent, rotW)
				if ly-h/2 < 0 {
					overhangStart = max(overhangStart, -(ly - h/2))
				}
				if ly+h/2 > plotH {
					overhangEnd = max(overhangEnd, (ly+h/2)-plotH)
				}
			}

			g.Items = append(g.Items, &scene.Text{
				X:          lx,
				Y:          ly,
				Text:       tk.label,
				Align:      align,
				Baseline:   baseline,
				Angle:      labelAngle,
				Font:       labelFont,
				FontSize:   labelSize,
				FontWeight: labelWeight,
				FontStyle:  ax.LabelFontStyle,
				Fill:       labelColor,
				Class:      "role-axis-label",
			})
		}
	}

	extent := tickSize
	if showLabels && maxLabelExtent > 0 {
		extent += labelPad + maxLabelExtent
	}

	// Axis title.
	titleText := resolveAxisTitle(rs, ax)
	if titleText != "" {
		titleFont := cmp.Or(ax.TitleFont, cfg.Font, spec.DefaultFont)
		titleSize := 11.0
		if ax.TitleFontSize != nil {
			titleSize = *ax.TitleFontSize
		}
		titleWeight := 700
		if ax.TitleFontWeight.Set {
			titleWeight = ax.TitleFontWeight.Value
		}
		titleColor := cmp.Or(ax.TitleColor, "#000000")
		titlePad := 6.0
		if ax.TitlePadding != nil {
			titlePad = *ax.TitlePadding
		}

		dist := extent + titlePad
		if isHorizontal {
			tx := plotW / 2.0
			align := "center"
			switch ax.TitleAnchor {
			case "start":
				tx = 0
				align = "left"
			case "end":
				tx = plotW
				align = "right"
			}
			baseline := "top"
			if orient == "top" {
				baseline = "bottom"
			}
			g.Items = append(g.Items, &scene.Text{
				X:          tx,
				Y:          sign * dist,
				Text:       titleText,
				Align:      align,
				Baseline:   baseline,
				Font:       titleFont,
				FontSize:   titleSize,
				FontWeight: titleWeight,
				FontStyle:  ax.TitleFontStyle,
				Fill:       titleColor,
				Class:      "role-axis-title",
			})
			extent = dist + titleSize + 2
		} else {
			ty := plotH / 2.0
			angle := -90.0
			baseline := "bottom"
			if orient == "right" {
				angle = 90.0
				baseline = "bottom"
			}
			g.Items = append(g.Items, &scene.Text{
				X:          sign * dist,
				Y:          ty,
				Text:       titleText,
				Align:      "center",
				Baseline:   baseline,
				Angle:      angle,
				Font:       titleFont,
				FontSize:   titleSize,
				FontWeight: titleWeight,
				FontStyle:  ax.TitleFontStyle,
				Fill:       titleColor,
				Class:      "role-axis-title",
			})
			extent = dist + titleSize + 4
		}
	}

	if ax.MinExtent != nil && extent < *ax.MinExtent {
		extent = *ax.MinExtent
	}
	if ax.MaxExtent != nil && extent > *ax.MaxExtent {
		extent = *ax.MaxExtent
	}

	return &axisLayout{
		orient:        orient,
		group:         g,
		gridItems:     gridItems,
		extent:        extent,
		overhangStart: overhangStart,
		overhangEnd:   overhangEnd,
	}
}

func axisScaleKind(rs *resolvedScale) string {
	switch rs.kind {
	case "band":
		return "band"
	case "point":
		return "point"
	case "time":
		return "temporal"
	default:
		return "quantitative"
	}
}

func resolveAxisTitle(rs *resolvedScale, ax spec.AxisConfig) string {
	if ax.Title.Set {
		if ax.Title.Null {
			return ""
		}
		return ax.Title.Value
	}
	if rs.primaryCh != nil && rs.primaryCh.Title.Set {
		if rs.primaryCh.Title.Null {
			return ""
		}
		return rs.primaryCh.Title.Value
	}
	if rs.primaryCh == nil {
		return ""
	}
	if rs.primaryCh.Aggregate == "count" && rs.primaryCh.Field == "" {
		return "Count of Records"
	}
	if rs.primaryCh.Field != "" {
		return rs.primaryCh.Field
	}
	return ""
}

func computeAxisTicks(
	rs *resolvedScale,
	ax spec.AxisConfig,
	span float64,
	numLoc format.FormatLocale,
	timeLoc format.TimeFormatLocale,
	env expr.Env,
) []axisTick {
	fmtSpec := ax.Format
	if fmtSpec == "" && rs.primaryCh != nil {
		fmtSpec = rs.primaryCh.Format
	}
	if fmtSpec == "" && rs.isNormalized {
		fmtSpec = ".0%"
	}

	// Explicit axis.values override.
	if ax.Values.Set && !ax.Values.IsNull() {
		if raw, err := ax.Values.Decode(); err == nil {
			if arr, ok := raw.([]any); ok && len(arr) > 0 {
				var out []axisTick
				for _, v := range arr {
					if pos, ok := rs.mapPos(v); ok {
						lbl := formatDatumValue(v, fmtSpec, rs.dataType, rs.timeUnit, numLoc, timeLoc)
						out = append(out, axisTick{pos: pos, raw: v, label: lbl})
					}
				}
				return applyLabelExpr(out, ax.LabelExpr, env)
			}
		}
	}

	var out []axisTick
	switch rs.kind {
	case "band", "point":
		for i, k := range rs.domainKeys {
			pos, ok := rs.band.Center(k)
			if !ok {
				continue
			}
			var rawVal any = k
			if i < len(rs.domainRaw) {
				rawVal = rs.domainRaw[i]
			}
			var lbl string
			if t, isTime := rs.domainTimeByKey[k]; isTime {
				lbl = formatDatumValue(t, fmtSpec, "temporal", rs.timeUnit, numLoc, timeLoc)
			} else {
				lbl = formatDatumValue(rawVal, fmtSpec, rs.dataType, rs.timeUnit, numLoc, timeLoc)
			}
			out = append(out, axisTick{pos: pos, raw: rawVal, label: lbl})
		}

	case "time":
		var times []time.Time
		if ax.TickCount != nil && ax.TickCount.Interval != "" {
			times = rs.timeScale.TicksInterval(ax.TickCount.Interval, ax.TickCount.Step)
		} else {
			count := max(2, min(8, int(span/70)))
			if ax.TickCount != nil && ax.TickCount.Count > 0 {
				count = int(ax.TickCount.Count)
			}
			times = rs.timeScale.Ticks(count)
		}
		tfmt := rs.timeScale.TickFormat(cmp.Or(fmtSpec, defaultTimeUnitFormat(rs.timeUnit)), timeLoc)
		for _, t := range times {
			pos := rs.timeScale.Scale(t)
			out = append(out, axisTick{pos: pos, raw: t, label: tfmt(t)})
		}

	case "continuous":
		count := max(2, min(8, int(span/45)))
		if ax.TickCount != nil && ax.TickCount.Interval == "" && ax.TickCount.Count > 0 {
			count = int(ax.TickCount.Count)
		}
		var vals []float64
		if rs.isBinned && rs.binSpec.Step > 0 {
			step := rs.binSpec.Step
			nBins := rs.binSpec.Count()
			stride := max(1, nBins/max(1, count))
			for i := 0; i <= nBins; i += stride {
				v := rs.binSpec.Start + float64(i)*step
				if v <= rs.binSpec.Stop+step*1e-9 {
					vals = append(vals, v)
				}
			}
		} else {
			vals = rs.continuous.Ticks(count)
			if ax.TickMinStep != nil && *ax.TickMinStep > 0 && len(vals) > 1 {
				minStep := *ax.TickMinStep
				filtered := vals[:0]
				for _, v := range vals {
					if len(filtered) == 0 || math.Abs(v-filtered[len(filtered)-1]) >= minStep-1e-9 {
						filtered = append(filtered, v)
					}
				}
				vals = filtered
			}
		}
		nfmt := rs.continuous.TickFormat(count, fmtSpec, numLoc)
		for _, v := range vals {
			pos := rs.continuous.Scale(v)
			out = append(out, axisTick{pos: pos, raw: v, label: nfmt(v)})
		}
	}

	return applyLabelExpr(out, ax.LabelExpr, env)
}

func applyLabelExpr(ticks []axisTick, labelExpr string, env expr.Env) []axisTick {
	if labelExpr == "" || len(ticks) == 0 {
		return ticks
	}
	prog, err := expr.Parse(labelExpr)
	if err != nil {
		return ticks
	}
	for i := range ticks {
		e := env
		e.Datum = map[string]any{
			"value": ticks[i].raw,
			"label": ticks[i].label,
		}
		if res, err := prog.Eval(e); err == nil && res != nil {
			ticks[i].label = data.ToString(res)
		}
	}
	return ticks
}

func filterOverlappingTicks(
	ticks []axisTick,
	isHorizontal bool,
	mode string,
	angle, sep float64,
	font string,
	weight int,
	italic bool,
	size float64,
	freg *fonts.Registry,
) []axisTick {
	if mode == "" || len(ticks) <= 1 {
		return ticks
	}
	rad := math.Abs(angle) * math.Pi / 180.0
	cosA := math.Abs(math.Cos(rad))
	sinA := math.Abs(math.Sin(rad))

	extentOf := func(t axisTick) float64 {
		w := freg.MeasureWidth(font, weight, italic, size, t.label)
		if isHorizontal {
			return w*cosA + size*sinA
		}
		return size*cosA + w*sinA
	}

	// Check whether any adjacent pair actually overlaps.
	hasCollision := func(list []axisTick) bool {
		for i := 1; i < len(list); i++ {
			a, b := list[i-1], list[i]
			ea, eb := extentOf(a), extentOf(b)
			if math.Abs(b.pos-a.pos) < (ea+eb)/2.0+sep {
				return true
			}
		}
		return false
	}

	if !hasCollision(ticks) {
		return ticks
	}

	if mode == "parity" {
		cur := ticks
		for len(cur) > 2 && hasCollision(cur) {
			next := make([]axisTick, 0, (len(cur)+1)/2)
			for i := 0; i < len(cur); i += 2 {
				next = append(next, cur[i])
			}
			cur = next
		}
		return cur
	}

	// Greedy: keep first tick, then each subsequent tick that doesn't collide with the last kept tick.
	kept := make([]axisTick, 0, len(ticks))
	kept = append(kept, ticks[0])
	lastEnd := ticks[0].pos + extentOf(ticks[0])/2.0
	for i := 1; i < len(ticks); i++ {
		ext := extentOf(ticks[i])
		start := ticks[i].pos - ext/2.0
		if start >= lastEnd+sep {
			kept = append(kept, ticks[i])
			lastEnd = ticks[i].pos + ext/2.0
		}
	}
	return kept
}

// legendLayout holds a rendered legend group, its dimensions, and its orientation.
type legendLayout struct {
	group  *scene.Group
	width  float64
	height float64
	orient string
	offset float64
}

// buildLegend builds a discrete symbol legend, bubble size legend, or continuous gradient bar legend.
func buildLegend(
	rs *resolvedScale,
	cfg *spec.Config,
	freg *fonts.Registry,
	numLoc format.FormatLocale,
	timeLoc format.TimeFormatLocale,
	gradSeq *int,
	sceneGradients *[]scene.LinearGradient,
) *legendLayout {
	if rs == nil || rs.primaryCh == nil || rs.primaryCh.LegendNull {
		return nil
	}
	lg := cfg.ResolveLegend(rs.primaryCh.Legend)
	if lg.Disable != nil && *lg.Disable {
		return nil
	}

	orient := cmp.Or(lg.Orient, "right")
	offset := 18.0
	if lg.Offset != nil {
		offset = *lg.Offset
	}
	titleFont := cmp.Or(lg.TitleFont, cfg.Font, spec.DefaultFont)
	titleSize := 11.0
	if lg.TitleFontSize != nil {
		titleSize = *lg.TitleFontSize
	}
	titleWeight := 700
	if lg.TitleFontWeight.Set {
		titleWeight = lg.TitleFontWeight.Value
	}
	titleColor := cmp.Or(lg.TitleColor, "#000000")
	titlePad := 6.0
	if lg.TitlePadding != nil {
		titlePad = *lg.TitlePadding
	}

	labelFont := cmp.Or(lg.LabelFont, cfg.Font, spec.DefaultFont)
	labelSize := 10.0
	if lg.LabelFontSize != nil {
		labelSize = *lg.LabelFontSize
	}
	labelWeight := 400
	if lg.LabelFontWeight.Set {
		labelWeight = lg.LabelFontWeight.Value
	}
	labelColor := cmp.Or(lg.LabelColor, "#000000")
	labelLimit := 160.0
	if lg.LabelLimit != nil {
		labelLimit = *lg.LabelLimit
	}
	labelOffset := 6.0
	if lg.LabelOffset != nil {
		labelOffset = *lg.LabelOffset
	}

	titleText := resolveLegendTitle(rs, lg)
	titleW := 0.0
	if titleText != "" {
		titleW = freg.MeasureWidth(titleFont, titleWeight, false, titleSize, titleText)
	}

	// 1. Continuous / diverging color gradient legend.
	if (rs.channel == "color" || rs.channel == "fill" || rs.channel == "stroke") &&
		(rs.kind == "continuous" || rs.kind == "time") && len(rs.colorStops) >= 2 {
		return buildGradientLegend(
			rs, lg, orient, offset,
			titleText, titleFont, titleSize, titleWeight, titleColor, titlePad, titleW,
			labelFont, labelSize, labelWeight, labelColor, labelOffset,
			freg, numLoc, timeLoc, gradSeq, sceneGradients,
		)
	}

	// 2. Quantitative size legend (proportional bubbles).
	if rs.channel == "size" && rs.kind == "continuous" && rs.continuous != nil {
		return buildSizeLegend(
			rs, lg, orient, offset,
			titleText, titleFont, titleSize, titleWeight, titleColor, titlePad, titleW,
			labelFont, labelSize, labelWeight, labelColor, labelOffset,
			freg, numLoc,
		)
	}

	// 3. Discrete symbol legend (nominal / ordinal color or shape).
	if len(rs.domainKeys) == 0 {
		return nil
	}
	direction := lg.Direction
	if direction == "" {
		if orient == "top" || orient == "bottom" {
			direction = "horizontal"
		} else {
			direction = "vertical"
		}
	}
	symShape := cmp.Or(lg.SymbolType, "circle")
	symSize := 100.0
	if lg.SymbolSize != nil {
		symSize = *lg.SymbolSize
	}
	symDiam := math.Sqrt(symSize)
	rowPad := 4.0
	if lg.RowPadding != nil {
		rowPad = *lg.RowPadding
	}
	colPad := 12.0
	if lg.ColumnPadding != nil {
		colPad = *lg.ColumnPadding
	}

	g := &scene.Group{Role: "legend", Class: "role-legend"}
	curY := 0.0
	if titleText != "" {
		g.Items = append(g.Items, &scene.Text{
			X:          0,
			Y:          0,
			Text:       titleText,
			Align:      "left",
			Baseline:   "top",
			Font:       titleFont,
			FontSize:   titleSize,
			FontWeight: titleWeight,
			Fill:       titleColor,
			Class:      "role-legend-title",
		})
		curY = titleSize + titlePad
	}

	fmtSpec := cmp.Or(lg.Format, rs.primaryCh.Format)
	maxW := titleW
	totalH := curY
	rowH := max(symDiam, labelSize) + 2

	if direction == "horizontal" {
		curX := 0.0
		for i, k := range rs.domainKeys {
			var rawVal any = k
			if i < len(rs.domainRaw) {
				rawVal = rs.domainRaw[i]
			}
			lbl := formatDatumValue(rawVal, fmtSpec, rs.dataType, rs.timeUnit, numLoc, timeLoc)
			if labelLimit > 0 {
				lbl = freg.Truncate(labelFont, labelWeight, false, labelSize, lbl, labelLimit, "…")
			}
			lw := freg.MeasureWidth(labelFont, labelWeight, false, labelSize, lbl)

			fill := "#4c78a8"
			shape := symShape
			if rs.channel == "shape" {
				if sh, ok := rs.mapShape(rawVal); ok {
					shape = sh
				}
			} else if col, ok := rs.mapColor(rawVal); ok {
				fill = col
			}
			g.Items = append(g.Items, &scene.Symbol{
				X:     curX + symDiam/2,
				Y:     curY + rowH/2,
				Shape: shape,
				Size:  symSize,
				Fill:  fill,
				Class: "role-legend-symbol",
			})
			g.Items = append(g.Items, &scene.Text{
				X:          curX + symDiam + labelOffset,
				Y:          curY + rowH/2,
				Text:       lbl,
				Align:      "left",
				Baseline:   "middle",
				Font:       labelFont,
				FontSize:   labelSize,
				FontWeight: labelWeight,
				Fill:       labelColor,
				Class:      "role-legend-label",
			})
			curX += symDiam + labelOffset + lw + colPad
		}
		if curX > colPad {
			curX -= colPad
		}
		maxW = max(maxW, curX)
		totalH = curY + rowH
	} else {
		for i, k := range rs.domainKeys {
			var rawVal any = k
			if i < len(rs.domainRaw) {
				rawVal = rs.domainRaw[i]
			}
			lbl := formatDatumValue(rawVal, fmtSpec, rs.dataType, rs.timeUnit, numLoc, timeLoc)
			if labelLimit > 0 {
				lbl = freg.Truncate(labelFont, labelWeight, false, labelSize, lbl, labelLimit, "…")
			}
			lw := freg.MeasureWidth(labelFont, labelWeight, false, labelSize, lbl)

			fill := "#4c78a8"
			shape := symShape
			if rs.channel == "shape" {
				if sh, ok := rs.mapShape(rawVal); ok {
					shape = sh
				}
			} else if col, ok := rs.mapColor(rawVal); ok {
				fill = col
			}
			itemY := curY + float64(i)*(rowH+rowPad)
			g.Items = append(g.Items, &scene.Symbol{
				X:     symDiam / 2,
				Y:     itemY + rowH/2,
				Shape: shape,
				Size:  symSize,
				Fill:  fill,
				Class: "role-legend-symbol",
			})
			g.Items = append(g.Items, &scene.Text{
				X:          symDiam + labelOffset,
				Y:          itemY + rowH/2,
				Text:       lbl,
				Align:      "left",
				Baseline:   "middle",
				Font:       labelFont,
				FontSize:   labelSize,
				FontWeight: labelWeight,
				Fill:       labelColor,
				Class:      "role-legend-label",
			})
			maxW = max(maxW, symDiam+labelOffset+lw)
			totalH = itemY + rowH
		}
	}

	g.Width = maxW
	g.Height = totalH
	return &legendLayout{
		group:  g,
		width:  maxW,
		height: totalH,
		orient: orient,
		offset: offset,
	}
}

func buildGradientLegend(
	rs *resolvedScale,
	lg spec.LegendConfig,
	orient string,
	offset float64,
	titleText, titleFont string, titleSize float64, titleWeight int, titleColor string, titlePad, titleW float64,
	labelFont string, labelSize float64, labelWeight int, labelColor string, labelOffset float64,
	freg *fonts.Registry,
	numLoc format.FormatLocale,
	timeLoc format.TimeFormatLocale,
	gradSeq *int,
	sceneGradients *[]scene.LinearGradient,
) *legendLayout {
	*gradSeq++
	gradID := fmt.Sprintf("vego-grad-%d", *gradSeq)

	isHoriz := lg.Direction == "horizontal" || orient == "top" || orient == "bottom"
	gradLen := 160.0
	if lg.GradientLength != nil {
		gradLen = *lg.GradientLength
	}
	gradThick := 16.0
	if lg.GradientThickness != nil {
		gradThick = *lg.GradientThickness
	}

	stops := make([]scene.GradientStop, len(rs.colorStops))
	for i, col := range rs.colorStops {
		off := 0.0
		if len(rs.colorStops) > 1 {
			off = float64(i) / float64(len(rs.colorStops)-1)
		}
		stops[i] = scene.GradientStop{Offset: off, Color: col}
	}

	var grad scene.LinearGradient
	if isHoriz {
		grad = scene.LinearGradient{ID: gradID, X1: 0, Y1: 0, X2: 1, Y2: 0, Stops: stops}
	} else {
		// Vertical gradient: low value at bottom (Y=1), high value at top (Y=0).
		grad = scene.LinearGradient{ID: gradID, X1: 0, Y1: 1, X2: 0, Y2: 0, Stops: stops}
	}
	*sceneGradients = append(*sceneGradients, grad)
	gradRef := &(*sceneGradients)[len(*sceneGradients)-1]

	g := &scene.Group{Role: "legend", Class: "role-legend"}
	curY := 0.0
	if titleText != "" {
		g.Items = append(g.Items, &scene.Text{
			X:          0,
			Y:          0,
			Text:       titleText,
			Align:      "left",
			Baseline:   "top",
			Font:       titleFont,
			FontSize:   titleSize,
			FontWeight: titleWeight,
			Fill:       titleColor,
			Class:      "role-legend-title",
		})
		curY = titleSize + titlePad
	}

	strokeCol := cmp.Or(lg.GradientStrokeColor, "#dddddd")
	strokeW := 0.5
	if lg.GradientStrokeWidth != nil {
		strokeW = *lg.GradientStrokeWidth
	}

	fmtSpec := cmp.Or(lg.Format, rs.primaryCh.Format)
	var tickVals []float64
	var nfmt func(float64) string
	if rs.continuous != nil {
		tickVals = rs.continuous.Ticks(5)
		nfmt = rs.continuous.TickFormat(5, fmtSpec, numLoc)
	}

	maxW := titleW
	totalH := curY
	if isHoriz {
		g.Items = append(g.Items, &scene.Rect{
			X:            0,
			Y:            curY,
			Width:        gradLen,
			Height:       gradThick,
			FillGradient: gradRef,
			Stroke:       strokeCol,
			StrokeWidth:  strokeW,
			Class:        "role-legend-gradient",
		})
		if rs.continuous != nil {
			for i, v := range tickVals {
				t := rs.continuous.Normalize(v)
				x := t * gradLen
				lbl := nfmt(v)
				align := "center"
				if i == 0 && x < 10 {
					align = "left"
				} else if i == len(tickVals)-1 && gradLen-x < 10 {
					align = "right"
				}
				g.Items = append(g.Items, &scene.Text{
					X:          x,
					Y:          curY + gradThick + 4,
					Text:       lbl,
					Align:      align,
					Baseline:   "top",
					Font:       labelFont,
					FontSize:   labelSize,
					FontWeight: labelWeight,
					Fill:       labelColor,
					Class:      "role-legend-label",
				})
			}
		}
		maxW = max(maxW, gradLen)
		totalH = curY + gradThick + 4 + labelSize
	} else {
		g.Items = append(g.Items, &scene.Rect{
			X:            0,
			Y:            curY,
			Width:        gradThick,
			Height:       gradLen,
			FillGradient: gradRef,
			Stroke:       strokeCol,
			StrokeWidth:  strokeW,
			Class:        "role-legend-gradient",
		})
		maxLblW := 0.0
		if rs.continuous != nil {
			for _, v := range tickVals {
				t := rs.continuous.Normalize(v)
				y := curY + (1.0-t)*gradLen
				lbl := nfmt(v)
				lw := freg.MeasureWidth(labelFont, labelWeight, false, labelSize, lbl)
				maxLblW = max(maxLblW, lw)
				g.Items = append(g.Items, &scene.Text{
					X:          gradThick + labelOffset,
					Y:          y,
					Text:       lbl,
					Align:      "left",
					Baseline:   "middle",
					Font:       labelFont,
					FontSize:   labelSize,
					FontWeight: labelWeight,
					Fill:       labelColor,
					Class:      "role-legend-label",
				})
			}
		}
		maxW = max(maxW, gradThick+labelOffset+maxLblW)
		totalH = curY + gradLen + labelSize/2
	}

	g.Width = maxW
	g.Height = totalH
	return &legendLayout{
		group:  g,
		width:  maxW,
		height: totalH,
		orient: orient,
		offset: offset,
	}
}

func buildSizeLegend(
	rs *resolvedScale,
	lg spec.LegendConfig,
	orient string,
	offset float64,
	titleText, titleFont string, titleSize float64, titleWeight int, titleColor string, titlePad, titleW float64,
	labelFont string, labelSize float64, labelWeight int, labelColor string, labelOffset float64,
	freg *fonts.Registry,
	numLoc format.FormatLocale,
) *legendLayout {
	ticks := rs.continuous.Ticks(4)
	var posTicks []float64
	for _, v := range ticks {
		if v > 0 {
			posTicks = append(posTicks, v)
		}
	}
	if len(posTicks) == 0 {
		posTicks = ticks
	}
	if len(posTicks) > 4 {
		// Pick up to 4 evenly spaced representative sizes.
		posTicks = []float64{posTicks[0], posTicks[len(posTicks)/2], posTicks[len(posTicks)-1]}
	}

	fmtSpec := cmp.Or(lg.Format, rs.primaryCh.Format)
	nfmt := rs.continuous.TickFormat(4, fmtSpec, numLoc)
	fill := "#4c78a8"
	if rs.primaryUnit != nil && rs.primaryUnit.markCfg.Color != "" {
		fill = rs.primaryUnit.markCfg.Color
	}

	maxDiam := 0.0
	for _, v := range posTicks {
		sz := max(4, rs.continuous.Scale(v))
		maxDiam = max(maxDiam, math.Sqrt(sz))
	}

	g := &scene.Group{Role: "legend", Class: "role-legend"}
	curY := 0.0
	if titleText != "" {
		g.Items = append(g.Items, &scene.Text{
			X:          0,
			Y:          0,
			Text:       titleText,
			Align:      "left",
			Baseline:   "top",
			Font:       titleFont,
			FontSize:   titleSize,
			FontWeight: titleWeight,
			Fill:       titleColor,
			Class:      "role-legend-title",
		})
		curY = titleSize + titlePad
	}

	maxW := titleW
	rowPad := 6.0
	for _, v := range posTicks {
		sz := max(4, rs.continuous.Scale(v))
		d := math.Sqrt(sz)
		rowH := max(d, labelSize)
		lbl := nfmt(v)
		lw := freg.MeasureWidth(labelFont, labelWeight, false, labelSize, lbl)

		g.Items = append(g.Items, &scene.Symbol{
			X:           maxDiam / 2,
			Y:           curY + rowH/2,
			Shape:       "circle",
			Size:        sz,
			Fill:        fill,
			FillOpacity: 0.78,
			Stroke:      "#FFFFFF",
			StrokeWidth: 1,
			Class:       "role-legend-symbol",
		})
		g.Items = append(g.Items, &scene.Text{
			X:          maxDiam + labelOffset,
			Y:          curY + rowH/2,
			Text:       lbl,
			Align:      "left",
			Baseline:   "middle",
			Font:       labelFont,
			FontSize:   labelSize,
			FontWeight: labelWeight,
			Fill:       labelColor,
			Class:      "role-legend-label",
		})
		maxW = max(maxW, maxDiam+labelOffset+lw)
		curY += rowH + rowPad
	}

	g.Width = maxW
	g.Height = curY
	return &legendLayout{
		group:  g,
		width:  maxW,
		height: curY,
		orient: orient,
		offset: offset,
	}
}

func resolveLegendTitle(rs *resolvedScale, lg spec.LegendConfig) string {
	if lg.Title.Set {
		if lg.Title.Null {
			return ""
		}
		return lg.Title.Value
	}
	if rs.primaryCh != nil && rs.primaryCh.Title.Set {
		if rs.primaryCh.Title.Null {
			return ""
		}
		return rs.primaryCh.Title.Value
	}
	if rs.primaryCh != nil {
		return rs.primaryCh.Field
	}
	return ""
}

// buildFacetHeader creates a header text element for a facet panel.
func buildFacetHeader(
	label string,
	width float64,
	kind string,
	ch *spec.ChannelDef,
	cfg *spec.Config,
) (*scene.Text, float64) {
	if ch != nil && ch.HeaderNull {
		return nil, 0
	}
	var encHdr *spec.HeaderConfig
	if ch != nil {
		encHdr = ch.Header
	}
	hc := cfg.ResolveHeader(kind, encHdr)
	if hc.Labels != nil && !*hc.Labels {
		return nil, 0
	}
	fontSize := 11.0
	if hc.LabelFontSize != nil {
		fontSize = *hc.LabelFontSize
	}
	weight := 500
	if hc.LabelFontWeight.Set {
		weight = hc.LabelFontWeight.Value
	}
	pad := 6.0
	if hc.LabelPadding != nil {
		pad = *hc.LabelPadding
	}
	txt := &scene.Text{
		X:          width / 2.0,
		Y:          0,
		Text:       label,
		Align:      "center",
		Baseline:   "top",
		Font:       cmp.Or(hc.LabelFont, cfg.Font, spec.DefaultFont),
		FontSize:   fontSize,
		FontWeight: weight,
		Fill:       cmp.Or(hc.LabelColor, "#000000"),
		Class:      "role-header-label",
	}
	return txt, fontSize + pad
}

// unused time import guard
var _ = time.Time{}
