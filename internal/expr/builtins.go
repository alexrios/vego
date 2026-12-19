package expr

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/alexrios/vego/internal/format"
)

func evalCall(c *callNode, env Env, depth int) (any, error) {
	// Direct function call: fn(args...)
	if id, ok := c.callee.(*identNode); ok {
		// Short-circuiting if(cond, then, else)
		if id.name == "if" {
			if len(c.args) < 3 {
				return nil, fmt.Errorf("if() requires 3 arguments, got %d", len(c.args))
			}
			cond, err := evalNode(c.args[0], env, depth)
			if err != nil {
				return nil, err
			}
			if IsTruthy(cond) {
				return evalNode(c.args[1], env, depth)
			}
			return evalNode(c.args[2], env, depth)
		}

		args := make([]any, len(c.args))
		for i, a := range c.args {
			v, err := evalNode(a, env, depth)
			if err != nil {
				return nil, err
			}
			args[i] = v
		}
		return callBuiltin(id.name, args, env)
	}

	// Method call: obj.method(args...)
	if mem, ok := c.callee.(*memberNode); ok && !mem.computed {
		propLit, ok := mem.property.(*literalNode)
		if !ok {
			return nil, fmt.Errorf("invalid method call")
		}
		methodName, _ := propLit.val.(string)
		recv, err := evalNode(mem.object, env, depth)
		if err != nil {
			return nil, err
		}
		args := make([]any, len(c.args))
		for i, a := range c.args {
			v, err := evalNode(a, env, depth)
			if err != nil {
				return nil, err
			}
			args[i] = v
		}
		return callMethod(recv, methodName, args)
	}

	return nil, fmt.Errorf("unsupported call expression")
}

func callMethod(recv any, method string, args []any) (any, error) {
	switch r := recv.(type) {
	case *Regexp:
		if method == "test" {
			s := ""
			if len(args) > 0 {
				s = ToString(args[0])
			}
			return r.RE.MatchString(s), nil
		}
	case string:
		switch method {
		case "toLowerCase":
			return strings.ToLower(r), nil
		case "toUpperCase":
			return strings.ToUpper(r), nil
		case "trim":
			return strings.TrimSpace(r), nil
		case "slice":
			return builtinSlice(append([]any{r}, args...)), nil
		case "substring":
			return builtinSubstring(append([]any{r}, args...)), nil
		case "indexOf":
			return builtinIndexOf(append([]any{r}, args...)), nil
		case "replace":
			return builtinReplace(append([]any{r}, args...))
		case "split":
			return builtinSplit(append([]any{r}, args...)), nil
		case "startsWith":
			if len(args) == 0 {
				return false, nil
			}
			return strings.HasPrefix(r, ToString(args[0])), nil
		case "endsWith":
			if len(args) == 0 {
				return false, nil
			}
			return strings.HasSuffix(r, ToString(args[0])), nil
		case "includes":
			if len(args) == 0 {
				return false, nil
			}
			return strings.Contains(r, ToString(args[0])), nil
		}
	case []any:
		switch method {
		case "slice":
			return builtinSlice(append([]any{r}, args...)), nil
		case "indexOf":
			return builtinIndexOf(append([]any{r}, args...)), nil
		case "join":
			return builtinJoin(append([]any{r}, args...)), nil
		case "includes":
			if len(args) == 0 {
				return false, nil
			}
			return builtinIndexOf([]any{r, args[0]}).(float64) >= 0, nil
		}
	}
	return nil, fmt.Errorf("unsupported method %q on %T", method, recv)
}

