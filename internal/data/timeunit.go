package data

import (
	"fmt"
	"strings"
	"time"
)

// referenceYear matches Vega's REFERENCE_YEAR (2012): a leap year beginning on
// a Sunday (2012-01-01) so periodic monthdate (incl. Feb 29) and day-of-week
// values sort chronologically.
const referenceYear = 2012

// TimeUnitSpec represents a parsed Vega-Lite timeUnit specifier.
type TimeUnitSpec struct {
	Raw      string
	UTC      bool
	BaseUnit string // normalized unit name without "utc" prefix, e.g. "yearmonth"
}

// ParseTimeUnit parses a Vega-Lite timeUnit string such as "yearmonth",
// "utcyearmonthdate", "quarter", "day", "hours", etc.
func ParseTimeUnit(unit string) (TimeUnitSpec, error) {
	raw := strings.TrimSpace(unit)
	norm := strings.ToLower(raw)
	if norm == "" {
		return TimeUnitSpec{}, fmt.Errorf("empty timeUnit")
	}
	isUTC := false
	if strings.HasPrefix(norm, "utc") {
		isUTC = true
		norm = strings.TrimPrefix(norm, "utc")
	}
	// Strip optional "local" prefix.
	norm = strings.TrimPrefix(norm, "local")

	switch norm {
	case "year",
		"yearquarter",
		"yearquartermonth",
		"yearmonth",
		"yearmonthdate",
		"yearmonthdatehours",
		"yearmonthdatehoursminutes",
		"yearmonthdatehoursminutesseconds",
		"quarter",
		"quartermonth",
		"month",
		"monthdate",
		"monthdatehours",
		"monthdatehoursminutes",
		"monthdatehoursminutesseconds",
		"date",
		"day",
		"dayhours",
		"dayhoursminutes",
		"dayhoursminutesseconds",
		"hours",
		"hoursminutes",
		"hoursminutesseconds",
		"minutes",
		"minutesseconds",
		"seconds",
		"secondsms",
		"secondsmilliseconds",
		"milliseconds",
		"dayofyear",
		"yeardayofyear",
		"week",
		"yearweek",
		"yearweekday":
		return TimeUnitSpec{Raw: raw, UTC: isUTC, BaseUnit: norm}, nil
	default:
		return TimeUnitSpec{}, fmt.Errorf("unsupported timeUnit %q", unit)
	}
}

// TruncateTime truncates t according to the Vega-Lite timeUnit, preserving a
// chronological time.Time value (in time.Local for local units and time.UTC for
// utc* units). Periodic units without "year" use reference year 2012 so ordinal
// scales sort them in calendar/clock order.
func TruncateTime(t time.Time, unit string) (time.Time, error) {
	spec, err := ParseTimeUnit(unit)
	if err != nil {
		return time.Time{}, err
	}
	return spec.Truncate(t), nil
}

