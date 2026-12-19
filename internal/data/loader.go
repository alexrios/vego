package data

import (
	"bytes"
	"encoding/csv"
	json "encoding/json/v2"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/alexrios/vego/internal/geo"
)

// LoadBytes parses raw bytes (JSON, CSV, TSV, DSV, GeoJSON, TopoJSON) into a Table.
func LoadBytes(raw []byte, formatSpec *FormatSpec) (Table, error) {
	// Strip UTF-8 BOM if present.
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})

	var fs FormatSpec
	if formatSpec != nil {
		fs = *formatSpec
	}

	typ := strings.ToLower(strings.TrimSpace(fs.Type))
	switch typ {
	case "csv":
		return LoadCSV(bytes.NewReader(raw), ',', &fs)
	case "tsv":
		return LoadCSV(bytes.NewReader(raw), '\t', &fs)
	case "dsv":
		delim := ','
		if fs.Delimiter != "" {
			r, _ := utf8.DecodeRuneInString(fs.Delimiter)
			if r != utf8.RuneError {
				delim = r
			}
		}
		return LoadCSV(bytes.NewReader(raw), delim, &fs)
	case "topojson":
		return loadTopoJSONBytes(raw, &fs)
	case "", "json":
		return loadJSONBytes(raw, &fs)
	default:
		return nil, fmt.Errorf("data: unsupported format type %q", fs.Type)
	}
}

// LoadValues loads inline Vega-Lite `data.values` into a Table.
// values may be:
//   - a string (for CSV/TSV/DSV inline text or raw JSON)
//   - []any, []map[string]any, or []Row
//   - map[string]any (object with format.property, GeoJSON, or TopoJSON)
//   - raw JSON bytes ([]byte)
func LoadValues(values any, formatSpec *FormatSpec) (Table, error) {
	if values == nil {
		return Table{}, nil
	}

	var fs FormatSpec
	if formatSpec != nil {
		fs = *formatSpec
	}

	switch v := values.(type) {
	case []byte:
		return LoadBytes(v, &fs)
	case string:
		typ := strings.ToLower(strings.TrimSpace(fs.Type))
		if typ == "csv" || typ == "tsv" || typ == "dsv" || typ == "topojson" {
			return LoadBytes([]byte(v), &fs)
		}
		trimmed := strings.TrimSpace(v)
		if strings.HasPrefix(trimmed, "[") || strings.HasPrefix(trimmed, "{") {
			return LoadBytes([]byte(v), &fs)
		}
		return LoadCSV(strings.NewReader(v), ',', &fs)
	case Table:
		out := v.Clone()
		if err := ApplyParse(out, fs.Parse, nil, fs.TimeLocale); err != nil {
			return nil, err
		}
		return out, nil
	case []Row:
		out := Table(v).Clone()
		if err := ApplyParse(out, fs.Parse, nil, fs.TimeLocale); err != nil {
			return nil, err
		}
		return out, nil
	case []map[string]any:
		out := make(Table, len(v))
		for i, m := range v {
			out[i] = Row(m).Clone()
		}
		if err := ApplyParse(out, fs.Parse, nil, fs.TimeLocale); err != nil {
			return nil, err
		}
		return out, nil
	case []any:
		out := sliceToTable(v)
		if err := ApplyParse(out, fs.Parse, nil, fs.TimeLocale); err != nil {
			return nil, err
		}
		return out, nil
	case map[string]any:
		return loadObjectValue(v, &fs)
	default:
		// Fallback: marshal & unmarshal via JSON v2.
		b, err := json.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("data: unsupported values type %T: %w", values, err)
		}
		return LoadBytes(b, &fs)
	}
}

// LoadCSV parses delimited text (CSV, TSV, DSV) into a Table, running Vega's
// column type inference for columns not listed in format.Parse (unless
// format.DisableAutoParse is true).
func LoadCSV(r io.Reader, delimiter rune, formatSpec *FormatSpec) (Table, error) {
	var fs FormatSpec
	if formatSpec != nil {
		fs = *formatSpec
	}

	cr := csv.NewReader(r)
	cr.Comma = delimiter
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true

	records, err := cr.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("data: csv read error: %w", err)
	}
	if len(records) == 0 {
		return Table{}, nil
	}

	headers := records[0]
	if len(headers) > 0 {
		headers[0] = strings.TrimPrefix(headers[0], "\ufeff")
	}

	dataRows := records[1:]
	rawCols := make([][]string, len(headers))
	for c := range headers {
		rawCols[c] = make([]string, len(dataRows))
	}
	for ri, rec := range dataRows {
		for ci := range headers {
			if ci < len(rec) {
				rawCols[ci][ri] = rec[ci]
			}
		}
	}

	table := make(Table, len(dataRows))
	for ri := range dataRows {
		table[ri] = NewRow(len(headers))
	}

	for ci, colName := range headers {
		colVals := rawCols[ci]
		_, explicit := fs.Parse[colName]
		if fs.DisableAutoParse || explicit {
			for ri, s := range colVals {
				table[ri][colName] = s
			}
			continue
		}

		// Automatic type inference matching Vega's loader: boolean -> number -> string.
		kind := inferColumnKind(colVals)
		switch kind {
		case colKindBool:
			for ri, s := range colVals {
				ts := strings.TrimSpace(s)
				if ts == "" {
					table[ri][colName] = nil
					continue
				}
				b, _ := ToBool(ts)
				table[ri][colName] = b
			}
		case colKindNumber:
			for ri, s := range colVals {
				ts := strings.TrimSpace(s)
				if ts == "" {
					table[ri][colName] = nil
					continue
				}
				f, _ := strconv.ParseFloat(ts, 64)
				table[ri][colName] = f
			}
		default:
			for ri, s := range colVals {
				table[ri][colName] = s
			}
		}
	}

	if err := ApplyParse(table, fs.Parse, nil, fs.TimeLocale); err != nil {
		return nil, err
	}
	return table, nil
}