func callBuiltin(name string, args []any, env Env) (any, error) {
	arg := func(i int) any {
		if i < len(args) {
			return args[i]
		}
		return nil
	}

	switch name {
	// Type & validation built-ins
	case "isValid":
		v := arg(0)
		if v == nil {
			return false, nil
		}
		if n, ok := asNumber(v); ok && math.IsNaN(n) {
			return false, nil
		}
		return true, nil
	case "isFinite":
		v := arg(0)
		if v == nil {
			return false, nil
		}
		n, ok := asNumber(v)
		if !ok {
			return false, nil
		}
		return !math.IsNaN(n) && !math.IsInf(n, 0), nil
	case "isNumber":
		_, ok := asNumber(arg(0))
		return ok, nil
	case "isString":
		_, ok := arg(0).(string)
		return ok, nil
	case "isBoolean":
		_, ok := arg(0).(bool)
		return ok, nil
	case "isDate":
		_, ok := arg(0).(time.Time)
		return ok, nil
	case "isArray":
		_, ok := arg(0).([]any)
		return ok, nil
	case "isObject":
		_, ok := arg(0).(map[string]any)
		return ok, nil
	case "isNaN":
		return math.IsNaN(ToNumber(arg(0))), nil

	// Coercion built-ins
	case "toNumber":
		return ToNumber(arg(0)), nil
	case "toString":
		return ToString(arg(0)), nil
	case "toBoolean":
		return IsTruthy(arg(0)), nil
	case "toDate":
		t, ok := coerceDate(arg(0), env.location())
		if !ok {
			return nil, nil
		}
		return t, nil

	// Date & time constructors / accessors
	case "datetime":
		return buildDateTime(args, env.location()), nil
	case "utc":
		return buildDateTime(args, time.UTC), nil
	case "now":
		return float64(time.Now().UnixMilli()), nil
	case "time":
		t, ok := coerceDate(arg(0), env.location())
		if !ok {
			return math.NaN(), nil
		}
		return float64(t.UnixMilli()), nil
	case "year":
		t, ok := coerceDate(arg(0), env.location())
		if !ok {
			return math.NaN(), nil
		}
		return float64(t.In(env.location()).Year()), nil
	case "utcyear":
		t, ok := coerceDate(arg(0), time.UTC)
		if !ok {
			return math.NaN(), nil
		}
		return float64(t.UTC().Year()), nil
	case "quarter":
		t, ok := coerceDate(arg(0), env.location())
		if !ok {
			return math.NaN(), nil
		}
		return float64((int(t.In(env.location()).Month())-1)/3 + 1), nil
	case "utcquarter":
		t, ok := coerceDate(arg(0), time.UTC)
		if !ok {
			return math.NaN(), nil
		}
		return float64((int(t.UTC().Month())-1)/3 + 1), nil
	case "month":
		t, ok := coerceDate(arg(0), env.location())
		if !ok {
			return math.NaN(), nil
		}
		return float64(int(t.In(env.location()).Month()) - 1), nil
	case "utcmonth":
		t, ok := coerceDate(arg(0), time.UTC)
		if !ok {
			return math.NaN(), nil
		}
		return float64(int(t.UTC().Month()) - 1), nil
	case "date":
		t, ok := coerceDate(arg(0), env.location())
		if !ok {
			return math.NaN(), nil
		}
		return float64(t.In(env.location()).Day()), nil
	case "utcdate":
		t, ok := coerceDate(arg(0), time.UTC)
		if !ok {
			return math.NaN(), nil
		}
		return float64(t.UTC().Day()), nil
	case "day":
		t, ok := coerceDate(arg(0), env.location())
		if !ok {
			return math.NaN(), nil
		}
		return float64(int(t.In(env.location()).Weekday())), nil
	case "utcday":
		t, ok := coerceDate(arg(0), time.UTC)
		if !ok {
			return math.NaN(), nil
		}
		return float64(int(t.UTC().Weekday())), nil
	case "hours":
		t, ok := coerceDate(arg(0), env.location())
		if !ok {
			return math.NaN(), nil
		}
		return float64(t.In(env.location()).Hour()), nil
	case "utchours":
		t, ok := coerceDate(arg(0), time.UTC)
		if !ok {
			return math.NaN(), nil
		}
		return float64(t.UTC().Hour()), nil
	case "minutes":
		t, ok := coerceDate(arg(0), env.location())
		if !ok {
			return math.NaN(), nil
		}
		return float64(t.In(env.location()).Minute()), nil
	case "utcminutes":
		t, ok := coerceDate(arg(0), time.UTC)
		if !ok {
			return math.NaN(), nil
		}
		return float64(t.UTC().Minute()), nil
	case "seconds":
		t, ok := coerceDate(arg(0), env.location())
		if !ok {
			return math.NaN(), nil
		}
		return float64(t.In(env.location()).Second()), nil
	case "utcseconds":
		t, ok := coerceDate(arg(0), time.UTC)
		if !ok {
			return math.NaN(), nil
		}
		return float64(t.UTC().Second()), nil
	case "milliseconds":
		t, ok := coerceDate(arg(0), env.location())
		if !ok {
			return math.NaN(), nil
		}
		return float64(t.In(env.location()).Nanosecond() / 1_000_000), nil
	case "utcmilliseconds":
		t, ok := coerceDate(arg(0), time.UTC)
		if !ok {
			return math.NaN(), nil
		}
		return float64(t.UTC().Nanosecond() / 1_000_000), nil

	// Formatting built-ins
	case "format":
		val := ToNumber(arg(0))
		spec := ""
		if len(args) > 1 && args[1] != nil {
			spec = ToString(args[1])
		}
		return format.FormatNumber(spec, val, env.FormatLocale)
	case "timeFormat":
		t, ok := coerceDate(arg(0), env.location())
		if !ok {
			return "", nil
		}
		spec := ""
		if len(args) > 1 && args[1] != nil {
			spec = ToString(args[1])
		}
		if spec == "" {
			return format.MultiTimeFormat(t.In(env.location()), env.TimeLocale), nil
		}
		return format.FormatTime(spec, t.In(env.location()), env.TimeLocale), nil
	case "utcFormat":
		t, ok := coerceDate(arg(0), time.UTC)
		if !ok {
			return "", nil
		}
		spec := ""
		if len(args) > 1 && args[1] != nil {
			spec = ToString(args[1])
		}
		if spec == "" {
			return format.MultiUTCTimeFormat(t, env.TimeLocale), nil
		}
		return format.FormatUTC(spec, t, env.TimeLocale), nil
	case "timeParse":
		s := ToString(arg(0))
		spec := ToString(arg(1))
		t, err := format.ParseTime(spec, s, env.location(), env.TimeLocale)
		if err != nil {
			return nil, nil
		}
		return t, nil
	case "utcParse":
		s := ToString(arg(0))
		spec := ToString(arg(1))
		t, err := format.ParseUTC(spec, s, env.TimeLocale)
		if err != nil {
			return nil, nil
		}
		return t, nil

	// String, array, and regex built-ins
	case "slice":
		return builtinSlice(args), nil
	case "length":
		switch v := arg(0).(type) {
		case string:
			return float64(utf8.RuneCountInString(v)), nil
		case []any:
			return float64(len(v)), nil
		default:
			return float64(0), nil
		}
	case "replace":
		return builtinReplace(args)
	case "test":
		return builtinTest(args)
	case "regexp":
		pat := ToString(arg(0))
		flags := ""
		if len(args) > 1 && args[1] != nil {
			flags = ToString(args[1])
		}
		return compileRegexp(pat, flags)
	case "indexof":
		return builtinIndexOf(args), nil
	case "lastindexof":
		return builtinLastIndexOf(args), nil
	case "lower":
		return strings.ToLower(ToString(arg(0))), nil
	case "upper":
		return strings.ToUpper(ToString(arg(0))), nil
	case "trim":
		return strings.TrimSpace(ToString(arg(0))), nil
	case "substring":
		return builtinSubstring(args), nil
	case "split":
		return builtinSplit(args), nil
	case "join":
		return builtinJoin(args), nil
	case "pad":
		return builtinPad(args), nil
	case "truncate":
		return builtinTruncate(args), nil

	// Math built-ins
	case "abs":
		return math.Abs(ToNumber(arg(0))), nil
	case "ceil":
		return math.Ceil(ToNumber(arg(0))), nil
	case "floor":
		return math.Floor(ToNumber(arg(0))), nil
	case "round":
		x := ToNumber(arg(0))
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return x, nil
		}
		return math.Floor(x + 0.5), nil
	case "trunc":
		return math.Trunc(ToNumber(arg(0))), nil
	case "sign":
		x := ToNumber(arg(0))
		switch {
		case math.IsNaN(x):
			return math.NaN(), nil
		case x > 0:
			return float64(1), nil
		case x < 0:
			return float64(-1), nil
		default:
			return float64(0), nil
		}
	case "sqrt":
		return math.Sqrt(ToNumber(arg(0))), nil
	case "pow":
		return math.Pow(ToNumber(arg(0)), ToNumber(arg(1))), nil
	case "log":
		return math.Log(ToNumber(arg(0))), nil
	case "exp":
		return math.Exp(ToNumber(arg(0))), nil
	case "sin":
		return math.Sin(ToNumber(arg(0))), nil
	case "cos":
		return math.Cos(ToNumber(arg(0))), nil
	case "tan":
		return math.Tan(ToNumber(arg(0))), nil
	case "asin":
		return math.Asin(ToNumber(arg(0))), nil
	case "acos":
		return math.Acos(ToNumber(arg(0))), nil
	case "atan":
		return math.Atan(ToNumber(arg(0))), nil
	case "atan2":
		return math.Atan2(ToNumber(arg(0)), ToNumber(arg(1))), nil
	case "min":
		if len(args) == 0 {
			return math.Inf(1), nil
		}
		res := ToNumber(args[0])
		for _, a := range args[1:] {
			v := ToNumber(a)
			if math.IsNaN(v) || math.IsNaN(res) {
				return math.NaN(), nil
			}
			res = min(res, v)
		}
		return res, nil
	case "max":
		if len(args) == 0 {
			return math.Inf(-1), nil
		}
		res := ToNumber(args[0])
		for _, a := range args[1:] {
			v := ToNumber(a)
			if math.IsNaN(v) || math.IsNaN(res) {
				return math.NaN(), nil
			}
			res = max(res, v)
		}
		return res, nil
	case "clamp":
		x := ToNumber(arg(0))
		lo := ToNumber(arg(1))
		hi := ToNumber(arg(2))
		if math.IsNaN(x) || math.IsNaN(lo) || math.IsNaN(hi) {
			return math.NaN(), nil
		}
		return max(lo, min(hi, x)), nil
	case "inrange":
		v := ToNumber(arg(0))
		arr, ok := arg(1).([]any)
		if !ok || len(arr) < 2 {
			return false, nil
		}
		a := ToNumber(arr[0])
		b := ToNumber(arr[1])
		lo, hi := min(a, b), max(a, b)
		return v >= lo && v <= hi, nil

	default:
		return nil, fmt.Errorf("unknown expression function %q", name)
	}
}

