// Package layout compiles validated Vega-Lite v5 specifications into a typed
// *scene.Scene, coordinating data transforms, scales, guides, marks, and compositions.
package layout

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/alexrios/vego/internal/data"
	"github.com/alexrios/vego/internal/expr"
	"github.com/alexrios/vego/internal/format"
	"github.com/alexrios/vego/internal/spec"
	"github.com/alexrios/vego/internal/transform"
)

// loadData loads data from a spec.Data definition, named datasets, or inherited parent table.
func loadData(
	d *spec.Data,
	datasets map[string]jsontext.Value,
	inherited data.Table,
	timeLoc format.TimeFormatLocale,
) (data.Table, error) {
	if d == nil {
		if inherited != nil {
			return inherited.Clone(), nil
		}
		return data.Table{}, nil
	}

	if d.Sequence != nil {
		return generateSequence(d.Sequence), nil
	}
	if d.Sphere.Set && !d.Sphere.IsNull() {
		return data.Table{data.Row{"type": "Sphere"}}, nil
	}
	if d.Graticule.Set && !d.Graticule.IsNull() {
		row := data.Row{"__graticule": true}
		if v, err := d.Graticule.Decode(); err == nil {
			row["__graticule_params"] = v
		}
		return data.Table{row}, nil
	}

	var fs *data.FormatSpec
	if d.Format != nil {
		fs = &data.FormatSpec{
			Type:             d.Format.Type,
			Delimiter:        d.Format.Delimiter,
			Property:         d.Format.Property,
			Feature:          d.Format.Feature,
			Mesh:             d.Format.Mesh,
			Parse:            d.Format.Parse.Fields,
			DisableAutoParse: d.Format.Parse.Null,
			TimeLocale:       timeLoc,
		}
	} else {
		fs = &data.FormatSpec{TimeLocale: timeLoc}
	}

	if len(bytes.TrimSpace(d.Values)) > 0 {
		return data.LoadBytes(d.Values, fs)
	}
	if d.Name != "" && datasets != nil {
		if raw, ok := datasets[d.Name]; ok && len(bytes.TrimSpace(raw)) > 0 {
			return data.LoadBytes(raw, fs)
		}
	}
	if d.URL != "" {
		return nil, fmt.Errorf("vego: unresolved external data.url %q (embed inline values before rendering)", d.URL)
	}
	if inherited != nil {
		return inherited.Clone(), nil
	}
	return data.Table{}, nil
}

func generateSequence(seq *spec.SequenceGenerator) data.Table {
	step := 1.0
	if seq.Step != nil && *seq.Step != 0 {
		step = *seq.Step
	}
	as := seq.As
	if as == "" {
		as = "data"
	}
	const maxSeq = 100000
	var out data.Table
	if step > 0 {
		for v := seq.Start; v < seq.Stop && len(out) < maxSeq; v += step {
			out = append(out, data.Row{as: v})
		}
	} else {
		for v := seq.Start; v > seq.Stop && len(out) < maxSeq; v += step {
			out = append(out, data.Row{as: v})
		}
	}
	return out
}

// collectTemporalFields scans an Encoding for fields typed temporal or using a timeUnit.
func collectTemporalFields(enc *spec.Encoding) []string {
	if enc == nil {
		return nil
	}
	seen := make(map[string]struct{})
	check := func(ch *spec.ChannelDef) {
		if ch == nil || ch.Field == "" {
			return
		}
		if ch.Type == "temporal" || (ch.TimeUnit != nil && ch.TimeUnit.Unit != "") {
			seen[ch.Field] = struct{}{}
		}
	}
	for _, ch := range allEncodingChannels(enc) {
		check(ch)
	}
	if len(seen) == 0 {
		return nil
	}
	out := make([]string, 0, len(seen))
	for f := range seen {
		out = append(out, f)
	}
	slices.Sort(out)
	return out
}

func allEncodingChannels(enc *spec.Encoding) []*spec.ChannelDef {
	if enc == nil {
		return nil
	}
	out := []*spec.ChannelDef{
		enc.X, enc.Y, enc.X2, enc.Y2,
		enc.XError, enc.YError, enc.XError2, enc.YError2,
		enc.XOffset, enc.YOffset,
		enc.Theta, enc.Theta2, enc.Radius, enc.Radius2,
		enc.Longitude, enc.Latitude, enc.Longitude2, enc.Latitude2,
		enc.Color, enc.Fill, enc.Stroke,
		enc.Opacity, enc.FillOpacity, enc.StrokeOpacity,
		enc.StrokeWidth, enc.StrokeDash,
		enc.Size, enc.Shape, enc.Angle,
		enc.Text, enc.Key, enc.URL,
		enc.Row, enc.Column, enc.Facet,
	}
	out = append(out, enc.Detail...)
	out = append(out, enc.Order...)
	out = append(out, enc.Tooltip...)
	return out
}