type colKind uint8

const (
	colKindString colKind = iota
	colKindNumber
	colKindBool
)

func inferColumnKind(vals []string) colKind {
	allBool := true
	allNum := true
	seenNonEmpty := false

	for _, raw := range vals {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		seenNonEmpty = true
		if allBool {
			ls := strings.ToLower(s)
			if ls != "true" && ls != "false" {
				allBool = false
			}
		}
		if allNum {
			f, err := strconv.ParseFloat(s, 64)
			if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
				allNum = false
			}
		}
		if !allBool && !allNum {
			return colKindString
		}
	}

	if !seenNonEmpty {
		return colKindString
	}
	if allBool {
		return colKindBool
	}
	if allNum {
		return colKindNumber
	}
	return colKindString
}

func loadJSONBytes(raw []byte, fs *FormatSpec) (Table, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return Table{}, nil
	}

	var decoded any
	if err := json.Unmarshal(trimmed, &decoded); err != nil {
		return nil, fmt.Errorf("data: invalid json: %w", err)
	}

	switch v := decoded.(type) {
	case []any:
		out := sliceToTable(v)
		if err := ApplyParse(out, fs.Parse, nil, fs.TimeLocale); err != nil {
			return nil, err
		}
		return out, nil
	case map[string]any:
		return loadObjectValue(v, fs)
	default:
		out := Table{Row{"data": v}}
		if err := ApplyParse(out, fs.Parse, nil, fs.TimeLocale); err != nil {
			return nil, err
		}
		return out, nil
	}
}

func loadTopoJSONBytes(raw []byte, fs *FormatSpec) (Table, error) {
	if fs.Mesh != "" {
		geom, err := geo.ParseTopoJSONMesh(raw, fs.Mesh, nil)
		if err != nil {
			return nil, fmt.Errorf("data: topojson mesh: %w", err)
		}
		row := Row{
			"type":     "Feature",
			"geometry": geom,
		}
		return Table{row}, nil
	}

	fc, err := geo.ParseTopoJSON(raw, fs.Feature)
	if err != nil {
		return nil, fmt.Errorf("data: topojson feature: %w", err)
	}
	out := featureCollectionToTable(fc)
	if err := ApplyParse(out, fs.Parse, nil, fs.TimeLocale); err != nil {
		return nil, err
	}
	return out, nil
}

func loadObjectValue(obj map[string]any, fs *FormatSpec) (Table, error) {
	typ := strings.ToLower(strings.TrimSpace(fs.Type))
	if typ == "topojson" {
		if fs.Mesh != "" {
			geom, err := geo.DecodeTopoJSONMesh(obj, fs.Mesh)
			if err != nil {
				return nil, fmt.Errorf("data: topojson mesh: %w", err)
			}
			return Table{Row{"type": "Feature", "geometry": geom}}, nil
		}
		fc, err := geo.DecodeTopoJSONFeature(obj, fs.Feature)
		if err != nil {
			return nil, fmt.Errorf("data: topojson feature: %w", err)
		}
		out := featureCollectionToTable(fc)
		if err := ApplyParse(out, fs.Parse, nil, fs.TimeLocale); err != nil {
			return nil, err
		}
		return out, nil
	}

	// Follow format.Property dot-path if requested.
	var target any = obj
	if fs.Property != "" {
		v, ok := Row(obj).Get(fs.Property)
		if !ok {
			return nil, fmt.Errorf("data: property %q not found in JSON object", fs.Property)
		}
		target = v
	} else if t, ok := obj["type"].(string); ok && t == "FeatureCollection" {
		// Auto-unwrap GeoJSON FeatureCollection into feature rows.
		if fc, ok := geo.ExtractFeatureCollection(obj); ok {
			out := featureCollectionToTable(fc)
			if err := ApplyParse(out, fs.Parse, nil, fs.TimeLocale); err != nil {
				return nil, err
			}
			return out, nil
		}
	}

	var out Table
	switch tv := target.(type) {
	case []any:
		out = sliceToTable(tv)
	case map[string]any:
		out = Table{Row(tv).Clone()}
	default:
		out = Table{Row{"data": tv}}
	}
	if err := ApplyParse(out, fs.Parse, nil, fs.TimeLocale); err != nil {
		return nil, err
	}
	return out, nil
}

func sliceToTable(items []any) Table {
	out := make(Table, len(items))
	for i, item := range items {
		switch m := item.(type) {
		case map[string]any:
			out[i] = Row(m).Clone()
		case Row:
			out[i] = m.Clone()
		default:
			out[i] = Row{"data": item}
		}
	}
	return out
}

func featureCollectionToTable(fc *geo.FeatureCollection) Table {
	if fc == nil {
		return Table{}
	}
	out := make(Table, len(fc.Features))
	for i, f := range fc.Features {
		r := NewRow(4)
		r["type"] = "Feature"
		if f.ID != nil {
			r["id"] = f.ID
		}
		if f.Properties != nil {
			r["properties"] = f.Properties
		} else {
			r["properties"] = map[string]any{}
		}
		r["geometry"] = f.Geometry
		out[i] = r
	}
	return out
}
