package layout

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/alexrios/vego/internal/data"
	"github.com/alexrios/vego/internal/expr"
	"github.com/alexrios/vego/internal/format"
	"github.com/alexrios/vego/internal/geo"
	"github.com/alexrios/vego/internal/scene"
	"github.com/alexrios/vego/internal/spec"
)

// scaleSet bundles all resolved scales and projection for a unit or layered panel.
type scaleSet struct {
	x           *resolvedScale
	y           *resolvedScale
	xOffset     *resolvedScale
	yOffset     *resolvedScale
	theta       *resolvedScale
	radius      *resolvedScale
	color       *resolvedScale
	fill        *resolvedScale
	stroke      *resolvedScale
	opacity     *resolvedScale
	size        *resolvedScale
	shape       *resolvedScale
	strokeWidth *resolvedScale
	proj        *geo.Projection
	plotW       float64
	plotH       float64
}

// renderUnitMarks converts a preparedUnit's data rows into scene.Items in plot-local coordinates [0..plotW, 0..plotH].
func renderUnitMarks(
	pu *preparedUnit,
	ss *scaleSet,
	cfg *spec.Config,
	numLoc format.FormatLocale,
	timeLoc format.TimeFormatLocale,
	env expr.Env,
) []scene.Item {
	if pu == nil {
		return nil
	}
	switch pu.markType {
	case "bar":
		return renderBarMarks(pu, ss, numLoc, timeLoc, env)
	case "rect":
		return renderRectMarks(pu, ss, numLoc, timeLoc, env)
	case "line", "trail":
		return renderLineMarks(pu, ss, cfg, numLoc, timeLoc, env)
	case "area":
		return renderAreaMarks(pu, ss, cfg, numLoc, timeLoc, env)
	case "point", "circle", "square":
		return renderPointMarks(pu, ss, numLoc, timeLoc, env)
	case "rule":
		return renderRuleMarks(pu, ss, numLoc, timeLoc, env)
	case "tick":
		return renderTickMarks(pu, ss, numLoc, timeLoc, env)
	case "text":
		return renderTextMarks(pu, ss, numLoc, timeLoc, env)
	case "arc":
		return renderArcMarks(pu, ss, numLoc, timeLoc, env)
	case "geoshape":
		return renderGeoshapeMarks(pu, ss, numLoc, timeLoc, env)
	case "boxplot":
		return renderBoxplotMarks(pu, ss, cfg, env)
	case "errorbar":
		return renderErrorbarMarks(pu, ss, env)
	case "errorband":
		return renderErrorbandMarks(pu, ss, env)
	default:
		return nil
	}
}

// buildDatumAriaLabel formats Vega-style accessibility description "field: formattedValue; ..."
// using encoding/axis/legend formats and the active FormatLocale/TimeFormatLocale.
func buildDatumAriaLabel(
	row data.Row,
	pu *preparedUnit,
	numLoc format.FormatLocale,
	timeLoc format.TimeFormatLocale,
) string {
	if pu == nil || pu.enc == nil {
		return ""
	}
	enc := pu.enc
	channels := []struct {
		name string
		ch   *spec.ChannelDef
	}{
		{"x", enc.X},
		{"x2", enc.X2},
		{"y", enc.Y},
		{"y2", enc.Y2},
		{"xOffset", enc.XOffset},
		{"yOffset", enc.YOffset},
		{"theta", enc.Theta},
		{"radius", enc.Radius},
		{"color", enc.Color},
		{"fill", enc.Fill},
		{"stroke", enc.Stroke},
		{"size", enc.Size},
		{"shape", enc.Shape},
		{"opacity", enc.Opacity},
	}

	seen := make(map[string]struct{}, len(channels))
	var parts []string
	for _, item := range channels {
		ch := item.ch
		if ch == nil || (ch.Field == "" && ch.Aggregate == "") {
			continue
		}
		dedupKey := ch.Field + "|" + ch.Aggregate
		if _, dup := seen[dedupKey]; dup {
			continue
		}
		seen[dedupKey] = struct{}{}

		label := ""
		if ch.Axis != nil && ch.Axis.Title.Set && !ch.Axis.Title.Null && ch.Axis.Title.Value != "" {
			label = ch.Axis.Title.Value
		} else if ch.Legend != nil && ch.Legend.Title.Set && !ch.Legend.Title.Null && ch.Legend.Title.Value != "" {
			label = ch.Legend.Title.Value
		} else if ch.Title.Set && !ch.Title.Null && ch.Title.Value != "" {
			label = ch.Title.Value
		} else if ch.Field != "" {
			label = ch.Field
		} else if ch.Aggregate == "count" {
			label = "Count of Records"
		} else {
			label = ch.Aggregate
		}

		fmtSpec := ch.Format
		if fmtSpec == "" && ch.Axis != nil {
			fmtSpec = ch.Axis.Format
		}
		if fmtSpec == "" && ch.Legend != nil {
			fmtSpec = ch.Legend.Format
		}
		if fmtSpec == "" && pu.stackedCh == item.name && pu.stackMode == "normalize" {
			fmtSpec = ".0%"
		}

		var val any
		if pu.stackedCh == item.name && ch.Field != "" && ch.Aggregate == "" {
			val = row.Value(ch.Field)
		} else {
			val = row.Value(pu.fieldOf(ch))
		}
		if val == nil {
			continue
		}
		dt := effectiveType(ch, pu.table, pu.fieldOf(ch))
		formatted := formatDatumValue(val, fmtSpec, dt, ch.TimeUnit, numLoc, timeLoc)
		if formatted == "" {
			continue
		}
		parts = append(parts, label+": "+formatted)
	}
	return strings.Join(parts, "; ")
}

