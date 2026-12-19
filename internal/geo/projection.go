package geo

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Projection maps geographic coordinates (longitude, latitude in degrees) to
// 2D Cartesian coordinates (x, y) and computes SVG paths, projected bounds,
// area, and centroid.
//
// Configuration methods mutate and return the receiver for chaining. Once
// configured, all query methods (Project, PathString, Bounds, Centroid, Area,
// Clone) are read-only and safe for concurrent use by multiple goroutines.
type Projection struct {
	name          string
	kind          projectionKind
	scale         float64
	translate     [2]float64
	center        [2]float64
	rotate        [3]float64
	parallels     [2]float64
	clipAngle     float64 // degrees; <= 0 means antimeridian clip
	hasClipExtent bool
	clipExtent    [2][2]float64
	precision     float64
	reflectX      bool
	reflectY      bool
	pointRadius   float64

	// Derived read-only parameters updated by recompute().
	rot   sphericalRotation
	conic conicParams
	sx    float64
	sy    float64
	dx    float64
	dy    float64
	cosCA float64 // cos(clipAngle in radians)

	// Composite zones for albersUsa.
	usa *albersUsaZones
}

// NewProjection constructs a Projection by name (case-insensitive) supporting
// all 17 core Vega projections.
func NewProjection(name string) (*Projection, error) {
	key := strings.ToLower(strings.TrimSpace(name))
	switch key {
	case "mercator":
		p := newBaseProjection(projMercator)
		p.name = "mercator"
		p.scale = 961 / tau
		p.recompute()
		return p, nil

	case "albers":
		p := newBaseProjection(projAlbers)
		p.name = "albers"
		p.scale = 1070
		p.rotate = [3]float64{96, 0, 0}
		p.center = [2]float64{-0.6, 38.7}
		p.parallels = [2]float64{29.5, 45.5}
		p.recompute()
		return p, nil

	case "albersusa":
		p := newBaseProjection(projAlbersUsa)
		p.name = "albersUsa"
		p.scale = 1070
		p.translate = [2]float64{480, 250}
		p.recompute()
		return p, nil

	case "equalearth":
		p := newBaseProjection(projEqualEarth)
		p.name = "equalEarth"
		p.scale = 177.158
		p.recompute()
		return p, nil

	case "naturalearth1":
		p := newBaseProjection(projNaturalEarth1)
		p.name = "naturalEarth1"
		p.scale = 175.295
		p.recompute()
		return p, nil

	case "equirectangular":
		p := newBaseProjection(projEquirectangular)
		p.name = "equirectangular"
		p.scale = 152.63
		p.recompute()
		return p, nil

	case "orthographic":
		p := newBaseProjection(projOrthographic)
		p.name = "orthographic"
		p.scale = 249.5
		p.clipAngle = 90 + epsilon
		p.recompute()
		return p, nil

	case "azimuthalequalarea":
		p := newBaseProjection(projAzimuthalEqualArea)
		p.name = "azimuthalEqualArea"
		p.scale = 124.75
		p.clipAngle = 180 - 1e-3
		p.recompute()
		return p, nil

	case "azimuthalequidistant":
		p := newBaseProjection(projAzimuthalEquidistant)
		p.name = "azimuthalEquidistant"
		p.scale = 79.4188
		p.clipAngle = 180 - 1e-3
		p.recompute()
		return p, nil

	case "conicconformal":
		p := newBaseProjection(projConicConformal)
		p.name = "conicConformal"
		p.scale = 109.5
		p.parallels = [2]float64{30, 30}
		p.recompute()
		return p, nil

	case "conicequalarea":
		p := newBaseProjection(projConicEqualArea)
		p.name = "conicEqualArea"
		p.scale = 155.424
		p.center = [2]float64{0, 33.6442}
		p.parallels = [2]float64{0, 60}
		p.recompute()
		return p, nil

	case "conicequidistant":
		p := newBaseProjection(projConicEquidistant)
		p.name = "conicEquidistant"
		p.scale = 131.154
		p.center = [2]float64{0, 13.9389}
		p.parallels = [2]float64{0, 60}
		p.recompute()
		return p, nil

	case "gnomonic":
		p := newBaseProjection(projGnomonic)
		p.name = "gnomonic"
		p.scale = 144.049
		p.clipAngle = 60
		p.recompute()
		return p, nil

	case "stereographic":
		p := newBaseProjection(projStereographic)
		p.name = "stereographic"
		p.scale = 250
		p.clipAngle = 142
		p.recompute()
		return p, nil

	case "transversemercator":
		p := newBaseProjection(projTransverseMercator)
		p.name = "transverseMercator"
		p.scale = 159.155
		p.recompute()
		return p, nil

	case "mollweide":
		p := newBaseProjection(projMollweide)
		p.name = "mollweide"
		p.scale = 169.529
		p.recompute()
		return p, nil

	case "identity":
		p := newBaseProjection(projIdentity)
		p.name = "identity"
		p.scale = 1
		p.translate = [2]float64{0, 0}
		p.precision = 0
		p.recompute()
		return p, nil

	default:
		return nil, fmt.Errorf("geo: unsupported projection %q", name)
	}
}

