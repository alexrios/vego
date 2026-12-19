package spec

import (
	"cmp"
	"encoding/json/v2"
	"fmt"
	"maps"
)

// Default neutral Vega-Lite v5 visual constants (no org-specific colors or names).
const (
	DefaultFont             = "sans-serif"
	DefaultBackground       = "#FFFFFF"
	DefaultMarkColor        = "#4c78a8"
	DefaultContinuousWidth  = 300.0
	DefaultContinuousHeight = 200.0
	DefaultViewStep         = 36.0
	DefaultPadding          = 5.0
)

// Config represents the complete Vega-Lite v5 top-level config object.
type Config struct {
	Background string    `json:"background"`
	Font       string    `json:"font"`
	Padding    *Padding  `json:"padding"`
	Autosize   *Autosize `json:"autosize"`

	NumberFormat           string `json:"numberFormat"`
	TimeFormat             string `json:"timeFormat"`
	NormalizedNumberFormat string `json:"normalizedNumberFormat"`

	View   ViewConfig   `json:"view"`
	Title  TitleConfig  `json:"title"`
	Legend LegendConfig `json:"legend"`

	Header       HeaderConfig `json:"header"`
	HeaderRow    HeaderConfig `json:"headerRow"`
	HeaderColumn HeaderConfig `json:"headerColumn"`
	HeaderFacet  HeaderConfig `json:"headerFacet"`

	Axis              AxisConfig `json:"axis"`
	AxisX             AxisConfig `json:"axisX"`
	AxisY             AxisConfig `json:"axisY"`
	AxisTop           AxisConfig `json:"axisTop"`
	AxisBottom        AxisConfig `json:"axisBottom"`
	AxisLeft          AxisConfig `json:"axisLeft"`
	AxisRight         AxisConfig `json:"axisRight"`
	AxisBand          AxisConfig `json:"axisBand"`
	AxisPoint         AxisConfig `json:"axisPoint"`
	AxisDiscrete      AxisConfig `json:"axisDiscrete"`
	AxisQuantitative  AxisConfig `json:"axisQuantitative"`
	AxisTemporal      AxisConfig `json:"axisTemporal"`
	AxisXBand         AxisConfig `json:"axisXBand"`
	AxisYBand         AxisConfig `json:"axisYBand"`
	AxisXQuantitative AxisConfig `json:"axisXQuantitative"`
	AxisYQuantitative AxisConfig `json:"axisYQuantitative"`
	AxisXTemporal     AxisConfig `json:"axisXTemporal"`
	AxisYTemporal     AxisConfig `json:"axisYTemporal"`

	Mark      MarkConfig `json:"mark"`
	Bar       MarkConfig `json:"bar"`
	Rect      MarkConfig `json:"rect"`
	Line      MarkConfig `json:"line"`
	Area      MarkConfig `json:"area"`
	Point     MarkConfig `json:"point"`
	Circle    MarkConfig `json:"circle"`
	Square    MarkConfig `json:"square"`
	Rule      MarkConfig `json:"rule"`
	Tick      MarkConfig `json:"tick"`
	Text      MarkConfig `json:"text"`
	Arc       MarkConfig `json:"arc"`
	Trail     MarkConfig `json:"trail"`
	Geoshape  MarkConfig `json:"geoshape"`
	Boxplot   MarkConfig `json:"boxplot"`
	Errorbar  MarkConfig `json:"errorbar"`
	Errorband MarkConfig `json:"errorband"`

	Scale   ScaleConfig       `json:"scale"`
	Range   RangeConfig       `json:"range"`
	Facet   CompositionConfig `json:"facet"`
	Concat  CompositionConfig `json:"concat"`
	HConcat CompositionConfig `json:"hconcat"`
	VConcat CompositionConfig `json:"vconcat"`

	Style map[string]MarkConfig `json:"style"`
}

// ViewConfig holds plot frame and default sizing settings.
type ViewConfig struct {
	ContinuousWidth  *float64       `json:"continuousWidth"`
	ContinuousHeight *float64       `json:"continuousHeight"`
	DiscreteWidth    *SizeSpec      `json:"discreteWidth"`
	DiscreteHeight   *SizeSpec      `json:"discreteHeight"`
	Step             *float64       `json:"step"`
	Stroke           NullableString `json:"stroke"`
	StrokeWidth      *float64       `json:"strokeWidth"`
	Fill             NullableString `json:"fill"`
	CornerRadius     *float64       `json:"cornerRadius"`
}

// TitleConfig holds chart title & subtitle styling defaults.
type TitleConfig struct {
	Anchor             string     `json:"anchor"`
	Orient             string     `json:"orient"`
	Align              string     `json:"align"`
	Frame              string     `json:"frame"`
	Font               string     `json:"font"`
	FontSize           *float64   `json:"fontSize"`
	FontWeight         FontWeight `json:"fontWeight"`
	FontStyle          string     `json:"fontStyle"`
	Color              string     `json:"color"`
	SubtitleFont       string     `json:"subtitleFont"`
	SubtitleFontSize   *float64   `json:"subtitleFontSize"`
	SubtitleFontWeight FontWeight `json:"subtitleFontWeight"`
	SubtitleFontStyle  string     `json:"subtitleFontStyle"`
	SubtitleColor      string     `json:"subtitleColor"`
	SubtitlePadding    *float64   `json:"subtitlePadding"`
	Offset             *float64   `json:"offset"`
	DX                 *float64   `json:"dx"`
	DY                 *float64   `json:"dy"`
	Limit              *float64   `json:"limit"`
}

// AxisConfig holds axis styling properties used in config.axis* and encoding.*.axis.
type AxisConfig struct {
	Orient    string   `json:"orient"`
	Offset    *float64 `json:"offset"`
	ZIndex    *int     `json:"zindex"`
	MinExtent *float64 `json:"minExtent"`
	MaxExtent *float64 `json:"maxExtent"`

	Domain        *bool     `json:"domain"`
	DomainColor   string    `json:"domainColor"`
	DomainWidth   *float64  `json:"domainWidth"`
	DomainOpacity *float64  `json:"domainOpacity"`
	DomainDash    []float64 `json:"domainDash"`

	Ticks       *bool      `json:"ticks"`
	TickColor   string     `json:"tickColor"`
	TickSize    *float64   `json:"tickSize"`
	TickWidth   *float64   `json:"tickWidth"`
	TickOpacity *float64   `json:"tickOpacity"`
	TickCount   *TickCount `json:"tickCount"`
	TickMinStep *float64   `json:"tickMinStep"`
	TickExtra   *bool      `json:"tickExtra"`
	TickRound   *bool      `json:"tickRound"`
	Values      AnyValue   `json:"values"`

	Grid        *bool     `json:"grid"`
	GridColor   string    `json:"gridColor"`
	GridDash    []float64 `json:"gridDash"`
	GridWidth   *float64  `json:"gridWidth"`
	GridOpacity *float64  `json:"gridOpacity"`

	Labels           *bool        `json:"labels"`
	LabelColor       string       `json:"labelColor"`
	LabelFont        string       `json:"labelFont"`
	LabelFontSize    *float64     `json:"labelFontSize"`
	LabelFontWeight  FontWeight   `json:"labelFontWeight"`
	LabelFontStyle   string       `json:"labelFontStyle"`
	LabelAngle       *float64     `json:"labelAngle"`
	LabelLimit       *float64     `json:"labelLimit"`
	LabelPadding     *float64     `json:"labelPadding"`
	LabelFlush       FloatOrBool  `json:"labelFlush"`
	LabelFlushOffset *float64     `json:"labelFlushOffset"`
	LabelOverlap     LabelOverlap `json:"labelOverlap"`
	LabelAlign       string       `json:"labelAlign"`
	LabelBaseline    string       `json:"labelBaseline"`
	LabelSeparation  *float64     `json:"labelSeparation"`
	LabelExpr        string       `json:"labelExpr"`

	Title           NullableString `json:"title"`
	TitleColor      string         `json:"titleColor"`
	TitleFont       string         `json:"titleFont"`
	TitleFontSize   *float64       `json:"titleFontSize"`
	TitleFontWeight FontWeight     `json:"titleFontWeight"`
	TitleFontStyle  string         `json:"titleFontStyle"`
	TitlePadding    *float64       `json:"titlePadding"`
	TitleLimit      *float64       `json:"titleLimit"`
	TitleAnchor     string         `json:"titleAnchor"`
	TitleAngle      *float64       `json:"titleAngle"`
	TitleAlign      string         `json:"titleAlign"`
	TitleBaseline   string         `json:"titleBaseline"`
	TitleX          *float64       `json:"titleX"`
	TitleY          *float64       `json:"titleY"`

	Format          string `json:"format"`
	FormatType      string `json:"formatType"`
	ShortTimeLabels *bool  `json:"shortTimeLabels"`
}

