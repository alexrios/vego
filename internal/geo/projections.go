package geo

import "math"

// projectionKind identifies the mathematical formula of a Projection.
type projectionKind uint8

const (
	projMercator projectionKind = iota
	projAlbers
	projAlbersUsa
	projEqualEarth
	projNaturalEarth1
	projEquirectangular
	projOrthographic
	projAzimuthalEqualArea
	projAzimuthalEquidistant
	projConicConformal
	projConicEqualArea
	projConicEquidistant
	projGnomonic
	projStereographic
	projTransverseMercator
	projMollweide
	projIdentity
)

// conicParams holds precomputed constants for conic projections so that
// Projection evaluation is read-only and concurrency-safe.
type conicParams struct {
	n  float64
	c  float64 // conicEqualArea: c = 1 + sy0*sy1
	r0 float64 // conicEqualArea: r0 = sqrt(c)/n
	f  float64 // conicConformal: f = cos(y0)*tany(y0)^n / n
	g  float64 // conicEquidistant: g = cos(y0)/n + y0
}

func computeConicParams(kind projectionKind, p0Deg, p1Deg float64) conicParams {
	y0 := p0Deg * deg2rad
	y1 := p1Deg * deg2rad
	switch kind {
	case projAlbers, projConicEqualArea:
		sy0 := math.Sin(y0)
		n := (sy0 + math.Sin(y1)) / 2
		if math.Abs(n) < epsilon {
			return conicParams{n: 0}
		}
		c := 1 + sy0*(2*n-sy0)
		return conicParams{
			n:  n,
			c:  c,
			r0: math.Sqrt(math.Max(0, c)) / n,
		}

	case projConicConformal:
		cy0 := math.Cos(y0)
		var n float64
		if math.Abs(y0-y1) < epsilon {
			n = math.Sin(y0)
		} else {
			n = math.Log(cy0/math.Cos(y1)) / math.Log(tany(y1)/tany(y0))
		}
		if math.Abs(n) < epsilon || !isFinite(n) {
			return conicParams{n: 0}
		}
		f := cy0 * math.Pow(tany(y0), n) / n
		return conicParams{n: n, f: f}

	case projConicEquidistant:
		cy0 := math.Cos(y0)
		var n float64
		if math.Abs(y0-y1) < epsilon {
			n = math.Sin(y0)
		} else {
			n = (cy0 - math.Cos(y1)) / (y1 - y0)
		}
		if math.Abs(n) < epsilon || !isFinite(n) {
			return conicParams{n: 0}
		}
		g := cy0/n + y0
		return conicParams{n: n, g: g}
	}
	return conicParams{}
}

func tany(y float64) float64 {
	return math.Tan((halfPi + y) / 2)
}

const (
	equalEarthA1 = 1.340264
	equalEarthA2 = -0.081106
	equalEarthA3 = 0.000893
	equalEarthA4 = 0.003796
	equalEarthM  = 0.8660254037844386 // sqrt(3) / 2

	// Mercator latitude clamp slightly inside ±90° so raw projection stays finite.
	mercatorMaxPhi = halfPi - 1e-6
)

