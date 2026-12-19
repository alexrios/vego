package layout

import (
	"cmp"
	"encoding/json/jsontext"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/alexrios/vego/internal/data"
	"github.com/alexrios/vego/internal/expr"
	"github.com/alexrios/vego/internal/fonts"
	"github.com/alexrios/vego/internal/format"
	"github.com/alexrios/vego/internal/geo"
	"github.com/alexrios/vego/internal/scene"
	"github.com/alexrios/vego/internal/spec"
)

// compiler holds immutable compilation context and deterministic gradient counter.
type compiler struct {
	cfg            *spec.Config
	datasets       map[string]jsontext.Value
	fonts          *fonts.Registry
	numLoc         format.FormatLocale
	timeLoc        format.TimeFormatLocale
	env            expr.Env
	gradSeq        int
	sceneGradients []scene.LinearGradient
}

// viewBox is the laid-out result of compiling any Vega-Lite view node.
type viewBox struct {
	group  *scene.Group
	width  float64
	height float64
	plotX  float64
	plotY  float64
	plotW  float64
	plotH  float64
}

func (c *compiler) compileView(s *spec.Spec, inheritedEnc *spec.Encoding, inheritedData data.Table, isRoot bool) (*viewBox, error) {
	if s == nil {
		return nil, fmt.Errorf("vego: nil spec node")
	}

	// Load & transform data at this composition level to share with children.
	curData := inheritedData
	if s.Data != nil {
		loaded, err := loadData(s.Data, c.datasets, inheritedData, c.timeLoc)
		if err != nil {
			return nil, err
		}
		curData = loaded
	}
	if len(s.Transform) > 0 && (len(s.Layer) > 0 || len(s.HConcat) > 0 || len(s.VConcat) > 0 || len(s.Concat) > 0 || s.Facet != nil || s.Repeat != nil || s.Spec != nil) {
		var err error
		curData, err = applyTransforms(curData, s.Transform, c.datasets, c.env)
		if err != nil {
			return nil, err
		}
	}

	var vb *viewBox
	var err error

	switch {
	case s.Repeat != nil && s.Spec != nil:
		vb, err = c.compileRepeat(s, inheritedEnc, curData)
	case s.Facet != nil && s.Spec != nil:
		vb, err = c.compileFacet(s, inheritedEnc, curData)
	case hasShorthandFacet(s):
		vb, err = c.compileShorthandFacet(s, inheritedEnc, curData)
	case len(s.HConcat) > 0:
		vb, err = c.compileConcat(s.HConcat, len(s.HConcat), c.concatSpacing(s.Spacing, c.cfg.HConcat.Spacing), inheritedEnc, curData)
	case len(s.VConcat) > 0:
		vb, err = c.compileConcat(s.VConcat, 1, c.concatSpacing(s.Spacing, c.cfg.VConcat.Spacing), inheritedEnc, curData)
	case len(s.Concat) > 0:
		cols := s.Columns
		if cols <= 0 && c.cfg.Concat.Columns != nil {
			cols = *c.cfg.Concat.Columns
		}
		if cols <= 0 {
			cols = len(s.Concat)
		}
		vb, err = c.compileConcat(s.Concat, cols, c.concatSpacing(s.Spacing, c.cfg.Concat.Spacing), inheritedEnc, curData)
	case len(s.Layer) > 0:
		vb, err = c.compileLayer(s, inheritedEnc, curData)
	default:
		vb, err = c.compileSingleUnit(s, inheritedEnc, curData)
	}
	if err != nil {
		return nil, err
	}

	// Attach sub-view title (root title is attached at the top scene level).
	if !isRoot && s.Title != nil && !s.Title.Null && (len(s.Title.Text) > 0 || len(s.Title.Subtitle) > 0) {
		vb = c.wrapWithTitle(vb, s.Title)
	}
	return vb, nil
}

func (c *compiler) concatSpacing(specSpacing, cfgSpacing *float64) float64 {
	if specSpacing != nil {
		return *specSpacing
	}
	if cfgSpacing != nil {
		return *cfgSpacing
	}
	return 20.0
}

func (c *compiler) wrapWithTitle(vb *viewBox, t *spec.Title) *viewBox {
	tl := buildTitleGroup(t, c.cfg, c.fonts, vb.width)
	if tl == nil {
		return vb
	}
	totalW := max(vb.width, tl.width)
	totalH := tl.height + tl.offset + vb.height
	root := &scene.Group{Width: totalW, Height: totalH}
	if tl.orient == "bottom" {
		vb.group.X = 0
		vb.group.Y = 0
		tl.group.X = 0
		tl.group.Y = vb.height + tl.offset
		root.Items = append(root.Items, vb.group, tl.group)
		return &viewBox{group: root, width: totalW, height: totalH, plotX: vb.plotX, plotY: vb.plotY, plotW: vb.plotW, plotH: vb.plotH}
	}
	tl.group.X = 0
	tl.group.Y = 0
	vb.group.X = 0
	vb.group.Y = tl.height + tl.offset
	root.Items = append(root.Items, tl.group, vb.group)
	return &viewBox{group: root, width: totalW, height: totalH, plotX: vb.plotX, plotY: vb.plotY + tl.height + tl.offset, plotW: vb.plotW, plotH: vb.plotH}
}

func (c *compiler) compileSingleUnit(s *spec.Spec, inheritedEnc *spec.Encoding, inheritedData data.Table) (*viewBox, error) {
	pu, err := prepareUnit(s, inheritedEnc, inheritedData, c.datasets, c.cfg, c.env)
	if err != nil {
		return nil, err
	}
	return c.layoutUnitGroup(s, []*preparedUnit{pu}, nil, true, true, true)
}