// LegendConfig holds legend styling properties used in config.legend and encoding.*.legend.
type LegendConfig struct {
	Disable             *bool          `json:"disable"`
	Orient              string         `json:"orient"`
	Direction           string         `json:"direction"`
	Type                string         `json:"type"` // "symbol" or "gradient"
	SymbolType          string         `json:"symbolType"`
	SymbolSize          *float64       `json:"symbolSize"`
	SymbolStrokeWidth   *float64       `json:"symbolStrokeWidth"`
	SymbolOpacity       *float64       `json:"symbolOpacity"`
	SymbolFillColor     string         `json:"symbolFillColor"`
	SymbolStrokeColor   string         `json:"symbolStrokeColor"`
	LabelColor          string         `json:"labelColor"`
	LabelFont           string         `json:"labelFont"`
	LabelFontSize       *float64       `json:"labelFontSize"`
	LabelFontWeight     FontWeight     `json:"labelFontWeight"`
	LabelLimit          *float64       `json:"labelLimit"`
	LabelOffset         *float64       `json:"labelOffset"`
	Title               NullableString `json:"title"`
	TitleColor          string         `json:"titleColor"`
	TitleFont           string         `json:"titleFont"`
	TitleFontSize       *float64       `json:"titleFontSize"`
	TitleFontWeight     FontWeight     `json:"titleFontWeight"`
	TitleLimit          *float64       `json:"titleLimit"`
	TitlePadding        *float64       `json:"titlePadding"`
	TitleAnchor         string         `json:"titleAnchor"`
	GradientLength      *float64       `json:"gradientLength"`
	GradientThickness   *float64       `json:"gradientThickness"`
	GradientStrokeColor string         `json:"gradientStrokeColor"`
	GradientStrokeWidth *float64       `json:"gradientStrokeWidth"`
	Padding             *float64       `json:"padding"`
	Offset              *float64       `json:"offset"`
	RowPadding          *float64       `json:"rowPadding"`
	ColumnPadding       *float64       `json:"columnPadding"`
	Columns             *int           `json:"columns"`
	CornerRadius        *float64       `json:"cornerRadius"`
	FillColor           string         `json:"fillColor"`
	StrokeColor         string         `json:"strokeColor"`
	Format              string         `json:"format"`
	FormatType          string         `json:"formatType"`
	Values              AnyValue       `json:"values"`
}

// HeaderConfig holds facet header styling properties.
type HeaderConfig struct {
	Title           NullableString `json:"title"`
	TitleColor      string         `json:"titleColor"`
	TitleFont       string         `json:"titleFont"`
	TitleFontSize   *float64       `json:"titleFontSize"`
	TitleFontWeight FontWeight     `json:"titleFontWeight"`
	TitlePadding    *float64       `json:"titlePadding"`
	TitleLimit      *float64       `json:"titleLimit"`
	TitleOrient     string         `json:"titleOrient"`
	TitleAnchor     string         `json:"titleAnchor"`
	Labels          *bool          `json:"labels"`
	LabelColor      string         `json:"labelColor"`
	LabelFont       string         `json:"labelFont"`
	LabelFontSize   *float64       `json:"labelFontSize"`
	LabelFontWeight FontWeight     `json:"labelFontWeight"`
	LabelAngle      *float64       `json:"labelAngle"`
	LabelPadding    *float64       `json:"labelPadding"`
	LabelLimit      *float64       `json:"labelLimit"`
	LabelOrient     string         `json:"labelOrient"`
	LabelAlign      string         `json:"labelAlign"`
	Format          string         `json:"format"`
	FormatType      string         `json:"formatType"`
}

// OverlayMarkDef unmarshals boolean (`true`/`false`), `null`, or a MarkConfig object (e.g. `line.point`, `area.line`, `boxplot.box`).
type OverlayMarkDef struct {
	Set     bool
	Enabled bool
	Config  *MarkConfig
}

func (o *OverlayMarkDef) UnmarshalJSON(data []byte) error {
	trimmed := string(data)
	o.Set = true
	switch trimmed {
	case "null", "false":
		o.Enabled = false
		o.Config = nil
		return nil
	case "true":
		o.Enabled = true
		o.Config = nil
		return nil
	}
	var b bool
	if err := json.Unmarshal(data, &b); err == nil {
		o.Enabled = b
		o.Config = nil
		return nil
	}
	var mc MarkConfig
	if err := json.Unmarshal(data, &mc); err != nil {
		return fmt.Errorf("expected boolean or mark config object: %w", err)
	}
	o.Enabled = true
	o.Config = &mc
	return nil
}

// MarkConfig holds visual properties shared by config.mark, config.<markType>, and inline mark objects.
type MarkConfig struct {
	Color         string         `json:"color"`
	Fill          NullableString `json:"fill"`
	FillOpacity   *float64       `json:"fillOpacity"`
	Stroke        NullableString `json:"stroke"`
	StrokeWidth   *float64       `json:"strokeWidth"`
	StrokeOpacity *float64       `json:"strokeOpacity"`
	StrokeDash    []float64      `json:"strokeDash"`
	StrokeCap     string         `json:"strokeCap"`
	StrokeJoin    string         `json:"strokeJoin"`
	Opacity       *float64       `json:"opacity"`
	Filled        *bool          `json:"filled"`

	Size      *float64 `json:"size"`
	Shape     string   `json:"shape"`
	Width     *float64 `json:"width"`
	Height    *float64 `json:"height"`
	Thickness *float64 `json:"thickness"`
	Orient    string   `json:"orient"`

	CornerRadius            *float64 `json:"cornerRadius"`
	CornerRadiusEnd         *float64 `json:"cornerRadiusEnd"`
	CornerRadiusTopLeft     *float64 `json:"cornerRadiusTopLeft"`
	CornerRadiusTopRight    *float64 `json:"cornerRadiusTopRight"`
	CornerRadiusBottomLeft  *float64 `json:"cornerRadiusBottomLeft"`
	CornerRadiusBottomRight *float64 `json:"cornerRadiusBottomRight"`

	BinSpacing         *float64 `json:"binSpacing"`
	ContinuousBandSize *float64 `json:"continuousBandSize"`
	DiscreteBandSize   *float64 `json:"discreteBandSize"`

	Interpolate string   `json:"interpolate"`
	Tension     *float64 `json:"tension"`

	Point OverlayMarkDef `json:"point"`
	Line  OverlayMarkDef `json:"line"`

	Font       string     `json:"font"`
	FontSize   *float64   `json:"fontSize"`
	FontWeight FontWeight `json:"fontWeight"`
	FontStyle  string     `json:"fontStyle"`
	Align      string     `json:"align"`
	Baseline   string     `json:"baseline"`
	DX         *float64   `json:"dx"`
	DY         *float64   `json:"dy"`
	Angle      *float64   `json:"angle"`
	Limit      *float64   `json:"limit"`
	Ellipsis   string     `json:"ellipsis"`
	Text       AnyValue   `json:"text"`

	Radius      *float64 `json:"radius"`
	Radius2     *float64 `json:"radius2"`
	InnerRadius *float64 `json:"innerRadius"`
	OuterRadius *float64 `json:"outerRadius"`
	Theta       *float64 `json:"theta"`
	Theta2      *float64 `json:"theta2"`
	PadAngle    *float64 `json:"padAngle"`

	X  *float64 `json:"x"`
	X2 *float64 `json:"x2"`
	Y  *float64 `json:"y"`
	Y2 *float64 `json:"y2"`

	Clip *bool `json:"clip"`

	// Composite mark properties (boxplot, errorbar, errorband)
	Extent   AnyValue       `json:"extent"` // "min-max", "iqr", "stdev", "stderr", "ci", or number (e.g. 1.5)
	Box      OverlayMarkDef `json:"box"`
	Median   OverlayMarkDef `json:"median"`
	Rule     OverlayMarkDef `json:"rule"`
	Ticks    OverlayMarkDef `json:"ticks"`
	Outliers OverlayMarkDef `json:"outliers"`
	Borders  OverlayMarkDef `json:"borders"`
}