func renderBarMarks(pu *preparedUnit, ss *scaleSet, numLoc format.FormatLocale, timeLoc format.TimeFormatLocale, env expr.Env) []scene.Item {
	enc := pu.enc
	mc := pu.markCfg
	items := make([]scene.Item, 0, len(pu.table))

	binSpacing := 1.0
	if mc.BinSpacing != nil {
		binSpacing = *mc.BinSpacing
	}
	cornerEnd := 0.0
	if mc.CornerRadiusEnd != nil {
		cornerEnd = *mc.CornerRadiusEnd
	}
	cornerAll := 0.0
	if mc.CornerRadius != nil {
		cornerAll = *mc.CornerRadius
	}

	// Default baseline for quantitative measure axis.
	yZero := ss.plotH
	if ss.y != nil && ss.y.kind == "continuous" {
		yZero = ss.y.continuous.Scale(0)
	}
	xZero := 0.0
	if ss.x != nil && ss.x.kind == "continuous" {
		xZero = ss.x.continuous.Scale(0)
	}

	for _, row := range pu.table {
		fill, stroke := evalFillStroke(row, enc, ss, mc, true, env)
		op := evalOpacity(row, enc, ss, mc, env)
		fillOp := evalFillOpacity(row, enc, mc)
		strokeW := evalStrokeWidth(row, enc, ss, mc, 0, env)

		var rx, ry, rw, rh float64
		var isNegative bool

		if pu.horizontal {
			// Horizontal bar: Y is category/bin, X is quantitative.
			var yStart, barH float64
			if enc.Y != nil {
				if endF := pu.endFieldOf(enc.Y); endF != "" && ss.y != nil {
					p1, ok1 := ss.y.mapPos(row.Value(pu.fieldOf(enc.Y)))
					p2, ok2 := ss.y.mapPos(row.Value(endF))
					if !ok1 || !ok2 {
						continue
					}
					yStart = min(p1, p2) + binSpacing/2
					barH = max(1, math.Abs(p2-p1)-binSpacing)
				} else if ss.y != nil && ss.y.band != nil {
					val := evalChannelDatumOrField(row, enc.Y, pu.fieldOf(enc.Y))
					pos, ok := ss.y.mapBandStart(val)
					if !ok {
						continue
					}
					yStart = pos
					barH = ss.y.band.Bandwidth()
					if enc.YOffset != nil && ss.yOffset != nil && ss.yOffset.band != nil {
						offVal := evalChannelDatumOrField(row, enc.YOffset, pu.fieldOf(enc.YOffset))
						if offPos, ok := ss.yOffset.mapBandStart(offVal); ok {
							yStart += offPos
							barH = ss.yOffset.band.Bandwidth()
						}
					}
				} else if ss.y != nil {
					pos, ok := ss.y.mapPos(evalChannelDatumOrField(row, enc.Y, pu.fieldOf(enc.Y)))
					if !ok {
						continue
					}
					barH = 14
					if mc.Height != nil {
						barH = *mc.Height
					} else if mc.Size != nil {
						barH = *mc.Size
					}
					yStart = pos - barH/2
				}
			} else {
				barH = min(24, ss.plotH*0.6)
				if mc.Height != nil {
					barH = *mc.Height
				}
				yStart = (ss.plotH - barH) / 2
			}

			var x1, x2 float64
			if enc.X != nil && ss.x != nil {
				v1 := evalChannelDatumOrField(row, enc.X, pu.fieldOf(enc.X))
				if endF := pu.endFieldOf(enc.X); endF != "" {
					p1, ok1 := ss.x.mapPos(v1)
					p2, ok2 := ss.x.mapPos(row.Value(endF))
					if !ok1 || !ok2 {
						continue
					}
					x1, x2 = p1, p2
				} else if enc.X2 != nil {
					p1, ok1 := ss.x.mapPos(v1)
					p2, ok2 := ss.x.mapPos(evalChannelDatumOrField(row, enc.X2, pu.fieldOf(enc.X2)))
					if !ok1 || !ok2 {
						continue
					}
					x1, x2 = p1, p2
				} else {
					p2, ok := ss.x.mapPos(v1)
					if !ok {
						continue
					}
					x1, x2 = xZero, p2
				}
			} else {
				x1, x2 = 0, ss.plotW
			}
			isNegative = x2 < x1
			rx = min(x1, x2)
			rw = math.Abs(x2 - x1)
			ry = yStart
			rh = barH
		} else {
			// Vertical bar: X is category/bin, Y is quantitative.
			var xStart, barW float64
			if enc.X != nil {
				if endF := pu.endFieldOf(enc.X); endF != "" && ss.x != nil {
					p1, ok1 := ss.x.mapPos(row.Value(pu.fieldOf(enc.X)))
					p2, ok2 := ss.x.mapPos(row.Value(endF))
					if !ok1 || !ok2 {
						continue
					}
					xStart = min(p1, p2) + binSpacing/2
					barW = max(1, math.Abs(p2-p1)-binSpacing)
				} else if ss.x != nil && ss.x.band != nil {
					val := evalChannelDatumOrField(row, enc.X, pu.fieldOf(enc.X))
					pos, ok := ss.x.mapBandStart(val)
					if !ok {
						continue
					}
					xStart = pos
					barW = ss.x.band.Bandwidth()
					if enc.XOffset != nil && ss.xOffset != nil && ss.xOffset.band != nil {
						offVal := evalChannelDatumOrField(row, enc.XOffset, pu.fieldOf(enc.XOffset))
						if offPos, ok := ss.xOffset.mapBandStart(offVal); ok {
							xStart += offPos
							barW = ss.xOffset.band.Bandwidth()
						}
					}
				} else if ss.x != nil {
					pos, ok := ss.x.mapPos(evalChannelDatumOrField(row, enc.X, pu.fieldOf(enc.X)))
					if !ok {
						continue
					}
					barW = 14
					if mc.Width != nil {
						barW = *mc.Width
					} else if mc.Size != nil {
						barW = *mc.Size
					}
					xStart = pos - barW/2
				}
			} else {
				barW = min(24, ss.plotW*0.6)
				if mc.Width != nil {
					barW = *mc.Width
				}
				xStart = (ss.plotW - barW) / 2
			}

			var y1, y2 float64
			if enc.Y != nil && ss.y != nil {
				v1 := evalChannelDatumOrField(row, enc.Y, pu.fieldOf(enc.Y))
				if endF := pu.endFieldOf(enc.Y); endF != "" {
					p1, ok1 := ss.y.mapPos(v1)
					p2, ok2 := ss.y.mapPos(row.Value(endF))
					if !ok1 || !ok2 {
						continue
					}
					y1, y2 = p1, p2
				} else if enc.Y2 != nil {
					p1, ok1 := ss.y.mapPos(v1)
					p2, ok2 := ss.y.mapPos(evalChannelDatumOrField(row, enc.Y2, pu.fieldOf(enc.Y2)))
					if !ok1 || !ok2 {
						continue
					}
					y1, y2 = p1, p2
				} else {
					p2, ok := ss.y.mapPos(v1)
					if !ok {
						continue
					}
					y1, y2 = yZero, p2
				}
			} else {
				y1, y2 = ss.plotH, 0
			}
			// In screen coords Y increases downward: positive bar has y2 < y1.
			isNegative = y2 > y1
			rx = xStart
			rw = barW
			ry = min(y1, y2)
			rh = math.Abs(y2 - y1)
		}

		rect := &scene.Rect{
			X:            rx,
			Y:            ry,
			Width:        rw,
			Height:       rh,
			CornerRadius: cornerAll,
			Fill:         fill,
			FillOpacity:  fillOp,
			Stroke:       stroke,
			StrokeWidth:  strokeW,
			Opacity:      op,
			Class:        "mark-rect",
			AriaLabel:    buildDatumAriaLabel(row, pu, numLoc, timeLoc),
		}
		// Apply cornerRadiusEnd only when not stacked in the middle (or apply to outer end).
		if cornerEnd > 0 && pu.stackedCh == "" && enc.X2 == nil && enc.Y2 == nil {
			if pu.horizontal {
				if isNegative {
					rect.CornerRadiusTopLeft = cornerEnd
					rect.CornerRadiusBottomLeft = cornerEnd
				} else {
					rect.CornerRadiusTopRight = cornerEnd
					rect.CornerRadiusBottomRight = cornerEnd
				}
			} else {
				if isNegative {
					rect.CornerRadiusBottomLeft = cornerEnd
					rect.CornerRadiusBottomRight = cornerEnd
				} else {
					rect.CornerRadiusTopLeft = cornerEnd
					rect.CornerRadiusTopRight = cornerEnd
				}
			}
		}
		if mc.CornerRadiusTopLeft != nil {
			rect.CornerRadiusTopLeft = *mc.CornerRadiusTopLeft
		}
		if mc.CornerRadiusTopRight != nil {
			rect.CornerRadiusTopRight = *mc.CornerRadiusTopRight
		}
		if mc.CornerRadiusBottomLeft != nil {
			rect.CornerRadiusBottomLeft = *mc.CornerRadiusBottomLeft
		}
		if mc.CornerRadiusBottomRight != nil {
			rect.CornerRadiusBottomRight = *mc.CornerRadiusBottomRight
		}
		items = append(items, rect)
	}
	return items
}

func renderRectMarks(pu *preparedUnit, ss *scaleSet, numLoc format.FormatLocale, timeLoc format.TimeFormatLocale, env expr.Env) []scene.Item {
	enc := pu.enc
	mc := pu.markCfg
	items := make([]scene.Item, 0, len(pu.table))

	for _, row := range pu.table {
		fill, stroke := evalFillStroke(row, enc, ss, mc, true, env)
		op := evalOpacity(row, enc, ss, mc, env)
		fillOp := evalFillOpacity(row, enc, mc)
		strokeW := evalStrokeWidth(row, enc, ss, mc, 0, env)

		rx, rw := 0.0, ss.plotW
		if enc.X != nil && ss.x != nil {
			if endF := pu.endFieldOf(enc.X); endF != "" {
				p1, ok1 := ss.x.mapPos(row.Value(pu.fieldOf(enc.X)))
				p2, ok2 := ss.x.mapPos(row.Value(endF))
				if !ok1 || !ok2 {
					continue
				}
				rx, rw = min(p1, p2), math.Abs(p2-p1)
			} else if enc.X2 != nil {
				p1, ok1 := ss.x.mapPos(evalChannelDatumOrField(row, enc.X, pu.fieldOf(enc.X)))
				p2, ok2 := ss.x.mapPos(evalChannelDatumOrField(row, enc.X2, pu.fieldOf(enc.X2)))
				if !ok1 || !ok2 {
					continue
				}
				rx, rw = min(p1, p2), math.Abs(p2-p1)
			} else if ss.x.band != nil {
				p, ok := ss.x.mapBandStart(evalChannelDatumOrField(row, enc.X, pu.fieldOf(enc.X)))
				if !ok {
					continue
				}
				rx, rw = p, ss.x.band.Bandwidth()
			}
		}

		ry, rh := 0.0, ss.plotH
		if enc.Y != nil && ss.y != nil {
			if endF := pu.endFieldOf(enc.Y); endF != "" {
				p1, ok1 := ss.y.mapPos(row.Value(pu.fieldOf(enc.Y)))
				p2, ok2 := ss.y.mapPos(row.Value(endF))
				if !ok1 || !ok2 {
					continue
				}
				ry, rh = min(p1, p2), math.Abs(p2-p1)
			} else if enc.Y2 != nil {
				p1, ok1 := ss.y.mapPos(evalChannelDatumOrField(row, enc.Y, pu.fieldOf(enc.Y)))
				p2, ok2 := ss.y.mapPos(evalChannelDatumOrField(row, enc.Y2, pu.fieldOf(enc.Y2)))
				if !ok1 || !ok2 {
					continue
				}
				ry, rh = min(p1, p2), math.Abs(p2-p1)
			} else if ss.y.band != nil {
				p, ok := ss.y.mapBandStart(evalChannelDatumOrField(row, enc.Y, pu.fieldOf(enc.Y)))
				if !ok {
					continue
				}
				ry, rh = p, ss.y.band.Bandwidth()
			}
		}

		cr := 0.0
		if mc.CornerRadius != nil {
			cr = *mc.CornerRadius
		}
		items = append(items, &scene.Rect{
			X:            rx,
			Y:            ry,
			Width:        rw,
			Height:       rh,
			CornerRadius: cr,
			Fill:         fill,
			FillOpacity:  fillOp,
			Stroke:       stroke,
			StrokeWidth:  strokeW,
			Opacity:      op,
			Class:        "mark-rect",
			AriaLabel:    buildDatumAriaLabel(row, pu, numLoc, timeLoc),
		})
	}
	return items
}

