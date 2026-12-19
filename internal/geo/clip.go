package geo

import (
	"math"
	"sort"
)

// clipLineStream clips individual lines (and polygon rings) against a spherical
// boundary.
type clipLineStream interface {
	geoStream
	Clean() int
}

// clipSpec parameterizes the unified spherical clipping engine (antimeridian or
// small-circle).
type clipSpec struct {
	pointVisible        func(lambda, phi float64) bool
	newClipLine         func(sink geoStream) clipLineStream
	interpolate         func(from, to *[2]float64, direction float64, sink geoStream)
	compareIntersection func(a, b [2]float64) int
	start               [2]float64
}

// clipSegmentCollector captures line segments emitted by clipLine into slices.
type clipSegmentCollector struct {
	segments [][][2]float64
	current  [][2]float64
}

func (c *clipSegmentCollector) LineStart() {
	c.current = nil
}

func (c *clipSegmentCollector) Point(x, y float64) {
	c.current = append(c.current, [2]float64{x, y})
}

func (c *clipSegmentCollector) LineEnd() {
	if len(c.current) > 0 {
		c.segments = append(c.segments, c.current)
		c.current = nil
	}
}

func (c *clipSegmentCollector) PolygonStart() {}
func (c *clipSegmentCollector) PolygonEnd()   {}
func (c *clipSegmentCollector) Sphere()       {}

// sphericalClipStream implements the d3-geo spherical pre-clipping stage for
// points, lines, polygons, and Sphere.
type sphericalClipStream struct {
	spec     clipSpec
	sink     geoStream
	lineClip clipLineStream

	inPolygon bool
	inLine    bool

	// Per-polygon state
	polygon      [][][2]float64 // raw unclipped rings in radians
	ring         [][2]float64   // current unclipped ring
	ringSegments [][][2]float64 // clipped open segments across all rings of polygon
	cleanRings   [][][2]float64 // rings that did not touch the clip boundary
	collector    clipSegmentCollector
	ringClip     clipLineStream
}

func newSphericalClipStream(spec clipSpec, sink geoStream) *sphericalClipStream {
	cs := &sphericalClipStream{
		spec: spec,
		sink: sink,
	}
	cs.lineClip = spec.newClipLine(sink)
	cs.ringClip = spec.newClipLine(&cs.collector)
	return cs
}

func (s *sphericalClipStream) Point(lambda, phi float64) {
	if s.inPolygon {
		s.ring = append(s.ring, [2]float64{lambda, phi})
		s.ringClip.Point(lambda, phi)
		return
	}
	if s.inLine {
		s.lineClip.Point(lambda, phi)
		return
	}
	if s.spec.pointVisible(lambda, phi) {
		s.sink.Point(lambda, phi)
	}
}

func (s *sphericalClipStream) LineStart() {
	if s.inPolygon {
		s.ring = nil
		s.collector.segments = nil
		s.ringClip.LineStart()
		return
	}
	s.inLine = true
	s.lineClip.LineStart()
}

func (s *sphericalClipStream) LineEnd() {
	if s.inPolygon {
		// Close ring by repeating first point into clipLine so closing edge is clipped.
		if len(s.ring) > 0 {
			s.ringClip.Point(s.ring[0][0], s.ring[0][1])
		}
		s.ringClip.LineEnd()

		if len(s.ring) > 0 {
			s.polygon = append(s.polygon, s.ring)
		}

		segs := s.collector.segments
		clean := s.ringClip.Clean()

		if len(segs) > 0 {
			// If the first point was visible and the ring was split, the last
			// segment ends at the first segment's start; merge them.
			if len(segs) > 1 && clean&1 == 0 {
				first := segs[0]
				last := segs[len(segs)-1]
				if len(first) > 0 && len(last) > 0 && pointsClose(last[len(last)-1], first[0]) {
					merged := make([][2]float64, 0, len(last)+len(first)-1)
					merged = append(merged, last...)
					merged = append(merged, first[1:]...)
					segs[0] = merged
					segs = segs[:len(segs)-1]
				}
			}

			if clean&2 != 0 && len(segs) == 1 {
				// Ring never touched the clip boundary (fully visible).
				s.cleanRings = append(s.cleanRings, segs[0])
			} else {
				for _, seg := range segs {
					if len(seg) >= 2 {
						s.ringSegments = append(s.ringSegments, seg)
					}
				}
			}
		}

		s.ring = nil
		s.collector.segments = nil
		return
	}
	s.inLine = false
	s.lineClip.LineEnd()
}