// ScaleConfig holds Vega-Lite scale defaults.
type ScaleConfig struct {
	BarBandPaddingInner    *float64 `json:"barBandPaddingInner"`
	BandPaddingInner       *float64 `json:"bandPaddingInner"`
	BandPaddingOuter       *float64 `json:"bandPaddingOuter"`
	OffsetBandPaddingInner *float64 `json:"offsetBandPaddingInner"`
	OffsetBandPaddingOuter *float64 `json:"offsetBandPaddingOuter"`
	ContinuousPadding      *float64 `json:"continuousPadding"`
	PointPadding           *float64 `json:"pointPadding"`
	MaxBandSize            *float64 `json:"maxBandSize"`
	MinBandSize            *float64 `json:"minBandSize"`
	MaxFontSize            *float64 `json:"maxFontSize"`
	MinFontSize            *float64 `json:"minFontSize"`
	MaxOpacity             *float64 `json:"maxOpacity"`
	MinOpacity             *float64 `json:"minOpacity"`
	MaxSize                *float64 `json:"maxSize"`
	MinSize                *float64 `json:"minSize"`
	MaxStrokeWidth         *float64 `json:"maxStrokeWidth"`
	MinStrokeWidth         *float64 `json:"minStrokeWidth"`
	QuantileCount          *int     `json:"quantileCount"`
	QuantizeCount          *int     `json:"quantizeCount"`
	Round                  *bool    `json:"round"`
	XReverse               *bool    `json:"xReverse"`
}

// RangeConfig holds named palette ranges for color and symbol scales.
type RangeConfig struct {
	Category  []string `json:"category"`
	Ordinal   []string `json:"ordinal"`
	Ramp      []string `json:"ramp"`
	Diverging []string `json:"diverging"`
	Heatmap   []string `json:"heatmap"`
	Symbol    []string `json:"symbol"`
}

// CompositionConfig holds spacing/columns defaults for facet/concat compositions.
type CompositionConfig struct {
	Spacing *float64 `json:"spacing"`
	Columns *int     `json:"columns"`
}

// DefaultConfig returns a fresh neutral Vega-Lite v5 default configuration.
func DefaultConfig() *Config {
	cw := DefaultContinuousWidth
	ch := DefaultContinuousHeight
	step := DefaultViewStep
	pad := DefaultPadding
	return &Config{
		Background: DefaultBackground,
		Font:       DefaultFont,
		Padding:    &Padding{Set: true, Top: pad, Right: pad, Bottom: pad, Left: pad},
		Autosize:   &Autosize{Set: true, Type: "pad", Contains: "padding"},
		View: ViewConfig{
			ContinuousWidth:  &cw,
			ContinuousHeight: &ch,
			Step:             &step,
			Stroke:           NullableString{Set: true, Value: "#ddd"},
			StrokeWidth:      ptrFloat(1),
		},
		Title: TitleConfig{
			Anchor:             "middle",
			Orient:             "top",
			FontSize:           ptrFloat(13),
			FontWeight:         FontWeight{Set: true, Value: 700},
			Color:              "#000000",
			SubtitleFontSize:   ptrFloat(12),
			SubtitleFontWeight: FontWeight{Set: true, Value: 400},
			SubtitleColor:      "#444444",
			SubtitlePadding:    ptrFloat(3),
			Offset:             ptrFloat(10),
		},
		Axis: AxisConfig{
			Domain:          ptrBool(true),
			DomainColor:     "#888888",
			DomainWidth:     ptrFloat(1),
			Ticks:           ptrBool(true),
			TickColor:       "#888888",
			TickSize:        ptrFloat(5),
			TickWidth:       ptrFloat(1),
			Grid:            ptrBool(true),
			GridColor:       "#dddddd",
			GridWidth:       ptrFloat(1),
			Labels:          ptrBool(true),
			LabelColor:      "#000000",
			LabelFontSize:   ptrFloat(10),
			LabelFontWeight: FontWeight{Set: true, Value: 400},
			LabelPadding:    ptrFloat(4),
			LabelLimit:      ptrFloat(180),
			TitleColor:      "#000000",
			TitleFontSize:   ptrFloat(11),
			TitleFontWeight: FontWeight{Set: true, Value: 700},
			TitlePadding:    ptrFloat(6),
		},
		AxisBand: AxisConfig{
			Grid: ptrBool(false),
		},
		Legend: LegendConfig{
			Orient:              "right",
			SymbolType:          "circle",
			SymbolSize:          ptrFloat(100),
			SymbolStrokeWidth:   ptrFloat(1.5),
			LabelColor:          "#000000",
			LabelFontSize:       ptrFloat(10),
			LabelFontWeight:     FontWeight{Set: true, Value: 400},
			LabelLimit:          ptrFloat(160),
			LabelOffset:         ptrFloat(4),
			TitleColor:          "#000000",
			TitleFontSize:       ptrFloat(11),
			TitleFontWeight:     FontWeight{Set: true, Value: 700},
			TitlePadding:        ptrFloat(5),
			GradientLength:      ptrFloat(160),
			GradientThickness:   ptrFloat(16),
			GradientStrokeColor: "#dddddd",
			GradientStrokeWidth: ptrFloat(0.5),
			Offset:              ptrFloat(18),
			RowPadding:          ptrFloat(4),
			ColumnPadding:       ptrFloat(10),
		},
		Header: HeaderConfig{
			Labels:          ptrBool(true),
			LabelColor:      "#000000",
			LabelFontSize:   ptrFloat(11),
			LabelFontWeight: FontWeight{Set: true, Value: 500},
			LabelPadding:    ptrFloat(8),
			TitleColor:      "#000000",
			TitleFontSize:   ptrFloat(11),
			TitleFontWeight: FontWeight{Set: true, Value: 700},
			TitlePadding:    ptrFloat(8),
		},
		Mark: MarkConfig{
			Color: DefaultMarkColor,
		},
		Bar: MarkConfig{
			BinSpacing: ptrFloat(1),
		},
		Line: MarkConfig{
			StrokeWidth: ptrFloat(2),
			StrokeCap:   "butt",
			StrokeJoin:  "miter",
		},
		Area: MarkConfig{
			Opacity: ptrFloat(0.7),
		},
		Point: MarkConfig{
			Filled:      ptrBool(false),
			Size:        ptrFloat(30),
			StrokeWidth: ptrFloat(2),
			Shape:       "circle",
		},
		Circle: MarkConfig{
			Filled: ptrBool(true),
			Size:   ptrFloat(30),
			Shape:  "circle",
		},
		Square: MarkConfig{
			Filled: ptrBool(true),
			Size:   ptrFloat(30),
			Shape:  "square",
		},
		Rule: MarkConfig{
			Color:       "#000000",
			StrokeWidth: ptrFloat(1),
		},
		Tick: MarkConfig{
			Thickness: ptrFloat(1),
		},
		Text: MarkConfig{
			Color:    "#000000",
			FontSize: ptrFloat(11),
			Align:    "center",
			Baseline: "middle",
		},
		Arc: MarkConfig{
			Stroke:      NullableString{Set: true, Value: "#FFFFFF"},
			StrokeWidth: ptrFloat(0),
		},
		Scale: ScaleConfig{
			BarBandPaddingInner:    ptrFloat(0.1),
			BandPaddingInner:       ptrFloat(0.1),
			BandPaddingOuter:       ptrFloat(0.05),
			OffsetBandPaddingInner: ptrFloat(0.0),
			OffsetBandPaddingOuter: ptrFloat(0.0),
			PointPadding:           ptrFloat(0.5),
			MinSize:                ptrFloat(9),
			MaxSize:                ptrFloat(361),
			MinOpacity:             ptrFloat(0.3),
			MaxOpacity:             ptrFloat(0.8),
			MinStrokeWidth:         ptrFloat(1),
			MaxStrokeWidth:         ptrFloat(4),
			MinFontSize:            ptrFloat(8),
			MaxFontSize:            ptrFloat(40),
			QuantileCount:          ptrInt(4),
			QuantizeCount:          ptrInt(4),
		},
		Range: RangeConfig{
			// Standard neutral Tableau10 / Viridis / Blues / RedBlue defaults (overridden by theme config).
			Category: []string{
				"#4c78a8", "#f58518", "#e45756", "#72b7b2", "#54a24b",
				"#eeca3b", "#b279a2", "#ff9da6", "#9d755d", "#bab0ac",
			},
			Ordinal: []string{
				"#9ecae9", "#6baed6", "#4292c6", "#2171b5", "#08519c",
			},
			Ramp: []string{
				"#eff3ff", "#c6dbef", "#9ecae1", "#6baed6", "#4292c6", "#2171b5", "#084594",
			},
			Heatmap: []string{
				"#eff3ff", "#c6dbef", "#9ecae1", "#6baed6", "#4292c6", "#2171b5", "#084594",
			},
			Diverging: []string{
				"#b2182b", "#ef8a62", "#f7f7f7", "#67a9cf", "#2166ac",
			},
			Symbol: []string{
				"circle", "square", "triangle-up", "cross", "diamond", "triangle-down",
			},
		},
		Facet:   CompositionConfig{Spacing: ptrFloat(20)},
		Concat:  CompositionConfig{Spacing: ptrFloat(20)},
		HConcat: CompositionConfig{Spacing: ptrFloat(20)},
		VConcat: CompositionConfig{Spacing: ptrFloat(20)},
	}
}

