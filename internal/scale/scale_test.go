package scale

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/alexrios/vego/internal/color"
	"github.com/alexrios/vego/internal/format"
)

func almostEqual(a, b, tol float64) bool {
	return math.Abs(a-b) <= tol
}

func TestD3TicksAndNice(t *testing.T) {
	t.Parallel()

	ticks := Ticks(0, 100, 5)
	want := []float64{0, 20, 40, 60, 80, 100}
	if !slices.Equal(ticks, want) {
		t.Errorf("Ticks(0, 100, 5) = %v, want %v", ticks, want)
	}

	// Fractional ticks must have zero IEEE drift.
	frac := Ticks(0, 1, 5)
	wantFrac := []float64{0, 0.2, 0.4, 0.6, 0.8, 1}
	if !slices.Equal(frac, wantFrac) {
		t.Errorf("Ticks(0, 1, 5) = %v, want %v", frac, wantFrac)
	}

	lo, hi := NiceRange(0.201479, 0.996679, 10)
	if !almostEqual(lo, 0.2, 1e-9) || !almostEqual(hi, 1.0, 1e-9) {
		t.Errorf("NiceRange(0.201479, 0.996679, 10) = (%v, %v), want (0.2, 1.0)", lo, hi)
	}

	if step := TickStep(0, 100, 5); step != 20 {
		t.Errorf("TickStep(0, 100, 5) = %v, want 20", step)
	}
}

func TestContinuousScales(t *testing.T) {
	t.Parallel()

	// Linear with Zero, Nice, Clamp, Reverse, Invert.
	lin, err := NewContinuous(ContinuousOptions{
		Type:   TypeLinear,
		Domain: []float64{10000, 11300},
		Range:  []float64{400, 0},
		Zero:   true,
		Nice:   true,
		Clamp:  true,
	})
	if err != nil {
		t.Fatalf("NewContinuous linear: %v", err)
	}
	dom := lin.Domain()
	if dom[0] != 0 || dom[1] != 12000 {
		t.Errorf("linear domain = %v, want [0 12000]", dom)
	}
	if got := lin.Scale(6000); !almostEqual(got, 200, 1e-9) {
		t.Errorf("lin.Scale(6000) = %v, want 200", got)
	}
	if got := lin.Scale(20000); !almostEqual(got, 0, 1e-9) {
		t.Errorf("clamped lin.Scale(20000) = %v, want 0", got)
	}
	if inv := lin.Invert(200); !almostEqual(inv, 6000, 1e-9) {
		t.Errorf("lin.Invert(200) = %v, want 6000", inv)
	}

	// Pt-BR tick formatting.
	tf := lin.TickFormat(6, ",.0f", format.PtBRFormat())
	if got := tf(10000); got != "10.000" {
		t.Errorf("TickFormat(10000) = %q, want 10.000", got)
	}

	// Diverging scale with DomainMid.
	mid := 0.0
	div, err := NewContinuous(ContinuousOptions{
		Type:       TypeLinear,
		Domain:     []float64{-20, 80},
		DomainMid:  &mid,
		ColorRange: []string{"#ff0000", "#ffffff", "#0000ff"},
		ColorSpace: color.SpaceRGB,
		Clamp:      true,
	})
	if err != nil {
		t.Fatalf("NewContinuous diverging: %v", err)
	}
	if c := div.Color(0); c != color.MustParse("#ffffff") {
		t.Errorf("diverging Color(0) = %s, want #ffffff", c.FormatHex())
	}
	if c := div.Color(-20); c != color.MustParse("#ff0000") {
		t.Errorf("diverging Color(-20) = %s, want #ff0000", c.FormatHex())
	}
	if c := div.Color(80); c != color.MustParse("#0000ff") {
		t.Errorf("diverging Color(80) = %s, want #0000ff", c.FormatHex())
	}

	// Log scale.
	logS, err := NewContinuous(ContinuousOptions{
		Type:   TypeLog,
		Base:   10,
		Domain: []float64{1, 1000},
		Range:  []float64{0, 300},
	})
	if err != nil {
		t.Fatalf("NewContinuous log: %v", err)
	}
	if got := logS.Scale(10); !almostEqual(got, 100, 1e-9) {
		t.Errorf("log.Scale(10) = %v, want 100", got)
	}
	if inv := logS.Invert(200); !almostEqual(inv, 100, 1e-9) {
		t.Errorf("log.Invert(200) = %v, want 100", inv)
	}

	// Sqrt & Pow & Symlog round-trip Invert.
	for _, opts := range []ContinuousOptions{
		{Type: TypeSqrt, Domain: []float64{0, 100}, Range: []float64{0, 100}},
		{Type: TypePow, Exponent: 2, Domain: []float64{0, 10}, Range: []float64{0, 100}},
		{Type: TypeSymlog, Constant: 1, Domain: []float64{-100, 100}, Range: []float64{0, 200}},
	} {
		sc, err := NewContinuous(opts)
		if err != nil {
			t.Fatalf("NewContinuous(%s): %v", opts.Type, err)
		}
		for _, v := range []float64{0, 5, 10} {
			y := sc.Scale(v)
			back := sc.Invert(y)
			if !almostEqual(back, v, 1e-6) {
				t.Errorf("%s round-trip(%v) -> %v -> %v", opts.Type, v, y, back)
			}
		}
	}
}