func (s *sphericalClipStream) PolygonStart() {
	s.inPolygon = true
	s.polygon = nil
	s.ringSegments = nil
	s.cleanRings = nil
}

func (s *sphericalClipStream) PolygonEnd() {
	s.inPolygon = false

	hasBoundarySegs := len(s.ringSegments) > 0
	hasCleanRings := len(s.cleanRings) > 0
	startInside := false
	if len(s.polygon) > 0 && !hasBoundarySegs {
		startInside = sphericalPolygonContains(s.polygon, s.spec.start)
	}

	if hasBoundarySegs || hasCleanRings || startInside {
		s.sink.PolygonStart()
		for _, ring := range s.cleanRings {
			if len(ring) >= 2 {
				s.sink.LineStart()
				// Drop duplicate closing point if present.
				n := len(ring)
				if n > 1 && pointsClose(ring[0], ring[n-1]) {
					n--
				}
				for i := 0; i < n; i++ {
					s.sink.Point(ring[i][0], ring[i][1])
				}
				s.sink.LineEnd()
			}
		}
		if hasBoundarySegs {
			clipRejoin(s.ringSegments, s.spec.compareIntersection, s.spec.interpolate, s.sink)
		} else if startInside {
			s.sink.LineStart()
			s.spec.interpolate(nil, nil, 1, s.sink)
			s.sink.LineEnd()
		}
		s.sink.PolygonEnd()
	}

	s.polygon = nil
	s.ringSegments = nil
	s.cleanRings = nil
}

func (s *sphericalClipStream) Sphere() {
	s.sink.PolygonStart()
	s.sink.LineStart()
	s.spec.interpolate(nil, nil, 1, s.sink)
	s.sink.LineEnd()
	s.sink.PolygonEnd()
}

func pointsClose(a, b [2]float64) bool {
	return math.Abs(a[0]-b[0]) < epsilon && math.Abs(a[1]-b[1]) < epsilon
}

type clipNode struct {
	pt      [2]float64
	segment [][2]float64
	entry   bool
	visited bool
	other   *clipNode
	next    *clipNode
	prev    *clipNode
}

// clipRejoin stitches clipped open polygon segments along the clip boundary
// into closed rings (Greiner-Hormann / d3-geo rejoin).
func clipRejoin(
	segments [][][2]float64,
	compare func(a, b [2]float64) int,
	interpolate func(from, to *[2]float64, direction float64, sink geoStream),
	sink geoStream,
) {
	n := len(segments)
	if n == 0 {
		return
	}

	subject := make([]*clipNode, 0, 2*n)
	clip := make([]*clipNode, 0, 2*n)

	for _, seg := range segments {
		if len(seg) < 2 {
			continue
		}
		pEntry := seg[0]
		pExit := seg[len(seg)-1]

		// Subject nodes: entry -> exit
		sEntry := &clipNode{pt: pEntry, segment: seg, entry: true}
		sExit := &clipNode{pt: pExit, entry: false}
		sEntry.next = sExit
		sExit.prev = sEntry

		// Corresponding clip boundary nodes
		cEntry := &clipNode{pt: pEntry, entry: true, other: sEntry}
		cExit := &clipNode{pt: pExit, entry: false, other: sExit}
		sEntry.other = cEntry
		sExit.other = cExit

		subject = append(subject, sEntry)
		clip = append(clip, cEntry, cExit)
	}

	if len(clip) == 0 {
		return
	}

	// Sort clip boundary nodes in clockwise order around the boundary.
	// On exact tie, place exit before entry so zero-length boundary steps close cleanly.
	sort.SliceStable(clip, func(i, j int) bool {
		c := compare(clip[i].pt, clip[j].pt)
		if c != 0 {
			return c < 0
		}
		return !clip[i].entry && clip[j].entry
	})

	// Link clip nodes into a circular doubly-linked list.
	m := len(clip)
	for i := 0; i < m; i++ {
		clip[i].next = clip[(i+1)%m]
		clip[i].prev = clip[(i-1+m)%m]
	}

	// Trace closed loops alternating subject segments and CW clip boundary arcs.
	for _, start := range subject {
		if start.visited {
			continue
		}
		sink.LineStart()
		curr := start
		steps := 0
		maxSteps := len(clip) + 2
		for !curr.visited && steps < maxSteps {
			steps++
			curr.visited = true
			curr.other.visited = true

			// Emit subject segment from entry to exit.
			seg := curr.segment
			for i := 0; i < len(seg)-1; i++ {
				sink.Point(seg[i][0], seg[i][1])
			}
			// Move to exit node, switch to clip boundary.
			sExit := curr.next
			sExit.visited = true
			cExit := sExit.other
			cExit.visited = true

			// Follow clip boundary forward (CW) to the next intersection.
			cNext := cExit.next
			// Emit the exit point, then interpolate along clip boundary to cNext.
			sink.Point(cExit.pt[0], cExit.pt[1])
			interpolate(&cExit.pt, &cNext.pt, 1, sink)

			// Switch back to subject at cNext.
			curr = cNext.other
			if curr == start {
				break
			}
			// Guard against degenerate topology where cNext is not an entry node.
			if !curr.entry {
				break
			}
		}
		sink.LineEnd()
	}
}