func (c *compiler) compileLayer(s *spec.Spec, inheritedEnc *spec.Encoding, inheritedData data.Table) (*viewBox, error) {
	parentEnc := mergeEncodings(inheritedEnc, s.Encoding)
	units := make([]*preparedUnit, 0, len(s.Layer))
	for i, child := range s.Layer {
		if len(child.Layer) > 0 {
			// Flatten nested layer recursively.
			subEnc := mergeEncodings(parentEnc, child.Encoding)
			subData := inheritedData
			if child.Data != nil {
				var err error
				subData, err = loadData(child.Data, c.datasets, inheritedData, c.timeLoc)
				if err != nil {
					return nil, fmt.Errorf("layer[%d]: %w", i, err)
				}
			}
			for j, grand := range child.Layer {
				pu, err := prepareUnit(grand, subEnc, subData, c.datasets, c.cfg, c.env)
				if err != nil {
					return nil, fmt.Errorf("layer[%d].layer[%d]: %w", i, j, err)
				}
				units = append(units, pu)
			}
			continue
		}
		pu, err := prepareUnit(child, parentEnc, inheritedData, c.datasets, c.cfg, c.env)
		if err != nil {
			return nil, fmt.Errorf("layer[%d]: %w", i, err)
		}
		units = append(units, pu)
	}
	return c.layoutUnitGroup(s, units, nil, true, true, true)
}

// sharedPanelScales holds precomputed facet-wide scales.
type sharedPanelScales struct {
	x           *resolvedScale
	y           *resolvedScale
	xOffset     *resolvedScale
	yOffset     *resolvedScale
	color       *resolvedScale
	fill        *resolvedScale
	stroke      *resolvedScale
	size        *resolvedScale
	shape       *resolvedScale
	opacity     *resolvedScale
	strokeWidth *resolvedScale
}

// layoutUnitGroup compiles scales, projection, axes, legends, and marks for 1..N layered units.
func (c *compiler) layoutUnitGroup(
	host *spec.Spec,
	units []*preparedUnit,
	shared *sharedPanelScales,
	showXAxis, showYAxis, showLegends bool,
) (*viewBox, error) {
	// Determine plot dimensions.
	plotW, plotH := c.resolvePlotSize(host, units)

	// Build scales (or reuse shared facet scales).
	ss, err := c.buildScaleSet(host, units, plotW, plotH, shared)
	if err != nil {
		return nil, err
	}

	// Render marks in plot coordinates [0..plotW, 0..plotH].
	var markItems []scene.Item
	clipMarks := false
	for _, u := range units {
		if u.markCfg.Clip != nil && *u.markCfg.Clip {
			clipMarks = true
		}
		markItems = append(markItems, renderUnitMarks(u, ss, c.cfg, c.numLoc, c.timeLoc, c.env)...)
	}

	// Determine whether this view uses Cartesian axes (skip for pure polar arc or pure geo views).
	hasCartesianX := ss.x != nil && !isPurePolarOrGeo(units)
	hasCartesianY := ss.y != nil && !isPurePolarOrGeo(units)

	var xAxis, yAxis *axisLayout
	if hasCartesianX {
		fullX := buildAxis("x", ss.x, plotW, plotH, c.cfg, c.fonts, c.numLoc, c.timeLoc, c.env)
		if showXAxis {
			xAxis = fullX
		} else if fullX != nil && len(fullX.gridItems) > 0 {
			xAxis = &axisLayout{orient: fullX.orient, gridItems: fullX.gridItems}
		}
	}
	if hasCartesianY {
		fullY := buildAxis("y", ss.y, plotW, plotH, c.cfg, c.fonts, c.numLoc, c.timeLoc, c.env)
		if showYAxis {
			yAxis = fullY
		} else if fullY != nil && len(fullY.gridItems) > 0 {
			yAxis = &axisLayout{orient: fullY.orient, gridItems: fullY.gridItems}
		}
	}

	// Build legends (deduplicated by field+channel).
	var legends []*legendLayout
	if showLegends {
		legends = c.collectLegends(ss)
	}

	// Measure exact margins around the plot [0..plotW, 0..plotH].
	var leftM, rightM, topM, bottomM float64
	if xAxis != nil {
		switch xAxis.orient {
		case "top":
			topM = max(topM, xAxis.extent)
		default:
			bottomM = max(bottomM, xAxis.extent)
		}
		leftM = max(leftM, xAxis.overhangStart)
		rightM = max(rightM, xAxis.overhangEnd)
	}
	if yAxis != nil {
		switch yAxis.orient {
		case "right":
			rightM = max(rightM, yAxis.extent)
		default:
			leftM = max(leftM, yAxis.extent)
		}
		topM = max(topM, yAxis.overhangStart)
		bottomM = max(bottomM, yAxis.overhangEnd)
	}

	// Expand margins for unclipped direct text labels extending outside the plot rectangle.
	if !clipMarks {
		lOver, rOver, tOver, bOver := c.measureMarkTextOverhang(markItems, plotW, plotH)
		leftM = max(leftM, lOver)
		rightM = max(rightM, rOver)
		topM = max(topM, tOver)
		bottomM = max(bottomM, bOver)
	}

	// Handle autosize: "fit" / "fit-x" / "fit-y" when explicit width/height are specified.
	autosizeType := "pad"
	if host.Autosize != nil && host.Autosize.Set && host.Autosize.Type != "" {
		autosizeType = host.Autosize.Type
	} else if c.cfg.Autosize != nil && c.cfg.Autosize.Type != "" {
		autosizeType = c.cfg.Autosize.Type
	}
	if shared == nil && (autosizeType == "fit" || autosizeType == "fit-x" || autosizeType == "fit-y") {
		legW, legH := sumLegendSpace(legends)
		newPlotW, newPlotH := plotW, plotH
		changed := false
		if (autosizeType == "fit" || autosizeType == "fit-x") && host.Width != nil && host.Width.Set && host.Width.Value > 0 {
			fitW := max(40, host.Width.Value-leftM-rightM-legW)
			if math.Abs(fitW-plotW) > 1 {
				newPlotW = fitW
				changed = true
			}
		}
		if (autosizeType == "fit" || autosizeType == "fit-y") && host.Height != nil && host.Height.Set && host.Height.Value > 0 {
			fitH := max(40, host.Height.Value-topM-bottomM-legH)
			if math.Abs(fitH-plotH) > 1 {
				newPlotH = fitH
				changed = true
			}
		}
		if changed {
			plotW, plotH = newPlotW, newPlotH
			ss, err = c.buildScaleSet(host, units, plotW, plotH, nil)
			if err != nil {
				return nil, err
			}
			markItems = markItems[:0]
			for _, u := range units {
				markItems = append(markItems, renderUnitMarks(u, ss, c.cfg, c.numLoc, c.timeLoc, c.env)...)
			}
			if showXAxis && hasCartesianX {
				xAxis = buildAxis("x", ss.x, plotW, plotH, c.cfg, c.fonts, c.numLoc, c.timeLoc, c.env)
			}
			if showYAxis && hasCartesianY {
				yAxis = buildAxis("y", ss.y, plotW, plotH, c.cfg, c.fonts, c.numLoc, c.timeLoc, c.env)
			}
		}
	}

	// Arrange legends around the chart area.
	var rightLegW, leftLegW, topLegH, bottomLegH float64
	var rightLegH, leftLegH, topLegW, bottomLegW float64
	for _, lg := range legends {
		switch lg.orient {
		case "left":
			leftLegW = max(leftLegW, lg.width+lg.offset)
			leftLegH += lg.height + 10
		case "top":
			topLegH += lg.height + lg.offset
			topLegW = max(topLegW, lg.width)
		case "bottom":
			bottomLegH += lg.height + lg.offset
			bottomLegW = max(bottomLegW, lg.width)
		default: // "right"
			rightLegW = max(rightLegW, lg.width+lg.offset)
			rightLegH += lg.height + 10
		}
	}

	plotX := leftLegW + leftM
	plotY := topLegH + topM
	totalW := max(plotX+plotW+rightM+rightLegW, max(topLegW, bottomLegW))
	totalH := max(plotY+plotH+bottomM+bottomLegH, max(plotY+rightLegH, plotY+leftLegH))

	// Assemble scene group.
	root := &scene.Group{Width: totalW, Height: totalH, Class: "view-container"}

	plotGroup := &scene.Group{
		X:      plotX,
		Y:      plotY,
		Width:  plotW,
		Height: plotH,
		Role:   "frame",
		Class:  "plot-frame",
	}
	if c.cfg.View.Fill.Set && !c.cfg.View.Fill.Null && c.cfg.View.Fill.Value != "" && c.cfg.View.Fill.Value != "transparent" {
		plotGroup.Fill = c.cfg.View.Fill.Value
	}
	if c.cfg.View.Stroke.Set && !c.cfg.View.Stroke.Null && c.cfg.View.Stroke.Value != "" && c.cfg.View.Stroke.Value != "transparent" {
		plotGroup.Stroke = c.cfg.View.Stroke.Value
		if c.cfg.View.StrokeWidth != nil {
			plotGroup.StrokeWidth = *c.cfg.View.StrokeWidth
		} else {
			plotGroup.StrokeWidth = 1
		}
	}

	// 1. Gridlines behind marks.
	if xAxis != nil && len(xAxis.gridItems) > 0 {
		plotGroup.Items = append(plotGroup.Items, xAxis.gridItems...)
	}
	if yAxis != nil && len(yAxis.gridItems) > 0 {
		plotGroup.Items = append(plotGroup.Items, yAxis.gridItems...)
	}

	// 2. Marks (optionally clipped to plot frame).
	marksGroup := &scene.Group{
		Width:  plotW,
		Height: plotH,
		Clip:   clipMarks,
		Role:   "mark",
		Class:  "role-mark",
		Items:  markItems,
	}
	plotGroup.Items = append(plotGroup.Items, marksGroup)

	// 3. Axes on top of gridlines.
	if xAxis != nil && xAxis.group != nil {
		plotGroup.Items = append(plotGroup.Items, xAxis.group)
	}
	if yAxis != nil && yAxis.group != nil {
		plotGroup.Items = append(plotGroup.Items, yAxis.group)
	}

	root.Items = append(root.Items, plotGroup)

	// 4. Legends placed outside the plot + axes.
	curRightY := plotY
	curLeftY := plotY
	curTopY := 0.0
	curBottomY := plotY + plotH + bottomM + 8
	for _, lg := range legends {
		switch lg.orient {
		case "left":
			lg.group.X = 0
			lg.group.Y = curLeftY
			curLeftY += lg.height + 10
		case "top":
			lg.group.X = plotX
			lg.group.Y = curTopY
			curTopY += lg.height + lg.offset
		case "bottom":
			lg.group.X = plotX
			lg.group.Y = curBottomY
			curBottomY += lg.height + lg.offset
		default:
			lg.group.X = plotX + plotW + rightM + lg.offset
			lg.group.Y = curRightY
			curRightY += lg.height + 10
		}
		root.Items = append(root.Items, lg.group)
	}

	return &viewBox{
		group:  root,
		width:  totalW,
		height: totalH,
		plotX:  plotX,
		plotY:  plotY,
		plotW:  plotW,
		plotH:  plotH,
	}, nil
}