func newBaseProjection(kind projectionKind) *Projection {
	return &Projection{
		kind:        kind,
		scale:       150,
		translate:   [2]float64{480, 250},
		precision:   0.5,
		pointRadius: 4.5,
	}
}

func (p *Projection) recompute() {
	if p.kind == projAlbersUsa {
		p.usa = buildAlbersUsaZones(p.scale, p.translate[0], p.translate[1], p.precision)
		return
	}

	if p.kind == projIdentity {
		if p.reflectX {
			p.sx = -p.scale
		} else {
			p.sx = p.scale
		}
		if p.reflectY {
			p.sy = -p.scale
		} else {
			p.sy = p.scale
		}
		p.dx = p.translate[0]
		p.dy = p.translate[1]
		return
	}

	if p.kind == projTransverseMercator {
		p.rot = newSphericalRotation(p.rotate[0], p.rotate[1], p.rotate[2]+90)
	} else {
		p.rot = newSphericalRotation(p.rotate[0], p.rotate[1], p.rotate[2])
	}

	p.conic = computeConicParams(p.kind, p.parallels[0], p.parallels[1])

	if p.reflectX {
		p.sx = -p.scale
	} else {
		p.sx = p.scale
	}
	if p.reflectY {
		p.sy = p.scale
	} else {
		p.sy = -p.scale
	}

	var cx, cy float64
	if p.kind == projTransverseMercator {
		cx, cy = p.rawProject(-p.center[1]*deg2rad, p.center[0]*deg2rad)
	} else {
		cx, cy = p.rawProject(p.center[0]*deg2rad, p.center[1]*deg2rad)
	}
	if !isFinite(cx) {
		cx = 0
	}
	if !isFinite(cy) {
		cy = 0
	}
	p.dx = p.translate[0] - cx*p.sx
	p.dy = p.translate[1] - cy*p.sy

	if p.clipAngle > 0 {
		ca := p.clipAngle
		if ca >= 180 {
			ca = 180 - 1e-6
		}
		p.cosCA = math.Cos(ca * deg2rad)
	} else {
		p.cosCA = -2 // disabled
	}
}

// --- Configuration methods (chaining) ---

func (p *Projection) Scale(s float64) *Projection {
	p.scale = s
	p.recompute()
	return p
}

func (p *Projection) Translate(x, y float64) *Projection {
	p.translate = [2]float64{x, y}
	p.recompute()
	return p
}

func (p *Projection) Center(lon, lat float64) *Projection {
	p.center = [2]float64{lon, lat}
	p.recompute()
	return p
}

func (p *Projection) Rotate(lambda, phi, gamma float64) *Projection {
	p.rotate = [3]float64{lambda, phi, gamma}
	p.recompute()
	return p
}

func (p *Projection) Parallels(p0, p1 float64) *Projection {
	p.parallels = [2]float64{p0, p1}
	p.recompute()
	return p
}

