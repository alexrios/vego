package scale

import "math"

var (
	e10 = math.Sqrt(50)
	e5  = math.Sqrt(10)
	e2  = math.Sqrt(2)
)

// TickIncrement computes the D3-compatible tick step encoding.
// Positive values represent integer/power-of-10 steps (>= 1);
// negative values represent reciprocal steps (-10 means 0.1).
func TickIncrement(start, stop float64, count int) float64 {
	if count <= 0 || math.IsNaN(start) || math.IsNaN(stop) {
		return math.NaN()
	}
	step := (stop - start) / float64(count)
	power := math.Floor(math.Log10(step))
	errVal := step / math.Pow(10, power)
	var factor float64
	switch {
	case errVal >= e10:
		factor = 10
	case errVal >= e5:
		factor = 5
	case errVal >= e2:
		factor = 2
	default:
		factor = 1
	}
	if power >= 0 {
		return factor * math.Pow(10, power)
	}
	return -math.Pow(10, -power) / factor
}

// TickStep returns the exact D3 numeric step size between ticks.
func TickStep(start, stop float64, count int) float64 {
	if count <= 0 || start == stop {
		return 0
	}
	reverse := stop < start
	if reverse {
		start, stop = stop, start
	}
	step0 := math.Abs(stop-start) / float64(count)
	step1 := math.Pow(10, math.Floor(math.Log10(step0)))
	errVal := step0 / step1
	switch {
	case errVal >= e10:
		step1 *= 10
	case errVal >= e5:
		step1 *= 5
	case errVal >= e2:
		step1 *= 2
	}
	if reverse {
		return -step1
	}
	return step1
}

// Ticks generates D3-exact nice tick values between start and stop.
func Ticks(start, stop float64, count int) []float64 {
	if count <= 0 || math.IsNaN(start) || math.IsNaN(stop) {
		return nil
	}
	if start == stop {
		return []float64{start}
	}
	reverse := stop < start
	if reverse {
		start, stop = stop, start
	}

	step := TickIncrement(start, stop, count)
	if step == 0 || math.IsNaN(step) || math.IsInf(step, 0) {
		return nil
	}

	var ticks []float64
	if step > 0 {
		r0 := math.Round(start / step)
		r1 := math.Round(stop / step)
		if r0*step < start {
			r0++
		}
		if r1*step > stop {
			r1--
		}
		n := int(r1 - r0 + 1)
		if n <= 0 {
			return nil
		}
		ticks = make([]float64, n)
		for i := range n {
			ticks[i] = (r0 + float64(i)) * step
		}
	} else {
		inv := -step
		r0 := math.Round(start * inv)
		r1 := math.Round(stop * inv)
		if r0/inv < start {
			r0++
		}
		if r1/inv > stop {
			r1--
		}
		n := int(r1 - r0 + 1)
		if n <= 0 {
			return nil
		}
		ticks = make([]float64, n)
		for i := range n {
			ticks[i] = (r0 + float64(i)) / inv
		}
	}

	if reverse {
		for i, j := 0, len(ticks)-1; i < j; i, j = i+1, j-1 {
			ticks[i], ticks[j] = ticks[j], ticks[i]
		}
	}
	return ticks
}

// NiceRange expands [start, stop] to D3-exact nice tick boundaries.
func NiceRange(start, stop float64, count int) (float64, float64) {
	if count <= 0 || start == stop || math.IsNaN(start) || math.IsNaN(stop) {
		return start, stop
	}
	reverse := stop < start
	if reverse {
		start, stop = stop, start
	}
	prestep := math.NaN()
	for range 10 {
		step := TickIncrement(start, stop, count)
		if step == prestep {
			break
		}
		if step > 0 {
			start = math.Floor(start/step) * step
			stop = math.Ceil(stop/step) * step
		} else if step < 0 {
			inv := -step
			start = math.Floor(start*inv) / inv
			stop = math.Ceil(stop*inv) / inv
		} else {
			break
		}
		prestep = step
	}
	if reverse {
		return stop, start
	}
	return start, stop
}
