package transform

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/alexrios/vego/internal/data"
)

const invSqrt2Pi = 0.3989422804014327 // 1 / sqrt(2*pi)

// Density computes a 1D Gaussian Kernel Density Estimate (KDE) per group,
// matching vega-transforms/src/KDE.js and vega-statistics/src/bandwidth.js.
type Density struct {
	Field      string
	GroupBy    []string
	Bandwidth  float64 // <= 0 uses Silverman/Scott rule-of-thumb
	Extent     [2]float64
	HasExtent  bool
	Counts     bool
	Cumulative bool
	Resolve    string // "independent" (default) or "shared"
	Steps      int
	MinSteps   int // default 25
	MaxSteps   int // default 200
	As         [2]string
}

// Apply runs the Density (KDE) transform.
func (d Density) Apply(table data.Table) (data.Table, error) {
	if d.Field == "" {
		return nil, fmt.Errorf("density: missing field")
	}
	if len(table) == 0 {
		return data.Table{}, nil
	}

	asVal := d.As[0]
	if asVal == "" {
		asVal = "value"
	}
	asDens := d.As[1]
	if asDens == "" {
		asDens = "density"
	}

	minSteps := d.MinSteps
	if minSteps <= 0 {
		minSteps = 25
	}
	maxSteps := d.MaxSteps
	if maxSteps <= 0 {
		maxSteps = 200
	}
	if d.Steps > 0 {
		minSteps = d.Steps
		maxSteps = d.Steps
	}

	shared := strings.EqualFold(d.Resolve, "shared")
	var globalExt [2]float64
	hasDomain := d.HasExtent
	if hasDomain {
		globalExt = d.Extent
	} else if shared {
		mn, mx, ok := table.Extent(d.Field)
		if !ok {
			return data.Table{}, nil
		}
		globalExt = [2]float64{mn, mx}
		hasDomain = true
	}
	if shared {
		if d.Steps > 0 {
			minSteps = d.Steps
			maxSteps = d.Steps
		} else {
			minSteps = maxSteps
		}
	}

	groups := partitionTable(table, d.GroupBy)
	out := make(data.Table, 0, len(groups)*minSteps)

	for _, g := range groups {
		vals := finiteFloats(g.rows, d.Field)
		if len(vals) == 0 {
			continue
		}

		bw := d.Bandwidth
		if bw <= 0 {
			bw = estimateBandwidth(vals)
		}
		if bw <= 0 || math.IsNaN(bw) || math.IsInf(bw, 0) {
			bw = 1
		}

		localExt := globalExt
		if !hasDomain {
			mn, mx := vals[0], vals[0]
			for _, v := range vals[1:] {
				mn = min(mn, v)
				mx = max(mx, v)
			}
			localExt = [2]float64{mn, mx}
		}

		n := float64(len(vals))
		scale := 1.0
		if d.Counts {
			scale = n
		}

		var fn func(x float64) float64
		if d.Cumulative {
			fn = func(x float64) float64 {
				var sum float64
				for _, xi := range vals {
					sum += normalCDF((x - xi) / bw)
				}
				return (sum / n) * scale
			}
		} else {
			fn = func(x float64) float64 {
				var sum float64
				for _, xi := range vals {
					z := (x - xi) / bw
					sum += invSqrt2Pi * math.Exp(-0.5*z*z)
				}
				return (sum / (bw * n)) * scale
			}
		}

		pts := sampleCurve(fn, localExt, minSteps, maxSteps)
		for _, pt := range pts {
			nr := data.NewRow(len(d.GroupBy) + 2)
			for i, gf := range d.GroupBy {
				nr.Set(gf, g.dims[i])
			}
			nr.Set(asVal, pt[0])
			nr.Set(asDens, pt[1])
			out = append(out, nr)
		}
	}

	return out, nil
}

