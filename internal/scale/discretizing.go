package scale

import (
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/alexrios/vego/internal/color"
)

// Quantize divides a continuous [d0, d1] domain into N uniform bins matching len(range).
type Quantize struct {
	d0         float64
	d1         float64
	thresholds []float64
	values     []any
	colors     []color.RGBA
}

// QuantizeOptions configures a quantize scale.
type QuantizeOptions struct {
	Domain     [2]float64
	Range      []any
	ColorRange []string
	Reverse    bool
	Nice       bool
	NiceCount  int
}

// NewQuantize constructs a D3-compatible quantize scale.
func NewQuantize(opts QuantizeOptions) (*Quantize, error) {
	d0, d1 := opts.Domain[0], opts.Domain[1]
	if opts.Nice {
		count := opts.NiceCount
		if count <= 0 {
			count = 10
		}
		d0, d1 = NiceRange(d0, d1, count)
	}

	vals, cols, err := buildDiscreteRange(opts.Range, opts.ColorRange, opts.Reverse)
	if err != nil {
		return nil, err
	}
	n := max(len(vals), len(cols))
	if n == 0 {
		return nil, fmt.Errorf("quantize scale requires a non-empty range")
	}

	thresholds := make([]float64, max(0, n-1))
	for i := range len(thresholds) {
		thresholds[i] = (float64(i+1)*d1 + float64(n-i-1)*d0) / float64(n)
	}

	return &Quantize{
		d0:         d0,
		d1:         d1,
		thresholds: thresholds,
		values:     vals,
		colors:     cols,
	}, nil
}

// Type returns TypeQuantize.
func (q *Quantize) Type() Type { return TypeQuantize }

// Domain returns [d0, d1].
func (q *Quantize) Domain() [2]float64 { return [2]float64{q.d0, q.d1} }

// Thresholds returns the N-1 bin boundary values.
func (q *Quantize) Thresholds() []float64 { return slices.Clone(q.thresholds) }

// Index returns the bin index [0, N-1] for value x.
func (q *Quantize) Index(x float64) int {
	if math.IsNaN(x) {
		return -1
	}
	return bisectRight(q.thresholds, x)
}

// Value maps x to its bin's range value.
func (q *Quantize) Value(x float64) any {
	idx := q.Index(x)
	if idx < 0 || idx >= len(q.values) {
		return nil
	}
	return q.values[idx]
}

// Color maps x to its bin's range color.
func (q *Quantize) Color(x float64) color.RGBA {
	idx := q.Index(x)
	if idx < 0 || idx >= len(q.colors) {
		return color.NoColor()
	}
	return q.colors[idx]
}

// InvertExtent returns the [lo, hi] domain interval corresponding to bin index i.
func (q *Quantize) InvertExtent(i int) [2]float64 {
	n := len(q.thresholds) + 1
	if i < 0 || i >= n {
		return [2]float64{math.NaN(), math.NaN()}
	}
	lo := q.d0
	if i > 0 {
		lo = q.thresholds[i-1]
	}
	hi := q.d1
	if i < len(q.thresholds) {
		hi = q.thresholds[i]
	}
	return [2]float64{lo, hi}
}

// Quantile maps a sampled numeric domain into N equal-count quantile bins.
type Quantile struct {
	sorted     []float64
	thresholds []float64
	values     []any
	colors     []color.RGBA
}

// QuantileOptions configures a quantile scale.
type QuantileOptions struct {
	Domain     []float64
	Range      []any
	ColorRange []string
	Reverse    bool
}

// NewQuantile constructs a D3-compatible quantile scale.
func NewQuantile(opts QuantileOptions) (*Quantile, error) {
	vals, cols, err := buildDiscreteRange(opts.Range, opts.ColorRange, opts.Reverse)
	if err != nil {
		return nil, err
	}
	n := max(len(vals), len(cols))
	if n == 0 {
		return nil, fmt.Errorf("quantile scale requires a non-empty range")
	}

	sorted := make([]float64, 0, len(opts.Domain))
	for _, v := range opts.Domain {
		if !math.IsNaN(v) {
			sorted = append(sorted, v)
		}
	}
	slices.Sort(sorted)

	thresholds := make([]float64, max(0, n-1))
	for i := range len(thresholds) {
		p := float64(i+1) / float64(n)
		thresholds[i] = quantileSorted(sorted, p)
	}

	return &Quantile{
		sorted:     sorted,
		thresholds: thresholds,
		values:     vals,
		colors:     cols,
	}, nil
}

// Type returns TypeQuantile.
func (q *Quantile) Type() Type { return TypeQuantile }