// DeepMergeMaps returns a new map recursively merging override on top of base.
// Explicit nil values in override overwrite base values (preserving JSON null).
func DeepMergeMaps(base, override map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(override))
	for k, v := range base {
		out[k] = cloneAny(v)
	}
	for k, v := range override {
		if vMap, ok := v.(map[string]any); ok {
			if baseMap, ok2 := out[k].(map[string]any); ok2 {
				out[k] = DeepMergeMaps(baseMap, vMap)
				continue
			}
		}
		out[k] = cloneAny(v)
	}
	return out
}

func cloneAny(v any) any {
	switch x := v.(type) {
	case map[string]any:
		m := make(map[string]any, len(x))
		for k, val := range x {
			m[k] = cloneAny(val)
		}
		return m
	case []any:
		s := make([]any, len(x))
		for i, val := range x {
			s[i] = cloneAny(val)
		}
		return s
	default:
		return v
	}
}

// ParseConfig overlays raw JSON config maps (in ascending precedence) onto DefaultConfig.
func ParseConfig(layers ...map[string]any) (*Config, error) {
	var merged map[string]any
	for _, layer := range layers {
		if len(layer) == 0 {
			continue
		}
		if merged == nil {
			merged = DeepMergeMaps(nil, layer)
		} else {
			merged = DeepMergeMaps(merged, layer)
		}
	}
	cfg := DefaultConfig()
	if len(merged) == 0 {
		return cfg, nil
	}
	raw, err := json.Marshal(merged)
	if err != nil {
		return nil, fmt.Errorf("marshal merged config: %w", err)
	}
	var override Config
	if err := json.Unmarshal(raw, &override); err != nil {
		return nil, fmt.Errorf("unmarshal merged config: %w", err)
	}
	applyConfigOverride(cfg, &override)
	return cfg, nil
}

// applyConfigOverride merges parsed non-zero override fields onto base Config.
func applyConfigOverride(base, ov *Config) {
	if ov == nil {
		return
	}
	if ov.Background != "" {
		base.Background = ov.Background
	}
	if ov.Font != "" {
		base.Font = ov.Font
	}
	if ov.Padding != nil && ov.Padding.Set {
		base.Padding = ov.Padding
	}
	if ov.Autosize != nil && ov.Autosize.Set {
		base.Autosize = ov.Autosize
	}
	if ov.NumberFormat != "" {
		base.NumberFormat = ov.NumberFormat
	}
	if ov.TimeFormat != "" {
		base.TimeFormat = ov.TimeFormat
	}
	if ov.NormalizedNumberFormat != "" {
		base.NormalizedNumberFormat = ov.NormalizedNumberFormat
	}

	mergeViewConfig(&base.View, &ov.View)
	mergeTitleConfig(&base.Title, &ov.Title)
	mergeLegendConfig(&base.Legend, &ov.Legend)
	mergeHeaderConfig(&base.Header, &ov.Header)
	mergeHeaderConfig(&base.HeaderRow, &ov.HeaderRow)
	mergeHeaderConfig(&base.HeaderColumn, &ov.HeaderColumn)
	mergeHeaderConfig(&base.HeaderFacet, &ov.HeaderFacet)

	mergeAxisConfig(&base.Axis, &ov.Axis)
	mergeAxisConfig(&base.AxisX, &ov.AxisX)
	mergeAxisConfig(&base.AxisY, &ov.AxisY)
	mergeAxisConfig(&base.AxisTop, &ov.AxisTop)
	mergeAxisConfig(&base.AxisBottom, &ov.AxisBottom)
	mergeAxisConfig(&base.AxisLeft, &ov.AxisLeft)
	mergeAxisConfig(&base.AxisRight, &ov.AxisRight)
	mergeAxisConfig(&base.AxisBand, &ov.AxisBand)
	mergeAxisConfig(&base.AxisPoint, &ov.AxisPoint)
	mergeAxisConfig(&base.AxisDiscrete, &ov.AxisDiscrete)
	mergeAxisConfig(&base.AxisQuantitative, &ov.AxisQuantitative)
	mergeAxisConfig(&base.AxisTemporal, &ov.AxisTemporal)
	mergeAxisConfig(&base.AxisXBand, &ov.AxisXBand)
	mergeAxisConfig(&base.AxisYBand, &ov.AxisYBand)
	mergeAxisConfig(&base.AxisXQuantitative, &ov.AxisXQuantitative)
	mergeAxisConfig(&base.AxisYQuantitative, &ov.AxisYQuantitative)
	mergeAxisConfig(&base.AxisXTemporal, &ov.AxisXTemporal)
	mergeAxisConfig(&base.AxisYTemporal, &ov.AxisYTemporal)

	mergeMarkConfig(&base.Mark, &ov.Mark)
	mergeMarkConfig(&base.Bar, &ov.Bar)
	mergeMarkConfig(&base.Rect, &ov.Rect)
	mergeMarkConfig(&base.Line, &ov.Line)
	mergeMarkConfig(&base.Area, &ov.Area)
	mergeMarkConfig(&base.Point, &ov.Point)
	mergeMarkConfig(&base.Circle, &ov.Circle)
	mergeMarkConfig(&base.Square, &ov.Square)
	mergeMarkConfig(&base.Rule, &ov.Rule)
	mergeMarkConfig(&base.Tick, &ov.Tick)
	mergeMarkConfig(&base.Text, &ov.Text)
	mergeMarkConfig(&base.Arc, &ov.Arc)
	mergeMarkConfig(&base.Trail, &ov.Trail)
	mergeMarkConfig(&base.Geoshape, &ov.Geoshape)
	mergeMarkConfig(&base.Boxplot, &ov.Boxplot)
	mergeMarkConfig(&base.Errorbar, &ov.Errorbar)
	mergeMarkConfig(&base.Errorband, &ov.Errorband)

	mergeScaleConfig(&base.Scale, &ov.Scale)
	mergeRangeConfig(&base.Range, &ov.Range)
	mergeCompositionConfig(&base.Facet, &ov.Facet)
	mergeCompositionConfig(&base.Concat, &ov.Concat)
	mergeCompositionConfig(&base.HConcat, &ov.HConcat)
	mergeCompositionConfig(&base.VConcat, &ov.VConcat)

	if len(ov.Style) > 0 {
		if base.Style == nil {
			base.Style = make(map[string]MarkConfig, len(ov.Style))
		}
		maps.Copy(base.Style, ov.Style)
	}
}

