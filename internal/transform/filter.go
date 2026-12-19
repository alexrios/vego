package transform

import (
	"fmt"
	"strings"
	"time"

	"github.com/alexrios/vego/internal/data"
	"github.com/alexrios/vego/internal/expr"
)

// Predicate represents a Vega-Lite filter predicate: either an expression string,
// a field predicate (equal, lt, lte, gt, gte, range, oneOf, valid, optional timeUnit),
// or a logical composition (and, or, not).
type Predicate struct {
	Expr string

	Field    string
	TimeUnit string

	HasEqual bool
	Equal    any

	HasLT bool
	LT    any

	HasLTE bool
	LTE    any

	HasGT bool
	GT    any

	HasGTE bool
	GTE    any

	HasRange bool
	Range    [2]any

	HasOneOf bool
	OneOf    []any

	Valid *bool

	And []Predicate
	Or  []Predicate
	Not *Predicate
}

// Filter retains rows that satisfy either Expr or Predicate.
type Filter struct {
	Expr      string
	Predicate *Predicate
	Env       expr.Env // optional FormatLocale, TimeLocale, Vars, Location
}

// Apply runs the Filter transform.
func (f Filter) Apply(table data.Table) (data.Table, error) {
	if f.Expr == "" && f.Predicate == nil {
		return table.Clone(), nil
	}

	var p Predicate
	if f.Predicate != nil {
		p = *f.Predicate
	} else {
		p = Predicate{Expr: f.Expr}
	}

	compiled, err := compilePredicate(p)
	if err != nil {
		return nil, fmt.Errorf("filter: %w", err)
	}

	out := make(data.Table, 0, len(table))
	for _, r := range table {
		ok, err := compiled.eval(r, f.Env)
		if err != nil {
			return nil, fmt.Errorf("filter: %w", err)
		}
		if ok {
			out = append(out, r.Clone())
		}
	}
	return out, nil
}

type compiledPredicate struct {
	pred    Predicate
	prog    *expr.Program
	tuSpec  *data.TimeUnitSpec
	andSubs []*compiledPredicate
	orSubs  []*compiledPredicate
	notSub  *compiledPredicate
}

func compilePredicate(p Predicate) (*compiledPredicate, error) {
	cp := &compiledPredicate{pred: p}

	if p.Expr != "" {
		prog, err := expr.Parse(p.Expr)
		if err != nil {
			return nil, fmt.Errorf("parse expr %q: %w", p.Expr, err)
		}
		cp.prog = prog
	}

	if p.TimeUnit != "" {
		spec, err := data.ParseTimeUnit(p.TimeUnit)
		if err != nil {
			return nil, err
		}
		cp.tuSpec = &spec
	}

	if len(p.And) > 0 {
		cp.andSubs = make([]*compiledPredicate, len(p.And))
		for i, sub := range p.And {
			c, err := compilePredicate(sub)
			if err != nil {
				return nil, err
			}
			cp.andSubs[i] = c
		}
	}

	if len(p.Or) > 0 {
		cp.orSubs = make([]*compiledPredicate, len(p.Or))
		for i, sub := range p.Or {
			c, err := compilePredicate(sub)
			if err != nil {
				return nil, err
			}
			cp.orSubs[i] = c
		}
	}

	if p.Not != nil {
		c, err := compilePredicate(*p.Not)
		if err != nil {
			return nil, err
		}
		cp.notSub = c
	}

	return cp, nil
}

func (cp *compiledPredicate) eval(r data.Row, baseEnv expr.Env) (bool, error) {
	if cp.prog != nil {
		env := baseEnv
		env.Datum = map[string]any(r)
		return cp.prog.EvalBool(env)
	}

	if cp.notSub != nil {
		ok, err := cp.notSub.eval(r, baseEnv)
		if err != nil {
			return false, err
		}
		return !ok, nil
	}

	if len(cp.andSubs) > 0 {
		for _, sub := range cp.andSubs {
			ok, err := sub.eval(r, baseEnv)
			if err != nil {
				return false, err
			}
			if !ok {
				return false, nil
			}
		}
		return true, nil
	}

	if len(cp.orSubs) > 0 {
		for _, sub := range cp.orSubs {
			ok, err := sub.eval(r, baseEnv)
			if err != nil {
				return false, err
			}
			if ok {
				return true, nil
			}
		}
		return false, nil
	}

	// Field predicate.
	p := cp.pred
	val := r.Value(p.Field)
	if cp.tuSpec != nil && data.IsValid(val) {
		if t, ok := data.ToTime(val); ok {
			val = cp.tuSpec.Truncate(t)
		}
	}

	if p.Valid != nil {
		isValid := data.IsValid(val)
		if isValid != *p.Valid {
			return false, nil
		}
	}

	if p.HasEqual {
		target := cp.resolveTarget(p.Equal)
		if !data.ValuesEqual(val, target) {
			return false, nil
		}
	}

	if p.HasLT {
		if !data.IsValid(val) {
			return false, nil
		}
		target := cp.resolveTarget(p.LT)
		if data.CompareValues(val, target) >= 0 {
			return false, nil
		}
	}

	if p.HasLTE {
		if !data.IsValid(val) {
			return false, nil
		}
		target := cp.resolveTarget(p.LTE)
		if data.CompareValues(val, target) > 0 {
			return false, nil
		}
	}

	if p.HasGT {
		if !data.IsValid(val) {
			return false, nil
		}
		target := cp.resolveTarget(p.GT)
		if data.CompareValues(val, target) <= 0 {
			return false, nil
		}
	}

	if p.HasGTE {
		if !data.IsValid(val) {
			return false, nil
		}
		target := cp.resolveTarget(p.GTE)
		if data.CompareValues(val, target) < 0 {
			return false, nil
		}
	}

	if p.HasRange {
		if !data.IsValid(val) {
			return false, nil
		}
		lo := cp.resolveTarget(p.Range[0])
		hi := cp.resolveTarget(p.Range[1])
		if lo != nil && data.CompareValues(val, lo) < 0 {
			return false, nil
		}
		if hi != nil && data.CompareValues(val, hi) > 0 {
			return false, nil
		}
	}

	if p.HasOneOf {
		matched := false
		for _, cand := range p.OneOf {
			target := cp.resolveTarget(cand)
			if data.ValuesEqual(val, target) {
				matched = true
				break
			}
		}
		if !matched {
			return false, nil
		}
	}

	return true, nil
}