// applyTransforms executes a slice of Vega-Lite view-level transforms in order.
func applyTransforms(
	table data.Table,
	transforms []spec.Transform,
	datasets map[string]jsontext.Value,
	env expr.Env,
) (data.Table, error) {
	cur := table
	for i := range transforms {
		tr := &transforms[i]
		kind := tr.Kind()
		var step transform.Step
		switch kind {
		case "":
			continue
		case "filter":
			f, err := buildFilterStep(tr.Filter, env)
			if err != nil {
				return nil, fmt.Errorf("transform[%d] filter: %w", i, err)
			}
			step = f
		case "calculate":
			as := ""
			if len(tr.As) > 0 {
				as = tr.As[0]
			}
			step = transform.Calculate{Expr: tr.Calculate, As: as, Env: env}
		case "timeUnit":
			as := []string(tr.As)
			if len(as) == 0 && tr.Field != "" {
				as = []string{tr.Field}
			}
			step = transform.TimeUnit{Field: tr.Field, Unit: tr.TimeUnit.FullName(), As: as}
		case "bin":
			as := []string(tr.As)
			bp := toBinParams(tr.Bin)
			step = transform.Bin{Field: tr.Field, As: as, BinParams: bp}
		case "aggregate":
			ops := make([]transform.AggOp, len(tr.Aggregate))
			for j, a := range tr.Aggregate {
				ops[j] = transform.AggOp{Op: a.Op, Field: a.Field, As: a.As}
			}
			step = transform.Aggregate{Ops: ops, GroupBy: tr.GroupBy}
		case "joinaggregate":
			ops := make([]transform.AggOp, len(tr.JoinAggregate))
			for j, a := range tr.JoinAggregate {
				ops[j] = transform.AggOp{Op: a.Op, Field: a.Field, As: a.As}
			}
			step = transform.JoinAggregate{Ops: ops, GroupBy: tr.GroupBy}
		case "window":
			ops := make([]transform.WindowOp, len(tr.Window))
			for j, w := range tr.Window {
				var p float64
				if w.Param != nil {
					p = *w.Param
				}
				ops[j] = transform.WindowOp{Op: w.Op, Field: w.Field, Param: p, As: w.As}
			}
			sorts := make([]transform.SortField, len(tr.Sort))
			for j, sf := range tr.Sort {
				sorts[j] = transform.SortField{Field: sf.Field, Order: sf.Order}
			}
			var frame [2]*int
			hasFrame := false
			if len(tr.Frame) == 2 {
				hasFrame = true
				for k := range 2 {
					if tr.Frame[k] != nil {
						iv := int(*tr.Frame[k])
						frame[k] = &iv
					}
				}
			}
			step = transform.Window{
				Ops:         ops,
				GroupBy:     tr.GroupBy,
				Sort:        sorts,
				Frame:       frame,
				HasFrame:    hasFrame,
				IgnorePeers: tr.IgnorePeers,
			}
		case "stack":
			var as [2]string
			if len(tr.As) >= 1 {
				as[0] = tr.As[0]
			}
			if len(tr.As) >= 2 {
				as[1] = tr.As[1]
			} else if len(tr.As) == 1 {
				as[1] = tr.As[0] + "_end"
			}
			sorts := make([]transform.SortField, len(tr.Sort))
			for j, sf := range tr.Sort {
				sorts[j] = transform.SortField{Field: sf.Field, Order: sf.Order}
			}
			step = transform.Stack{
				Field:   tr.Stack,
				GroupBy: tr.GroupBy,
				Sort:    sorts,
				Offset:  tr.Offset,
				As:      as,
			}
		case "fold":
			var as [2]string
			if len(tr.As) >= 1 {
				as[0] = tr.As[0]
			}
			if len(tr.As) >= 2 {
				as[1] = tr.As[1]
			}
			step = transform.Fold{Fields: tr.Fold, As: as}
		case "flatten":
			step = transform.Flatten{Fields: tr.Flatten, As: []string(tr.As)}
		case "pivot":
			valField := ""
			if tr.Value.Set {
				if v, err := tr.Value.Decode(); err == nil {
					if s, ok := v.(string); ok {
						valField = s
					}
				}
			}
			step = transform.Pivot{
				Pivot:   tr.Pivot,
				Value:   valField,
				GroupBy: tr.GroupBy,
				Op:      tr.Op,
				Limit:   tr.Limit,
			}
		case "impute":
			var val any
			if tr.Value.Set {
				val, _ = tr.Value.Decode()
			}
			var keyVals []any
			if tr.KeyVals.Set {
				if kv, err := tr.KeyVals.Decode(); err == nil {
					if arr, ok := kv.([]any); ok {
						keyVals = arr
					}
				}
			}
			var frame [2]*int
			if len(tr.Frame) == 2 {
				for k := range 2 {
					if tr.Frame[k] != nil {
						iv := int(*tr.Frame[k])
						frame[k] = &iv
					}
				}
			}
			step = transform.Impute{
				Impute:  tr.Impute,
				Key:     tr.Key,
				GroupBy: tr.GroupBy,
				KeyVals: keyVals,
				Method:  tr.Method,
				Value:   val,
				Frame:   frame,
			}
		case "lookup":
			if tr.From == nil || tr.From.Data == nil {
				return nil, fmt.Errorf("transform[%d] lookup: missing from.data", i)
			}
			fromTable, err := loadData(tr.From.Data, datasets, nil, env.TimeLocale)
			if err != nil {
				return nil, fmt.Errorf("transform[%d] lookup from.data: %w", i, err)
			}
			var defVal any
			if tr.Default.Set {
				defVal, _ = tr.Default.Decode()
			}
			step = transform.Lookup{
				Lookup:    tr.Lookup,
				FromTable: fromTable,
				FromKey:   tr.From.Key,
				Fields:    tr.From.Fields,
				As:        []string(tr.As),
				Default:   defVal,
			}
		case "density":
			var as [2]string
			if len(tr.As) >= 1 {
				as[0] = tr.As[0]
			}
			if len(tr.As) >= 2 {
				as[1] = tr.As[1]
			}
			var ext [2]float64
			hasExt := false
			if len(tr.Extent) == 2 {
				ext = [2]float64{tr.Extent[0], tr.Extent[1]}
				hasExt = true
			}
			step = transform.Density{
				Field:      tr.Density,
				GroupBy:    tr.GroupBy,
				Bandwidth:  tr.Bandwidth,
				Extent:     ext,
				HasExtent:  hasExt,
				Counts:     tr.Counts,
				Cumulative: tr.Cumulative,
				Steps:      tr.Steps,
				MinSteps:   tr.MinSteps,
				MaxSteps:   tr.MaxSteps,
				As:         as,
			}
		case "regression":
			var as [2]string
			if len(tr.As) >= 1 {
				as[0] = tr.As[0]
			}
			if len(tr.As) >= 2 {
				as[1] = tr.As[1]
			}
			var ext [2]float64
			hasExt := false
			if len(tr.Extent) == 2 {
				ext = [2]float64{tr.Extent[0], tr.Extent[1]}
				hasExt = true
			}
			step = transform.Regression{
				Field:     tr.Regression,
				On:        tr.On,
				GroupBy:   tr.GroupBy,
				Method:    tr.Method,
				Order:     tr.Order,
				Extent:    ext,
				HasExtent: hasExt,
				Params:    tr.Params,
				As:        as,
			}
		case "loess":
			var as [2]string
			if len(tr.As) >= 1 {
				as[0] = tr.As[0]
			}
			if len(tr.As) >= 2 {
				as[1] = tr.As[1]
			}
			step = transform.Loess{
				Field:     tr.Loess,
				On:        tr.On,
				GroupBy:   tr.GroupBy,
				Bandwidth: tr.Bandwidth,
				As:        as,
			}
		case "quantile":
			var as [2]string
			if len(tr.As) >= 1 {
				as[0] = tr.As[0]
			}
			if len(tr.As) >= 2 {
				as[1] = tr.As[1]
			}
			step = transform.Quantile{
				Field:   tr.Quantile,
				GroupBy: tr.GroupBy,
				Probs:   tr.Probs,
				Step:    tr.Step,
				As:      as,
			}
		case "sample":
			if tr.Sample > 0 && len(cur) > tr.Sample {
				out := make(data.Table, 0, tr.Sample)
				stride := float64(len(cur)) / float64(tr.Sample)
				for k := range tr.Sample {
					idx := min(int(math.Floor(float64(k)*stride)), len(cur)-1)
					out = append(out, cur[idx].Clone())
				}
				cur = out
			}
			continue
		default:
			continue
		}

		next, err := step.Apply(cur)
		if err != nil {
			return nil, fmt.Errorf("transform[%d] (%s): %w", i, kind, err)
		}
		cur = next
	}
	return cur, nil
}

