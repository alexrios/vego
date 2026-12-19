package geo

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"math"
)

// Geometry represents a GeoJSON geometry object (all 7 RFC 7946 types plus the
// d3-geo "Sphere" pseudo-geometry).
type Geometry struct {
	Type            string           `json:"type"`
	Point           [2]float64       `json:"-"`
	MultiPoint      [][2]float64     `json:"-"`
	LineString      [][2]float64     `json:"-"`
	MultiLineString [][][2]float64   `json:"-"`
	Polygon         [][][2]float64   `json:"-"`
	MultiPolygon    [][][][2]float64 `json:"-"`
	Geometries      []*Geometry      `json:"geometries,omitempty"`
}

// Feature represents a GeoJSON Feature object.
type Feature struct {
	Type       string         `json:"type"`
	ID         any            `json:"id,omitempty"`
	Properties map[string]any `json:"properties,omitempty"`
	Geometry   *Geometry      `json:"geometry"`
}

// FeatureCollection represents a GeoJSON FeatureCollection object.
type FeatureCollection struct {
	Type     string     `json:"type"`
	Features []*Feature `json:"features"`
}

type rawGeoJSON struct {
	Type        string           `json:"type"`
	ID          any              `json:"id"`
	Properties  map[string]any   `json:"properties"`
	Geometry    jsontext.Value   `json:"geometry"`
	Features    []jsontext.Value `json:"features"`
	Coordinates jsontext.Value   `json:"coordinates"`
	Geometries  []jsontext.Value `json:"geometries"`
}

// ParseGeoJSON parses a GeoJSON document (FeatureCollection, Feature, or bare
// Geometry) and returns it normalized as a *FeatureCollection.
func ParseGeoJSON(raw []byte) (*FeatureCollection, error) {
	if len(raw) == 0 {
		return nil, errors.New("geo: empty GeoJSON input")
	}
	var doc rawGeoJSON
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("geo: invalid GeoJSON: %w", err)
	}

	switch doc.Type {
	case "FeatureCollection":
		fc := &FeatureCollection{
			Type:     "FeatureCollection",
			Features: make([]*Feature, 0, len(doc.Features)),
		}
		for i, rf := range doc.Features {
			f, err := parseFeatureBytes(rf)
			if err != nil {
				return nil, fmt.Errorf("geo: feature[%d]: %w", i, err)
			}
			fc.Features = append(fc.Features, f)
		}
		return fc, nil

	case "Feature":
		f, err := parseFeatureFromRaw(&doc)
		if err != nil {
			return nil, err
		}
		return &FeatureCollection{
			Type:     "FeatureCollection",
			Features: []*Feature{f},
		}, nil

	case "Point", "MultiPoint", "LineString", "MultiLineString",
		"Polygon", "MultiPolygon", "GeometryCollection", "Sphere":
		g, err := parseGeometryFromRaw(&doc)
		if err != nil {
			return nil, err
		}
		return &FeatureCollection{
			Type: "FeatureCollection",
			Features: []*Feature{
				{
					Type:     "Feature",
					Geometry: g,
				},
			},
		}, nil

	default:
		return nil, fmt.Errorf("geo: unsupported GeoJSON type %q", doc.Type)
	}
}

// ParseGeometry parses a single GeoJSON Geometry object.
func ParseGeometry(raw []byte) (*Geometry, error) {
	if len(raw) == 0 {
		return nil, errors.New("geo: empty Geometry input")
	}
	var doc rawGeoJSON
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("geo: invalid Geometry JSON: %w", err)
	}
	return parseGeometryFromRaw(&doc)
}

func parseFeatureBytes(raw []byte) (*Feature, error) {
	var doc rawGeoJSON
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	if doc.Type != "" && doc.Type != "Feature" {
		return nil, fmt.Errorf("expected Feature, got %q", doc.Type)
	}
	return parseFeatureFromRaw(&doc)
}

func parseFeatureFromRaw(doc *rawGeoJSON) (*Feature, error) {
	f := &Feature{
		Type:       "Feature",
		ID:         doc.ID,
		Properties: doc.Properties,
	}
	if len(doc.Geometry) > 0 && string(doc.Geometry) != "null" {
		g, err := ParseGeometry(doc.Geometry)
		if err != nil {
			return nil, err
		}
		f.Geometry = g
	}
	return f, nil
}