func TestTimeAndUTCScales(t *testing.T) {
	t.Parallel()

	d0 := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	d1 := time.Date(2026, time.July, 1, 0, 0, 0, 0, time.UTC)

	ts, err := NewTime(TimeOptions{
		UTC:    true,
		Domain: [2]time.Time{d0, d1},
		Range:  [2]float64{0, 600},
	})
	if err != nil {
		t.Fatalf("NewTime: %v", err)
	}

	ticks := ts.Ticks(6)
	if len(ticks) < 5 || len(ticks) > 8 {
		t.Errorf("expected ~6 monthly ticks, got %d: %v", len(ticks), ticks)
	}
	for _, tk := range ticks {
		if tk.Day() != 1 || tk.Hour() != 0 {
			t.Errorf("expected month-aligned tick, got %v", tk)
		}
	}

	mid := time.Date(2026, time.April, 2, 0, 0, 0, 0, time.UTC)
	px := ts.Scale(mid)
	inv := ts.Invert(px)
	if math.Abs(inv.Sub(mid).Seconds()) > 1 {
		t.Errorf("time Invert mismatch: got %v, want %v", inv, mid)
	}

	tf := ts.TickFormat("%b/%y", format.PtBRTimeFormat())
	if got := tf(time.Date(2026, time.May, 1, 0, 0, 0, 0, time.UTC)); got != "mai/26" {
		t.Errorf("Time TickFormat = %q, want mai/26", got)
	}
}

func TestBandPointOrdinalAndDiscretizing(t *testing.T) {
	t.Parallel()

	pIn := 0.2
	pOut := 0.1
	band := NewBand(BandOptions{
		Domain:       []string{"A", "B", "C", "D"},
		Range:        [2]float64{0, 400},
		PaddingInner: &pIn,
		PaddingOuter: &pOut,
	})
	// denom = 4 - 0.2 + 0.2 = 4.0 -> step = 100, bandwidth = 80, start = 10
	if !almostEqual(band.Step(), 100, 1e-9) || !almostEqual(band.Bandwidth(), 80, 1e-9) {
		t.Errorf("band step=%v bandwidth=%v, want 100, 80", band.Step(), band.Bandwidth())
	}
	posA, ok := band.Scale("A")
	if !ok || !almostEqual(posA, 10, 1e-9) {
		t.Errorf("band.Scale(A) = (%v, %v), want (10, true)", posA, ok)
	}
	if _, ok := band.Scale("missing"); ok {
		t.Errorf("expected ok=false for unknown band key")
	}

	// Point scale.
	pad := 0.5
	pt := NewBand(BandOptions{
		Point:   true,
		Domain:  []string{"X", "Y", "Z"},
		Range:   [2]float64{0, 300},
		Padding: &pad,
	})
	if pt.Bandwidth() != 0 {
		t.Errorf("point bandwidth = %v, want 0", pt.Bandwidth())
	}
	// denom = 3 - 1 + 2*0.5 = 3 -> step = 100, start = 50 -> 50, 150, 250
	px, _ := pt.Scale("X")
	pz, _ := pt.Scale("Z")
	if !almostEqual(px, 50, 1e-9) || !almostEqual(pz, 250, 1e-9) {
		t.Errorf("point X=%v Z=%v, want 50, 250", px, pz)
	}

	// Ordinal scale with cyclic colors.
	ord, err := NewOrdinal(OrdinalOptions{
		Domain:     []string{"a", "b", "c"},
		ColorRange: []string{"#ff0000", "#0000ff"},
	})
	if err != nil {
		t.Fatalf("NewOrdinal: %v", err)
	}
	if c := ord.Color("c"); c != color.MustParse("#ff0000") {
		t.Errorf("ordinal cyclic Color(c) = %s, want #ff0000", c.FormatHex())
	}

	// Quantize.
	qz, err := NewQuantize(QuantizeOptions{
		Domain: [2]float64{0, 100},
		Range:  []any{"low", "mid", "high"},
	})
	if err != nil {
		t.Fatalf("NewQuantize: %v", err)
	}
	if qz.Value(10) != "low" || qz.Value(50) != "mid" || qz.Value(90) != "high" {
		t.Errorf("unexpected quantize values: %v, %v, %v", qz.Value(10), qz.Value(50), qz.Value(90))
	}

	// Quantile.
	ql, err := NewQuantile(QuantileOptions{
		Domain: []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10},
		Range:  []any{"Q1", "Q2", "Q3", "Q4"},
	})
	if err != nil {
		t.Fatalf("NewQuantile: %v", err)
	}
	if ql.Value(1) != "Q1" || ql.Value(10) != "Q4" {
		t.Errorf("unexpected quantile values: %v, %v", ql.Value(1), ql.Value(10))
	}

	// Threshold.
	th, err := NewThreshold(ThresholdOptions{
		Domain:     []float64{0, 10},
		ColorRange: []string{"#ff0000", "#cccccc", "#00ff00"},
	})
	if err != nil {
		t.Fatalf("NewThreshold: %v", err)
	}
	if th.Color(-5) != color.MustParse("#ff0000") || th.Color(5) != color.MustParse("#cccccc") || th.Color(15) != color.MustParse("#00ff00") {
		t.Errorf("unexpected threshold colors")
	}
}
