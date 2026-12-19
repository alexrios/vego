package scale

import (
	"math"
	"slices"
	"strings"
	"time"

	"github.com/alexrios/vego/internal/color"
	"github.com/alexrios/vego/internal/format"
)

// Time represents D3 time and utc scales.
type Time struct {
	kind     Type
	loc      *time.Location
	domain   [2]time.Time
	rangeNum [2]float64
	ramp     *color.Ramp
	clamp    bool
	reverse  bool
	round    bool
}

// TimeOptions configures a time or utc scale.
type TimeOptions struct {
	UTC        bool
	Location   *time.Location // defaults to time.Local when !UTC, time.UTC when UTC
	Domain     [2]time.Time
	Range      [2]float64
	ColorRange []string
	ColorSpace color.Space
	Nice       bool
	NiceCount  int
	Clamp      bool
	Reverse    bool
	Round      bool
	Padding    float64 // pixel padding inset on both ends of Range
}

// NewTime constructs a time (local) or utc scale.
func NewTime(opts TimeOptions) (*Time, error) {
	loc := opts.Location
	kind := TypeTime
	if opts.UTC {
		loc = time.UTC
		kind = TypeUTC
	} else if loc == nil {
		loc = time.Local
	}

	d0, d1 := opts.Domain[0].In(loc), opts.Domain[1].In(loc)
	r := opts.Range
	if r[0] == 0 && r[1] == 0 {
		r = [2]float64{0, 1}
	}
	if opts.Reverse {
		r[0], r[1] = r[1], r[0]
	}
	if opts.Padding > 0 {
		span := math.Abs(r[1] - r[0])
		if span > 2*opts.Padding {
			if r[1] > r[0] {
				r[0] += opts.Padding
				r[1] -= opts.Padding
			} else {
				r[0] -= opts.Padding
				r[1] += opts.Padding
			}
		}
	}

	s := &Time{
		kind:     kind,
		loc:      loc,
		domain:   [2]time.Time{d0, d1},
		rangeNum: r,
		clamp:    opts.Clamp,
		reverse:  opts.Reverse,
		round:    opts.Round,
	}

	if opts.Nice {
		count := opts.NiceCount
		if count <= 0 {
			count = 10
		}
		s.Nice(count)
	}

	if len(opts.ColorRange) > 0 {
		cols := slices.Clone(opts.ColorRange)
		if opts.Reverse {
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

// Type returns TypeTime or TypeUTC.
func (s *Time) Type() Type { return s.kind }

// Domain returns the [start, stop] time domain.
func (s *Time) Domain() [2]time.Time { return s.domain }

// Range returns the [start, stop] numeric range.
func (s *Time) Range() [2]float64 { return s.rangeNum }

// Ramp returns the color ramp if configured.
func (s *Time) Ramp() *color.Ramp { return s.ramp }

// Normalize maps t into [0, 1] relative to the time domain.
func (s *Time) Normalize(t time.Time) float64 {
	t0 := float64(s.domain[0].UnixMilli())
	t1 := float64(s.domain[1].UnixMilli())
	tx := float64(t.UnixMilli())
	if t1 == t0 {
		return 0.5
	}
	u := (tx - t0) / (t1 - t0)
	if s.clamp {
		u = max(0.0, min(1.0, u))
	}
	return u
}

// Scale maps t to the numeric range.
func (s *Time) Scale(t time.Time) float64 {
	u := s.Normalize(t)
	out := s.rangeNum[0] + (s.rangeNum[1]-s.rangeNum[0])*u
	if s.round {
		out = math.Round(out)
	}
	return out
}

// Invert maps a numeric range value back to a time.Time in the scale's location.
func (s *Time) Invert(px float64) time.Time {
	r0, r1 := s.rangeNum[0], s.rangeNum[1]
	if r1 == r0 {
		return s.domain[0]
	}
	u := (px - r0) / (r1 - r0)
	if s.clamp {
		u = max(0.0, min(1.0, u))
	}
	t0 := float64(s.domain[0].UnixMilli())
	t1 := float64(s.domain[1].UnixMilli())
	ms := int64(math.Round(t0 + (t1-t0)*u))
	return time.UnixMilli(ms).In(s.loc)
}

// Color maps t onto the configured color ramp.
func (s *Time) Color(t time.Time) color.RGBA {
	if s.ramp == nil {
		return color.NoColor()
	}
	return s.ramp.At(s.Normalize(t))
}

type timeUnitKind int

const (
	unitSecond timeUnitKind = iota
	unitMinute
	unitHour
	unitDay
	unitWeek
	unitMonth
	unitYear
)

type timeInterval struct {
	unit     timeUnitKind
	step     int
	duration float64 // approximate milliseconds
}

var d3TimeIntervals = []timeInterval{
	{unitSecond, 1, 1e3},
	{unitSecond, 5, 5e3},
	{unitSecond, 15, 15e3},
	{unitSecond, 30, 30e3},
	{unitMinute, 1, 60e3},
	{unitMinute, 5, 5 * 60e3},
	{unitMinute, 15, 15 * 60e3},
	{unitMinute, 30, 30 * 60e3},
	{unitHour, 1, 3600e3},
	{unitHour, 3, 3 * 3600e3},
	{unitHour, 6, 6 * 3600e3},
	{unitHour, 12, 12 * 3600e3},
	{unitDay, 1, 86400e3},
	{unitDay, 2, 2 * 86400e3},
	{unitWeek, 1, 7 * 86400e3},
	{unitMonth, 1, 30 * 86400e3},
	{unitMonth, 3, 90 * 86400e3},
	{unitYear, 1, 365 * 86400e3},
}

func chooseTimeInterval(start, stop time.Time, count int) timeInterval {
	if count <= 0 {
		count = 10
	}
	span := math.Abs(float64(stop.UnixMilli() - start.UnixMilli()))
	target := span / float64(count)

	// Find first interval with duration >= target.
	idx := len(d3TimeIntervals)
	for i, iv := range d3TimeIntervals {
		if iv.duration >= target {
			idx = i
			break
		}
	}

	if idx == len(d3TimeIntervals) {
		yearStep := int(max(1, math.Round(TickStep(float64(start.Year()), float64(stop.Year()), count))))
		return timeInterval{unit: unitYear, step: yearStep, duration: float64(yearStep) * 365 * 86400e3}
	}
	if idx == 0 {
		return d3TimeIntervals[0]
	}
	// Geometric mean comparison (exact D3 tickInterval selection).
	prev := d3TimeIntervals[idx-1]
	curr := d3TimeIntervals[idx]
	if target/prev.duration < curr.duration/target {
		return prev
	}
	return curr
}

func floorTime(t time.Time, iv timeInterval, loc *time.Location) time.Time {
	t = t.In(loc)
	switch iv.unit {
	case unitSecond:
		sec := (t.Second() / iv.step) * iv.step
		return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), sec, 0, loc)
	case unitMinute:
		m := (t.Minute() / iv.step) * iv.step
		return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), m, 0, 0, loc)
	case unitHour:
		h := (t.Hour() / iv.step) * iv.step
		return time.Date(t.Year(), t.Month(), t.Day(), h, 0, 0, 0, loc)
	case unitDay:
		d := ((t.Day()-1)/iv.step)*iv.step + 1
		return time.Date(t.Year(), t.Month(), d, 0, 0, 0, 0, loc)
	case unitWeek:
		dayStart := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
		return dayStart.AddDate(0, 0, -int(dayStart.Weekday()))
	case unitMonth:
		m := ((int(t.Month())-1)/iv.step)*iv.step + 1
		return time.Date(t.Year(), time.Month(m), 1, 0, 0, 0, 0, loc)
	case unitYear:
		y := (t.Year() / iv.step) * iv.step
		return time.Date(y, time.January, 1, 0, 0, 0, 0, loc)
	default:
		return t
	}
}

