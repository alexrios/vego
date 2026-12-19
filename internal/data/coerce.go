package data

import (
	"cmp"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// IsValid reports whether v is a valid Vega datum value (non-nil and non-NaN).
func IsValid(v any) bool {
	if v == nil {
		return false
	}
	switch x := v.(type) {
	case float64:
		return !math.IsNaN(x)
	case float32:
		return !math.IsNaN(float64(x))
	}
	return true
}

// IsFinite reports whether v can be represented as a finite float64.
func IsFinite(v any) bool {
	f, ok := ToFloat(v)
	return ok && !math.IsNaN(f) && !math.IsInf(f, 0)
}

// ToFloat converts v into a float64 if possible.
// Supports numeric types, time.Time (Unix milliseconds, matching JS Date valueOf),
// booleans (false=0, true=1), and numeric strings.
func ToFloat(v any) (float64, bool) {
	if v == nil {
		return 0, false
	}
	switch x := v.(type) {
	case float64:
		if math.IsNaN(x) {
			return 0, false
		}
		return x, true
	case float32:
		f := float64(x)
		if math.IsNaN(f) {
			return 0, false
		}
		return f, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case int32:
		return float64(x), true
	case int16:
		return float64(x), true
	case int8:
		return float64(x), true
	case uint:
		return float64(x), true
	case uint64:
		return float64(x), true
	case uint32:
		return float64(x), true
	case uint16:
		return float64(x), true
	case uint8:
		return float64(x), true
	case bool:
		if x {
			return 1, true
		}
		return 0, true
	case time.Time:
		if x.IsZero() {
			return 0, false
		}
		return float64(x.UnixMilli()), true
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return 0, false
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(f) {
			return 0, false
		}
		return f, true
	default:
		return 0, false
	}
}

// ToBool converts v into a bool.
func ToBool(v any) (bool, bool) {
	if v == nil {
		return false, false
	}
	switch x := v.(type) {
	case bool:
		return x, true
	case string:
		switch strings.ToLower(strings.TrimSpace(x)) {
		case "true", "1", "yes":
			return true, true
		case "false", "0", "no":
			return false, true
		default:
			return false, false
		}
	case float64:
		if math.IsNaN(x) {
			return false, false
		}
		return x != 0, true
	case int:
		return x != 0, true
	case int64:
		return x != 0, true
	default:
		return false, false
	}
}

// ToString converts v into a canonical string representation.
func ToString(v any) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case float64:
		if math.IsNaN(x) {
			return "NaN"
		}
		if math.IsInf(x, 1) {
			return "Infinity"
		}
		if math.IsInf(x, -1) {
			return "-Infinity"
		}
		return strconv.FormatFloat(x, 'g', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(x), 'g', -1, 32)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case uint64:
		return strconv.FormatUint(x, 10)
	case bool:
		return strconv.FormatBool(x)
	case time.Time:
		return x.Format(time.RFC3339Nano)
	default:
		return fmt.Sprint(x)
	}
}

// ToTime converts v into a time.Time.
// - time.Time is returned as-is.
// - Numeric values are interpreted as Unix milliseconds in time.Local.
// - Strings are parsed via ParseISOAuto (ISO 8601 date/datetime).
func ToTime(v any) (time.Time, bool) {
	if v == nil {
		return time.Time{}, false
	}
	switch x := v.(type) {
	case time.Time:
		if x.IsZero() {
			return time.Time{}, false
		}
		return x, true
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return time.Time{}, false
		}
		return time.UnixMilli(int64(x)), true
	case int64:
		return time.UnixMilli(x), true
	case int:
		return time.UnixMilli(int64(x)), true
	case string:
		return ParseISOAuto(x)
	default:
		return time.Time{}, false
	}
}

// ParseISOAuto parses common ISO-8601 / Vega date strings.
//
// Date-only strings ("2026-03-01", "2026-03", "2026") and datetimes without
// an explicit timezone designator are parsed as local civil dates (time.Local)
// so civil dates never shift backwards by one day in negative UTC offsets such
// as America/Sao_Paulo (UTC-3). Strings with explicit 'Z' or numeric offset
// ('+02:00', '-03:00') preserve that timezone.
func ParseISOAuto(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}

	// Explicit timezone / RFC3339 variants first.
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.999999999-0700",
		"2006-01-02T15:04:05-0700",
		"2006-01-02 15:04:05Z07:00",
		"2006-01-02 15:04:05.999999999Z07:00",
		time.RFC1123Z,
		time.RFC1123,
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}

	// Local civil date/datetime variants without explicit timezone.
	for _, layout := range []string{
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
		"2006/01/02",
		"2006-01",
		"Jan 2, 2006",
		"January 2, 2006",
		"Jan 2006",
	} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, true
		}
	}

	return time.Time{}, false
}

