package transform

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/alexrios/vego/internal/data"
)

// Stack computes stacked baseline/end coordinates for grouped rows.
// Offset may be "" / "zero" (default, diverging positive/negative from 0),
// "normalize" (scaled to [0, 1]), or "center" (centered silhouette).
type Stack struct {
	Field   string
	GroupBy []string
	Sort    []SortField
	Offset  string
	As      [2]string
}

// Apply runs the Stack transform.
func (s Stack) Apply(table data.Table) (data.Table, error) {
	if len(table) == 0 {
		return data.Table{}, nil
	}

	offset := strings.ToLower(strings.TrimSpace(s.Offset))
	if offset == "" {
		offset = "zero"
	}
	switch offset {
	case "zero", "normalize", "center":
	default:
		return nil, fmt.Errorf("stack: unsupported offset %q", s.Offset)
	}

	y0 := s.As[0]
	y1 := s.As[1]
	if y0 == "" {
		if s.Field != "" {
			y0 = s.Field + "_start"
		} else {
			y0 = "y0"
		}
	}
	if y1 == "" {
		if s.Field != "" {
			y1 = s.Field + "_end"
		} else {
			y1 = "y1"
		}
	}

	// Clone all rows upfront so input is never mutated and original order can be preserved.
	out := table.Clone()

	// Partition indices into groups.
	type stackGroup struct {
		indices []int
		sum     float64
	}
	var groups []stackGroup
	if len(s.GroupBy) == 0 {
		idxs := make([]int, len(out))
		for i := range out {
			idxs[i] = i
		}
		groups = []stackGroup{{indices: idxs}}
	} else {
		keyMap := make(map[string]int, len(out))
		var buf strings.Builder
		for i, r := range out {
			buf.Reset()
			for j, gf := range s.GroupBy {
				if j > 0 {
					buf.WriteByte('\x1f')
				}
				buf.WriteString(data.ValueKey(r.Value(gf)))
			}
			k := buf.String()
			if gi, ok := keyMap[k]; ok {
				groups[gi].indices = append(groups[gi].indices, i)
			} else {
				keyMap[k] = len(groups)
				groups = append(groups, stackGroup{indices: []int{i}})
			}
		}
	}

	valOf := func(r data.Row) float64 {
		if s.Field == "" {
			return 1
		}
		v, ok := r.Float(s.Field)
		if !ok || math.IsNaN(v) || math.IsInf(v, 0) {
			return 0
		}
		return v
	}

	var maxSum float64
	for gi := range groups {
		g := &groups[gi]
		var sum float64
		for _, idx := range g.indices {
			sum += math.Abs(valOf(out[idx]))
		}
		g.sum = sum
		if sum > maxSum {
			maxSum = sum
		}
		if len(s.Sort) > 0 {
			slices.SortStableFunc(g.indices, func(ia, ib int) int {
				return compareRows(out[ia], out[ib], s.Sort)
			})
		}
	}

	for _, g := range groups {
		switch offset {
		case "zero":
			var lastPos, lastNeg float64
			for _, idx := range g.indices {
				v := valOf(out[idx])
				if v < 0 {
					out[idx].Set(y0, lastNeg)
					lastNeg += v
					out[idx].Set(y1, lastNeg)
				} else {
					out[idx].Set(y0, lastPos)
					lastPos += v
					out[idx].Set(y1, lastPos)
				}
			}
		case "normalize":
			if g.sum == 0 {
				for _, idx := range g.indices {
					out[idx].Set(y0, 0.0)
					out[idx].Set(y1, 0.0)
				}
				continue
			}
			scale := 1.0 / g.sum
			var last, acc float64
			for _, idx := range g.indices {
				out[idx].Set(y0, last)
				acc += math.Abs(valOf(out[idx]))
				last = scale * acc
				out[idx].Set(y1, last)
			}
		case "center":
			last := (maxSum - g.sum) / 2.0
			for _, idx := range g.indices {
				out[idx].Set(y0, last)
				last += math.Abs(valOf(out[idx]))
				out[idx].Set(y1, last)
			}
		}
	}

	return out, nil
}
