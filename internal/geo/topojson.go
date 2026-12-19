package geo

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"sort"
)

type topoTransform struct {
	Scale     [2]float64
	Translate [2]float64
	Present   bool
}

type topoGeometry struct {
	Type        string
	ID          any
	Properties  map[string]any
	Coordinates any // for Point / MultiPoint
	Arcs1       []int
	Arcs2       [][]int
	Arcs3       [][][]int
	Geometries  []*topoGeometry
	RawMap      map[string]any // metadata map passed to mesh filter(a, b)
}

type topoTopology struct {
	Transform topoTransform
	Objects   map[string]*topoGeometry
	Arcs      [][][2]float64 // decoded absolute coordinates
}

type rawTopologyJSON struct {
	Type      string                    `json:"type"`
	Transform *rawTopoTransformJSON     `json:"transform"`
	Objects   map[string]jsontext.Value `json:"objects"`
	Arcs      [][][]float64             `json:"arcs"`
}

type rawTopoTransformJSON struct {
	Scale     []float64 `json:"scale"`
	Translate []float64 `json:"translate"`
}

type rawTopoObjectJSON struct {
	Type        string           `json:"type"`
	ID          any              `json:"id"`
	Properties  map[string]any   `json:"properties"`
	Coordinates jsontext.Value   `json:"coordinates"`
	Arcs        jsontext.Value   `json:"arcs"`
	Geometries  []jsontext.Value `json:"geometries"`
}

// ParseTopoJSON decodes a TopoJSON v1 document and extracts the named object as
// a GeoJSON *FeatureCollection (equivalent to topojson.feature). If objectName
// is empty and the topology contains exactly one object, that object is used.
func ParseTopoJSON(raw []byte, objectName string) (*FeatureCollection, error) {
	topo, err := parseTopoJSONBytes(raw)
	if err != nil {
		return nil, err
	}
	return topoToFeatureCollection(topo, objectName)
}

// ParseTopoJSONMesh decodes a TopoJSON v1 document and returns a MultiLineString
// mesh of the named object's arcs (equivalent to topojson.mesh). If filter is
// non-nil, only arcs for which filter(a, b) returns true are included; if
// filter is nil, every referenced arc is included once.
func ParseTopoJSONMesh(raw []byte, objectName string, filter func(a, b map[string]any) bool) (*Geometry, error) {
	topo, err := parseTopoJSONBytes(raw)
	if err != nil {
		return nil, err
	}
	return topoToMesh(topo, objectName, filter)
}

// DecodeTopoJSONFeature converts a decoded map[string]any TopoJSON v1 topology
// into a GeoJSON *FeatureCollection for the specified objectName.
func DecodeTopoJSONFeature(topology map[string]any, objectName string) (*FeatureCollection, error) {
	topo, err := parseTopoJSONMap(topology)
	if err != nil {
		return nil, err
	}
	return topoToFeatureCollection(topo, objectName)
}

// DecodeTopoJSONMesh converts a decoded map[string]any TopoJSON v1 topology
// into a MultiLineString mesh Geometry for the specified objectName.
func DecodeTopoJSONMesh(topology map[string]any, objectName string) (*Geometry, error) {
	topo, err := parseTopoJSONMap(topology)
	if err != nil {
		return nil, err
	}
	return topoToMesh(topo, objectName, nil)
}

