package layout

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/alexrios/vego/internal/color"
	"github.com/alexrios/vego/internal/data"
	"github.com/alexrios/vego/internal/format"
	"github.com/alexrios/vego/internal/scale"
	"github.com/alexrios/vego/internal/spec"
	"github.com/alexrios/vego/internal/transform"
)

// resolvedScale holds a compiled scale plus Vega-Lite semantic metadata for axes, legends, and marks.
type resolvedScale struct {
	channel         string
	kind            string // "continuous", "time", "band", "point", "ordinal", "quantize", "quantile", "threshold"
	dataType        string // "quantitative", "temporal", "ordinal", "nominal"
	scaleType       scale.Type
	continuous      *scale.Continuous
	timeScale       *scale.Time
	band            *scale.Band
	ordinal         *scale.Ordinal
	quantize        *scale.Quantize
	quantile        *scale.Quantile
	threshold       *scale.Threshold
	domainRaw       []any
	domainKeys      []string
	domainTimeByKey map[string]time.Time
	timeUnit        *spec.TimeUnitDef
	isBinned        bool
	binSpec         transform.BinSpec
	colorStops      []string
	isDiverging     bool
	isNormalized    bool
	primaryCh       *spec.ChannelDef
	primaryUnit     *preparedUnit
}

// mapPos maps a row value to a 1D pixel coordinate.
func (rs *resolvedScale) mapPos(v any) (float64, bool) {
	if rs == nil || v == nil {
		return 0, false
	}
	switch rs.kind {
	case "continuous":
		f, ok := data.ToFloat(v)
		if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return rs.continuous.Scale(f), true
	case "time":
		t, ok := data.ToTime(v)
		if !ok {
			return 0, false
		}
		return rs.timeScale.Scale(t), true
	case "band", "point":
		key := discreteKey(v)
		return rs.band.Center(key)
	default:
		return 0, false
	}
}

// mapBandStart maps a discrete key to the leading edge of its band (for bars/rects).
func (rs *resolvedScale) mapBandStart(v any) (float64, bool) {
	if rs == nil || rs.band == nil || v == nil {
		return 0, false
	}
	return rs.band.Scale(discreteKey(v))
}

// mapNumber maps a value through a quantitative/size/opacity/strokeWidth/theta/radius scale.
func (rs *resolvedScale) mapNumber(v any) (float64, bool) {
	if rs == nil || v == nil {
		return 0, false
	}
	switch rs.kind {
	case "continuous":
		f, ok := data.ToFloat(v)
		if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return rs.continuous.Scale(f), true
	case "ordinal":
		out := rs.ordinal.Value(discreteKey(v))
		return data.ToFloat(out)
	default:
		return 0, false
	}
}

// mapColor maps a value to a CSS hex color string.
func (rs *resolvedScale) mapColor(v any) (string, bool) {
	if rs == nil || v == nil {
		return "", false
	}
	switch rs.kind {
	case "continuous":
		f, ok := data.ToFloat(v)
		if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
			return "", false
		}
		return rs.continuous.Color(f).FormatHexUpper(), true
	case "time":
		t, ok := data.ToTime(v)
		if !ok {
			return "", false
		}
		return rs.timeScale.Color(t).FormatHexUpper(), true
	case "ordinal":
		return rs.ordinal.Color(discreteKey(v)).FormatHexUpper(), true
	case "quantize":
		f, ok := data.ToFloat(v)
		if !ok {
			return "", false
		}
		return rs.quantize.Color(f).FormatHexUpper(), true
	case "quantile":
		f, ok := data.ToFloat(v)
		if !ok {
			return "", false
		}
		return rs.quantile.Color(f).FormatHexUpper(), true
	case "threshold":
		f, ok := data.ToFloat(v)
		if !ok {
			return "", false
		}
		return rs.threshold.Color(f).FormatHexUpper(), true
	default:
		return "", false
	}
}

// mapShape maps a discrete value to a symbol shape name.
func (rs *resolvedScale) mapShape(v any) (string, bool) {
	if rs == nil || rs.ordinal == nil || v == nil {
		return "", false
	}
	if s, ok := rs.ordinal.Value(discreteKey(v)).(string); ok && s != "" {
		return s, true
	}
	return "", false
}

// discreteKey turns any value into a canonical string key for Band/Ordinal scales.
func discreteKey(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case time.Time:
		return fmt.Sprintf("t:%d", x.UnixNano())
	case string:
		return x
	default:
		return data.ToString(x)
	}
}

// unitChannelBinding pairs a preparedUnit with its ChannelDef for a given channel name.
type unitChannelBinding struct {
	unit     *preparedUnit
	ch       *spec.ChannelDef
	endCh    *spec.ChannelDef // paired x2/y2/theta2/radius2
	errCh    *spec.ChannelDef
	err2Ch   *spec.ChannelDef
	dataType string
}

func channelBindingsFor(units []*preparedUnit, channel string) []unitChannelBinding {
	var out []unitChannelBinding
	for _, u := range units {
		if u == nil || u.enc == nil {
			continue
		}
		ch, endCh, errCh, err2Ch := getChannelTuple(u.enc, channel)
		if ch == nil {
			continue
		}
		// Skip pure visual-value bindings (e.g. color: {value: "#FF0000"}) without field/datum/aggregate.
		if ch.Field == "" && ch.Aggregate == "" && !ch.Datum.Set {
			continue
		}
		dt := effectiveType(ch, u.table, u.fieldOf(ch))
		out = append(out, unitChannelBinding{
			unit:     u,
			ch:       ch,
			endCh:    endCh,
			errCh:    errCh,
			err2Ch:   err2Ch,
			dataType: dt,
		})
	}
	return out
}