func renderLineMarks(pu *preparedUnit, ss *scaleSet, cfg *spec.Config, numLoc format.FormatLocale, timeLoc format.TimeFormatLocale, env expr.Env) []scene.Item {
	enc := pu.enc
	mc := pu.markCfg
	groups := partitionSeries(pu)

	var items []scene.Item
	strokeW := 2.0
	if mc.StrokeWidth != nil {
		strokeW = *mc.StrokeWidth
	}
	tension := 0.0
	if mc.Tension != nil {
		tension = *mc.Tension
	}

	// Sort each series along the primary dimension unless explicit order is provided.
	sortByY := mc.Orient == "horizontal"
	for _, g := range groups {
		rows := sortSeriesRows(g, pu, sortByY)
		pts := make([]scene.Point, 0, len(rows))
		for _, row := range rows {
			px, py, ok := mapRowXY(row, pu, ss)
			if !ok {
				pts = append(pts, scene.Point{Gap: true})
				continue
			}
			pts = append(pts, scene.Point{X: px, Y: py})
		}
		if len(pts) == 0 {
			continue
		}
		rep := rows[0]
		_, stroke := evalFillStroke(rep, enc, ss, mc, false, env)
		op := evalOpacity(rep, enc, ss, mc, env)
		sw := evalStrokeWidth(rep, enc, ss, mc, strokeW, env)

		items = append(items, &scene.Line{
			Points:      pts,
			Interpolate: mc.Interpolate,
			Tension:     tension,
			Stroke:      stroke,
			StrokeWidth: sw,
			StrokeDash:  mc.StrokeDash,
			StrokeCap:   mc.StrokeCap,
			StrokeJoin:  mc.StrokeJoin,
			Opacity:     op,
			Class:       "mark-line",
			AriaLabel:   buildDatumAriaLabel(rep, pu, numLoc, timeLoc),
		})

		if mc.Point.Enabled {
			items = append(items, renderPointOverlay(pts, rows, pu, cfg, mc.Point, stroke, op, numLoc, timeLoc)...)
		}
	}
	return items
}

func renderPointOverlay(
	pts []scene.Point,
	rows []data.Row,
	pu *preparedUnit,
	cfg *spec.Config,
	overlay spec.OverlayMarkDef,
	seriesColor string,
	opacity float64,
	numLoc format.FormatLocale,
	timeLoc format.TimeFormatLocale,
) []scene.Item {
	ptCfg := cfg.ResolveMark("point", nil, overlay.Config)
	ptSize := 36.0
	if ptCfg.Size != nil {
		ptSize = *ptCfg.Size
	}
	ptShape := cmp.Or(ptCfg.Shape, "circle")
	ptFilled := true
	if ptCfg.Filled != nil {
		ptFilled = *ptCfg.Filled
	}

	ptColor := cmp.Or(seriesColor, ptCfg.Color)
	if overlay.Config != nil && overlay.Config.Color != "" {
		ptColor = overlay.Config.Color
	}

	var fill, stroke string
	var strokeW float64
	if ptFilled {
		fill = ptColor
	} else {
		stroke = ptColor
		strokeW = 1.5
	}
	if overlay.Config != nil {
		if overlay.Config.Fill.Set {
			if overlay.Config.Fill.Null {
				fill = ""
			} else {
				fill = overlay.Config.Fill.Value
			}
		}
		if overlay.Config.Stroke.Set {
			if overlay.Config.Stroke.Null {
				stroke = ""
				strokeW = 0
			} else {
				stroke = overlay.Config.Stroke.Value
				if strokeW == 0 {
					strokeW = 1.5
				}
			}
		}
		if overlay.Config.StrokeWidth != nil && stroke != "" {
			strokeW = *overlay.Config.StrokeWidth
		}
	}

	items := make([]scene.Item, 0, len(pts))
	for i, p := range pts {
		if p.Gap {
			continue
		}
		aria := ""
		if i < len(rows) {
			aria = buildDatumAriaLabel(rows[i], pu, numLoc, timeLoc)
		}
		items = append(items, &scene.Symbol{
			X:           p.X,
			Y:           p.Y,
			Shape:       ptShape,
			Size:        ptSize,
			Fill:        fill,
			Stroke:      stroke,
			StrokeWidth: strokeW,
			Opacity:     opacity,
			Class:       "mark-symbol",
			AriaLabel:   aria,
		})
	}
	return items
}

func renderAreaMarks(pu *preparedUnit, ss *scaleSet, cfg *spec.Config, numLoc format.FormatLocale, timeLoc format.TimeFormatLocale, env expr.Env) []scene.Item {
	enc := pu.enc
	mc := pu.markCfg
	groups := partitionSeries(pu)

	yZero := ss.plotH
	if ss.y != nil && ss.y.kind == "continuous" {
		yZero = ss.y.continuous.Scale(0)
	}
	xZero := 0.0
	if ss.x != nil && ss.x.kind == "continuous" {
		xZero = ss.x.continuous.Scale(0)
	}
	tension := 0.0
	if mc.Tension != nil {
		tension = *mc.Tension
	}

	var items []scene.Item
	for _, g := range groups {
		rows := sortSeriesRows(g, pu, pu.horizontal)
		apts := make([]scene.AreaPoint, 0, len(rows))
		linePts := make([]scene.Point, 0, len(rows))

		for _, row := range rows {
			if pu.horizontal {
				py, okY := mapChannelCoord(row, enc.Y, pu.fieldOf(enc.Y), ss.y)
				if !okY {
					apts = append(apts, scene.AreaPoint{Gap: true})
					linePts = append(linePts, scene.Point{Gap: true})
					continue
				}
				var xTop, xBase float64
				if endF := pu.endFieldOf(enc.X); endF != "" {
					p1, ok1 := ss.x.mapPos(row.Value(pu.fieldOf(enc.X)))
					p2, ok2 := ss.x.mapPos(row.Value(endF))
					if !ok1 || !ok2 {
						continue
					}
					xBase, xTop = p1, p2
				} else {
					p, ok := mapChannelCoord(row, enc.X, pu.fieldOf(enc.X), ss.x)
					if !ok {
						continue
					}
					xTop = p
					xBase = xZero
					if enc.X2 != nil {
						if p2, ok2 := mapChannelCoord(row, enc.X2, pu.fieldOf(enc.X2), ss.x); ok2 {
							xBase = p2
						}
					}
				}
				apts = append(apts, scene.AreaPoint{X: xTop, Y: py, X2: xBase, Y2: py})
				linePts = append(linePts, scene.Point{X: xTop, Y: py})
			} else {
				px, okX := mapChannelCoord(row, enc.X, pu.fieldOf(enc.X), ss.x)
				if !okX {
					apts = append(apts, scene.AreaPoint{Gap: true})
					linePts = append(linePts, scene.Point{Gap: true})
					continue
				}
				var yTop, yBase float64
				if endF := pu.endFieldOf(enc.Y); endF != "" {
					p1, ok1 := ss.y.mapPos(row.Value(pu.fieldOf(enc.Y)))
					p2, ok2 := ss.y.mapPos(row.Value(endF))
					if !ok1 || !ok2 {
						continue
					}
					yBase, yTop = p1, p2
				} else {
					p, ok := mapChannelCoord(row, enc.Y, pu.fieldOf(enc.Y), ss.y)
					if !ok {
						continue
					}
					yTop = p
					yBase = yZero
					if enc.Y2 != nil {
						if p2, ok2 := mapChannelCoord(row, enc.Y2, pu.fieldOf(enc.Y2), ss.y); ok2 {
							yBase = p2
						}
					}
				}
				apts = append(apts, scene.AreaPoint{X: px, Y: yTop, X2: px, Y2: yBase})
				linePts = append(linePts, scene.Point{X: px, Y: yTop})
			}
		}
		if len(apts) == 0 {
			continue
		}
		rep := rows[0]
		fill, stroke := evalFillStroke(rep, enc, ss, mc, true, env)
		op := evalOpacity(rep, enc, ss, mc, env)
		fillOp := evalFillOpacity(rep, enc, mc)
		orient := "vertical"
		if pu.horizontal {
			orient = "horizontal"
		}
		items = append(items, &scene.Area{
			Points:      apts,
			Orient:      orient,
			Interpolate: mc.Interpolate,
			Tension:     tension,
			Fill:        fill,
			FillOpacity: fillOp,
			Stroke:      stroke,
			Opacity:     op,
			Class:       "mark-area",
			AriaLabel:   buildDatumAriaLabel(rep, pu, numLoc, timeLoc),
		})
		if mc.Line.Enabled {
			lnCfg := cfg.ResolveMark("line", nil, mc.Line.Config)
			sw := 2.0
			if lnCfg.StrokeWidth != nil {
				sw = *lnCfg.StrokeWidth
			}
			lnCol := fill
			if mc.Line.Config != nil && mc.Line.Config.Color != "" {
				lnCol = mc.Line.Config.Color
			}
			items = append(items, &scene.Line{
				Points:      linePts,
				Interpolate: mc.Interpolate,
				Tension:     tension,
				Stroke:      lnCol,
				StrokeWidth: sw,
				StrokeDash:  lnCfg.StrokeDash,
				Class:       "mark-line",
			})
		}
		if mc.Point.Enabled {
			items = append(items, renderPointOverlay(linePts, rows, pu, cfg, mc.Point, fill, op, numLoc, timeLoc)...)
		}
	}
	return items
}

