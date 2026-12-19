package scale

import (
	"fmt"
	"math"
	"slices"

	"github.com/alexrios/vego/internal/color"
	"github.com/alexrios/vego/internal/format"
)

// Type identifies a Vega/Vega-Lite scale type.
type Type string

const (
	TypeLinear    Type = "linear"
	TypeLog       Type = "log"
	TypeSqrt      Type = "sqrt"
	TypePow       Type = "pow"
	TypeSymlog    Type = "symlog"
	TypeTime      Type = "time"
	TypeUTC       Type = "utc"
	TypeBand      Type = "band"
	TypePoint     Type = "point"
	TypeOrdinal   Type = "ordinal"
	TypeQuantize  Type = "quantize"
	TypeQuantile  Type = "quantile"
	TypeThreshold Type = "threshold"
)

// Continuous represents linear, log, sqrt, pow, and symlog scales,
// supporting both numeric positional ranges and color ramp ranges.
type Continuous struct {
	kind      Type
	domain    []float64
	rangeNum  []float64
	ramp      *color.Ramp
	base      float64
	exponent  float64
	constant  float64
	clamp     bool
	reverse   bool
	round     bool
	zero      bool
	domainMid *float64
}

// ContinuousOptions configures a continuous numeric scale.
type ContinuousOptions struct {
	Type       Type
	Domain     []float64
	Range      []float64
	ColorRange []string
	ColorSpace color.Space
	Base       float64 // log base (default 10)
	Exponent   float64 // pow exponent (default 1; sqrt forces 0.5)
	Constant   float64 // symlog constant (default 1)
	Zero       bool
	Nice       bool
	NiceCount  int // default 10 when Nice is true
	Clamp      bool
	Reverse    bool
	Round      bool
	DomainMid  *float64
}

// NewContinuous constructs a linear, log, sqrt, pow, or symlog scale.
func NewContinuous(opts ContinuousOptions) (*Continuous, error) {
	kind := opts.Type
	if kind == "" {
		kind = TypeLinear
	}
	switch kind {
	case TypeLinear, TypeLog, TypeSqrt, TypePow, TypeSymlog:
	default:
		return nil, fmt.Errorf("invalid continuous scale type %q", kind)
	}

	s := &Continuous{
		kind:     kind,
		base:     opts.Base,
		exponent: opts.Exponent,
		constant: opts.Constant,
		clamp:    opts.Clamp,
		reverse:  opts.Reverse,
		round:    opts.Round,
		zero:     opts.Zero,
	}
	if s.base <= 0 || s.base == 1 {
		s.base = 10
	}
	if kind == TypeSqrt {
		s.exponent = 0.5
	} else if s.exponent == 0 {
		s.exponent = 1
	}
	if s.constant <= 0 {
		s.constant = 1
	}

	dom := slices.Clone(opts.Domain)
	if len(dom) == 0 {
		dom = []float64{0, 1}
	} else if len(dom) == 1 {
		dom = []float64{dom[0], dom[0]}
	}

	if opts.Zero && kind != TypeLog && len(dom) >= 2 {
		lo := min(dom[0], dom[len(dom)-1])
		hi := max(dom[0], dom[len(dom)-1])
		if lo > 0 {
			if dom[0] <= dom[len(dom)-1] {
				dom[0] = 0
			} else {
				dom[len(dom)-1] = 0
			}
		} else if hi < 0 {
			if dom[0] <= dom[len(dom)-1] {
				dom[len(dom)-1] = 0
			} else {
				dom[0] = 0
			}
		}
	}

	if opts.DomainMid != nil && len(dom) == 2 {
		mid := *opts.DomainMid
		s.domainMid = &mid
		d0, d1 := dom[0], dom[1]
		if d0 <= d1 {
			if mid < d0 {
				d0 = mid
			}
			if mid > d1 {
				d1 = mid
			}
			dom = []float64{d0, mid, d1}
		} else {
			if mid > d0 {
				d0 = mid
			}
			if mid < d1 {
				d1 = mid
			}
			dom = []float64{d0, mid, d1}
		}
	}

	s.domain = dom

	if opts.Nice {
		count := opts.NiceCount
		if count <= 0 {
			count = 10
		}
		s.Nice(count)
	}

	if len(opts.Range) > 0 {
		s.rangeNum = slices.Clone(opts.Range)
	} else {
		s.rangeNum = []float64{0, 1}
	}
	if s.reverse && len(s.rangeNum) >= 2 {
		slices.Reverse(s.rangeNum)
	}

	if len(opts.ColorRange) > 0 {
		cols := slices.Clone(opts.ColorRange)
		if s.reverse {
			slices.Reverse(cols)
		}
		ramp, err := color.ParseRamp(cols, opts.ColorSpace)
		if err != nil {
			return nil, err
		}
		s.ramp = ramp
	}

	return s, nil
}