// resolveTarget converts Vega-Lite DateTime predicate objects (e.g. {"year": 2026, "month": 3})
// and applies the predicate's TimeUnit if configured.
func (cp *compiledPredicate) resolveTarget(v any) any {
	if v == nil {
		return nil
	}
	if m, ok := v.(map[string]any); ok {
		if t, ok := parseDateTimeObject(m); ok {
			v = t
		}
	}
	if cp.tuSpec != nil {
		if t, ok := data.ToTime(v); ok {
			return cp.tuSpec.Truncate(t)
		}
	}
	return v
}

// parseDateTimeObject converts a Vega-Lite DateTime object
// (e.g. {"year": 2026, "month": "mar", "date": 1, "utc": true}) into time.Time.
func parseDateTimeObject(m map[string]any) (time.Time, bool) {
	hasAny := false
	loc := time.Local
	if utcVal, ok := m["utc"]; ok {
		if b, ok := data.ToBool(utcVal); ok && b {
			loc = time.UTC
		}
	}

	year := 2012
	month := 1
	day := 1
	hour := 0
	minute := 0
	sec := 0
	ms := 0

	if v, ok := m["year"]; ok {
		if f, ok := data.ToFloat(v); ok {
			year = int(f)
			hasAny = true
		}
	}
	if v, ok := m["quarter"]; ok {
		if f, ok := data.ToFloat(v); ok {
			month = (int(f)-1)*3 + 1
			hasAny = true
		}
	}
	if v, ok := m["month"]; ok {
		if f, ok := data.ToFloat(v); ok {
			// Vega-Lite DateTime month is 1-based (1..12).
			month = int(f)
			hasAny = true
		} else if s, ok := v.(string); ok {
			if mn, ok := parseMonthName(s); ok {
				month = mn
				hasAny = true
			}
		}
	}
	if v, ok := m["date"]; ok {
		if f, ok := data.ToFloat(v); ok {
			day = int(f)
			hasAny = true
		}
	}
	if v, ok := m["day"]; ok {
		if f, ok := data.ToFloat(v); ok {
			// Vega-Lite day is 1=Mon..7=Sun or 0=Sun; 2012-01-01 is Sunday.
			day = 1 + (int(f) % 7)
			hasAny = true
		}
	}
	if v, ok := m["hours"]; ok {
		if f, ok := data.ToFloat(v); ok {
			hour = int(f)
			hasAny = true
		}
	}
	if v, ok := m["minutes"]; ok {
		if f, ok := data.ToFloat(v); ok {
			minute = int(f)
			hasAny = true
		}
	}
	if v, ok := m["seconds"]; ok {
		if f, ok := data.ToFloat(v); ok {
			sec = int(f)
			hasAny = true
		}
	}
	if v, ok := m["milliseconds"]; ok {
		if f, ok := data.ToFloat(v); ok {
			ms = int(f)
			hasAny = true
		}
	}

	if !hasAny {
		return time.Time{}, false
	}
	return time.Date(year, time.Month(month), day, hour, minute, sec, ms*int(time.Millisecond), loc), true
}

func parseMonthName(s string) (int, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "jan", "january":
		return 1, true
	case "feb", "february":
		return 2, true
	case "mar", "march":
		return 3, true
	case "apr", "april":
		return 4, true
	case "may":
		return 5, true
	case "jun", "june":
		return 6, true
	case "jul", "july":
		return 7, true
	case "aug", "august":
		return 8, true
	case "sep", "sept", "september":
		return 9, true
	case "oct", "october":
		return 10, true
	case "nov", "november":
		return 11, true
	case "dec", "december":
		return 12, true
	default:
		return 0, false
	}
}