func (c *compiler) resolvePlotSize(host *spec.Spec, units []*preparedUnit) (float64, float64) {
	cw := spec.DefaultContinuousWidth
	ch := spec.DefaultContinuousHeight
	step := spec.DefaultViewStep
	if c.cfg.View.ContinuousWidth != nil && *c.cfg.View.ContinuousWidth > 0 {
		cw = *c.cfg.View.ContinuousWidth
	}
	if c.cfg.View.ContinuousHeight != nil && *c.cfg.View.ContinuousHeight > 0 {
		ch = *c.cfg.View.ContinuousHeight
	}
	if c.cfg.View.Step != nil && *c.cfg.View.Step > 0 {
		step = *c.cfg.View.Step
	}

	xCount, xDiscrete := discreteChannelCount(units, "x")
	yCount, yDiscrete := discreteChannelCount(units, "y")

	var w, h float64
	if host.Width != nil && host.Width.Set {
		switch {
		case host.Width.HasStep:
			w = host.Width.Step * float64(max(1, xCount))
		case host.Width.Value > 0:
			w = host.Width.Value
		default:
			w = cw
		}
	} else if xDiscrete && xCount > 0 {
		s := step
		if c.cfg.View.DiscreteWidth != nil && c.cfg.View.DiscreteWidth.Set {
			if c.cfg.View.DiscreteWidth.HasStep && c.cfg.View.DiscreteWidth.Step > 0 {
				s = c.cfg.View.DiscreteWidth.Step
			} else if c.cfg.View.DiscreteWidth.Value > 0 {
				w = c.cfg.View.DiscreteWidth.Value
			}
		}
		if w == 0 {
			w = max(s*float64(xCount), 80)
		}
	} else {
		w = cw
	}

	if host.Height != nil && host.Height.Set {
		switch {
		case host.Height.HasStep:
			h = host.Height.Step * float64(max(1, yCount))
		case host.Height.Value > 0:
			h = host.Height.Value
		default:
			h = ch
		}
	} else if yDiscrete && yCount > 0 {
		s := step
		if c.cfg.View.DiscreteHeight != nil && c.cfg.View.DiscreteHeight.Set {
			if c.cfg.View.DiscreteHeight.HasStep && c.cfg.View.DiscreteHeight.Step > 0 {
				s = c.cfg.View.DiscreteHeight.Step
			} else if c.cfg.View.DiscreteHeight.Value > 0 {
				h = c.cfg.View.DiscreteHeight.Value
			}
		}
		if h == 0 {
			h = max(s*float64(yCount), 80)
		}
	} else {
		h = ch
	}

	return w, h
}