func getChannelTuple(enc *spec.Encoding, channel string) (ch, endCh, errCh, err2Ch *spec.ChannelDef) {
	switch channel {
	case "x":
		return enc.X, enc.X2, enc.XError, enc.XError2
	case "y":
		return enc.Y, enc.Y2, enc.YError, enc.YError2
	case "xOffset":
		return enc.XOffset, nil, nil, nil
	case "yOffset":
		return enc.YOffset, nil, nil, nil
	case "theta":
		return enc.Theta, enc.Theta2, nil, nil
	case "radius":
		return enc.Radius, enc.Radius2, nil, nil
	case "color":
		return enc.Color, nil, nil, nil
	case "fill":
		return enc.Fill, nil, nil, nil
	case "stroke":
		return enc.Stroke, nil, nil, nil
	case "opacity":
		return enc.Opacity, nil, nil, nil
	case "size":
		return enc.Size, nil, nil, nil
	case "shape":
		return enc.Shape, nil, nil, nil
	case "strokeWidth":
		return enc.StrokeWidth, nil, nil, nil
	default:
		return nil, nil, nil, nil
	}
}

// buildPosScale constructs a positional scale (x, y, xOffset, yOffset) for a set of layered units.
func buildPosScale(
	channel string,
	units []*preparedUnit,
	rangeSpan [2]float64,
	cfg *spec.Config,
) (*resolvedScale, error) {
	bindings := channelBindingsFor(units, channel)
	if len(bindings) == 0 {
		return nil, nil
	}

	// Pick primary binding (first with a field, or first overall).
	primary := bindings[0]
	for _, b := range bindings {
		if b.ch.Field != "" || b.ch.Aggregate != "" {
			primary = b
			break
		}
	}

	// Merge scale config from all bindings (first explicit scale wins per property).
	scDef := mergeBindingScales(bindings)

	// Determine if any layer needs a band scale (bar, rect, boxplot, or offset present).
	needsBand := false
	isHeatmapRect := true
	hasZeroDefaultMark := false
	isNormalized := false
	isBinned := false
	var binSpec transform.BinSpec
	var timeUnit *spec.TimeUnitDef
	for _, b := range bindings {
		if b.unit.markType == "bar" || b.unit.markType == "rect" || b.unit.markType == "boxplot" {
			needsBand = true
		}
		if b.unit.markType != "rect" {
			isHeatmapRect = false
		}
		if b.unit.markType == "bar" || b.unit.markType == "area" {
			hasZeroDefaultMark = true
		}
		if b.unit.stackedCh == channel && b.unit.stackMode == "normalize" {
			isNormalized = true
		}
		if bs, ok := b.unit.binSpecs[b.ch]; ok {
			isBinned = true
			binSpec = bs
		}
		if b.ch.TimeUnit != nil && b.ch.TimeUnit.Unit != "" && timeUnit == nil {
			timeUnit = b.ch.TimeUnit
		}
	}
	if channel == "xOffset" || channel == "yOffset" {
		needsBand = true
		isHeatmapRect = false
	}

	// Determine unified dataType across bindings (if any field binding is temporal/quantitative, prefer that over datum-only rule).
	dataType := primary.dataType
	for _, b := range bindings {
		if b.ch.Field != "" || b.ch.Aggregate != "" {
			if b.dataType == "nominal" || b.dataType == "ordinal" || b.dataType == "temporal" {
				dataType = b.dataType
				break
			}
			dataType = b.dataType
		}
	}
	if isBinned {
		dataType = "quantitative"
	}

	// Build appropriate scale type.
	if dataType == "nominal" || dataType == "ordinal" {
		return buildDiscretePosScale(channel, dataType, bindings, primary, scDef, rangeSpan, needsBand, isHeatmapRect, timeUnit, cfg)
	}
	if dataType == "temporal" {
		return buildTemporalPosScale(channel, bindings, primary, scDef, rangeSpan, timeUnit, cfg)
	}
	return buildQuantitativePosScale(channel, bindings, primary, scDef, rangeSpan, hasZeroDefaultMark, isNormalized, isBinned, binSpec)
}

