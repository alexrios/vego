package transform

import (
	"math"
	"testing"
	"time"

	"github.com/alexrios/vego/internal/data"
)

func almostEqual(a, b, tol float64) bool {
	return math.Abs(a-b) <= tol
}

func boolPtr(b bool) *bool { return &b }
func intPtr(i int) *int    { return &i }

func TestFilterExpressionAndPredicates(t *testing.T) {
	tbl := data.Table{
		{"name": "a", "x": 10.0, "cat": "red", "outlier": true},
		{"name": "b", "x": 20.0, "cat": "blue", "outlier": false},
		{"name": "c", "x": 30.0, "cat": "green", "outlier": true},
		{"name": "d", "x": nil, "cat": "red", "outlier": false},
	}

	// Expression filter.
	res, err := (Filter{Expr: "datum.outlier == true && datum.x > 15"}).Apply(tbl)
	if err != nil {
		t.Fatalf("Filter expr error: %v", err)
	}
	if len(res) != 1 || res[0]["name"] != "c" {
		t.Fatalf("Filter expr got %+v, want [c]", res)
	}

	// Equal / OneOf / Range / Valid / And / Or / Not.
	res, err = (Filter{Predicate: &Predicate{
		And: []Predicate{
			{Field: "x", Valid: boolPtr(true)},
			{Field: "x", HasRange: true, Range: [2]any{10.0, 25.0}},
			{Not: &Predicate{Field: "cat", HasEqual: true, Equal: "blue"}},
		},
	}}).Apply(tbl)
	if err != nil {
		t.Fatalf("Filter predicate error: %v", err)
	}
	if len(res) != 1 || res[0]["name"] != "a" {
		t.Fatalf("Filter predicate got %+v, want [a]", res)
	}

	// LT / LTE / GT / GTE / OneOf / Or.
	res, err = (Filter{Predicate: &Predicate{
		Or: []Predicate{
			{Field: "x", HasLT: true, LT: 15.0},
			{Field: "cat", HasOneOf: true, OneOf: []any{"green"}},
		},
	}}).Apply(tbl)
	if err != nil {
		t.Fatalf("Filter Or error: %v", err)
	}
	if len(res) != 2 || res[0]["name"] != "a" || res[1]["name"] != "c" {
		t.Fatalf("Filter Or got %+v, want [a, c]", res)
	}

	// GTE + LTE.
	res, err = (Filter{Predicate: &Predicate{
		Field:  "x",
		HasGTE: true, GTE: 20.0,
		HasLTE: true, LTE: 30.0,
	}}).Apply(tbl)
	if err != nil || len(res) != 2 {
		t.Fatalf("Filter GTE/LTE got %+v err=%v", res, err)
	}

	// GT.
	res, err = (Filter{Predicate: &Predicate{Field: "x", HasGT: true, GT: 20.0}}).Apply(tbl)
	if err != nil || len(res) != 1 || res[0]["name"] != "c" {
		t.Fatalf("Filter GT got %+v err=%v", res, err)
	}

	// TimeUnit predicate with DateTime object.
	tTbl := data.Table{
		{"d": time.Date(2026, 3, 15, 0, 0, 0, 0, time.Local)},
		{"d": time.Date(2026, 5, 2, 0, 0, 0, 0, time.Local)},
	}
	res, err = (Filter{Predicate: &Predicate{
		Field:    "d",
		TimeUnit: "yearmonth",
		HasEqual: true,
		Equal:    map[string]any{"year": 2026.0, "month": 5.0},
	}}).Apply(tTbl)
	if err != nil || len(res) != 1 {
		t.Fatalf("Filter timeUnit got %+v err=%v", res, err)
	}
}