// --- Antimeridian Clipping ---

func antimeridianClipSpec() clipSpec {
	return clipSpec{
		pointVisible: func(lambda, phi float64) bool { return true },
		newClipLine: func(sink geoStream) clipLineStream {
			return &antimeridianLineClip{sink: sink}
		},
		interpolate:         antimeridianInterpolate,
		compareIntersection: antimeridianCompare,
		start:               [2]float64{-pi, -halfPi},
	}
}

type antimeridianLineClip struct {
	sink    geoStream
	lambda0 float64
	phi0    float64
	sign0   float64
	hasPrev bool
	clean   int
}

func (c *antimeridianLineClip) LineStart() {
	c.lambda0 = math.NaN()
	c.phi0 = math.NaN()
	c.sign0 = 0
	c.hasPrev = false
	c.clean = 2 // bit 1 = untouched by antimeridian cut
	c.sink.LineStart()
}

func (c *antimeridianLineClip) LineEnd() {
	c.sink.LineEnd()
	c.hasPrev = false
}

func (c *antimeridianLineClip) PolygonStart() {}
func (c *antimeridianLineClip) PolygonEnd()   {}
func (c *antimeridianLineClip) Sphere()       {}
func (c *antimeridianLineClip) Clean() int    { return c.clean }

func (c *antimeridianLineClip) Point(lambda1, phi1 float64) {
	lambda1 = wrapPi(lambda1)
	if !c.hasPrev {
		c.lambda0 = lambda1
		c.phi0 = phi1
		c.sign0 = signFloat(lambda1)
		c.hasPrev = true
		c.sink.Point(lambda1, phi1)
		return
	}

	lambda0 := c.lambda0
	phi0 := c.phi0
	sign1 := signFloat(lambda1)

	delta := math.Abs(lambda1 - lambda0)
	if math.Abs(delta-pi) < epsilon {
		// Crossing near a pole along opposite meridians.
		phiMid := halfPi
		if phi0+phi1 < 0 {
			phiMid = -halfPi
		}
		c.sink.Point(lambda0, phiMid)
		c.sink.Point(lambda1, phiMid)
	} else if delta > pi {
		// Crossing the antimeridian at ±pi.
		phiI := antimeridianIntersect(lambda0, phi0, lambda1, phi1)
		if math.IsNaN(phiI) {
			phiI = (phi0 + phi1) / 2
		}
		var exitLambda, enterLambda float64
		if lambda0 > 0 {
			exitLambda = pi
			enterLambda = -pi
		} else {
			exitLambda = -pi
			enterLambda = pi
		}
		c.sink.Point(exitLambda, phiI)
		c.sink.LineEnd()
		c.sink.LineStart()
		c.sink.Point(enterLambda, phiI)
		c.clean = 0
	}

	c.sink.Point(lambda1, phi1)
	c.lambda0 = lambda1
	c.phi0 = phi1
	c.sign0 = sign1
}