func buildDiscretePosScale(
	channel, dataType string,
	bindings []unitChannelBinding,
	primary unitChannelBinding,
	scDef *spec.ScaleDef,
	rangeSpan [2]float64,
	needsBand, isHeatmapRect bool,
	timeUnit *spec.TimeUnitDef,
	cfg *spec.Config,
) (*resolvedScale, error) {
	domVals, timeByKey := collectDiscreteDomain(bindings, primary, scDef, timeUnit)
	keys := make([]string, len(domVals))
	for i, v := range domVals {
		keys[i] = discreteKey(v)
	}

	isPoint := !needsBand
	if scDef != nil {
		if scDef.Type == "band" {
			isPoint = false
		} else if scDef.Type == "point" {
			isPoint = true
		}
	}

	opts := scale.BandOptions{
		Point:  isPoint,
		Domain: keys,
		Range:  rangeSpan,
	}
	if isPoint {
		p := 0.5
		if cfg != nil && cfg.Scale.PointPadding != nil {
			p = *cfg.Scale.PointPadding
		}
		opts.Padding = &p
	} else if isHeatmapRect {
		z := 0.0
		opts.PaddingInner = &z
		opts.PaddingOuter = &z
	} else if channel == "xOffset" || channel == "yOffset" {
		pi := 0.05
		po := 0.05
		if cfg != nil && cfg.Scale.OffsetBandPaddingInner != nil {
			pi = *cfg.Scale.OffsetBandPaddingInner
		}
		if cfg != nil && cfg.Scale.OffsetBandPaddingOuter != nil {
			po = *cfg.Scale.OffsetBandPaddingOuter
		}
		opts.PaddingInner = &pi
		opts.PaddingOuter = &po
	} else {
		pi := 0.1
		po := 0.05
		if cfg != nil {
			if primary.unit.markType == "bar" && cfg.Scale.BarBandPaddingInner != nil {
				pi = *cfg.Scale.BarBandPaddingInner
			} else if cfg.Scale.BandPaddingInner != nil {
				pi = *cfg.Scale.BandPaddingInner
			}
			if cfg.Scale.BandPaddingOuter != nil {
				po = *cfg.Scale.BandPaddingOuter
			} else {
				po = pi / 2.0
			}
		}
		opts.PaddingInner = &pi
		opts.PaddingOuter = &po
	}

	if scDef != nil {
		if scDef.Padding != nil {
			opts.Padding = scDef.Padding
			opts.PaddingInner = nil
			opts.PaddingOuter = nil
		}
		if scDef.PaddingInner != nil {
			opts.PaddingInner = scDef.PaddingInner
		}
		if scDef.PaddingOuter != nil {
			opts.PaddingOuter = scDef.PaddingOuter
		}
		if scDef.Align != nil {
			opts.Align = scDef.Align
		}
		if scDef.Reverse != nil {
			opts.Reverse = *scDef.Reverse
		}
		if scDef.Round != nil {
			opts.Round = *scDef.Round
		}
	}

	b := scale.NewBand(opts)
	kind := "band"
	st := scale.TypeBand
	if isPoint {
		kind = "point"
		st = scale.TypePoint
	}
	return &resolvedScale{
		channel:         channel,
		kind:            kind,
		dataType:        dataType,
		scaleType:       st,
		band:            b,
		domainRaw:       domVals,
		domainKeys:      keys,
		domainTimeByKey: timeByKey,
		timeUnit:        timeUnit,
		primaryCh:       primary.ch,
		primaryUnit:     primary.unit,
	}, nil
}

func buildTemporalPosScale(
	channel string,
	bindings []unitChannelBinding,
	primary unitChannelBinding,
	scDef *spec.ScaleDef,
	rangeSpan [2]float64,
	timeUnit *spec.TimeUnitDef,
	cfg *spec.Config,
) (*resolvedScale, error) {
	isUTC := false
	if scDef != nil && scDef.Type == "utc" {
		isUTC = true
	}
	if timeUnit != nil && timeUnit.UTC {
		isUTC = true
	}

	var minT, maxT time.Time
	hasDomain := false
	explicitDomain := false

	if scDef != nil && scDef.Domain.Set && !scDef.Domain.IsNull() {
		if arr, ok := decodeTimeDomain(scDef.Domain); ok && len(arr) >= 2 {
			minT, maxT = arr[0], arr[len(arr)-1]
			hasDomain = true
			explicitDomain = true
		}
	}

	if !explicitDomain {
		for _, b := range bindings {
			f := b.unit.fieldOf(b.ch)
			if f != "" {
				for _, r := range b.unit.table {
					if t, ok := r.Time(f); ok {
						if !hasDomain {
							minT, maxT, hasDomain = t, t, true
						} else {
							if t.Before(minT) {
								minT = t
							}
							if t.After(maxT) {
								maxT = t
							}
						}
					}
				}
			}
			if b.endCh != nil {
				ef := b.unit.fieldOf(b.endCh)
				for _, r := range b.unit.table {
					if t, ok := r.Time(ef); ok {
						if !hasDomain {
							minT, maxT, hasDomain = t, t, true
						} else {
							if t.Before(minT) {
								minT = t
							}
							if t.After(maxT) {
								maxT = t
							}
						}
					}
				}
			}
		}
	}
	if !hasDomain {
		now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local)
		minT, maxT = now, now.AddDate(0, 1, 0)
	}
	if minT.Equal(maxT) {
		maxT = minT.Add(24 * time.Hour)
	}

	nice := !explicitDomain
	if scDef != nil && scDef.Nice.Set {
		if v, err := scDef.Nice.Decode(); err == nil {
			if bv, ok := v.(bool); ok {
				nice = bv
			}
		}
	}

	var padding float64
	if cfg != nil && cfg.Scale.ContinuousPadding != nil && *cfg.Scale.ContinuousPadding > 0 {
		padding = *cfg.Scale.ContinuousPadding
	}
	if scDef != nil && scDef.Padding != nil {
		padding = *scDef.Padding
	}

	opts := scale.TimeOptions{
		UTC:     isUTC,
		Domain:  [2]time.Time{minT, maxT},
		Range:   rangeSpan,
		Nice:    nice,
		Padding: padding,
	}
	if scDef != nil {
		if scDef.Clamp != nil {
			opts.Clamp = *scDef.Clamp
		}
		if scDef.Reverse != nil {
			opts.Reverse = *scDef.Reverse
		}
		if scDef.Round != nil {
			opts.Round = *scDef.Round
		}
	}

	ts, err := scale.NewTime(opts)
	if err != nil {
		return nil, err
	}
	return &resolvedScale{
		channel:     channel,
		kind:        "time",
		dataType:    "temporal",
		scaleType:   ts.Type(),
		timeScale:   ts,
		timeUnit:    timeUnit,
		primaryCh:   primary.ch,
		primaryUnit: primary.unit,
	}, nil
}