func TestCalculateAndImmutability(t *testing.T) {
	orig := data.Table{
		{"a": 3.0, "b": 4.0},
		{"a": 5.0, "b": 12.0},
	}
	res, err := (Calculate{Expr: "sqrt(datum.a * datum.a + datum.b * datum.b)", As: "hyp"}).Apply(orig)
	if err != nil {
		t.Fatalf("Calculate error: %v", err)
	}
	if len(res) != 2 || !almostEqual(res[0]["hyp"].(float64), 5, 1e-9) || !almostEqual(res[1]["hyp"].(float64), 13, 1e-9) {
		t.Fatalf("Calculate got %+v", res)
	}
	if orig[0].Has("hyp") {
		t.Fatalf("Calculate mutated input table")
	}
}

func TestTimeUnitTransform(t *testing.T) {
	tbl := data.Table{
		{"d": time.Date(2026, 3, 18, 10, 0, 0, 0, time.Local)},
		{"d": time.Date(2026, 8, 25, 15, 0, 0, 0, time.Local)},
	}
	res, err := (TimeUnit{Field: "d", Unit: "yearmonth", As: []string{"ym", "ym_end"}}).Apply(tbl)
	if err != nil {
		t.Fatalf("TimeUnit error: %v", err)
	}
	s0, _ := res[0].Time("ym")
	e0, _ := res[0].Time("ym_end")
	if s0.Month() != time.March || s0.Day() != 1 || e0.Month() != time.April || e0.Day() != 1 {
		t.Fatalf("unexpected yearmonth bucket: [%v, %v]", s0, e0)
	}
}

func TestBinNiceAndCap(t *testing.T) {
	tbl := data.Table{
		{"v": 2.0}, {"v": 15.0}, {"v": 37.0}, {"v": 94.0},
	}
	res, spec, err := (Bin{
		Field:     "v",
		As:        []string{"b0", "b1"},
		BinParams: BinParams{MaxBins: 10},
	}).ApplyWithSpec(tbl)
	if err != nil {
		t.Fatalf("Bin error: %v", err)
	}
	if spec.Start != 0 || spec.Stop != 100 || spec.Step != 10 {
		t.Fatalf("BinSpec = %+v, want {Start:0 Stop:100 Step:10}", spec)
	}
	if res[1]["b0"] != 10.0 || res[1]["b1"] != 20.0 {
		t.Fatalf("row 1 bin = [%v, %v], want [10, 20]", res[1]["b0"], res[1]["b1"])
	}

	// Exact upper boundary v == Stop snaps into last bin [90, 100], matching Vega.
	sEnd, eEnd := spec.BinFor(100)
	if sEnd != 90 || eEnd != 100 {
		t.Fatalf("BinFor(100) = [%v, %v], want [90, 100]", sEnd, eEnd)
	}

	// Fractional step 0.1 must not drift 0.3 into [0.2, 0.3].
	fracSpec := BinSpec{Start: 0, Stop: 1, Step: 0.1}
	fs, fe := fracSpec.BinFor(0.3)
	if !almostEqual(fs, 0.3, 1e-12) || !almostEqual(fe, 0.4, 1e-12) {
		t.Fatalf("BinFor(0.3) = [%v, %v], want [0.3, 0.4]", fs, fe)
	}

	// Hard cap at 10,000 bins even for extreme extent + tiny explicit step.
	capped := ComputeBins([2]float64{0, 1e9}, BinParams{Step: 1})
	if capped.Count() > MaxBinsCap {
		t.Fatalf("bin count %d exceeded MaxBinsCap %d", capped.Count(), MaxBinsCap)
	}
}