func buildFilterStep(raw spec.AnyValue, env expr.Env) (transform.Filter, error) {
	trimmed := bytes.TrimSpace(raw.Raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return transform.Filter{Env: env}, nil
	}
	if trimmed[0] == '"' {
		var exprStr string
		if err := json.Unmarshal(trimmed, &exprStr); err != nil {
			return transform.Filter{}, err
		}
		return transform.Filter{Expr: exprStr, Env: env}, nil
	}
	pred, err := parsePredicateJSON(trimmed)
	if err != nil {
		return transform.Filter{}, err
	}
	return transform.Filter{Predicate: pred, Env: env}, nil
}

func parsePredicateJSON(raw []byte) (*transform.Predicate, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) > 0 && trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return nil, err
		}
		return &transform.Predicate{Expr: s}, nil
	}
	var obj map[string]jsontext.Value
	if err := json.Unmarshal(trimmed, &obj); err != nil {
		return nil, fmt.Errorf("invalid filter predicate: %w", err)
	}
	p := &transform.Predicate{}
	if v, ok := obj["field"]; ok {
		_ = json.Unmarshal(v, &p.Field)
	}
	if v, ok := obj["timeUnit"]; ok {
		var tu spec.TimeUnitDef
		if err := tu.UnmarshalJSON(v); err == nil {
			p.TimeUnit = tu.FullName()
		}
	}
	if v, ok := obj["equal"]; ok {
		p.HasEqual = true
		p.Equal = decodePredicateValue(v)
	}
	if v, ok := obj["lt"]; ok {
		p.HasLT = true
		p.LT = decodePredicateValue(v)
	}
	if v, ok := obj["lte"]; ok {
		p.HasLTE = true
		p.LTE = decodePredicateValue(v)
	}
	if v, ok := obj["gt"]; ok {
		p.HasGT = true
		p.GT = decodePredicateValue(v)
	}
	if v, ok := obj["gte"]; ok {
		p.HasGTE = true
		p.GTE = decodePredicateValue(v)
	}
	if v, ok := obj["range"]; ok {
		var arr []jsontext.Value
		if err := json.Unmarshal(v, &arr); err == nil && len(arr) == 2 {
			p.HasRange = true
			p.Range = [2]any{decodePredicateValue(arr[0]), decodePredicateValue(arr[1])}
		}
	}
	if v, ok := obj["oneOf"]; ok {
		var arr []jsontext.Value
		if err := json.Unmarshal(v, &arr); err == nil {
			p.HasOneOf = true
			p.OneOf = make([]any, len(arr))
			for i, elem := range arr {
				p.OneOf[i] = decodePredicateValue(elem)
			}
		}
	}
	if v, ok := obj["valid"]; ok {
		var b bool
		if err := json.Unmarshal(v, &b); err == nil {
			p.Valid = &b
		}
	}
	if v, ok := obj["and"]; ok {
		var arr []jsontext.Value
		if err := json.Unmarshal(v, &arr); err != nil {
			return nil, fmt.Errorf("invalid 'and' predicate: %w", err)
		}
		for _, elem := range arr {
			child, err := parsePredicateJSON(elem)
			if err != nil {
				return nil, err
			}
			p.And = append(p.And, *child)
		}
	}
	if v, ok := obj["or"]; ok {
		var arr []jsontext.Value
		if err := json.Unmarshal(v, &arr); err != nil {
			return nil, fmt.Errorf("invalid 'or' predicate: %w", err)
		}
		for _, elem := range arr {
			child, err := parsePredicateJSON(elem)
			if err != nil {
				return nil, err
			}
			p.Or = append(p.Or, *child)
		}
	}
	if v, ok := obj["not"]; ok {
		child, err := parsePredicateJSON(v)
		if err != nil {
			return nil, err
		}
		p.Not = child
	}
	return p, nil
}