func (p *Projection) ClipAngle(deg float64) *Projection {
	if math.IsNaN(deg) || deg <= 0 {
		p.clipAngle = 0
	} else {
		p.clipAngle = deg
	}
	p.recompute()
	return p
}

func (p *Projection) ClipExtent(x0, y0, x1, y1 float64) *Projection {
	if math.IsNaN(x0) || math.IsNaN(y0) || math.IsNaN(x1) || math.IsNaN(y1) {
		p.hasClipExtent = false
	} else {
		p.hasClipExtent = true
		p.clipExtent = [2][2]float64{{x0, y0}, {x1, y1}}
	}
	return p
}

func (p *Projection) Precision(prec float64) *Projection {
	if prec < 0 || math.IsNaN(prec) {
		prec = 0
	}
	p.precision = prec
	if p.kind == projAlbersUsa {
		p.recompute()
	}
	return p
}

func (p *Projection) ReflectX(reflect bool) *Projection {
	p.reflectX = reflect
	p.recompute()
	return p
}

func (p *Projection) ReflectY(reflect bool) *Projection {
	p.reflectY = reflect
	p.recompute()
	return p
}

func (p *Projection) PointRadius(r float64) *Projection {
	if r < 0 || math.IsNaN(r) {
		r = 0
	}
	p.pointRadius = r
	return p
}

// Clone returns an independent deep copy of the Projection.
func (p *Projection) Clone() *Projection {
	cp := *p
	if p.kind == projAlbersUsa {
		cp.usa = buildAlbersUsaZones(cp.scale, cp.translate[0], cp.translate[1], cp.precision)
	}
	return &cp
}

// FitSize scales and translates the projection to fit the given GeoJSON object
// inside the bounding box [[0, 0], [width, height]].
func (p *Projection) FitSize(width, height float64, obj any) *Projection {
	return p.FitExtent([2][2]float64{{0, 0}, {width, height}}, obj)
}

// FitExtent scales and translates the projection to fit the given GeoJSON
// object inside extent = [[x0, y0], [x1, y1]].
func (p *Projection) FitExtent(extent [2][2]float64, obj any) *Projection {
	g, ok := ExtractGeometry(obj)
	if !ok || g == nil {
		return p
	}

	s0 := 150.0
	if p.kind == projIdentity {
		s0 = 1.0
	} else if p.kind == projAlbersUsa {
		s0 = 1070.0
	}

	fitPass := func(refScale float64) (k, tx, ty float64, ok bool) {
		tmp := p.Clone()
		tmp.hasClipExtent = false
		tmp.scale = refScale
		tmp.translate = [2]float64{0, 0}
		tmp.recompute()

		b := tmp.Bounds(g)
		if !isFinite(b[0][0]) || !isFinite(b[0][1]) || !isFinite(b[1][0]) || !isFinite(b[1][1]) {
			return 0, 0, 0, false
		}
		if b[0][0] > b[1][0] || b[0][1] > b[1][1] {
			return 0, 0, 0, false
		}

		w := extent[1][0] - extent[0][0]
		h := extent[1][1] - extent[0][1]
		bw := b[1][0] - b[0][0]
		bh := b[1][1] - b[0][1]

		var ratio float64
		switch {
		case bw <= epsilon2 && bh <= epsilon2:
			ratio = 1
		case bw <= epsilon2:
			ratio = h / bh
		case bh <= epsilon2:
			ratio = w / bw
		default:
			ratio = 1 / math.Max(bw/w, bh/h)
		}

		k = refScale * ratio
		tx = (extent[0][0] + extent[1][0] - ratio*(b[0][0]+b[1][0])) / 2
		ty = (extent[0][1] + extent[1][1] - ratio*(b[0][1]+b[1][1])) / 2
		return k, tx, ty, true
	}

	k, tx, ty, fitted := fitPass(s0)
	if !fitted {
		return p
	}
	// If adaptive resampling is active and scale changed substantially from s0,
	// run one refinement pass at scale k so resampled great-circle curves fit
	// extent to sub-pixel accuracy.
	if p.precision > 0 && p.kind != projIdentity && k > 0 && isFinite(k) && math.Abs(k-s0)/s0 > 0.1 {
		if k2, tx2, ty2, ok2 := fitPass(k); ok2 {
			k, tx, ty = k2, tx2, ty2
		}
	}

	p.scale = k
	p.translate = [2]float64{tx, ty}
	p.recompute()
	return p
}