func discreteChannelCount(units []*preparedUnit, channel string) (int, bool) {
	bindings := channelBindingsFor(units, channel)
	if len(bindings) == 0 {
		return 0, false
	}
	isDisc := false
	seen := make(map[string]struct{})
	for _, b := range bindings {
		if b.dataType == "nominal" || b.dataType == "ordinal" {
			isDisc = true
		}
		if b.ch.Scale != nil && b.ch.Scale.Domain.Set {
			if v, err := b.ch.Scale.Domain.Decode(); err == nil {
				if arr, ok := v.([]any); ok {
					for _, elem := range arr {
						seen[discreteKey(elem)] = struct{}{}
					}
					continue
				}
			}
		}
		f := b.unit.fieldOf(b.ch)
		if f == "" {
			continue
		}
		for _, r := range b.unit.table {
			if v, ok := r.Get(f); ok && v != nil {
				seen[discreteKey(v)] = struct{}{}
			}
		}
	}
	return len(seen), isDisc
}

func (c *compiler) buildScaleSet(
	host *spec.Spec,
	units []*preparedUnit,
	plotW, plotH float64,
	shared *sharedPanelScales,
) (*scaleSet, error) {
	ss := &scaleSet{plotW: plotW, plotH: plotH}
	var err error

	if shared != nil && shared.x != nil {
		ss.x = shared.x
	} else {
		ss.x, err = buildPosScale("x", units, [2]float64{0, plotW}, c.cfg)
		if err != nil {
			return nil, err
		}
	}

	if shared != nil && shared.y != nil {
		ss.y = shared.y
	} else {
		// In SVG/screen coordinates, discrete Y bands flow top-to-bottom [0, plotH],
		// while quantitative/temporal Y flows bottom-to-top [plotH, 0].
		yRange := [2]float64{plotH, 0}
		if yBindings := channelBindingsFor(units, "y"); len(yBindings) > 0 {
			dt := yBindings[0].dataType
			if (dt == "nominal" || dt == "ordinal") && (yBindings[0].ch.Bin == nil || !yBindings[0].ch.Bin.Enabled) {
				yRange = [2]float64{0, plotH}
			}
		}
		ss.y, err = buildPosScale("y", units, yRange, c.cfg)
		if err != nil {
			return nil, err
		}
	}

	if shared != nil && shared.xOffset != nil {
		ss.xOffset = shared.xOffset
	} else if ss.x != nil && ss.x.band != nil {
		ss.xOffset, err = buildPosScale("xOffset", units, [2]float64{0, ss.x.band.Bandwidth()}, c.cfg)
		if err != nil {
			return nil, err
		}
	}
	if shared != nil && shared.yOffset != nil {
		ss.yOffset = shared.yOffset
	} else if ss.y != nil && ss.y.band != nil {
		ss.yOffset, err = buildPosScale("yOffset", units, [2]float64{0, ss.y.band.Bandwidth()}, c.cfg)
		if err != nil {
			return nil, err
		}
	}

	// Polar scales.
	ss.theta, err = buildNumericChannelScale("theta", units, [2]float64{0, 2 * math.Pi}, true, c.cfg)
	if err != nil {
		return nil, err
	}
	ss.radius, err = buildNumericChannelScale("radius", units, [2]float64{0, min(plotW, plotH) / 2.0 * 0.85}, true, c.cfg)
	if err != nil {
		return nil, err
	}

	// Color / fill / stroke scales.
	if shared != nil && shared.color != nil {
		ss.color = shared.color
	} else {
		ss.color, err = buildColorScale("color", units, c.cfg)
		if err != nil {
			return nil, err
		}
	}
	if shared != nil && shared.fill != nil {
		ss.fill = shared.fill
	} else {
		ss.fill, err = buildColorScale("fill", units, c.cfg)
		if err != nil {
			return nil, err
		}
	}
	if shared != nil && shared.stroke != nil {
		ss.stroke = shared.stroke
	} else {
		ss.stroke, err = buildColorScale("stroke", units, c.cfg)
		if err != nil {
			return nil, err
		}
	}

	// Size / opacity / strokeWidth / shape scales.
	minSz, maxSz := 9.0, 361.0
	if c.cfg.Scale.MinSize != nil {
		minSz = *c.cfg.Scale.MinSize
	}
	if c.cfg.Scale.MaxSize != nil {
		maxSz = *c.cfg.Scale.MaxSize
	}
	if shared != nil && shared.size != nil {
		ss.size = shared.size
	} else {
		ss.size, err = buildNumericChannelScale("size", units, [2]float64{minSz, maxSz}, true, c.cfg)
		if err != nil {
			return nil, err
		}
	}

	minOp, maxOp := 0.3, 0.8
	if c.cfg.Scale.MinOpacity != nil {
		minOp = *c.cfg.Scale.MinOpacity
	}
	if c.cfg.Scale.MaxOpacity != nil {
		maxOp = *c.cfg.Scale.MaxOpacity
	}
	if shared != nil && shared.opacity != nil {
		ss.opacity = shared.opacity
	} else {
		ss.opacity, err = buildNumericChannelScale("opacity", units, [2]float64{minOp, maxOp}, false, c.cfg)
		if err != nil {
			return nil, err
		}
	}

	minSW, maxSW := 1.0, 4.0
	if c.cfg.Scale.MinStrokeWidth != nil {
		minSW = *c.cfg.Scale.MinStrokeWidth
	}
	if c.cfg.Scale.MaxStrokeWidth != nil {
		maxSW = *c.cfg.Scale.MaxStrokeWidth
	}
	if shared != nil && shared.strokeWidth != nil {
		ss.strokeWidth = shared.strokeWidth
	} else {
		ss.strokeWidth, err = buildNumericChannelScale("strokeWidth", units, [2]float64{minSW, maxSW}, false, c.cfg)
		if err != nil {
			return nil, err
		}
	}

	if shared != nil && shared.shape != nil {
		ss.shape = shared.shape
	} else {
		ss.shape, err = buildShapeScale(units, c.cfg)
		if err != nil {
			return nil, err
		}
	}

	// Geographic projection if any unit uses geoshape, longitude/latitude, or host specifies projection.
	projSpec := host.Projection
	needsGeo := projSpec != nil
	for _, u := range units {
		if u.spec.Projection != nil && projSpec == nil {
			projSpec = u.spec.Projection
		}
		if u.markType == "geoshape" || (u.enc != nil && u.enc.Longitude != nil && u.enc.Latitude != nil) {
			needsGeo = true
		}
	}
	if needsGeo {
		proj, err := buildProjection(projSpec, units, plotW, plotH)
		if err != nil {
			return nil, err
		}
		ss.proj = proj
	}

	return ss, nil
}