// decodePredicateValue decodes a predicate JSON literal, converting Vega-Lite DateTime objects into time.Time.
func decodePredicateValue(raw jsontext.Value) any {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	if trimmed[0] == '{' {
		if dt, ok := parseVegaDateTimeObject(trimmed); ok {
			return dt
		}
	}
	var v any
	_ = json.Unmarshal(trimmed, &v)
	return v
}

// parseVegaDateTimeObject parses Vega-Lite DateTime objects like {"year": 2026, "month": 3, "date": 1}.
func parseVegaDateTimeObject(raw []byte) (time.Time, bool) {
	var dt struct {
		Year         *int `json:"year"`
		Quarter      *int `json:"quarter"`
		Month        any  `json:"month"`
		Date         *int `json:"date"`
		Hours        *int `json:"hours"`
		Minutes      *int `json:"minutes"`
		Seconds      *int `json:"seconds"`
		Milliseconds *int `json:"milliseconds"`
		UTC          bool `json:"utc"`
	}
	if err := json.Unmarshal(raw, &dt); err != nil {
		return time.Time{}, false
	}
	if dt.Year == nil && dt.Quarter == nil && dt.Month == nil && dt.Date == nil && dt.Hours == nil {
		return time.Time{}, false
	}
	y := 2012
	if dt.Year != nil {
		y = *dt.Year
	}
	m := time.January
	if dt.Quarter != nil {
		m = time.Month((*dt.Quarter-1)*3 + 1)
	}
	if dt.Month != nil {
		switch mv := dt.Month.(type) {
		case float64:
			m = time.Month(int(mv))
		case string:
			m = parseMonthName(mv)
		}
	}
	d := 1
	if dt.Date != nil {
		d = *dt.Date
	}
	h, mn, sec, ns := 0, 0, 0, 0
	if dt.Hours != nil {
		h = *dt.Hours
	}
	if dt.Minutes != nil {
		mn = *dt.Minutes
	}
	if dt.Seconds != nil {
		sec = *dt.Seconds
	}
	if dt.Milliseconds != nil {
		ns = *dt.Milliseconds * int(time.Millisecond)
	}
	loc := time.Local
	if dt.UTC {
		loc = time.UTC
	}
	return time.Date(y, m, d, h, mn, sec, ns, loc), true
}