func TestAggregateAllOpsAndJoinAggregate(t *testing.T) {
	tbl := data.Table{
		{"g": "A", "v": 10.0, "label": "x1"},
		{"g": "A", "v": 20.0, "label": "x2"},
		{"g": "A", "v": 30.0, "label": "x3"},
		{"g": "A", "v": 40.0, "label": "x4"},
		{"g": "A", "v": nil, "label": "x5"},
		{"g": "B", "v": 5.0, "label": "y1"},
		{"g": "B", "v": 5.0, "label": "y2"},
	}

	agg := Aggregate{
		GroupBy: []string{"g"},
		Ops: []AggOp{
			{Op: "count", As: "cnt"},
			{Op: "valid", Field: "v", As: "val"},
			{Op: "missing", Field: "v", As: "miss"},
			{Op: "distinct", Field: "v", As: "dist"},
			{Op: "sum", Field: "v", As: "s"},
			{Op: "mean", Field: "v", As: "m"},
			{Op: "average", Field: "v", As: "avg"},
			{Op: "median", Field: "v", As: "med"},
			{Op: "min", Field: "v", As: "mn"},
			{Op: "max", Field: "v", As: "mx"},
			{Op: "q1", Field: "v", As: "q1"},
			{Op: "q3", Field: "v", As: "q3"},
			{Op: "variance", Field: "v", As: "var"},
			{Op: "variancep", Field: "v", As: "varp"},
			{Op: "stdev", Field: "v", As: "sd"},
			{Op: "stdevp", Field: "v", As: "sdp"},
			{Op: "argmin", Field: "v", As: "amin"},
			{Op: "argmax", Field: "v", As: "amax"},
		},
	}

	res, err := agg.Apply(tbl)
	if err != nil {
		t.Fatalf("Aggregate error: %v", err)
	}
	if len(res) != 2 || res[0]["g"] != "A" || res[1]["g"] != "B" {
		t.Fatalf("unexpected groups: %+v", res)
	}

	a := res[0]
	if a["cnt"] != 5.0 || a["val"] != 4.0 || a["miss"] != 1.0 || a["dist"] != 4.0 {
		t.Fatalf("counts mismatch: %+v", a)
	}
	if a["s"] != 100.0 || a["m"] != 25.0 || a["avg"] != 25.0 || a["med"] != 25.0 {
		t.Fatalf("central tendency mismatch: %+v", a)
	}
	if a["mn"] != 10.0 || a["mx"] != 40.0 || !almostEqual(a["q1"].(float64), 17.5, 1e-9) || !almostEqual(a["q3"].(float64), 32.5, 1e-9) {
		t.Fatalf("min/max/quartiles mismatch: %+v", a)
	}
	// Sample variance of [10,20,30,40] = 500/3, population = 500/4 = 125.
	if !almostEqual(a["var"].(float64), 500.0/3.0, 1e-9) || !almostEqual(a["varp"].(float64), 125.0, 1e-9) {
		t.Fatalf("variance mismatch: var=%v varp=%v", a["var"], a["varp"])
	}
	if !almostEqual(a["sd"].(float64), math.Sqrt(500.0/3.0), 1e-9) || !almostEqual(a["sdp"].(float64), math.Sqrt(125.0), 1e-9) {
		t.Fatalf("stdev mismatch: sd=%v sdp=%v", a["sd"], a["sdp"])
	}
	if aminRow, ok := a["amin"].(data.Row); !ok || aminRow["label"] != "x1" {
		t.Fatalf("argmin = %+v, want x1", a["amin"])
	}
	if amaxRow, ok := a["amax"].(data.Row); !ok || amaxRow["label"] != "x4" {
		t.Fatalf("argmax = %+v, want x4", a["amax"])
	}
	if res[1]["dist"] != 1.0 {
		t.Fatalf("group B distinct = %v, want 1", res[1]["dist"])
	}

	// JoinAggregate preserves row count and attaches group sums.
	ja, err := (JoinAggregate{
		GroupBy: []string{"g"},
		Ops:     []AggOp{{Op: "sum", Field: "v", As: "group_sum"}},
	}).Apply(tbl)
	if err != nil {
		t.Fatalf("JoinAggregate error: %v", err)
	}
	if len(ja) != len(tbl) || ja[0]["group_sum"] != 100.0 || ja[5]["group_sum"] != 10.0 {
		t.Fatalf("JoinAggregate mismatch: %+v", ja)
	}
}

