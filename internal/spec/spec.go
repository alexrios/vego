package spec

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"strings"
)

// MaxNestingDepth caps recursive view composition nesting (layer/facet/concat/repeat).
const MaxNestingDepth = 16

// Spec is a Vega-Lite v5 view specification (unit, layer, facet, concat, or repeat).
type Spec struct {
	Schema      string    `json:"$schema"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Background  string    `json:"background"`
	Padding     *Padding  `json:"padding"`
	Autosize    *Autosize `json:"autosize"`

	Title  *Title    `json:"title"`
	Width  *SizeSpec `json:"width"`
	Height *SizeSpec `json:"height"`

	Data       *Data                     `json:"data"`
	Datasets   map[string]jsontext.Value `json:"datasets"`
	Transform  []Transform               `json:"transform"`
	Projection *Projection               `json:"projection"`
	Params     []Param                   `json:"params"`

	Mark     *MarkDef  `json:"mark"`
	Encoding *Encoding `json:"encoding"`

	Layer   []*Spec  `json:"layer"`
	HConcat []*Spec  `json:"hconcat"`
	VConcat []*Spec  `json:"vconcat"`
	Concat  []*Spec  `json:"concat"`
	Columns int      `json:"columns"`
	Spacing *float64 `json:"spacing"`
	Align   AnyValue `json:"align"`
	Bounds  string   `json:"bounds"`
	Center  AnyValue `json:"center"`

	Facet  *FacetDef  `json:"facet"`
	Repeat *RepeatDef `json:"repeat"`
	Spec   *Spec      `json:"spec"`

	Resolve *Resolve `json:"resolve"`

	ConfigRaw map[string]any `json:"config"`
	Config    *Config        `json:"-"`
}

// Param represents a basic Vega-Lite v5 parameter (value/expr).
type Param struct {
	Name  string   `json:"name"`
	Value AnyValue `json:"value"`
	Expr  string   `json:"expr"`
}

// Title represents a Vega-Lite title (string, []string, null, or TitleParams object).
type Title struct {
	Set      bool
	Null     bool
	Text     StringOrStrings `json:"text"`
	Subtitle StringOrStrings `json:"subtitle"`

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

func (t *Title) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	t.Set = true
	if bytes.Equal(trimmed, []byte("null")) {
		t.Null = true
		return nil
	}
	if len(trimmed) > 0 && (trimmed[0] == '"' || trimmed[0] == '[') {
		var lines StringOrStrings
		if err := json.Unmarshal(trimmed, &lines); err != nil {
			return fmt.Errorf("invalid title: %w", err)
		}
		t.Text = lines
		return nil
	}
	if len(trimmed) > 0 && trimmed[0] == '{' {
		type titleAlias Title
		var alias titleAlias
		if err := json.Unmarshal(trimmed, &alias); err != nil {
			return fmt.Errorf("invalid title object: %w", err)
		}
		*t = Title(alias)
		t.Set = true
		return nil
	}
	return fmt.Errorf("invalid title JSON: expected string, array, object, or null")
}

// MarkDef represents a Vega-Lite mark string or mark definition object.
type MarkDef struct {
	Set   bool
	Type  string          `json:"type"`
	Style StringOrStrings `json:"style"`
	MarkConfig
}

func (m *MarkDef) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	m.Set = true
	if bytes.Equal(trimmed, []byte("null")) {
		m.Type = ""
		return nil
	}
	if len(trimmed) > 0 && trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return fmt.Errorf("invalid mark string: %w", err)
		}
		m.Type = s
		return nil
	}
	if len(trimmed) > 0 && trimmed[0] == '{' {
		var header struct {
			Type  string          `json:"type"`
			Style StringOrStrings `json:"style"`
		}
		if err := json.Unmarshal(trimmed, &header); err != nil {
			return fmt.Errorf("invalid mark object: %w", err)
		}
		var mc MarkConfig
		if err := json.Unmarshal(trimmed, &mc); err != nil {
			return fmt.Errorf("invalid mark config properties: %w", err)
		}
		m.Type = header.Type
		m.Style = header.Style
		m.MarkConfig = mc
		return nil
	}
	return fmt.Errorf("invalid mark: expected string or object")
}

// Data represents a Vega-Lite data source.
type Data struct {
	Name      string             `json:"name"`
	URL       string             `json:"url"`
	Values    jsontext.Value     `json:"values"`
	Format    *DataFormat        `json:"format"`
	Sequence  *SequenceGenerator `json:"sequence"`
	Sphere    AnyValue           `json:"sphere"`
	Graticule AnyValue           `json:"graticule"`
}

// DataFormat specifies parsing format options for inline or external data.
type DataFormat struct {
	Type      string      `json:"type"`
	Property  string      `json:"property"`
	Feature   string      `json:"feature"`
	Mesh      string      `json:"mesh"`
	Delimiter string      `json:"delimiter"`
	Parse     ParseFormat `json:"parse"`
}

// ParseFormat handles data.format.parse (map[string]string, "auto", or null).
type ParseFormat struct {
	Set    bool
	Null   bool
	Auto   bool
	Fields map[string]string
}

func (p *ParseFormat) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	p.Set = true
	if bytes.Equal(trimmed, []byte("null")) {
		p.Null = true
		return nil
	}
	if len(trimmed) > 0 && trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return err
		}
		if strings.EqualFold(s, "auto") {
			p.Auto = true
		}
		return nil
	}
	var m map[string]string
	if err := json.Unmarshal(trimmed, &m); err != nil {
		return fmt.Errorf("invalid data.format.parse: %w", err)
	}
	p.Fields = m
	return nil
}

// SequenceGenerator generates a numeric sequence dataset.
type SequenceGenerator struct {
	Start float64  `json:"start"`
	Stop  float64  `json:"stop"`
	Step  *float64 `json:"step"`
	As    string   `json:"as"`
}

// Projection represents a Vega-Lite cartographic projection definition.
type Projection struct {
	Type        string      `json:"type"`
	Center      []float64   `json:"center"`
	ClipAngle   *float64    `json:"clipAngle"`
	ClipExtent  [][]float64 `json:"clipExtent"`
	Parallels   []float64   `json:"parallels"`
	PointRadius *float64    `json:"pointRadius"`
	Precision   *float64    `json:"precision"`
	ReflectX    *bool       `json:"reflectX"`
	ReflectY    *bool       `json:"reflectY"`
	Rotate      []float64   `json:"rotate"`
	Scale       *float64    `json:"scale"`
	Translate   []float64   `json:"translate"`
	Fit         AnyValue    `json:"fit"`
	Extent      [][]float64 `json:"extent"`
	Size        []float64   `json:"size"`
}

// Resolve configures scale, axis, and legend sharing across compositions.
type Resolve struct {
	Scale  map[string]string `json:"scale"`
	Axis   map[string]string `json:"axis"`
	Legend map[string]string `json:"legend"`
}

// FacetDef represents either a wrapped facet channel or {row, column} facet channels.
type FacetDef struct {
	Single *ChannelDef
	Row    *ChannelDef
	Column *ChannelDef
}

func (f *FacetDef) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	var probe struct {
		Row    *ChannelDef `json:"row"`
		Column *ChannelDef `json:"column"`
		Field  AnyValue    `json:"field"`
	}
	if err := json.Unmarshal(trimmed, &probe); err != nil {
		return fmt.Errorf("invalid facet definition: %w", err)
	}
	if probe.Row != nil || probe.Column != nil {
		f.Row = probe.Row
		f.Column = probe.Column
		return nil
	}
	var ch ChannelDef
	if err := json.Unmarshal(trimmed, &ch); err != nil {
		return fmt.Errorf("invalid facet channel: %w", err)
	}
	f.Single = &ch
	return nil
}

// RepeatDef represents a Vega-Lite repeat specification (array or {row, column, layer}).
type RepeatDef struct {
	List   []string
	Row    []string `json:"row"`
	Column []string `json:"column"`
	Layer  []string `json:"layer"`
}

func (r *RepeatDef) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var list []string
		if err := json.Unmarshal(trimmed, &list); err != nil {
			return fmt.Errorf("invalid repeat array: %w", err)
		}
		r.List = list
		return nil
	}
	var obj struct {
		Row    []string `json:"row"`
		Column []string `json:"column"`
		Layer  []string `json:"layer"`
	}
	if err := json.Unmarshal(trimmed, &obj); err != nil {
		return fmt.Errorf("invalid repeat object: %w", err)
	}
	r.Row = obj.Row
	r.Column = obj.Column
	r.Layer = obj.Layer
	return nil
}

// Encoding holds all Vega-Lite v5 encoding channels.
type Encoding struct {
	X       *ChannelDef `json:"x"`
	Y       *ChannelDef `json:"y"`
	X2      *ChannelDef `json:"x2"`
	Y2      *ChannelDef `json:"y2"`
	XError  *ChannelDef `json:"xError"`
	YError  *ChannelDef `json:"yError"`
	XError2 *ChannelDef `json:"xError2"`
	YError2 *ChannelDef `json:"yError2"`
	XOffset *ChannelDef `json:"xOffset"`
	YOffset *ChannelDef `json:"yOffset"`

	Theta   *ChannelDef `json:"theta"`
	Theta2  *ChannelDef `json:"theta2"`
	Radius  *ChannelDef `json:"radius"`
	Radius2 *ChannelDef `json:"radius2"`

	Longitude  *ChannelDef `json:"longitude"`
	Latitude   *ChannelDef `json:"latitude"`
	Longitude2 *ChannelDef `json:"longitude2"`
	Latitude2  *ChannelDef `json:"latitude2"`

	Color         *ChannelDef `json:"color"`
	Fill          *ChannelDef `json:"fill"`
	Stroke        *ChannelDef `json:"stroke"`
	Opacity       *ChannelDef `json:"opacity"`
	FillOpacity   *ChannelDef `json:"fillOpacity"`
	StrokeOpacity *ChannelDef `json:"strokeOpacity"`
	StrokeWidth   *ChannelDef `json:"strokeWidth"`
	StrokeDash    *ChannelDef `json:"strokeDash"`
	Size          *ChannelDef `json:"size"`
	Shape         *ChannelDef `json:"shape"`
	Angle         *ChannelDef `json:"angle"`

	Text    *ChannelDef     `json:"text"`
	Detail  ChannelDefSlice `json:"detail"`
	Order   ChannelDefSlice `json:"order"`
	Key     *ChannelDef     `json:"key"`
	Tooltip ChannelDefSlice `json:"tooltip"`
	URL     *ChannelDef     `json:"url"`

	Row    *ChannelDef `json:"row"`
	Column *ChannelDef `json:"column"`
	Facet  *ChannelDef `json:"facet"`
}

// ChannelDefSlice unmarshals either a single ChannelDef object or an array of ChannelDefs.
type ChannelDefSlice []*ChannelDef

func (s *ChannelDefSlice) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		*s = nil
		return nil
	}
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var arr []*ChannelDef
		if err := json.Unmarshal(trimmed, &arr); err != nil {
			return fmt.Errorf("invalid channel array: %w", err)
		}
		*s = arr
		return nil
	}
	var single ChannelDef
	if err := json.Unmarshal(trimmed, &single); err != nil {
		return fmt.Errorf("invalid channel definition: %w", err)
	}
	*s = []*ChannelDef{&single}
	return nil
}

// ChannelDef represents a single encoding channel definition.
type ChannelDef struct {
	Field     string
	RepeatRef string // non-empty when field is {"repeat": "row"|"column"|"layer"|"repeat"}
	Datum     AnyValue
	Value     AnyValue

	Type      string
	Aggregate string
	Bin       *BinDef
	TimeUnit  *TimeUnitDef

	Title      NullableString
	Format     string
	FormatType string

	Scale      *ScaleDef
	ScaleNull  bool
	Axis       *AxisConfig
	AxisNull   bool
	Legend     *LegendConfig
	LegendNull bool
	Header     *HeaderConfig
	HeaderNull bool

	Sort         *SortDef
	Stack        *StackDef
	BandPosition *float64
	Impute       *ImputeParams

	Condition []ConditionalDef

	// Shorthand facet properties when used on row/column/facet channels
	Columns int
	Spacing *float64
	Align   string
	Bounds  string
	Center  *bool
}

func (c *ChannelDef) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	var raw struct {
		Field        AnyValue         `json:"field"`
		Datum        AnyValue         `json:"datum"`
		Value        AnyValue         `json:"value"`
		Type         string           `json:"type"`
		Aggregate    AnyValue         `json:"aggregate"`
		Bin          *BinDef          `json:"bin"`
		TimeUnit     *TimeUnitDef     `json:"timeUnit"`
		Title        NullableString   `json:"title"`
		Format       string           `json:"format"`
		FormatType   string           `json:"formatType"`
		Scale        AnyValue         `json:"scale"`
		Axis         AnyValue         `json:"axis"`
		Legend       AnyValue         `json:"legend"`
		Header       AnyValue         `json:"header"`
		Sort         AnyValue         `json:"sort"`
		Stack        AnyValue         `json:"stack"`
		BandPosition *float64         `json:"bandPosition"`
		Impute       *ImputeParams    `json:"impute"`
		Condition    ConditionalSlice `json:"condition"`
		Columns      int              `json:"columns"`
		Spacing      *float64         `json:"spacing"`
		Align        string           `json:"align"`
		Bounds       string           `json:"bounds"`
		Center       *bool            `json:"center"`
	}
	if err := json.Unmarshal(trimmed, &raw); err != nil {
		return fmt.Errorf("invalid encoding channel: %w", err)
	}

	if raw.Field.Set && !raw.Field.IsNull() {
		fTrim := bytes.TrimSpace(raw.Field.Raw)
		if len(fTrim) > 0 && fTrim[0] == '"' {
			if err := json.Unmarshal(fTrim, &c.Field); err != nil {
				return fmt.Errorf("invalid field name: %w", err)
			}
		} else if len(fTrim) > 0 && fTrim[0] == '{' {
			var rep struct {
				Repeat string `json:"repeat"`
			}
			if err := json.Unmarshal(fTrim, &rep); err != nil {
				return fmt.Errorf("invalid repeat field reference: %w", err)
			}
			c.RepeatRef = rep.Repeat
		}
	}

	c.Datum = raw.Datum
	c.Value = raw.Value
	c.Type = strings.ToLower(strings.TrimSpace(raw.Type))

	if raw.Aggregate.Set && !raw.Aggregate.IsNull() {
		aTrim := bytes.TrimSpace(raw.Aggregate.Raw)
		if len(aTrim) > 0 && aTrim[0] == '"' {
			_ = json.Unmarshal(aTrim, &c.Aggregate)
		} else if len(aTrim) > 0 && aTrim[0] == '{' {
			var aggObj struct {
				Argmin string `json:"argmin"`
				Argmax string `json:"argmax"`
			}
			if err := json.Unmarshal(aTrim, &aggObj); err == nil {
				if aggObj.Argmin != "" {
					c.Aggregate = "argmin:" + aggObj.Argmin
				} else if aggObj.Argmax != "" {
					c.Aggregate = "argmax:" + aggObj.Argmax
				}
			}
		}
	}

	c.Bin = raw.Bin
	c.TimeUnit = raw.TimeUnit
	c.Title = raw.Title
	c.Format = raw.Format
	c.FormatType = raw.FormatType

	if raw.Scale.Set {
		if raw.Scale.IsNull() {
			c.ScaleNull = true
		} else {
			var sc ScaleDef
			if err := json.Unmarshal(raw.Scale.Raw, &sc); err != nil {
				return fmt.Errorf("invalid scale: %w", err)
			}
			c.Scale = &sc
		}
	}
	if raw.Axis.Set {
		if raw.Axis.IsNull() || bytes.Equal(bytes.TrimSpace(raw.Axis.Raw), []byte("false")) {
			c.AxisNull = true
		} else if !bytes.Equal(bytes.TrimSpace(raw.Axis.Raw), []byte("true")) {
			var ax AxisConfig
			if err := json.Unmarshal(raw.Axis.Raw, &ax); err != nil {
				return fmt.Errorf("invalid axis: %w", err)
			}
			c.Axis = &ax
		}
	}
	if raw.Legend.Set {
		if raw.Legend.IsNull() || bytes.Equal(bytes.TrimSpace(raw.Legend.Raw), []byte("false")) {
			c.LegendNull = true
		} else if !bytes.Equal(bytes.TrimSpace(raw.Legend.Raw), []byte("true")) {
			var lg LegendConfig
			if err := json.Unmarshal(raw.Legend.Raw, &lg); err != nil {
				return fmt.Errorf("invalid legend: %w", err)
			}
			c.Legend = &lg
		}
	}
	if raw.Header.Set {
		if raw.Header.IsNull() || bytes.Equal(bytes.TrimSpace(raw.Header.Raw), []byte("false")) {
			c.HeaderNull = true
		} else if !bytes.Equal(bytes.TrimSpace(raw.Header.Raw), []byte("true")) {
			var hd HeaderConfig
			if err := json.Unmarshal(raw.Header.Raw, &hd); err != nil {
				return fmt.Errorf("invalid header: %w", err)
			}
			c.Header = &hd
		}
	}

	if raw.Sort.Set {
		var sd SortDef
		if err := sd.UnmarshalJSON(raw.Sort.Raw); err != nil {
			return fmt.Errorf("invalid sort: %w", err)
		}
		c.Sort = &sd
	}
	if raw.Stack.Set {
		var st StackDef
		if err := st.UnmarshalJSON(raw.Stack.Raw); err != nil {
			return fmt.Errorf("invalid stack: %w", err)
		}
		c.Stack = &st
	}
	c.BandPosition = raw.BandPosition
	c.Impute = raw.Impute
	c.Condition = raw.Condition
	c.Columns = raw.Columns
	c.Spacing = raw.Spacing
	c.Align = raw.Align
	c.Bounds = raw.Bounds
	c.Center = raw.Center
	return nil
}

// ConditionalDef represents a single conditional encoding branch.
type ConditionalDef struct {
	Test      AnyValue  `json:"test"`
	Param     string    `json:"param"`
	Value     AnyValue  `json:"value"`
	Field     string    `json:"field"`
	Datum     AnyValue  `json:"datum"`
	Type      string    `json:"type"`
	Aggregate string    `json:"aggregate"`
	Format    string    `json:"format"`
	Scale     *ScaleDef `json:"scale"`
}

// ConditionalSlice unmarshals either one ConditionalDef or an array of ConditionalDefs.
type ConditionalSlice []ConditionalDef

func (cs *ConditionalSlice) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		*cs = nil
		return nil
	}
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var arr []ConditionalDef
		if err := json.Unmarshal(trimmed, &arr); err != nil {
			return fmt.Errorf("invalid condition array: %w", err)
		}
		*cs = arr
		return nil
	}
	var single ConditionalDef
	if err := json.Unmarshal(trimmed, &single); err != nil {
		return fmt.Errorf("invalid condition object: %w", err)
	}
	*cs = []ConditionalDef{single}
	return nil
}

// ScaleDef represents encoding.<channel>.scale.
type ScaleDef struct {
	Type         string     `json:"type"`
	Domain       AnyValue   `json:"domain"`
	DomainMin    *float64   `json:"domainMin"`
	DomainMax    *float64   `json:"domainMax"`
	DomainMid    *float64   `json:"domainMid"`
	Range        AnyValue   `json:"range"`
	RangeMin     AnyValue   `json:"rangeMin"`
	RangeMax     AnyValue   `json:"rangeMax"`
	Scheme       *SchemeDef `json:"scheme"`
	Reverse      *bool      `json:"reverse"`
	Zero         *bool      `json:"zero"`
	Nice         AnyValue   `json:"nice"`
	Clamp        *bool      `json:"clamp"`
	Round        *bool      `json:"round"`
	Padding      *float64   `json:"padding"`
	PaddingInner *float64   `json:"paddingInner"`
	PaddingOuter *float64   `json:"paddingOuter"`
	Align        *float64   `json:"align"`
	Base         *float64   `json:"base"`
	Exponent     *float64   `json:"exponent"`
	Constant     *float64   `json:"constant"`
	Bins         AnyValue   `json:"bins"`
	Interpolate  string     `json:"interpolate"`
}

// SchemeDef unmarshals scale.scheme as a string or object {name, count, extent}.
type SchemeDef struct {
	Name   string    `json:"name"`
	Count  int       `json:"count"`
	Extent []float64 `json:"extent"`
}

func (s *SchemeDef) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	if len(trimmed) > 0 && trimmed[0] == '"' {
		var name string
		if err := json.Unmarshal(trimmed, &name); err != nil {
			return fmt.Errorf("invalid scheme string: %w", err)
		}
		s.Name = name
		return nil
	}
	type schemeAlias SchemeDef
	var alias schemeAlias
	if err := json.Unmarshal(trimmed, &alias); err != nil {
		return fmt.Errorf("invalid scheme object: %w", err)
	}
	*s = SchemeDef(alias)
	return nil
}

// BinDef unmarshals bin: true | false | "binned" | {maxbins, step, ...}.
type BinDef struct {
	Enabled bool
	Binned  bool
	MaxBins int       `json:"maxbins"`
	Step    *float64  `json:"step"`
	Steps   []float64 `json:"steps"`
	MinStep *float64  `json:"minstep"`
	Extent  []float64 `json:"extent"`
	Nice    *bool     `json:"nice"`
	Divide  []float64 `json:"divide"`
	Anchor  *float64  `json:"anchor"`
	Base    *float64  `json:"base"`
}

func (b *BinDef) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) || bytes.Equal(trimmed, []byte("false")) {
		b.Enabled = false
		return nil
	}
	if bytes.Equal(trimmed, []byte("true")) {
		b.Enabled = true
		return nil
	}
	if len(trimmed) > 0 && trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return fmt.Errorf("invalid bin string: %w", err)
		}
		if strings.EqualFold(s, "binned") {
			b.Binned = true
			return nil
		}
		return fmt.Errorf("unsupported bin string %q", s)
	}
	type binAlias BinDef
	var alias binAlias
	if err := json.Unmarshal(trimmed, &alias); err != nil {
		return fmt.Errorf("invalid bin object: %w", err)
	}
	*b = BinDef(alias)
	b.Enabled = !b.Binned
	return nil
}

// TimeUnitDef unmarshals timeUnit: "yearmonth" | {unit, step, utc, maxbins}.
type TimeUnitDef struct {
	Unit    string `json:"unit"`
	Step    int    `json:"step"`
	UTC     bool   `json:"utc"`
	MaxBins int    `json:"maxbins"`
}

func (tu *TimeUnitDef) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	if len(trimmed) > 0 && trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return fmt.Errorf("invalid timeUnit string: %w", err)
		}
		tu.Unit = s
		if strings.HasPrefix(strings.ToLower(s), "utc") {
			tu.UTC = true
		}
		return nil
	}
	type tuAlias TimeUnitDef
	var alias tuAlias
	if err := json.Unmarshal(trimmed, &alias); err != nil {
		return fmt.Errorf("invalid timeUnit object: %w", err)
	}
	*tu = TimeUnitDef(alias)
	if strings.HasPrefix(strings.ToLower(tu.Unit), "utc") {
		tu.UTC = true
	}
	return nil
}

// FullName returns the canonical timeUnit name (preserving "utc" prefix if UTC is set).
func (tu *TimeUnitDef) FullName() string {
	if tu == nil || tu.Unit == "" {
		return ""
	}
	u := strings.ToLower(tu.Unit)
	if tu.UTC && !strings.HasPrefix(u, "utc") {
		return "utc" + u
	}
	return u
}

// SortDef represents encoding.<channel>.sort.
type SortDef struct {
	Disabled bool
	Order    string // "ascending", "descending"
	Encoding string // "x", "y", "color", etc. (parsed from "-x" -> Encoding:"x", Order:"descending")
	Field    string
	Op       string
	Values   []any // explicit ordered domain
}

func (s *SortDef) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		s.Disabled = true
		return nil
	}
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var vals []any
		if err := json.Unmarshal(trimmed, &vals); err != nil {
			return fmt.Errorf("invalid sort array: %w", err)
		}
		s.Values = vals
		return nil
	}
	if len(trimmed) > 0 && trimmed[0] == '"' {
		var str string
		if err := json.Unmarshal(trimmed, &str); err != nil {
			return fmt.Errorf("invalid sort string: %w", err)
		}
		switch str {
		case "ascending", "descending":
			s.Order = str
		default:
			if strings.HasPrefix(str, "-") {
				s.Order = "descending"
				s.Encoding = strings.TrimPrefix(str, "-")
			} else {
				s.Order = "ascending"
				s.Encoding = str
			}
		}
		return nil
	}
	var obj struct {
		Field    string `json:"field"`
		Encoding string `json:"encoding"`
		Op       string `json:"op"`
		Order    string `json:"order"`
	}
	if err := json.Unmarshal(trimmed, &obj); err != nil {
		return fmt.Errorf("invalid sort object: %w", err)
	}
	s.Field = obj.Field
	s.Encoding = obj.Encoding
	s.Op = obj.Op
	s.Order = obj.Order
	return nil
}

// StackDef represents encoding.<channel>.stack: null | false | true | "zero" | "normalize" | "center".
type StackDef struct {
	Set      bool
	Disabled bool
	Mode     string // "zero", "normalize", "center"
}

func (s *StackDef) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	s.Set = true
	if bytes.Equal(trimmed, []byte("null")) || bytes.Equal(trimmed, []byte("false")) {
		s.Disabled = true
		s.Mode = ""
		return nil
	}
	if bytes.Equal(trimmed, []byte("true")) {
		s.Disabled = false
		s.Mode = "zero"
		return nil
	}
	var str string
	if err := json.Unmarshal(trimmed, &str); err != nil {
		return fmt.Errorf("invalid stack value: %w", err)
	}
	s.Mode = strings.ToLower(strings.TrimSpace(str))
	if s.Mode == "" || s.Mode == "none" {
		s.Disabled = true
		s.Mode = ""
	}
	return nil
}

// ImputeParams represents encoding-level impute configuration.
type ImputeParams struct {
	Method  string     `json:"method"`
	Value   AnyValue   `json:"value"`
	Frame   []*float64 `json:"frame"`
	KeyVals AnyValue   `json:"keyvals"`
}

// AggregateOpDef is one aggregation entry in aggregate/joinaggregate transforms.
type AggregateOpDef struct {
	Op    string `json:"op"`
	Field string `json:"field"`
	As    string `json:"as"`
}

// WindowFieldDef is one window operation in a window transform.
type WindowFieldDef struct {
	Op    string   `json:"op"`
	Field string   `json:"field"`
	Param *float64 `json:"param"`
	As    string   `json:"as"`
}

// SortField is one sort entry in window or stack transforms.
type SortField struct {
	Field string `json:"field"`
	Order string `json:"order"`
}

// LookupFrom specifies the secondary dataset for a lookup transform.
type LookupFrom struct {
	Data   *Data    `json:"data"`
	Key    string   `json:"key"`
	Fields []string `json:"fields"`
}

// Transform represents any Vega-Lite v5 view-level transform entry.
type Transform struct {
	Filter        AnyValue         `json:"filter"`
	Calculate     string           `json:"calculate"`
	As            StringOrStrings  `json:"as"`
	TimeUnit      *TimeUnitDef     `json:"timeUnit"`
	Field         string           `json:"field"`
	Bin           *BinDef          `json:"bin"`
	Aggregate     []AggregateOpDef `json:"aggregate"`
	JoinAggregate []AggregateOpDef `json:"joinaggregate"`
	GroupBy       []string         `json:"groupby"`
	Window        []WindowFieldDef `json:"window"`
	Frame         []*float64       `json:"frame"`
	Sort          []SortField      `json:"sort"`
	IgnorePeers   bool             `json:"ignorePeers"`
	Stack         string           `json:"stack"`
	Offset        string           `json:"offset"`
	Fold          []string         `json:"fold"`
	Flatten       []string         `json:"flatten"`
	Pivot         string           `json:"pivot"`
	Value         AnyValue         `json:"value"`
	Op            string           `json:"op"`
	Limit         int              `json:"limit"`
	Impute        string           `json:"impute"`
	Key           string           `json:"key"`
	KeyVals       AnyValue         `json:"keyvals"`
	Method        string           `json:"method"`
	Lookup        string           `json:"lookup"`
	From          *LookupFrom      `json:"from"`
	Default       AnyValue         `json:"default"`
	Density       string           `json:"density"`
	Bandwidth     float64          `json:"bandwidth"`
	Extent        []float64        `json:"extent"`
	MinSteps      int              `json:"minsteps"`
	MaxSteps      int              `json:"maxsteps"`
	Steps         int              `json:"steps"`
	Counts        bool             `json:"counts"`
	Cumulative    bool             `json:"cumulative"`
	Regression    string           `json:"regression"`
	On            string           `json:"on"`
	Order         int              `json:"order"`
	Params        bool             `json:"params"`
	Loess         string           `json:"loess"`
	Quantile      string           `json:"quantile"`
	Probs         []float64        `json:"probs"`
	Step          float64          `json:"step"`
	Sample        int              `json:"sample"`
}

// Kind identifies which transform operation this Transform represents.
func (t *Transform) Kind() string {
	switch {
	case t.Filter.Set:
		return "filter"
	case t.Calculate != "":
		return "calculate"
	case t.TimeUnit != nil && t.TimeUnit.Unit != "":
		return "timeUnit"
	case t.Bin != nil && t.Bin.Enabled:
		return "bin"
	case len(t.Aggregate) > 0:
		return "aggregate"
	case len(t.JoinAggregate) > 0:
		return "joinaggregate"
	case len(t.Window) > 0:
		return "window"
	case t.Stack != "":
		return "stack"
	case len(t.Fold) > 0:
		return "fold"
	case len(t.Flatten) > 0:
		return "flatten"
	case t.Pivot != "":
		return "pivot"
	case t.Impute != "":
		return "impute"
	case t.Lookup != "":
		return "lookup"
	case t.Density != "":
		return "density"
	case t.Regression != "":
		return "regression"
	case t.Loess != "":
		return "loess"
	case t.Quantile != "":
		return "quantile"
	case t.Sample > 0:
		return "sample"
	default:
		return ""
	}
}

// Parse parses and validates a Vega-Lite v5 JSON specification with optional external base config layers.
// Precedence: DefaultConfig < baseConfigs (in order) < spec.config.
func Parse(raw []byte, baseConfigs ...map[string]any) (*Spec, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, fmt.Errorf("vego: empty specification")
	}
	var s Spec
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("vego: parse spec JSON: %w", err)
	}
	layers := make([]map[string]any, 0, len(baseConfigs)+1)
	layers = append(layers, baseConfigs...)
	if len(s.ConfigRaw) > 0 {
		layers = append(layers, s.ConfigRaw)
	}
	cfg, err := ParseConfig(layers...)
	if err != nil {
		return nil, fmt.Errorf("vego: resolve config: %w", err)
	}
	s.Config = cfg
	if err := Validate(&s); err != nil {
		return nil, err
	}
	return &s, nil
}
