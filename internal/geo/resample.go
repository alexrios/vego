package geo

import "math"

const (
	maxResampleDepth = 16
	// cos(30 degrees) matching d3-geo cosMinDistance.
	cosMinDistance = 0.8660254037844387
)

type projectFn func(lambda, phi float64) (x, y float64)

// newResampleStream wraps sink with adaptive great-circle resampling and
// projection. When precision <= 0, points are projected directly without
// subdivision.
func newResampleStream(project projectFn, precision float64, sink geoStream) geoStream {
	if precision <= 0 {
		return &directProjectStream{
			project: project,
			sink:    sink,
		}
	}
	return &resampleStream{
		project: project,
		delta2:  precision * precision,
		sink:    sink,
	}
}

type directProjectStream struct {
	project projectFn
	sink    geoStream
}

func (s *directProjectStream) Point(lambda, phi float64) {
	x, y := s.project(lambda, phi)
	if isFinite(x) && isFinite(y) {
		s.sink.Point(x, y)
	}
}

func (s *directProjectStream) LineStart()    { s.sink.LineStart() }
func (s *directProjectStream) LineEnd()      { s.sink.LineEnd() }
func (s *directProjectStream) PolygonStart() { s.sink.PolygonStart() }
func (s *directProjectStream) PolygonEnd()   { s.sink.PolygonEnd() }
func (s *directProjectStream) Sphere()       { s.sink.Sphere() }

type resampleStream struct {
	project projectFn
	delta2  float64
	sink    geoStream

	inPolygon bool
	inLine    bool
	hasPrev   bool

	// Previous vertex in current line/ring
	lambda0    float64
	x0, y0     float64
	a0, b0, c0 float64

	// First vertex of current polygon ring (for resampling the closing edge)
	lambda00      float64
	x00, y00      float64
	a00, b00, c00 float64
}

func (s *resampleStream) Point(lambda, phi float64) {
	x, y := s.project(lambda, phi)
	if !isFinite(x) || !isFinite(y) {
		return
	}
	if !s.inLine {
		s.sink.Point(x, y)
		return
	}

	cosPhi := math.Cos(phi)
	a := cosPhi * math.Cos(lambda)
	b := cosPhi * math.Sin(lambda)
	c := math.Sin(phi)

	if !s.hasPrev {
		s.hasPrev = true
		s.lambda0 = lambda
		s.x0, s.y0 = x, y
		s.a0, s.b0, s.c0 = a, b, c
		if s.inPolygon {
			s.lambda00 = lambda
			s.x00, s.y00 = x, y
			s.a00, s.b00, s.c00 = a, b, c
		}
		s.sink.Point(x, y)
		return
	}

	s.resampleLineTo(s.x0, s.y0, s.lambda0, s.a0, s.b0, s.c0, x, y, lambda, a, b, c, maxResampleDepth)
	s.sink.Point(x, y)
	s.lambda0 = lambda
	s.x0, s.y0 = x, y
	s.a0, s.b0, s.c0 = a, b, c
}

func (s *resampleStream) LineStart() {
	s.inLine = true
	s.hasPrev = false
	s.sink.LineStart()
}

func (s *resampleStream) LineEnd() {
	if s.inPolygon && s.hasPrev {
		// Resample the closing great-circle edge from last vertex back to first.
		s.resampleLineTo(s.x0, s.y0, s.lambda0, s.a0, s.b0, s.c0, s.x00, s.y00, s.lambda00, s.a00, s.b00, s.c00, maxResampleDepth)
	}
	s.inLine = false
	s.hasPrev = false
	s.sink.LineEnd()
}

func (s *resampleStream) PolygonStart() {
	s.inPolygon = true
	s.sink.PolygonStart()
}

func (s *resampleStream) PolygonEnd() {
	s.inPolygon = false
	s.sink.PolygonEnd()
}

func (s *resampleStream) Sphere() {
	s.sink.Sphere()
}

func (s *resampleStream) resampleLineTo(
	x0, y0, lambda0, a0, b0, c0 float64,
	x1, y1, lambda1, a1, b1, c1 float64,
	depth int,
) {
	if depth <= 0 {
		return
	}
	dx := x1 - x0
	dy := y1 - y0
	d2 := dx*dx + dy*dy
	if d2 <= 4*s.delta2 {
		return
	}

	a := a0 + a1
	b := b0 + b1
	c := c0 + c1
	m := math.Sqrt(a*a + b*b + c*c)
	if m < epsilon {
		return
	}
	a2 := a / m
	b2 := b / m
	c2 := c / m

	phi2 := asinClamped(c2)
	var lambda2 float64
	if math.Abs(math.Abs(c2)-1) < epsilon || math.Abs(lambda0-lambda1) < epsilon {
		lambda2 = (lambda0 + lambda1) / 2
	} else {
		lambda2 = math.Atan2(b2, a2)
	}

	x2, y2 := s.project(lambda2, phi2)
	if !isFinite(x2) || !isFinite(y2) {
		return
	}

	dx2 := x2 - x0
	dy2 := y2 - y0
	dz := dy*dx2 - dx*dy2
	// Subdivide if perpendicular deviation exceeds precision, projected midpoint
	// deviates far from chord center, or spherical arc exceeds 30 degrees.
	if dz*dz/d2 > s.delta2 ||
		math.Abs((dx*dx2+dy*dy2)/d2-0.5) > 0.3 ||
		a0*a1+b0*b1+c0*c1 < cosMinDistance {
		s.resampleLineTo(x0, y0, lambda0, a0, b0, c0, x2, y2, lambda2, a2, b2, c2, depth-1)
		s.sink.Point(x2, y2)
		s.resampleLineTo(x2, y2, lambda2, a2, b2, c2, x1, y1, lambda1, a1, b1, c1, depth-1)
	}
}