func parseTopoJSONBytes(raw []byte) (*topoTopology, error) {
	if len(raw) == 0 {
		return nil, errors.New("geo: empty TopoJSON input")
	}
	var doc rawTopologyJSON
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("geo: invalid TopoJSON: %w", err)
	}
	if doc.Type != "Topology" {
		return nil, fmt.Errorf("geo: expected TopoJSON type \"Topology\", got %q", doc.Type)
	}

	var tr topoTransform
	if doc.Transform != nil {
		if len(doc.Transform.Scale) < 2 || len(doc.Transform.Translate) < 2 {
			return nil, errors.New("geo: TopoJSON transform requires scale and translate of length >= 2")
		}
		tr = topoTransform{
			Scale:     [2]float64{doc.Transform.Scale[0], doc.Transform.Scale[1]},
			Translate: [2]float64{doc.Transform.Translate[0], doc.Transform.Translate[1]},
			Present:   true,
		}
	}

	arcs := make([][][2]float64, len(doc.Arcs))
	for i, rawArc := range doc.Arcs {
		decoded := make([][2]float64, len(rawArc))
		var accX, accY float64
		for j, pt := range rawArc {
			if len(pt) < 2 {
				return nil, fmt.Errorf("geo: TopoJSON arc[%d][%d] has fewer than 2 coordinates", i, j)
			}
			if tr.Present {
				accX += pt[0]
				accY += pt[1]
				decoded[j] = [2]float64{
					accX*tr.Scale[0] + tr.Translate[0],
					accY*tr.Scale[1] + tr.Translate[1],
				}
			} else {
				decoded[j] = [2]float64{pt[0], pt[1]}
			}
		}
		arcs[i] = decoded
	}

	objects := make(map[string]*topoGeometry, len(doc.Objects))
	// Sort object keys for deterministic error reporting.
	keys := make([]string, 0, len(doc.Objects))
	for k := range doc.Objects {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, name := range keys {
		g, err := parseTopoObjectBytes(doc.Objects[name])
		if err != nil {
			return nil, fmt.Errorf("geo: TopoJSON object %q: %w", name, err)
		}
		objects[name] = g
	}

	return &topoTopology{
		Transform: tr,
		Objects:   objects,
		Arcs:      arcs,
	}, nil
}

func parseTopoObjectBytes(raw jsontext.Value) (*topoGeometry, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return &topoGeometry{}, nil
	}
	var obj rawTopoObjectJSON
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, err
	}

	meta := map[string]any{
		"type": obj.Type,
	}
	if obj.ID != nil {
		meta["id"] = obj.ID
	}
	if obj.Properties != nil {
		meta["properties"] = obj.Properties
	}

	g := &topoGeometry{
		Type:       obj.Type,
		ID:         obj.ID,
		Properties: obj.Properties,
		RawMap:     meta,
	}

	switch obj.Type {
	case "", "null":
		return g, nil
	case "Point":
		pt, err := parseCoord(obj.Coordinates)
		if err != nil {
			return nil, err
		}
		g.Coordinates = pt
	case "MultiPoint":
		pts, err := parseCoordList(obj.Coordinates)
		if err != nil {
			return nil, err
		}
		g.Coordinates = pts
	case "LineString":
		var a []int
		if err := json.Unmarshal(obj.Arcs, &a); err != nil {
			return nil, fmt.Errorf("LineString arcs: %w", err)
		}
		g.Arcs1 = a
	case "MultiLineString", "Polygon":
		var a [][]int
		if err := json.Unmarshal(obj.Arcs, &a); err != nil {
			return nil, fmt.Errorf("%s arcs: %w", obj.Type, err)
		}
		g.Arcs2 = a
	case "MultiPolygon":
		var a [][][]int
		if err := json.Unmarshal(obj.Arcs, &a); err != nil {
			return nil, fmt.Errorf("MultiPolygon arcs: %w", err)
		}
		g.Arcs3 = a
	case "GeometryCollection":
		g.Geometries = make([]*topoGeometry, 0, len(obj.Geometries))
		for i, rg := range obj.Geometries {
			child, err := parseTopoObjectBytes(rg)
			if err != nil {
				return nil, fmt.Errorf("geometries[%d]: %w", i, err)
			}
			g.Geometries = append(g.Geometries, child)
		}
	default:
		return nil, fmt.Errorf("unsupported TopoJSON geometry type %q", obj.Type)
	}
	return g, nil
}