func buildQuantitativePosScale(
	channel string,
	bindings []unitChannelBinding,
	primary unitChannelBinding,
	scDef *spec.ScaleDef,
	rangeSpan [2]float64,
	hasZeroDefaultMark, isNormalized, isBinned bool,
	binSpec transform.BinSpec,
) (*resolvedScale, error) {
	st := scale.TypeLinear
	if scDef != nil && scDef.Type != "" {
		st = scale.Type(scDef.Type)
	}

	var minV, maxV float64
	hasDomain := false
	explicitDomain := false

	if scDef != nil && scDef.Domain.Set && !scDef.Domain.IsNull() {
		if arr, ok := decodeFloatDomain(scDef.Domain); ok && len(arr) >= 2 {
			minV, maxV = arr[0], arr[len(arr)-1]
			hasDomain = true
			explicitDomain = true
		}
	}

	if !explicitDomain {
		if isBinned && binSpec.Step > 0 {
			minV, maxV = binSpec.Start, binSpec.Stop
			hasDomain = true
		} else {
			addVal := func(v float64) {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					return
				}
				if !hasDomain {
					minV, maxV, hasDomain = v, v, true
				} else {
					minV = min(minV, v)
					maxV = max(maxV, v)
				}
			}
			for _, b := range bindings {
				f := b.unit.fieldOf(b.ch)
				if f != "" {
					for _, r := range b.unit.table {
						if v, ok := r.Float(f); ok {
							addVal(v)
						}
					}
				}
				if ef := b.unit.endFieldOf(b.ch); ef != "" {
					for _, r := range b.unit.table {
						if v, ok := r.Float(ef); ok {
							addVal(v)
						}
					}
				}
				if b.endCh != nil {
					f2 := b.unit.fieldOf(b.endCh)
					for _, r := range b.unit.table {
						if v, ok := r.Float(f2); ok {
							addVal(v)
						}
					}
				}
				if b.ch.Datum.Set && !b.ch.Datum.IsNull() {
					if raw, err := b.ch.Datum.Decode(); err == nil {
						if v, ok := data.ToFloat(raw); ok {
							addVal(v)
						}
					}
				}
			}
		}
	}
	if !hasDomain {
		minV, maxV = 0, 1
	}

	if scDef != nil {
		if scDef.DomainMin != nil {
			minV = *scDef.DomainMin
		}
		if scDef.DomainMax != nil {
			maxV = *scDef.DomainMax
		}
	}

	// Vega-Lite zero default: true for quantitative positional axes unless binned, boxplot,
	// log scale, explicit domain, or scale.zero=false.
	zero := !explicitDomain && !isBinned && st != scale.TypeLog
	if primary.unit.markType == "boxplot" {
		zero = false
	}
	if hasZeroDefaultMark && !explicitDomain && !isBinned && st != scale.TypeLog {
		zero = true
	}
	if scDef != nil && scDef.Zero != nil {
		zero = *scDef.Zero
	}

	nice := !explicitDomain && !isBinned && !isNormalized
	if scDef != nil && scDef.Nice.Set {
		if v, err := scDef.Nice.Decode(); err == nil {
			if bv, ok := v.(bool); ok {
				nice = bv
			}
		}
	}

	opts := scale.ContinuousOptions{
		Type:   st,
		Domain: []float64{minV, maxV},
		Range:  []float64{rangeSpan[0], rangeSpan[1]},
		Zero:   zero,
		Nice:   nice,
	}
	if scDef != nil {
		if scDef.Base != nil {
			opts.Base = *scDef.Base
		}
		if scDef.Exponent != nil {
			opts.Exponent = *scDef.Exponent
		}
		if scDef.Constant != nil {
			opts.Constant = *scDef.Constant
		}
		if scDef.Clamp != nil {
			opts.Clamp = *scDef.Clamp
		}
		if scDef.Reverse != nil {
			opts.Reverse = *scDef.Reverse
		}
		if scDef.Round != nil {
			opts.Round = *scDef.Round
		}
	}
	if isNormalized {
		opts.Domain = []float64{0, 1}
		opts.Nice = false
	}

	cs, err := scale.NewContinuous(opts)
	if err != nil {
		return nil, err
	}
	return &resolvedScale{
		channel:      channel,
		kind:         "continuous",
		dataType:     "quantitative",
		scaleType:    cs.Type(),
		continuous:   cs,
		isBinned:     isBinned,
		binSpec:      binSpec,
		isNormalized: isNormalized,
		primaryCh:    primary.ch,
		primaryUnit:  primary.unit,
	}, nil
}