func stepTime(t time.Time, iv timeInterval, loc *time.Location) time.Time {
	t = t.In(loc)
	switch iv.unit {
	case unitSecond:
		return t.Add(time.Duration(iv.step) * time.Second)
	case unitMinute:
		return t.Add(time.Duration(iv.step) * time.Minute)
	case unitHour:
		return t.Add(time.Duration(iv.step) * time.Hour)
	case unitDay:
		return time.Date(t.Year(), t.Month(), t.Day()+iv.step, 0, 0, 0, 0, loc)
	case unitWeek:
		return time.Date(t.Year(), t.Month(), t.Day()+7*iv.step, 0, 0, 0, 0, loc)
	case unitMonth:
		return time.Date(t.Year(), t.Month()+time.Month(iv.step), 1, 0, 0, 0, 0, loc)
	case unitYear:
		return time.Date(t.Year()+iv.step, time.January, 1, 0, 0, 0, 0, loc)
	default:
		return t
	}
}

func ceilTime(t time.Time, iv timeInterval, loc *time.Location) time.Time {
	f := floorTime(t, iv, loc)
	if f.Equal(t) {
		return f
	}
	return stepTime(f, iv, loc)
}

// Nice expands the time domain to calendar-aligned nice tick boundaries.
func (s *Time) Nice(count int) {
	if s.domain[0].Equal(s.domain[1]) {
		return
	}
	reverse := s.domain[1].Before(s.domain[0])
	start, stop := s.domain[0], s.domain[1]
	if reverse {
		start, stop = stop, start
	}
	iv := chooseTimeInterval(start, stop, count)
	start = floorTime(start, iv, s.loc)
	stop = ceilTime(stop, iv, s.loc)
	if reverse {
		s.domain = [2]time.Time{stop, start}
	} else {
		s.domain = [2]time.Time{start, stop}
	}
}

