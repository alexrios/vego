package data

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/alexrios/vego/internal/format"
)

// FormatSpec configures data ingestion and field parsing, matching Vega-Lite's
// data.format specification.
type FormatSpec struct {
	Type             string                  // "json", "csv", "tsv", "dsv", "topojson"
	Delimiter        string                  // delimiter for "dsv" (single rune)
	Property         string                  // dot-separated property path inside a JSON object
	Feature          string                  // TopoJSON object name for topojson.feature
	Mesh             string                  // TopoJSON object name for topojson.mesh
	Parse            map[string]string       // field -> "number"|"boolean"|"string"|"date"|"utc"|"date:'...'"|"utc:'...'"
	DisableAutoParse bool                    // true when spec sets format.parse: null
	TimeLocale       format.TimeFormatLocale // optional locale for month/day names in date/utc formats
}

type fieldParser func(v any) (any, error)

// ApplyParse applies explicit format.parse directives and optional temporal
// field auto-parsing to every row in table in place.
func ApplyParse(table Table, parse map[string]string, temporalFields []string, timeLoc format.TimeFormatLocale) error {
	if len(table) == 0 || (len(parse) == 0 && len(temporalFields) == 0) {
		return nil
	}

	// Deterministic field processing order.
	parseKeys := make([]string, 0, len(parse))
	for k := range parse {
		parseKeys = append(parseKeys, k)
	}
	slices.Sort(parseKeys)

	parsers := make(map[string]fieldParser, len(parseKeys))
	for _, k := range parseKeys {
		fn, err := compileFieldParser(parse[k], timeLoc)
		if err != nil {
			return fmt.Errorf("data parse %q (%q): %w", k, parse[k], err)
		}
		parsers[k] = fn
	}

	for _, r := range table {
		for _, k := range parseKeys {
			v, ok := r[k]
			if !ok || v == nil {
				continue
			}
			parsed, err := parsers[k](v)
			if err != nil {
				return fmt.Errorf("parse field %q value %v: %w", k, v, err)
			}
			r[k] = parsed
		}
		for _, tf := range temporalFields {
			if _, explicit := parsers[tf]; explicit {
				continue
			}
			v, ok := r[tf]
			if !ok || v == nil {
				continue
			}
			if _, alreadyTime := v.(time.Time); alreadyTime {
				continue
			}
			if s, ok := v.(string); ok {
				if t, parsed := ParseISOAuto(s); parsed {
					r[tf] = t
				}
			}
		}
	}
	return nil
}

// ParseFieldValue parses a single value according to a Vega-Lite format.parse directive.
func ParseFieldValue(v any, directive string, timeLoc format.TimeFormatLocale) (any, error) {
	fn, err := compileFieldParser(directive, timeLoc)
	if err != nil {
		return nil, err
	}
	return fn(v)
}

func compileFieldParser(directive string, timeLoc format.TimeFormatLocale) (fieldParser, error) {
	d := strings.TrimSpace(directive)
	lower := strings.ToLower(d)

	switch {
	case lower == "number":
		return func(v any) (any, error) {
			if v == nil {
				return nil, nil
			}
			if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
				return nil, nil
			}
			f, ok := ToFloat(v)
			if !ok {
				return nil, nil
			}
			return f, nil
		}, nil

	case lower == "boolean":
		return func(v any) (any, error) {
			if v == nil {
				return nil, nil
			}
			if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
				return nil, nil
			}
			b, ok := ToBool(v)
			if !ok {
				return nil, nil
			}
			return b, nil
		}, nil

	case lower == "string":
		return func(v any) (any, error) {
			if v == nil {
				return nil, nil
			}
			return ToString(v), nil
		}, nil

	case lower == "date":
		return func(v any) (any, error) {
			if v == nil {
				return nil, nil
			}
			if t, ok := v.(time.Time); ok {
				return t, nil
			}
			if t, ok := ToTime(v); ok {
				return t, nil
			}
			return nil, nil
		}, nil

	case lower == "utc":
		return func(v any) (any, error) {
			if v == nil {
				return nil, nil
			}
			if t, ok := v.(time.Time); ok {
				return t.UTC(), nil
			}
			if s, ok := v.(string); ok {
				if t, ok := ParseISOAutoUTC(s); ok {
					return t, nil
				}
				return nil, nil
			}
			if f, ok := ToFloat(v); ok {
				return time.UnixMilli(int64(f)).UTC(), nil
			}
			return nil, nil
		}, nil

	case strings.HasPrefix(lower, "date:"):
		spec, err := extractQuotedSpec(d[len("date:"):])
		if err != nil {
			return nil, err
		}
		return func(v any) (any, error) {
			if v == nil {
				return nil, nil
			}
			if t, ok := v.(time.Time); ok {
				return t, nil
			}
			s := strings.TrimSpace(ToString(v))
			if s == "" {
				return nil, nil
			}
			// Always parse civil dates in time.Local via internal/format so
			// e.g. date:'%Y-%m-%d' on "2026-03-01" NEVER shifts to Feb 28 in UTC-3.
			t, err := format.ParseTime(spec, s, time.Local, timeLoc)
			if err != nil {
				return nil, nil
			}
			return t, nil
		}, nil

	case strings.HasPrefix(lower, "utc:"):
		spec, err := extractQuotedSpec(d[len("utc:"):])
		if err != nil {
			return nil, err
		}
		return func(v any) (any, error) {
			if v == nil {
				return nil, nil
			}
			if t, ok := v.(time.Time); ok {
				return t.UTC(), nil
			}
			s := strings.TrimSpace(ToString(v))
			if s == "" {
				return nil, nil
			}
			t, err := format.ParseUTC(spec, s, timeLoc)
			if err != nil {
				return nil, nil
			}
			return t, nil
		}, nil

	default:
		return nil, fmt.Errorf("unsupported parse type %q", directive)
	}
}

func extractQuotedSpec(rest string) (string, error) {
	s := strings.TrimSpace(rest)
	if len(s) >= 2 && ((s[0] == '\'' && s[len(s)-1] == '\'') || (s[0] == '"' && s[len(s)-1] == '"')) {
		return s[1 : len(s)-1], nil
	}
	if s == "" {
		return "", fmt.Errorf("empty date format specifier")
	}
	return s, nil
}

// ParseISOAutoUTC parses ISO date/datetime strings interpreting date-only or
// naive strings in time.UTC rather than time.Local.
func ParseISOAutoUTC(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}

	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.999999999-0700",
		"2006-01-02T15:04:05-0700",
		"2006-01-02 15:04:05Z07:00",
		"2006-01-02 15:04:05.999999999Z07:00",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}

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
	} {
		if t, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			return t, true
		}
	}

	return time.Time{}, false
}