// buildColorScale builds a color/fill/stroke scale across layered units.
func buildColorScale(
	channel string,
	units []*preparedUnit,
	cfg *spec.Config,
) (*resolvedScale, error) {
	bindings := channelBindingsFor(units, channel)
	if len(bindings) == 0 {
		return nil, nil
	}
	primary := bindings[0]
	scDef := mergeBindingScales(bindings)
	dataType := primary.dataType

	if dataType == "nominal" || dataType == "ordinal" {
		domVals, timeByKey := collectDiscreteDomain(bindings, primary, scDef, primary.ch.TimeUnit)
		keys := make([]string, len(domVals))
		for i, v := range domVals {
			keys[i] = discreteKey(v)
		}
		palette := resolveDiscreteColors(dataType, len(keys), scDef, cfg)
		rev := scDef != nil && scDef.Reverse != nil && *scDef.Reverse
		ord, err := scale.NewOrdinal(scale.OrdinalOptions{
			Domain:     keys,
			ColorRange: palette,
			Reverse:    rev,
		})
		if err != nil {
			return nil, err
		}
		return &resolvedScale{
			channel:         channel,
			kind:            "ordinal",
			dataType:        dataType,
			scaleType:       scale.TypeOrdinal,
			ordinal:         ord,
			domainRaw:       domVals,
			domainKeys:      keys,
			domainTimeByKey: timeByKey,
			timeUnit:        primary.ch.TimeUnit,
			colorStops:      palette,
			primaryCh:       primary.ch,
			primaryUnit:     primary.unit,
		}, nil
	}

	// Continuous quantitative color scale (sequential ramp or diverging via domainMid).
	isDiverging := scDef != nil && scDef.DomainMid != nil
	isHeatmap := primary.unit.markType == "rect"
	stops := resolveContinuousColors(isDiverging, isHeatmap, scDef, cfg)

	var minV, maxV float64
	hasDomain := false
	explicitDomain := false
	if scDef != nil && scDef.Domain.Set && !scDef.Domain.IsNull() {
		if arr, ok := decodeFloatDomain(scDef.Domain); ok && len(arr) >= 2 {
			minV, maxV = arr[0], arr[len(arr)-1]
			hasDomain = true
			explicitDomain = true
		}
	}
	if !explicitDomain {
		for _, b := range bindings {
			f := b.unit.fieldOf(b.ch)
			for _, r := range b.unit.table {
				if v, ok := r.Float(f); ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
					if !hasDomain {
						minV, maxV, hasDomain = v, v, true
					} else {
						minV = min(minV, v)
						maxV = max(maxV, v)
					}
				}
			}
		}
	}
	if !hasDomain {
		minV, maxV = 0, 1
	}
	if scDef != nil {
		if scDef.DomainMin != nil {
			minV = *scDef.DomainMin
		}
		if scDef.DomainMax != nil {
			maxV = *scDef.DomainMax
		}
	}

	st := scale.TypeLinear
	if scDef != nil && scDef.Type != "" {
		switch scale.Type(scDef.Type) {
		case scale.TypeQuantize:
			q, err := scale.NewQuantize(scale.QuantizeOptions{
				Domain:     [2]float64{minV, maxV},
				ColorRange: stops,
				Reverse:    scDef.Reverse != nil && *scDef.Reverse,
			})
			if err != nil {
				return nil, err
			}
			return &resolvedScale{
				channel:     channel,
				kind:        "quantize",
				dataType:    dataType,
				scaleType:   scale.TypeQuantize,
				quantize:    q,
				colorStops:  stops,
				primaryCh:   primary.ch,
				primaryUnit: primary.unit,
			}, nil
		case scale.TypeQuantile:
			var vals []float64
			for _, b := range bindings {
				vals = append(vals, b.unit.table.FloatValues(b.unit.fieldOf(b.ch))...)
			}
			q, err := scale.NewQuantile(scale.QuantileOptions{
				Domain:     vals,
				ColorRange: stops,
				Reverse:    scDef.Reverse != nil && *scDef.Reverse,
			})
			if err != nil {
				return nil, err
			}
			return &resolvedScale{
				channel:     channel,
				kind:        "quantile",
				dataType:    dataType,
				scaleType:   scale.TypeQuantile,
				quantile:    q,
				colorStops:  stops,
				primaryCh:   primary.ch,
				primaryUnit: primary.unit,
			}, nil
		case scale.TypeThreshold:
			var thresh []float64
			if scDef.Domain.Set {
				thresh, _ = decodeFloatDomain(scDef.Domain)
			}
			th, err := scale.NewThreshold(scale.ThresholdOptions{
				Domain:     thresh,
				ColorRange: stops,
				Reverse:    scDef.Reverse != nil && *scDef.Reverse,
			})
			if err != nil {
				return nil, err
			}
			return &resolvedScale{
				channel:     channel,
				kind:        "threshold",
				dataType:    dataType,
				scaleType:   scale.TypeThreshold,
				threshold:   th,
				colorStops:  stops,
				primaryCh:   primary.ch,
				primaryUnit: primary.unit,
			}, nil
		case scale.TypeLog, scale.TypeSqrt, scale.TypePow, scale.TypeSymlog:
			st = scale.Type(scDef.Type)
		}
	}

	opts := scale.ContinuousOptions{
		Type:       st,
		Domain:     []float64{minV, maxV},
		ColorRange: stops,
		ColorSpace: color.SpaceRGB,
		Zero:       false,
		Nice:       !explicitDomain,
		Clamp:      true,
	}
	if scDef != nil {
		opts.DomainMid = scDef.DomainMid
		if scDef.Reverse != nil {
			opts.Reverse = *scDef.Reverse
		}
	}
	cs, err := scale.NewContinuous(opts)
	if err != nil {
		return nil, err
	}

	// Build normalized gradient stops matching the actual domain & reverse flag.
	gradStops := stops
	if opts.Reverse && len(gradStops) > 1 {
		gradStops = slices.Clone(gradStops)
		slices.Reverse(gradStops)
	}
	return &resolvedScale{
		channel:     channel,
		kind:        "continuous",
		dataType:    dataType,
		scaleType:   cs.Type(),
		continuous:  cs,
		colorStops:  gradStops,
		isDiverging: isDiverging,
		primaryCh:   primary.ch,
		primaryUnit: primary.unit,
	}, nil
}