func renderPointMarks(pu *preparedUnit, ss *scaleSet, numLoc format.FormatLocale, timeLoc format.TimeFormatLocale, env expr.Env) []scene.Item {
	enc := pu.enc
	mc := pu.markCfg
	filled := pu.markType == "circle" || pu.markType == "square"
	if mc.Filled != nil {
		filled = *mc.Filled
	}
	defShape := "circle"
	if pu.markType == "square" {
		defShape = "square"
	}
	if mc.Shape != "" {
		defShape = mc.Shape
	}
	defSize := 30.0
	if mc.Size != nil {
		defSize = *mc.Size
	}

	items := make([]scene.Item, 0, len(pu.table))
	for _, row := range pu.table {
		var px, py float64
		var ok bool
		if enc.Longitude != nil && enc.Latitude != nil && ss.proj != nil {
			lon, okLon := data.ToFloat(evalChannelDatumOrField(row, enc.Longitude, pu.fieldOf(enc.Longitude)))
			lat, okLat := data.ToFloat(evalChannelDatumOrField(row, enc.Latitude, pu.fieldOf(enc.Latitude)))
			if !okLon || !okLat {
				continue
			}
			px, py, ok = ss.proj.Project(lon, lat)
		} else {
			px, py, ok = mapRowXY(row, pu, ss)
		}
		if !ok {
			continue
		}

		fill, stroke := evalFillStroke(row, enc, ss, mc, filled, env)
		op := evalOpacity(row, enc, ss, mc, env)
		fillOp := evalFillOpacity(row, enc, mc)
		sz := evalSize(row, enc, ss, defSize, env)
		sh := evalShape(row, enc, ss, defShape)
		defSW := 0.0
		if !filled || stroke != "" {
			defSW = 1.5
		}
		sw := evalStrokeWidth(row, enc, ss, mc, defSW, env)

		items = append(items, &scene.Symbol{
			X:           px,
			Y:           py,
			Shape:       sh,
			Size:        sz,
			Fill:        fill,
			FillOpacity: fillOp,
			Stroke:      stroke,
			StrokeWidth: sw,
			Opacity:     op,
			Class:       "mark-symbol",
			AriaLabel:   buildDatumAriaLabel(row, pu, numLoc, timeLoc),
		})
	}
	return items
}

func renderRuleMarks(pu *preparedUnit, ss *scaleSet, numLoc format.FormatLocale, timeLoc format.TimeFormatLocale, env expr.Env) []scene.Item {
	enc := pu.enc
	mc := pu.markCfg
	rows := pu.table
	if len(rows) == 0 && ((enc.X != nil && enc.X.Datum.Set) || (enc.Y != nil && enc.Y.Datum.Set)) {
		rows = data.Table{data.Row{}}
	}

	defSW := 1.0
	if mc.StrokeWidth != nil {
		defSW = *mc.StrokeWidth
	}
	items := make([]scene.Item, 0, len(rows))
	for _, row := range rows {
		_, stroke := evalFillStroke(row, enc, ss, mc, false, env)
		op := evalOpacity(row, enc, ss, mc, env)
		sw := evalStrokeWidth(row, enc, ss, mc, defSW, env)

		x1, y1, x2, y2 := 0.0, 0.0, ss.plotW, ss.plotH
		hasX := enc.X != nil && ss.x != nil
		hasY := enc.Y != nil && ss.y != nil
		if hasX {
			px, ok := mapChannelCoord(row, enc.X, pu.fieldOf(enc.X), ss.x)
			if !ok {
				continue
			}
			x1 = px
			if enc.X2 != nil {
				px2, ok2 := mapChannelCoord(row, enc.X2, pu.fieldOf(enc.X2), ss.x)
				if !ok2 {
					continue
				}
				x2 = px2
			} else if !hasY {
				// Full-height vertical reference rule.
				x2 = x1
				y1, y2 = 0, ss.plotH
			} else {
				x2 = x1
			}
		}
		if hasY {
			py, ok := mapChannelCoord(row, enc.Y, pu.fieldOf(enc.Y), ss.y)
			if !ok {
				continue
			}
			y1 = py
			if enc.Y2 != nil {
				py2, ok2 := mapChannelCoord(row, enc.Y2, pu.fieldOf(enc.Y2), ss.y)
				if !ok2 {
					continue
				}
				y2 = py2
			} else if !hasX {
				// Full-width horizontal reference rule.
				y2 = y1
				x1, x2 = 0, ss.plotW
			} else {
				y2 = y1
			}
		}

		items = append(items, &scene.Rule{
			X:           x1,
			Y:           y1,
			X2:          x2,
			Y2:          y2,
			Stroke:      stroke,
			StrokeWidth: sw,
			StrokeDash:  mc.StrokeDash,
			StrokeCap:   mc.StrokeCap,
			Opacity:     op,
			Class:       "mark-rule",
			AriaLabel:   buildDatumAriaLabel(row, pu, numLoc, timeLoc),
		})
	}
	return items
}

func renderTickMarks(pu *preparedUnit, ss *scaleSet, numLoc format.FormatLocale, timeLoc format.TimeFormatLocale, env expr.Env) []scene.Item {
	enc := pu.enc
	mc := pu.markCfg
	thick := 1.0
	if mc.Thickness != nil {
		thick = *mc.Thickness
	}
	items := make([]scene.Item, 0, len(pu.table))
	for _, row := range pu.table {
		px, py, ok := mapRowXY(row, pu, ss)
		if !ok {
			continue
		}
		fill, _ := evalFillStroke(row, enc, ss, mc, true, env)
		op := evalOpacity(row, enc, ss, mc, env)

		bandLen := 14.0
		aria := buildDatumAriaLabel(row, pu, numLoc, timeLoc)
		if pu.horizontal {
			if ss.y != nil && ss.y.band != nil {
				bandLen = ss.y.band.Bandwidth() * 0.75
			}
			items = append(items, &scene.Rect{
				X:         px - thick/2,
				Y:         py - bandLen/2,
				Width:     thick,
				Height:    bandLen,
				Fill:      fill,
				Opacity:   op,
				Class:     "mark-tick",
				AriaLabel: aria,
			})
		} else {
			if ss.x != nil && ss.x.band != nil {
				bandLen = ss.x.band.Bandwidth() * 0.75
			}
			items = append(items, &scene.Rect{
				X:         px - bandLen/2,
				Y:         py - thick/2,
				Width:     bandLen,
				Height:    thick,
				Fill:      fill,
				Opacity:   op,
				Class:     "mark-tick",
				AriaLabel: aria,
			})
		}
	}
	return items
}

