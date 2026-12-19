package transform

import (
	"fmt"
	"slices"
	"strings"

	"github.com/alexrios/vego/internal/data"
)

// Fold converts wide columns into long key/value rows (unpivot).
type Fold struct {
	Fields []string
	As     [2]string // default ["key", "value"]
}

// Apply runs the Fold transform.
func (f Fold) Apply(table data.Table) (data.Table, error) {
	if len(f.Fields) == 0 {
		return table.Clone(), nil
	}
	keyName := f.As[0]
	if keyName == "" {
		keyName = "key"
	}
	valName := f.As[1]
	if valName == "" {
		valName = "value"
	}

	out := make(data.Table, 0, len(table)*len(f.Fields))
	for _, r := range table {
		for _, field := range f.Fields {
			nr := r.Clone()
			nr.Set(keyName, field)
			nr.Set(valName, r.Value(field))
			out = append(out, nr)
		}
	}
	return out, nil
}

// Flatten expands array-valued fields in lock-step into multiple rows.
type Flatten struct {
	Fields []string
	As     []string
}

// Apply runs the Flatten transform.
func (f Flatten) Apply(table data.Table) (data.Table, error) {
	if len(f.Fields) == 0 {
		return table.Clone(), nil
	}
	as := make([]string, len(f.Fields))
	for i, field := range f.Fields {
		if i < len(f.As) && f.As[i] != "" {
			as[i] = f.As[i]
		} else {
			as[i] = field
		}
	}

	out := make(data.Table, 0, len(table))
	for _, r := range table {
		arrays := make([][]any, len(f.Fields))
		maxLen := 0
		for i, field := range f.Fields {
			arr := toAnySlice(r.Value(field))
			arrays[i] = arr
			if len(arr) > maxLen {
				maxLen = len(arr)
			}
		}
		for idx := range maxLen {
			nr := r.Clone()
			for i := range f.Fields {
				if idx < len(arrays[i]) {
					nr.Set(as[i], arrays[i][idx])
				} else {
					nr.Set(as[i], nil)
				}
			}
			out = append(out, nr)
		}
	}
	return out, nil
}

func toAnySlice(v any) []any {
	if v == nil {
		return nil
	}
	switch s := v.(type) {
	case []any:
		return s
	case []string:
		out := make([]any, len(s))
		for i, x := range s {
			out[i] = x
		}
		return out
	case []float64:
		out := make([]any, len(s))
		for i, x := range s {
			out[i] = x
		}
		return out
	case []int:
		out := make([]any, len(s))
		for i, x := range s {
			out[i] = float64(x)
		}
		return out
	default:
		return nil
	}
}

// Pivot turns distinct values of Pivot field into new columns populated by
// aggregating Value per GroupBy group.
type Pivot struct {
	Pivot   string
	Value   string
	GroupBy []string
	Op      string // default "sum"
	Limit   int    // optional cap on number of pivoted columns
}

// Apply runs the Pivot transform.
func (p Pivot) Apply(table data.Table) (data.Table, error) {
	if p.Pivot == "" || p.Value == "" {
		return nil, fmt.Errorf("pivot: pivot and value fields are required")
	}
	if len(table) == 0 {
		return data.Table{}, nil
	}

	op := p.Op
	if op == "" {
		op = "sum"
	}

	// Collect unique pivot column names in deterministic sorted order (matching Vega Pivot).
	colSet := make(map[string]struct{})
	for _, r := range table {
		v := r.Value(p.Pivot)
		if !data.IsValid(v) {
			continue
		}
		colSet[data.ToString(v)] = struct{}{}
	}
	cols := make([]string, 0, len(colSet))
	for k := range colSet {
		cols = append(cols, k)
	}
	slices.Sort(cols)
	if p.Limit > 0 && len(cols) > p.Limit {
		cols = cols[:p.Limit]
	}
	allowed := make(map[string]struct{}, len(cols))
	for _, c := range cols {
		allowed[c] = struct{}{}
	}

	groups := partitionTable(table, p.GroupBy)
	out := make(data.Table, 0, len(groups))

	for _, g := range groups {
		row := data.NewRow(len(p.GroupBy) + len(cols))
		for i, gf := range p.GroupBy {
			row.Set(gf, g.dims[i])
		}

		// Sub-bucket rows by pivot column name.
		byCol := make(map[string]data.Table, len(cols))
		for _, r := range g.rows {
			v := r.Value(p.Pivot)
			if !data.IsValid(v) {
				continue
			}
			col := data.ToString(v)
			if _, ok := allowed[col]; !ok {
				continue
			}
			byCol[col] = append(byCol[col], r)
		}

		for _, col := range cols {
			sub := byCol[col]
			if len(sub) == 0 {
				continue
			}
			val, err := computeAggregate(sub, op, p.Value)
			if err != nil {
				return nil, fmt.Errorf("pivot: %w", err)
			}
			row.Set(col, val)
		}
		out = append(out, row)
	}

	return out, nil
}