func parseTopoJSONMap(m map[string]any) (*topoTopology, error) {
	if m == nil {
		return nil, errors.New("geo: nil TopoJSON map")
	}
	t, _ := m["type"].(string)
	if t != "Topology" {
		return nil, fmt.Errorf("geo: expected TopoJSON type \"Topology\", got %q", t)
	}

	var tr topoTransform
	if rawTr, ok := m["transform"].(map[string]any); ok && rawTr != nil {
		scale, ok1 := toCoord(rawTr["scale"])
		translate, ok2 := toCoord(rawTr["translate"])
		if !ok1 || !ok2 {
			return nil, errors.New("geo: TopoJSON transform requires scale and translate")
		}
		tr = topoTransform{
			Scale:     scale,
			Translate: translate,
			Present:   true,
		}
	}

	var arcs [][][2]float64
	if rawArcs, ok := m["arcs"].([]any); ok {
		arcs = make([][][2]float64, len(rawArcs))
		for i, ra := range rawArcs {
			pts, ok := toCoordList(ra)
			if !ok {
				return nil, fmt.Errorf("geo: invalid TopoJSON arc[%d]", i)
			}
			if tr.Present {
				decoded := make([][2]float64, len(pts))
				var accX, accY float64
				for j, pt := range pts {
					accX += pt[0]
					accY += pt[1]
					decoded[j] = [2]float64{
						accX*tr.Scale[0] + tr.Translate[0],
						accY*tr.Scale[1] + tr.Translate[1],
					}
				}
				arcs[i] = decoded
			} else {
				arcs[i] = pts
			}
		}
	}

	objects := make(map[string]*topoGeometry)
	if rawObjs, ok := m["objects"].(map[string]any); ok {
		keys := make([]string, 0, len(rawObjs))
		for k := range rawObjs {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, name := range keys {
			om, ok := rawObjs[name].(map[string]any)
			if !ok {
				return nil, fmt.Errorf("geo: TopoJSON object %q is not an object", name)
			}
			g, err := parseTopoObjectMap(om)
			if err != nil {
				return nil, fmt.Errorf("geo: TopoJSON object %q: %w", name, err)
			}
			objects[name] = g
		}
	}

	return &topoTopology{
		Transform: tr,
		Objects:   objects,
		Arcs:      arcs,
	}, nil
}

func parseTopoObjectMap(m map[string]any) (*topoGeometry, error) {
	if m == nil {
		return &topoGeometry{}, nil
	}
	t, _ := m["type"].(string)
	props, _ := m["properties"].(map[string]any)
	g := &topoGeometry{
		Type:       t,
		ID:         m["id"],
		Properties: props,
		RawMap:     m,
	}

	switch t {
	case "", "null":
		return g, nil
	case "Point":
		pt, ok := toCoord(m["coordinates"])
		if !ok {
			return nil, errors.New("invalid Point coordinates")
		}
		g.Coordinates = pt
	case "MultiPoint":
		pts, ok := toCoordList(m["coordinates"])
		if !ok {
			return nil, errors.New("invalid MultiPoint coordinates")
		}
		g.Coordinates = pts
	case "LineString":
		a, ok := toIntSlice(m["arcs"])
		if !ok {
			return nil, errors.New("invalid LineString arcs")
		}
		g.Arcs1 = a
	case "MultiLineString", "Polygon":
		a, ok := toIntSlice2(m["arcs"])
		if !ok {
			return nil, fmt.Errorf("invalid %s arcs", t)
		}
		g.Arcs2 = a
	case "MultiPolygon":
		a, ok := toIntSlice3(m["arcs"])
		if !ok {
			return nil, errors.New("invalid MultiPolygon arcs")
		}
		g.Arcs3 = a
	case "GeometryCollection":
		if rawGeoms, ok := m["geometries"].([]any); ok {
			g.Geometries = make([]*topoGeometry, 0, len(rawGeoms))
			for i, rg := range rawGeoms {
				rm, _ := rg.(map[string]any)
				child, err := parseTopoObjectMap(rm)
				if err != nil {
					return nil, fmt.Errorf("geometries[%d]: %w", i, err)
				}
				g.Geometries = append(g.Geometries, child)
			}
		}
	default:
		return nil, fmt.Errorf("unsupported TopoJSON geometry type %q", t)
	}
	return g, nil
}

func toInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case int32:
		return int(n), true
	case float64:
		return int(n), true
	case float32:
		return int(n), true
	default:
		return 0, false
	}
}