func signFloat(x float64) float64 {
	if x < 0 {
		return -1
	}
	return 1
}

func antimeridianIntersect(lambda0, phi0, lambda1, phi1 float64) float64 {
	sinLambda0Lambda1 := math.Sin(lambda0 - lambda1)
	if math.Abs(sinLambda0Lambda1) > epsilon {
		cosPhi0 := math.Cos(phi0)
		cosPhi1 := math.Cos(phi1)
		return math.Atan((math.Sin(phi0)*cosPhi1*math.Sin(lambda1) -
			math.Sin(phi1)*cosPhi0*math.Sin(lambda0)) /
			(cosPhi0 * cosPhi1 * sinLambda0Lambda1))
	}
	return (phi0 + phi1) / 2
}

func antimeridianKey(pt [2]float64) float64 {
	if pt[0] < 0 {
		return pt[1] - halfPi
	}
	return halfPi - pt[1]
}

func antimeridianCompare(a, b [2]float64) int {
	ka := antimeridianKey(a)
	kb := antimeridianKey(b)
	if ka < kb {
		return -1
	}
	if ka > kb {
		return 1
	}
	return 0
}

func antimeridianInterpolate(from, to *[2]float64, direction float64, sink geoStream) {
	if from == nil {
		// Full world outline (Sphere) in CW order around [-pi, +pi] x [-halfPi, +halfPi].
		const step = 10 * deg2rad
		// West antimeridian going North: (-pi, -pi/2) -> (-pi, +pi/2)
		for phi := -halfPi; phi < halfPi-epsilon; phi += step {
			sink.Point(-pi, phi)
		}
		sink.Point(-pi, halfPi)
		// North pole edge going East: (-pi, +pi/2) -> (+pi, +pi/2)
		for lam := -pi + step; lam < pi-epsilon; lam += step {
			sink.Point(lam, halfPi)
		}
		sink.Point(pi, halfPi)
		// East antimeridian going South: (+pi, +pi/2) -> (+pi, -pi/2)
		for phi := halfPi - step; phi > -halfPi+epsilon; phi -= step {
			sink.Point(pi, phi)
		}
		sink.Point(pi, -halfPi)
		// South pole edge going West: (+pi, -pi/2) -> (-pi, -pi/2)
		for lam := pi - step; lam > -pi+epsilon; lam -= step {
			sink.Point(lam, -halfPi)
		}
		return
	}

	kFrom := antimeridianKey(*from)
	kTo := antimeridianKey(*to)

	// Walk CW (increasing key from -pi to +pi, wrapping at +pi -> -pi).
	const step = 10 * deg2rad
	if kTo < kFrom-epsilon {
		kTo += tau
	} else if kTo <= kFrom+epsilon {
		return
	}

	// Walk in monotonic intervals split at k = 0 (North Pole transition -pi -> +pi)
	// and k = +pi (South Pole transition +pi -> -pi), and k = 2*pi (North Pole again).
	emitMeridianSegment := func(lam, phi0, phi1 float64) {
		if math.Abs(phi1-phi0) < epsilon {
			return
		}
		if phi1 > phi0 {
			for phi := phi0 + step; phi < phi1-epsilon; phi += step {
				sink.Point(lam, phi)
			}
		} else {
			for phi := phi0 - step; phi > phi1+epsilon; phi -= step {
				sink.Point(lam, phi)
			}
		}
	}

	emitPoleSegment := func(phi, lam0, lam1 float64) {
		sink.Point(lam0, phi)
		if lam1 > lam0 {
			for lam := lam0 + step; lam < lam1-epsilon; lam += step {
				sink.Point(lam, phi)
			}
		} else {
			for lam := lam0 - step; lam > lam1+epsilon; lam -= step {
				sink.Point(lam, phi)
			}
		}
		sink.Point(lam1, phi)
	}

	keyToLamPhi := func(k float64) (float64, float64) {
		kw := k
		for kw > pi {
			kw -= tau
		}
		for kw < -pi {
			kw += tau
		}
		if kw < 0 {
			return -pi, kw + halfPi
		}
		return pi, halfPi - kw
	}

	// Walk from kFrom to kTo handling boundary corner transitions at 0, pi, 2*pi.
	cur := kFrom
	for cur < kTo-epsilon {
		switch {
		case cur < -epsilon:
			// On west antimeridian (-pi), key in [-pi, 0), phi = key + halfPi.
			next := math.Min(kTo, 0)
			emitMeridianSegment(-pi, cur+halfPi, next+halfPi)
			if next == 0 && kTo > epsilon {
				emitPoleSegment(halfPi, -pi, pi)
			}
			cur = next
		case cur < pi-epsilon:
			// On east antimeridian (+pi), key in [0, pi), phi = halfPi - key.
			next := math.Min(kTo, pi)
			emitMeridianSegment(pi, halfPi-cur, halfPi-next)
			if next == pi && kTo > pi+epsilon {
				emitPoleSegment(-halfPi, pi, -pi)
			}
			cur = next
		case cur < tau-epsilon:
			// Wrapped onto west antimeridian (-pi), key in [pi, 2*pi).
			next := math.Min(kTo, tau)
			emitMeridianSegment(-pi, (cur-tau)+halfPi, (next-tau)+halfPi)
			if next == tau && kTo > tau+epsilon {
				emitPoleSegment(halfPi, -pi, pi)
			}
			cur = next
		default:
			// Wrapped onto east antimeridian (+pi), key in [2*pi, 3*pi).
			next := math.Min(kTo, 3*pi)
			l0, p0 := keyToLamPhi(cur)
			_, p1 := keyToLamPhi(next)
			emitMeridianSegment(l0, p0, p1)
			cur = next
		}
	}
}