func renderTextMarks(
	pu *preparedUnit,
	ss *scaleSet,
	numLoc format.FormatLocale,
	timeLoc format.TimeFormatLocale,
	env expr.Env,
) []scene.Item {
	enc := pu.enc
	mc := pu.markCfg
	fontSize := 11.0
	if mc.FontSize != nil {
		fontSize = *mc.FontSize
	}
	weight := 400
	if mc.FontWeight.Set {
		weight = mc.FontWeight.Value
	}
	dx, dy, angle, limit := 0.0, 0.0, 0.0, 0.0
	if mc.DX != nil {
		dx = *mc.DX
	}
	if mc.DY != nil {
		dy = *mc.DY
	}
	if mc.Angle != nil {
		angle = *mc.Angle
	}
	if mc.Limit != nil {
		limit = *mc.Limit
	}
	align := cmp.Or(mc.Align, "center")
	baseline := cmp.Or(mc.Baseline, "middle")

	items := make([]scene.Item, 0, len(pu.table))
	for _, row := range pu.table {
		var px, py float64
		var ok bool
		var polarR, polarTheta float64

		if enc.Theta != nil && ss.theta != nil {
			// Polar text placement (for arc/donut direct labels).
			px = ss.plotW / 2.0
			py = ss.plotH / 2.0
			ok = true
			if endF := pu.endFieldOf(enc.Theta); endF != "" {
				a1, ok1 := ss.theta.mapNumber(row.Value(pu.fieldOf(enc.Theta)))
				a2, ok2 := ss.theta.mapNumber(row.Value(endF))
				if !ok1 || !ok2 {
					continue
				}
				polarTheta = (a1 + a2) / 2.0
			} else if a, okA := ss.theta.mapNumber(evalChannelDatumOrField(row, enc.Theta, pu.fieldOf(enc.Theta))); okA {
				polarTheta = a
			}
			if enc.Radius != nil && ss.radius != nil {
				if r, okR := ss.radius.mapNumber(evalChannelDatumOrField(row, enc.Radius, pu.fieldOf(enc.Radius))); okR {
					polarR = r
				}
			} else if mc.Radius != nil {
				polarR = *mc.Radius
			} else {
				polarR = min(ss.plotW, ss.plotH) * 0.36
			}
		} else if enc.Longitude != nil && enc.Latitude != nil && ss.proj != nil {
			lon, okLon := data.ToFloat(evalChannelDatumOrField(row, enc.Longitude, pu.fieldOf(enc.Longitude)))
			lat, okLat := data.ToFloat(evalChannelDatumOrField(row, enc.Latitude, pu.fieldOf(enc.Latitude)))
			if !okLon || !okLat {
				continue
			}
			px, py, ok = ss.proj.Project(lon, lat)
		} else {
			px, py, ok = mapRowXY(row, pu, ss)
		}
		if !ok {
			continue
		}

		// Resolve text content.
		var textStr string
		if enc.Text != nil {
			if enc.Text.Value.Set && !enc.Text.Value.IsNull() {
				if v, err := enc.Text.Value.Decode(); err == nil {
					textStr = data.ToString(v)
				}
			} else {
				val := evalChannelDatumOrField(row, enc.Text, pu.fieldOf(enc.Text))
				dt := effectiveType(enc.Text, pu.table, pu.fieldOf(enc.Text))
				textStr = formatDatumValue(val, enc.Text.Format, dt, enc.Text.TimeUnit, numLoc, timeLoc)
			}
		} else if mc.Text.Set && !mc.Text.IsNull() {
			if v, err := mc.Text.Decode(); err == nil {
				textStr = data.ToString(v)
			}
		}
		if textStr == "" {
			continue
		}

		fill, _ := evalFillStroke(row, enc, ss, mc, true, env)
		op := evalOpacity(row, enc, ss, mc, env)

		items = append(items, &scene.Text{
			X:          px,
			Y:          py,
			DX:         dx,
			DY:         dy,
			Radius:     polarR,
			Theta:      polarTheta,
			Text:       textStr,
			Align:      align,
			Baseline:   baseline,
			Angle:      angle,
			Limit:      limit,
			Ellipsis:   mc.Ellipsis,
			Font:       mc.Font,
			FontSize:   fontSize,
			FontWeight: weight,
			FontStyle:  mc.FontStyle,
			Fill:       fill,
			Opacity:    op,
			Class:      "mark-text",
		})
	}
	return items
}

func renderArcMarks(pu *preparedUnit, ss *scaleSet, numLoc format.FormatLocale, timeLoc format.TimeFormatLocale, env expr.Env) []scene.Item {
	enc := pu.enc
	mc := pu.markCfg

	cx := ss.plotW / 2.0
	cy := ss.plotH / 2.0
	defaultOuter := min(ss.plotW, ss.plotH) / 2.0 * 0.85
	outerR := defaultOuter
	if mc.OuterRadius != nil {
		outerR = *mc.OuterRadius
	} else if mc.Radius != nil {
		outerR = *mc.Radius
	}
	innerR := 0.0
	if mc.InnerRadius != nil {
		innerR = *mc.InnerRadius
	} else if mc.Radius2 != nil {
		innerR = *mc.Radius2
	}
	padAngle := 0.0
	if mc.PadAngle != nil {
		padAngle = *mc.PadAngle
	}
	cr := 0.0
	if mc.CornerRadius != nil {
		cr = *mc.CornerRadius
	}
	defSW := 0.0
	if mc.StrokeWidth != nil {
		defSW = *mc.StrokeWidth
	}

	items := make([]scene.Item, 0, len(pu.table))
	for _, row := range pu.table {
		var startA, endA float64
		if enc.Theta != nil && ss.theta != nil {
			if endF := pu.endFieldOf(enc.Theta); endF != "" {
				a1, ok1 := ss.theta.mapNumber(row.Value(pu.fieldOf(enc.Theta)))
				a2, ok2 := ss.theta.mapNumber(row.Value(endF))
				if !ok1 || !ok2 {
					continue
				}
				startA, endA = a1, a2
			} else if enc.Theta2 != nil {
				a1, ok1 := ss.theta.mapNumber(evalChannelDatumOrField(row, enc.Theta, pu.fieldOf(enc.Theta)))
				a2, ok2 := ss.theta.mapNumber(evalChannelDatumOrField(row, enc.Theta2, pu.fieldOf(enc.Theta2)))
				if !ok1 || !ok2 {
					continue
				}
				startA, endA = a1, a2
			} else {
				a2, ok := ss.theta.mapNumber(evalChannelDatumOrField(row, enc.Theta, pu.fieldOf(enc.Theta)))
				if !ok {
					continue
				}
				startA, endA = 0, a2
			}
		} else {
			startA, endA = 0, 2*math.Pi
		}

		rOut := outerR
		if enc.Radius != nil && ss.radius != nil {
			if r, ok := ss.radius.mapNumber(evalChannelDatumOrField(row, enc.Radius, pu.fieldOf(enc.Radius))); ok {
				rOut = r
			}
		}
		rIn := innerR
		if enc.Radius2 != nil && ss.radius != nil {
			if r, ok := ss.radius.mapNumber(evalChannelDatumOrField(row, enc.Radius2, pu.fieldOf(enc.Radius2))); ok {
				rIn = r
			}
		}

		fill, stroke := evalFillStroke(row, enc, ss, mc, true, env)
		op := evalOpacity(row, enc, ss, mc, env)
		sw := evalStrokeWidth(row, enc, ss, mc, defSW, env)

		items = append(items, &scene.Arc{
			X:            cx,
			Y:            cy,
			InnerRadius:  rIn,
			OuterRadius:  rOut,
			StartAngle:   startA,
			EndAngle:     endA,
			PadAngle:     padAngle,
			CornerRadius: cr,
			Fill:         fill,
			Stroke:       stroke,
			StrokeWidth:  sw,
			Opacity:      op,
			Class:        "mark-arc",
			AriaLabel:    buildDatumAriaLabel(row, pu, numLoc, timeLoc),
		})
	}
	return items
}

