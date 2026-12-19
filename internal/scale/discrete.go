package scale

import (
	"math"
	"slices"

	"github.com/alexrios/vego/internal/color"
)

// Band represents D3 band and point positional discrete scales.
type Band struct {
	kind         Type
	domain       []string
	index        map[string]int
	rangeNum     [2]float64
	paddingInner float64
	paddingOuter float64
	align        float64
	round        bool
	reverse      bool
	start        float64
	step         float64
	bandwidth    float64
	reversedSpan bool
}

// BandOptions configures a band or point scale.
type BandOptions struct {
	Point        bool
	Domain       []string
	Range        [2]float64
	Padding      *float64 // sets both inner & outer for band, outer for point
	PaddingInner *float64
	PaddingOuter *float64
	Align        *float64 // default 0.5
	Round        bool
	Reverse      bool
}

// NewBand constructs a D3-exact band or point scale.
func NewBand(opts BandOptions) *Band {
	kind := TypeBand
	if opts.Point {
		kind = TypePoint
	}

	// Deduplicate domain preserving insertion order (matching D3).
	domain := make([]string, 0, len(opts.Domain))
	index := make(map[string]int, len(opts.Domain))
	for _, d := range opts.Domain {
		if _, exists := index[d]; !exists {
			index[d] = len(domain)
			domain = append(domain, d)
		}
	}

	pInner := 0.0
	pOuter := 0.0
	if opts.Padding != nil {
		pOuter = *opts.Padding
		if !opts.Point {
			pInner = *opts.Padding
		}
	}
	if opts.PaddingInner != nil && !opts.Point {
		pInner = *opts.PaddingInner
	}
	if opts.PaddingOuter != nil {
		pOuter = *opts.PaddingOuter
	}
	if opts.Point {
		pInner = 1.0
	}
	pInner = max(0.0, min(1.0, pInner))
	pOuter = max(0.0, pOuter)

	align := 0.5
	if opts.Align != nil {
		align = max(0.0, min(1.0, *opts.Align))
	}

	r := opts.Range
	if opts.Reverse {
		r[0], r[1] = r[1], r[0]
	}

	b := &Band{
		kind:         kind,
		domain:       domain,
		index:        index,
		rangeNum:     r,
		paddingInner: pInner,
		paddingOuter: pOuter,
		align:        align,
		round:        opts.Round,
		reverse:      opts.Reverse,
	}
	b.rescale()
	return b
}

func (b *Band) rescale() {
	n := len(b.domain)
	start, stop := b.rangeNum[0], b.rangeNum[1]
	b.reversedSpan = stop < start
	if b.reversedSpan {
		start, stop = stop, start
	}
	span := stop - start
	denom := max(1.0, float64(n)-b.paddingInner+2*b.paddingOuter)
	step := span / denom
	if b.round {
		step = math.Floor(step)
	}
	start += (span - step*(float64(n)-b.paddingInner)) * b.align
	bandwidth := step * (1 - b.paddingInner)
	if b.round {
		start = math.Round(start)
		bandwidth = math.Round(bandwidth)
	}
	b.start = start
	b.step = step
	b.bandwidth = bandwidth
}

// Type returns TypeBand or TypePoint.
func (b *Band) Type() Type { return b.kind }

// Domain returns a copy of the ordered unique category domain.
func (b *Band) Domain() []string { return slices.Clone(b.domain) }

// Range returns the [start, stop] pixel range.
func (b *Band) Range() [2]float64 { return b.rangeNum }

// Bandwidth returns the width of each band (0 for point scales).
func (b *Band) Bandwidth() float64 { return b.bandwidth }

// Step returns the distance between starts of adjacent bands/points.
func (b *Band) Step() float64 { return b.step }

// Scale maps a category key to its band start (or point center) coordinate.
// Returns (pos, true) if key is in domain, or (NaN, false) if unknown.
func (b *Band) Scale(key string) (float64, bool) {
	idx, ok := b.index[key]
	if !ok {
		return math.NaN(), false
	}
	if b.reversedSpan {
		idx = len(b.domain) - 1 - idx
	}
	return b.start + b.step*float64(idx), true
}

// Center returns the midpoint of the band for key (same as Scale for point scales).
func (b *Band) Center(key string) (float64, bool) {
	pos, ok := b.Scale(key)
	if !ok {
		return math.NaN(), false
	}
	return pos + b.bandwidth/2, true
}

// Ordinal maps discrete category keys to discrete range values (colors, shapes, strings, etc.).
type Ordinal struct {
	domain     []string
	index      map[string]int
	values     []any
	colors     []color.RGBA
	unknown    any
	hasUnknown bool
}

// OrdinalOptions configures an ordinal scale.
type OrdinalOptions struct {
	Domain     []string
	Range      []any
	ColorRange []string
	Reverse    bool
	Unknown    any
	HasUnknown bool
}

// NewOrdinal constructs an ordinal scale.
func NewOrdinal(opts OrdinalOptions) (*Ordinal, error) {
	domain := make([]string, 0, len(opts.Domain))
	index := make(map[string]int, len(opts.Domain))
	for _, d := range opts.Domain {
		if _, exists := index[d]; !exists {
			index[d] = len(domain)
			domain = append(domain, d)
		}
	}

	var vals []any
	if len(opts.Range) > 0 {
		vals = slices.Clone(opts.Range)
		if opts.Reverse {
			slices.Reverse(vals)
		}
	}

	var cols []color.RGBA
	if len(opts.ColorRange) > 0 {
		raw := slices.Clone(opts.ColorRange)
		if opts.Reverse {
			slices.Reverse(raw)
		}
		cols = make([]color.RGBA, len(raw))
		for i, c := range raw {
			parsed, err := color.Parse(c)
			if err != nil {
				return nil, err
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

	return &Ordinal{
		domain:     domain,
		index:      index,
		values:     vals,
		colors:     cols,
		unknown:    opts.Unknown,
		hasUnknown: opts.HasUnknown,
	}, nil
}

// Type returns TypeOrdinal.
func (o *Ordinal) Type() Type { return TypeOrdinal }

// Domain returns a copy of the ordinal domain.
func (o *Ordinal) Domain() []string { return slices.Clone(o.domain) }

// Value maps key to its range value, cycling modulo len(range) like D3.
func (o *Ordinal) Value(key string) any {
	idx, ok := o.index[key]
	if !ok {
		if o.hasUnknown {
			return o.unknown
		}
		return nil
	}
	if len(o.values) == 0 {
		return nil
	}
	return o.values[idx%len(o.values)]
}

// Color maps key to its range color, cycling modulo len(colors) like D3.
func (o *Ordinal) Color(key string) color.RGBA {
	idx, ok := o.index[key]
	if !ok || len(o.colors) == 0 {
		return color.NoColor()
	}
	return o.colors[idx%len(o.colors)]
}