func parseMonthName(s string) time.Month {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "jan", "january":
		return time.January
	case "feb", "february":
		return time.February
	case "mar", "march":
		return time.March
	case "apr", "april":
		return time.April
	case "may":
		return time.May
	case "jun", "june":
		return time.June
	case "jul", "july":
		return time.July
	case "aug", "august":
		return time.August
	case "sep", "september":
		return time.September
	case "oct", "october":
		return time.October
	case "nov", "november":
		return time.November
	case "dec", "december":
		return time.December
	default:
		return time.January
	}
}

func toBinParams(b *spec.BinDef) transform.BinParams {
	if b == nil {
		return transform.BinParams{}
	}
	bp := transform.BinParams{
		MaxBins: b.MaxBins,
		Steps:   b.Steps,
		Divide:  b.Divide,
		Nice:    b.Nice,
		Anchor:  b.Anchor,
	}
	if b.Step != nil {
		bp.Step = *b.Step
	}
	if b.MinStep != nil {
		bp.MinStep = *b.MinStep
	}
	if b.Base != nil {
		bp.Base = *b.Base
	}
	if len(b.Extent) == 2 {
		bp.Extent = [2]float64{b.Extent[0], b.Extent[1]}
		bp.HasExtent = true
	}
	return bp
}

// preparedUnit holds a unit spec's data and resolved field names after
// encoding-level timeUnit, bin, aggregate, and stack transforms.
type preparedUnit struct {
	spec        *spec.Spec
	markType    string
	markCfg     spec.MarkConfig
	enc         *spec.Encoding
	table       data.Table
	fieldMap    map[*spec.ChannelDef]string // resolved primary field in table
	endFieldMap map[*spec.ChannelDef]string // resolved end field (bin_end or stack_end)
	binSpecs    map[*spec.ChannelDef]transform.BinSpec
	stackedCh   string // "x", "y", "theta", or ""
	stackMode   string // "zero", "normalize", "center", or ""
	horizontal  bool   // true when bar/area/boxplot runs horizontally
}

func (pu *preparedUnit) fieldOf(ch *spec.ChannelDef) string {
	if ch == nil {
		return ""
	}
	if f, ok := pu.fieldMap[ch]; ok {
		return f
	}
	return ch.Field
}

func (pu *preparedUnit) endFieldOf(ch *spec.ChannelDef) string {
	if ch == nil {
		return ""
	}
	return pu.endFieldMap[ch]
}