// --- Small-Circle Clipping ---

func circleClipSpec(radius float64) clipSpec {
	cr := math.Cos(radius)
	sr := math.Sin(radius)
	// Reference start point on the boundary circle at alpha = -pi (South point).
	startLambda, startPhi := spherical([3]float64{cr, 0, -sr})
	return clipSpec{
		pointVisible: func(lambda, phi float64) bool {
			return math.Cos(lambda)*math.Cos(phi) > cr-epsilon2
		},
		newClipLine: func(sink geoStream) clipLineStream {
			return &circleLineClip{
				sink:   sink,
				radius: radius,
				cr:     cr,
				sr:     sr,
			}
		},
		interpolate: func(from, to *[2]float64, direction float64, sink geoStream) {
			circleInterpolate(cr, sr, from, to, sink)
		},
		compareIntersection: circleCompare,
		start:               [2]float64{startLambda, startPhi},
	}
}

type circleLineClip struct {
	sink   geoStream
	radius float64
	cr     float64
	sr     float64

	hasPrev bool
	prevPt  [2]float64
	prevVec [3]float64
	prevVis bool
	inSeg   bool
	clean   int
}

func (c *circleLineClip) LineStart() {
	c.hasPrev = false
	c.inSeg = false
	c.clean = 2 // bit 1 = untouched by clip circle
}

func (c *circleLineClip) LineEnd() {
	if c.inSeg {
		c.sink.LineEnd()
		c.inSeg = false
	}
	c.hasPrev = false
}

func (c *circleLineClip) PolygonStart() {}
func (c *circleLineClip) PolygonEnd()   {}
func (c *circleLineClip) Sphere()       {}
func (c *circleLineClip) Clean() int    { return c.clean }