func coerceDate(v any, loc *time.Location) (time.Time, bool) {
	if v == nil {
		return time.Time{}, false
	}
	if loc == nil {
		loc = time.Local
	}
	switch x := v.(type) {
	case time.Time:
		return x, true
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return time.Time{}, false
		}
		for _, layout := range []string{
			time.RFC3339Nano,
			time.RFC3339,
			"2006-01-02T15:04:05.999999999",
			"2006-01-02T15:04:05",
			"2006-01-02 15:04:05",
		} {
			if strings.Contains(layout, "Z") || strings.Contains(layout, "07") {
				if t, err := time.Parse(layout, s); err == nil {
					return t, true
				}
			} else {
				if t, err := time.ParseInLocation(layout, s, loc); err == nil {
					return t, true
				}
			}
		}
		if t, err := time.ParseInLocation("2006-01-02", s, loc); err == nil {
			return t, true
		}
		if t, err := time.ParseInLocation("2006-01", s, loc); err == nil {
			return t, true
		}
		return time.Time{}, false
	}
	if n, ok := asNumber(v); ok && !math.IsNaN(n) && !math.IsInf(n, 0) {
		ms := int64(n)
		return time.UnixMilli(ms).In(loc), true
	}
	return time.Time{}, false
}

func buildDateTime(args []any, loc *time.Location) any {
	if len(args) == 0 {
		return nil
	}
	if len(args) == 1 {
		t, ok := coerceDate(args[0], loc)
		if !ok {
			return nil
		}
		return t
	}
	year := int(ToNumber(args[0]))
	month := int(ToNumber(args[1])) // JS 0-based month
	day := 1
	hour, minute, sec, ms := 0, 0, 0, 0
	if len(args) > 2 {
		day = int(ToNumber(args[2]))
	}
	if len(args) > 3 {
		hour = int(ToNumber(args[3]))
	}
	if len(args) > 4 {
		minute = int(ToNumber(args[4]))
	}
	if len(args) > 5 {
		sec = int(ToNumber(args[5]))
	}
	if len(args) > 6 {
		ms = int(ToNumber(args[6]))
	}
	return time.Date(year, time.Month(month+1), day, hour, minute, sec, ms*1_000_000, loc)
}