// prepareUnit executes data loading, view transforms, and encoding-level transforms
// (timeUnit, bin, aggregate, stack) for a single unit view.
func prepareUnit(
	s *spec.Spec,
	inheritedEnc *spec.Encoding,
	inheritedData data.Table,
	datasets map[string]jsontext.Value,
	cfg *spec.Config,
	env expr.Env,
) (*preparedUnit, error) {
	enc := mergeEncodings(inheritedEnc, s.Encoding)
	markType := ""
	var styles []string
	var inlineMC *spec.MarkConfig
	if s.Mark != nil {
		markType = strings.ToLower(strings.TrimSpace(s.Mark.Type))
		styles = s.Mark.Style
		inlineMC = &s.Mark.MarkConfig
	}
	markCfg := cfg.ResolveMark(markType, styles, inlineMC)

	tbl, err := loadData(s.Data, datasets, inheritedData, env.TimeLocale)
	if err != nil {
		return nil, err
	}
	if tf := collectTemporalFields(enc); len(tf) > 0 {
		if err := data.ApplyParse(tbl, nil, tf, env.TimeLocale); err != nil {
			return nil, err
		}
	}
	if len(s.Transform) > 0 {
		tbl, err = applyTransforms(tbl, s.Transform, datasets, env)
		if err != nil {
			return nil, err
		}
	}

	pu := &preparedUnit{
		spec:        s,
		markType:    markType,
		markCfg:     markCfg,
		enc:         enc,
		table:       tbl,
		fieldMap:    make(map[*spec.ChannelDef]string),
		endFieldMap: make(map[*spec.ChannelDef]string),
		binSpecs:    make(map[*spec.ChannelDef]transform.BinSpec),
	}

	// 1. Apply encoding-level timeUnit transforms.
	for _, ch := range allEncodingChannels(enc) {
		if ch == nil || ch.Field == "" || ch.TimeUnit == nil || ch.TimeUnit.Unit == "" {
			continue
		}
		unit := ch.TimeUnit.FullName()
		colName := "__tu_" + unit + "_" + ch.Field
		if !hasColumn(pu.table, colName) {
			next, err := (transform.TimeUnit{
				Field: ch.Field,
				Unit:  unit,
				As:    []string{colName},
			}).Apply(pu.table)
			if err != nil {
				return nil, fmt.Errorf("encoding timeUnit %q on %q: %w", unit, ch.Field, err)
			}
			pu.table = next
		}
		pu.fieldMap[ch] = colName
	}

	// 2. Apply encoding-level bin transforms.
	for _, ch := range allEncodingChannels(enc) {
		if ch == nil || ch.Field == "" || ch.Bin == nil || !ch.Bin.Enabled {
			continue
		}
		srcField := pu.fieldOf(ch)
		startCol := "__bin_" + srcField + "_start"
		endCol := "__bin_" + srcField + "_end"
		binStep := transform.Bin{
			Field:     srcField,
			As:        []string{startCol, endCol},
			BinParams: toBinParams(ch.Bin),
		}
		next, bs, err := binStep.ApplyWithSpec(pu.table)
		if err != nil {
			return nil, fmt.Errorf("encoding bin on %q: %w", srcField, err)
		}
		pu.table = next
		pu.fieldMap[ch] = startCol
		pu.endFieldMap[ch] = endCol
		pu.binSpecs[ch] = bs
	}

	// 3. Apply encoding-level aggregate transforms if any channel has Aggregate.
	var aggOps []transform.AggOp
	var aggChannels []*spec.ChannelDef
	groupBySet := make(map[string]struct{})
	var groupBy []string
	addGroup := func(f string) {
		if f == "" {
			return
		}
		if _, ok := groupBySet[f]; !ok {
			groupBySet[f] = struct{}{}
			groupBy = append(groupBy, f)
		}
	}

	for _, ch := range allEncodingChannels(enc) {
		if ch == nil {
			continue
		}
		if ch.Aggregate != "" {
			aggChannels = append(aggChannels, ch)
		}
	}
	if len(aggChannels) > 0 {
		for _, ch := range allEncodingChannels(enc) {
			if ch == nil || ch.Aggregate != "" {
				continue
			}
			if f := pu.fieldOf(ch); f != "" {
				addGroup(f)
			}
			if ef := pu.endFieldOf(ch); ef != "" {
				addGroup(ef)
			}
		}
		seenOp := make(map[string]struct{})
		for _, ch := range aggChannels {
			src := pu.fieldOf(ch)
			as := "__agg_" + ch.Aggregate
			if src != "" {
				as += "_" + src
			}
			pu.fieldMap[ch] = as
			if _, ok := seenOp[as]; !ok {
				seenOp[as] = struct{}{}
				aggOps = append(aggOps, transform.AggOp{
					Op:    ch.Aggregate,
					Field: src,
					As:    as,
				})
			}
		}
		next, err := (transform.Aggregate{
			Ops:     aggOps,
			GroupBy: groupBy,
		}).Apply(pu.table)
		if err != nil {
			return nil, fmt.Errorf("encoding aggregate: %w", err)
		}
		pu.table = next
	}

	// 4. Determine bar/area/boxplot orientation.
	pu.horizontal = isHorizontalMark(markType, markCfg.Orient, enc)

	// 5. Apply encoding-level stacking (explicit or implicit).
	if err := pu.applyEncodingStack(); err != nil {
		return nil, err
	}

	return pu, nil
}

