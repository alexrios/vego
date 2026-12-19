package geo

import "math"

const (
	epsilon   = 1e-6
	epsilon2  = 1e-12
	pi        = math.Pi
	halfPi    = math.Pi / 2
	quarterPi = math.Pi / 4
	tau       = 2 * math.Pi
	deg2rad   = math.Pi / 180
	rad2deg   = 180 / math.Pi
)

// geoStream is the streaming geometry pipeline interface modeled after d3-geo.
type geoStream interface {
	Point(x, y float64)
	LineStart()
	LineEnd()
	PolygonStart()
	PolygonEnd()
	Sphere()
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func asinClamped(x float64) float64 {
	if x >= 1 {
		return halfPi
	}
	if x <= -1 {
		return -halfPi
	}
	return math.Asin(x)
}

func wrapPi(lambda float64) float64 {
	if lambda > pi {
		return lambda - tau*math.Floor((lambda+pi)/tau)
	}
	if lambda < -pi {
		return lambda + tau*math.Floor((-lambda+pi)/tau)
	}
	return lambda
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func cartesian(lambda, phi float64) [3]float64 {
	cosPhi := math.Cos(phi)
	return [3]float64{
		cosPhi * math.Cos(lambda),
		cosPhi * math.Sin(lambda),
		math.Sin(phi),
	}
}

func spherical(c [3]float64) (lambda, phi float64) {
	return math.Atan2(c[1], c[0]), asinClamped(c[2])
}

func cartesianCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func cartesianDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func cartesianAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func cartesianScale(a [3]float64, k float64) [3]float64 {
	return [3]float64{a[0] * k, a[1] * k, a[2] * k}
}

func cartesianNormalize(a [3]float64) [3]float64 {
	d := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
	if d == 0 {
		return a
	}
	return [3]float64{a[0] / d, a[1] / d, a[2] / d}
}

// sphericalRotation implements 3-axis spherical rotation (lambda, phi, gamma in
// radians) and its exact inverse, matching d3-geo.
type sphericalRotation struct {
	deltaLambda float64
	cosPhi      float64
	sinPhi      float64
	cosGamma    float64
	sinGamma    float64
	hasLambda   bool
	hasPhiGamma bool
}

func newSphericalRotation(lambdaDeg, phiDeg, gammaDeg float64) sphericalRotation {
	dl := math.Mod(lambdaDeg, 360) * deg2rad
	dp := math.Mod(phiDeg, 360) * deg2rad
	dg := math.Mod(gammaDeg, 360) * deg2rad
	return sphericalRotation{
		deltaLambda: dl,
		cosPhi:      math.Cos(dp),
		sinPhi:      math.Sin(dp),
		cosGamma:    math.Cos(dg),
		sinGamma:    math.Sin(dg),
		hasLambda:   dl != 0,
		hasPhiGamma: dp != 0 || dg != 0,
	}
}

func (r sphericalRotation) Forward(lambda, phi float64) (float64, float64) {
	if r.hasLambda {
		lambda = wrapPi(lambda + r.deltaLambda)
	}
	if !r.hasPhiGamma {
		return lambda, phi
	}
	cosPhi := math.Cos(phi)
	x := math.Cos(lambda) * cosPhi
	y := math.Sin(lambda) * cosPhi
	z := math.Sin(phi)
	k := z*r.cosPhi + x*r.sinPhi
	return math.Atan2(y*r.cosGamma-k*r.sinGamma, x*r.cosPhi-z*r.sinPhi),
		asinClamped(k*r.cosGamma + y*r.sinGamma)
}

func (r sphericalRotation) Invert(lambda, phi float64) (float64, float64) {
	if r.hasPhiGamma {
		cosPhi := math.Cos(phi)
		x := math.Cos(lambda) * cosPhi
		y := math.Sin(lambda) * cosPhi
		z := math.Sin(phi)
		k := z*r.cosGamma - y*r.sinGamma
		lambda = math.Atan2(y*r.cosGamma+z*r.sinGamma, x*r.cosPhi+k*r.sinPhi)
		phi = asinClamped(k*r.cosPhi - x*r.sinPhi)
	}
	if r.hasLambda {
		lambda = wrapPi(lambda - r.deltaLambda)
	}
	return lambda, phi
}

// rotateDegStream converts input degrees to radians and applies spherical
// rotation before forwarding to the next stream stage.
type rotateDegStream struct {
	rot  sphericalRotation
	sink geoStream
}

func (s *rotateDegStream) Point(lonDeg, latDeg float64) {
	if !isFinite(lonDeg) || !isFinite(latDeg) {
		return
	}
	l, p := s.rot.Forward(lonDeg*deg2rad, latDeg*deg2rad)
	s.sink.Point(l, p)
}

func (s *rotateDegStream) LineStart()    { s.sink.LineStart() }
func (s *rotateDegStream) LineEnd()      { s.sink.LineEnd() }
func (s *rotateDegStream) PolygonStart() { s.sink.PolygonStart() }
func (s *rotateDegStream) PolygonEnd()   { s.sink.PolygonEnd() }
func (s *rotateDegStream) Sphere()       { s.sink.Sphere() }

// sphericalRingSignedArea computes the signed spherical area indicator of a
// ring given in degrees. Under d3-geo's spherical convention (clockwise =
// interior), a small clockwise polygon returns > 0 and a small counter-clockwise
// (RFC 7946) polygon returns < 0.
func sphericalRingSignedArea(ring [][2]float64) float64 {
	n := len(ring)
	if n > 1 && ring[0] == ring[n-1] {
		n--
	}
	if n < 3 {
		return 0
	}
	p0 := ring[n-1]
	l0 := p0[0] * deg2rad
	phi0 := p0[1]*deg2rad/2 + quarterPi
	sinPhi0 := math.Sin(phi0)
	cosPhi0 := math.Cos(phi0)
	var sum float64
	var angle float64

	for i := 0; i < n; i++ {
		p1 := ring[i]
		l1 := p1[0] * deg2rad
		phi1 := p1[1]*deg2rad/2 + quarterPi
		sinPhi1 := math.Sin(phi1)
		cosPhi1 := math.Cos(phi1)
		delta := l1 - l0
		sign := 1.0
		if delta < 0 {
			sign = -1.0
		}
		absDelta := sign * delta
		if absDelta > pi {
			delta -= sign * tau
			if delta < 0 {
				sign = -1.0
			} else {
				sign = 1.0
			}
			absDelta = sign * delta
		}
		k := sinPhi0 * sinPhi1
		sum += math.Atan2(k*sign*math.Sin(absDelta), cosPhi0*cosPhi1+k*math.Cos(absDelta))
		angle += delta

		l0 = l1
		sinPhi0 = sinPhi1
		cosPhi0 = cosPhi1
	}

	// Normalize area into (-2*pi, +2*pi] matching d3-geo orientation:
	// sum is half the spherical excess around the South Pole.
	// If angle wraps around a pole (|angle| > pi), a CW South Polar cap has
	// angle ≈ +2*pi and sum > 0; a CW North Polar cap has angle ≈ -2*pi and
	// sum ≈ -pi + cap/2, whose true CW area is +cap/2 > 0!
	if angle < -pi {
		// Ring winds westward around the poles.
		// Its CW interior area is 2*pi + 2*sum (positive for North Polar cap).
		return tau + 2*sum
	}
	if angle > pi {
		// Ring winds eastward around the poles.
		// Its CW interior area is 2*sum (positive for South Polar cap).
		return 2 * sum
	}
	return 2 * sum
}

func streamGeometry(g *Geometry, s geoStream, spherical bool) {
	if g == nil {
		return
	}
	switch g.Type {
	case "Sphere":
		s.Sphere()
	case "Point":
		s.Point(g.Point[0], g.Point[1])
	case "MultiPoint":
		for _, pt := range g.MultiPoint {
			s.Point(pt[0], pt[1])
		}
	case "LineString":
		streamLineCoords(g.LineString, s)
	case "MultiLineString":
		for _, line := range g.MultiLineString {
			streamLineCoords(line, s)
		}
	case "Polygon":
		streamPolygonCoords(g.Polygon, s, spherical)
	case "MultiPolygon":
		for _, poly := range g.MultiPolygon {
			streamPolygonCoords(poly, s, spherical)
		}
	case "GeometryCollection":
		for _, child := range g.Geometries {
			streamGeometry(child, s, spherical)
		}
	}
}

func streamLineCoords(coords [][2]float64, s geoStream) {
	if len(coords) == 0 {
		return
	}
	s.LineStart()
	for _, pt := range coords {
		s.Point(pt[0], pt[1])
	}
	s.LineEnd()
}

func streamPolygonCoords(rings [][][2]float64, s geoStream, spherical bool) {
	if len(rings) == 0 {
		return
	}
	reverse := false
	if spherical && len(rings[0]) >= 3 {
		// Normalize RFC 7946 CCW exterior rings (< hemisphere) to d3-geo CW
		// convention so spherical clipping works identically for both RFC 7946
		// and d3-geo/TopoJSON polygons.
		if sphericalRingSignedArea(rings[0]) < -epsilon2 {
			reverse = true
		}
	}
	s.PolygonStart()
	for _, ring := range rings {
		n := len(ring)
		if n > 1 && ring[0] == ring[n-1] {
			n--
		}
		if n < 2 {
			continue
		}
		s.LineStart()
		if reverse {
			for i := n - 1; i >= 0; i-- {
				s.Point(ring[i][0], ring[i][1])
			}
		} else {
			for i := 0; i < n; i++ {
				s.Point(ring[i][0], ring[i][1])
			}
		}
		s.LineEnd()
	}
	s.PolygonEnd()
}

// sphericalPolygonContains reports whether the spherical polygon (rings in
// radians, CW = interior) contains the given point (lambda, phi in radians).
func sphericalPolygonContains(polygon [][][2]float64, point [2]float64) bool {
	lambda, phi := point[0], point[1]
	sinPhi := math.Sin(phi)
	_ = sinPhi
	normal := [3]float64{math.Sin(lambda), -math.Cos(lambda), 0}
	angle := 0.0
	winding := 0
	var areaSum float64

	for _, ring := range polygon {
		m := len(ring)
		if m == 0 {
			continue
		}
		point0 := ring[m-1]
		lambda0 := point0[0]
		phi0 := point0[1]/2 + quarterPi
		sinPhi0 := math.Sin(phi0)
		cosPhi0 := math.Cos(phi0)

		for j := 0; j < m; j++ {
			point1 := ring[j]
			lambda1 := point1[0]
			phi1 := point1[1]/2 + quarterPi
			sinPhi1 := math.Sin(phi1)
			cosPhi1 := math.Cos(phi1)
			delta := lambda1 - lambda0
			sign := 1.0
			if delta < 0 {
				sign = -1.0
			}
			absDelta := sign * delta
			antimeridian := absDelta > pi
			k := sinPhi0 * sinPhi1

			step := delta
			if antimeridian {
				step = delta - sign*tau
				if step < 0 {
					sign = -1.0
				} else {
					sign = 1.0
				}
				absDelta = sign * step
			}
			areaSum += math.Atan2(k*sign*math.Sin(absDelta), cosPhi0*cosPhi1+k*math.Cos(absDelta))
			angle += step

			// Check whether the edge crosses the meridian at lambda.
			if antimeridian != (lambda0 >= lambda) != (lambda1 >= lambda) {
				arc := cartesianCross(cartesian(point0[0], point0[1]), cartesian(point1[0], point1[1]))
				arc = cartesianNormalize(arc)
				arc = cartesianCross(normal, arc)
				arc = cartesianNormalize(arc)
				phiArc := asinClamped(arc[2])
				if antimeridian != (delta >= 0) {
					phiArc = -phiArc
				}
				if phi > phiArc || (phi == phiArc && (arc[0] != 0 || arc[1] != 0)) {
					if antimeridian != (delta >= 0) {
						winding++
					} else {
						winding--
					}
				}
			}

			point0 = point1
			lambda0 = lambda1
			sinPhi0 = sinPhi1
			cosPhi0 = cosPhi1
		}
	}

	southPoleInside := angle > epsilon || (math.Abs(angle) <= epsilon && areaSum < -epsilon2)
	return southPoleInside != (winding&1 != 0)
}