func renderGeoshapeMarks(pu *preparedUnit, ss *scaleSet, numLoc format.FormatLocale, timeLoc format.TimeFormatLocale, env expr.Env) []scene.Item {
	if ss.proj == nil {
		return nil
	}
	enc := pu.enc
	mc := pu.markCfg
	defSW := 0.5
	if mc.StrokeWidth != nil {
		defSW = *mc.StrokeWidth
	}

	items := make([]scene.Item, 0, len(pu.table))
	for _, row := range pu.table {
		var geomObj any
		if _, isGrat := row["__graticule"]; isGrat {
			geomObj = geo.Graticule(15, 15)
		} else if g, ok := geo.ExtractGeometry(map[string]any(row)); ok {
			geomObj = g
		} else if rawG, ok := row["geometry"]; ok {
			if g, ok2 := geo.ExtractGeometry(rawG); ok2 {
				geomObj = g
			}
		}
		if geomObj == nil {
			continue
		}
		d := ss.proj.PathString(geomObj)
		if d == "" {
			continue
		}
		fill, stroke := evalFillStroke(row, enc, ss, mc, true, env)
		op := evalOpacity(row, enc, ss, mc, env)
		fillOp := evalFillOpacity(row, enc, mc)
		sw := evalStrokeWidth(row, enc, ss, mc, defSW, env)

		items = append(items, &scene.Path{
			D:           d,
			Fill:        fill,
			FillOpacity: fillOp,
			Stroke:      stroke,
			StrokeWidth: sw,
			StrokeDash:  mc.StrokeDash,
			Opacity:     op,
			Class:       "mark-shape",
			AriaLabel:   buildDatumAriaLabel(row, pu, numLoc, timeLoc),
		})
	}
	return items
}

func renderBoxplotMarks(pu *preparedUnit, ss *scaleSet, cfg *spec.Config, env expr.Env) []scene.Item {
	enc := pu.enc
	mc := pu.markCfg

	// Parse extent multiplier (default 1.5 IQR; "min-max" disables outlier clipping).
	iqrMult := 1.5
	minMax := false
	if mc.Extent.Set && !mc.Extent.IsNull() {
		if v, err := mc.Extent.Decode(); err == nil {
			switch x := v.(type) {
			case string:
				if strings.EqualFold(x, "min-max") {
					minMax = true
				}
			case float64:
				if x > 0 {
					iqrMult = x
				}
			}
		}
	}

	var dimCh, valCh *spec.ChannelDef
	var dimScale, valScale *resolvedScale
	if pu.horizontal {
		dimCh, valCh = enc.Y, enc.X
		dimScale, valScale = ss.y, ss.x
	} else {
		dimCh, valCh = enc.X, enc.Y
		dimScale, valScale = ss.x, ss.y
	}
	if valCh == nil || valScale == nil {
		return nil
	}

	// Group rows by category dimension (or single bucket if no discrete dimension).
	type boxGroup struct {
		dimVal any
		rows   data.Table
	}
	var groups []boxGroup
	if dimCh != nil && pu.fieldOf(dimCh) != "" {
		f := pu.fieldOf(dimCh)
		idx := make(map[string]int)
		for _, r := range pu.table {
			dv := r.Value(f)
			k := discreteKey(dv)
			if gi, ok := idx[k]; ok {
				groups[gi].rows = append(groups[gi].rows, r)
			} else {
				idx[k] = len(groups)
				groups = append(groups, boxGroup{dimVal: dv, rows: data.Table{r}})
			}
		}
	} else {
		groups = []boxGroup{{rows: pu.table}}
	}

	valField := pu.fieldOf(valCh)
	var items []scene.Item

	for _, g := range groups {
		vals := g.rows.FloatValues(valField)
		if len(vals) == 0 {
			continue
		}
		slices.Sort(vals)
		q1 := quantileSorted(vals, 0.25)
		med := quantileSorted(vals, 0.50)
		q3 := quantileSorted(vals, 0.75)
		iqr := q3 - q1

		var lowWhisker, highWhisker float64
		var outliers []float64
		if minMax {
			lowWhisker = vals[0]
			highWhisker = vals[len(vals)-1]
		} else {
			lowFence := q1 - iqrMult*iqr
			highFence := q3 + iqrMult*iqr
			lowWhisker = q1
			highWhisker = q3
			for _, v := range vals {
				if v < lowFence || v > highFence {
					outliers = append(outliers, v)
				} else {
					lowWhisker = min(lowWhisker, v)
					highWhisker = max(highWhisker, v)
				}
			}
		}

		center := ss.plotW / 2.0
		boxSize := 16.0
		if pu.horizontal {
			center = ss.plotH / 2.0
		}
		if dimScale != nil && dimCh != nil {
			if c, ok := dimScale.mapPos(g.dimVal); ok {
				center = c
			}
			if dimScale.band != nil {
				boxSize = max(8, min(32, dimScale.band.Bandwidth()*0.55))
			}
		}
		if mc.Size != nil && *mc.Size > 0 {
			boxSize = *mc.Size
		}

		rep := g.rows[0]
		fill, _ := evalFillStroke(rep, enc, ss, mc, true, env)
		if fill == "" {
			fill = cmp.Or(cfg.Bar.Color, cfg.Mark.Color, spec.DefaultMarkColor)
		}
		ruleColor := cmp.Or(cfg.Axis.DomainColor, "#4B5563")

		pLow, _ := valScale.mapPos(lowWhisker)
		pQ1, _ := valScale.mapPos(q1)
		pMed, _ := valScale.mapPos(med)
		pQ3, _ := valScale.mapPos(q3)
		pHigh, _ := valScale.mapPos(highWhisker)

		if pu.horizontal {
			// Whisker rules
			items = append(items,
				&scene.Rule{X: pLow, Y: center, X2: pQ1, Y2: center, Stroke: ruleColor, StrokeWidth: 1.2, Class: "mark-rule"},
				&scene.Rule{X: pQ3, Y: center, X2: pHigh, Y2: center, Stroke: ruleColor, StrokeWidth: 1.2, Class: "mark-rule"},
			)
			// IQR box
			bx := min(pQ1, pQ3)
			bw := max(1, math.Abs(pQ3-pQ1))
			items = append(items, &scene.Rect{
				X: bx, Y: center - boxSize/2, Width: bw, Height: boxSize,
				CornerRadius: 2, Fill: fill, Class: "mark-rect",
			})
			// Median tick
			items = append(items, &scene.Rule{
				X: pMed, Y: center - boxSize/2, X2: pMed, Y2: center + boxSize/2,
				Stroke: "#FFFFFF", StrokeWidth: 1.8, Class: "mark-rule",
			})
			// Outliers
			for _, ov := range outliers {
				if po, ok := valScale.mapPos(ov); ok {
					items = append(items, &scene.Symbol{
						X: po, Y: center, Shape: "circle", Size: 30,
						Stroke: fill, StrokeWidth: 1.5, Class: "mark-symbol",
					})
				}
			}
		} else {
			// Whisker rules
			items = append(items,
				&scene.Rule{X: center, Y: pLow, X2: center, Y2: pQ1, Stroke: ruleColor, StrokeWidth: 1.2, Class: "mark-rule"},
				&scene.Rule{X: center, Y: pQ3, X2: center, Y2: pHigh, Stroke: ruleColor, StrokeWidth: 1.2, Class: "mark-rule"},
			)
			// IQR box
			by := min(pQ1, pQ3)
			bh := max(1, math.Abs(pQ3-pQ1))
			items = append(items, &scene.Rect{
				X: center - boxSize/2, Y: by, Width: boxSize, Height: bh,
				CornerRadius: 2, Fill: fill, Class: "mark-rect",
			})
			// Median tick
			items = append(items, &scene.Rule{
				X: center - boxSize/2, Y: pMed, X2: center + boxSize/2, Y2: pMed,
				Stroke: "#FFFFFF", StrokeWidth: 1.8, Class: "mark-rule",
			})
			// Outliers
			for _, ov := range outliers {
				if po, ok := valScale.mapPos(ov); ok {
					items = append(items, &scene.Symbol{
						X: center, Y: po, Shape: "circle", Size: 30,
						Stroke: fill, StrokeWidth: 1.5, Class: "mark-symbol",
					})
				}
			}
		}
	}
	return items
}

