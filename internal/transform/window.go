package transform

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/alexrios/vego/internal/data"
)

// WindowOp specifies a single window or aggregate calculation within Window.
type WindowOp struct {
	Op    string // row_number, rank, dense_rank, percent_rank, cume_dist, ntile, lag, lead, first_value, last_value, nth_value, sum, mean, average, min, max, count, valid, missing, distinct, median, q1, q3, stdev, stdevp, variance, variancep, argmin, argmax
	Field string
	Param float64 // offset for lag/lead, n for ntile/nth_value
	As    string
}

// OutputName returns the effective output field name for a WindowOp.
func (w WindowOp) OutputName() string {
	if w.As != "" {
		return w.As
	}
	op := strings.ToLower(strings.TrimSpace(w.Op))
	if w.Field == "" {
		return op
	}
	return op + "_" + w.Field
}

// Window performs partitioned, sorted window calculations over sliding frames.
// Frame defaults to [nil, 0] (unbounded preceding to current row) when HasFrame is false.
type Window struct {
	Ops         []WindowOp
	GroupBy     []string
	Sort        []SortField
	Frame       [2]*int
	HasFrame    bool
	IgnorePeers bool
}

// Apply runs the Window transform.
func (w Window) Apply(table data.Table) (data.Table, error) {
	if len(table) == 0 {
		return data.Table{}, nil
	}

	// Default frame: [nil, 0] (unbounded preceding through current row).
	var frame [2]*int
	if w.HasFrame {
		frame = w.Frame
	} else {
		zero := 0
		frame = [2]*int{nil, &zero}
	}

	out := table.Clone()

	// Partition indices into groups while keeping references to out positions.
	type wGroup struct {
		indices []int
	}
	var groups []wGroup
	if len(w.GroupBy) == 0 {
		idxs := make([]int, len(out))
		for i := range out {
			idxs[i] = i
		}
		groups = []wGroup{{indices: idxs}}
	} else {
		keyMap := make(map[string]int, len(out))
		var buf strings.Builder
		for i, r := range out {
			buf.Reset()
			for j, gf := range w.GroupBy {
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
				groups = append(groups, wGroup{indices: []int{i}})
			}
		}
	}

	for _, g := range groups {
		idxs := g.indices
		if len(w.Sort) > 0 {
			slices.SortStableFunc(idxs, func(ia, ib int) int {
				return compareRows(out[ia], out[ib], w.Sort)
			})
		}

		n := len(idxs)
		rows := make(data.Table, n)
		for i, origIdx := range idxs {
			rows[i] = out[origIdx]
		}

		// Precompute peer boundaries [peerStart[i], peerEnd[i]] (inclusive)
		// when Sort is specified and IgnorePeers is false.
		peerStart := make([]int, n)
		peerEnd := make([]int, n)
		if len(w.Sort) > 0 && !w.IgnorePeers {
			i := 0
			for i < n {
				j := i + 1
				for j < n && compareRows(rows[i], rows[j], w.Sort) == 0 {
					j++
				}
				for k := i; k < j; k++ {
					peerStart[k] = i
					peerEnd[k] = j - 1
				}
				i = j
			}
		} else {
			for i := range n {
				peerStart[i] = i
				peerEnd[i] = i
			}
		}

		// Precompute dense rank per position.
		denseRanks := make([]int, n)
		dr := 0
		for i := range n {
			if i == 0 || peerStart[i] != peerStart[i-1] {
				dr++
			}
			denseRanks[i] = dr
		}

		for _, op := range w.Ops {
			opName := strings.ToLower(strings.TrimSpace(op.Op))
			asName := op.OutputName()

			for i := range n {
				var val any
				var err error

				switch opName {
				case "row_number":
					val = float64(i + 1)

				case "rank":
					val = float64(peerStart[i] + 1)

				case "dense_rank":
					val = float64(denseRanks[i])

				case "percent_rank":
					if n <= 1 {
						val = 0.0
					} else {
						val = float64(peerStart[i]) / float64(n-1)
					}

				case "cume_dist":
					val = float64(peerEnd[i]+1) / float64(n)

				case "ntile":
					numBuckets := int(op.Param)
					if numBuckets <= 0 {
						numBuckets = 1
					}
					val = float64(int(math.Floor(float64(i*numBuckets)/float64(n))) + 1)

				case "lag":
					offset := int(op.Param)
					if offset == 0 {
						offset = 1
					}
					target := i - offset
					if target >= 0 && target < n {
						val = rows[target].Value(op.Field)
					} else {
						val = nil
					}

				case "lead":
					offset := int(op.Param)
					if offset == 0 {
						offset = 1
					}
					target := i + offset
					if target >= 0 && target < n {
						val = rows[target].Value(op.Field)
					} else {
						val = nil
					}

				default:
					lo, hi := resolveFrame(i, n, frame, peerStart, peerEnd, len(w.Sort) > 0 && !w.IgnorePeers)
					var slice data.Table
					if lo <= hi && lo < n && hi >= 0 {
						slice = rows[lo : hi+1]
					}
					switch opName {
					case "first_value":
						if len(slice) > 0 {
							val = slice[0].Value(op.Field)
						}
					case "last_value":
						if len(slice) > 0 {
							val = slice[len(slice)-1].Value(op.Field)
						}
					case "nth_value":
						k := int(op.Param)
						if k >= 1 && k <= len(slice) {
							val = slice[k-1].Value(op.Field)
						}
					default:
						val, err = computeAggregate(slice, opName, op.Field)
						if err != nil {
							return nil, fmt.Errorf("window: %w", err)
						}
					}
				}

				out[idxs[i]].Set(asName, val)
			}
		}
	}

	return out, nil
}

func resolveFrame(i, n int, frame [2]*int, peerStart, peerEnd []int, includePeers bool) (lo, hi int) {
	if frame[0] == nil {
		lo = 0
	} else {
		lo = i + *frame[0]
		if includePeers && *frame[0] == 0 {
			lo = peerStart[i]
		}
	}
	if frame[1] == nil {
		hi = n - 1
	} else {
		hi = i + *frame[1]
		if includePeers && *frame[1] == 0 {
			hi = peerEnd[i]
		}
	}
	if lo < 0 {
		lo = 0
	}
	if hi >= n {
		hi = n - 1
	}
	return lo, hi
}
