package format

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// FormatTime formats t in its current location according to a d3-time-format specifier.
func FormatTime(spec string, t time.Time, loc TimeFormatLocale) string {
	loc = loc.normalized()
	return formatTimeRecursive(spec, t, loc, 0)
}

// FormatUTC formats t converted to UTC according to a d3-time-format specifier.
func FormatUTC(spec string, t time.Time, loc TimeFormatLocale) string {
	return FormatTime(spec, t.UTC(), loc)
}

// MultiTimeFormat implements D3's default multi-scale time tick formatter in t's location.
func MultiTimeFormat(t time.Time, loc TimeFormatLocale) string {
	loc = loc.normalized()
	switch {
	case t.Nanosecond() != 0:
		return FormatTime(".%L", t, loc)
	case t.Second() != 0:
		return FormatTime(":%S", t, loc)
	case t.Minute() != 0:
		return FormatTime("%I:%M", t, loc)
	case t.Hour() != 0:
		return FormatTime("%I %p", t, loc)
	case t.Day() != 1:
		if t.Weekday() == time.Sunday {
			return FormatTime("%b %d", t, loc)
		}
		return FormatTime("%a %d", t, loc)
	case t.Month() != time.January:
		return FormatTime("%B", t, loc)
	default:
		return FormatTime("%Y", t, loc)
	}
}

// MultiUTCTimeFormat implements D3's default multi-scale time tick formatter in UTC.
func MultiUTCTimeFormat(t time.Time, loc TimeFormatLocale) string {
	return MultiTimeFormat(t.UTC(), loc)
}

func formatTimeRecursive(spec string, t time.Time, loc TimeFormatLocale, depth int) string {
	if depth > 4 {
		return spec
	}
	var b strings.Builder
	b.Grow(len(spec) + 16)

	for i := 0; i < len(spec); i++ {
		if spec[i] != '%' || i+1 >= len(spec) {
			b.WriteByte(spec[i])
			continue
		}
		i++
		pad := byte(0)
		if spec[i] == '-' || spec[i] == '_' || spec[i] == '0' {
			pad = spec[i]
			i++
			if i >= len(spec) {
				b.WriteByte('%')
				b.WriteByte(pad)
				break
			}
		}

		switch spec[i] {
		case '%':
			b.WriteByte('%')
		case 'a':
			b.WriteString(loc.ShortDays[int(t.Weekday())])
		case 'A':
			b.WriteString(loc.Days[int(t.Weekday())])
		case 'b':
			b.WriteString(loc.ShortMonths[int(t.Month())-1])
		case 'B':
			b.WriteString(loc.Months[int(t.Month())-1])
		case 'c':
			b.WriteString(formatTimeRecursive(loc.DateTime, t, loc, depth+1))
		case 'd':
			writePaddedInt(&b, t.Day(), 2, defaultPad(pad, '0'))
		case 'e':
			writePaddedInt(&b, t.Day(), 2, defaultPad(pad, '_'))
		case 'f':
			writePaddedInt(&b, t.Nanosecond()/1000, 6, defaultPad(pad, '0'))
		case 'g':
			isoYear, _ := t.ISOWeek()
			writePaddedInt(&b, modPositive(isoYear, 100), 2, defaultPad(pad, '0'))
		case 'G':
			isoYear, _ := t.ISOWeek()
			writePaddedInt(&b, isoYear, 4, defaultPad(pad, '0'))
		case 'H':
			writePaddedInt(&b, t.Hour(), 2, defaultPad(pad, '0'))
		case 'I':
			h := t.Hour() % 12
			if h == 0 {
				h = 12
			}
			writePaddedInt(&b, h, 2, defaultPad(pad, '0'))
		case 'j':
			writePaddedInt(&b, t.YearDay(), 3, defaultPad(pad, '0'))
		case 'L':
			writePaddedInt(&b, t.Nanosecond()/1_000_000, 3, defaultPad(pad, '0'))
		case 'm':
			writePaddedInt(&b, int(t.Month()), 2, defaultPad(pad, '0'))
		case 'M':
			writePaddedInt(&b, t.Minute(), 2, defaultPad(pad, '0'))
		case 'p':
			if t.Hour() < 12 {
				b.WriteString(loc.Periods[0])
			} else {
				b.WriteString(loc.Periods[1])
			}
		case 'q':
			b.WriteString(strconv.Itoa((int(t.Month())-1)/3 + 1))
		case 'Q':
			b.WriteString(strconv.FormatInt(t.UnixMilli(), 10))
		case 's':
			b.WriteString(strconv.FormatInt(t.Unix(), 10))
		case 'S':
			writePaddedInt(&b, t.Second(), 2, defaultPad(pad, '0'))
		case 'u':
			w := int(t.Weekday())
			if w == 0 {
				w = 7
			}
			b.WriteString(strconv.Itoa(w))
		case 'U':
			writePaddedInt(&b, sundayWeek(t), 2, defaultPad(pad, '0'))
		case 'V':
			_, isoWeek := t.ISOWeek()
			writePaddedInt(&b, isoWeek, 2, defaultPad(pad, '0'))
		case 'w':
			b.WriteString(strconv.Itoa(int(t.Weekday())))
		case 'W':
			writePaddedInt(&b, mondayWeek(t), 2, defaultPad(pad, '0'))
		case 'x':
			b.WriteString(formatTimeRecursive(loc.Date, t, loc, depth+1))
		case 'X':
			b.WriteString(formatTimeRecursive(loc.Time, t, loc, depth+1))
		case 'y':
			writePaddedInt(&b, modPositive(t.Year(), 100), 2, defaultPad(pad, '0'))
		case 'Y':
			writePaddedInt(&b, t.Year(), 4, defaultPad(pad, '0'))
		case 'Z':
			_, offset := t.Zone()
			sign := '+'
			if offset < 0 {
				sign = '-'
				offset = -offset
			}
			b.WriteByte(byte(sign))
			writePaddedInt(&b, offset/3600, 2, '0')
			writePaddedInt(&b, (offset%3600)/60, 2, '0')
		default:
			b.WriteByte('%')
			if pad != 0 {
				b.WriteByte(pad)
			}
			b.WriteByte(spec[i])
		}
	}

	return b.String()
}