// ResolveAxis cascades config.axis* and an optional encoding-level AxisConfig.
// channel is "x" or "y"; orient is "bottom", "top", "left", "right"; scaleKind is "band", "point", "quantitative", "temporal".
func (c *Config) ResolveAxis(channel, orient, scaleKind string, enc *AxisConfig) AxisConfig {
	var out AxisConfig
	if c == nil {
		c = DefaultConfig()
	}
	mergeAxisConfig(&out, &c.Axis)
	switch scaleKind {
	case "band":
		mergeAxisConfig(&out, &c.AxisDiscrete)
		mergeAxisConfig(&out, &c.AxisBand)
	case "point":
		mergeAxisConfig(&out, &c.AxisDiscrete)
		mergeAxisConfig(&out, &c.AxisPoint)
	case "quantitative":
		mergeAxisConfig(&out, &c.AxisQuantitative)
	case "temporal":
		mergeAxisConfig(&out, &c.AxisTemporal)
	}
	switch channel {
	case "x":
		mergeAxisConfig(&out, &c.AxisX)
		switch scaleKind {
		case "band", "point":
			mergeAxisConfig(&out, &c.AxisXBand)
		case "quantitative":
			mergeAxisConfig(&out, &c.AxisXQuantitative)
		case "temporal":
			mergeAxisConfig(&out, &c.AxisXTemporal)
		}
	case "y":
		mergeAxisConfig(&out, &c.AxisY)
		switch scaleKind {
		case "band", "point":
			mergeAxisConfig(&out, &c.AxisYBand)
		case "quantitative":
			mergeAxisConfig(&out, &c.AxisYQuantitative)
		case "temporal":
			mergeAxisConfig(&out, &c.AxisYTemporal)
		}
	}
	switch orient {
	case "top":
		mergeAxisConfig(&out, &c.AxisTop)
	case "bottom":
		mergeAxisConfig(&out, &c.AxisBottom)
	case "left":
		mergeAxisConfig(&out, &c.AxisLeft)
	case "right":
		mergeAxisConfig(&out, &c.AxisRight)
	}
	if enc != nil {
		mergeAxisConfig(&out, enc)
	}
	// Resolve font cascade: labelFont/titleFont fallback to config.font.
	out.LabelFont = cmp.Or(out.LabelFont, c.Font, DefaultFont)
	out.TitleFont = cmp.Or(out.TitleFont, c.Font, DefaultFont)
	return out
}

// ResolveMark cascades config.mark -> config.<markType> -> config.style -> inline markDef.
func (c *Config) ResolveMark(markType string, styles []string, inline *MarkConfig) MarkConfig {
	var out MarkConfig
	if c == nil {
		c = DefaultConfig()
	}
	mergeMarkConfig(&out, &c.Mark)
	switch markType {
	case "bar":
		mergeMarkConfig(&out, &c.Bar)
	case "rect":
		mergeMarkConfig(&out, &c.Rect)
	case "line":
		mergeMarkConfig(&out, &c.Line)
	case "area":
		mergeMarkConfig(&out, &c.Area)
	case "point":
		mergeMarkConfig(&out, &c.Point)
	case "circle":
		mergeMarkConfig(&out, &c.Point)
		mergeMarkConfig(&out, &c.Circle)
	case "square":
		mergeMarkConfig(&out, &c.Point)
		mergeMarkConfig(&out, &c.Square)
	case "rule":
		mergeMarkConfig(&out, &c.Rule)
	case "tick":
		mergeMarkConfig(&out, &c.Tick)
	case "text":
		mergeMarkConfig(&out, &c.Text)
	case "arc":
		mergeMarkConfig(&out, &c.Arc)
	case "trail":
		mergeMarkConfig(&out, &c.Trail)
	case "geoshape":
		mergeMarkConfig(&out, &c.Geoshape)
	case "boxplot":
		mergeMarkConfig(&out, &c.Boxplot)
	case "errorbar":
		mergeMarkConfig(&out, &c.Errorbar)
	case "errorband":
		mergeMarkConfig(&out, &c.Errorband)
	}
	for _, st := range styles {
		if sc, ok := c.Style[st]; ok {
			mergeMarkConfig(&out, &sc)
		}
	}
	if inline != nil {
		mergeMarkConfig(&out, inline)
	}
	out.Font = cmp.Or(out.Font, c.Font, DefaultFont)
	return out
}

// ResolveLegend cascades config.legend with an optional encoding-level LegendConfig.
func (c *Config) ResolveLegend(enc *LegendConfig) LegendConfig {
	if c == nil {
		c = DefaultConfig()
	}
	out := c.Legend
	if enc != nil {
		mergeLegendConfig(&out, enc)
	}
	out.LabelFont = cmp.Or(out.LabelFont, c.Font, DefaultFont)
	out.TitleFont = cmp.Or(out.TitleFont, c.Font, DefaultFont)
	return out
}

// ResolveHeader cascades config.header -> config.header{Row,Column,Facet} -> encoding header.
func (c *Config) ResolveHeader(kind string, enc *HeaderConfig) HeaderConfig {
	if c == nil {
		c = DefaultConfig()
	}
	out := c.Header
	switch kind {
	case "row":
		mergeHeaderConfig(&out, &c.HeaderRow)
	case "column":
		mergeHeaderConfig(&out, &c.HeaderColumn)
	case "facet":
		mergeHeaderConfig(&out, &c.HeaderFacet)
	}
	if enc != nil {
		mergeHeaderConfig(&out, enc)
	}
	out.LabelFont = cmp.Or(out.LabelFont, c.Font, DefaultFont)
	out.TitleFont = cmp.Or(out.TitleFont, c.Font, DefaultFont)
	return out
}