// Truncate truncates t according to this TimeUnitSpec.
func (s TimeUnitSpec) Truncate(t time.Time) time.Time {
	loc := time.Local
	if s.UTC {
		loc = time.UTC
		t = t.UTC()
	} else {
		t = t.In(time.Local)
	}

	y := t.Year()
	m := t.Month()
	d := t.Day()
	h := t.Hour()
	min := t.Minute()
	sec := t.Second()
	ns := t.Nanosecond()
	quarterMonth := time.Month(((int(m)-1)/3)*3 + 1)

	switch s.BaseUnit {
	case "year":
		return time.Date(y, time.January, 1, 0, 0, 0, 0, loc)
	case "yearquarter":
		return time.Date(y, quarterMonth, 1, 0, 0, 0, 0, loc)
	case "yearquartermonth", "yearmonth":
		return time.Date(y, m, 1, 0, 0, 0, 0, loc)
	case "yearmonthdate":
		return time.Date(y, m, d, 0, 0, 0, 0, loc)
	case "yearmonthdatehours":
		return time.Date(y, m, d, h, 0, 0, 0, loc)
	case "yearmonthdatehoursminutes":
		return time.Date(y, m, d, h, min, 0, 0, loc)
	case "yearmonthdatehoursminutesseconds":
		return time.Date(y, m, d, h, min, sec, 0, loc)
	case "quarter":
		return time.Date(referenceYear, quarterMonth, 1, 0, 0, 0, 0, loc)
	case "quartermonth", "month":
		return time.Date(referenceYear, m, 1, 0, 0, 0, 0, loc)
	case "monthdate":
		return time.Date(referenceYear, m, d, 0, 0, 0, 0, loc)
	case "monthdatehours":
		return time.Date(referenceYear, m, d, h, 0, 0, 0, loc)
	case "monthdatehoursminutes":
		return time.Date(referenceYear, m, d, h, min, 0, 0, loc)
	case "monthdatehoursminutesseconds":
		return time.Date(referenceYear, m, d, h, min, sec, 0, loc)
	case "date":
		return time.Date(referenceYear, time.January, d, 0, 0, 0, 0, loc)
	case "day":
		// 2012-01-01 is Sunday (Weekday 0).
		return time.Date(referenceYear, time.January, 1+int(t.Weekday()), 0, 0, 0, 0, loc)
	case "dayhours":
		return time.Date(referenceYear, time.January, 1+int(t.Weekday()), h, 0, 0, 0, loc)
	case "dayhoursminutes":
		return time.Date(referenceYear, time.January, 1+int(t.Weekday()), h, min, 0, 0, loc)
	case "dayhoursminutesseconds":
		return time.Date(referenceYear, time.January, 1+int(t.Weekday()), h, min, sec, 0, loc)
	case "hours":
		return time.Date(referenceYear, time.January, 1, h, 0, 0, 0, loc)
	case "hoursminutes":
		return time.Date(referenceYear, time.January, 1, h, min, 0, 0, loc)
	case "hoursminutesseconds":
		return time.Date(referenceYear, time.January, 1, h, min, sec, 0, loc)
	case "minutes":
		return time.Date(referenceYear, time.January, 1, 0, min, 0, 0, loc)
	case "minutesseconds":
		return time.Date(referenceYear, time.January, 1, 0, min, sec, 0, loc)
	case "seconds":
		return time.Date(referenceYear, time.January, 1, 0, 0, sec, 0, loc)
	case "secondsms", "secondsmilliseconds":
		ms := (ns / int(time.Millisecond)) * int(time.Millisecond)
		return time.Date(referenceYear, time.January, 1, 0, 0, sec, ms, loc)
	case "milliseconds":
		ms := (ns / int(time.Millisecond)) * int(time.Millisecond)
		return time.Date(referenceYear, time.January, 1, 0, 0, 0, ms, loc)
	case "dayofyear":
		return time.Date(referenceYear, time.January, t.YearDay(), 0, 0, 0, 0, loc)
	case "yeardayofyear":
		return time.Date(y, time.January, t.YearDay(), 0, 0, 0, 0, loc)
	case "week":
		// Week number starting Sunday within referenceYear.
		dayStart := t.YearDay() - int(t.Weekday())
		if dayStart < 1 {
			dayStart = 1
		}
		return time.Date(referenceYear, time.January, dayStart, 0, 0, 0, 0, loc)
	case "yearweek":
		// Floor to Sunday of the same week.
		return time.Date(y, m, d-int(t.Weekday()), 0, 0, 0, 0, loc)
	case "yearweekday":
		return time.Date(y, m, d, 0, 0, 0, 0, loc)
	default:
		return t
	}
}

// Next returns the end boundary of the timeUnit bucket starting at truncated t.
func (s TimeUnitSpec) Next(t time.Time) time.Time {
	switch s.BaseUnit {
	case "year":
		return t.AddDate(1, 0, 0)
	case "yearquarter", "quarter":
		return t.AddDate(0, 3, 0)
	case "yearquartermonth", "yearmonth", "quartermonth", "month":
		return t.AddDate(0, 1, 0)
	case "yearmonthdate", "monthdate", "date", "day", "dayofyear", "yeardayofyear", "yearweekday":
		return t.AddDate(0, 0, 1)
	case "week", "yearweek":
		return t.AddDate(0, 0, 7)
	case "yearmonthdatehours", "monthdatehours", "dayhours", "hours":
		return t.Add(time.Hour)
	case "yearmonthdatehoursminutes", "monthdatehoursminutes", "dayhoursminutes", "hoursminutes", "minutes":
		return t.Add(time.Minute)
	case "yearmonthdatehoursminutesseconds", "monthdatehoursminutesseconds", "dayhoursminutesseconds", "hoursminutesseconds", "minutesseconds", "seconds":
		return t.Add(time.Second)
	case "secondsms", "secondsmilliseconds", "milliseconds":
		return t.Add(time.Millisecond)
	default:
		return t
	}
}

// DefaultFormat returns Vega-Lite's default d3-time-format specifier for the timeUnit.
func (s TimeUnitSpec) DefaultFormat() string {
	switch s.BaseUnit {
	case "year":
		return "%Y"
	case "yearquarter":
		return "Q%q %Y"
	case "yearquartermonth", "yearmonth":
		return "%b %Y"
	case "yearmonthdate":
		return "%b %d, %Y"
	case "yearmonthdatehours":
		return "%b %d, %Y %H:00"
	case "yearmonthdatehoursminutes":
		return "%b %d, %Y %H:%M"
	case "yearmonthdatehoursminutesseconds":
		return "%b %d, %Y %H:%M:%S"
	case "quarter":
		return "Q%q"
	case "quartermonth", "month":
		return "%b"
	case "monthdate":
		return "%b %d"
	case "date":
		return "%d"
	case "day":
		return "%a"
	case "hours":
		return "%H:00"
	case "hoursminutes":
		return "%H:%M"
	case "hoursminutesseconds":
		return "%H:%M:%S"
	case "minutes":
		return "%M"
	case "minutesseconds":
		return "%M:%S"
	case "seconds":
		return "%S"
	case "dayofyear":
		return "%j"
	case "week", "yearweek":
		return "%b %d, %Y"
	default:
		return "%b %d, %Y"
	}
}
