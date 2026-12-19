package expr

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/alexrios/vego/internal/format"
)

// Env provides read-only evaluation context for a compiled Program.
type Env struct {
	Datum        map[string]any
	Vars         map[string]any
	FormatLocale format.FormatLocale
	TimeLocale   format.TimeFormatLocale
	Location     *time.Location
}

func (e Env) location() *time.Location {
	if e.Location != nil {
		return e.Location
	}
	return time.Local
}

// Eval parses and evaluates a Vega expression in one call.
func Eval(src string, env Env) (any, error) {
	p, err := Parse(src)
	if err != nil {
		return nil, err
	}
	return p.Eval(env)
}

// EvalBool parses and evaluates a Vega expression as a JS-truthy boolean.
func EvalBool(src string, env Env) (bool, error) {
	p, err := Parse(src)
	if err != nil {
		return false, err
	}
	return p.EvalBool(env)
}

// Eval evaluates the compiled expression against env.
func (p *Program) Eval(env Env) (any, error) {
	if p == nil || p.root == nil {
		return nil, fmt.Errorf("nil expression program")
	}
	return evalNode(p.root, env, 0)
}

// EvalBool evaluates the compiled expression and coerces the result via IsTruthy.
func (p *Program) EvalBool(env Env) (bool, error) {
	v, err := p.Eval(env)
	if err != nil {
		return false, err
	}
	return IsTruthy(v), nil
}

func evalNode(n node, env Env, depth int) (any, error) {
	if depth >= MaxDepth {
		return nil, fmt.Errorf("expression evaluation exceeded max recursion depth %d", MaxDepth)
	}
	nextDepth := depth + 1

	switch x := n.(type) {
	case *literalNode:
		return x.val, nil

	case *identNode:
		return resolveIdent(x.name, env), nil

	case *unaryNode:
		v, err := evalNode(x.expr, env, nextDepth)
		if err != nil {
			return nil, err
		}
		switch x.op {
		case "+":
			return ToNumber(v), nil
		case "-":
			return -ToNumber(v), nil
		case "!":
			return !IsTruthy(v), nil
		case "~":
			return float64(^int32(ToNumber(v))), nil
		case "typeof":
			return jsTypeof(v), nil
		default:
			return nil, fmt.Errorf("unsupported unary operator %q", x.op)
		}

	case *binaryNode:
		// Short-circuit logical operators.
		switch x.op {
		case "&&":
			lv, err := evalNode(x.left, env, nextDepth)
			if err != nil {
				return nil, err
			}
			if !IsTruthy(lv) {
				return lv, nil
			}
			return evalNode(x.right, env, nextDepth)
		case "||":
			lv, err := evalNode(x.left, env, nextDepth)
			if err != nil {
				return nil, err
			}
			if IsTruthy(lv) {
				return lv, nil
			}
			return evalNode(x.right, env, nextDepth)
		case "??":
			lv, err := evalNode(x.left, env, nextDepth)
			if err != nil {
				return nil, err
			}
			if lv != nil {
				return lv, nil
			}
			return evalNode(x.right, env, nextDepth)
		}

		lv, err := evalNode(x.left, env, nextDepth)
		if err != nil {
			return nil, err
		}
		rv, err := evalNode(x.right, env, nextDepth)
		if err != nil {
			return nil, err
		}
		return evalBinary(x.op, lv, rv)

	case *ternaryNode:
		cv, err := evalNode(x.cond, env, nextDepth)
		if err != nil {
			return nil, err
		}
		if IsTruthy(cv) {
			return evalNode(x.then, env, nextDepth)
		}
		return evalNode(x.els, env, nextDepth)

	case *memberNode:
		obj, err := evalNode(x.object, env, nextDepth)
		if err != nil {
			return nil, err
		}
		prop, err := evalNode(x.property, env, nextDepth)
		if err != nil {
			return nil, err
		}
		return evalMember(obj, prop), nil

	case *callNode:
		return evalCall(x, env, nextDepth)

	case *arrayNode:
		out := make([]any, len(x.elems))
		for i, el := range x.elems {
			v, err := evalNode(el, env, nextDepth)
			if err != nil {
				return nil, err
			}
			out[i] = v
		}
		return out, nil

	case *objectNode:
		out := make(map[string]any, len(x.props))
		for _, prop := range x.props {
			v, err := evalNode(prop.val, env, nextDepth)
			if err != nil {
				return nil, err
			}
			out[prop.key] = v
		}
		return out, nil

	default:
		return nil, fmt.Errorf("unknown AST node %T", n)
	}
}

func resolveIdent(name string, env Env) any {
	if name == "datum" {
		if env.Datum != nil {
			return env.Datum
		}
		return map[string]any{}
	}
	if env.Vars != nil {
		if v, ok := env.Vars[name]; ok {
			return v
		}
	}
	switch name {
	case "PI":
		return math.Pi
	case "E":
		return math.E
	case "LN2":
		return math.Ln2
	case "LN10":
		return math.Ln10
	case "LOG2E":
		return math.Log2E
	case "LOG10E":
		return math.Log10E
	case "SQRT1_2":
		return math.Sqrt(0.5)
	case "SQRT2":
		return math.Sqrt2
	case "MIN_VALUE":
		return math.SmallestNonzeroFloat64
	case "MAX_VALUE":
		return math.MaxFloat64
	}
	return nil
}