func renderErrorbarMarks(pu *preparedUnit, ss *scaleSet, env expr.Env) []scene.Item {
	enc := pu.enc
	mc := pu.markCfg
	var dimCh, valCh *spec.ChannelDef
	var dimScale, valScale *resolvedScale
	if pu.horizontal {
		dimCh, valCh = enc.Y, enc.X
		dimScale, valScale = ss.y, ss.x
	} else {
		dimCh, valCh = enc.X, enc.Y
		dimScale, valScale = ss.x, ss.y
	}
	if valCh == nil || valScale == nil {
		return nil
	}

	extentKind := "stderr"
	if mc.Extent.Set && !mc.Extent.IsNull() {
		if v, err := mc.Extent.Decode(); err == nil {
			if s, ok := v.(string); ok && s != "" {
				extentKind = strings.ToLower(s)
			}
		}
	}

	groups := groupByDim(pu, dimCh)
	var items []scene.Item
	valField := pu.fieldOf(valCh)
	for _, g := range groups {
		lo, hi, ok := computeErrorExtent(g.rows.FloatValues(valField), extentKind)
		if !ok {
			continue
		}
		c := ss.plotW / 2
		if pu.horizontal {
			c = ss.plotH / 2
		}
		if dimScale != nil && dimCh != nil {
			if pos, ok := dimScale.mapPos(g.dimVal); ok {
				c = pos
			}
		}
		pLo, ok1 := valScale.mapPos(lo)
		pHi, ok2 := valScale.mapPos(hi)
		if !ok1 || !ok2 {
			continue
		}
		_, stroke := evalFillStroke(g.rows[0], enc, ss, mc, false, env)
		if pu.horizontal {
			items = append(items, &scene.Rule{X: pLo, Y: c, X2: pHi, Y2: c, Stroke: stroke, StrokeWidth: 1.5, Class: "mark-rule"})
			if mc.Ticks.Enabled {
				items = append(items,
					&scene.Rule{X: pLo, Y: c - 4, X2: pLo, Y2: c + 4, Stroke: stroke, StrokeWidth: 1.5},
					&scene.Rule{X: pHi, Y: c - 4, X2: pHi, Y2: c + 4, Stroke: stroke, StrokeWidth: 1.5},
				)
			}
		} else {
			items = append(items, &scene.Rule{X: c, Y: pLo, X2: c, Y2: pHi, Stroke: stroke, StrokeWidth: 1.5, Class: "mark-rule"})
			if mc.Ticks.Enabled {
				items = append(items,
					&scene.Rule{X: c - 4, Y: pLo, X2: c + 4, Y2: pLo, Stroke: stroke, StrokeWidth: 1.5},
					&scene.Rule{X: c - 4, Y: pHi, X2: c + 4, Y2: pHi, Stroke: stroke, StrokeWidth: 1.5},
				)
			}
		}
	}
	return items
}

func renderErrorbandMarks(pu *preparedUnit, ss *scaleSet, env expr.Env) []scene.Item {
	enc := pu.enc
	mc := pu.markCfg
	if enc.X == nil || enc.Y == nil || ss.x == nil || ss.y == nil {
		return nil
	}
	extentKind := "stderr"
	if mc.Extent.Set && !mc.Extent.IsNull() {
		if v, err := mc.Extent.Decode(); err == nil {
			if s, ok := v.(string); ok && s != "" {
				extentKind = strings.ToLower(s)
			}
		}
	}
	groups := groupByDim(pu, enc.X)
	slices.SortStableFunc(groups, func(a, b dimGroup) int {
		return data.CompareValues(a.dimVal, b.dimVal)
	})
	pts := make([]scene.AreaPoint, 0, len(groups))
	valField := pu.fieldOf(enc.Y)
	for _, g := range groups {
		lo, hi, ok := computeErrorExtent(g.rows.FloatValues(valField), extentKind)
		if !ok {
			continue
		}
		px, okX := ss.x.mapPos(g.dimVal)
		pLo, ok1 := ss.y.mapPos(lo)
		pHi, ok2 := ss.y.mapPos(hi)
		if !okX || !ok1 || !ok2 {
			continue
		}
		pts = append(pts, scene.AreaPoint{X: px, Y: pHi, X2: px, Y2: pLo})
	}
	if len(pts) == 0 {
		return nil
	}
	fill, _ := evalFillStroke(pu.table[0], enc, ss, mc, true, env)
	op := 0.3
	if mc.Opacity != nil {
		op = *mc.Opacity
	}
	return []scene.Item{&scene.Area{
		Points:      pts,
		Orient:      "vertical",
		Interpolate: mc.Interpolate,
		Fill:        fill,
		FillOpacity: op,
		Class:       "mark-area",
	}}
}

type dimGroup struct {
	dimVal any
	rows   data.Table
}

func groupByDim(pu *preparedUnit, dimCh *spec.ChannelDef) []dimGroup {
	if dimCh == nil || pu.fieldOf(dimCh) == "" {
		if len(pu.table) == 0 {
			return nil
		}
		return []dimGroup{{rows: pu.table}}
	}
	f := pu.fieldOf(dimCh)
	idx := make(map[string]int)
	var groups []dimGroup
	for _, r := range pu.table {
		dv := r.Value(f)
		k := discreteKey(dv)
		if gi, ok := idx[k]; ok {
			groups[gi].rows = append(groups[gi].rows, r)
		} else {
			idx[k] = len(groups)
			groups = append(groups, dimGroup{dimVal: dv, rows: data.Table{r}})
		}
	}
	return groups
}

func computeErrorExtent(vals []float64, kind string) (lo, hi float64, ok bool) {
	if len(vals) == 0 {
		return 0, 0, false
	}
	slices.Sort(vals)
	n := float64(len(vals))
	var sum float64
	for _, v := range vals {
		sum += v
	}
	mean := sum / n
	var sq float64
	for _, v := range vals {
		d := v - mean
		sq += d * d
	}
	sd := 0.0
	if len(vals) > 1 {
		sd = math.Sqrt(sq / (n - 1))
	}
	switch kind {
	case "min-max":
		return vals[0], vals[len(vals)-1], true
	case "iqr":
		return quantileSorted(vals, 0.25), quantileSorted(vals, 0.75), true
	case "stdev":
		return mean - sd, mean + sd, true
	case "ci":
		se := sd / math.Sqrt(n)
		return mean - 1.96*se, mean + 1.96*se, true
	default: // "stderr"
		se := sd / math.Sqrt(n)
		return mean - se, mean + se, true
	}
}