// --- Core Projection & Stream Operations (read-only, concurrency-safe) ---

// Project maps a geographic point (lon, lat in degrees; or Cartesian x, y for
// identity) to 2D projected coordinates. Returns ok=false if the point is
// clipped or non-finite.
func (p *Projection) Project(lon, lat float64) (x, y float64, ok bool) {
	if !isFinite(lon) || !isFinite(lat) {
		return 0, 0, false
	}
	if p.kind == projAlbersUsa {
		return p.usa.project(lon, lat)
	}
	if p.kind == projIdentity {
		x = lon*p.sx + p.dx
		y = lat*p.sy + p.dy
		if !isFinite(x) || !isFinite(y) {
			return 0, 0, false
		}
		return x, y, true
	}

	l, phi := p.rot.Forward(lon*deg2rad, lat*deg2rad)
	if p.clipAngle > 0 {
		if math.Cos(l)*math.Cos(phi) < p.cosCA-epsilon2 {
			return 0, 0, false
		}
	}
	px, py := p.rawProject(l, phi)
	if !isFinite(px) || !isFinite(py) {
		return 0, 0, false
	}
	x = px*p.sx + p.dx
	y = py*p.sy + p.dy
	if !isFinite(x) || !isFinite(y) {
		return 0, 0, false
	}
	return x, y, true
}

func (p *Projection) projectRadians(lambda, phi float64) (float64, float64) {
	px, py := p.rawProject(lambda, phi)
	if !isFinite(px) || !isFinite(py) {
		return math.NaN(), math.NaN()
	}
	return px*p.sx + p.dx, py*p.sy + p.dy
}

// streamTo sends a Geometry through the projection's full clip/resample/extent
// pipeline into sink. Safe for concurrent calls (allocates all stream state
// locally).
func (p *Projection) streamTo(g *Geometry, sink geoStream) {
	if g == nil {
		return
	}
	if p.kind == projAlbersUsa {
		outSink := sink
		if p.hasClipExtent {
			outSink = newClipExtentStream(
				p.clipExtent[0][0], p.clipExtent[0][1],
				p.clipExtent[1][0], p.clipExtent[1][1],
				sink,
			)
		}
		p.usa.streamGeometry(g, outSink)
		return
	}

	if p.kind == projIdentity {
		outSink := sink
		if p.hasClipExtent {
			outSink = newClipExtentStream(
				p.clipExtent[0][0], p.clipExtent[0][1],
				p.clipExtent[1][0], p.clipExtent[1][1],
				sink,
			)
		}
		idStream := &directProjectStream{
			project: func(x, y float64) (float64, float64) {
				return x*p.sx + p.dx, y*p.sy + p.dy
			},
			sink: outSink,
		}
		streamGeometry(g, idStream, false)
		return
	}

	// Build post-clip (2D clipExtent, plus Mercator/TransverseMercator natural extent).
	postSink := p.wrapPostClip(sink)

	// Build adaptive resampling + projection stage.
	resample := newResampleStream(p.projectRadians, p.precision, postSink)

	// Build spherical pre-clip stage (small-circle or antimeridian).
	var preClip geoStream
	if p.clipAngle > 0 {
		ca := p.clipAngle
		if ca >= 180 {
			ca = 180 - 1e-6
		}
		preClip = newSphericalClipStream(circleClipSpec(ca*deg2rad), resample)
	} else {
		preClip = newSphericalClipStream(antimeridianClipSpec(), resample)
	}

	// Build degrees-to-radians + spherical rotation stage.
	rotStage := &rotateDegStream{
		rot:  p.rot,
		sink: preClip,
	}

	streamGeometry(g, rotStage, true)
}

