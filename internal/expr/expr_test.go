package expr

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/alexrios/vego/internal/format"
)

func TestExprArithmeticLogicAndAccess(t *testing.T) {
	t.Parallel()

	env := Env{
		Datum: map[string]any{
			"a":    10.0,
			"b":    3.0,
			"name": "  Hello World  ",
			"nil":  nil,
			"nested": map[string]any{
				"k": "ok",
			},
			"arr": []any{10.0, 20.0, 30.0},
		},
		FormatLocale: format.PtBRFormat(),
		TimeLocale:   format.PtBRTimeFormat(),
		Location:     time.UTC,
	}

	cases := []struct {
		src  string
		want any
	}{
		{"datum.a + datum.b * 2", 16.0},
		{"(datum.a + datum.b) * 2", 26.0},
		{"datum['a'] - datum['b']", 7.0},
		{"datum.a / 4", 2.5},
		{"datum.a % datum.b", 1.0},
		{"datum.b ** 2", 9.0},
		{"-datum.b", -3.0},
		{"!false", true},
		{"datum.a > 5 && datum.b < 5", true},
		{"datum.a < 5 || datum.b === 3", true},
		{"datum.a === '10'", false},
		{"datum.a == '10'", true},
		{"datum.a > 5 ? 'high' : 'low'", "high"},
		{"datum.nested.k", "ok"},
		{"datum.arr[1]", 20.0},
		{"datum.arr.length", 3.0},
		{"'val=' + datum.a", "val=10"},
		{"datum.nil ?? 'fallback'", "fallback"},
		{"'a' in datum", true},
		{"'missing' in datum", false},
		{"[1, 2, 3][2]", 3.0},
		{"{x: 42, 'y': 7}['x']", 42.0},
		{"if(datum.a > 5, 'yes', 'no')", "yes"},
		{"if(datum.a < 5, 'yes', 'no')", "no"},
	}

	for _, tc := range cases {
		got, err := Eval(tc.src, env)
		if err != nil {
			t.Fatalf("Eval(%q) error: %v", tc.src, err)
		}
		if got != tc.want {
			t.Errorf("Eval(%q) = %#v (%T), want %#v (%T)", tc.src, got, got, tc.want, tc.want)
		}
	}
}

func TestExprBuiltins(t *testing.T) {
	t.Parallel()

	ts := time.Date(2026, time.May, 15, 14, 30, 45, 0, time.UTC)
	env := Env{
		Datum: map[string]any{
			"ts":   ts,
			"num":  1250.5,
			"str":  "  Vega-Lite 5  ",
			"nan":  math.NaN(),
			"inf":  math.Inf(1),
			"flag": true,
		},
		FormatLocale: format.PtBRFormat(),
		TimeLocale:   format.PtBRTimeFormat(),
		Location:     time.UTC,
	}

	cases := []struct {
		src  string
		want any
	}{
		{"isValid(datum.num)", true},
		{"isValid(null)", false},
		{"isValid(datum.nan)", false},
		{"isFinite(datum.num)", true},
		{"isFinite(datum.inf)", false},
		{"isNumber(datum.num)", true},
		{"isString(datum.str)", true},
		{"isBoolean(datum.flag)", true},
		{"toNumber('42.5')", 42.5},
		{"toString(123)", "123"},
		{"year(datum.ts)", 2026.0},
		{"month(datum.ts)", 4.0}, // 0-indexed May
		{"date(datum.ts)", 15.0},
		{"day(datum.ts)", 5.0}, // Friday
		{"hours(datum.ts)", 14.0},
		{"minutes(datum.ts)", 30.0},
		{"seconds(datum.ts)", 45.0},
		{"year(datetime(2026, 7, 1))", 2026.0},
		{"month(datetime(2026, 7, 1))", 7.0},
		{"timeFormat(datum.ts, '%b/%y')", "mai/26"},
		{"utcFormat(datetime(2026, 7, 1), '%b/%y')", "ago/26"},
		{"format(datum.num, '$,.2f')", "R$ 1.250,50"},
		{"format(10000, ',.0f')", "10.000"},
		{"trim(datum.str)", "Vega-Lite 5"},
		{"lower(trim(datum.str))", "vega-lite 5"},
		{"upper('abc')", "ABC"},
		{"length('olá')", 3.0},
		{"slice('abcdef', 1, 4)", "bcd"},
		{"slice('abcdef', -2)", "ef"},
		{"substring('abcdef', 4, 1)", "bcd"},
		{"indexof('banana', 'na')", 2.0},
		{"indexof('banana', 'zz')", -1.0},
		{"replace('a-b-c', /-/g, '_')", "a_b_c"},
		{"replace('a-b-c', /-/, '_')", "a_b-c"},
		{"test(/^vega/i, trim(datum.str))", true},
		{"/^vega/i.test(trim(datum.str))", true},
		{"abs(-7)", 7.0},
		{"ceil(2.1)", 3.0},
		{"floor(2.9)", 2.0},
		{"round(2.5)", 3.0},
		{"sqrt(16)", 4.0},
		{"pow(2, 10)", 1024.0},
		{"round(exp(log(10)))", 10.0},
		{"min(5, 2, 9)", 2.0},
		{"max(5, 2, 9)", 9.0},
		{"clamp(15, 0, 10)", 10.0},
		{"clamp(-3, 0, 10)", 0.0},
	}

	for _, tc := range cases {
		got, err := Eval(tc.src, env)
		if err != nil {
			t.Fatalf("Eval(%q) error: %v", tc.src, err)
		}
		if got != tc.want {
			t.Errorf("Eval(%q) = %#v (%T), want %#v (%T)", tc.src, got, got, tc.want, tc.want)
		}
	}

	// Verify toDate works on ISO strings.
	dt, err := Eval("toDate('2026-05-01')", env)
	if err != nil {
		t.Fatalf("toDate error: %v", err)
	}
	tm, ok := dt.(time.Time)
	if !ok || tm.Year() != 2026 || tm.Month() != time.May || tm.Day() != 1 {
		t.Fatalf("unexpected toDate result: %#v", dt)
	}
}

func TestExprReadOnlyAndMaxDepth(t *testing.T) {
	t.Parallel()

	// Assignment must be rejected.
	if _, err := Parse("datum.a = 5"); err == nil {
		t.Fatalf("expected error for assignment expression")
	}

	// Exceeding MaxDepth must fail cleanly without stack overflow.
	deep := strings.Repeat("(", MaxDepth+5) + "1" + strings.Repeat(")", MaxDepth+5)
	if _, err := Parse(deep); err == nil {
		t.Fatalf("expected error for expression exceeding max depth")
	}
}

func TestExprConcurrentEval(t *testing.T) {
	t.Parallel()

	prog, err := Parse("datum.v * 2 > 10 ? format(datum.v, ',.1f') : 'small'")
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	done := make(chan error, 8)
	for i := range 8 {
		go func(id int) {
			v := float64(id) * 3.5
			_, err := prog.Eval(Env{
				Datum:        map[string]any{"v": v},
				FormatLocale: format.PtBRFormat(),
			})
			done <- err
		}(i)
	}
	for range 8 {
		if err := <-done; err != nil {
			t.Fatalf("concurrent Eval error: %v", err)
		}
	}
}