// Ticks generates calendar-aligned D3 time ticks for the domain.
func (s *Time) Ticks(count int) []time.Time {
	if count <= 0 {
		count = 10
	}
	if s.domain[0].Equal(s.domain[1]) {
		return []time.Time{s.domain[0]}
	}
	reverse := s.domain[1].Before(s.domain[0])
	start, stop := s.domain[0], s.domain[1]
	if reverse {
		start, stop = stop, start
	}

	iv := chooseTimeInterval(start, stop, count)
	return s.ticksForInterval(start, stop, iv, reverse)
}

// TicksInterval generates calendar-aligned time ticks at a fixed interval
// ("second", "minute", "hour", "day", "week", "month", "year") and step.
// Step defaults to 1 if <= 0. Unknown interval names return nil.
func (s *Time) TicksInterval(interval string, step int) []time.Time {
	unit, ok := parseTimeUnit(interval)
	if !ok {
		return nil
	}
	if step <= 0 {
		step = 1
	}
	if s.domain[0].Equal(s.domain[1]) {
		return []time.Time{s.domain[0]}
	}
	reverse := s.domain[1].Before(s.domain[0])
	start, stop := s.domain[0], s.domain[1]
	if reverse {
		start, stop = stop, start
	}

	iv := timeInterval{unit: unit, step: step}
	return s.ticksForInterval(start, stop, iv, reverse)
}

func parseTimeUnit(name string) (timeUnitKind, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "second":
		return unitSecond, true
	case "minute":
		return unitMinute, true
	case "hour":
		return unitHour, true
	case "day":
		return unitDay, true
	case "week":
		return unitWeek, true
	case "month":
		return unitMonth, true
	case "year":
		return unitYear, true
	default:
		return 0, false
	}
}

func (s *Time) ticksForInterval(start, stop time.Time, iv timeInterval, reverse bool) []time.Time {
	cur := ceilTime(start, iv, s.loc)
	var ticks []time.Time
	const maxTicks = 1000
	for !cur.After(stop) && len(ticks) < maxTicks {
		ticks = append(ticks, cur)
		next := stepTime(cur, iv, s.loc)
		if !next.After(cur) {
			break
		}
		cur = next
	}
	if reverse {
		slices.Reverse(ticks)
	}
	return ticks
}

// TickFormat returns a tick formatter for this time scale.
func (s *Time) TickFormat(spec string, loc format.TimeFormatLocale) func(time.Time) string {
	return func(t time.Time) string {
		if s.kind == TypeUTC {
			if spec == "" {
				return format.MultiUTCTimeFormat(t, loc)
			}
			return format.FormatUTC(spec, t, loc)
		}
		if spec == "" {
			return format.MultiTimeFormat(t.In(s.loc), loc)
		}
		return format.FormatTime(spec, t.In(s.loc), loc)
	}
}