func (p *Projection) wrapPostClip(sink geoStream) geoStream {
	x0, y0 := -1e12, -1e12
	x1, y1 := 1e12, 1e12
	needClip := false

	if p.kind == projMercator {
		k := math.Abs(p.sy) * pi
		y0 = p.dy - k
		y1 = p.dy + k
		needClip = true
	} else if p.kind == projTransverseMercator {
		k := math.Abs(p.sx) * pi
		x0 = p.dx - k
		x1 = p.dx + k
		needClip = true
	}

	if p.hasClipExtent {
		cx0, cy0 := p.clipExtent[0][0], p.clipExtent[0][1]
		cx1, cy1 := p.clipExtent[1][0], p.clipExtent[1][1]
		if cx0 > cx1 {
			cx0, cx1 = cx1, cx0
		}
		if cy0 > cy1 {
			cy0, cy1 = cy1, cy0
		}
		if needClip {
			if cx0 > x0 {
				x0 = cx0
			}
			if cy0 > y0 {
				y0 = cy0
			}
			if cx1 < x1 {
				x1 = cx1
			}
			if cy1 < y1 {
				y1 = cy1
			}
		} else {
			x0, y0, x1, y1 = cx0, cy0, cx1, cy1
			needClip = true
		}
	}

	if !needClip {
		return sink
	}
	return newClipExtentStream(x0, y0, x1, y1, sink)
}

// PathString renders obj (*Geometry, *Feature, *FeatureCollection, or
// map[string]any) into an SVG path "d" attribute string.
func (p *Projection) PathString(obj any) string {
	g, ok := ExtractGeometry(obj)
	if !ok || g == nil {
		return ""
	}
	sink := &pathSink{
		pointRadius: p.pointRadius,
	}
	p.streamTo(g, sink)
	return string(sink.buf)
}

// Bounds computes the 2D projected bounding box [[minX, minY], [maxX, maxY]]
// of obj. Returns [[+Inf, +Inf], [-Inf, -Inf]] if obj has no visible points.
func (p *Projection) Bounds(obj any) [2][2]float64 {
	sink := &boundsSink{
		minX: math.Inf(1),
		minY: math.Inf(1),
		maxX: math.Inf(-1),
		maxY: math.Inf(-1),
	}
	if g, ok := ExtractGeometry(obj); ok && g != nil {
		p.streamTo(g, sink)
	}
	return [2][2]float64{
		{sink.minX, sink.minY},
		{sink.maxX, sink.maxY},
	}
}

// Area computes the projected 2D area of obj (polygons only; points and lines
// have area 0).
func (p *Projection) Area(obj any) float64 {
	g, ok := ExtractGeometry(obj)
	if !ok || g == nil {
		return 0
	}
	sink := &areaSink{}
	p.streamTo(g, sink)
	return sink.area
}

// Centroid computes the projected 2D centroid of obj: area-weighted for
// polygons, falling back to length-weighted for lines, then arithmetic mean
// for points. Returns [NaN, NaN] if obj has no visible points.
func (p *Projection) Centroid(obj any) [2]float64 {
	g, ok := ExtractGeometry(obj)
	if !ok || g == nil {
		return [2]float64{math.NaN(), math.NaN()}
	}
	sink := &centroidSink{}
	p.streamTo(g, sink)
	return sink.result()
}

// --- Stream Sinks ---

type pathSink struct {
	buf         []byte
	pointRadius float64
	inPolygon   bool
	inLine      bool
	linePts     int
}