// Quantiles returns the N-1 computed quantile thresholds.
func (q *Quantile) Quantiles() []float64 { return slices.Clone(q.thresholds) }

// Index returns the bin index [0, N-1] for value x.
func (q *Quantile) Index(x float64) int {
	if math.IsNaN(x) {
		return -1
	}
	return bisectRight(q.thresholds, x)
}

// Value maps x to its quantile bin's range value.
func (q *Quantile) Value(x float64) any {
	idx := q.Index(x)
	if idx < 0 || idx >= len(q.values) {
		return nil
	}
	return q.values[idx]
}

// Color maps x to its quantile bin's range color.
func (q *Quantile) Color(x float64) color.RGBA {
	idx := q.Index(x)
	if idx < 0 || idx >= len(q.colors) {
		return color.NoColor()
	}
	return q.colors[idx]
}

// Threshold maps continuous values into discrete bins using explicit domain thresholds.
type Threshold struct {
	domain []float64
	values []any
	colors []color.RGBA
}

// ThresholdOptions configures a threshold scale.
type ThresholdOptions struct {
	Domain     []float64 // N-1 ascending breakpoints
	Range      []any     // N values
	ColorRange []string  // N colors
	Reverse    bool
}

// NewThreshold constructs a D3-compatible threshold scale.
func NewThreshold(opts ThresholdOptions) (*Threshold, error) {
	vals, cols, err := buildDiscreteRange(opts.Range, opts.ColorRange, opts.Reverse)
	if err != nil {
		return nil, err
	}
	n := max(len(vals), len(cols))
	if n == 0 {
		return nil, fmt.Errorf("threshold scale requires a non-empty range")
	}
	return &Threshold{
		domain: slices.Clone(opts.Domain),
		values: vals,
		colors: cols,
	}, nil
}

// Type returns TypeThreshold.
func (t *Threshold) Type() Type { return TypeThreshold }

// Domain returns a copy of the threshold breakpoints.
func (t *Threshold) Domain() []float64 { return slices.Clone(t.domain) }

// Index returns the bin index for x (clamped to len(range)-1).
func (t *Threshold) Index(x float64) int {
	if math.IsNaN(x) {
		return -1
	}
	n := max(len(t.values), len(t.colors))
	idx := bisectRight(t.domain, x)
	if idx >= n {
		return n - 1
	}
	return idx
}

// Value maps x to its threshold bin's range value.
func (t *Threshold) Value(x float64) any {
	idx := t.Index(x)
	if idx < 0 || idx >= len(t.values) {
		return nil
	}
	return t.values[idx]
}

// Color maps x to its threshold bin's range color.
func (t *Threshold) Color(x float64) color.RGBA {
	idx := t.Index(x)
	if idx < 0 || idx >= len(t.colors) {
		return color.NoColor()
	}
	return t.colors[idx]
}

func buildDiscreteRange(rangeVals []any, colorSpecs []string, reverse bool) ([]any, []color.RGBA, error) {
	var vals []any
	if len(rangeVals) > 0 {
		vals = slices.Clone(rangeVals)
		if reverse {
			slices.Reverse(vals)
		}
	}
	var cols []color.RGBA
	if len(colorSpecs) > 0 {
		raw := slices.Clone(colorSpecs)
		if reverse {
			slices.Reverse(raw)
		}
		cols = make([]color.RGBA, len(raw))
		for i, c := range raw {
			parsed, err := color.Parse(c)
			if err != nil {
				return nil, nil, err
			}
			cols[i] = parsed
		}
		if len(vals) == 0 {
			vals = make([]any, len(raw))
			for i, c := range raw {
				vals[i] = c
			}
		}
	}
	return vals, cols, nil
}

// bisectRight returns the insertion index where all elements < idx are <= x (exact D3 bisectRight).
func bisectRight(a []float64, x float64) int {
	return sort.Search(len(a), func(i int) bool { return a[i] > x })
}

// quantileSorted computes the R-7 quantile (exact D3 d3.quantileSorted).
func quantileSorted(sorted []float64, p float64) float64 {
	n := len(sorted)
	if n == 0 {
		return math.NaN()
	}
	if p <= 0 || n == 1 {
		return sorted[0]
	}
	if p >= 1 {
		return sorted[n-1]
	}
	idx := float64(n-1) * p
	lo := int(math.Floor(idx))
	hi := int(math.Ceil(idx))
	if lo == hi {
		return sorted[lo]
	}
	return sorted[lo] + (sorted[hi]-sorted[lo])*(idx-float64(lo))
}