func normalizeSliceBounds(length int, args []any) (int, int) {
	start := 0
	end := length
	if len(args) > 1 && args[1] != nil {
		start = int(ToNumber(args[1]))
	}
	if len(args) > 2 && args[2] != nil {
		end = int(ToNumber(args[2]))
	}
	if start < 0 {
		start = max(0, length+start)
	}
	if end < 0 {
		end = max(0, length+end)
	}
	start = min(start, length)
	end = min(end, length)
	if end < start {
		end = start
	}
	return start, end
}

func builtinSlice(args []any) any {
	if len(args) == 0 || args[0] == nil {
		return ""
	}
	switch v := args[0].(type) {
	case []any:
		start, end := normalizeSliceBounds(len(v), args)
		out := make([]any, end-start)
		copy(out, v[start:end])
		return out
	default:
		runes := []rune(ToString(v))
		start, end := normalizeSliceBounds(len(runes), args)
		return string(runes[start:end])
	}
}

func builtinSubstring(args []any) string {
	if len(args) == 0 || args[0] == nil {
		return ""
	}
	runes := []rune(ToString(args[0]))
	n := len(runes)
	start := 0
	end := n
	if len(args) > 1 && args[1] != nil {
		start = max(0, min(n, int(ToNumber(args[1]))))
	}
	if len(args) > 2 && args[2] != nil {
		end = max(0, min(n, int(ToNumber(args[2]))))
	}
	if start > end {
		start, end = end, start
	}
	return string(runes[start:end])
}