func (s *pathSink) appendFloat(v float64) {
	if math.Abs(v) < 1e-12 {
		v = 0
	}
	// Format fixed to 6 decimals and strip trailing zeros for clean,
	// deterministic, scientific-notation-free SVG paths.
	start := len(s.buf)
	s.buf = strconv.AppendFloat(s.buf, v, 'f', 6, 64)
	end := len(s.buf)
	for end > start && s.buf[end-1] == '0' {
		end--
	}
	if end > start && s.buf[end-1] == '.' {
		end--
	}
	s.buf = s.buf[:end]
	if len(s.buf) == start+2 && s.buf[start] == '-' && s.buf[start+1] == '0' {
		s.buf[start] = '0'
		s.buf = s.buf[:start+1]
	}
}

func (s *pathSink) Point(x, y float64) {
	if !isFinite(x) || !isFinite(y) {
		return
	}
	if s.inLine {
		if s.linePts == 0 {
			s.buf = append(s.buf, 'M')
		} else {
			s.buf = append(s.buf, 'L')
		}
		s.appendFloat(x)
		s.buf = append(s.buf, ',')
		s.appendFloat(y)
		s.linePts++
		return
	}
	// Standalone Point rendered as circle matching d3-geo:
	// M(x+r),(y)a(r),(r),0,1,1,(-2r),0a(r),(r),0,1,1,(2r),0Z
	r := s.pointRadius
	if r <= 0 {
		return
	}
	s.buf = append(s.buf, 'M')
	s.appendFloat(x + r)
	s.buf = append(s.buf, ',')
	s.appendFloat(y)
	s.buf = append(s.buf, 'a')
	s.appendFloat(r)
	s.buf = append(s.buf, ',')
	s.appendFloat(r)
	s.buf = append(s.buf, ",0,1,1,"...)
	s.appendFloat(-2 * r)
	s.buf = append(s.buf, ",0a"...)
	s.appendFloat(r)
	s.buf = append(s.buf, ',')
	s.appendFloat(r)
	s.buf = append(s.buf, ",0,1,1,"...)
	s.appendFloat(2 * r)
	s.buf = append(s.buf, ",0Z"...)
}

func (s *pathSink) LineStart() {
	s.inLine = true
	s.linePts = 0
}

func (s *pathSink) LineEnd() {
	if s.inPolygon && s.linePts > 0 {
		s.buf = append(s.buf, 'Z')
	}
	s.inLine = false
	s.linePts = 0
}

func (s *pathSink) PolygonStart() { s.inPolygon = true }
func (s *pathSink) PolygonEnd()   { s.inPolygon = false }
func (s *pathSink) Sphere()       {}

type boundsSink struct {
	minX, minY float64
	maxX, maxY float64
}

func (s *boundsSink) Point(x, y float64) {
	if !isFinite(x) || !isFinite(y) {
		return
	}
	if x < s.minX {
		s.minX = x
	}
	if y < s.minY {
		s.minY = y
	}
	if x > s.maxX {
		s.maxX = x
	}
	if y > s.maxY {
		s.maxY = y
	}
}

func (s *boundsSink) LineStart()    {}
func (s *boundsSink) LineEnd()      {}
func (s *boundsSink) PolygonStart() {}
func (s *boundsSink) PolygonEnd()   {}
func (s *boundsSink) Sphere()       {}

type areaSink struct {
	area      float64
	polySum   float64
	inPolygon bool
	inRing    bool
	hasFirst  bool
	x00, y00  float64
	x0, y0    float64
}

func (s *areaSink) Point(x, y float64) {
	if !s.inPolygon || !s.inRing || !isFinite(x) || !isFinite(y) {
		return
	}
	if !s.hasFirst {
		s.hasFirst = true
		s.x00, s.y00 = x, y
		s.x0, s.y0 = x, y
		return
	}
	// Shoelace relative to ring origin (x00, y00) for numerical stability.
	s.polySum += (s.x0-s.x00)*(y-s.y00) - (x-s.x00)*(s.y0-s.y00)
	s.x0, s.y0 = x, y
}

func (s *areaSink) LineStart() {
	if s.inPolygon {
		s.inRing = true
		s.hasFirst = false
	}
}

func (s *areaSink) LineEnd() {
	if s.inPolygon && s.inRing {
		s.inRing = false
		s.hasFirst = false
	}
}