func toIntSlice(v any) ([]int, bool) {
	switch s := v.(type) {
	case []int:
		return s, true
	case []any:
		out := make([]int, len(s))
		for i, item := range s {
			n, ok := toInt(item)
			if !ok {
				return nil, false
			}
			out[i] = n
		}
		return out, true
	default:
		return nil, false
	}
}

func toIntSlice2(v any) ([][]int, bool) {
	switch s := v.(type) {
	case [][]int:
		return s, true
	case []any:
		out := make([][]int, len(s))
		for i, item := range s {
			sub, ok := toIntSlice(item)
			if !ok {
				return nil, false
			}
			out[i] = sub
		}
		return out, true
	default:
		return nil, false
	}
}

func toIntSlice3(v any) ([][][]int, bool) {
	switch s := v.(type) {
	case [][][]int:
		return s, true
	case []any:
		out := make([][][]int, len(s))
		for i, item := range s {
			sub, ok := toIntSlice2(item)
			if !ok {
				return nil, false
			}
			out[i] = sub
		}
		return out, true
	default:
		return nil, false
	}
}

func resolveTopoObject(topo *topoTopology, objectName string) (*topoGeometry, error) {
	if objectName != "" {
		obj, ok := topo.Objects[objectName]
		if !ok {
			return nil, fmt.Errorf("geo: TopoJSON object %q not found", objectName)
		}
		return obj, nil
	}
	if len(topo.Objects) == 1 {
		for _, obj := range topo.Objects {
			return obj, nil
		}
	}
	return nil, fmt.Errorf("geo: TopoJSON objectName is required when topology has %d objects", len(topo.Objects))
}

func topoToFeatureCollection(topo *topoTopology, objectName string) (*FeatureCollection, error) {
	obj, err := resolveTopoObject(topo, objectName)
	if err != nil {
		return nil, err
	}

	if obj.Type == "GeometryCollection" {
		fc := &FeatureCollection{
			Type:     "FeatureCollection",
			Features: make([]*Feature, 0, len(obj.Geometries)),
		}
		for _, child := range obj.Geometries {
			f, err := topoObjectToFeature(topo, child)
			if err != nil {
				return nil, err
			}
			fc.Features = append(fc.Features, f)
		}
		return fc, nil
	}

	f, err := topoObjectToFeature(topo, obj)
	if err != nil {
		return nil, err
	}
	return &FeatureCollection{
		Type:     "FeatureCollection",
		Features: []*Feature{f},
	}, nil
}

func topoObjectToFeature(topo *topoTopology, obj *topoGeometry) (*Feature, error) {
	geom, err := topoObjectToGeometry(topo, obj)
	if err != nil {
		return nil, err
	}
	return &Feature{
		Type:       "Feature",
		ID:         obj.ID,
		Properties: obj.Properties,
		Geometry:   geom,
	}, nil
}

func topoTransformPoint(tr topoTransform, pt [2]float64) [2]float64 {
	if !tr.Present {
		return pt
	}
	return [2]float64{
		pt[0]*tr.Scale[0] + tr.Translate[0],
		pt[1]*tr.Scale[1] + tr.Translate[1],
	}
}

func topoDecodeLine(topo *topoTopology, arcIndices []int) ([][2]float64, error) {
	var points [][2]float64
	for _, idx := range arcIndices {
		if len(points) > 0 {
			points = points[:len(points)-1]
		}
		if idx >= 0 {
			if idx >= len(topo.Arcs) {
				return nil, fmt.Errorf("geo: TopoJSON arc index %d out of bounds (len=%d)", idx, len(topo.Arcs))
			}
			points = append(points, topo.Arcs[idx]...)
		} else {
			revIdx := ^idx // -(idx + 1)
			if revIdx < 0 || revIdx >= len(topo.Arcs) {
				return nil, fmt.Errorf("geo: TopoJSON reversed arc index %d (~%d) out of bounds (len=%d)", idx, revIdx, len(topo.Arcs))
			}
			arc := topo.Arcs[revIdx]
			for i := len(arc) - 1; i >= 0; i-- {
				points = append(points, arc[i])
			}
		}
	}
	return points, nil
}