func (c *circleLineClip) Point(lambda, phi float64) {
	vec := cartesian(lambda, phi)
	vis := vec[0] > c.cr-epsilon2
	pt := [2]float64{lambda, phi}

	if !c.hasPrev {
		c.hasPrev = true
		c.prevPt = pt
		c.prevVec = vec
		c.prevVis = vis
		if vis {
			c.sink.LineStart()
			c.sink.Point(lambda, phi)
			c.inSeg = true
		} else {
			c.clean = 0
		}
		return
	}

	if c.prevVis && vis {
		// Both visible; check if the great-circle arc dips outside (only possible when radius > pi/2).
		if c.radius > halfPi {
			ix, count := circleSegmentIntersections(c.prevVec, vec, c.cr, c.sr)
			if count == 2 {
				l0, p0 := spherical(ix[0])
				l1, p1 := spherical(ix[1])
				c.sink.Point(l0, p0)
				c.sink.LineEnd()
				c.sink.LineStart()
				c.sink.Point(l1, p1)
				c.clean = 0
			}
		}
		c.sink.Point(lambda, phi)
	} else if c.prevVis && !vis {
		// Exiting the visible circle.
		ix, count := circleSegmentIntersections(c.prevVec, vec, c.cr, c.sr)
		if count > 0 {
			l0, p0 := spherical(ix[0])
			c.sink.Point(l0, p0)
		}
		if c.inSeg {
			c.sink.LineEnd()
			c.inSeg = false
		}
		c.clean = 0
	} else if !c.prevVis && vis {
		// Entering the visible circle.
		ix, count := circleSegmentIntersections(c.prevVec, vec, c.cr, c.sr)
		c.sink.LineStart()
		c.inSeg = true
		if count > 0 {
			l0, p0 := spherical(ix[count-1])
			c.sink.Point(l0, p0)
		}
		c.sink.Point(lambda, phi)
		c.clean = 0
	} else {
		// Both invisible; check if the great-circle arc cuts across the visible circle (possible when radius < pi/2).
		c.clean = 0
		if c.radius < halfPi {
			ix, count := circleSegmentIntersections(c.prevVec, vec, c.cr, c.sr)
			if count == 2 {
				l0, p0 := spherical(ix[0])
				l1, p1 := spherical(ix[1])
				c.sink.LineStart()
				c.sink.Point(l0, p0)
				c.sink.Point(l1, p1)
				c.sink.LineEnd()
			}
		}
	}

	c.prevPt = pt
	c.prevVec = vec
	c.prevVis = vis
}

// circleSegmentIntersections computes up to 2 intersections of the shorter
// great-circle arc from unit vector a to unit vector b with the small circle
// x = cr (sin radius = sr), ordered from a toward b.
func circleSegmentIntersections(a, b [3]float64, cr, sr float64) ([2][3]float64, int) {
	var out [2][3]float64
	n := cartesianCross(a, b)
	nLen2 := cartesianDot(n, n)
	if nLen2 < epsilon2*epsilon2 {
		return out, 0
	}

	// Solve p·n = 0, p_x = cr, p_y^2 + p_z^2 = sr^2.
	m := n[1]*n[1] + n[2]*n[2]
	if m < epsilon2*epsilon2 {
		return out, 0
	}
	disc := m*sr*sr - n[0]*n[0]*cr*cr
	if disc < 0 {
		if disc > -epsilon2 {
			disc = 0
		} else {
			return out, 0
		}
	}
	sqrtDisc := math.Sqrt(disc)
	baseY := -n[0] * cr * n[1] / m
	baseZ := -n[0] * cr * n[2] / m
	offY := n[2] * sqrtDisc / m
	offZ := -n[1] * sqrtDisc / m

	cands := [2][3]float64{
		{cr, baseY + offY, baseZ + offZ},
		{cr, baseY - offY, baseZ - offZ},
	}

	var matched [2][3]float64
	var dots [2]float64
	count := 0
	for i := 0; i < 2; i++ {
		p := cands[i]
		// Check p lies on the shorter arc between a and b:
		// (a x p)·n >= -eps and (p x b)·n >= -eps.
		ap := cartesianCross(a, p)
		pb := cartesianCross(p, b)
		if cartesianDot(ap, n) >= -epsilon*math.Sqrt(nLen2) &&
			cartesianDot(pb, n) >= -epsilon*math.Sqrt(nLen2) {
			// Deduplicate when disc ≈ 0.
			if count == 1 && math.Abs(p[1]-matched[0][1]) < epsilon && math.Abs(p[2]-matched[0][2]) < epsilon {
				continue
			}
			matched[count] = p
			dots[count] = cartesianDot(a, p)
			count++
		}
	}

	// Order by proximity to a (larger dot(a, p) comes first along arc a -> b).
	if count == 2 && dots[1] > dots[0] {
		matched[0], matched[1] = matched[1], matched[0]
	}
	return matched, count
}