func defaultPad(override, fallback byte) byte {
	if override != 0 {
		return override
	}
	return fallback
}

func writePaddedInt(b *strings.Builder, v, width int, pad byte) {
	if v < 0 {
		b.WriteByte('-')
		v = -v
	}
	s := strconv.Itoa(v)
	if pad == '-' || len(s) >= width {
		b.WriteString(s)
		return
	}
	fill := byte('0')
	if pad == '_' {
		fill = ' '
	}
	for range width - len(s) {
		b.WriteByte(fill)
	}
	b.WriteString(s)
}

func modPositive(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

// sundayWeek returns Sunday-based week number [00, 53] (d3 %U / strftime %U).
func sundayWeek(t time.Time) int {
	return (t.YearDay() + 6 - int(t.Weekday())) / 7
}

// mondayWeek returns Monday-based week number [00, 53] (d3 %W / strftime %W).
func mondayWeek(t time.Time) int {
	wd := (int(t.Weekday()) + 6) % 7 // Monday = 0, Sunday = 6
	return (t.YearDay() + 6 - wd) / 7
}

type parsedTimeState struct {
	year      int
	month     int
	day       int
	dayOfYear int
	hasDOY    bool
	hour      int
	hour12    int
	hasHour12 bool
	isPM      bool
	hasPeriod bool
	minute    int
	second    int
	nanosec   int
	hasEpoch  bool
	epochTime time.Time
	hasTZ     bool
	tzOffset  int
}

// ParseTime parses input according to a d3-time-format specifier in tz (defaulting to time.Local).
func ParseTime(spec, input string, tz *time.Location, loc TimeFormatLocale) (time.Time, error) {
	if tz == nil {
		tz = time.Local
	}
	loc = loc.normalized()

	st := parsedTimeState{
		year:  1900,
		month: 1,
		day:   1,
	}

	pos, err := parseTimeRecursive(spec, input, 0, &st, loc, 0)
	if err != nil {
		return time.Time{}, err
	}
	if pos != len(input) {
		return time.Time{}, fmt.Errorf("unexpected trailing input %q for time format %q", input[pos:], spec)
	}

	if st.hasEpoch {
		return st.epochTime.In(tz), nil
	}

	hour := st.hour
	if st.hasHour12 {
		h := st.hour12 % 12
		if st.hasPeriod && st.isPM {
			h += 12
		}
		hour = h
	}

	location := tz
	if st.hasTZ {
		location = time.FixedZone("", st.tzOffset)
	}

	if st.hasDOY {
		base := time.Date(st.year, time.January, 1, hour, st.minute, st.second, st.nanosec, location)
		return base.AddDate(0, 0, st.dayOfYear-1), nil
	}

	return time.Date(st.year, time.Month(st.month), st.day, hour, st.minute, st.second, st.nanosec, location), nil
}

// ParseUTC parses input according to a d3-time-format specifier in UTC.
func ParseUTC(spec, input string, loc TimeFormatLocale) (time.Time, error) {
	return ParseTime(spec, input, time.UTC, loc)
}

func parseTimeRecursive(spec, input string, pos int, st *parsedTimeState, loc TimeFormatLocale, depth int) (int, error) {
	if depth > 4 {
		return pos, fmt.Errorf("time format recursion limit exceeded for %q", spec)
	}

	for i := 0; i < len(spec); i++ {
		if spec[i] != '%' || i+1 >= len(spec) {
			if pos >= len(input) || input[pos] != spec[i] {
				return pos, fmt.Errorf("time input %q does not match literal %q in %q", input, string(spec[i]), spec)
			}
			pos++
			continue
		}
		i++
		if spec[i] == '-' || spec[i] == '_' || spec[i] == '0' {
			i++
			if i >= len(spec) {
				return pos, fmt.Errorf("dangling modifier in time format %q", spec)
			}
		}

		var err error
		switch spec[i] {
		case '%':
			if pos >= len(input) || input[pos] != '%' {
				return pos, fmt.Errorf("expected '%%' at position %d in %q", pos, input)
			}
			pos++
		case 'Y':
			st.year, pos, err = parseDigits(input, pos, 1, 4)
		case 'y':
			var y int
			y, pos, err = parseDigits(input, pos, 1, 2)
			if err == nil {
				if y >= 69 {
					st.year = 1900 + y
				} else {
					st.year = 2000 + y
				}
			}
		case 'm':
			st.month, pos, err = parseDigitsRange(input, pos, 1, 2, 1, 12)
		case 'd':
			st.day, pos, err = parseDigitsRange(input, pos, 1, 2, 1, 31)
		case 'e':
			for pos < len(input) && input[pos] == ' ' {
				pos++
			}
			st.day, pos, err = parseDigitsRange(input, pos, 1, 2, 1, 31)
		case 'j':
			st.dayOfYear, pos, err = parseDigitsRange(input, pos, 1, 3, 1, 366)
			st.hasDOY = true
		case 'H':
			st.hour, pos, err = parseDigitsRange(input, pos, 1, 2, 0, 23)
		case 'I':
			st.hour12, pos, err = parseDigitsRange(input, pos, 1, 2, 1, 12)
			st.hasHour12 = true
		case 'M':
			st.minute, pos, err = parseDigitsRange(input, pos, 1, 2, 0, 59)
		case 'S':
			st.second, pos, err = parseDigitsRange(input, pos, 1, 2, 0, 60)
		case 'L':
			var ms int
			ms, pos, err = parseDigits(input, pos, 1, 3)
			st.nanosec = ms * 1_000_000
		case 'f':
			var us int
			us, pos, err = parseDigits(input, pos, 1, 6)
			st.nanosec = us * 1000
		case 'b':
			var m int
			m, pos, err = parseNameList(input, pos, loc.ShortMonths[:])
			if err == nil {
				st.month = m + 1
			}
		case 'B':
			var m int
			m, pos, err = parseNameList(input, pos, loc.Months[:])
			if err == nil {
				st.month = m + 1
			}
		case 'a':
			_, pos, err = parseNameList(input, pos, loc.ShortDays[:])
		case 'A':
			_, pos, err = parseNameList(input, pos, loc.Days[:])
		case 'p':
			var idx int
			idx, pos, err = parseNameList(input, pos, loc.Periods[:])
			if err == nil {
				st.hasPeriod = true
				st.isPM = idx == 1
			}
		case 'q':
			var q int
			q, pos, err = parseDigitsRange(input, pos, 1, 1, 1, 4)
			if err == nil {
				st.month = (q-1)*3 + 1
			}
		case 'Q':
			var ms int64
			ms, pos, err = parseSignedInt64(input, pos)
			if err == nil {
				st.hasEpoch = true
				st.epochTime = time.UnixMilli(ms)
			}
		case 's':
			var sec int64
			sec, pos, err = parseSignedInt64(input, pos)
			if err == nil {
				st.hasEpoch = true
				st.epochTime = time.Unix(sec, 0)
			}
		case 'U', 'W', 'V':
			_, pos, err = parseDigitsRange(input, pos, 1, 2, 0, 53)
		case 'w':
			_, pos, err = parseDigitsRange(input, pos, 1, 1, 0, 6)
		case 'u':
			_, pos, err = parseDigitsRange(input, pos, 1, 1, 1, 7)
		case 'c':
			pos, err = parseTimeRecursive(loc.DateTime, input, pos, st, loc, depth+1)
		case 'x':
			pos, err = parseTimeRecursive(loc.Date, input, pos, st, loc, depth+1)
		case 'X':
			pos, err = parseTimeRecursive(loc.Time, input, pos, st, loc, depth+1)
		case 'Z':
			st.tzOffset, pos, err = parseTZOffset(input, pos)
			if err == nil {
				st.hasTZ = true
			}
		default:
			return pos, fmt.Errorf("unsupported time directive %%%c in %q", spec[i], spec)
		}

		if err != nil {
			return pos, err
		}
	}

	return pos, nil
}

func parseDigits(input string, pos, minLen, maxLen int) (int, int, error) {
	start := pos
	for pos < len(input) && pos-start < maxLen && input[pos] >= '0' && input[pos] <= '9' {
		pos++
	}
	if pos-start < minLen {
		return 0, start, fmt.Errorf("expected at least %d digits at position %d in %q", minLen, start, input)
	}
	v, err := strconv.Atoi(input[start:pos])
	return v, pos, err
}

func parseDigitsRange(input string, pos, minLen, maxLen, lo, hi int) (int, int, error) {
	v, next, err := parseDigits(input, pos, minLen, maxLen)
	if err != nil {
		return 0, pos, err
	}
	if v < lo || v > hi {
		return 0, pos, fmt.Errorf("value %d out of range [%d, %d] in %q", v, lo, hi, input)
	}
	return v, next, nil
}

func parseSignedInt64(input string, pos int) (int64, int, error) {
	start := pos
	if pos < len(input) && (input[pos] == '+' || input[pos] == '-') {
		pos++
	}
	digitStart := pos
	for pos < len(input) && input[pos] >= '0' && input[pos] <= '9' {
		pos++
	}
	if pos == digitStart {
		return 0, start, fmt.Errorf("expected integer at position %d in %q", start, input)
	}
	v, err := strconv.ParseInt(input[start:pos], 10, 64)
	return v, pos, err
}

func parseNameList(input string, pos int, names []string) (int, int, error) {
	rem := input[pos:]
	bestIdx := -1
	bestLen := 0
	for idx, name := range names {
		if name == "" || len(rem) < len(name) {
			continue
		}
		if strings.EqualFold(rem[:len(name)], name) && len(name) > bestLen {
			bestIdx = idx
			bestLen = len(name)
		}
	}
	if bestIdx < 0 {
		return 0, pos, fmt.Errorf("expected one of %v at position %d in %q", names, pos, input)
	}
	return bestIdx, pos + bestLen, nil
}

func parseTZOffset(input string, pos int) (int, int, error) {
	if pos >= len(input) {
		return 0, pos, fmt.Errorf("expected timezone at position %d in %q", pos, input)
	}
	if input[pos] == 'Z' || input[pos] == 'z' {
		return 0, pos + 1, nil
	}
	if input[pos] != '+' && input[pos] != '-' {
		return 0, pos, fmt.Errorf("expected timezone sign at position %d in %q", pos, input)
	}
	sign := 1
	if input[pos] == '-' {
		sign = -1
	}
	pos++
	hh, pos, err := parseDigitsRange(input, pos, 2, 2, 0, 23)
	if err != nil {
		return 0, pos, err
	}
	if pos < len(input) && input[pos] == ':' {
		pos++
	}
	mm := 0
	if pos+2 <= len(input) && input[pos] >= '0' && input[pos] <= '9' {
		mm, pos, err = parseDigitsRange(input, pos, 2, 2, 0, 59)
		if err != nil {
			return 0, pos, err
		}
	}
	return sign * (hh*3600 + mm*60), pos, nil
}