func buildProjection(ps *spec.Projection, units []*preparedUnit, plotW, plotH float64) (*geo.Projection, error) {
	projType := "equalEarth"
	if ps != nil && ps.Type != "" {
		projType = ps.Type
	}
	p, err := geo.NewProjection(projType)
	if err != nil {
		return nil, err
	}

	explicitScale := false
	explicitTranslate := false
	if ps != nil {
		if len(ps.Center) >= 2 {
			p.Center(ps.Center[0], ps.Center[1])
		}
		if len(ps.Rotate) >= 2 {
			gamma := 0.0
			if len(ps.Rotate) >= 3 {
				gamma = ps.Rotate[2]
			}
			p.Rotate(ps.Rotate[0], ps.Rotate[1], gamma)
		}
		if len(ps.Parallels) >= 2 {
			p.Parallels(ps.Parallels[0], ps.Parallels[1])
		}
		if ps.ClipAngle != nil {
			p.ClipAngle(*ps.ClipAngle)
		}
		if len(ps.ClipExtent) == 2 && len(ps.ClipExtent[0]) == 2 && len(ps.ClipExtent[1]) == 2 {
			p.ClipExtent(ps.ClipExtent[0][0], ps.ClipExtent[0][1], ps.ClipExtent[1][0], ps.ClipExtent[1][1])
		}
		if ps.Precision != nil {
			p.Precision(*ps.Precision)
		}
		if ps.ReflectX != nil {
			p.ReflectX(*ps.ReflectX)
		}
		if ps.ReflectY != nil {
			p.ReflectY(*ps.ReflectY)
		}
		if ps.PointRadius != nil {
			p.PointRadius(*ps.PointRadius)
		}
		if ps.Scale != nil {
			p.Scale(*ps.Scale)
			explicitScale = true
		}
		if len(ps.Translate) >= 2 {
			p.Translate(ps.Translate[0], ps.Translate[1])
			explicitTranslate = true
		}
	}

	if !explicitScale && !explicitTranslate {
		// Auto-fit projection to the union of all geoshape geometries and lon/lat points across layers.
		fc := &geo.FeatureCollection{Type: "FeatureCollection"}
		for _, u := range units {
			if u.markType == "geoshape" {
				for _, r := range u.table {
					if g, ok := geo.ExtractGeometry(map[string]any(r)); ok {
						fc.Features = append(fc.Features, &geo.Feature{Type: "Feature", Geometry: g})
					} else if rawG, ok := r["geometry"]; ok {
						if g, ok2 := geo.ExtractGeometry(rawG); ok2 {
							fc.Features = append(fc.Features, &geo.Feature{Type: "Feature", Geometry: g})
						}
					}
				}
			}
			if u.enc != nil && u.enc.Longitude != nil && u.enc.Latitude != nil {
				lonF := u.fieldOf(u.enc.Longitude)
				latF := u.fieldOf(u.enc.Latitude)
				for _, r := range u.table {
					lon, ok1 := data.ToFloat(evalChannelDatumOrField(r, u.enc.Longitude, lonF))
					lat, ok2 := data.ToFloat(evalChannelDatumOrField(r, u.enc.Latitude, latF))
					if ok1 && ok2 {
						fc.Features = append(fc.Features, &geo.Feature{
							Type:     "Feature",
							Geometry: &geo.Geometry{Type: "Point", Point: [2]float64{lon, lat}},
						})
					}
				}
			}
		}
		if len(fc.Features) > 0 {
			pad := 6.0
			p.FitExtent([2][2]float64{{pad, pad}, {max(pad+10, plotW-pad), max(pad+10, plotH-pad)}}, fc)
		} else {
			p.Translate(plotW/2, plotH/2)
		}
	}
	return p, nil
}

func isPurePolarOrGeo(units []*preparedUnit) bool {
	if len(units) == 0 {
		return false
	}
	for _, u := range units {
		if u.enc != nil && (u.enc.X != nil || u.enc.Y != nil) {
			return false
		}
	}
	return true
}

func (c *compiler) collectLegends(ss *scaleSet) []*legendLayout {
	var out []*legendLayout
	seen := make(map[string]struct{})
	for _, rs := range []*resolvedScale{ss.color, ss.fill, ss.stroke, ss.shape, ss.size} {
		if rs == nil || rs.primaryCh == nil || rs.primaryCh.LegendNull {
			continue
		}
		key := rs.channel + "|" + rs.primaryCh.Field
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		if lg := buildLegend(rs, c.cfg, c.fonts, c.numLoc, c.timeLoc, &c.gradSeq, &c.sceneGradients); lg != nil {
			out = append(out, lg)
		}
	}
	return out
}