func quantileSorted(sorted []float64, p float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if n == 1 || p <= 0 {
		return sorted[0]
	}
	if p >= 1 {
		return sorted[n-1]
	}
	pos := p * float64(n-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	frac := pos - float64(lo)
	return sorted[lo]*(1-frac) + sorted[hi]*frac
}

// --- Series grouping & row mapping helpers ---

func partitionSeries(pu *preparedUnit) []data.Table {
	enc := pu.enc
	var splitFields []string
	add := func(ch *spec.ChannelDef) {
		if ch != nil {
			if f := pu.fieldOf(ch); f != "" {
				splitFields = append(splitFields, f)
			}
		}
	}
	add(enc.Color)
	add(enc.Fill)
	add(enc.Stroke)
	add(enc.StrokeDash)
	for _, d := range enc.Detail {
		add(d)
	}
	if len(splitFields) == 0 {
		if len(pu.table) == 0 {
			return nil
		}
		return []data.Table{pu.table}
	}

	idx := make(map[string]int)
	var groups []data.Table
	var buf strings.Builder
	for _, r := range pu.table {
		buf.Reset()
		for i, f := range splitFields {
			if i > 0 {
				buf.WriteByte('\x1f')
			}
			buf.WriteString(data.ValueKey(r.Value(f)))
		}
		k := buf.String()
		if gi, ok := idx[k]; ok {
			groups[gi] = append(groups[gi], r)
		} else {
			idx[k] = len(groups)
			groups = append(groups, data.Table{r})
		}
	}
	return groups
}

func sortSeriesRows(rows data.Table, pu *preparedUnit, byY bool) data.Table {
	out := slices.Clone(rows)
	if len(pu.enc.Order) > 0 {
		slices.SortStableFunc(out, func(a, b data.Row) int {
			for _, ord := range pu.enc.Order {
				f := pu.fieldOf(ord)
				if f == "" {
					continue
				}
				c := data.CompareValues(a.Value(f), b.Value(f))
				if ord.Sort != nil && ord.Sort.Order == "descending" {
					c = -c
				}
				if c != 0 {
					return c
				}
			}
			return 0
		})
		return out
	}
	var sortCh *spec.ChannelDef
	if byY {
		sortCh = pu.enc.Y
	} else {
		sortCh = pu.enc.X
	}
	if sortCh == nil {
		return out
	}
	f := pu.fieldOf(sortCh)
	if f == "" {
		return out
	}
	slices.SortStableFunc(out, func(a, b data.Row) int {
		return data.CompareValues(a.Value(f), b.Value(f))
	})
	return out
}

func mapRowXY(row data.Row, pu *preparedUnit, ss *scaleSet) (x, y float64, ok bool) {
	enc := pu.enc
	if enc.X != nil && ss.x != nil {
		px, okX := mapChannelCoord(row, enc.X, pu.fieldOf(enc.X), ss.x)
		if !okX {
			return 0, 0, false
		}
		x = px
	} else {
		x = ss.plotW / 2.0
	}
	if enc.Y != nil && ss.y != nil {
		py, okY := mapChannelCoord(row, enc.Y, pu.fieldOf(enc.Y), ss.y)
		if !okY {
			return 0, 0, false
		}
		y = py
	} else {
		y = ss.plotH / 2.0
	}
	return x, y, true
}

func mapChannelCoord(row data.Row, ch *spec.ChannelDef, field string, rs *resolvedScale) (float64, bool) {
	if ch == nil || rs == nil {
		return 0, false
	}
	if ch.Value.Set && !ch.Value.IsNull() {
		if v, err := ch.Value.Decode(); err == nil {
			if f, ok := data.ToFloat(v); ok {
				return f, true
			}
		}
	}
	val := evalChannelDatumOrField(row, ch, field)
	return rs.mapPos(val)
}

func evalChannelDatumOrField(row data.Row, ch *spec.ChannelDef, resolvedField string) any {
	if ch == nil {
		return nil
	}
	if ch.Datum.Set && !ch.Datum.IsNull() {
		v, _ := ch.Datum.Decode()
		return v
	}
	if resolvedField != "" {
		return row.Value(resolvedField)
	}
	if ch.Field != "" {
		return row.Value(ch.Field)
	}
	return nil
}

// evalFillStroke computes (fill, stroke) CSS strings for a mark datum.
func evalFillStroke(
	row data.Row,
	enc *spec.Encoding,
	ss *scaleSet,
	mc spec.MarkConfig,
	filled bool,
	env expr.Env,
) (fill, stroke string) {
	baseColor := cmp.Or(mc.Color, spec.DefaultMarkColor)
	if enc != nil && enc.Color != nil {
		if c, ok := evalColorChannel(row, enc.Color, ss.color, env); ok {
			baseColor = c
		}
	}

	if filled {
		fill = baseColor
		if mc.Fill.Set {
			if mc.Fill.Null {
				fill = ""
			} else {
				fill = mc.Fill.Value
			}
		}
		if mc.Stroke.Set && !mc.Stroke.Null {
			stroke = mc.Stroke.Value
		}
	} else {
		stroke = baseColor
		if mc.Stroke.Set {
			if mc.Stroke.Null {
				stroke = ""
			} else {
				stroke = mc.Stroke.Value
			}
		}
		if mc.Fill.Set && !mc.Fill.Null {
			fill = mc.Fill.Value
		}
	}

	if enc != nil && enc.Fill != nil {
		if c, ok := evalColorChannel(row, enc.Fill, ss.fill, env); ok {
			fill = c
		}
	}
	if enc != nil && enc.Stroke != nil {
		if c, ok := evalColorChannel(row, enc.Stroke, ss.stroke, env); ok {
			stroke = c
		}
	}
	return fill, stroke
}

func evalColorChannel(row data.Row, ch *spec.ChannelDef, rs *resolvedScale, env expr.Env) (string, bool) {
	if ch == nil {
		return "", false
	}
	for _, cond := range ch.Condition {
		if evalConditionTest(row, cond.Test, env) {
			if cond.Value.Set && !cond.Value.IsNull() {
				if v, err := cond.Value.Decode(); err == nil {
					if s, ok := v.(string); ok {
						return s, true
					}
				}
			}
			if cond.Field != "" && rs != nil {
				if c, ok := rs.mapColor(row.Value(cond.Field)); ok {
					return c, true
				}
			}
		}
	}
	if ch.Value.Set && !ch.Value.IsNull() {
		if v, err := ch.Value.Decode(); err == nil {
			if s, ok := v.(string); ok {
				return s, true
			}
		}
	}
	if rs != nil {
		val := evalChannelDatumOrField(row, ch, ch.Field)
		if c, ok := rs.mapColor(val); ok {
			return c, true
		}
	}
	return "", false
}

func evalOpacity(row data.Row, enc *spec.Encoding, ss *scaleSet, mc spec.MarkConfig, env expr.Env) float64 {
	if enc != nil && enc.Opacity != nil {
		for _, cond := range enc.Opacity.Condition {
			if evalConditionTest(row, cond.Test, env) && cond.Value.Set {
				if v, err := cond.Value.Decode(); err == nil {
					if f, ok := data.ToFloat(v); ok {
						return clampSceneOpacity(f)
					}
				}
			}
		}
		if enc.Opacity.Value.Set {
			if v, err := enc.Opacity.Value.Decode(); err == nil {
				if f, ok := data.ToFloat(v); ok {
					return clampSceneOpacity(f)
				}
			}
		}
		if ss.opacity != nil {
			if f, ok := ss.opacity.mapNumber(evalChannelDatumOrField(row, enc.Opacity, enc.Opacity.Field)); ok {
				return clampSceneOpacity(f)
			}
		}
	}
	if mc.Opacity != nil {
		return clampSceneOpacity(*mc.Opacity)
	}
	return 0 // 0 means default opaque 1.0 in scene IR
}

func evalFillOpacity(row data.Row, enc *spec.Encoding, mc spec.MarkConfig) float64 {
	if enc != nil && enc.FillOpacity != nil && enc.FillOpacity.Value.Set {
		if v, err := enc.FillOpacity.Value.Decode(); err == nil {
			if f, ok := data.ToFloat(v); ok {
				return clampSceneOpacity(f)
			}
		}
	}
	if mc.FillOpacity != nil {
		return clampSceneOpacity(*mc.FillOpacity)
	}
	return 0
}

func clampSceneOpacity(v float64) float64 {
	if v <= 0 {
		return -1 // < 0 means transparent 0.0 in scene IR
	}
	if v >= 1 {
		return 0 // 0 means opaque 1.0
	}
	return v
}

func evalSize(row data.Row, enc *spec.Encoding, ss *scaleSet, defSize float64, env expr.Env) float64 {
	if enc != nil && enc.Size != nil {
		for _, cond := range enc.Size.Condition {
			if evalConditionTest(row, cond.Test, env) && cond.Value.Set {
				if v, err := cond.Value.Decode(); err == nil {
					if f, ok := data.ToFloat(v); ok {
						return f
					}
				}
			}
		}
		if enc.Size.Value.Set {
			if v, err := enc.Size.Value.Decode(); err == nil {
				if f, ok := data.ToFloat(v); ok {
					return f
				}
			}
		}
		if ss.size != nil {
			if f, ok := ss.size.mapNumber(evalChannelDatumOrField(row, enc.Size, enc.Size.Field)); ok {
				return f
			}
		}
	}
	return defSize
}

func evalShape(row data.Row, enc *spec.Encoding, ss *scaleSet, defShape string) string {
	if enc != nil && enc.Shape != nil {
		if enc.Shape.Value.Set {
			if v, err := enc.Shape.Value.Decode(); err == nil {
				if s, ok := v.(string); ok && s != "" {
					return s
				}
			}
		}
		if ss.shape != nil {
			if sh, ok := ss.shape.mapShape(evalChannelDatumOrField(row, enc.Shape, enc.Shape.Field)); ok {
				return sh
			}
		}
	}
	return defShape
}

func evalStrokeWidth(row data.Row, enc *spec.Encoding, ss *scaleSet, mc spec.MarkConfig, defSW float64, env expr.Env) float64 {
	if enc != nil && enc.StrokeWidth != nil {
		if enc.StrokeWidth.Value.Set {
			if v, err := enc.StrokeWidth.Value.Decode(); err == nil {
				if f, ok := data.ToFloat(v); ok {
					return f
				}
			}
		}
		if ss.strokeWidth != nil {
			if f, ok := ss.strokeWidth.mapNumber(evalChannelDatumOrField(row, enc.StrokeWidth, enc.StrokeWidth.Field)); ok {
				return f
			}
		}
	}
	if mc.StrokeWidth != nil {
		return *mc.StrokeWidth
	}
	return defSW
}

func evalConditionTest(row data.Row, test spec.AnyValue, env expr.Env) bool {
	if !test.Set || test.IsNull() {
		return false
	}
	f, err := buildFilterStep(test, env)
	if err != nil {
		return false
	}
	out, err := f.Apply(data.Table{row})
	return err == nil && len(out) > 0
}