func parseGeometryFromRaw(doc *rawGeoJSON) (*Geometry, error) {
	switch doc.Type {
	case "Sphere":
		return &Geometry{Type: "Sphere"}, nil

	case "Point":
		pt, err := parseCoord(doc.Coordinates)
		if err != nil {
			return nil, fmt.Errorf("Point coordinates: %w", err)
		}
		return &Geometry{Type: "Point", Point: pt}, nil

	case "MultiPoint":
		pts, err := parseCoordList(doc.Coordinates)
		if err != nil {
			return nil, fmt.Errorf("MultiPoint coordinates: %w", err)
		}
		return &Geometry{Type: "MultiPoint", MultiPoint: pts}, nil

	case "LineString":
		pts, err := parseCoordList(doc.Coordinates)
		if err != nil {
			return nil, fmt.Errorf("LineString coordinates: %w", err)
		}
		return &Geometry{Type: "LineString", LineString: pts}, nil

	case "MultiLineString":
		lines, err := parseCoordList2(doc.Coordinates)
		if err != nil {
			return nil, fmt.Errorf("MultiLineString coordinates: %w", err)
		}
		return &Geometry{Type: "MultiLineString", MultiLineString: lines}, nil

	case "Polygon":
		rings, err := parseCoordList2(doc.Coordinates)
		if err != nil {
			return nil, fmt.Errorf("Polygon coordinates: %w", err)
		}
		return &Geometry{Type: "Polygon", Polygon: rings}, nil

	case "MultiPolygon":
		polys, err := parseCoordList3(doc.Coordinates)
		if err != nil {
			return nil, fmt.Errorf("MultiPolygon coordinates: %w", err)
		}
		return &Geometry{Type: "MultiPolygon", MultiPolygon: polys}, nil

	case "GeometryCollection":
		geoms := make([]*Geometry, 0, len(doc.Geometries))
		for i, rg := range doc.Geometries {
			if len(rg) == 0 || string(rg) == "null" {
				continue
			}
			g, err := ParseGeometry(rg)
			if err != nil {
				return nil, fmt.Errorf("GeometryCollection[%d]: %w", i, err)
			}
			geoms = append(geoms, g)
		}
		return &Geometry{Type: "GeometryCollection", Geometries: geoms}, nil

	default:
		return nil, fmt.Errorf("geo: unsupported Geometry type %q", doc.Type)
	}
}

func parseCoord(raw jsontext.Value) ([2]float64, error) {
	var c []float64
	if err := json.Unmarshal(raw, &c); err != nil {
		return [2]float64{}, err
	}
	if len(c) < 2 {
		return [2]float64{}, fmt.Errorf("coordinate must have at least 2 elements, got %d", len(c))
	}
	return [2]float64{c[0], c[1]}, nil
}

func parseCoordList(raw jsontext.Value) ([][2]float64, error) {
	var cs [][]float64
	if err := json.Unmarshal(raw, &cs); err != nil {
		return nil, err
	}
	out := make([][2]float64, len(cs))
	for i, c := range cs {
		if len(c) < 2 {
			return nil, fmt.Errorf("coordinate[%d] must have at least 2 elements, got %d", i, len(c))
		}
		out[i] = [2]float64{c[0], c[1]}
	}
	return out, nil
}

func parseCoordList2(raw jsontext.Value) ([][][2]float64, error) {
	var cs [][][]float64
	if err := json.Unmarshal(raw, &cs); err != nil {
		return nil, err
	}
	out := make([][][2]float64, len(cs))
	for i, ring := range cs {
		r := make([][2]float64, len(ring))
		for j, c := range ring {
			if len(c) < 2 {
				return nil, fmt.Errorf("coordinate[%d][%d] must have at least 2 elements, got %d", i, j, len(c))
			}
			r[j] = [2]float64{c[0], c[1]}
		}
		out[i] = r
	}
	return out, nil
}

func parseCoordList3(raw jsontext.Value) ([][][][2]float64, error) {
	var cs [][][][]float64
	if err := json.Unmarshal(raw, &cs); err != nil {
		return nil, err
	}
	out := make([][][][2]float64, len(cs))
	for i, poly := range cs {
		p := make([][][2]float64, len(poly))
		for j, ring := range poly {
			r := make([][2]float64, len(ring))
			for k, c := range ring {
				if len(c) < 2 {
					return nil, fmt.Errorf("coordinate[%d][%d][%d] must have at least 2 elements, got %d", i, j, k, len(c))
				}
				r[k] = [2]float64{c[0], c[1]}
			}
			p[j] = r
		}
		out[i] = p
	}
	return out, nil
}