func sumLegendSpace(legends []*legendLayout) (w, h float64) {
	for _, lg := range legends {
		switch lg.orient {
		case "left", "right":
			w = max(w, lg.width+lg.offset)
		case "top", "bottom":
			h += lg.height + lg.offset
		}
	}
	return w, h
}

func (c *compiler) measureMarkTextOverhang(items []scene.Item, plotW, plotH float64) (left, right, top, bottom float64) {
	for _, it := range items {
		if sym, ok := it.(*scene.Symbol); ok {
			r := math.Sqrt(sym.EffectiveSize()) / 2.0
			if sym.X-r < 0 {
				left = max(left, r-sym.X+2)
			}
			if sym.X+r > plotW {
				right = max(right, sym.X+r-plotW+2)
			}
			if sym.Y-r < 0 {
				top = max(top, r-sym.Y+2)
			}
			if sym.Y+r > plotH {
				bottom = max(bottom, sym.Y+r-plotH+2)
			}
			continue
		}
		txt, ok := it.(*scene.Text)
		if !ok {
			continue
		}
		lines := txt.EffectiveLines()
		if len(lines) == 0 {
			continue
		}
		fs := txt.EffectiveFontSize()
		lh := txt.EffectiveLineHeight()
		totalH := fs + lh*float64(len(lines)-1)
		italic := strings.EqualFold(txt.FontStyle, "italic")
		maxW := 0.0
		for _, line := range lines {
			w := c.fonts.MeasureWidth(txt.Font, txt.FontWeight, italic, fs, line)
			maxW = max(maxW, w)
		}
		if txt.Limit > 0 && maxW > txt.Limit {
			maxW = txt.Limit
		}
		ax, ay := txt.AnchorPoint()
		x1 := ax + txt.DX
		switch txt.Align {
		case "center":
			x1 -= maxW / 2
		case "right":
			x1 -= maxW
		}
		x2 := x1 + maxW
		y1 := ay + txt.DY - totalH/2
		y2 := ay + txt.DY + totalH/2
		if x1 < 0 {
			left = max(left, -x1+4)
		}
		if x2 > plotW {
			right = max(right, x2-plotW+4)
		}
		if y1 < 0 {
			top = max(top, -y1+4)
		}
		if y2 > plotH {
			bottom = max(bottom, y2-plotH+4)
		}
	}
	return left, right, top, bottom
}

// --- Compositions: concat, facet, repeat ---

func (c *compiler) compileConcat(
	children []*spec.Spec,
	columns int,
	spacing float64,
	inheritedEnc *spec.Encoding,
	inheritedData data.Table,
) (*viewBox, error) {
	if len(children) == 0 {
		return &viewBox{group: &scene.Group{}}, nil
	}
	if columns <= 0 {
		columns = len(children)
	}
	boxes := make([]*viewBox, len(children))
	for i, child := range children {
		vb, err := c.compileView(child, inheritedEnc, inheritedData, false)
		if err != nil {
			return nil, fmt.Errorf("concat[%d]: %w", i, err)
		}
		boxes[i] = vb
	}

	nRows := (len(boxes) + columns - 1) / columns
	colWidths := make([]float64, columns)
	rowHeights := make([]float64, nRows)
	for i, b := range boxes {
		r := i / columns
		col := i % columns
		colWidths[col] = max(colWidths[col], b.width)
		rowHeights[r] = max(rowHeights[r], b.height)
	}

	colX := make([]float64, columns)
	curX := 0.0
	for col := range columns {
		colX[col] = curX
		curX += colWidths[col]
		if col < columns-1 {
			curX += spacing
		}
	}
	rowY := make([]float64, nRows)
	curY := 0.0
	for r := range nRows {
		rowY[r] = curY
		curY += rowHeights[r]
		if r < nRows-1 {
			curY += spacing
		}
	}

	root := &scene.Group{Width: curX, Height: curY, Class: "role-concat"}
	for i, b := range boxes {
		r := i / columns
		col := i % columns
		b.group.X = colX[col]
		b.group.Y = rowY[r]
		root.Items = append(root.Items, b.group)
	}
	return &viewBox{
		group:  root,
		width:  curX,
		height: curY,
		plotW:  curX,
		plotH:  curY,
	}, nil
}

func hasShorthandFacet(s *spec.Spec) bool {
	if s.Encoding == nil || s.Facet != nil {
		return false
	}
	return s.Encoding.Facet != nil || s.Encoding.Row != nil || s.Encoding.Column != nil
}

func (c *compiler) compileShorthandFacet(s *spec.Spec, inheritedEnc *spec.Encoding, inheritedData data.Table) (*viewBox, error) {
	// Convert encoding.{facet,row,column} into an equivalent FacetDef + child Spec.
	enc := mergeEncodings(inheritedEnc, s.Encoding)
	childEnc := *enc
	var fDef spec.FacetDef
	cols := s.Columns
	if enc.Facet != nil {
		fDef.Single = enc.Facet
		if enc.Facet.Columns > 0 {
			cols = enc.Facet.Columns
		}
		childEnc.Facet = nil
	} else {
		fDef.Row = enc.Row
		fDef.Column = enc.Column
		childEnc.Row = nil
		childEnc.Column = nil
	}
	child := *s
	child.Title = nil
	child.Facet = nil
	child.Encoding = &childEnc
	child.Data = nil
	child.Transform = nil

	wrapper := *s
	wrapper.Facet = &fDef
	wrapper.Spec = &child
	wrapper.Columns = cols
	wrapper.Encoding = nil
	return c.compileFacet(&wrapper, nil, inheritedData)
}