func TestStackZeroDivergingNormalizeCenter(t *testing.T) {
	// Diverging positive + negative stack with offset="zero".
	tbl := data.Table{
		{"x": "Q1", "s": "pos1", "v": 10.0},
		{"x": "Q1", "s": "pos2", "v": 20.0},
		{"x": "Q1", "s": "neg1", "v": -5.0},
		{"x": "Q1", "s": "neg2", "v": -15.0},
	}
	res, err := (Stack{Field: "v", GroupBy: []string{"x"}, Offset: "zero", As: [2]string{"y0", "y1"}}).Apply(tbl)
	if err != nil {
		t.Fatalf("Stack zero error: %v", err)
	}
	if res[0]["y0"] != 0.0 || res[0]["y1"] != 10.0 || res[1]["y0"] != 10.0 || res[1]["y1"] != 30.0 {
		t.Fatalf("positive stack wrong: %+v", res[:2])
	}
	if res[2]["y0"] != 0.0 || res[2]["y1"] != -5.0 || res[3]["y0"] != -5.0 || res[3]["y1"] != -20.0 {
		t.Fatalf("negative diverging stack wrong: %+v", res[2:])
	}

	// Normalize 100%.
	normTbl := data.Table{
		{"x": "A", "v": 25.0},
		{"x": "A", "v": 75.0},
		{"x": "B", "v": 0.0},
	}
	nRes, err := (Stack{Field: "v", GroupBy: []string{"x"}, Offset: "normalize", As: [2]string{"y0", "y1"}}).Apply(normTbl)
	if err != nil {
		t.Fatalf("Stack normalize error: %v", err)
	}
	if !almostEqual(nRes[0]["y1"].(float64), 0.25, 1e-9) || !almostEqual(nRes[1]["y1"].(float64), 1.0, 1e-9) {
		t.Fatalf("normalize wrong: %+v", nRes)
	}
	if nRes[2]["y0"] != 0.0 || nRes[2]["y1"] != 0.0 {
		t.Fatalf("zero-sum normalize should be [0,0], got %+v", nRes[2])
	}

	// Center silhouette.
	cTbl := data.Table{
		{"x": "A", "v": 100.0},
		{"x": "B", "v": 40.0},
	}
	cRes, err := (Stack{Field: "v", GroupBy: []string{"x"}, Offset: "center", As: [2]string{"y0", "y1"}}).Apply(cTbl)
	if err != nil {
		t.Fatalf("Stack center error: %v", err)
	}
	if cRes[0]["y0"] != 0.0 || cRes[0]["y1"] != 100.0 || cRes[1]["y0"] != 30.0 || cRes[1]["y1"] != 70.0 {
		t.Fatalf("center stack wrong: %+v", cRes)
	}
}

func TestSortAndSortDomain(t *testing.T) {
	tbl := data.Table{
		{"cat": "Beta", "val": 30.0},
		{"cat": "Alpha", "val": 10.0},
		{"cat": "Gamma", "val": 20.0},
	}

	// Encoding sort "-x".
	dom := SortDomain(tbl, "cat", DomainSort{Encoding: "-x", EncodingField: "val"})
	want := []string{"Beta", "Gamma", "Alpha"}
	for i, w := range want {
		if dom[i] != w {
			t.Fatalf("SortDomain(-x) = %v, want %v", dom, want)
		}
	}

	// Explicit domain order.
	expDom := SortDomain(tbl, "cat", DomainSort{Explicit: []any{"Gamma", "Alpha", "Beta"}})
	if expDom[0] != "Gamma" || expDom[1] != "Alpha" || expDom[2] != "Beta" {
		t.Fatalf("explicit domain = %v", expDom)
	}

	// Table sort descending.
	sorted, err := (Sort{Fields: []SortField{{Field: "val", Order: "descending"}}}).Apply(tbl)
	if err != nil || sorted[0]["cat"] != "Beta" || sorted[2]["cat"] != "Alpha" {
		t.Fatalf("Sort descending = %+v err=%v", sorted, err)
	}
}