// Type returns the scale type.
func (s *Continuous) Type() Type { return s.kind }

// Domain returns a copy of the numeric domain.
func (s *Continuous) Domain() []float64 { return slices.Clone(s.domain) }

// Range returns a copy of the numeric range.
func (s *Continuous) Range() []float64 { return slices.Clone(s.rangeNum) }

// Ramp returns the color ramp if configured.
func (s *Continuous) Ramp() *color.Ramp { return s.ramp }

// Nice expands the domain to nice tick boundaries.
func (s *Continuous) Nice(count int) {
	if len(s.domain) < 2 {
		return
	}
	if count <= 0 {
		count = 10
	}
	last := len(s.domain) - 1
	if s.kind == TypeLog {
		d0, d1 := s.domain[0], s.domain[last]
		if d0 > 0 && d1 > 0 {
			logB := math.Log(s.base)
			if d0 <= d1 {
				s.domain[0] = math.Pow(s.base, math.Floor(math.Log(d0)/logB))
				s.domain[last] = math.Pow(s.base, math.Ceil(math.Log(d1)/logB))
			} else {
				s.domain[0] = math.Pow(s.base, math.Ceil(math.Log(d0)/logB))
				s.domain[last] = math.Pow(s.base, math.Floor(math.Log(d1)/logB))
			}
		}
		return
	}

	if s.domainMid != nil && len(s.domain) == 3 {
		mid := s.domain[1]
		lo, hi := NiceRange(s.domain[0], s.domain[2], count)
		if lo <= hi {
			lo = min(lo, mid)
			hi = max(hi, mid)
		}
		s.domain[0] = lo
		s.domain[2] = hi
		return
	}

	lo, hi := NiceRange(s.domain[0], s.domain[last], count)
	s.domain[0] = lo
	s.domain[last] = hi
}

func (s *Continuous) transform(x float64) float64 {
	switch s.kind {
	case TypeLog:
		if x <= 0 {
			return math.NaN()
		}
		return math.Log(x) / math.Log(s.base)
	case TypeSqrt:
		if x < 0 {
			return -math.Sqrt(-x)
		}
		return math.Sqrt(x)
	case TypePow:
		if x < 0 {
			return -math.Pow(-x, s.exponent)
		}
		return math.Pow(x, s.exponent)
	case TypeSymlog:
		if x < 0 {
			return -math.Log1p(-x / s.constant)
		}
		return math.Log1p(x / s.constant)
	default:
		return x
	}
}

func (s *Continuous) untransform(y float64) float64 {
	switch s.kind {
	case TypeLog:
		return math.Pow(s.base, y)
	case TypeSqrt:
		if y < 0 {
			return -(y * y)
		}
		return y * y
	case TypePow:
		inv := 1.0 / s.exponent
		if y < 0 {
			return -math.Pow(-y, inv)
		}
		return math.Pow(y, inv)
	case TypeSymlog:
		if y < 0 {
			return -s.constant * math.Expm1(-y)
		}
		return s.constant * math.Expm1(y)
	default:
		return y
	}
}

