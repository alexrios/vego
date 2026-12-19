// Package data provides tabular row/table types, data ingestion (JSON, CSV, TSV,
// DSV, GeoJSON, TopoJSON), type coercion, civil/UTC date parsing, and Vega-Lite
// timeUnit truncation.
package data

import (
	"maps"
	"slices"
	"strings"
	"time"
)

// Row represents a single datum (record) with field-name to value mappings.
// All iteration helpers return keys in deterministic sorted order.
type Row map[string]any

// NewRow allocates a new Row with optional initial capacity.
func NewRow(capacity int) Row {
	if capacity <= 0 {
		return make(Row)
	}
	return make(Row, capacity)
}

// Clone returns a shallow copy of the row.
func (r Row) Clone() Row {
	if r == nil {
		return nil
	}
	return maps.Clone(r)
}

// Get retrieves the value for field. Direct key lookup is tried first; if not
// found and field contains an unescaped '.', nested map[string]any / Row
// traversal is performed (supporting Vega-Lite escaped dots like `a\.b`).
func (r Row) Get(field string) (any, bool) {
	if r == nil || field == "" {
		return nil, false
	}
	if v, ok := r[field]; ok {
		return v, true
	}
	if !strings.ContainsAny(field, `.\[`) {
		return nil, false
	}
	parts := splitFieldPath(field)
	if len(parts) == 1 {
		v, ok := r[parts[0]]
		return v, ok
	}
	var cur any = map[string]any(r)
	for _, part := range parts {
		switch m := cur.(type) {
		case map[string]any:
			v, ok := m[part]
			if !ok {
				return nil, false
			}
			cur = v
		case Row:
			v, ok := m[part]
			if !ok {
				return nil, false
			}
			cur = v
		default:
			return nil, false
		}
	}
	return cur, true
}

// Value returns the value for field or nil if absent.
func (r Row) Value(field string) any {
	v, _ := r.Get(field)
	return v
}

// Has reports whether field exists in the row (direct or nested).
func (r Row) Has(field string) bool {
	_, ok := r.Get(field)
	return ok
}

// Set assigns val to field on the row.
func (r Row) Set(field string, val any) {
	r[field] = val
}

// Delete removes field from the row.
func (r Row) Delete(field string) {
	delete(r, field)
}

// Keys returns the row's top-level field names in deterministic lexicographical order.
func (r Row) Keys() []string {
	if len(r) == 0 {
		return nil
	}
	keys := slices.Collect(maps.Keys(r))
	slices.Sort(keys)
	return keys
}

// Float returns the numeric value of field, coercing numeric types and numeric strings.
func (r Row) Float(field string) (float64, bool) {
	v, ok := r.Get(field)
	if !ok {
		return 0, false
	}
	return ToFloat(v)
}

// String returns the string representation of field and whether the field was present and non-nil.
func (r Row) String(field string) (string, bool) {
	v, ok := r.Get(field)
	if !ok || v == nil {
		return "", false
	}
	return ToString(v), true
}

// Bool returns the boolean value of field.
func (r Row) Bool(field string) (bool, bool) {
	v, ok := r.Get(field)
	if !ok {
		return false, false
	}
	return ToBool(v)
}

// Time returns the time.Time value of field (supporting time.Time, timestamps, and ISO strings).
func (r Row) Time(field string) (time.Time, bool) {
	v, ok := r.Get(field)
	if !ok {
		return time.Time{}, false
	}
	return ToTime(v)
}

// splitFieldPath splits a Vega-Lite field path such as `properties.name`,
// `a\.b.c`, or `properties['name']` into path segments.
func splitFieldPath(path string) []string {
	var parts []string
	var buf strings.Builder
	n := len(path)
	for i := 0; i < n; i++ {
		c := path[i]
		if c == '\\' && i+1 < n {
			i++
			buf.WriteByte(path[i])
			continue
		}
		if c == '.' {
			if buf.Len() > 0 {
				parts = append(parts, buf.String())
				buf.Reset()
			}
			continue
		}
		if c == '[' {
			if buf.Len() > 0 {
				parts = append(parts, buf.String())
				buf.Reset()
			}
			// Read until matching ']'.
			i++
			if i < n && (path[i] == '\'' || path[i] == '"') {
				quote := path[i]
				i++
				for i < n && path[i] != quote {
					if path[i] == '\\' && i+1 < n {
						i++
					}
					buf.WriteByte(path[i])
					i++
				}
				if i < n && path[i] == quote {
					i++
				}
				for i < n && path[i] != ']' {
					i++
				}
			} else {
				for i < n && path[i] != ']' {
					buf.WriteByte(path[i])
					i++
				}
			}
			parts = append(parts, buf.String())
			buf.Reset()
			continue
		}
		buf.WriteByte(c)
	}
	if buf.Len() > 0 {
		parts = append(parts, buf.String())
	}
	return parts
}