// estimateBandwidth implements Scott/Silverman's rule of thumb matching
// vega-statistics/src/bandwidth.js: 1.06 * min(stdev, IQR/1.34) * n^(-0.2).
func estimateBandwidth(vals []float64) float64 {
	n := len(vals)
	if n == 0 {
		return 1
	}
	sorted := slices.Clone(vals)
	slices.Sort(sorted)
	q1 := quantileSorted(sorted, 0.25)
	q3 := quantileSorted(sorted, 0.75)
	iqr := (q3 - q1) / 1.34

	var sd float64
	if n >= 2 {
		sd = math.Sqrt(varianceSample(vals))
	}

	v := 0.0
	if sd > 0 && iqr > 0 {
		v = min(sd, iqr)
	} else if sd > 0 {
		v = sd
	} else if iqr > 0 {
		v = iqr
	} else if q1 != 0 {
		v = math.Abs(q1)
	} else {
		v = 1
	}
	return 1.06 * v * math.Pow(float64(n), -0.2)
}

func normalCDF(z float64) float64 {
	return 0.5 * (1 + math.Erf(z/math.Sqrt2))
}

// sampleCurve implements vega-statistics/src/sampleCurve.js adaptive curve sampling.
func sampleCurve(f func(float64) float64, extent [2]float64, minSteps, maxSteps int) [][2]float64 {
	if minSteps <= 0 {
		minSteps = 25
	}
	if maxSteps < minSteps {
		maxSteps = minSteps
	}

	minX, maxX := extent[0], extent[1]
	span := maxX - minX
	if span <= 0 || math.IsNaN(span) || math.IsInf(span, 0) {
		return [][2]float64{{minX, f(minX)}}
	}

	if minSteps == maxSteps {
		out := make([][2]float64, 0, maxSteps+1)
		for i := range maxSteps + 1 {
			x := minX + (float64(i)/float64(maxSteps))*span
			out = append(out, [2]float64{x, f(x)})
		}
		return out
	}

	const minRadians = 0.5 * math.Pi / 180.0
	stop := span / float64(maxSteps)

	prev := make([][2]float64, 1, maxSteps+1)
	prev[0] = [2]float64{minX, f(minX)}

	// Stack of upcoming points, ending with maxX at bottom (index 0).
	next := make([][2]float64, 0, minSteps+1)
	next = append(next, [2]float64{maxX, f(maxX)})
	for i := minSteps - 1; i > 0; i-- {
		x := minX + (float64(i)/float64(minSteps))*span
		next = append(next, [2]float64{x, f(x)})
	}

	p0 := prev[0]
	ymin, ymax := p0[1], p0[1]
	for _, pt := range next {
		ymin = min(ymin, pt[1])
		ymax = max(ymax, pt[1])
	}
	sx := 1.0 / span
	sy := 0.0
	if ymax > ymin {
		sy = 1.0 / (ymax - ymin)
	}

	for len(next) > 0 {
		p1 := next[len(next)-1]
		mx := (p0[0] + p1[0]) * 0.5
		pm := [2]float64{mx, f(mx)}
		dx := pm[0] - p0[0]

		if dx >= stop && sy > 0 && angleDelta(p0, pm, p1, sx, sy) > minRadians {
			next = append(next, pm)
		} else {
			p0 = p1
			prev = append(prev, p1)
			next = next[:len(next)-1]
		}
	}
	return prev
}

func angleDelta(p, q, r [2]float64, sx, sy float64) float64 {
	a0 := math.Atan2(sy*(r[1]-p[1]), sx*(r[0]-p[0]))
	a1 := math.Atan2(sy*(q[1]-p[1]), sx*(q[0]-p[0]))
	return math.Abs(a0 - a1)
}

// Regression computes 1D parametric regression models per group:
// linear, log, exp, pow, quad, poly, constant.
type Regression struct {
	Field     string // predicted y field (Vega-Lite "regression")
	On        string // predictor x field (Vega-Lite "on")
	GroupBy   []string
	Method    string // "linear" (default), "log", "exp", "pow", "quad", "poly", "constant"
	Order     int    // polynomial order for "poly" (default 3)
	Extent    [2]float64
	HasExtent bool
	Params    bool // if true, emit {keys, coef, rSquared} instead of curve points
	As        [2]string
}

