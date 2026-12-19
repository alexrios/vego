package transform

import (
	"fmt"
	"math"

	"github.com/alexrios/vego/internal/data"
)

// MaxBinsCap is the hard upper bound on generated bin count to prevent
// pathological memory or CPU usage on extreme extents or tiny steps.
const MaxBinsCap = 10000

// BinParams configures D3/Vega nice binning.
type BinParams struct {
	MaxBins   int
	Step      float64
	Steps     []float64
	MinStep   float64
	Base      float64
	Divide    []float64
	Extent    [2]float64
	HasExtent bool
	Nice      *bool
	Anchor    *float64
}

// BinSpec describes the computed bin grid [Start, Stop] with step width Step.
type BinSpec struct {
	Start float64
	Stop  float64
	Step  float64
}

// Count returns the number of bins in the spec.
func (b BinSpec) Count() int {
	if b.Step <= 0 || b.Stop <= b.Start {
		return 0
	}
	n := int(math.Ceil((b.Stop - b.Start) / b.Step))
	if n > MaxBinsCap {
		return MaxBinsCap
	}
	return n
}

// BinFor returns the [binStart, binEnd] interval containing value v, matching
// Vega's Bin transform (including clamping v == Stop into the final bin and
// guarding against floating-point floor drift).
func (b BinSpec) BinFor(v float64) (start, end float64) {
	if b.Step <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return math.NaN(), math.NaN()
	}
	const eps = 1e-12
	boundEps := eps * max(math.Abs(b.Start), math.Abs(b.Stop))
	if v < b.Start-boundEps {
		return math.Inf(-1), math.Inf(-1)
	}
	if v > b.Stop+boundEps {
		return math.Inf(1), math.Inf(1)
	}
	clamped := max(b.Start, min(v, b.Stop-b.Step))
	k := math.Floor(eps + (clamped-b.Start)/b.Step)
	start = b.Start + b.Step*k
	end = b.Start + b.Step*(k+1)
	// Clean floating-point noise near zero.
	if math.Abs(start) < b.Step*1e-12 {
		start = 0
	}
	if math.Abs(end) < b.Step*1e-12 {
		end = 0
	}
	return start, end
}

// ComputeBins implements Vega/D3's nice binning algorithm (vega-statistics/src/bin.js),
// enforcing MaxBinsCap (10,000 bins).
func ComputeBins(extent [2]float64, p BinParams) BinSpec {
	maxb := p.MaxBins
	if maxb <= 0 {
		maxb = 20
	}
	if maxb > MaxBinsCap {
		maxb = MaxBinsCap
	}

	base := p.Base
	if base <= 1 {
		base = 10
	}
	logb := math.Log(base)
	div := p.Divide
	if len(div) == 0 {
		div = []float64{5, 2}
	}

	minVal := extent[0]
	maxVal := extent[1]
	if minVal > maxVal {
		minVal, maxVal = maxVal, minVal
	}

	span := maxVal - minVal
	if span == 0 {
		if minVal != 0 {
			span = math.Abs(minVal)
		} else {
			span = 1
		}
	}

	var step float64
	if p.Step > 0 {
		step = p.Step
	} else if len(p.Steps) > 0 {
		v := span / float64(maxb)
		i := 0
		for i < len(p.Steps) && p.Steps[i] < v {
			i++
		}
		if i > 0 {
			step = p.Steps[i-1]
		} else {
			step = p.Steps[0]
		}
	} else {
		level := math.Ceil(math.Log(float64(maxb)) / logb)
		minstep := p.MinStep
		if minstep < 0 {
			minstep = 0
		}
		step = math.Max(minstep, math.Pow(base, math.Round(math.Log(span)/logb)-level))

		// Increase step size if too many bins.
		for math.Ceil(span/step) > float64(maxb) {
			step *= base
		}

		// Decrease step size if allowed.
		for _, d := range div {
			if d <= 0 {
				continue
			}
			v := step / d
			if v >= minstep && span/v <= float64(maxb) {
				step = v
			}
		}
	}

	// Hard cap to at most MaxBinsCap bins even when caller supplied a tiny explicit step.
	if step <= 0 || math.IsNaN(step) || math.IsInf(step, 0) {
		step = span / float64(maxb)
	}
	if (maxVal-minVal)/step > MaxBinsCap {
		step = (maxVal - minVal) / MaxBinsCap
	}

	// Update precision, min and max.
	logStep := math.Log(step)
	precision := 0.0
	if logStep < 0 {
		precision = math.Trunc(-logStep/logb) + 1
	}
	eps := math.Pow(base, -precision-1)

	nice := true
	if p.Nice != nil {
		nice = *p.Nice
	}
	if nice {
		v := math.Floor(minVal/step+eps) * step
		if minVal < v {
			minVal = v - step
		} else {
			minVal = v
		}
		maxVal = math.Ceil(maxVal/step) * step
	}

	if p.Anchor != nil {
		anchor := *p.Anchor
		shift := math.Mod(anchor-minVal, step)
		if shift < 0 {
			shift += step
		}
		if shift > 0 && shift < step {
			minVal -= (step - shift)
		}
	}

	stop := maxVal
	if stop <= minVal {
		stop = minVal + step
	}

	return BinSpec{
		Start: minVal,
		Stop:  stop,
		Step:  step,
	}
}

// Bin discretizes a quantitative Field into nice intervals, writing [bin_start, bin_end]
// into As[0] and As[1] (defaulting to ["bin_"+Field, "bin_"+Field+"_end"]).
type Bin struct {
	Field string
	As    []string
	BinParams
}

// Apply runs the Bin transform and returns the transformed table.
func (b Bin) Apply(table data.Table) (data.Table, error) {
	out, _, err := b.ApplyWithSpec(table)
	return out, err
}

// ApplyWithSpec runs the Bin transform and also returns the computed BinSpec.
func (b Bin) ApplyWithSpec(table data.Table) (data.Table, BinSpec, error) {
	if b.Field == "" {
		return nil, BinSpec{}, fmt.Errorf("bin: missing field")
	}

	ext := b.Extent
	if !b.HasExtent {
		mn, mx, ok := table.Extent(b.Field)
		if !ok {
			out := make(data.Table, len(table))
			for i, r := range table {
				out[i] = r.Clone()
			}
			return out, BinSpec{}, nil
		}
		ext = [2]float64{mn, mx}
	}

	spec := ComputeBins(ext, b.BinParams)
	asStart := "bin_" + b.Field
	asEnd := asStart + "_end"
	if len(b.As) >= 1 && b.As[0] != "" {
		asStart = b.As[0]
		asEnd = asStart + "_end"
	}
	if len(b.As) >= 2 && b.As[1] != "" {
		asEnd = b.As[1]
	}

	out := make(data.Table, len(table))
	for i, r := range table {
		nr := r.Clone()
		if v, ok := r.Float(b.Field); ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
			s, e := spec.BinFor(v)
			nr.Set(asStart, s)
			nr.Set(asEnd, e)
		} else {
			nr.Set(asStart, nil)
			nr.Set(asEnd, nil)
		}
		out[i] = nr
	}
	return out, spec, nil
}
