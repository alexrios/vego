package data

import (
	"math"
	"slices"
)

// Table is an ordered slice of Rows.
type Table []Row

// Len returns the number of rows in the table.
func (t Table) Len() int {
	return len(t)
}

// Clone returns a new Table containing shallow clones of every row.
func (t Table) Clone() Table {
	if t == nil {
		return nil
	}
	out := make(Table, len(t))
	for i, r := range t {
		out[i] = r.Clone()
	}
	return out
}

// Fields returns the sorted union of top-level field names across all rows.
func (t Table) Fields() []string {
	if len(t) == 0 {
		return nil
	}
	seen := make(map[string]struct{})
	for _, r := range t {
		for k := range r {
			seen[k] = struct{}{}
		}
	}
	fields := make([]string, 0, len(seen))
	for k := range seen {
		fields = append(fields, k)
	}
	slices.Sort(fields)
	return fields
}

// Column returns a slice of values for field across all rows (nil where missing).
func (t Table) Column(field string) []any {
	out := make([]any, len(t))
	for i, r := range t {
		out[i] = r.Value(field)
	}
	return out
}

// FloatValues returns all finite numeric values for field in row order.
func (t Table) FloatValues(field string) []float64 {
	vals := make([]float64, 0, len(t))
	for _, r := range t {
		if v, ok := r.Float(field); ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
			vals = append(vals, v)
		}
	}
	return vals
}

// Extent returns the minimum and maximum finite numeric values for field.
// Returns (0, 0, false) if no valid numeric values exist.
func (t Table) Extent(field string) (minVal, maxVal float64, ok bool) {
	for _, r := range t {
		v, valid := r.Float(field)
		if !valid || math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		if !ok {
			minVal, maxVal, ok = v, v, true
			continue
		}
		minVal = min(minVal, v)
		maxVal = max(maxVal, v)
	}
	return minVal, maxVal, ok
}