// Impute fills missing (Key, GroupBy) combinations with a constant Value or
// group statistic ("value", "mean", "median", "min", "max").
type Impute struct {
	Impute  string
	Key     string
	GroupBy []string
	KeyVals []any   // explicit key domain; if empty, derived from union of all observed keys
	Method  string  // "value" (default), "mean", "median", "min", "max"
	Value   any     // constant fill value when Method == "value" (default 0)
	Frame   [2]*int // optional window frame around missing key for non-value methods
}

// Apply runs the Impute transform.
func (im Impute) Apply(table data.Table) (data.Table, error) {
	if im.Impute == "" || im.Key == "" {
		return nil, fmt.Errorf("impute: impute and key fields are required")
	}

	method := strings.ToLower(strings.TrimSpace(im.Method))
	if method == "" {
		method = "value"
	}
	switch method {
	case "value", "mean", "median", "min", "max":
	default:
		return nil, fmt.Errorf("impute: unsupported method %q", im.Method)
	}

	// Collect full key domain in encounter order (or from explicit KeyVals).
	var keys []any
	if len(im.KeyVals) > 0 {
		keys = im.KeyVals
	} else {
		seen := make(map[string]struct{}, len(table))
		for _, r := range table {
			v := r.Value(im.Key)
			if !data.IsValid(v) {
				continue
			}
			k := data.ValueKey(v)
			if _, ok := seen[k]; !ok {
				seen[k] = struct{}{}
				keys = append(keys, v)
			}
		}
	}

	if len(table) == 0 {
		return data.Table{}, nil
	}

	groups := partitionTable(table, im.GroupBy)
	out := make(data.Table, 0, len(table))

	for _, g := range groups {
		// Copy existing rows and record present keys.
		present := make(map[string]struct{}, len(g.rows))
		for _, r := range g.rows {
			out = append(out, r.Clone())
			present[data.ValueKey(r.Value(im.Key))] = struct{}{}
		}

		// Compute group fallback value for missing entries.
		var fillVal any
		if method == "value" {
			fillVal = im.Value
			if fillVal == nil {
				fillVal = 0.0
			}
		} else {
			v, err := computeAggregate(g.rows, method, im.Impute)
			if err != nil {
				return nil, fmt.Errorf("impute: %w", err)
			}
			fillVal = v
		}

		// Append synthetic rows for missing keys.
		for _, kv := range keys {
			kk := data.ValueKey(kv)
			if _, ok := present[kk]; ok {
				continue
			}
			nr := data.NewRow(len(im.GroupBy) + 2)
			for i, gf := range im.GroupBy {
				nr.Set(gf, g.dims[i])
			}
			nr.Set(im.Key, kv)
			nr.Set(im.Impute, fillVal)
			out = append(out, nr)
		}
	}

	return out, nil
}

// Lookup performs a left-join from the primary table onto FromTable matching
// primary[Lookup] == secondary[FromKey], copying Fields (or the whole matched row
// if Fields is empty) into As.
type Lookup struct {
	Lookup    string
	FromTable data.Table
	FromKey   string
	Fields    []string
	As        []string
	Default   any
}

// Apply runs the Lookup transform.
func (l Lookup) Apply(table data.Table) (data.Table, error) {
	if l.Lookup == "" || l.FromKey == "" {
		return nil, fmt.Errorf("lookup: lookup and fromKey fields are required")
	}

	// Index FromTable by FromKey (first match wins, matching Vega Lookup).
	index := make(map[string]data.Row, len(l.FromTable))
	for _, r := range l.FromTable {
		v := r.Value(l.FromKey)
		if !data.IsValid(v) {
			continue
		}
		k := data.ValueKey(v)
		if _, exists := index[k]; !exists {
			index[k] = r
		}
	}

	out := make(data.Table, len(table))
	for i, r := range table {
		nr := r.Clone()
		k := data.ValueKey(r.Value(l.Lookup))
		matched, ok := index[k]

		if len(l.Fields) == 0 {
			asName := l.Lookup
			if len(l.As) > 0 && l.As[0] != "" {
				asName = l.As[0]
			}
			if ok {
				nr.Set(asName, matched.Clone())
			} else {
				nr.Set(asName, l.Default)
			}
		} else {
			for fi, field := range l.Fields {
				asName := field
				if fi < len(l.As) && l.As[fi] != "" {
					asName = l.As[fi]
				}
				if ok {
					nr.Set(asName, matched.Value(field))
				} else {
					nr.Set(asName, l.Default)
				}
			}
		}
		out[i] = nr
	}
	return out, nil
}