// buildNumericChannelScale builds a size, opacity, strokeWidth, theta, or radius scale.
func buildNumericChannelScale(
	channel string,
	units []*preparedUnit,
	defaultRange [2]float64,
	defaultZero bool,
	cfg *spec.Config,
) (*resolvedScale, error) {
	bindings := channelBindingsFor(units, channel)
	if len(bindings) == 0 {
		return nil, nil
	}
	primary := bindings[0]
	scDef := mergeBindingScales(bindings)

	rng := defaultRange
	if scDef != nil && scDef.Range.Set && !scDef.Range.IsNull() {
		if arr, ok := decodeFloatDomain(scDef.Range); ok && len(arr) >= 2 {
			rng = [2]float64{arr[0], arr[len(arr)-1]}
		}
	}

	var minV, maxV float64
	hasDomain := false
	explicitDomain := false
	if scDef != nil && scDef.Domain.Set && !scDef.Domain.IsNull() {
		if arr, ok := decodeFloatDomain(scDef.Domain); ok && len(arr) >= 2 {
			minV, maxV = arr[0], arr[len(arr)-1]
			hasDomain = true
			explicitDomain = true
		}
	}
	if !explicitDomain {
		for _, b := range bindings {
			f := b.unit.fieldOf(b.ch)
			for _, r := range b.unit.table {
				if v, ok := r.Float(f); ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
					if !hasDomain {
						minV, maxV, hasDomain = v, v, true
					} else {
						minV = min(minV, v)
						maxV = max(maxV, v)
					}
				}
			}
			if ef := b.unit.endFieldOf(b.ch); ef != "" {
				for _, r := range b.unit.table {
					if v, ok := r.Float(ef); ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
						if !hasDomain {
							minV, maxV, hasDomain = v, v, true
						} else {
							minV = min(minV, v)
							maxV = max(maxV, v)
						}
					}
				}
			}
			if b.endCh != nil {
				f2 := b.unit.fieldOf(b.endCh)
				for _, r := range b.unit.table {
					if v, ok := r.Float(f2); ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
						if !hasDomain {
							minV, maxV, hasDomain = v, v, true
						} else {
							minV = min(minV, v)
							maxV = max(maxV, v)
						}
					}
				}
			}
		}
	}
	if !hasDomain {
		minV, maxV = 0, 1
	}

	zero := defaultZero && !explicitDomain
	if scDef != nil && scDef.Zero != nil {
		zero = *scDef.Zero
	}
	st := scale.TypeLinear
	if scDef != nil && scDef.Type != "" {
		st = scale.Type(scDef.Type)
	}
	nice := channel == "size" && !explicitDomain
	if scDef != nil && scDef.Nice.Set {
		if v, err := scDef.Nice.Decode(); err == nil {
			if bv, ok := v.(bool); ok {
				nice = bv
			}
		}
	}

	cs, err := scale.NewContinuous(scale.ContinuousOptions{
		Type:    st,
		Domain:  []float64{minV, maxV},
		Range:   []float64{rng[0], rng[1]},
		Zero:    zero,
		Nice:    nice,
		Reverse: scDef != nil && scDef.Reverse != nil && *scDef.Reverse,
		Clamp:   scDef != nil && scDef.Clamp != nil && *scDef.Clamp,
	})
	if err != nil {
		return nil, err
	}
	return &resolvedScale{
		channel:     channel,
		kind:        "continuous",
		dataType:    "quantitative",
		scaleType:   cs.Type(),
		continuous:  cs,
		primaryCh:   primary.ch,
		primaryUnit: primary.unit,
	}, nil
}

// buildShapeScale builds an ordinal symbol shape scale.
func buildShapeScale(units []*preparedUnit, cfg *spec.Config) (*resolvedScale, error) {
	bindings := channelBindingsFor(units, "shape")
	if len(bindings) == 0 {
		return nil, nil
	}
	primary := bindings[0]
	scDef := mergeBindingScales(bindings)
	domVals, timeByKey := collectDiscreteDomain(bindings, primary, scDef, primary.ch.TimeUnit)
	keys := make([]string, len(domVals))
	for i, v := range domVals {
		keys[i] = discreteKey(v)
	}
	shapes := cfg.Range.Symbol
	if len(shapes) == 0 {
		shapes = []string{"circle", "square", "triangle-up", "cross", "diamond", "triangle-down"}
	}
	if scDef != nil && scDef.Range.Set && !scDef.Range.IsNull() {
		if strs, ok := decodeStringSlice(scDef.Range); ok && len(strs) > 0 {
			shapes = strs
		}
	}
	rng := make([]any, len(shapes))
	for i, s := range shapes {
		rng[i] = s
	}
	ord, err := scale.NewOrdinal(scale.OrdinalOptions{
		Domain:  keys,
		Range:   rng,
		Reverse: scDef != nil && scDef.Reverse != nil && *scDef.Reverse,
	})
	if err != nil {
		return nil, err
	}
	return &resolvedScale{
		channel:         "shape",
		kind:            "ordinal",
		dataType:        primary.dataType,
		scaleType:       scale.TypeOrdinal,
		ordinal:         ord,
		domainRaw:       domVals,
		domainKeys:      keys,
		domainTimeByKey: timeByKey,
		primaryCh:       primary.ch,
		primaryUnit:     primary.unit,
	}, nil
}