type regressionModel struct {
	coef     []float64
	predict  func(float64) float64
	rSquared float64
}

// Apply runs the Regression transform.
func (reg Regression) Apply(table data.Table) (data.Table, error) {
	if reg.Field == "" || reg.On == "" {
		return nil, fmt.Errorf("regression: both field (y) and on (x) are required")
	}
	method := strings.ToLower(strings.TrimSpace(reg.Method))
	if method == "" {
		method = "linear"
	}
	order := reg.Order
	if order <= 0 {
		order = 3
	}

	var dof int
	switch method {
	case "constant":
		dof = 0
	case "linear", "log", "exp", "pow":
		dof = 1
	case "quad":
		dof = 2
	case "poly":
		dof = order
	default:
		return nil, fmt.Errorf("regression: unsupported method %q", reg.Method)
	}

	asX := reg.As[0]
	if asX == "" {
		asX = reg.On
	}
	asY := reg.As[1]
	if asY == "" {
		asY = reg.Field
	}

	if len(table) == 0 {
		return data.Table{}, nil
	}

	groups := partitionTable(table, reg.GroupBy)
	out := make(data.Table, 0, len(groups)*2)

	for _, g := range groups {
		xs, ys := extractXY(g.rows, reg.On, reg.Field, method)
		if len(xs) <= dof {
			continue
		}

		model, err := fitRegression(xs, ys, method, order)
		if err != nil {
			return nil, fmt.Errorf("regression: %w", err)
		}

		if reg.Params {
			nr := data.NewRow(len(reg.GroupBy) + 3)
			nr.Set("keys", slices.Clone(g.dims))
			nr.Set("coef", model.coef)
			nr.Set("rSquared", model.rSquared)
			for i, gf := range reg.GroupBy {
				nr.Set(gf, g.dims[i])
			}
			out = append(out, nr)
			continue
		}

		dom := reg.Extent
		useExt := reg.HasExtent
		if useExt && (method == "log" || method == "pow") && dom[0] <= 0 {
			useExt = false
		}
		if !useExt {
			mn, mx := xs[0], xs[0]
			for _, x := range xs[1:] {
				mn = min(mn, x)
				mx = max(mx, x)
			}
			dom = [2]float64{mn, mx}
		}

		emit := func(x, y float64) {
			nr := data.NewRow(len(reg.GroupBy) + 2)
			for i, gf := range reg.GroupBy {
				nr.Set(gf, g.dims[i])
			}
			nr.Set(asX, x)
			nr.Set(asY, y)
			out = append(out, nr)
		}

		if method == "linear" || method == "constant" {
			emit(dom[0], model.predict(dom[0]))
			emit(dom[1], model.predict(dom[1]))
		} else {
			for _, pt := range sampleCurve(model.predict, dom, 25, 200) {
				emit(pt[0], pt[1])
			}
		}
	}

	return out, nil
}

func extractXY(rows data.Table, xField, yField, method string) (xs, ys []float64) {
	xs = make([]float64, 0, len(rows))
	ys = make([]float64, 0, len(rows))
	for _, r := range rows {
		x, okX := r.Float(xField)
		y, okY := r.Float(yField)
		if !okX || !okY || math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) {
			continue
		}
		if (method == "log" || method == "pow") && x <= 0 {
			continue
		}
		if (method == "exp" || method == "pow") && y <= 0 {
			continue
		}
		xs = append(xs, x)
		ys = append(ys, y)
	}
	return xs, ys
}

func ols(uX, uY, uXY, uX2 float64) (intercept, slope float64) {
	delta := uX2 - uX*uX
	if math.Abs(delta) < 1e-24 {
		return uY, 0
	}
	slope = (uXY - uX*uY) / delta
	intercept = uY - slope*uX
	return intercept, slope
}