func TestReshapeTransforms(t *testing.T) {
	// Fold.
	wide := data.Table{{"id": 1, "a": 10.0, "b": 20.0}}
	folded, err := (Fold{Fields: []string{"a", "b"}, As: [2]string{"k", "v"}}).Apply(wide)
	if err != nil || len(folded) != 2 || folded[0]["k"] != "a" || folded[1]["v"] != 20.0 {
		t.Fatalf("Fold got %+v err=%v", folded, err)
	}

	// Flatten.
	nested := data.Table{{"id": 1, "xs": []any{1.0, 2.0}, "ys": []any{"p", "q", "r"}}}
	flat, err := (Flatten{Fields: []string{"xs", "ys"}, As: []string{"x", "y"}}).Apply(nested)
	if err != nil || len(flat) != 3 || flat[2]["x"] != nil || flat[2]["y"] != "r" {
		t.Fatalf("Flatten got %+v err=%v", flat, err)
	}

	// Pivot.
	long := data.Table{
		{"yr": 2025, "q": "Q1", "rev": 100.0},
		{"yr": 2025, "q": "Q2", "rev": 150.0},
		{"yr": 2026, "q": "Q1", "rev": 120.0},
	}
	piv, err := (Pivot{Pivot: "q", Value: "rev", GroupBy: []string{"yr"}}).Apply(long)
	if err != nil || len(piv) != 2 || piv[0]["Q1"] != 100.0 || piv[0]["Q2"] != 150.0 || piv[1]["Q1"] != 120.0 {
		t.Fatalf("Pivot got %+v err=%v", piv, err)
	}

	// Impute.
	sparse := data.Table{
		{"g": "A", "k": 1.0, "v": 10.0},
		{"g": "A", "k": 2.0, "v": 20.0},
		{"g": "B", "k": 1.0, "v": 30.0},
	}
	imp, err := (Impute{Impute: "v", Key: "k", GroupBy: []string{"g"}, Method: "value", Value: 0.0}).Apply(sparse)
	if err != nil || len(imp) != 4 || imp[3]["g"] != "B" || imp[3]["k"] != 2.0 || imp[3]["v"] != 0.0 {
		t.Fatalf("Impute got %+v err=%v", imp, err)
	}

	// Lookup.
	sec := data.Table{{"code": "SP", "pop": 44.0}, {"code": "RJ", "pop": 16.0}}
	prim := data.Table{{"uf": "SP"}, {"uf": "MG"}}
	joined, err := (Lookup{Lookup: "uf", FromTable: sec, FromKey: "code", Fields: []string{"pop"}, As: []string{"population"}, Default: -1.0}).Apply(prim)
	if err != nil || joined[0]["population"] != 44.0 || joined[1]["population"] != -1.0 {
		t.Fatalf("Lookup got %+v err=%v", joined, err)
	}
}

func TestDensityKDE(t *testing.T) {
	tbl := make(data.Table, 0, 20)
	for i := range 20 {
		tbl = append(tbl, data.Row{"v": float64(40 + i*2)})
	}
	// Uniform grid over wide extent to verify PDF integral ~ 1.
	res, err := (Density{
		Field:     "v",
		Bandwidth: 5,
		Extent:    [2]float64{0, 120},
		HasExtent: true,
		Steps:     240,
	}).Apply(tbl)
	if err != nil {
		t.Fatalf("Density error: %v", err)
	}
	if len(res) != 241 {
		t.Fatalf("Density steps got %d rows, want 241", len(res))
	}
	// Trapezoidal integral should be very close to 1.0.
	var area float64
	for i := 1; i < len(res); i++ {
		x0 := res[i-1]["value"].(float64)
		x1 := res[i]["value"].(float64)
		y0 := res[i-1]["density"].(float64)
		y1 := res[i]["density"].(float64)
		area += 0.5 * (y0 + y1) * (x1 - x0)
	}
	if !almostEqual(area, 1.0, 0.01) {
		t.Fatalf("KDE integral = %v, want ~1.0", area)
	}

	// Auto Silverman bandwidth.
	autoRes, err := (Density{Field: "v"}).Apply(tbl)
	if err != nil || len(autoRes) < 25 {
		t.Fatalf("Density auto failed: len=%d err=%v", len(autoRes), err)
	}
}