// ExtractGeometry converts a *Geometry, *Feature, *FeatureCollection, or
// decoded map[string]any GeoJSON object (or data row carrying a "geometry"
// field) into a *Geometry.
func ExtractGeometry(v any) (*Geometry, bool) {
	if v == nil {
		return nil, false
	}
	switch x := v.(type) {
	case *Geometry:
		if x == nil {
			return nil, false
		}
		return x, true
	case Geometry:
		g := x
		return &g, true
	case *Feature:
		if x == nil || x.Geometry == nil {
			return nil, false
		}
		return x.Geometry, true
	case Feature:
		if x.Geometry == nil {
			return nil, false
		}
		return x.Geometry, true
	case *FeatureCollection:
		if x == nil {
			return nil, false
		}
		return featureCollectionToGeometry(x), true
	case FeatureCollection:
		return featureCollectionToGeometry(&x), true
	case map[string]any:
		return extractGeometryFromMap(x)
	case []byte:
		fc, err := ParseGeoJSON(x)
		if err != nil {
			return nil, false
		}
		return featureCollectionToGeometry(fc), true
	default:
		return nil, false
	}
}

func featureCollectionToGeometry(fc *FeatureCollection) *Geometry {
	geoms := make([]*Geometry, 0, len(fc.Features))
	for _, f := range fc.Features {
		if f != nil && f.Geometry != nil {
			geoms = append(geoms, f.Geometry)
		}
	}
	return &Geometry{
		Type:       "GeometryCollection",
		Geometries: geoms,
	}
}

func extractGeometryFromMap(m map[string]any) (*Geometry, bool) {
	t, _ := m["type"].(string)
	switch t {
	case "Sphere":
		return &Geometry{Type: "Sphere"}, true
	case "Point":
		pt, ok := toCoord(m["coordinates"])
		if !ok {
			return nil, false
		}
		return &Geometry{Type: "Point", Point: pt}, true
	case "MultiPoint":
		pts, ok := toCoordList(m["coordinates"])
		if !ok {
			return nil, false
		}
		return &Geometry{Type: "MultiPoint", MultiPoint: pts}, true
	case "LineString":
		pts, ok := toCoordList(m["coordinates"])
		if !ok {
			return nil, false
		}
		return &Geometry{Type: "LineString", LineString: pts}, true
	case "MultiLineString":
		lines, ok := toCoordList2(m["coordinates"])
		if !ok {
			return nil, false
		}
		return &Geometry{Type: "MultiLineString", MultiLineString: lines}, true
	case "Polygon":
		rings, ok := toCoordList2(m["coordinates"])
		if !ok {
			return nil, false
		}
		return &Geometry{Type: "Polygon", Polygon: rings}, true
	case "MultiPolygon":
		polys, ok := toCoordList3(m["coordinates"])
		if !ok {
			return nil, false
		}
		return &Geometry{Type: "MultiPolygon", MultiPolygon: polys}, true
	case "GeometryCollection":
		rawGeoms, ok := m["geometries"].([]any)
		if !ok {
			if gs, ok2 := m["geometries"].([]*Geometry); ok2 {
				return &Geometry{Type: "GeometryCollection", Geometries: gs}, true
			}
			return &Geometry{Type: "GeometryCollection"}, true
		}
		geoms := make([]*Geometry, 0, len(rawGeoms))
		for _, rg := range rawGeoms {
			if g, ok := ExtractGeometry(rg); ok {
				geoms = append(geoms, g)
			}
		}
		return &Geometry{Type: "GeometryCollection", Geometries: geoms}, true
	case "Feature":
		return ExtractGeometry(m["geometry"])
	case "FeatureCollection":
		fc, ok := extractFeatureCollectionFromMap(m)
		if !ok {
			return nil, false
		}
		return featureCollectionToGeometry(fc), true
	default:
		// Support generic row objects containing a "geometry" field.
		if geomVal, exists := m["geometry"]; exists && geomVal != nil {
			return ExtractGeometry(geomVal)
		}
		return nil, false
	}
}