func computeRSquared(xs, ys []float64, uY float64, predict func(float64) float64) float64 {
	var sse, sst float64
	for i := range xs {
		e := ys[i] - predict(xs[i])
		t := ys[i] - uY
		sse += e * e
		sst += t * t
	}
	if sst == 0 {
		if sse == 0 {
			return 1
		}
		return 0
	}
	return 1 - sse/sst
}

func centerPoints(xs, ys []float64) (xv, yv []float64, ux, uy float64) {
	n := len(xs)
	ux = mean(xs)
	uy = mean(ys)
	xv = make([]float64, n)
	yv = make([]float64, n)
	for i := range n {
		xv[i] = xs[i] - ux
		yv[i] = ys[i] - uy
	}
	return xv, yv, ux, uy
}

func fitRegression(xs, ys []float64, method string, order int) (regressionModel, error) {
	switch method {
	case "constant":
		uy := mean(ys)
		pred := func(float64) float64 { return uy }
		return regressionModel{
			coef:     []float64{uy},
			predict:  pred,
			rSquared: 0,
		}, nil

	case "linear":
		var uX, uY, uXY, uX2 float64
		for i := range xs {
			n := float64(i + 1)
			x, y := xs[i], ys[i]
			uX += (x - uX) / n
			uY += (y - uY) / n
			uXY += (x*y - uXY) / n
			uX2 += (x*x - uX2) / n
		}
		a, b := ols(uX, uY, uXY, uX2)
		pred := func(x float64) float64 { return a + b*x }
		return regressionModel{
			coef:     []float64{a, b},
			predict:  pred,
			rSquared: computeRSquared(xs, ys, uY, pred),
		}, nil

	case "log":
		var uX, uY, uXY, uX2 float64
		for i := range xs {
			n := float64(i + 1)
			lx, y := math.Log(xs[i]), ys[i]
			uX += (lx - uX) / n
			uY += (y - uY) / n
			uXY += (lx*y - uXY) / n
			uX2 += (lx*lx - uX2) / n
		}
		a, b := ols(uX, uY, uXY, uX2)
		pred := func(x float64) float64 { return a + b*math.Log(x) }
		return regressionModel{
			coef:     []float64{a, b},
			predict:  pred,
			rSquared: computeRSquared(xs, ys, uY, pred),
		}, nil

	case "exp":
		xv, _, ux, uy := centerPoints(xs, ys)
		var yl, xy, xyl, x2y float64
		for i := range xs {
			n := float64(i + 1)
			dx := xv[i]
			dy := ys[i]
			ly := math.Log(dy)
			xyd := dx * dy
			yl += (dy*ly - yl) / n
			xy += (xyd - xy) / n
			xyl += (xyd*ly - xyl) / n
			x2y += (dx*xyd - x2y) / n
		}
		c0, c1 := ols(xy/uy, yl/uy, xyl/uy, x2y/uy)
		pred := func(x float64) float64 { return math.Exp(c0 + c1*(x-ux)) }
		return regressionModel{
			coef:     []float64{math.Exp(c0 - c1*ux), c1},
			predict:  pred,
			rSquared: computeRSquared(xs, ys, uy, pred),
		}, nil

	case "pow":
		var uX, uY, uXY, uX2, ysMean float64
		for i := range xs {
			n := float64(i + 1)
			lx, ly := math.Log(xs[i]), math.Log(ys[i])
			uX += (lx - uX) / n
			uY += (ly - uY) / n
			uXY += (lx*ly - uXY) / n
			uX2 += (lx*lx - uX2) / n
			ysMean += (ys[i] - ysMean) / n
		}
		c0, c1 := ols(uX, uY, uXY, uX2)
		a := math.Exp(c0)
		pred := func(x float64) float64 { return a * math.Pow(x, c1) }
		return regressionModel{
			coef:     []float64{a, c1},
			predict:  pred,
			rSquared: computeRSquared(xs, ys, ysMean, pred),
		}, nil

	case "quad":
		return fitQuad(xs, ys), nil

	case "poly":
		if order == 0 {
			return fitRegression(xs, ys, "constant", 0)
		}
		if order == 1 {
			return fitRegression(xs, ys, "linear", 1)
		}
		if order == 2 {
			return fitQuad(xs, ys), nil
		}
		return fitPoly(xs, ys, order), nil

	default:
		return regressionModel{}, fmt.Errorf("unsupported regression method %q", method)
	}
}