func TestRegressionAllMethods(t *testing.T) {
	// Linear: y = 3 + 2x.
	linTbl := data.Table{
		{"x": 1.0, "y": 5.0}, {"x": 2.0, "y": 7.0}, {"x": 4.0, "y": 11.0}, {"x": 5.0, "y": 13.0},
	}
	pRes, err := (Regression{On: "x", Field: "y", Method: "linear", Params: true}).Apply(linTbl)
	if err != nil || len(pRes) != 1 {
		t.Fatalf("linear params error: %v", err)
	}
	coef := pRes[0]["coef"].([]float64)
	if !almostEqual(coef[0], 3, 1e-6) || !almostEqual(coef[1], 2, 1e-6) || !almostEqual(pRes[0]["rSquared"].(float64), 1.0, 1e-6) {
		t.Fatalf("linear coef=%v r2=%v", coef, pRes[0]["rSquared"])
	}

	// Line endpoints.
	lineRes, err := (Regression{On: "x", Field: "y", Method: "linear"}).Apply(linTbl)
	if err != nil || len(lineRes) != 2 || !almostEqual(lineRes[0]["y"].(float64), 5, 1e-6) || !almostEqual(lineRes[1]["y"].(float64), 13, 1e-6) {
		t.Fatalf("linear line = %+v err=%v", lineRes, err)
	}

	// Log: y = 2 + 3*ln(x).
	logTbl := make(data.Table, 0, 10)
	for i := 1; i <= 10; i++ {
		x := float64(i)
		logTbl = append(logTbl, data.Row{"x": x, "y": 2 + 3*math.Log(x)})
	}
	logP, err := (Regression{On: "x", Field: "y", Method: "log", Params: true}).Apply(logTbl)
	if err != nil || !almostEqual(logP[0]["rSquared"].(float64), 1.0, 1e-6) {
		t.Fatalf("log regression failed: %+v err=%v", logP, err)
	}

	// Exp: y = 2 * exp(0.5 * x).
	expTbl := make(data.Table, 0, 8)
	for i := 1; i <= 8; i++ {
		x := float64(i)
		expTbl = append(expTbl, data.Row{"x": x, "y": 2 * math.Exp(0.5*x)})
	}
	expP, err := (Regression{On: "x", Field: "y", Method: "exp", Params: true}).Apply(expTbl)
	if err != nil || !almostEqual(expP[0]["rSquared"].(float64), 1.0, 1e-5) {
		t.Fatalf("exp regression failed: %+v err=%v", expP, err)
	}

	// Pow: y = 3 * x^1.5.
	powTbl := make(data.Table, 0, 8)
	for i := 1; i <= 8; i++ {
		x := float64(i)
		powTbl = append(powTbl, data.Row{"x": x, "y": 3 * math.Pow(x, 1.5)})
	}
	powP, err := (Regression{On: "x", Field: "y", Method: "pow", Params: true}).Apply(powTbl)
	if err != nil || !almostEqual(powP[0]["rSquared"].(float64), 1.0, 1e-6) {
		t.Fatalf("pow regression failed: %+v err=%v", powP, err)
	}

	// Quad: y = 1 - 2x + 0.5x^2.
	quadTbl := make(data.Table, 0, 10)
	for i := -4; i <= 5; i++ {
		x := float64(i)
		quadTbl = append(quadTbl, data.Row{"x": x, "y": 1 - 2*x + 0.5*x*x})
	}
	quadP, err := (Regression{On: "x", Field: "y", Method: "quad", Params: true}).Apply(quadTbl)
	if err != nil || !almostEqual(quadP[0]["rSquared"].(float64), 1.0, 1e-6) {
		t.Fatalf("quad regression failed: %+v err=%v", quadP, err)
	}

	// Poly order 3: y = 2 + x - 0.5x^2 + 0.25x^3.
	polyTbl := make(data.Table, 0, 12)
	for i := -5; i <= 6; i++ {
		x := float64(i)
		polyTbl = append(polyTbl, data.Row{"x": x, "y": 2 + x - 0.5*x*x + 0.25*x*x*x})
	}
	polyP, err := (Regression{On: "x", Field: "y", Method: "poly", Order: 3, Params: true}).Apply(polyTbl)
	if err != nil || !almostEqual(polyP[0]["rSquared"].(float64), 1.0, 1e-6) {
		t.Fatalf("poly regression failed: %+v err=%v", polyP, err)
	}
	pCoef := polyP[0]["coef"].([]float64)
	if !almostEqual(pCoef[0], 2, 1e-5) || !almostEqual(pCoef[1], 1, 1e-5) || !almostEqual(pCoef[2], -0.5, 1e-5) || !almostEqual(pCoef[3], 0.25, 1e-5) {
		t.Fatalf("poly coef = %v, want [2, 1, -0.5, 0.25]", pCoef)
	}
}

