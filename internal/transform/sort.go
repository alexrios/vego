package transform

import (
	"cmp"
	"slices"
	"strings"

	"github.com/alexrios/vego/internal/data"
)

// SortField specifies a single sort criterion.
type SortField struct {
	Field    string
	Order    string // "ascending" (default) or "descending"
	Explicit []any  // optional explicit value order (values not listed sort after listed ones)
}

// Sort stably sorts a table by one or more SortField criteria.
type Sort struct {
	Fields []SortField
}

// Apply runs the Sort transform.
func (s Sort) Apply(table data.Table) (data.Table, error) {
	if len(table) <= 1 || len(s.Fields) == 0 {
		return table.Clone(), nil
	}
	out := table.Clone()
	slices.SortStableFunc(out, func(a, b data.Row) int {
		return compareRows(a, b, s.Fields)
	})
	return out, nil
}

// compareRows compares two rows according to a list of SortFields.
func compareRows(a, b data.Row, fields []SortField) int {
	for _, sf := range fields {
		va := a.Value(sf.Field)
		vb := b.Value(sf.Field)

		var c int
		if len(sf.Explicit) > 0 {
			c = compareExplicit(va, vb, sf.Explicit)
		} else {
			c = data.CompareValues(va, vb)
		}
		if c != 0 {
			if strings.EqualFold(sf.Order, "descending") || sf.Order == "desc" {
				return -c
			}
			return c
		}
	}
	return 0
}

func compareExplicit(a, b any, order []any) int {
	ia := indexInOrder(a, order)
	ib := indexInOrder(b, order)
	if ia >= 0 && ib >= 0 {
		return cmp.Compare(ia, ib)
	}
	if ia >= 0 {
		return -1
	}
	if ib >= 0 {
		return 1
	}
	return data.CompareValues(a, b)
}

func indexInOrder(v any, order []any) int {
	for i, item := range order {
		if data.ValuesEqual(v, item) {
			return i
		}
	}
	return -1
}

// DomainSort configures how an encoding's discrete domain should be ordered.
// Supports:
//   - Order: "ascending" / "descending" (or "" for natural/encounter order)
//   - Encoding: encoding channel shorthand like "x", "-x", "y", "-y" (resolved via EncodingField)
//   - Field + Op: aggregate field sort (e.g. {"field": "sales", "op": "sum", "order": "descending"})
//   - Explicit: explicit domain value list (e.g. ["Q1", "Q2", "Q3", "Q4"])
type DomainSort struct {
	Order         string // "ascending", "descending", or ""
	Encoding      string // e.g. "-x", "x", "-y", "y"
	EncodingField string // field bound to the referenced encoding channel
	Field         string // sort-by field
	Op            string // aggregate op (default "min" or "sum" for quantitative encoding)
	Explicit      []any  // explicit ordered domain values
}

// SortDomain computes the unique ordered domain values for domainField from table.
func SortDomain(table data.Table, domainField string, spec DomainSort) []any {
	if len(spec.Explicit) > 0 {
		out := make([]any, len(spec.Explicit))
		copy(out, spec.Explicit)
		return out
	}

	// Collect unique domain values and their groups in first-seen encounter order.
	type entry struct {
		val  any
		rows data.Table
	}
	seen := make(map[string]int, len(table))
	entries := make([]entry, 0, min(len(table), 64))
	for _, r := range table {
		v := r.Value(domainField)
		if !data.IsValid(v) {
			continue
		}
		k := data.ValueKey(v)
		if idx, ok := seen[k]; ok {
			entries[idx].rows = append(entries[idx].rows, r)
		} else {
			seen[k] = len(entries)
			entries = append(entries, entry{val: v, rows: data.Table{r}})
		}
	}

	// Resolve encoding shorthand such as "-x", "x", "-y", "y".
	sortField := spec.Field
	sortOp := spec.Op
	order := strings.ToLower(strings.TrimSpace(spec.Order))

	if spec.Encoding != "" {
		enc := strings.TrimSpace(spec.Encoding)
		if strings.HasPrefix(enc, "-") {
			order = "descending"
		} else if order == "" {
			order = "ascending"
		}
		if sortField == "" {
			sortField = spec.EncodingField
		}
		if sortOp == "" {
			sortOp = "sum"
		}
	}

	desc := order == "descending" || order == "desc"

	if sortField != "" {
		op := sortOp
		if op == "" {
			op = "min"
		}
		scores := make([]any, len(entries))
		for i, e := range entries {
			if op == "count" {
				scores[i] = float64(len(e.rows))
			} else {
				val, err := computeAggregate(e.rows, op, sortField)
				if err == nil {
					scores[i] = val
				}
			}
		}
		idxs := make([]int, len(entries))
		for i := range idxs {
			idxs[i] = i
		}
		slices.SortStableFunc(idxs, func(ia, ib int) int {
			c := data.CompareValues(scores[ia], scores[ib])
			if c == 0 {
				c = data.CompareValues(entries[ia].val, entries[ib].val)
			}
			if desc {
				return -c
			}
			return c
		})
		out := make([]any, len(entries))
		for i, idx := range idxs {
			out[i] = entries[idx].val
		}
		return out
	}

	if order == "ascending" || order == "asc" || desc {
		slices.SortStableFunc(entries, func(a, b entry) int {
			c := data.CompareValues(a.val, b.val)
			if desc {
				return -c
			}
			return c
		})
	}

	out := make([]any, len(entries))
	for i, e := range entries {
		out[i] = e.val
	}
	return out
}