// rawProject evaluates the unscaled, uncentered raw projection formula for
// (lambda, phi) in radians.
func (p *Projection) rawProject(lambda, phi float64) (float64, float64) {
	switch p.kind {
	case projMercator:
		return mercatorRaw(lambda, phi)

	case projEquirectangular:
		return lambda, phi

	case projAlbers, projConicEqualArea:
		cp := p.conic
		if math.Abs(cp.n) < epsilon {
			return lambda, math.Sin(phi)
		}
		r := math.Sqrt(math.Max(0, cp.c-2*cp.n*math.Sin(phi))) / cp.n
		ln := lambda * cp.n
		return r * math.Sin(ln), cp.r0 - r*math.Cos(ln)

	case projConicConformal:
		cp := p.conic
		if math.Abs(cp.n) < epsilon {
			return mercatorRaw(lambda, phi)
		}
		if cp.f > 0 {
			if phi < -halfPi+epsilon {
				phi = -halfPi + epsilon
			}
		} else {
			if phi > halfPi-epsilon {
				phi = halfPi - epsilon
			}
		}
		r := cp.f / math.Pow(tany(phi), cp.n)
		ln := lambda * cp.n
		return r * math.Sin(ln), cp.f - r*math.Cos(ln)

	case projConicEquidistant:
		cp := p.conic
		if math.Abs(cp.n) < epsilon {
			return lambda, phi
		}
		gy := cp.g - phi
		ln := lambda * cp.n
		return gy * math.Sin(ln), cp.g - gy*math.Cos(ln)

	case projEqualEarth:
		l := asinClamped(equalEarthM * math.Sin(phi))
		l2 := l * l
		l6 := l2 * l2 * l2
		x := lambda * math.Cos(l) / (equalEarthM * (equalEarthA1 + 3*equalEarthA2*l2 + l6*(7*equalEarthA3+9*equalEarthA4*l2)))
		y := l * (equalEarthA1 + equalEarthA2*l2 + l6*(equalEarthA3+equalEarthA4*l2))
		return x, y

	case projNaturalEarth1:
		phi2 := phi * phi
		phi4 := phi2 * phi2
		x := lambda * (0.8707 - 0.131979*phi2 + phi4*(-0.013791+phi4*(0.003971*phi2-0.001529*phi4)))
		y := phi * (1.007226 + phi2*(0.015085+phi4*(-0.044475+0.028874*phi2-0.005916*phi4)))
		return x, y

	case projOrthographic:
		return math.Cos(phi) * math.Sin(lambda), math.Sin(phi)

	case projAzimuthalEqualArea:
		cx := math.Cos(lambda)
		cy := math.Cos(phi)
		d := 1 + cx*cy
		if d <= epsilon2 {
			return math.NaN(), math.NaN()
		}
		k := math.Sqrt(2 / d)
		return k * cy * math.Sin(lambda), k * math.Sin(phi)

	case projAzimuthalEquidistant:
		cx := math.Cos(lambda)
		cy := math.Cos(phi)
		c := math.Acos(clamp(cx*cy, -1, 1))
		var k float64
		if c < epsilon {
			k = 1
		} else {
			sc := math.Sin(c)
			if math.Abs(sc) < epsilon2 {
				return math.NaN(), math.NaN()
			}
			k = c / sc
		}
		return k * cy * math.Sin(lambda), k * math.Sin(phi)

	case projGnomonic:
		cy := math.Cos(phi)
		k := math.Cos(lambda) * cy
		if k <= epsilon2 {
			return math.NaN(), math.NaN()
		}
		return cy * math.Sin(lambda) / k, math.Sin(phi) / k

	case projStereographic:
		cy := math.Cos(phi)
		k := 1 + math.Cos(lambda)*cy
		if k <= epsilon2 {
			return math.NaN(), math.NaN()
		}
		return cy * math.Sin(lambda) / k, math.Sin(phi) / k

	case projTransverseMercator:
		// Applied after the internal gamma+90° rotation, matching d3-geo:
		// transverseMercatorRaw(lambda, phi) = [ln(tan((pi/2 + phi)/2)), -lambda].
		phiClamped := clamp(phi, -mercatorMaxPhi, mercatorMaxPhi)
		return math.Log(math.Tan((halfPi + phiClamped) / 2)), -lambda

	case projMollweide:
		return mollweideRaw(lambda, phi)

	case projIdentity:
		return lambda, phi
	}
	return lambda, phi
}

func mercatorRaw(lambda, phi float64) (float64, float64) {
	phiClamped := clamp(phi, -mercatorMaxPhi, mercatorMaxPhi)
	return lambda, math.Log(math.Tan((halfPi + phiClamped) / 2))
}

func mollweideRaw(lambda, phi float64) (float64, float64) {
	const cx = 2 * math.Sqrt2 / math.Pi
	const cy = math.Sqrt2
	p := math.Pi * math.Sin(phi)
	if math.Abs(p) >= math.Pi-epsilon2 {
		theta := halfPi
		if p < 0 {
			theta = -halfPi
		}
		return 0, cy * math.Sin(theta)
	}
	// Newton-Raphson for 2*theta + sin(2*theta) = pi * sin(phi).
	theta := phi
	for i := 0; i < 12; i++ {
		twoTheta := 2 * theta
		denom := 2 + 2*math.Cos(twoTheta)
		if math.Abs(denom) < epsilon2 {
			break
		}
		delta := (twoTheta + math.Sin(twoTheta) - p) / denom
		theta -= delta
		if math.Abs(delta) < epsilon2 {
			break
		}
	}
	return cx * lambda * math.Cos(theta), cy * math.Sin(theta)
}