func TestLoessAndQuantile(t *testing.T) {
	tbl := make(data.Table, 0, 15)
	for i := range 15 {
		x := float64(i)
		tbl = append(tbl, data.Row{"x": x, "y": 2*x + 1})
	}
	lRes, err := (Loess{On: "x", Field: "y", Bandwidth: 0.5}).Apply(tbl)
	if err != nil || len(lRes) != 15 {
		t.Fatalf("Loess got len=%d err=%v", len(lRes), err)
	}
	if !almostEqual(lRes[7]["y"].(float64), 15.0, 1e-6) {
		t.Fatalf("Loess midpoint = %v, want 15", lRes[7]["y"])
	}

	qRes, err := (Quantile{Field: "x", Probs: []float64{0, 0.5, 1}}).Apply(tbl)
	if err != nil || len(qRes) != 3 || qRes[0]["value"] != 0.0 || qRes[1]["value"] != 7.0 || qRes[2]["value"] != 14.0 {
		t.Fatalf("Quantile got %+v err=%v", qRes, err)
	}
}

func TestWindowAllOps(t *testing.T) {
	tbl := data.Table{
		{"g": "A", "v": 10.0},
		{"g": "A", "v": 20.0},
		{"g": "A", "v": 20.0},
		{"g": "A", "v": 40.0},
	}

	res, err := (Window{
		GroupBy: []string{"g"},
		Sort:    []SortField{{Field: "v", Order: "ascending"}},
		Ops: []WindowOp{
			{Op: "row_number", As: "rn"},
			{Op: "rank", As: "rk"},
			{Op: "dense_rank", As: "dr"},
			{Op: "percent_rank", As: "pr"},
			{Op: "cume_dist", As: "cd"},
			{Op: "sum", Field: "v", As: "cum_sum"},
			{Op: "mean", Field: "v", As: "cum_mean"},
			{Op: "min", Field: "v", As: "cum_min"},
			{Op: "max", Field: "v", As: "cum_max"},
			{Op: "lag", Field: "v", Param: 1, As: "prev_v"},
			{Op: "lead", Field: "v", Param: 1, As: "next_v"},
			{Op: "first_value", Field: "v", As: "first_v"},
			{Op: "last_value", Field: "v", As: "last_v"},
		},
	}).Apply(tbl)
	if err != nil {
		t.Fatalf("Window error: %v", err)
	}

	// Row 0: v=10
	if res[0]["rn"] != 1.0 || res[0]["rk"] != 1.0 || res[0]["dr"] != 1.0 || res[0]["prev_v"] != nil || res[0]["next_v"] != 20.0 {
		t.Fatalf("row 0 mismatch: %+v", res[0])
	}
	// Rows 1 & 2 are peers (v=20): rank=2, dense_rank=2, cume_dist=3/4=0.75, cum_sum (with peers)=50.
	if res[1]["rk"] != 2.0 || res[2]["rk"] != 2.0 || res[2]["dr"] != 2.0 || !almostEqual(res[1]["cd"].(float64), 0.75, 1e-9) {
		t.Fatalf("peer rows mismatch: r1=%+v r2=%+v", res[1], res[2])
	}
	if res[1]["cum_sum"] != 50.0 || res[2]["cum_sum"] != 50.0 {
		t.Fatalf("peer cum_sum = (%v, %v), want (50, 50)", res[1]["cum_sum"], res[2]["cum_sum"])
	}
	// Row 3: v=40 -> rank=4, dense_rank=3, percent_rank=1.0, cume_dist=1.0, first=10, last=40.
	if res[3]["rk"] != 4.0 || res[3]["dr"] != 3.0 || res[3]["pr"] != 1.0 || res[3]["cd"] != 1.0 || res[3]["first_v"] != 10.0 || res[3]["last_v"] != 40.0 || res[3]["next_v"] != nil {
		t.Fatalf("row 3 mismatch: %+v", res[3])
	}

	// Explicit sliding frame [-1, 1] with IgnorePeers=true.
	res2, err := (Window{
		Sort:        []SortField{{Field: "v", Order: "ascending"}},
		Frame:       [2]*int{intPtr(-1), intPtr(1)},
		HasFrame:    true,
		IgnorePeers: true,
		Ops:         []WindowOp{{Op: "sum", Field: "v", As: "win3"}},
	}).Apply(tbl)
	if err != nil {
		t.Fatalf("Window sliding frame error: %v", err)
	}
	if res2[0]["win3"] != 30.0 || res2[1]["win3"] != 50.0 || res2[2]["win3"] != 80.0 || res2[3]["win3"] != 60.0 {
		t.Fatalf("sliding frame sums wrong: %+v", res2)
	}
}