// ResolveTitle cascades config.title with spec.title.
func (c *Config) ResolveTitle(t *Title) TitleConfig {
	if c == nil {
		c = DefaultConfig()
	}
	out := c.Title
	if t != nil {
		if t.Anchor != "" {
			out.Anchor = t.Anchor
		}
		if t.Orient != "" {
			out.Orient = t.Orient
		}
		if t.Align != "" {
			out.Align = t.Align
		}
		if t.Frame != "" {
			out.Frame = t.Frame
		}
		if t.Font != "" {
			out.Font = t.Font
		}
		if t.FontSize != nil {
			out.FontSize = t.FontSize
		}
		if t.FontWeight.Set {
			out.FontWeight = t.FontWeight
		}
		if t.FontStyle != "" {
			out.FontStyle = t.FontStyle
		}
		if t.Color != "" {
			out.Color = t.Color
		}
		if t.SubtitleFont != "" {
			out.SubtitleFont = t.SubtitleFont
		}
		if t.SubtitleFontSize != nil {
			out.SubtitleFontSize = t.SubtitleFontSize
		}
		if t.SubtitleFontWeight.Set {
			out.SubtitleFontWeight = t.SubtitleFontWeight
		}
		if t.SubtitleFontStyle != "" {
			out.SubtitleFontStyle = t.SubtitleFontStyle
		}
		if t.SubtitleColor != "" {
			out.SubtitleColor = t.SubtitleColor
		}
		if t.SubtitlePadding != nil {
			out.SubtitlePadding = t.SubtitlePadding
		}
		if t.Offset != nil {
			out.Offset = t.Offset
		}
		if t.DX != nil {
			out.DX = t.DX
		}
		if t.DY != nil {
			out.DY = t.DY
		}
		if t.Limit != nil {
			out.Limit = t.Limit
		}
	}
	out.Font = cmp.Or(out.Font, c.Font, DefaultFont)
	out.SubtitleFont = cmp.Or(out.SubtitleFont, out.Font, c.Font, DefaultFont)
	return out
}

func mergeViewConfig(dst, src *ViewConfig) {
	if src.ContinuousWidth != nil {
		dst.ContinuousWidth = src.ContinuousWidth
	}
	if src.ContinuousHeight != nil {
		dst.ContinuousHeight = src.ContinuousHeight
	}
	if src.DiscreteWidth != nil && src.DiscreteWidth.Set {
		dst.DiscreteWidth = src.DiscreteWidth
	}
	if src.DiscreteHeight != nil && src.DiscreteHeight.Set {
		dst.DiscreteHeight = src.DiscreteHeight
	}
	if src.Step != nil {
		dst.Step = src.Step
	}
	if src.Stroke.Set {
		dst.Stroke = src.Stroke
	}
	if src.StrokeWidth != nil {
		dst.StrokeWidth = src.StrokeWidth
	}
	if src.Fill.Set {
		dst.Fill = src.Fill
	}
	if src.CornerRadius != nil {
		dst.CornerRadius = src.CornerRadius
	}
}

func mergeTitleConfig(dst, src *TitleConfig) {
	if src.Anchor != "" {
		dst.Anchor = src.Anchor
	}
	if src.Orient != "" {
		dst.Orient = src.Orient
	}
	if src.Align != "" {
		dst.Align = src.Align
	}
	if src.Frame != "" {
		dst.Frame = src.Frame
	}
	if src.Font != "" {
		dst.Font = src.Font
	}
	if src.FontSize != nil {
		dst.FontSize = src.FontSize
	}
	if src.FontWeight.Set {
		dst.FontWeight = src.FontWeight
	}
	if src.FontStyle != "" {
		dst.FontStyle = src.FontStyle
	}
	if src.Color != "" {
		dst.Color = src.Color
	}
	if src.SubtitleFont != "" {
		dst.SubtitleFont = src.SubtitleFont
	}
	if src.SubtitleFontSize != nil {
		dst.SubtitleFontSize = src.SubtitleFontSize
	}
	if src.SubtitleFontWeight.Set {
		dst.SubtitleFontWeight = src.SubtitleFontWeight
	}
	if src.SubtitleFontStyle != "" {
		dst.SubtitleFontStyle = src.SubtitleFontStyle
	}
	if src.SubtitleColor != "" {
		dst.SubtitleColor = src.SubtitleColor
	}
	if src.SubtitlePadding != nil {
		dst.SubtitlePadding = src.SubtitlePadding
	}
	if src.Offset != nil {
		dst.Offset = src.Offset
	}
	if src.DX != nil {
		dst.DX = src.DX
	}
	if src.DY != nil {
		dst.DY = src.DY
	}
	if src.Limit != nil {
		dst.Limit = src.Limit
	}
}

func mergeAxisConfig(dst, src *AxisConfig) {
	if src.Orient != "" {
		dst.Orient = src.Orient
	}
	if src.Offset != nil {
		dst.Offset = src.Offset
	}
	if src.ZIndex != nil {
		dst.ZIndex = src.ZIndex
	}
	if src.MinExtent != nil {
		dst.MinExtent = src.MinExtent
	}
	if src.MaxExtent != nil {
		dst.MaxExtent = src.MaxExtent
	}
	if src.Domain != nil {
		dst.Domain = src.Domain
	}
	if src.DomainColor != "" {
		dst.DomainColor = src.DomainColor
	}
	if src.DomainWidth != nil {
		dst.DomainWidth = src.DomainWidth
	}
	if src.DomainOpacity != nil {
		dst.DomainOpacity = src.DomainOpacity
	}
	if len(src.DomainDash) > 0 {
		dst.DomainDash = src.DomainDash
	}
	if src.Ticks != nil {
		dst.Ticks = src.Ticks
	}
	if src.TickColor != "" {
		dst.TickColor = src.TickColor
	}
	if src.TickSize != nil {
		dst.TickSize = src.TickSize
	}
	if src.TickWidth != nil {
		dst.TickWidth = src.TickWidth
	}
	if src.TickOpacity != nil {
		dst.TickOpacity = src.TickOpacity
	}
	if src.TickCount != nil && src.TickCount.Set {
		dst.TickCount = src.TickCount
	}
	if src.TickMinStep != nil {
		dst.TickMinStep = src.TickMinStep
	}
	if src.TickExtra != nil {
		dst.TickExtra = src.TickExtra
	}
	if src.TickRound != nil {
		dst.TickRound = src.TickRound
	}
	if src.Values.Set {
		dst.Values = src.Values
	}
	if src.Grid != nil {
		dst.Grid = src.Grid
	}
	if src.GridColor != "" {
		dst.GridColor = src.GridColor
	}
	if len(src.GridDash) > 0 {
		dst.GridDash = src.GridDash
	}
	if src.GridWidth != nil {
		dst.GridWidth = src.GridWidth
	}
	if src.GridOpacity != nil {
		dst.GridOpacity = src.GridOpacity
	}
	if src.Labels != nil {
		dst.Labels = src.Labels
	}
	if src.LabelColor != "" {
		dst.LabelColor = src.LabelColor
	}
	if src.LabelFont != "" {
		dst.LabelFont = src.LabelFont
	}
	if src.LabelFontSize != nil {
		dst.LabelFontSize = src.LabelFontSize
	}
	if src.LabelFontWeight.Set {
		dst.LabelFontWeight = src.LabelFontWeight
	}
	if src.LabelFontStyle != "" {
		dst.LabelFontStyle = src.LabelFontStyle
	}
	if src.LabelAngle != nil {
		dst.LabelAngle = src.LabelAngle
	}
	if src.LabelLimit != nil {
		dst.LabelLimit = src.LabelLimit
	}
	if src.LabelPadding != nil {
		dst.LabelPadding = src.LabelPadding
	}
	if src.LabelFlush.Set {
		dst.LabelFlush = src.LabelFlush
	}
	if src.LabelFlushOffset != nil {
		dst.LabelFlushOffset = src.LabelFlushOffset
	}
	if src.LabelOverlap.Set {
		dst.LabelOverlap = src.LabelOverlap
	}
	if src.LabelAlign != "" {
		dst.LabelAlign = src.LabelAlign
	}
	if src.LabelBaseline != "" {
		dst.LabelBaseline = src.LabelBaseline
	}
	if src.LabelSeparation != nil {
		dst.LabelSeparation = src.LabelSeparation
	}
	if src.LabelExpr != "" {
		dst.LabelExpr = src.LabelExpr
	}
	if src.Title.Set {
		dst.Title = src.Title
	}
	if src.TitleColor != "" {
		dst.TitleColor = src.TitleColor
	}
	if src.TitleFont != "" {
		dst.TitleFont = src.TitleFont
	}
	if src.TitleFontSize != nil {
		dst.TitleFontSize = src.TitleFontSize
	}
	if src.TitleFontWeight.Set {
		dst.TitleFontWeight = src.TitleFontWeight
	}
	if src.TitleFontStyle != "" {
		dst.TitleFontStyle = src.TitleFontStyle
	}
	if src.TitlePadding != nil {
		dst.TitlePadding = src.TitlePadding
	}
	if src.TitleLimit != nil {
		dst.TitleLimit = src.TitleLimit
	}
	if src.TitleAnchor != "" {
		dst.TitleAnchor = src.TitleAnchor
	}
	if src.TitleAngle != nil {
		dst.TitleAngle = src.TitleAngle
	}
	if src.TitleAlign != "" {
		dst.TitleAlign = src.TitleAlign
	}
	if src.TitleBaseline != "" {
		dst.TitleBaseline = src.TitleBaseline
	}
	if src.TitleX != nil {
		dst.TitleX = src.TitleX
	}
	if src.TitleY != nil {
		dst.TitleY = src.TitleY
	}
	if src.Format != "" {
		dst.Format = src.Format
	}
	if src.FormatType != "" {
		dst.FormatType = src.FormatType
	}
	if src.ShortTimeLabels != nil {
		dst.ShortTimeLabels = src.ShortTimeLabels
	}
}