func builtinReplace(args []any) (string, error) {
	if len(args) < 3 {
		if len(args) == 0 {
			return "", nil
		}
		return ToString(args[0]), nil
	}
	s := ToString(args[0])
	repl := ToString(args[2])
	if re, ok := args[1].(*Regexp); ok {
		if re.Global {
			return re.RE.ReplaceAllString(s, repl), nil
		}
		loc := re.RE.FindStringIndex(s)
		if loc == nil {
			return s, nil
		}
		replaced := re.RE.ReplaceAllString(s[loc[0]:loc[1]], repl)
		return s[:loc[0]] + replaced + s[loc[1]:], nil
	}
	return strings.Replace(s, ToString(args[1]), repl, 1), nil
}

func builtinTest(args []any) (bool, error) {
	if len(args) < 2 {
		return false, nil
	}
	target := ToString(args[1])
	switch pat := args[0].(type) {
	case *Regexp:
		return pat.RE.MatchString(target), nil
	default:
		re, err := compileRegexp(ToString(pat), "")
		if err != nil {
			return false, err
		}
		return re.RE.MatchString(target), nil
	}
}

func builtinIndexOf(args []any) any {
	if len(args) < 2 {
		return float64(-1)
	}
	start := 0
	if len(args) > 2 && args[2] != nil {
		start = max(0, int(ToNumber(args[2])))
	}
	if arr, ok := args[0].([]any); ok {
		for i := start; i < len(arr); i++ {
			if strictEqual(arr[i], args[1]) {
				return float64(i)
			}
		}
		return float64(-1)
	}
	s := ToString(args[0])
	sub := ToString(args[1])
	runes := []rune(s)
	subRunes := []rune(sub)
	if start > len(runes) {
		return float64(-1)
	}
	if len(subRunes) == 0 {
		return float64(start)
	}
	for i := start; i+len(subRunes) <= len(runes); i++ {
		match := true
		for j := range subRunes {
			if runes[i+j] != subRunes[j] {
				match = false
				break
			}
		}
		if match {
			return float64(i)
		}
	}
	return float64(-1)
}