// ExtractFeatureCollection converts a *FeatureCollection, *Feature, *Geometry,
// slice of features/geometries, or decoded map[string]any GeoJSON object into a
// *FeatureCollection.
func ExtractFeatureCollection(v any) (*FeatureCollection, bool) {
	if v == nil {
		return nil, false
	}
	switch x := v.(type) {
	case *FeatureCollection:
		if x == nil {
			return nil, false
		}
		return x, true
	case FeatureCollection:
		fc := x
		return &fc, true
	case *Feature:
		if x == nil {
			return nil, false
		}
		return &FeatureCollection{Type: "FeatureCollection", Features: []*Feature{x}}, true
	case Feature:
		f := x
		return &FeatureCollection{Type: "FeatureCollection", Features: []*Feature{&f}}, true
	case *Geometry:
		if x == nil {
			return nil, false
		}
		return &FeatureCollection{
			Type:     "FeatureCollection",
			Features: []*Feature{{Type: "Feature", Geometry: x}},
		}, true
	case Geometry:
		g := x
		return &FeatureCollection{
			Type:     "FeatureCollection",
			Features: []*Feature{{Type: "Feature", Geometry: &g}},
		}, true
	case []*Feature:
		return &FeatureCollection{Type: "FeatureCollection", Features: x}, true
	case []any:
		features := make([]*Feature, 0, len(x))
		for _, item := range x {
			if fc, ok := ExtractFeatureCollection(item); ok {
				features = append(features, fc.Features...)
			}
		}
		if len(features) == 0 && len(x) > 0 {
			return nil, false
		}
		return &FeatureCollection{Type: "FeatureCollection", Features: features}, true
	case map[string]any:
		return extractFeatureCollectionFromMap(x)
	case []byte:
		fc, err := ParseGeoJSON(x)
		if err != nil {
			return nil, false
		}
		return fc, true
	default:
		return nil, false
	}
}

func extractFeatureCollectionFromMap(m map[string]any) (*FeatureCollection, bool) {
	t, _ := m["type"].(string)
	switch t {
	case "FeatureCollection":
		fc := &FeatureCollection{Type: "FeatureCollection"}
		switch rawFeats := m["features"].(type) {
		case []any:
			fc.Features = make([]*Feature, 0, len(rawFeats))
			for _, rf := range rawFeats {
				if f, ok := extractFeature(rf); ok {
					fc.Features = append(fc.Features, f)
				}
			}
		case []*Feature:
			fc.Features = rawFeats
		case []map[string]any:
			fc.Features = make([]*Feature, 0, len(rawFeats))
			for _, rf := range rawFeats {
				if f, ok := extractFeatureFromMap(rf); ok {
					fc.Features = append(fc.Features, f)
				}
			}
		}
		return fc, true
	case "Feature":
		f, ok := extractFeatureFromMap(m)
		if !ok {
			return nil, false
		}
		return &FeatureCollection{Type: "FeatureCollection", Features: []*Feature{f}}, true
	default:
		g, ok := extractGeometryFromMap(m)
		if !ok {
			return nil, false
		}
		return &FeatureCollection{
			Type:     "FeatureCollection",
			Features: []*Feature{{Type: "Feature", Geometry: g}},
		}, true
	}
}

func extractFeature(v any) (*Feature, bool) {
	switch x := v.(type) {
	case *Feature:
		if x == nil {
			return nil, false
		}
		return x, true
	case Feature:
		f := x
		return &f, true
	case map[string]any:
		return extractFeatureFromMap(x)
	default:
		g, ok := ExtractGeometry(v)
		if !ok {
			return nil, false
		}
		return &Feature{Type: "Feature", Geometry: g}, true
	}
}

func extractFeatureFromMap(m map[string]any) (*Feature, bool) {
	f := &Feature{
		Type: "Feature",
		ID:   m["id"],
	}
	if props, ok := m["properties"].(map[string]any); ok {
		f.Properties = props
	}
	if geomVal, exists := m["geometry"]; exists && geomVal != nil {
		if g, ok := ExtractGeometry(geomVal); ok {
			f.Geometry = g
		}
	} else if t, _ := m["type"].(string); t != "" && t != "Feature" {
		if g, ok := extractGeometryFromMap(m); ok {
			f.Geometry = g
		}
	}
	return f, true
}

func toFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case int32:
		return float64(n), true
	case uint:
		return float64(n), true
	case uint64:
		return float64(n), true
	case uint32:
		return float64(n), true
	default:
		return 0, false
	}
}

func toCoord(v any) ([2]float64, bool) {
	switch c := v.(type) {
	case [2]float64:
		return c, true
	case []float64:
		if len(c) < 2 {
			return [2]float64{}, false
		}
		return [2]float64{c[0], c[1]}, true
	case []any:
		if len(c) < 2 {
			return [2]float64{}, false
		}
		x, ok1 := toFloat64(c[0])
		y, ok2 := toFloat64(c[1])
		if !ok1 || !ok2 {
			return [2]float64{}, false
		}
		return [2]float64{x, y}, true
	default:
		return [2]float64{}, false
	}
}

func toCoordList(v any) ([][2]float64, bool) {
	switch cs := v.(type) {
	case [][2]float64:
		return cs, true
	case [][]float64:
		out := make([][2]float64, len(cs))
		for i, c := range cs {
			if len(c) < 2 {
				return nil, false
			}
			out[i] = [2]float64{c[0], c[1]}
		}
		return out, true
	case []any:
		out := make([][2]float64, len(cs))
		for i, item := range cs {
			pt, ok := toCoord(item)
			if !ok {
				return nil, false
			}
			out[i] = pt
		}
		return out, true
	default:
		return nil, false
	}
}

func toCoordList2(v any) ([][][2]float64, bool) {
	switch cs := v.(type) {
	case [][][2]float64:
		return cs, true
	case []any:
		out := make([][][2]float64, len(cs))
		for i, item := range cs {
			ring, ok := toCoordList(item)
			if !ok {
				return nil, false
			}
			out[i] = ring
		}
		return out, true
	default:
		return nil, false
	}
}

func toCoordList3(v any) ([][][][2]float64, bool) {
	switch cs := v.(type) {
	case [][][][2]float64:
		return cs, true
	case []any:
		out := make([][][][2]float64, len(cs))
		for i, item := range cs {
			poly, ok := toCoordList2(item)
			if !ok {
				return nil, false
			}
			out[i] = poly
		}
		return out, true
	default:
		return nil, false
	}
}

// Graticule returns a MultiLineString Geometry representing a geographic
// graticule grid of meridians and parallels spaced by stepLon and stepLat
// degrees (defaulting to 10 degrees when <= 0).
func Graticule(stepLon, stepLat float64) *Geometry {
	if stepLon <= 0 || math.IsNaN(stepLon) || math.IsInf(stepLon, 0) {
		stepLon = 10
	}
	if stepLat <= 0 || math.IsNaN(stepLat) || math.IsInf(stepLat, 0) {
		stepLat = 10
	}
	const precision = 2.5
	const eps = 1e-6

	var lines [][][2]float64

	// Meridians: [-180, 180) by stepLon.
	// Major meridians (multiples of 90) extend to [-90, 90]; minor meridians to [-80, 80].
	x0 := math.Ceil(-180/stepLon) * stepLon
	for lon := x0; lon < 180-eps; lon += stepLon {
		yMin, yMax := -80.0, 80.0
		if math.Abs(math.Mod(lon, 90)) < eps {
			yMin, yMax = -90.0, 90.0
		}
		line := make([][2]float64, 0, int((yMax-yMin)/precision)+2)
		for lat := yMin; lat < yMax-eps; lat += precision {
			line = append(line, [2]float64{lon, lat})
		}
		line = append(line, [2]float64{lon, yMax})
		lines = append(lines, line)
	}

	// Parallels: (-80, 80) or [-80, 80] by stepLat, spanning [-180, 180].
	y0 := math.Ceil(-80/stepLat) * stepLat
	for lat := y0; lat <= 80+eps; lat += stepLat {
		if lat <= -90+eps || lat >= 90-eps {
			continue
		}
		line := make([][2]float64, 0, int(360/precision)+2)
		for lon := -180.0; lon < 180-eps; lon += precision {
			line = append(line, [2]float64{lon, lat})
		}
		line = append(line, [2]float64{180, lat})
		lines = append(lines, line)
	}

	return &Geometry{
		Type:            "MultiLineString",
		MultiLineString: lines,
	}
}