func topoDecodeRing(topo *topoTopology, arcIndices []int) ([][2]float64, error) {
	points, err := topoDecodeLine(topo, arcIndices)
	if err != nil {
		return nil, err
	}
	for len(points) > 0 && len(points) < 4 {
		points = append(points, points[0])
	}
	return points, nil
}

func topoObjectToGeometry(topo *topoTopology, obj *topoGeometry) (*Geometry, error) {
	if obj == nil || obj.Type == "" || obj.Type == "null" {
		return nil, nil
	}
	switch obj.Type {
	case "Point":
		pt := obj.Coordinates.([2]float64)
		return &Geometry{
			Type:  "Point",
			Point: topoTransformPoint(topo.Transform, pt),
		}, nil
	case "MultiPoint":
		rawPts := obj.Coordinates.([][2]float64)
		pts := make([][2]float64, len(rawPts))
		for i, pt := range rawPts {
			pts[i] = topoTransformPoint(topo.Transform, pt)
		}
		return &Geometry{
			Type:       "MultiPoint",
			MultiPoint: pts,
		}, nil
	case "LineString":
		pts, err := topoDecodeLine(topo, obj.Arcs1)
		if err != nil {
			return nil, err
		}
		return &Geometry{
			Type:       "LineString",
			LineString: pts,
		}, nil
	case "MultiLineString":
		lines := make([][][2]float64, len(obj.Arcs2))
		for i, a := range obj.Arcs2 {
			line, err := topoDecodeLine(topo, a)
			if err != nil {
				return nil, err
			}
			lines[i] = line
		}
		return &Geometry{
			Type:            "MultiLineString",
			MultiLineString: lines,
		}, nil
	case "Polygon":
		rings := make([][][2]float64, len(obj.Arcs2))
		for i, a := range obj.Arcs2 {
			ring, err := topoDecodeRing(topo, a)
			if err != nil {
				return nil, err
			}
			rings[i] = ring
		}
		return &Geometry{
			Type:    "Polygon",
			Polygon: rings,
		}, nil
	case "MultiPolygon":
		polys := make([][][][2]float64, len(obj.Arcs3))
		for i, polyArcs := range obj.Arcs3 {
			rings := make([][][2]float64, len(polyArcs))
			for j, a := range polyArcs {
				ring, err := topoDecodeRing(topo, a)
				if err != nil {
					return nil, err
				}
				rings[j] = ring
			}
			polys[i] = rings
		}
		return &Geometry{
			Type:         "MultiPolygon",
			MultiPolygon: polys,
		}, nil
	case "GeometryCollection":
		geoms := make([]*Geometry, 0, len(obj.Geometries))
		for _, child := range obj.Geometries {
			cg, err := topoObjectToGeometry(topo, child)
			if err != nil {
				return nil, err
			}
			if cg != nil {
				geoms = append(geoms, cg)
			}
		}
		return &Geometry{
			Type:       "GeometryCollection",
			Geometries: geoms,
		}, nil
	default:
		return nil, fmt.Errorf("geo: unsupported TopoJSON geometry type %q", obj.Type)
	}
}

