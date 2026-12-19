package geo

// albersUsaZones holds the 3 sub-projections of the composite d3-geo albersUsa
// projection: Lower 48 states, Alaska inset, and Hawaii inset.
type albersUsaZones struct {
	lower48 *Projection
	alaska  *Projection
	hawaii  *Projection
}

func buildAlbersUsaZones(k, tx, ty, prec float64) *albersUsaZones {
	const eps = 1e-6

	lower48 := newBaseProjection(projConicEqualArea)
	lower48.rotate = [3]float64{96, 0, 0}
	lower48.center = [2]float64{-0.6, 38.7}
	lower48.parallels = [2]float64{29.5, 45.5}
	lower48.scale = k
	lower48.translate = [2]float64{tx, ty}
	lower48.precision = prec
	lower48.hasClipExtent = true
	lower48.clipExtent = [2][2]float64{
		{tx - 0.455*k, ty - 0.238*k},
		{tx + 0.455*k, ty + 0.238*k},
	}
	lower48.recompute()

	alaska := newBaseProjection(projConicEqualArea)
	alaska.rotate = [3]float64{154, 0, 0}
	alaska.center = [2]float64{-2, 58.5}
	alaska.parallels = [2]float64{55, 65}
	alaska.scale = k * 0.35
	alaska.translate = [2]float64{tx - 0.307*k, ty + 0.201*k}
	alaska.precision = prec
	alaska.hasClipExtent = true
	alaska.clipExtent = [2][2]float64{
		{tx - 0.425*k + eps, ty + 0.120*k + eps},
		{tx - 0.214*k - eps, ty + 0.234*k - eps},
	}
	alaska.recompute()

	hawaii := newBaseProjection(projConicEqualArea)
	hawaii.rotate = [3]float64{157, 0, 0}
	hawaii.center = [2]float64{-3, 19.9}
	hawaii.parallels = [2]float64{8, 18}
	hawaii.scale = k
	hawaii.translate = [2]float64{tx - 0.205*k, ty + 0.212*k}
	hawaii.precision = prec
	hawaii.hasClipExtent = true
	hawaii.clipExtent = [2][2]float64{
		{tx - 0.214*k + eps, ty + 0.166*k + eps},
		{tx - 0.115*k - eps, ty + 0.234*k - eps},
	}
	hawaii.recompute()

	return &albersUsaZones{
		lower48: lower48,
		alaska:  alaska,
		hawaii:  hawaii,
	}
}

func (z *albersUsaZones) project(lon, lat float64) (float64, float64, bool) {
	if z == nil {
		return 0, 0, false
	}
	for _, sub := range [3]*Projection{z.lower48, z.alaska, z.hawaii} {
		x, y, ok := sub.Project(lon, lat)
		if !ok {
			continue
		}
		ce := sub.clipExtent
		if x >= ce[0][0] && x <= ce[1][0] && y >= ce[0][1] && y <= ce[1][1] {
			return x, y, true
		}
	}
	return 0, 0, false
}

func (z *albersUsaZones) streamGeometry(g *Geometry, sink geoStream) {
	if z == nil || g == nil {
		return
	}
	z.lower48.streamTo(g, sink)
	z.alaska.streamTo(g, sink)
	z.hawaii.streamTo(g, sink)
}