func (c *compiler) compileFacet(s *spec.Spec, inheritedEnc *spec.Encoding, inheritedData data.Table) (*viewBox, error) {
	childSpec := s.Spec
	spacing := c.concatSpacing(s.Spacing, c.cfg.Facet.Spacing)

	// Prepare global units across full dataset to establish shared scales.
	globalUnits, err := c.prepareChildUnits(childSpec, inheritedEnc, inheritedData)
	if err != nil {
		return nil, err
	}
	plotW, plotH := c.resolvePlotSize(childSpec, globalUnits)

	// Respect resolve.scale for independent vs shared axes across facets.
	indX := s.Resolve != nil && s.Resolve.Scale["x"] == "independent"
	indY := s.Resolve != nil && s.Resolve.Scale["y"] == "independent"
	indColor := s.Resolve != nil && s.Resolve.Scale["color"] == "independent"

	globalSS, err := c.buildScaleSet(childSpec, globalUnits, plotW, plotH, nil)
	if err != nil {
		return nil, err
	}
	shared := &sharedPanelScales{}
	if !indX {
		shared.x = globalSS.x
		shared.xOffset = globalSS.xOffset
	}
	if !indY {
		shared.y = globalSS.y
		shared.yOffset = globalSS.yOffset
	}
	if !indColor {
		shared.color = globalSS.color
		shared.fill = globalSS.fill
		shared.stroke = globalSS.stroke
	}
	shared.size = globalSS.size
	shared.shape = globalSS.shape
	shared.opacity = globalSS.opacity
	shared.strokeWidth = globalSS.strokeWidth

	// Collect shared legends once outside the facet grid.
	legends := c.collectLegends(globalSS)

	// Partition rows into facet panels.
	type panelSpec struct {
		label string
		row   int
		col   int
		rows  data.Table
		hdrCh *spec.ChannelDef
		kind  string
	}
	var panels []panelSpec
	var nRows, nCols int

	if s.Facet.Single != nil {
		fCh := s.Facet.Single
		vals := distinctFacetValues(inheritedData, fCh)
		nCols = s.Columns
		if nCols <= 0 && c.cfg.Facet.Columns != nil {
			nCols = *c.cfg.Facet.Columns
		}
		if nCols <= 0 {
			nCols = len(vals)
		}
		nCols = max(1, nCols)
		nRows = (len(vals) + nCols - 1) / nCols
		for i, v := range vals {
			k := discreteKey(v)
			sub := filterByFieldKey(inheritedData, fCh.Field, k)
			panels = append(panels, panelSpec{
				label: formatDatumValue(v, fCh.Format, fCh.Type, fCh.TimeUnit, c.numLoc, c.timeLoc),
				row:   i / nCols,
				col:   i % nCols,
				rows:  sub,
				hdrCh: fCh,
				kind:  "facet",
			})
		}
	} else {
		rowVals := []any{nil}
		colVals := []any{nil}
		if s.Facet.Row != nil {
			rowVals = distinctFacetValues(inheritedData, s.Facet.Row)
		}
		if s.Facet.Column != nil {
			colVals = distinctFacetValues(inheritedData, s.Facet.Column)
		}
		nRows = max(1, len(rowVals))
		nCols = max(1, len(colVals))
		for ri, rv := range rowVals {
			for ci, cv := range colVals {
				sub := inheritedData
				if s.Facet.Row != nil {
					sub = filterByFieldKey(sub, s.Facet.Row.Field, discreteKey(rv))
				}
				if s.Facet.Column != nil {
					sub = filterByFieldKey(sub, s.Facet.Column.Field, discreteKey(cv))
				}
				lbl := ""
				var hdrCh *spec.ChannelDef
				kind := "column"
				if s.Facet.Column != nil && ri == 0 {
					lbl = formatDatumValue(cv, s.Facet.Column.Format, s.Facet.Column.Type, s.Facet.Column.TimeUnit, c.numLoc, c.timeLoc)
					hdrCh = s.Facet.Column
				} else if s.Facet.Row != nil && s.Facet.Column == nil {
					lbl = formatDatumValue(rv, s.Facet.Row.Format, s.Facet.Row.Type, s.Facet.Row.TimeUnit, c.numLoc, c.timeLoc)
					hdrCh = s.Facet.Row
					kind = "row"
				}
				panels = append(panels, panelSpec{
					label: lbl,
					row:   ri,
					col:   ci,
					rows:  sub,
					hdrCh: hdrCh,
					kind:  kind,
				})
			}
		}
	}

	// Render each facet panel and measure headers separately so every row aligns
	// both panel headers (same top Y) and plot gridlines (same baseline plotY).
	panelBoxes := make([]*viewBox, len(panels))
	panelHdrs := make([]*scene.Text, len(panels))
	colWidths := make([]float64, nCols)
	rowHdrH := make([]float64, nRows)
	rowPlotY := make([]float64, nRows)
	rowBelow := make([]float64, nRows)
	for i, ps := range panels {
		units, err := c.prepareChildUnits(childSpec, inheritedEnc, ps.rows)
		if err != nil {
			return nil, fmt.Errorf("facet panel %q: %w", ps.label, err)
		}
		showX := indX || ps.row == nRows-1 || (i+nCols >= len(panels))
		showY := indY || ps.col == 0
		vb, err := c.layoutUnitGroup(childSpec, units, shared, showX, showY, false)
		if err != nil {
			return nil, fmt.Errorf("facet panel %q: %w", ps.label, err)
		}
		if ps.label != "" {
			if hdrTxt, hdrH := buildFacetHeader(ps.label, vb.plotW, ps.kind, ps.hdrCh, c.cfg); hdrTxt != nil {
				panelHdrs[i] = hdrTxt
				rowHdrH[ps.row] = max(rowHdrH[ps.row], hdrH)
			}
		}
		panelBoxes[i] = vb
		colWidths[ps.col] = max(colWidths[ps.col], vb.width)
		rowPlotY[ps.row] = max(rowPlotY[ps.row], vb.plotY)
		rowBelow[ps.row] = max(rowBelow[ps.row], vb.height-vb.plotY)
	}

	colX := make([]float64, nCols)
	gridW := 0.0
	for col := range nCols {
		colX[col] = gridW
		gridW += colWidths[col]
		if col < nCols-1 {
			gridW += spacing
		}
	}
	rowY := make([]float64, nRows)
	gridH := 0.0
	for r := range nRows {
		rowY[r] = gridH
		gridH += rowHdrH[r] + rowPlotY[r] + rowBelow[r]
		if r < nRows-1 {
			gridH += spacing
		}
	}

	// Place shared legends to the right of the facet grid.
	legW := 0.0
	legH := 0.0
	for _, lg := range legends {
		lg.group.X = gridW + lg.offset
		lg.group.Y = legH
		legW = max(legW, lg.width+lg.offset)
		legH += lg.height + 10
	}

	totalW := gridW + legW
	totalH := max(gridH, legH)
	root := &scene.Group{Width: totalW, Height: totalH, Class: "role-facet"}
	for i, ps := range panels {
		b := panelBoxes[i]
		cell := &scene.Group{
			X:      colX[ps.col],
			Y:      rowY[ps.row],
			Width:  b.width,
			Height: rowHdrH[ps.row] + rowPlotY[ps.row] + (b.height - b.plotY),
			Class:  "facet-cell",
		}
		if hdr := panelHdrs[i]; hdr != nil {
			hdr.X = b.plotX + b.plotW/2.0
			hdr.Y = 0
			cell.Items = append(cell.Items, hdr)
		}
		b.group.X = 0
		b.group.Y = rowHdrH[ps.row] + (rowPlotY[ps.row] - b.plotY)
		cell.Items = append(cell.Items, b.group)
		root.Items = append(root.Items, cell)
	}
	for _, lg := range legends {
		root.Items = append(root.Items, lg.group)
	}

	return &viewBox{
		group:  root,
		width:  totalW,
		height: totalH,
		plotW:  gridW,
		plotH:  gridH,
	}, nil
}