func topoToMesh(topo *topoTopology, objectName string, filter func(a, b map[string]any) bool) (*Geometry, error) {
	var selectedArcs []int

	if objectName == "" && len(topo.Objects) != 1 {
		if filter != nil {
			return nil, fmt.Errorf("geo: TopoJSON objectName is required with mesh filter when topology has %d objects", len(topo.Objects))
		}
		selectedArcs = make([]int, len(topo.Arcs))
		for i := range topo.Arcs {
			selectedArcs[i] = i
		}
	} else {
		obj, err := resolveTopoObject(topo, objectName)
		if err != nil {
			return nil, err
		}

		geomsByArc := make([][]*topoGeometry, len(topo.Arcs))
		var seenOrder []int
		seen := make([]bool, len(topo.Arcs))

		var recordArc func(idx int, owner *topoGeometry) error
		recordArc = func(idx int, owner *topoGeometry) error {
			canon := idx
			if canon < 0 {
				canon = ^canon
			}
			if canon < 0 || canon >= len(topo.Arcs) {
				return fmt.Errorf("geo: TopoJSON arc index %d out of bounds (len=%d)", idx, len(topo.Arcs))
			}
			if !seen[canon] {
				seen[canon] = true
				seenOrder = append(seenOrder, canon)
			}
			geomsByArc[canon] = append(geomsByArc[canon], owner)
			return nil
		}

		var visit func(o *topoGeometry) error
		visit = func(o *topoGeometry) error {
			if o == nil {
				return nil
			}
			switch o.Type {
			case "LineString":
				for _, idx := range o.Arcs1 {
					if err := recordArc(idx, o); err != nil {
						return err
					}
				}
			case "MultiLineString", "Polygon":
				for _, ring := range o.Arcs2 {
					for _, idx := range ring {
						if err := recordArc(idx, o); err != nil {
							return err
						}
					}
				}
			case "MultiPolygon":
				for _, poly := range o.Arcs3 {
					for _, ring := range poly {
						for _, idx := range ring {
							if err := recordArc(idx, o); err != nil {
								return err
							}
						}
					}
				}
			case "GeometryCollection":
				for _, child := range o.Geometries {
					if err := visit(child); err != nil {
						return err
					}
				}
			}
			return nil
		}

		if err := visit(obj); err != nil {
			return nil, err
		}

		for _, canon := range seenOrder {
			geoms := geomsByArc[canon]
			if filter == nil {
				selectedArcs = append(selectedArcs, canon)
			} else if len(geoms) == 1 {
				if filter(geoms[0].RawMap, geoms[0].RawMap) {
					selectedArcs = append(selectedArcs, canon)
				}
			} else if len(geoms) >= 2 {
				if filter(geoms[0].RawMap, geoms[1].RawMap) {
					selectedArcs = append(selectedArcs, canon)
				}
			}
		}
	}

	stitched := stitchTopoArcs(topo, selectedArcs)
	lines := make([][][2]float64, 0, len(stitched))
	for _, arcSeq := range stitched {
		line, err := topoDecodeLine(topo, arcSeq)
		if err != nil {
			return nil, err
		}
		if len(line) > 0 {
			lines = append(lines, line)
		}
	}
	return &Geometry{
		Type:            "MultiLineString",
		MultiLineString: lines,
	}, nil
}

type stitchFragment struct {
	arcs  []int
	start [2]float64
	end   [2]float64
	alive bool
}