// Normalize maps a domain value x into normalized [0, 1] space (supporting piecewise & DomainMid).
func (s *Continuous) Normalize(x float64) float64 {
	if len(s.domain) < 2 || math.IsNaN(x) {
		return math.NaN()
	}
	if len(s.domain) == 2 {
		t0 := s.transform(s.domain[0])
		t1 := s.transform(s.domain[1])
		tx := s.transform(x)
		if t1 == t0 {
			return 0.5
		}
		u := (tx - t0) / (t1 - t0)
		if s.clamp {
			u = max(0.0, min(1.0, u))
		}
		return u
	}

	// Piecewise domain (e.g., 3-point diverging DomainMid).
	n := len(s.domain) - 1
	desc := s.domain[0] > s.domain[n]
	seg := 0
	for i := range n {
		seg = i
		d0, d1 := s.domain[i], s.domain[i+1]
		if !desc {
			if x <= d1 || i == n-1 {
				break
			}
		} else {
			if x >= d1 || i == n-1 {
				break
			}
		}
		_ = d0
	}
	t0 := s.transform(s.domain[seg])
	t1 := s.transform(s.domain[seg+1])
	tx := s.transform(x)
	var local float64
	if t1 == t0 {
		local = 0.5
	} else {
		local = (tx - t0) / (t1 - t0)
	}
	u := (float64(seg) + local) / float64(n)
	if s.clamp {
		u = max(0.0, min(1.0, u))
	}
	return u
}

// Scale maps a domain value x to the numeric range.
func (s *Continuous) Scale(x float64) float64 {
	if len(s.rangeNum) == 0 || math.IsNaN(x) {
		return math.NaN()
	}
	if len(s.rangeNum) == 1 {
		return s.rangeNum[0]
	}

	// Piecewise domain/range with equal lengths.
	if len(s.domain) == len(s.rangeNum) && len(s.domain) > 2 {
		n := len(s.domain) - 1
		desc := s.domain[0] > s.domain[n]
		seg := 0
		for i := range n {
			seg = i
			if (!desc && (x <= s.domain[i+1] || i == n-1)) || (desc && (x >= s.domain[i+1] || i == n-1)) {
				break
			}
		}
		t0 := s.transform(s.domain[seg])
		t1 := s.transform(s.domain[seg+1])
		tx := s.transform(x)
		u := 0.5
		if t1 != t0 {
			u = (tx - t0) / (t1 - t0)
		}
		if s.clamp {
			u = max(0.0, min(1.0, u))
		}
		out := s.rangeNum[seg] + (s.rangeNum[seg+1]-s.rangeNum[seg])*u
		if s.round {
			out = math.Round(out)
		}
		return out
	}

	u := s.Normalize(x)
	if math.IsNaN(u) {
		return math.NaN()
	}
	r0 := s.rangeNum[0]
	r1 := s.rangeNum[len(s.rangeNum)-1]
	out := r0 + (r1-r0)*u
	if s.round {
		out = math.Round(out)
	}
	return out
}

// Invert maps a numeric range value back into the domain.
func (s *Continuous) Invert(y float64) float64 {
	if len(s.domain) < 2 || len(s.rangeNum) < 2 || math.IsNaN(y) {
		return math.NaN()
	}
	r0 := s.rangeNum[0]
	r1 := s.rangeNum[len(s.rangeNum)-1]
	if r1 == r0 {
		return s.domain[0]
	}
	u := (y - r0) / (r1 - r0)
	if s.clamp {
		u = max(0.0, min(1.0, u))
	}
	if len(s.domain) == 2 {
		t0 := s.transform(s.domain[0])
		t1 := s.transform(s.domain[1])
		return s.untransform(t0 + (t1-t0)*u)
	}
	n := len(s.domain) - 1
	pos := u * float64(n)
	seg := max(0, min(n-1, int(math.Floor(pos))))
	local := pos - float64(seg)
	t0 := s.transform(s.domain[seg])
	t1 := s.transform(s.domain[seg+1])
	return s.untransform(t0 + (t1-t0)*local)
}