func (pu *preparedUnit) applyEncodingStack() error {
	enc := pu.enc
	if enc == nil || len(pu.table) == 0 {
		return nil
	}

	// Check polar theta stacking (arc / text with theta).
	if enc.Theta != nil && (enc.Theta.Field != "" || enc.Theta.Aggregate != "") && enc.Theta2 == nil {
		shouldStack := false
		mode := "zero"
		if enc.Theta.Stack != nil && enc.Theta.Stack.Set {
			if !enc.Theta.Stack.Disabled {
				shouldStack = true
				mode = enc.Theta.Stack.Mode
			}
		} else if pu.markType == "arc" {
			shouldStack = true
		}
		if shouldStack {
			field := pu.fieldOf(enc.Theta)
			startCol := "__stack_theta_start"
			endCol := "__stack_theta_end"
			sorts := buildStackSort(enc, pu)
			next, err := (transform.Stack{
				Field:  field,
				Sort:   sorts,
				Offset: mode,
				As:     [2]string{startCol, endCol},
			}).Apply(pu.table)
			if err != nil {
				return err
			}
			pu.table = next
			pu.fieldMap[enc.Theta] = startCol
			pu.endFieldMap[enc.Theta] = endCol
			pu.stackedCh = "theta"
			pu.stackMode = mode
			return nil
		}
	}

	// Cartesian stacking for bar / area / line / point.
	var measureCh, dimCh *spec.ChannelDef
	var measureName string
	hasRange := false
	hasOffset := false
	if pu.horizontal {
		measureCh, dimCh = enc.X, enc.Y
		measureName = "x"
		hasRange = enc.X2 != nil
		hasOffset = enc.YOffset != nil
	} else {
		measureCh, dimCh = enc.Y, enc.X
		measureName = "y"
		hasRange = enc.Y2 != nil
		hasOffset = enc.XOffset != nil
	}
	if measureCh == nil || hasRange {
		return nil
	}
	if effectiveType(measureCh, pu.table, pu.fieldOf(measureCh)) != "quantitative" {
		return nil
	}

	mode := ""
	if measureCh.Stack != nil && measureCh.Stack.Set {
		if measureCh.Stack.Disabled {
			return nil
		}
		mode = measureCh.Stack.Mode
	} else {
		// Implicit stack: "zero" on bar/area when color/detail/fill/stroke splits rows and no xOffset/yOffset.
		if (pu.markType == "bar" || pu.markType == "area") && !hasOffset && hasStackSplitChannel(enc) {
			mode = "zero"
		}
	}
	if mode == "" {
		return nil
	}

	var groupBy []string
	if dimCh != nil {
		if f := pu.fieldOf(dimCh); f != "" {
			groupBy = append(groupBy, f)
		}
	}
	if pu.horizontal && enc.YOffset != nil {
		if f := pu.fieldOf(enc.YOffset); f != "" {
			groupBy = append(groupBy, f)
		}
	} else if !pu.horizontal && enc.XOffset != nil {
		if f := pu.fieldOf(enc.XOffset); f != "" {
			groupBy = append(groupBy, f)
		}
	}

	field := pu.fieldOf(measureCh)
	startCol := "__stack_" + measureName + "_start"
	endCol := "__stack_" + measureName + "_end"
	sorts := buildStackSort(enc, pu)
	next, err := (transform.Stack{
		Field:   field,
		GroupBy: groupBy,
		Sort:    sorts,
		Offset:  mode,
		As:      [2]string{startCol, endCol},
	}).Apply(pu.table)
	if err != nil {
		return err
	}
	pu.table = next
	pu.fieldMap[measureCh] = startCol
	pu.endFieldMap[measureCh] = endCol
	pu.stackedCh = measureName
	pu.stackMode = mode
	return nil
}

func hasStackSplitChannel(enc *spec.Encoding) bool {
	if enc == nil {
		return false
	}
	for _, ch := range []*spec.ChannelDef{enc.Color, enc.Fill, enc.Stroke, enc.Opacity} {
		if ch != nil && (ch.Field != "" || ch.Aggregate != "") {
			return true
		}
	}
	for _, ch := range enc.Detail {
		if ch != nil && ch.Field != "" {
			return true
		}
	}
	return false
}

func buildStackSort(enc *spec.Encoding, pu *preparedUnit) []transform.SortField {
	if enc == nil {
		return nil
	}
	var sorts []transform.SortField
	for _, ord := range enc.Order {
		if ord == nil {
			continue
		}
		f := pu.fieldOf(ord)
		if f == "" {
			continue
		}
		dir := "ascending"
		if ord.Sort != nil && ord.Sort.Order == "descending" {
			dir = "descending"
		}
		sorts = append(sorts, transform.SortField{Field: f, Order: dir})
	}
	if len(sorts) > 0 {
		return sorts
	}
	// If color has an explicit domain or sort list, preserve that order in stack.
	if enc.Color != nil && enc.Color.Field != "" {
		if enc.Color.Sort != nil && len(enc.Color.Sort.Values) > 0 {
			return []transform.SortField{{Field: pu.fieldOf(enc.Color), Explicit: enc.Color.Sort.Values}}
		}
		if enc.Color.Scale != nil && enc.Color.Scale.Domain.Set && !enc.Color.Scale.Domain.IsNull() {
			if dom, err := enc.Color.Scale.Domain.Decode(); err == nil {
				if arr, ok := dom.([]any); ok && len(arr) > 0 {
					return []transform.SortField{{Field: pu.fieldOf(enc.Color), Explicit: arr}}
				}
			}
		}
	}
	return nil
}

func hasColumn(table data.Table, col string) bool {
	if len(table) == 0 {
		return false
	}
	_, ok := table[0][col]
	return ok
}

// isHorizontalMark decides whether bar/area/boxplot/errorbar runs horizontally (along X) or vertically (along Y).
func isHorizontalMark(markType, explicitOrient string, enc *spec.Encoding) bool {
	if explicitOrient == "horizontal" {
		return true
	}
	if explicitOrient == "vertical" {
		return false
	}
	if enc == nil {
		return false
	}
	xDiscrete := isDiscreteChannel(enc.X)
	yDiscrete := isDiscreteChannel(enc.Y)
	if yDiscrete && !xDiscrete {
		return true
	}
	if xDiscrete && !yDiscrete {
		return false
	}
	// If only x is quantitative and y is missing -> horizontal bar/boxplot.
	if enc.X != nil && enc.Y == nil {
		return true
	}
	// If x2 is present and y2 is absent -> horizontal ranged bar/rule.
	if enc.X2 != nil && enc.Y2 == nil {
		return true
	}
	return false
}

