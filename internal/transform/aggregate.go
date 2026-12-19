package transform

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/alexrios/vego/internal/data"
)

// AggOp specifies a single aggregation operation.
type AggOp struct {
	Op    string // count, valid, missing, distinct, sum, mean, average, median, min, max, q1, q3, stdev, stdevp, variance, variancep, argmin, argmax, stderr, product, values
	Field string // source field (optional for count)
	As    string // output field name (defaults to op or op+"_"+field)
}

// OutputName returns the effective output field name for an AggOp.
func (a AggOp) OutputName() string {
	if a.As != "" {
		return a.As
	}
	op := strings.ToLower(strings.TrimSpace(a.Op))
	if a.Field == "" || op == "count" {
		return op
	}
	return op + "_" + a.Field
}

// Aggregate groups rows by GroupBy and computes each AggOp per group.
type Aggregate struct {
	Ops     []AggOp
	GroupBy []string
}

// Apply runs the Aggregate transform.
func (a Aggregate) Apply(table data.Table) (data.Table, error) {
	if len(table) == 0 {
		// Vega produces 0 rows for empty input with groupby, and 0 or 1 row without.
		// Matching Vega-Lite: empty input yields empty output unless non-grouped count?
		// Vega Aggregate emits nothing on empty pulse when groupby is non-empty, and
		// empty table when input is empty.
		return data.Table{}, nil
	}

	groups := partitionTable(table, a.GroupBy)
	out := make(data.Table, 0, len(groups))

	for _, g := range groups {
		row := data.NewRow(len(a.GroupBy) + len(a.Ops))
		for i, gf := range a.GroupBy {
			row.Set(gf, g.dims[i])
		}
		for _, op := range a.Ops {
			val, err := computeAggregate(g.rows, op.Op, op.Field)
			if err != nil {
				return nil, fmt.Errorf("aggregate: %w", err)
			}
			row.Set(op.OutputName(), val)
		}
		out = append(out, row)
	}
	return out, nil
}

// JoinAggregate computes aggregates per GroupBy group and joins the aggregated
// columns back onto every original row without collapsing rows.
type JoinAggregate struct {
	Ops     []AggOp
	GroupBy []string
}

// Apply runs the JoinAggregate transform.
func (ja JoinAggregate) Apply(table data.Table) (data.Table, error) {
	if len(table) == 0 {
		return data.Table{}, nil
	}

	// Build row-index groups so we preserve original row order deterministically.
	type idxGroup struct {
		indices []int
		rows    data.Table
	}
	var groups []idxGroup
	keyMap := make(map[string]int, len(table))

	if len(ja.GroupBy) == 0 {
		idxs := make([]int, len(table))
		for i := range table {
			idxs[i] = i
		}
		groups = []idxGroup{{indices: idxs, rows: table}}
	} else {
		var buf strings.Builder
		for i, r := range table {
			buf.Reset()
			for j, f := range ja.GroupBy {
				if j > 0 {
					buf.WriteByte('\x1f')
				}
				buf.WriteString(data.ValueKey(r.Value(f)))
			}
			k := buf.String()
			if gi, ok := keyMap[k]; ok {
				groups[gi].indices = append(groups[gi].indices, i)
				groups[gi].rows = append(groups[gi].rows, r)
			} else {
				keyMap[k] = len(groups)
				groups = append(groups, idxGroup{
					indices: []int{i},
					rows:    data.Table{r},
				})
			}
		}
	}

	out := make(data.Table, len(table))
	for i, r := range table {
		out[i] = r.Clone()
	}

	for _, g := range groups {
		for _, op := range ja.Ops {
			val, err := computeAggregate(g.rows, op.Op, op.Field)
			if err != nil {
				return nil, fmt.Errorf("joinaggregate: %w", err)
			}
			name := op.OutputName()
			for _, idx := range g.indices {
				out[idx].Set(name, val)
			}
		}
	}
	return out, nil
}