func fitQuad(xs, ys []float64) regressionModel {
	xv, yv, ux, uy := centerPoints(xs, ys)
	var x2m, x3m, x4m, xym, x2ym float64
	for i := range xv {
		n := float64(i + 1)
		dx := xv[i]
		dy := yv[i]
		x2 := dx * dx
		x2m += (x2 - x2m) / n
		x3m += (x2*dx - x3m) / n
		x4m += (x2*x2 - x4m) / n
		xym += (dx*dy - xym) / n
		x2ym += (x2*dy - x2ym) / n
	}
	x2x2 := x4m - x2m*x2m
	d := x2m*x2x2 - x3m*x3m
	var a, b, c float64
	if math.Abs(d) >= 1e-24 {
		a = (x2ym*x2m - xym*x3m) / d
		b = (xym*x2x2 - x2ym*x3m) / d
		c = -a * x2m
	}
	pred := func(x float64) float64 {
		dx := x - ux
		return a*dx*dx + b*dx + c + uy
	}
	return regressionModel{
		coef:     []float64{c - b*ux + a*ux*ux + uy, b - 2*a*ux, a},
		predict:  pred,
		rSquared: computeRSquared(xs, ys, uy, pred),
	}
}

func fitPoly(xs, ys []float64, order int) regressionModel {
	xv, yv, ux, uy := centerPoints(xs, ys)
	n := len(xv)
	k := order + 1

	// Build augmented column-major matrix matching vega-statistics/src/regression/poly.js:
	// rhs[col][row], with rhs[k] = lhs vector.
	mat := make([][]float64, k+1)
	for i := range k {
		col := make([]float64, k)
		for j := range k {
			var sum float64
			for l := range n {
				sum += math.Pow(xv[l], float64(i+j))
			}
			col[j] = sum
		}
		mat[i] = col
	}
	lhs := make([]float64, k)
	for i := range k {
		var sum float64
		for l := range n {
			sum += math.Pow(xv[l], float64(i)) * yv[l]
		}
		lhs[i] = sum
	}
	mat[k] = lhs

	coef := gaussianElimination(mat)
	pred := func(x float64) float64 {
		dx := x - ux
		y := uy + coef[0]
		xp := dx
		for i := 1; i < k; i++ {
			y += coef[i] * xp
			xp *= dx
		}
		return y
	}
	return regressionModel{
		coef:     uncenterPoly(k, coef, -ux, uy),
		predict:  pred,
		rSquared: computeRSquared(xs, ys, uy, pred),
	}
}

func gaussianElimination(matrix [][]float64) []float64 {
	n := len(matrix) - 1
	coef := make([]float64, n)

	for i := range n {
		r := i
		for j := i + 1; j < n; j++ {
			if math.Abs(matrix[i][j]) > math.Abs(matrix[i][r]) {
				r = j
			}
		}
		for col := i; col <= n; col++ {
			matrix[col][i], matrix[col][r] = matrix[col][r], matrix[col][i]
		}
		pivot := matrix[i][i]
		if math.Abs(pivot) < 1e-24 {
			continue
		}
		for j := i + 1; j < n; j++ {
			factor := matrix[i][j] / pivot
			for col := n; col >= i; col-- {
				matrix[col][j] -= matrix[col][i] * factor
			}
		}
	}

	for j := n - 1; j >= 0; j-- {
		var sum float64
		for col := j + 1; col < n; col++ {
			sum += matrix[col][j] * coef[col]
		}
		if math.Abs(matrix[j][j]) >= 1e-24 {
			coef[j] = (matrix[n][j] - sum) / matrix[j][j]
		}
	}
	return coef
}