func builtinLastIndexOf(args []any) any {
	if len(args) < 2 {
		return float64(-1)
	}
	if arr, ok := args[0].([]any); ok {
		for i := len(arr) - 1; i >= 0; i-- {
			if strictEqual(arr[i], args[1]) {
				return float64(i)
			}
		}
		return float64(-1)
	}
	s := ToString(args[0])
	sub := ToString(args[1])
	idx := strings.LastIndex(s, sub)
	if idx < 0 {
		return float64(-1)
	}
	return float64(utf8.RuneCountInString(s[:idx]))
}

func builtinSplit(args []any) []any {
	if len(args) == 0 {
		return nil
	}
	s := ToString(args[0])
	sep := ""
	if len(args) > 1 && args[1] != nil {
		sep = ToString(args[1])
	}
	parts := strings.Split(s, sep)
	if len(args) > 2 && args[2] != nil {
		limit := max(0, int(ToNumber(args[2])))
		if limit < len(parts) {
			parts = parts[:limit]
		}
	}
	out := make([]any, len(parts))
	for i, p := range parts {
		out[i] = p
	}
	return out
}

func builtinJoin(args []any) string {
	if len(args) == 0 {
		return ""
	}
	arr, ok := args[0].([]any)
	if !ok {
		return ToString(args[0])
	}
	sep := ","
	if len(args) > 1 && args[1] != nil {
		sep = ToString(args[1])
	}
	parts := make([]string, len(arr))
	for i, el := range arr {
		if el == nil {
			parts[i] = ""
		} else {
			parts[i] = ToString(el)
		}
	}
	return strings.Join(parts, sep)
}

func builtinPad(args []any) string {
	if len(args) < 2 {
		if len(args) == 0 {
			return ""
		}
		return ToString(args[0])
	}
	s := ToString(args[0])
	target := int(ToNumber(args[1]))
	char := " "
	if len(args) > 2 && args[2] != nil && ToString(args[2]) != "" {
		char = ToString(args[2])
	}
	align := "right"
	if len(args) > 3 && args[3] != nil {
		align = ToString(args[3])
	}
	n := utf8.RuneCountInString(s)
	if n >= target {
		return s
	}
	padCount := target - n
	pad := strings.Repeat(char, padCount)
	switch align {
	case "left":
		return pad + s
	case "center":
		left := padCount / 2
		return strings.Repeat(char, left) + s + strings.Repeat(char, padCount-left)
	default:
		return s + pad
	}
}

func builtinTruncate(args []any) string {
	if len(args) < 2 {
		if len(args) == 0 {
			return ""
		}
		return ToString(args[0])
	}
	runes := []rune(ToString(args[0]))
	limit := max(0, int(ToNumber(args[1])))
	if len(runes) <= limit {
		return string(runes)
	}
	align := "right"
	if len(args) > 2 && args[2] != nil {
		align = ToString(args[2])
	}
	ellipsis := "…"
	if len(args) > 3 && args[3] != nil {
		ellipsis = ToString(args[3])
	}
	eRunes := []rune(ellipsis)
	if limit <= len(eRunes) {
		return string(eRunes[:limit])
	}
	keep := limit - len(eRunes)
	switch align {
	case "left":
		return ellipsis + string(runes[len(runes)-keep:])
	case "center":
		left := keep / 2
		right := keep - left
		return string(runes[:left]) + ellipsis + string(runes[len(runes)-right:])
	default:
		return string(runes[:keep]) + ellipsis
	}
}