// stitchTopoArcs joins contiguous TopoJSON arcs into longer arc chains
// deterministically, matching topojson-client/src/stitch.js.
func stitchTopoArcs(topo *topoTopology, arcs []int) [][]int {
	if len(arcs) == 0 {
		return nil
	}

	fragmentByStart := make(map[[2]float64]*stitchFragment, len(arcs))
	fragmentByEnd := make(map[[2]float64]*stitchFragment, len(arcs))
	var fragments []*stitchFragment

	arcEnds := func(i int) (start, end [2]float64, ok bool) {
		canon := i
		if canon < 0 {
			canon = ^canon
		}
		if canon < 0 || canon >= len(topo.Arcs) || len(topo.Arcs[canon]) == 0 {
			return [2]float64{}, [2]float64{}, false
		}
		arc := topo.Arcs[canon]
		if i >= 0 {
			return arc[0], arc[len(arc)-1], true
		}
		return arc[len(arc)-1], arc[0], true
	}

	reverseArcSeq := func(seq []int) {
		for l, r := 0, len(seq)-1; l < r; l, r = l+1, r-1 {
			seq[l], seq[r] = ^seq[r], ^seq[l]
		}
		if len(seq)%2 == 1 {
			m := len(seq) / 2
			seq[m] = ^seq[m]
		}
	}

	// Process non-closed arcs first, then closed loops, matching topojson-client.
	ordered := make([]int, 0, len(arcs))
	var closed []int
	for _, idx := range arcs {
		s, e, ok := arcEnds(idx)
		if !ok {
			continue
		}
		if s == e {
			closed = append(closed, idx)
		} else {
			ordered = append(ordered, idx)
		}
	}
	ordered = append(ordered, closed...)

	for _, idx := range ordered {
		start, end, ok := arcEnds(idx)
		if !ok {
			continue
		}

		f := fragmentByEnd[start]
		g := fragmentByStart[end]

		if f != nil || g != nil {
			if f != nil && g != nil {
				delete(fragmentByEnd, f.end)
				delete(fragmentByStart, g.start)
				if f == g {
					f.arcs = append(f.arcs, idx)
					f.end = end
					// Closed loop; leave alive without re-indexing.
				} else {
					delete(fragmentByStart, f.start)
					delete(fragmentByEnd, g.end)
					f.arcs = append(f.arcs, idx)
					f.arcs = append(f.arcs, g.arcs...)
					f.end = g.end
					g.alive = false
					if f.start != f.end {
						fragmentByStart[f.start] = f
						fragmentByEnd[f.end] = f
					}
				}
			} else if f != nil {
				delete(fragmentByEnd, f.end)
				f.arcs = append(f.arcs, idx)
				f.end = end
				if f.start == f.end {
					delete(fragmentByStart, f.start)
				} else {
					fragmentByEnd[f.end] = f
				}
			} else { // g != nil
				delete(fragmentByStart, g.start)
				g.arcs = append([]int{idx}, g.arcs...)
				g.start = start
				if g.start == g.end {
					delete(fragmentByEnd, g.end)
				} else {
					fragmentByStart[g.start] = g
				}
			}
			continue
		}

		// Try reversing if start matches another start or end matches another end.
		fStart := fragmentByStart[start]
		gEnd := fragmentByEnd[end]
		if fStart != nil && gEnd != nil {
			delete(fragmentByStart, fStart.start)
			delete(fragmentByEnd, gEnd.end)
			if fStart == gEnd {
				fStart.arcs = append(fStart.arcs, ^idx)
				fStart.end = start
			} else {
				delete(fragmentByEnd, fStart.end)
				delete(fragmentByStart, gEnd.start)
				reverseArcSeq(fStart.arcs)
				fStart.start, fStart.end = fStart.end, fStart.start
				fStart.arcs = append(fStart.arcs, idx)
				reverseArcSeq(gEnd.arcs)
				gEnd.start, gEnd.end = gEnd.end, gEnd.start
				fStart.arcs = append(fStart.arcs, gEnd.arcs...)
				fStart.end = gEnd.end
				gEnd.alive = false
				if fStart.start != fStart.end {
					fragmentByStart[fStart.start] = fStart
					fragmentByEnd[fStart.end] = fStart
				}
			}
			continue
		} else if fStart != nil {
			delete(fragmentByStart, fStart.start)
			fStart.arcs = append([]int{^idx}, fStart.arcs...)
			fStart.start = end
			if fStart.start == fStart.end {
				delete(fragmentByEnd, fStart.end)
			} else {
				fragmentByStart[fStart.start] = fStart
			}
			continue
		} else if gEnd != nil {
			delete(fragmentByEnd, gEnd.end)
			gEnd.arcs = append(gEnd.arcs, ^idx)
			gEnd.end = start
			if gEnd.start == gEnd.end {
				delete(fragmentByStart, gEnd.start)
			} else {
				fragmentByEnd[gEnd.end] = gEnd
			}
			continue
		}

		nf := &stitchFragment{
			arcs:  []int{idx},
			start: start,
			end:   end,
			alive: true,
		}
		fragments = append(fragments, nf)
		if start != end {
			fragmentByStart[start] = nf
			fragmentByEnd[end] = nf
		}
	}

	out := make([][]int, 0, len(fragments))
	for _, f := range fragments {
		if f.alive && len(f.arcs) > 0 {
			out = append(out, f.arcs)
		}
	}
	return out
}