func mergeLegendConfig(dst, src *LegendConfig) {
	if src.Disable != nil {
		dst.Disable = src.Disable
	}
	if src.Orient != "" {
		dst.Orient = src.Orient
	}
	if src.Direction != "" {
		dst.Direction = src.Direction
	}
	if src.Type != "" {
		dst.Type = src.Type
	}
	if src.SymbolType != "" {
		dst.SymbolType = src.SymbolType
	}
	if src.SymbolSize != nil {
		dst.SymbolSize = src.SymbolSize
	}
	if src.SymbolStrokeWidth != nil {
		dst.SymbolStrokeWidth = src.SymbolStrokeWidth
	}
	if src.SymbolOpacity != nil {
		dst.SymbolOpacity = src.SymbolOpacity
	}
	if src.SymbolFillColor != "" {
		dst.SymbolFillColor = src.SymbolFillColor
	}
	if src.SymbolStrokeColor != "" {
		dst.SymbolStrokeColor = src.SymbolStrokeColor
	}
	if src.LabelColor != "" {
		dst.LabelColor = src.LabelColor
	}
	if src.LabelFont != "" {
		dst.LabelFont = src.LabelFont
	}
	if src.LabelFontSize != nil {
		dst.LabelFontSize = src.LabelFontSize
	}
	if src.LabelFontWeight.Set {
		dst.LabelFontWeight = src.LabelFontWeight
	}
	if src.LabelLimit != nil {
		dst.LabelLimit = src.LabelLimit
	}
	if src.LabelOffset != nil {
		dst.LabelOffset = src.LabelOffset
	}
	if src.Title.Set {
		dst.Title = src.Title
	}
	if src.TitleColor != "" {
		dst.TitleColor = src.TitleColor
	}
	if src.TitleFont != "" {
		dst.TitleFont = src.TitleFont
	}
	if src.TitleFontSize != nil {
		dst.TitleFontSize = src.TitleFontSize
	}
	if src.TitleFontWeight.Set {
		dst.TitleFontWeight = src.TitleFontWeight
	}
	if src.TitleLimit != nil {
		dst.TitleLimit = src.TitleLimit
	}
	if src.TitlePadding != nil {
		dst.TitlePadding = src.TitlePadding
	}
	if src.TitleAnchor != "" {
		dst.TitleAnchor = src.TitleAnchor
	}
	if src.GradientLength != nil {
		dst.GradientLength = src.GradientLength
	}
	if src.GradientThickness != nil {
		dst.GradientThickness = src.GradientThickness
	}
	if src.GradientStrokeColor != "" {
		dst.GradientStrokeColor = src.GradientStrokeColor
	}
	if src.GradientStrokeWidth != nil {
		dst.GradientStrokeWidth = src.GradientStrokeWidth
	}
	if src.Padding != nil {
		dst.Padding = src.Padding
	}
	if src.Offset != nil {
		dst.Offset = src.Offset
	}
	if src.RowPadding != nil {
		dst.RowPadding = src.RowPadding
	}
	if src.ColumnPadding != nil {
		dst.ColumnPadding = src.ColumnPadding
	}
	if src.Columns != nil {
		dst.Columns = src.Columns
	}
	if src.CornerRadius != nil {
		dst.CornerRadius = src.CornerRadius
	}
	if src.FillColor != "" {
		dst.FillColor = src.FillColor
	}
	if src.StrokeColor != "" {
		dst.StrokeColor = src.StrokeColor
	}
	if src.Format != "" {
		dst.Format = src.Format
	}
	if src.FormatType != "" {
		dst.FormatType = src.FormatType
	}
	if src.Values.Set {
		dst.Values = src.Values
	}
}

func mergeHeaderConfig(dst, src *HeaderConfig) {
	if src.Title.Set {
		dst.Title = src.Title
	}
	if src.TitleColor != "" {
		dst.TitleColor = src.TitleColor
	}
	if src.TitleFont != "" {
		dst.TitleFont = src.TitleFont
	}
	if src.TitleFontSize != nil {
		dst.TitleFontSize = src.TitleFontSize
	}
	if src.TitleFontWeight.Set {
		dst.TitleFontWeight = src.TitleFontWeight
	}
	if src.TitlePadding != nil {
		dst.TitlePadding = src.TitlePadding
	}
	if src.TitleLimit != nil {
		dst.TitleLimit = src.TitleLimit
	}
	if src.TitleOrient != "" {
		dst.TitleOrient = src.TitleOrient
	}
	if src.TitleAnchor != "" {
		dst.TitleAnchor = src.TitleAnchor
	}
	if src.Labels != nil {
		dst.Labels = src.Labels
	}
	if src.LabelColor != "" {
		dst.LabelColor = src.LabelColor
	}
	if src.LabelFont != "" {
		dst.LabelFont = src.LabelFont
	}
	if src.LabelFontSize != nil {
		dst.LabelFontSize = src.LabelFontSize
	}
	if src.LabelFontWeight.Set {
		dst.LabelFontWeight = src.LabelFontWeight
	}
	if src.LabelAngle != nil {
		dst.LabelAngle = src.LabelAngle
	}
	if src.LabelPadding != nil {
		dst.LabelPadding = src.LabelPadding
	}
	if src.LabelLimit != nil {
		dst.LabelLimit = src.LabelLimit
	}
	if src.LabelOrient != "" {
		dst.LabelOrient = src.LabelOrient
	}
	if src.LabelAlign != "" {
		dst.LabelAlign = src.LabelAlign
	}
	if src.Format != "" {
		dst.Format = src.Format
	}
	if src.FormatType != "" {
		dst.FormatType = src.FormatType
	}
}