func (s *areaSink) PolygonStart() {
	s.inPolygon = true
	s.polySum = 0
}

func (s *areaSink) PolygonEnd() {
	s.area += math.Abs(s.polySum) / 2
	s.inPolygon = false
	s.polySum = 0
}

func (s *areaSink) Sphere() {}

type centroidSink struct {
	// Tier 0: points
	x0, y0, z0 float64
	// Tier 1: lines
	x1, y1, z1 float64
	// Tier 2: polygons
	x2, y2, z2 float64

	// Per-polygon accumulator (handles holes & consistent positive weighting)
	px2, py2, pz2 float64

	inPolygon bool
	inLine    bool
	hasFirst  bool
	fx, fy    float64 // first point of ring/line
	px, py    float64 // previous point
}

func (s *centroidSink) Point(x, y float64) {
	if !isFinite(x) || !isFinite(y) {
		return
	}
	if s.inPolygon && s.inLine {
		s.x0 += x
		s.y0 += y
		s.z0++
		if !s.hasFirst {
			s.hasFirst = true
			s.fx, s.fy = x, y
			s.px, s.py = x, y
			return
		}
		// Line fallback contribution
		dx := x - s.px
		dy := y - s.py
		d := math.Hypot(dx, dy)
		if d > 0 {
			s.x1 += d * (s.px + x) / 2
			s.y1 += d * (s.py + y) / 2
			s.z1 += d
		}
		// Area-weighted triangle (fx, fy) - (px, py) - (x, y)
		c := (s.px-s.fx)*(y-s.fy) - (x-s.fx)*(s.py-s.fy)
		s.px2 += c * (s.fx + s.px + x) / 3
		s.py2 += c * (s.fy + s.py + y) / 3
		s.pz2 += c
		s.px, s.py = x, y
		return
	}

	if s.inLine {
		s.x0 += x
		s.y0 += y
		s.z0++
		if !s.hasFirst {
			s.hasFirst = true
			s.fx, s.fy = x, y
			s.px, s.py = x, y
			return
		}
		d := math.Hypot(x-s.px, y-s.py)
		if d > 0 {
			s.x1 += d * (s.px + x) / 2
			s.y1 += d * (s.py + y) / 2
			s.z1 += d
		}
		s.px, s.py = x, y
		return
	}

	// Standalone point
	s.x0 += x
	s.y0 += y
	s.z0++
}

func (s *centroidSink) LineStart() {
	s.inLine = true
	s.hasFirst = false
}

func (s *centroidSink) LineEnd() {
	if s.inPolygon && s.inLine && s.hasFirst {
		// Closing segment line fallback contribution
		d := math.Hypot(s.fx-s.px, s.fy-s.py)
		if d > 0 {
			s.x1 += d * (s.px + s.fx) / 2
			s.y1 += d * (s.py + s.fy) / 2
			s.z1 += d
		}
	}
	s.inLine = false
	s.hasFirst = false
}

func (s *centroidSink) PolygonStart() {
	s.inPolygon = true
	s.px2, s.py2, s.pz2 = 0, 0, 0
}

func (s *centroidSink) PolygonEnd() {
	if s.pz2 < 0 {
		s.x2 -= s.px2
		s.y2 -= s.py2
		s.z2 -= s.pz2
	} else if s.pz2 > 0 {
		s.x2 += s.px2
		s.y2 += s.py2
		s.z2 += s.pz2
	}
	s.inPolygon = false
	s.px2, s.py2, s.pz2 = 0, 0, 0
}

func (s *centroidSink) Sphere() {}

func (s *centroidSink) result() [2]float64 {
	if s.z2 != 0 {
		return [2]float64{s.x2 / s.z2, s.y2 / s.z2}
	}
	if s.z1 != 0 {
		return [2]float64{s.x1 / s.z1, s.y1 / s.z1}
	}
	if s.z0 != 0 {
		return [2]float64{s.x0 / s.z0, s.y0 / s.z0}
	}
	return [2]float64{math.NaN(), math.NaN()}
}