func isDiscreteChannel(ch *spec.ChannelDef) bool {
	if ch == nil {
		return false
	}
	if ch.Bin != nil && (ch.Bin.Enabled || ch.Bin.Binned) {
		return false
	}
	return ch.Type == "nominal" || ch.Type == "ordinal"
}

// effectiveType returns the Vega-Lite data type for a channel, inferring from data when omitted.
func effectiveType(ch *spec.ChannelDef, table data.Table, resolvedField string) string {
	if ch == nil {
		return ""
	}
	if ch.Type != "" {
		return ch.Type
	}
	if ch.Aggregate != "" || (ch.Bin != nil && (ch.Bin.Enabled || ch.Bin.Binned)) {
		return "quantitative"
	}
	if ch.TimeUnit != nil && ch.TimeUnit.Unit != "" {
		return "temporal"
	}
	if ch.Datum.Set && !ch.Datum.IsNull() {
		if v, err := ch.Datum.Decode(); err == nil {
			switch v.(type) {
			case float64, int:
				return "quantitative"
			case time.Time:
				return "temporal"
			}
		}
	}
	if resolvedField == "" {
		resolvedField = ch.Field
	}
	if resolvedField != "" && len(table) > 0 {
		for _, r := range table {
			v, ok := r.Get(resolvedField)
			if !ok || v == nil {
				continue
			}
			switch v.(type) {
			case time.Time:
				return "temporal"
			case float64, float32, int, int64, int32, uint, uint64:
				return "quantitative"
			case string:
				return "nominal"
			}
		}
	}
	return "nominal"
}

// mergeEncodings merges parent (layer/facet) encoding beneath child encoding.
func mergeEncodings(parent, child *spec.Encoding) *spec.Encoding {
	if parent == nil && child == nil {
		return &spec.Encoding{}
	}
	if parent == nil {
		cp := *child
		return &cp
	}
	if child == nil {
		cp := *parent
		return &cp
	}
	out := *parent
	pick := func(p, c *spec.ChannelDef) *spec.ChannelDef {
		if c != nil {
			return c
		}
		return p
	}
	out.X = pick(parent.X, child.X)
	out.Y = pick(parent.Y, child.Y)
	out.X2 = pick(parent.X2, child.X2)
	out.Y2 = pick(parent.Y2, child.Y2)
	out.XError = pick(parent.XError, child.XError)
	out.YError = pick(parent.YError, child.YError)
	out.XError2 = pick(parent.XError2, child.XError2)
	out.YError2 = pick(parent.YError2, child.YError2)
	out.XOffset = pick(parent.XOffset, child.XOffset)
	out.YOffset = pick(parent.YOffset, child.YOffset)
	out.Theta = pick(parent.Theta, child.Theta)
	out.Theta2 = pick(parent.Theta2, child.Theta2)
	out.Radius = pick(parent.Radius, child.Radius)
	out.Radius2 = pick(parent.Radius2, child.Radius2)
	out.Longitude = pick(parent.Longitude, child.Longitude)
	out.Latitude = pick(parent.Latitude, child.Latitude)
	out.Longitude2 = pick(parent.Longitude2, child.Longitude2)
	out.Latitude2 = pick(parent.Latitude2, child.Latitude2)
	out.Color = pick(parent.Color, child.Color)
	out.Fill = pick(parent.Fill, child.Fill)
	out.Stroke = pick(parent.Stroke, child.Stroke)
	out.Opacity = pick(parent.Opacity, child.Opacity)
	out.FillOpacity = pick(parent.FillOpacity, child.FillOpacity)
	out.StrokeOpacity = pick(parent.StrokeOpacity, child.StrokeOpacity)
	out.StrokeWidth = pick(parent.StrokeWidth, child.StrokeWidth)
	out.StrokeDash = pick(parent.StrokeDash, child.StrokeDash)
	out.Size = pick(parent.Size, child.Size)
	out.Shape = pick(parent.Shape, child.Shape)
	out.Angle = pick(parent.Angle, child.Angle)
	out.Text = pick(parent.Text, child.Text)
	out.Key = pick(parent.Key, child.Key)
	out.URL = pick(parent.URL, child.URL)
	out.Row = pick(parent.Row, child.Row)
	out.Column = pick(parent.Column, child.Column)
	out.Facet = pick(parent.Facet, child.Facet)
	if len(child.Detail) > 0 {
		out.Detail = child.Detail
	}
	if len(child.Order) > 0 {
		out.Order = child.Order
	}
	if len(child.Tooltip) > 0 {
		out.Tooltip = child.Tooltip
	}
	return &out
}