// computeAggregate evaluates a single Vega aggregate operator over rows.
func computeAggregate(rows data.Table, rawOp, field string) (any, error) {
	op := strings.ToLower(strings.TrimSpace(rawOp))
	switch op {
	case "count":
		return float64(len(rows)), nil

	case "valid":
		n := 0
		for _, r := range rows {
			if data.IsValid(r.Value(field)) {
				n++
			}
		}
		return float64(n), nil

	case "missing":
		n := 0
		for _, r := range rows {
			if !data.IsValid(r.Value(field)) {
				n++
			}
		}
		return float64(n), nil

	case "distinct":
		seen := make(map[string]struct{}, len(rows))
		for _, r := range rows {
			v := r.Value(field)
			if !data.IsValid(v) {
				continue
			}
			seen[data.ValueKey(v)] = struct{}{}
		}
		return float64(len(seen)), nil

	case "sum":
		var sum float64
		for _, r := range rows {
			if f, ok := r.Float(field); ok && !math.IsNaN(f) && !math.IsInf(f, 0) {
				sum += f
			}
		}
		return sum, nil

	case "product":
		prod := 1.0
		count := 0
		for _, r := range rows {
			if f, ok := r.Float(field); ok && !math.IsNaN(f) && !math.IsInf(f, 0) {
				prod *= f
				count++
			}
		}
		if count == 0 {
			return nil, nil
		}
		return prod, nil

	case "mean", "average":
		vals := finiteFloats(rows, field)
		if len(vals) == 0 {
			return nil, nil
		}
		return mean(vals), nil

	case "median":
		vals := finiteFloats(rows, field)
		if len(vals) == 0 {
			return nil, nil
		}
		slices.Sort(vals)
		return quantileSorted(vals, 0.5), nil

	case "q1":
		vals := finiteFloats(rows, field)
		if len(vals) == 0 {
			return nil, nil
		}
		slices.Sort(vals)
		return quantileSorted(vals, 0.25), nil

	case "q3":
		vals := finiteFloats(rows, field)
		if len(vals) == 0 {
			return nil, nil
		}
		slices.Sort(vals)
		return quantileSorted(vals, 0.75), nil

	case "min":
		var best any
		hasBest := false
		for _, r := range rows {
			v := r.Value(field)
			if !data.IsValid(v) {
				continue
			}
			if !hasBest || data.CompareValues(v, best) < 0 {
				best = v
				hasBest = true
			}
		}
		return best, nil

	case "max":
		var best any
		hasBest := false
		for _, r := range rows {
			v := r.Value(field)
			if !data.IsValid(v) {
				continue
			}
			if !hasBest || data.CompareValues(v, best) > 0 {
				best = v
				hasBest = true
			}
		}
		return best, nil

	case "argmin":
		var bestRow data.Row
		var bestVal any
		hasBest := false
		for _, r := range rows {
			v := r.Value(field)
			if !data.IsValid(v) {
				continue
			}
			if !hasBest || data.CompareValues(v, bestVal) < 0 {
				bestVal = v
				bestRow = r
				hasBest = true
			}
		}
		if !hasBest {
			return nil, nil
		}
		return bestRow.Clone(), nil

	case "argmax":
		var bestRow data.Row
		var bestVal any
		hasBest := false
		for _, r := range rows {
			v := r.Value(field)
			if !data.IsValid(v) {
				continue
			}
			if !hasBest || data.CompareValues(v, bestVal) > 0 {
				bestVal = v
				bestRow = r
				hasBest = true
			}
		}
		if !hasBest {
			return nil, nil
		}
		return bestRow.Clone(), nil

	case "variance":
		vals := finiteFloats(rows, field)
		if len(vals) < 2 {
			return nil, nil
		}
		return varianceSample(vals), nil

	case "variancep":
		vals := finiteFloats(rows, field)
		if len(vals) == 0 {
			return nil, nil
		}
		return variancePop(vals), nil

	case "stdev":
		vals := finiteFloats(rows, field)
		if len(vals) < 2 {
			return nil, nil
		}
		return math.Sqrt(varianceSample(vals)), nil

	case "stdevp":
		vals := finiteFloats(rows, field)
		if len(vals) == 0 {
			return nil, nil
		}
		return math.Sqrt(variancePop(vals)), nil

	case "stderr":
		vals := finiteFloats(rows, field)
		if len(vals) < 2 {
			return nil, nil
		}
		return math.Sqrt(varianceSample(vals) / float64(len(vals))), nil

	case "values":
		cp := make([]data.Row, len(rows))
		for i, r := range rows {
			cp[i] = r.Clone()
		}
		return cp, nil

	default:
		return nil, fmt.Errorf("unsupported aggregate op %q", rawOp)
	}
}

func finiteFloats(rows data.Table, field string) []float64 {
	vals := make([]float64, 0, len(rows))
	for _, r := range rows {
		if f, ok := r.Float(field); ok && !math.IsNaN(f) && !math.IsInf(f, 0) {
			vals = append(vals, f)
		}
	}
	return vals
}

func mean(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	// Welford / compensated mean.
	var m float64
	for i, v := range vals {
		m += (v - m) / float64(i+1)
	}
	return m
}

func varianceSample(vals []float64) float64 {
	n := len(vals)
	if n < 2 {
		return 0
	}
	var m, m2 float64
	for i, v := range vals {
		d := v - m
		m += d / float64(i+1)
		m2 += d * (v - m)
	}
	return m2 / float64(n-1)
}

func variancePop(vals []float64) float64 {
	n := len(vals)
	if n == 0 {
		return 0
	}
	var m, m2 float64
	for i, v := range vals {
		d := v - m
		m += d / float64(i+1)
		m2 += d * (v - m)
	}
	return m2 / float64(n)
}

// quantileSorted computes the R-7 linear interpolation quantile matching d3.quantileSorted.
// vals must be sorted in ascending order and non-empty.
func quantileSorted(vals []float64, p float64) float64 {
	n := len(vals)
	if n == 0 {
		return math.NaN()
	}
	if p <= 0 || n == 1 {
		return vals[0]
	}
	if p >= 1 {
		return vals[n-1]
	}
	idx := float64(n-1) * p
	lo := int(math.Floor(idx))
	hi := lo + 1
	if hi >= n {
		return vals[n-1]
	}
	frac := idx - float64(lo)
	return vals[lo] + frac*(vals[hi]-vals[lo])
}