// Color maps a domain value onto the configured color ramp.
func (s *Continuous) Color(x float64) color.RGBA {
	if s.ramp == nil || math.IsNaN(x) {
		return color.NoColor()
	}
	return s.ramp.At(s.Normalize(x))
}

// Ticks returns nice tick values for the scale domain.
func (s *Continuous) Ticks(count int) []float64 {
	if len(s.domain) < 2 {
		return nil
	}
	if count <= 0 {
		count = 10
	}
	d0 := s.domain[0]
	d1 := s.domain[len(s.domain)-1]
	if s.kind == TypeLog {
		return s.logTicks(d0, d1, count)
	}
	return Ticks(d0, d1, count)
}

func (s *Continuous) logTicks(d0, d1 float64, count int) []float64 {
	if d0 <= 0 || d1 <= 0 {
		return nil
	}
	reverse := d1 < d0
	if reverse {
		d0, d1 = d1, d0
	}
	logB := math.Log(s.base)
	i := math.Floor(math.Log(d0) / logB)
	j := math.Ceil(math.Log(d1) / logB)
	var ticks []float64
	if math.Mod(s.base, 1) == 0 && j-i < float64(count) {
		baseInt := int(s.base)
		for exp := i; exp <= j; exp++ {
			p := math.Pow(s.base, exp)
			for k := 1; k < baseInt; k++ {
				v := p * float64(k)
				if v < d0 {
					continue
				}
				if v > d1 {
					break
				}
				ticks = append(ticks, v)
			}
		}
	} else {
		exps := Ticks(i, j, min(int(j-i), count))
		for _, exp := range exps {
			v := math.Pow(s.base, exp)
			if v >= d0 && v <= d1 {
				ticks = append(ticks, v)
			}
		}
	}
	if len(ticks) == 0 {
		ticks = []float64{d0, d1}
	}
	if reverse {
		slices.Reverse(ticks)
	}
	return ticks
}

// TickFormat returns a D3-compatible tick formatter function for this scale.
func (s *Continuous) TickFormat(count int, spec string, loc format.FormatLocale) func(float64) string {
	if count <= 0 {
		count = 10
	}
	d0, d1 := 0.0, 1.0
	if len(s.domain) >= 2 {
		d0, d1 = s.domain[0], s.domain[len(s.domain)-1]
	}

	if spec != "" {
		parsed, err := format.ParseNumberSpec(spec)
		if err == nil {
			if !parsed.HasPrecision {
				step := TickStep(d0, d1, count)
				switch parsed.Type {
				case 'f', '%':
					if parsed.Type == '%' {
						parsed.Precision = format.PrecisionFixed(step * 100)
					} else {
						parsed.Precision = format.PrecisionFixed(step)
					}
					parsed.HasPrecision = true
				case 's':
					ref := max(math.Abs(d0), math.Abs(d1))
					parsed.Precision = format.PrecisionPrefix(step, ref)
					parsed.HasPrecision = true
				case 'e', 'g', 'r', 'p':
					ref := max(math.Abs(d0), math.Abs(d1))
					parsed.Precision = format.PrecisionRound(step, ref)
					parsed.HasPrecision = true
				}
			}
			return func(v float64) string {
				return parsed.Format(v, loc)
			}
		}
	}

	step := TickStep(d0, d1, count)
	prec := format.PrecisionFixed(step)
	parsed := format.NumberSpec{
		Fill:         ' ',
		Align:        '>',
		Sign:         '-',
		Comma:        true,
		Precision:    prec,
		HasPrecision: true,
		Type:         'f',
	}
	return func(v float64) string {
		return parsed.Format(v, loc)
	}
}