func uncenterPoly(k int, a []float64, x, y float64) []float64 {
	z := make([]float64, k)
	for i := k - 1; i >= 0; i-- {
		v := a[i]
		c := 1.0
		z[i] += v
		for j := 1; j <= i; j++ {
			c *= float64(i+1-j) / float64(j)
			z[i-j] += v * math.Pow(x, float64(j)) * c
		}
	}
	z[0] += y
	return z
}

// Loess computes locally-weighted scatterplot smoothing (LOESS) per group,
// matching vega-statistics/src/regression/loess.js.
type Loess struct {
	Field     string // predicted y field (Vega-Lite "loess")
	On        string // predictor x field (Vega-Lite "on")
	GroupBy   []string
	Bandwidth float64 // fraction of points in (0, 1], default 0.3
	As        [2]string
}

// Apply runs the Loess transform.
func (l Loess) Apply(table data.Table) (data.Table, error) {
	if l.Field == "" || l.On == "" {
		return nil, fmt.Errorf("loess: both field (y) and on (x) are required")
	}
	if len(table) == 0 {
		return data.Table{}, nil
	}

	bwFrac := l.Bandwidth
	if bwFrac <= 0 {
		bwFrac = 0.3
	}
	if bwFrac > 1 {
		bwFrac = 1
	}

	asX := l.As[0]
	if asX == "" {
		asX = l.On
	}
	asY := l.As[1]
	if asY == "" {
		asY = l.Field
	}

	groups := partitionTable(table, l.GroupBy)
	out := make(data.Table, 0, len(table))

	for _, g := range groups {
		xs, ys := extractXY(g.rows, l.On, l.Field, "linear")
		if len(xs) == 0 {
			continue
		}
		pts := computeLoess(xs, ys, bwFrac)
		for _, pt := range pts {
			nr := data.NewRow(len(l.GroupBy) + 2)
			for i, gf := range l.GroupBy {
				nr.Set(gf, g.dims[i])
			}
			nr.Set(asX, pt[0])
			nr.Set(asY, pt[1])
			out = append(out, nr)
		}
	}
	return out, nil
}

func computeLoess(xs, ys []float64, bandwidth float64) [][2]float64 {
	n := len(xs)
	if n == 1 {
		return [][2]float64{{xs[0], ys[0]}}
	}

	// Sort pairs by x ascending.
	type pair struct{ x, y float64 }
	pairs := make([]pair, n)
	for i := range n {
		pairs[i] = pair{xs[i], ys[i]}
	}
	slices.SortStableFunc(pairs, func(a, b pair) int {
		if a.x < b.x {
			return -1
		}
		if a.x > b.x {
			return 1
		}
		return 0
	})

	sxs := make([]float64, n)
	sys := make([]float64, n)
	for i, p := range pairs {
		sxs[i] = p.x
		sys[i] = p.y
	}
	xv, yv, ux, uy := centerPoints(sxs, sys)

	bw := max(2, int(bandwidth*float64(n)))
	if bw > n {
		bw = n
	}

	yhat := make([]float64, n)
	residuals := make([]float64, n)
	robustWeights := make([]float64, n)
	for i := range n {
		robustWeights[i] = 1
	}

	const maxIters = 2
	const eps = 1e-12

	for iter := 0; iter <= maxIters; iter++ {
		interval := [2]int{0, bw - 1}

		for i := range n {
			dx := xv[i]
			i0, i1 := interval[0], interval[1]
			edge := i1
			if (dx - xv[i0]) > (xv[i1] - dx) {
				edge = i0
			}

			dist := math.Abs(xv[edge] - dx)
			if dist == 0 {
				dist = 1
			}
			invDist := 1.0 / dist

			var W, X, Y, XY, X2 float64
			for k := i0; k <= i1; k++ {
				xk := xv[k]
				yk := yv[k]
				w := tricube(math.Abs(dx-xk)*invDist) * robustWeights[k]
				xkw := xk * w
				W += w
				X += xkw
				Y += yk * w
				XY += yk * xkw
				X2 += xk * xkw
			}

			if W > 0 {
				a, b := ols(X/W, Y/W, XY/W, X2/W)
				yhat[i] = a + b*dx
			} else {
				yhat[i] = yv[i]
			}
			residuals[i] = math.Abs(yv[i] - yhat[i])

			updateLoessInterval(xv, i+1, &interval)
		}

		if iter == maxIters {
			break
		}

		resCopy := slices.Clone(residuals)
		slices.Sort(resCopy)
		medRes := quantileSorted(resCopy, 0.5)
		if math.Abs(medRes) < eps {
			break
		}

		for i := range n {
			arg := residuals[i] / (6 * medRes)
			if arg >= 1 {
				robustWeights[i] = eps
			} else {
				w := 1 - arg*arg
				robustWeights[i] = w * w
			}
		}
	}

	// Emit points averaging repeated x values.
	out := make([][2]float64, 0, n)
	cnt := 0
	for i := range n {
		v := xv[i] + ux
		if len(out) > 0 && out[len(out)-1][0] == v {
			cnt++
			out[len(out)-1][1] += (yhat[i] - out[len(out)-1][1]) / float64(cnt)
		} else {
			if len(out) > 0 {
				out[len(out)-1][1] += uy
			}
			cnt = 1
			out = append(out, [2]float64{v, yhat[i]})
		}
	}
	if len(out) > 0 {
		out[len(out)-1][1] += uy
	}
	return out
}