func TestPipelineAndConcurrentSafety(t *testing.T) {
	base := data.Table{
		{"g": "A", "x": 1.0, "y": 10.0},
		{"g": "A", "x": 2.0, "y": 20.0},
		{"g": "B", "x": 1.0, "y": 5.0},
		{"g": "B", "x": 2.0, "y": 15.0},
		{"g": "C", "x": 1.0, "y": -5.0},
	}

	errs := make(chan error, 8)
	for range 8 {
		go func() {
			out, err := Run(base,
				Filter{Expr: "datum.y > 0"},
				Calculate{Expr: "datum.y * 2", As: "y2"},
				Aggregate{GroupBy: []string{"g"}, Ops: []AggOp{{Op: "sum", Field: "y2", As: "total"}}},
				Sort{Fields: []SortField{{Field: "total", Order: "descending"}}},
			)
			if err != nil {
				errs <- err
				return
			}
			if len(out) != 2 || out[0]["g"] != "A" || out[0]["total"] != 60.0 || out[1]["g"] != "B" || out[1]["total"] != 40.0 {
				errs <- errUnexpected
				return
			}
			errs <- nil
		}()
	}
	for range 8 {
		if err := <-errs; err != nil {
			t.Fatalf("concurrent pipeline failed: %v", err)
		}
	}
}

var errUnexpected = &unexpectedErr{}

type unexpectedErr struct{}

func (*unexpectedErr) Error() string { return "unexpected pipeline result" }