func evalMember(obj, prop any) any {
	if obj == nil {
		return nil
	}
	switch m := obj.(type) {
	case map[string]any:
		return m[ToString(prop)]
	case []any:
		if s, ok := prop.(string); ok && s == "length" {
			return float64(len(m))
		}
		idx := int(ToNumber(prop))
		if idx < 0 || idx >= len(m) {
			return nil
		}
		return m[idx]
	case string:
		if s, ok := prop.(string); ok && s == "length" {
			return float64(utf8.RuneCountInString(m))
		}
		idx := int(ToNumber(prop))
		runes := []rune(m)
		if idx < 0 || idx >= len(runes) {
			return nil
		}
		return string(runes[idx])
	}
	return nil
}

func evalBinary(op string, lv, rv any) (any, error) {
	switch op {
	case "+":
		_, ls := lv.(string)
		_, rs := rv.(string)
		if ls || rs {
			return ToString(lv) + ToString(rv), nil
		}
		return ToNumber(lv) + ToNumber(rv), nil
	case "-":
		return ToNumber(lv) - ToNumber(rv), nil
	case "*":
		return ToNumber(lv) * ToNumber(rv), nil
	case "/":
		return ToNumber(lv) / ToNumber(rv), nil
	case "%":
		return math.Mod(ToNumber(lv), ToNumber(rv)), nil
	case "**":
		return math.Pow(ToNumber(lv), ToNumber(rv)), nil
	case "&":
		return float64(int32(ToNumber(lv)) & int32(ToNumber(rv))), nil
	case "|":
		return float64(int32(ToNumber(lv)) | int32(ToNumber(rv))), nil
	case "^":
		return float64(int32(ToNumber(lv)) ^ int32(ToNumber(rv))), nil
	case "===":
		return strictEqual(lv, rv), nil
	case "!==":
		return !strictEqual(lv, rv), nil
	case "==":
		return looseEqual(lv, rv), nil
	case "!=":
		return !looseEqual(lv, rv), nil
	case "<":
		return compareOrder(lv, rv, func(c int) bool { return c < 0 }), nil
	case "<=":
		return compareOrder(lv, rv, func(c int) bool { return c <= 0 }), nil
	case ">":
		return compareOrder(lv, rv, func(c int) bool { return c > 0 }), nil
	case ">=":
		return compareOrder(lv, rv, func(c int) bool { return c >= 0 }), nil
	case "in":
		switch r := rv.(type) {
		case map[string]any:
			_, ok := r[ToString(lv)]
			return ok, nil
		case []any:
			idx := int(ToNumber(lv))
			return idx >= 0 && idx < len(r), nil
		default:
			return false, nil
		}
	default:
		return nil, fmt.Errorf("unsupported binary operator %q", op)
	}
}

func strictEqual(a, b any) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if na, okA := asNumber(a); okA {
		if nb, okB := asNumber(b); okB {
			return na == nb
		}
		return false
	}
	switch x := a.(type) {
	case string:
		y, ok := b.(string)
		return ok && x == y
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case time.Time:
		y, ok := b.(time.Time)
		return ok && x.Equal(y)
	}
	return false
}

func looseEqual(a, b any) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if strictEqual(a, b) {
		return true
	}
	// If either side is numeric or boolean or time, compare numerically.
	_, aStr := a.(string)
	_, bStr := b.(string)
	if aStr && bStr {
		return a.(string) == b.(string)
	}
	na := ToNumber(a)
	nb := ToNumber(b)
	return na == nb
}

func compareOrder(a, b any, pred func(int) bool) bool {
	if as, okA := a.(string); okA {
		if bs, okB := b.(string); okB {
			return pred(strings.Compare(as, bs))
		}
	}
	na := ToNumber(a)
	nb := ToNumber(b)
	if math.IsNaN(na) || math.IsNaN(nb) {
		return false
	}
	switch {
	case na < nb:
		return pred(-1)
	case na > nb:
		return pred(1)
	default:
		return pred(0)
	}
}

// IsTruthy reports JS/Vega truthiness of v.
func IsTruthy(v any) bool {
	if v == nil {
		return false
	}
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return x != ""
	case float64:
		return x != 0 && !math.IsNaN(x)
	case float32:
		return x != 0 && !math.IsNaN(float64(x))
	case int:
		return x != 0
	case int64:
		return x != 0
	case int32:
		return x != 0
	case uint:
		return x != 0
	case uint64:
		return x != 0
	case time.Time:
		return !x.IsZero()
	default:
		return true
	}
}

func asNumber(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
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

// ToNumber converts v to float64 following Vega/JS rules.
func ToNumber(v any) float64 {
	if v == nil {
		return 0
	}
	if n, ok := asNumber(v); ok {
		return n
	}
	switch x := v.(type) {
	case bool:
		if x {
			return 1
		}
		return 0
	case time.Time:
		return float64(x.UnixMilli())
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return 0
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return math.NaN()
		}
		return f
	default:
		return math.NaN()
	}
}

// ToString converts v to string following Vega/JS rules.
func ToString(v any) string {
	if v == nil {
		return "null"
	}
	switch x := v.(type) {
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	case time.Time:
		return x.Format(time.RFC3339)
	case *Regexp:
		return "/" + x.Pattern + "/" + x.Flags
	}
	if n, ok := asNumber(v); ok {
		if math.IsNaN(n) {
			return "NaN"
		}
		if math.IsInf(n, 1) {
			return "Infinity"
		}
		if math.IsInf(n, -1) {
			return "-Infinity"
		}
		return strconv.FormatFloat(n, 'g', -1, 64)
	}
	return fmt.Sprint(v)
}

func jsTypeof(v any) string {
	if v == nil {
		return "object"
	}
	if _, ok := asNumber(v); ok {
		return "number"
	}
	switch v.(type) {
	case bool:
		return "boolean"
	case string:
		return "string"
	default:
		return "object"
	}
}