func (c *compiler) prepareChildUnits(childSpec *spec.Spec, inheritedEnc *spec.Encoding, rows data.Table) ([]*preparedUnit, error) {
	if len(childSpec.Layer) > 0 {
		parentEnc := mergeEncodings(inheritedEnc, childSpec.Encoding)
		units := make([]*preparedUnit, 0, len(childSpec.Layer))
		for _, l := range childSpec.Layer {
			pu, err := prepareUnit(l, parentEnc, rows, c.datasets, c.cfg, c.env)
			if err != nil {
				return nil, err
			}
			units = append(units, pu)
		}
		return units, nil
	}
	pu, err := prepareUnit(childSpec, inheritedEnc, rows, c.datasets, c.cfg, c.env)
	if err != nil {
		return nil, err
	}
	return []*preparedUnit{pu}, nil
}

func distinctFacetValues(tbl data.Table, ch *spec.ChannelDef) []any {
	if ch == nil || ch.Field == "" {
		return nil
	}
	if ch.Sort != nil && len(ch.Sort.Values) > 0 {
		return ch.Sort.Values
	}
	seen := make(map[string]struct{})
	var vals []any
	for _, r := range tbl {
		v, ok := r.Get(ch.Field)
		if !ok || v == nil {
			continue
		}
		k := discreteKey(v)
		if _, dup := seen[k]; !dup {
			seen[k] = struct{}{}
			vals = append(vals, v)
		}
	}
	if ch.Sort != nil && ch.Sort.Disabled {
		return vals
	}
	if ch.Sort != nil && ch.Sort.Order == "descending" {
		slices.SortStableFunc(vals, func(a, b any) int { return -data.CompareValues(a, b) })
	}
	// Preserve first-seen encounter order by default for facets so small multiples match dataset order
	// (e.g. Alpha, Beta, Gamma, Delta, Epsilon, Zeta in 16_small_multiples_facet).
	return vals
}

func filterByFieldKey(tbl data.Table, field, wantKey string) data.Table {
	var out data.Table
	for _, r := range tbl {
		if discreteKey(r.Value(field)) == wantKey {
			out = append(out, r)
		}
	}
	return out
}

func (c *compiler) compileRepeat(s *spec.Spec, inheritedEnc *spec.Encoding, inheritedData data.Table) (*viewBox, error) {
	rep := s.Repeat
	if len(rep.Layer) > 0 {
		layers := make([]*spec.Spec, len(rep.Layer))
		for i, field := range rep.Layer {
			layers[i] = substituteRepeatSpec(s.Spec, map[string]string{"layer": field})
		}
		wrapper := *s
		wrapper.Repeat = nil
		wrapper.Spec = nil
		wrapper.Layer = layers
		return c.compileLayer(&wrapper, inheritedEnc, inheritedData)
	}

	if len(rep.Row) > 0 || len(rep.Column) > 0 {
		rows := rep.Row
		if len(rows) == 0 {
			rows = []string{""}
		}
		cols := rep.Column
		if len(cols) == 0 {
			cols = []string{""}
		}
		children := make([]*spec.Spec, 0, len(rows)*len(cols))
		for _, rf := range rows {
			for _, cf := range cols {
				children = append(children, substituteRepeatSpec(s.Spec, map[string]string{"row": rf, "column": cf}))
			}
		}
		return c.compileConcat(children, len(cols), c.concatSpacing(s.Spacing, c.cfg.Concat.Spacing), inheritedEnc, inheritedData)
	}

	children := make([]*spec.Spec, len(rep.List))
	for i, field := range rep.List {
		children[i] = substituteRepeatSpec(s.Spec, map[string]string{"repeat": field})
	}
	cols := cmp.Or(s.Columns, len(children))
	return c.compileConcat(children, cols, c.concatSpacing(s.Spacing, c.cfg.Concat.Spacing), inheritedEnc, inheritedData)
}

func substituteRepeatSpec(src *spec.Spec, bindings map[string]string) *spec.Spec {
	if src == nil {
		return nil
	}
	cp := *src
	if src.Encoding != nil {
		encCp := *src.Encoding
		subCh := func(ch *spec.ChannelDef) *spec.ChannelDef {
			if ch == nil {
				return nil
			}
			c := *ch
			if c.RepeatRef != "" {
				if f, ok := bindings[c.RepeatRef]; ok && f != "" {
					c.Field = f
					c.RepeatRef = ""
				}
			}
			return &c
		}
		encCp.X = subCh(encCp.X)
		encCp.Y = subCh(encCp.Y)
		encCp.X2 = subCh(encCp.X2)
		encCp.Y2 = subCh(encCp.Y2)
		encCp.Color = subCh(encCp.Color)
		encCp.Size = subCh(encCp.Size)
		encCp.Shape = subCh(encCp.Shape)
		encCp.Opacity = subCh(encCp.Opacity)
		encCp.Text = subCh(encCp.Text)
		cp.Encoding = &encCp
	}
	if len(src.Layer) > 0 {
		cp.Layer = make([]*spec.Spec, len(src.Layer))
		for i, l := range src.Layer {
			cp.Layer[i] = substituteRepeatSpec(l, bindings)
		}
	}
	return &cp
}