func collectDiscreteDomain(
	bindings []unitChannelBinding,
	primary unitChannelBinding,
	scDef *spec.ScaleDef,
	timeUnit *spec.TimeUnitDef,
) ([]any, map[string]time.Time) {
	timeByKey := make(map[string]time.Time)

	// 1. Explicit scale.domain array takes precedence.
	if scDef != nil && scDef.Domain.Set && !scDef.Domain.IsNull() {
		if v, err := scDef.Domain.Decode(); err == nil {
			if arr, ok := v.([]any); ok && len(arr) > 0 {
				for _, item := range arr {
					if t, ok := item.(time.Time); ok {
						timeByKey[discreteKey(t)] = t
					}
				}
				return arr, timeByKey
			}
		}
	}

	// Find sort definition from any binding (primary first).
	var sortDef *spec.SortDef
	var sortBinding unitChannelBinding
	if primary.ch.Sort != nil {
		sortDef = primary.ch.Sort
		sortBinding = primary
	} else {
		for _, b := range bindings {
			if b.ch.Sort != nil {
				sortDef = b.ch.Sort
				sortBinding = b
				break
			}
		}
	}

	// Collect all unique observed values across bindings.
	seen := make(map[string]struct{})
	var observed []any
	var mergedTable data.Table
	for _, b := range bindings {
		f := b.unit.fieldOf(b.ch)
		if f == "" {
			continue
		}
		for _, r := range b.unit.table {
			v, ok := r.Get(f)
			if !ok || v == nil {
				continue
			}
			k := discreteKey(v)
			if t, ok := v.(time.Time); ok {
				timeByKey[k] = t
			}
			if _, dup := seen[k]; !dup {
				seen[k] = struct{}{}
				observed = append(observed, v)
			}
		}
		if sortDef != nil && b.unit == sortBinding.unit {
			mergedTable = b.unit.table
		}
	}
	if len(mergedTable) == 0 && len(bindings) > 0 {
		mergedTable = primary.unit.table
	}

	// Apply sort rules.
	if sortDef != nil {
		if sortDef.Disabled {
			return observed, timeByKey
		}
		if len(sortDef.Values) > 0 {
			ds := transform.DomainSort{Explicit: sortDef.Values}
			sorted := transform.SortDomain(mergedTable, sortBinding.unit.fieldOf(sortBinding.ch), ds)
			// If explicit list covers values not in table, ensure explicit values are kept in order.
			if len(sorted) == 0 {
				return sortDef.Values, timeByKey
			}
			return sorted, timeByKey
		}
		if sortDef.Encoding != "" || sortDef.Field != "" {
			ds := transform.DomainSort{
				Order:    sortDef.Order,
				Field:    sortDef.Field,
				Op:       sortDef.Op,
				Encoding: sortDef.Encoding,
			}
			if sortDef.Encoding != "" {
				encName := strings.TrimPrefix(sortDef.Encoding, "-")
				if sortDef.Order == "descending" && !strings.HasPrefix(ds.Encoding, "-") {
					ds.Encoding = "-" + encName
				}
				encCh, _, _, _ := getChannelTuple(sortBinding.unit.enc, encName)
				if encCh != nil {
					ds.EncodingField = sortBinding.unit.fieldOf(encCh)
					// If the referenced encoding was stacked, sort by original value field if present.
					if encCh.Field != "" && sortBinding.unit.stackedCh == encName {
						ds.EncodingField = encCh.Field
					}
				}
			}
			sorted := transform.SortDomain(mergedTable, sortBinding.unit.fieldOf(sortBinding.ch), ds)
			if len(sorted) > 0 {
				return sorted, timeByKey
			}
		}
		if sortDef.Order == "descending" {
			slices.SortStableFunc(observed, func(a, b any) int {
				return -data.CompareValues(a, b)
			})
			return observed, timeByKey
		}
		if sortDef.Order == "ascending" {
			slices.SortStableFunc(observed, data.CompareValues)
			return observed, timeByKey
		}
	}

	// Default Vega-Lite discrete domain sort:
	// - timeUnit / time.Time values ALWAYS sort chronologically ascending.
	// - Otherwise sort ascending using Vega-Lite deterministic CompareValues.
	if timeUnit != nil || len(timeByKey) > 0 {
		slices.SortStableFunc(observed, data.CompareValues)
		return observed, timeByKey
	}
	slices.SortStableFunc(observed, data.CompareValues)
	return observed, timeByKey
}

func resolveDiscreteColors(dataType string, count int, scDef *spec.ScaleDef, cfg *spec.Config) []string {
	if scDef != nil {
		if scDef.Range.Set && !scDef.Range.IsNull() {
			if strs, ok := decodeStringSlice(scDef.Range); ok && len(strs) > 0 {
				return strs
			}
			if s, ok := decodeSingleString(scDef.Range); ok {
				if pal := namedRangePalette(s, cfg); len(pal) > 0 {
					return pal
				}
			}
		}
		if scDef.Scheme != nil && scDef.Scheme.Name != "" {
			if pal, ok := color.SchemeHex(scDef.Scheme.Name); ok && len(pal) > 0 {
				return samplePalette(pal, count)
			}
		}
	}
	if dataType == "ordinal" && cfg != nil && len(cfg.Range.Ordinal) > 0 {
		if count > 0 && count != len(cfg.Range.Ordinal) {
			return samplePalette(cfg.Range.Ordinal, count)
		}
		return cfg.Range.Ordinal
	}
	if cfg != nil && len(cfg.Range.Category) > 0 {
		return cfg.Range.Category
	}
	return spec.DefaultConfig().Range.Category
}

func resolveContinuousColors(isDiverging, isHeatmap bool, scDef *spec.ScaleDef, cfg *spec.Config) []string {
	if scDef != nil {
		if scDef.Range.Set && !scDef.Range.IsNull() {
			if strs, ok := decodeStringSlice(scDef.Range); ok && len(strs) >= 2 {
				return strs
			}
			if s, ok := decodeSingleString(scDef.Range); ok {
				if pal := namedRangePalette(s, cfg); len(pal) >= 2 {
					return pal
				}
			}
		}
		if scDef.Scheme != nil && scDef.Scheme.Name != "" {
			if pal, ok := color.SchemeHex(scDef.Scheme.Name); ok && len(pal) >= 2 {
				return pal
			}
		}
	}
	if cfg == nil {
		cfg = spec.DefaultConfig()
	}
	if isDiverging && len(cfg.Range.Diverging) >= 2 {
		return cfg.Range.Diverging
	}
	if isHeatmap && len(cfg.Range.Heatmap) >= 2 {
		return cfg.Range.Heatmap
	}
	if len(cfg.Range.Ramp) >= 2 {
		return cfg.Range.Ramp
	}
	return spec.DefaultConfig().Range.Ramp
}

func namedRangePalette(name string, cfg *spec.Config) []string {
	if cfg == nil {
		cfg = spec.DefaultConfig()
	}
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "category":
		return cfg.Range.Category
	case "ordinal":
		return cfg.Range.Ordinal
	case "ramp":
		return cfg.Range.Ramp
	case "diverging":
		return cfg.Range.Diverging
	case "heatmap":
		return cfg.Range.Heatmap
	default:
		return nil
	}
}