func mergeMarkConfig(dst, src *MarkConfig) {
	if src.Color != "" {
		dst.Color = src.Color
	}
	if src.Fill.Set {
		dst.Fill = src.Fill
	}
	if src.FillOpacity != nil {
		dst.FillOpacity = src.FillOpacity
	}
	if src.Stroke.Set {
		dst.Stroke = src.Stroke
	}
	if src.StrokeWidth != nil {
		dst.StrokeWidth = src.StrokeWidth
	}
	if src.StrokeOpacity != nil {
		dst.StrokeOpacity = src.StrokeOpacity
	}
	if len(src.StrokeDash) > 0 {
		dst.StrokeDash = src.StrokeDash
	}
	if src.StrokeCap != "" {
		dst.StrokeCap = src.StrokeCap
	}
	if src.StrokeJoin != "" {
		dst.StrokeJoin = src.StrokeJoin
	}
	if src.Opacity != nil {
		dst.Opacity = src.Opacity
	}
	if src.Filled != nil {
		dst.Filled = src.Filled
	}
	if src.Size != nil {
		dst.Size = src.Size
	}
	if src.Shape != "" {
		dst.Shape = src.Shape
	}
	if src.Width != nil {
		dst.Width = src.Width
	}
	if src.Height != nil {
		dst.Height = src.Height
	}
	if src.Thickness != nil {
		dst.Thickness = src.Thickness
	}
	if src.Orient != "" {
		dst.Orient = src.Orient
	}
	if src.CornerRadius != nil {
		dst.CornerRadius = src.CornerRadius
	}
	if src.CornerRadiusEnd != nil {
		dst.CornerRadiusEnd = src.CornerRadiusEnd
	}
	if src.CornerRadiusTopLeft != nil {
		dst.CornerRadiusTopLeft = src.CornerRadiusTopLeft
	}
	if src.CornerRadiusTopRight != nil {
		dst.CornerRadiusTopRight = src.CornerRadiusTopRight
	}
	if src.CornerRadiusBottomLeft != nil {
		dst.CornerRadiusBottomLeft = src.CornerRadiusBottomLeft
	}
	if src.CornerRadiusBottomRight != nil {
		dst.CornerRadiusBottomRight = src.CornerRadiusBottomRight
	}
	if src.BinSpacing != nil {
		dst.BinSpacing = src.BinSpacing
	}
	if src.ContinuousBandSize != nil {
		dst.ContinuousBandSize = src.ContinuousBandSize
	}
	if src.DiscreteBandSize != nil {
		dst.DiscreteBandSize = src.DiscreteBandSize
	}
	if src.Interpolate != "" {
		dst.Interpolate = src.Interpolate
	}
	if src.Tension != nil {
		dst.Tension = src.Tension
	}
	if src.Point.Set {
		dst.Point = src.Point
	}
	if src.Line.Set {
		dst.Line = src.Line
	}
	if src.Font != "" {
		dst.Font = src.Font
	}
	if src.FontSize != nil {
		dst.FontSize = src.FontSize
	}
	if src.FontWeight.Set {
		dst.FontWeight = src.FontWeight
	}
	if src.FontStyle != "" {
		dst.FontStyle = src.FontStyle
	}
	if src.Align != "" {
		dst.Align = src.Align
	}
	if src.Baseline != "" {
		dst.Baseline = src.Baseline
	}
	if src.DX != nil {
		dst.DX = src.DX
	}
	if src.DY != nil {
		dst.DY = src.DY
	}
	if src.Angle != nil {
		dst.Angle = src.Angle
	}
	if src.Limit != nil {
		dst.Limit = src.Limit
	}
	if src.Ellipsis != "" {
		dst.Ellipsis = src.Ellipsis
	}
	if src.Text.Set {
		dst.Text = src.Text
	}
	if src.Radius != nil {
		dst.Radius = src.Radius
	}
	if src.Radius2 != nil {
		dst.Radius2 = src.Radius2
	}
	if src.InnerRadius != nil {
		dst.InnerRadius = src.InnerRadius
	}
	if src.OuterRadius != nil {
		dst.OuterRadius = src.OuterRadius
	}
	if src.Theta != nil {
		dst.Theta = src.Theta
	}
	if src.Theta2 != nil {
		dst.Theta2 = src.Theta2
	}
	if src.PadAngle != nil {
		dst.PadAngle = src.PadAngle
	}
	if src.X != nil {
		dst.X = src.X
	}
	if src.X2 != nil {
		dst.X2 = src.X2
	}
	if src.Y != nil {
		dst.Y = src.Y
	}
	if src.Y2 != nil {
		dst.Y2 = src.Y2
	}
	if src.Clip != nil {
		dst.Clip = src.Clip
	}
	if src.Extent.Set {
		dst.Extent = src.Extent
	}
	if src.Box.Set {
		dst.Box = src.Box
	}
	if src.Median.Set {
		dst.Median = src.Median
	}
	if src.Rule.Set {
		dst.Rule = src.Rule
	}
	if src.Ticks.Set {
		dst.Ticks = src.Ticks
	}
	if src.Outliers.Set {
		dst.Outliers = src.Outliers
	}
	if src.Borders.Set {
		dst.Borders = src.Borders
	}
}

func mergeScaleConfig(dst, src *ScaleConfig) {
	if src.BarBandPaddingInner != nil {
		dst.BarBandPaddingInner = src.BarBandPaddingInner
	}
	if src.BandPaddingInner != nil {
		dst.BandPaddingInner = src.BandPaddingInner
	}
	if src.BandPaddingOuter != nil {
		dst.BandPaddingOuter = src.BandPaddingOuter
	}
	if src.OffsetBandPaddingInner != nil {
		dst.OffsetBandPaddingInner = src.OffsetBandPaddingInner
	}
	if src.OffsetBandPaddingOuter != nil {
		dst.OffsetBandPaddingOuter = src.OffsetBandPaddingOuter
	}
	if src.ContinuousPadding != nil {
		dst.ContinuousPadding = src.ContinuousPadding
	}
	if src.PointPadding != nil {
		dst.PointPadding = src.PointPadding
	}
	if src.MaxBandSize != nil {
		dst.MaxBandSize = src.MaxBandSize
	}
	if src.MinBandSize != nil {
		dst.MinBandSize = src.MinBandSize
	}
	if src.MaxFontSize != nil {
		dst.MaxFontSize = src.MaxFontSize
	}
	if src.MinFontSize != nil {
		dst.MinFontSize = src.MinFontSize
	}
	if src.MaxOpacity != nil {
		dst.MaxOpacity = src.MaxOpacity
	}
	if src.MinOpacity != nil {
		dst.MinOpacity = src.MinOpacity
	}
	if src.MaxSize != nil {
		dst.MaxSize = src.MaxSize
	}
	if src.MinSize != nil {
		dst.MinSize = src.MinSize
	}
	if src.MaxStrokeWidth != nil {
		dst.MaxStrokeWidth = src.MaxStrokeWidth
	}
	if src.MinStrokeWidth != nil {
		dst.MinStrokeWidth = src.MinStrokeWidth
	}
	if src.QuantileCount != nil {
		dst.QuantileCount = src.QuantileCount
	}
	if src.QuantizeCount != nil {
		dst.QuantizeCount = src.QuantizeCount
	}
	if src.Round != nil {
		dst.Round = src.Round
	}
	if src.XReverse != nil {
		dst.XReverse = src.XReverse
	}
}

func mergeRangeConfig(dst, src *RangeConfig) {
	if len(src.Category) > 0 {
		dst.Category = src.Category
	}
	if len(src.Ordinal) > 0 {
		dst.Ordinal = src.Ordinal
	}
	if len(src.Ramp) > 0 {
		dst.Ramp = src.Ramp
	}
	if len(src.Diverging) > 0 {
		dst.Diverging = src.Diverging
	}
	if len(src.Heatmap) > 0 {
		dst.Heatmap = src.Heatmap
	}
	if len(src.Symbol) > 0 {
		dst.Symbol = src.Symbol
	}
}

func mergeCompositionConfig(dst, src *CompositionConfig) {
	if src.Spacing != nil {
		dst.Spacing = src.Spacing
	}
	if src.Columns != nil {
		dst.Columns = src.Columns
	}
}

func ptrFloat(v float64) *float64 { return &v }
func ptrBool(v bool) *bool        { return &v }
func ptrInt(v int) *int           { return &v }