func circleAlpha(pt [2]float64) float64 {
	v := cartesian(pt[0], pt[1])
	// Clockwise angle around (1, 0, 0): North=0, East=+pi/2, South=±pi, West=-pi/2.
	return math.Atan2(v[1], v[2])
}

func circleCompare(a, b [2]float64) int {
	aa := circleAlpha(a)
	ab := circleAlpha(b)
	if aa < ab {
		return -1
	}
	if aa > ab {
		return 1
	}
	return 0
}

func circleInterpolate(cr, sr float64, from, to *[2]float64, sink geoStream) {
	const step = 6 * deg2rad
	if from == nil {
		// Full small circle clockwise from -pi to +pi.
		for a := -pi; a < pi-epsilon; a += step {
			l, p := spherical([3]float64{cr, sr * math.Sin(a), sr * math.Cos(a)})
			sink.Point(l, p)
		}
		return
	}

	aFrom := circleAlpha(*from)
	aTo := circleAlpha(*to)
	if aTo < aFrom-epsilon {
		aTo += tau
	} else if aTo <= aFrom+epsilon {
		return
	}
	for a := aFrom + step; a < aTo-epsilon; a += step {
		l, p := spherical([3]float64{cr, sr * math.Sin(a), sr * math.Cos(a)})
		sink.Point(l, p)
	}
}

// --- 2D Viewport Rectangle Clipping (ClipExtent) ---

type clipExtentStream struct {
	x0, y0, x1, y1 float64
	sink           geoStream

	inPolygon bool
	inLine    bool

	// Line state
	hasPrev bool
	prevX   float64
	prevY   float64
	segOpen bool

	// Polygon state
	ring         [][2]float64
	clippedRings [][][2]float64
}

func newClipExtentStream(x0, y0, x1, y1 float64, sink geoStream) *clipExtentStream {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	return &clipExtentStream{
		x0:   x0,
		y0:   y0,
		x1:   x1,
		y1:   y1,
		sink: sink,
	}
}

func (c *clipExtentStream) inside(x, y float64) bool {
	return x >= c.x0 && x <= c.x1 && y >= c.y0 && y <= c.y1
}

func (c *clipExtentStream) Point(x, y float64) {
	if !isFinite(x) || !isFinite(y) {
		return
	}
	if c.inPolygon {
		c.ring = append(c.ring, [2]float64{x, y})
		return
	}
	if c.inLine {
		if !c.hasPrev {
			c.hasPrev = true
			c.prevX, c.prevY = x, y
			return
		}
		cx0, cy0, cx1, cy1, ok := clipSegment2D(c.prevX, c.prevY, x, y, c.x0, c.y0, c.x1, c.y1)
		if ok {
			if !c.segOpen {
				c.sink.LineStart()
				c.sink.Point(cx0, cy0)
				c.segOpen = true
			} else if math.Abs(cx0-c.prevX) > epsilon || math.Abs(cy0-c.prevY) > epsilon {
				c.sink.LineEnd()
				c.sink.LineStart()
				c.sink.Point(cx0, cy0)
			}
			c.sink.Point(cx1, cy1)
			if math.Abs(cx1-x) > epsilon || math.Abs(cy1-y) > epsilon {
				c.sink.LineEnd()
				c.segOpen = false
			}
		} else if c.segOpen {
			c.sink.LineEnd()
			c.segOpen = false
		}
		c.prevX, c.prevY = x, y
		return
	}
	if c.inside(x, y) {
		c.sink.Point(x, y)
	}
}

func (c *clipExtentStream) LineStart() {
	if c.inPolygon {
		c.ring = nil
		return
	}
	c.inLine = true
	c.hasPrev = false
	c.segOpen = false
}

func (c *clipExtentStream) LineEnd() {
	if c.inPolygon {
		if len(c.ring) >= 3 {
			clipped := clipPolygonRect2D(c.ring, c.x0, c.y0, c.x1, c.y1)
			if len(clipped) >= 3 {
				c.clippedRings = append(c.clippedRings, clipped)
			}
		}
		c.ring = nil
		return
	}
	if c.segOpen {
		c.sink.LineEnd()
		c.segOpen = false
	}
	c.inLine = false
	c.hasPrev = false
}