func samplePalette(stops []string, n int) []string {
	if n <= 0 || len(stops) == 0 {
		return stops
	}
	if n == len(stops) {
		return stops
	}
	ramp, err := color.ParseRamp(stops, color.SpaceRGB)
	if err != nil {
		return stops
	}
	out := make([]string, n)
	if n == 1 {
		out[0] = ramp.At(0.5).FormatHexUpper()
		return out
	}
	for i := range n {
		t := float64(i) / float64(n-1)
		out[i] = ramp.At(t).FormatHexUpper()
	}
	return out
}

func mergeBindingScales(bindings []unitChannelBinding) *spec.ScaleDef {
	var out *spec.ScaleDef
	for _, b := range bindings {
		if b.ch == nil || b.ch.Scale == nil {
			continue
		}
		if out == nil {
			cp := *b.ch.Scale
			out = &cp
			continue
		}
		s := b.ch.Scale
		if out.Type == "" {
			out.Type = s.Type
		}
		if !out.Domain.Set && s.Domain.Set {
			out.Domain = s.Domain
		}
		if out.DomainMin == nil {
			out.DomainMin = s.DomainMin
		}
		if out.DomainMax == nil {
			out.DomainMax = s.DomainMax
		}
		if out.DomainMid == nil {
			out.DomainMid = s.DomainMid
		}
		if !out.Range.Set && s.Range.Set {
			out.Range = s.Range
		}
		if out.Scheme == nil {
			out.Scheme = s.Scheme
		}
		if out.Reverse == nil {
			out.Reverse = s.Reverse
		}
		if out.Zero == nil {
			out.Zero = s.Zero
		}
		if !out.Nice.Set && s.Nice.Set {
			out.Nice = s.Nice
		}
		if out.Clamp == nil {
			out.Clamp = s.Clamp
		}
		if out.Round == nil {
			out.Round = s.Round
		}
		if out.Padding == nil {
			out.Padding = s.Padding
		}
		if out.PaddingInner == nil {
			out.PaddingInner = s.PaddingInner
		}
		if out.PaddingOuter == nil {
			out.PaddingOuter = s.PaddingOuter
		}
	}
	return out
}

func decodeFloatDomain(v spec.AnyValue) ([]float64, bool) {
	raw, err := v.Decode()
	if err != nil {
		return nil, false
	}
	arr, ok := raw.([]any)
	if !ok || len(arr) == 0 {
		return nil, false
	}
	out := make([]float64, 0, len(arr))
	for _, elem := range arr {
		f, ok := data.ToFloat(elem)
		if !ok {
			return nil, false
		}
		out = append(out, f)
	}
	return out, true
}

func decodeTimeDomain(v spec.AnyValue) ([]time.Time, bool) {
	raw, err := v.Decode()
	if err != nil {
		return nil, false
	}
	arr, ok := raw.([]any)
	if !ok || len(arr) == 0 {
		return nil, false
	}
	out := make([]time.Time, 0, len(arr))
	for _, elem := range arr {
		if t, ok := data.ToTime(elem); ok {
			out = append(out, t)
			continue
		}
		if s, ok := elem.(string); ok {
			if t, parsed := data.ParseISOAuto(s); parsed {
				out = append(out, t)
				continue
			}
		}
		return nil, false
	}
	return out, true
}

func decodeStringSlice(v spec.AnyValue) ([]string, bool) {
	raw, err := v.Decode()
	if err != nil {
		return nil, false
	}
	arr, ok := raw.([]any)
	if !ok || len(arr) == 0 {
		return nil, false
	}
	out := make([]string, 0, len(arr))
	for _, elem := range arr {
		s, ok := elem.(string)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

func decodeSingleString(v spec.AnyValue) (string, bool) {
	raw, err := v.Decode()
	if err != nil {
		return "", false
	}
	s, ok := raw.(string)
	return s, ok
}

// defaultTimeUnitFormat returns Vega-Lite's default time format string for a timeUnit.
func defaultTimeUnitFormat(tu *spec.TimeUnitDef) string {
	if tu == nil || tu.Unit == "" {
		return ""
	}
	u := strings.TrimPrefix(strings.ToLower(tu.Unit), "utc")
	switch u {
	case "year":
		return "%Y"
	case "yearquarter":
		return "Q%q %Y"
	case "yearmonth":
		return "%b %Y"
	case "yearmonthdate":
		return "%b %d, %Y"
	case "month":
		return "%B"
	case "monthdate":
		return "%b %d"
	case "date":
		return "%d"
	case "day":
		return "%A"
	case "hours":
		return "%H:00"
	case "hoursminutes":
		return "%H:%M"
	default:
		return "%b %d, %Y"
	}
}

// formatDatumValue formats a datum value using formatSpec, dataType, timeUnit, and locales.
func formatDatumValue(
	v any,
	formatSpec string,
	dataType string,
	tu *spec.TimeUnitDef,
	numLoc format.FormatLocale,
	timeLoc format.TimeFormatLocale,
) string {
	if v == nil {
		return ""
	}
	if t, ok := v.(time.Time); ok {
		fmtStr := cmp.Or(formatSpec, defaultTimeUnitFormat(tu))
		isUTC := tu != nil && tu.UTC
		if fmtStr == "" {
			if isUTC {
				return format.MultiUTCTimeFormat(t, timeLoc)
			}
			return format.MultiTimeFormat(t, timeLoc)
		}
		if isUTC {
			return format.FormatUTC(fmtStr, t, timeLoc)
		}
		return format.FormatTime(fmtStr, t, timeLoc)
	}
	if dataType == "quantitative" || formatSpec != "" {
		if f, ok := data.ToFloat(v); ok {
			if formatSpec != "" {
				if s, err := format.FormatNumber(formatSpec, f, numLoc); err == nil {
					return s
				}
			}
			if s, err := format.FormatNumber("~g", f, numLoc); err == nil {
				return s
			}
		}
	}
	return data.ToString(v)
}