func tricube(x float64) float64 {
	if x >= 1 {
		return 0
	}
	t := 1 - x*x*x
	return t * t * t
}

func updateLoessInterval(xv []float64, i int, interval *[2]int) {
	if i >= len(xv) {
		return
	}
	val := xv[i]
	left := interval[0]
	right := interval[1] + 1
	if right >= len(xv) {
		return
	}
	for i > left && right < len(xv) && (xv[right]-val) <= (val-xv[left]) {
		left++
		interval[0] = left
		interval[1] = right
		right++
	}
}

// Quantile computes empirical quantiles of Field per group, matching
// vega-transforms/src/Quantile.js.
type Quantile struct {
	Field   string
	GroupBy []string
	Probs   []float64 // explicit probabilities; if empty, uniform grid using Step
	Step    float64   // default 0.01
	As      [2]string // default ["prob", "value"]
}

// Apply runs the Quantile transform.
func (q Quantile) Apply(table data.Table) (data.Table, error) {
	if q.Field == "" {
		return nil, fmt.Errorf("quantile: missing field")
	}
	if len(table) == 0 {
		return data.Table{}, nil
	}

	asProb := q.As[0]
	if asProb == "" {
		asProb = "prob"
	}
	asVal := q.As[1]
	if asVal == "" {
		asVal = "value"
	}

	probs := q.Probs
	if len(probs) == 0 {
		step := q.Step
		if step <= 0 {
			step = 0.01
		}
		n := int(math.Floor(1.0 / step))
		if n > MaxBinsCap {
			n = MaxBinsCap
			step = 1.0 / float64(n)
		}
		probs = make([]float64, 0, n)
		for i := range n {
			p := (float64(i) + 0.5) * step
			if p < 1 {
				probs = append(probs, p)
			}
		}
	}

	groups := partitionTable(table, q.GroupBy)
	out := make(data.Table, 0, len(groups)*len(probs))

	for _, g := range groups {
		vals := finiteFloats(g.rows, q.Field)
		if len(vals) == 0 {
			continue
		}
		slices.Sort(vals)
		for _, p := range probs {
			nr := data.NewRow(len(q.GroupBy) + 2)
			for i, gf := range q.GroupBy {
				nr.Set(gf, g.dims[i])
			}
			nr.Set(asProb, p)
			nr.Set(asVal, quantileSorted(vals, p))
			out = append(out, nr)
		}
	}
	return out, nil
}