func (c *clipExtentStream) PolygonStart() {
	c.inPolygon = true
	c.clippedRings = nil
}

func (c *clipExtentStream) PolygonEnd() {
	c.inPolygon = false
	if len(c.clippedRings) > 0 {
		c.sink.PolygonStart()
		for _, ring := range c.clippedRings {
			c.sink.LineStart()
			for _, pt := range ring {
				c.sink.Point(pt[0], pt[1])
			}
			c.sink.LineEnd()
		}
		c.sink.PolygonEnd()
	}
	c.clippedRings = nil
}

func (c *clipExtentStream) Sphere() {
	c.sink.Sphere()
}

// clipSegment2D implements Liang-Barsky line segment clipping against [x0, x1] x [y0, y1].
func clipSegment2D(ax, ay, bx, by, x0, y0, x1, y1 float64) (float64, float64, float64, float64, bool) {
	dx := bx - ax
	dy := by - ay
	t0, t1 := 0.0, 1.0

	clipEdge := func(p, q float64) bool {
		if p == 0 {
			return q >= 0
		}
		r := q / p
		if p < 0 {
			if r > t1 {
				return false
			}
			if r > t0 {
				t0 = r
			}
		} else {
			if r < t0 {
				return false
			}
			if r < t1 {
				t1 = r
			}
		}
		return true
	}

	if !clipEdge(-dx, ax-x0) ||
		!clipEdge(dx, x1-ax) ||
		!clipEdge(-dy, ay-y0) ||
		!clipEdge(dy, y1-ay) {
		return 0, 0, 0, 0, false
	}
	return ax + t0*dx, ay + t0*dy, ax + t1*dx, ay + t1*dy, true
}

// clipPolygonRect2D implements Sutherland-Hodgman 2D polygon clipping against
// the axis-aligned rectangle [x0, x1] x [y0, y1].
func clipPolygonRect2D(poly [][2]float64, x0, y0, x1, y1 float64) [][2]float64 {
	clipEdge := func(pts [][2]float64, inside func(p [2]float64) bool, intersect func(a, b [2]float64) [2]float64) [][2]float64 {
		n := len(pts)
		if n == 0 {
			return nil
		}
		out := make([][2]float64, 0, n+2)
		prev := pts[n-1]
		prevIn := inside(prev)
		for i := 0; i < n; i++ {
			curr := pts[i]
			currIn := inside(curr)
			if currIn {
				if !prevIn {
					out = append(out, intersect(prev, curr))
				}
				out = append(out, curr)
			} else if prevIn {
				out = append(out, intersect(prev, curr))
			}
			prev = curr
			prevIn = currIn
		}
		return out
	}

	pts := poly
	// Left edge: x >= x0
	pts = clipEdge(pts,
		func(p [2]float64) bool { return p[0] >= x0 },
		func(a, b [2]float64) [2]float64 {
			t := (x0 - a[0]) / (b[0] - a[0])
			return [2]float64{x0, a[1] + t*(b[1]-a[1])}
		},
	)
	// Right edge: x <= x1
	pts = clipEdge(pts,
		func(p [2]float64) bool { return p[0] <= x1 },
		func(a, b [2]float64) [2]float64 {
			t := (x1 - a[0]) / (b[0] - a[0])
			return [2]float64{x1, a[1] + t*(b[1]-a[1])}
		},
	)
	// Top edge: y >= y0
	pts = clipEdge(pts,
		func(p [2]float64) bool { return p[1] >= y0 },
		func(a, b [2]float64) [2]float64 {
			t := (y0 - a[1]) / (b[1] - a[1])
			return [2]float64{a[0] + t*(b[0]-a[0]), y0}
		},
	)
	// Bottom edge: y <= y1
	pts = clipEdge(pts,
		func(p [2]float64) bool { return p[1] <= y1 },
		func(a, b [2]float64) [2]float64 {
			t := (y1 - a[1]) / (b[1] - a[1])
			return [2]float64{a[0] + t*(b[0]-a[0]), y1}
		},
	)
	return pts
}