// CompareValues establishes a deterministic total ordering across arbitrary datum values.
// Order: nil/NaN < bool < time.Time < number < string < fallback string.
// Numbers and time.Time compare chronologically/numerically when both have the same kind.
func CompareValues(a, b any) int {
	aValid := IsValid(a)
	bValid := IsValid(b)
	if !aValid && !bValid {
		return 0
	}
	if !aValid {
		return -1
	}
	if !bValid {
		return 1
	}

	// Fast paths for matching concrete types.
	if ta, ok := a.(time.Time); ok {
		if tb, ok := b.(time.Time); ok {
			return ta.Compare(tb)
		}
	}
	if fa, ok := numericValue(a); ok {
		if fb, ok := numericValue(b); ok {
			return cmp.Compare(fa, fb)
		}
	}
	if sa, ok := a.(string); ok {
		if sb, ok := b.(string); ok {
			return cmp.Compare(sa, sb)
		}
	}
	if ba, ok := a.(bool); ok {
		if bb, ok := b.(bool); ok {
			if ba == bb {
				return 0
			}
			if !ba {
				return -1
			}
			return 1
		}
	}

	// Mixed time.Time vs number (UnixMilli).
	if ta, ok := a.(time.Time); ok {
		if fb, ok := numericValue(b); ok {
			return cmp.Compare(float64(ta.UnixMilli()), fb)
		}
	}
	if fa, ok := numericValue(a); ok {
		if tb, ok := b.(time.Time); ok {
			return cmp.Compare(fa, float64(tb.UnixMilli()))
		}
	}

	// Mixed types: order by kind rank, then string representation.
	ra, rb := valueRank(a), valueRank(b)
	if ra != rb {
		return cmp.Compare(ra, rb)
	}
	return cmp.Compare(ToString(a), ToString(b))
}

// ValuesEqual reports whether two datum values are semantically equal.
func ValuesEqual(a, b any) bool {
	if !IsValid(a) && !IsValid(b) {
		return true
	}
	if !IsValid(a) || !IsValid(b) {
		return false
	}
	if ta, ok := a.(time.Time); ok {
		if tb, ok := b.(time.Time); ok {
			return ta.Equal(tb)
		}
		return false
	}
	if fa, ok := numericValue(a); ok {
		if fb, ok := numericValue(b); ok {
			return fa == fb
		}
		return false
	}
	if sa, ok := a.(string); ok {
		if sb, ok := b.(string); ok {
			return sa == sb
		}
		return false
	}
	if ba, ok := a.(bool); ok {
		if bb, ok := b.(bool); ok {
			return ba == bb
		}
		return false
	}
	return ToString(a) == ToString(b)
}

// ValueKey returns a deterministic string key suitable for grouping/hashing datum values.
// Preserves type distinctions (e.g. number 1 vs string "1", nil vs "").
func ValueKey(v any) string {
	if !IsValid(v) {
		return "N:"
	}
	switch x := v.(type) {
	case bool:
		if x {
			return "B:1"
		}
		return "B:0"
	case time.Time:
		return "T:" + strconv.FormatInt(x.UnixNano(), 10)
	case string:
		return "S:" + x
	default:
		if f, ok := numericValue(v); ok {
			if f == 0 {
				f = 0 // normalize -0
			}
			return "F:" + strconv.FormatFloat(f, 'g', -1, 64)
		}
		return "O:" + ToString(v)
	}
}

func numericValue(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		if math.IsNaN(x) {
			return 0, false
		}
		return x, true
	case float32:
		f := float64(x)
		if math.IsNaN(f) {
			return 0, false
		}
		return f, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case int32:
		return float64(x), true
	case int16:
		return float64(x), true
	case int8:
		return float64(x), true
	case uint:
		return float64(x), true
	case uint64:
		return float64(x), true
	case uint32:
		return float64(x), true
	case uint16:
		return float64(x), true
	case uint8:
		return float64(x), true
	default:
		return 0, false
	}
}

func valueRank(v any) int {
	switch v.(type) {
	case bool:
		return 1
	case time.Time:
		return 2
	case float64, float32, int, int64, int32, int16, int8, uint, uint64, uint32, uint16, uint8:
		return 3
	case string:
		return 4
	default:
		return 5
	}
}
