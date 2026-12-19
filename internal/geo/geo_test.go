package geo

import (
	json "encoding/json/v2"
	"math"
	"strings"
	"sync"
	"testing"
)

func almostEqual(a, b, tol float64) bool {
	return math.Abs(a-b) <= tol
}

// --- 1. GeoJSON Tests ---

func TestParseGeoJSONAllTypes(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		wantType string
		check    func(t *testing.T, g *Geometry)
	}{
		{
			name:     "Point_with_altitude",
			input:    `{"type":"Point","coordinates":[-73.9857,40.7484,10.5]}`,
			wantType: "Point",
			check: func(t *testing.T, g *Geometry) {
				if g.Point != [2]float64{-73.9857, 40.7484} {
					t.Fatalf("got %v", g.Point)
				}
			},
		},
		{
			name:     "MultiPoint",
			input:    `{"type":"MultiPoint","coordinates":[[0,0],[10,20]]}`,
			wantType: "MultiPoint",
			check: func(t *testing.T, g *Geometry) {
				if len(g.MultiPoint) != 2 || g.MultiPoint[1] != [2]float64{10, 20} {
					t.Fatalf("got %v", g.MultiPoint)
				}
			},
		},
		{
			name:     "LineString",
			input:    `{"type":"LineString","coordinates":[[0,0],[10,10],[20,0]]}`,
			wantType: "LineString",
			check: func(t *testing.T, g *Geometry) {
				if len(g.LineString) != 3 || g.LineString[2] != [2]float64{20, 0} {
					t.Fatalf("got %v", g.LineString)
				}
			},
		},
		{
			name:     "MultiLineString",
			input:    `{"type":"MultiLineString","coordinates":[[[0,0],[1,1]],[[2,2],[3,3]]]}`,
			wantType: "MultiLineString",
			check: func(t *testing.T, g *Geometry) {
				if len(g.MultiLineString) != 2 || len(g.MultiLineString[1]) != 2 {
					t.Fatalf("got %v", g.MultiLineString)
				}
			},
		},
		{
			name:     "Polygon",
			input:    `{"type":"Polygon","coordinates":[[[0,0],[10,0],[10,10],[0,10],[0,0]]]}`,
			wantType: "Polygon",
			check: func(t *testing.T, g *Geometry) {
				if len(g.Polygon) != 1 || len(g.Polygon[0]) != 5 {
					t.Fatalf("got %v", g.Polygon)
				}
			},
		},
		{
			name:     "MultiPolygon",
			input:    `{"type":"MultiPolygon","coordinates":[[[[0,0],[1,0],[1,1],[0,1],[0,0]]],[[[2,2],[3,2],[3,3],[2,3],[2,2]]]]}`,
			wantType: "MultiPolygon",
			check: func(t *testing.T, g *Geometry) {
				if len(g.MultiPolygon) != 2 {
					t.Fatalf("got %v", g.MultiPolygon)
				}
			},
		},
		{
			name:     "GeometryCollection",
			input:    `{"type":"GeometryCollection","geometries":[{"type":"Point","coordinates":[1,2]},{"type":"LineString","coordinates":[[0,0],[5,5]]}]}`,
			wantType: "GeometryCollection",
			check: func(t *testing.T, g *Geometry) {
				if len(g.Geometries) != 2 || g.Geometries[0].Type != "Point" || g.Geometries[1].Type != "LineString" {
					t.Fatalf("got %+v", g.Geometries)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g, err := ParseGeometry([]byte(tc.input))
			if err != nil {
				t.Fatalf("ParseGeometry failed: %v", err)
			}
			if g.Type != tc.wantType {
				t.Fatalf("want type %q, got %q", tc.wantType, g.Type)
			}
			tc.check(t, g)

			// Bare geometry wrapped into FeatureCollection by ParseGeoJSON.
			fc, err := ParseGeoJSON([]byte(tc.input))
			if err != nil {
				t.Fatalf("ParseGeoJSON failed: %v", err)
			}
			if fc.Type != "FeatureCollection" || len(fc.Features) != 1 {
				t.Fatalf("expected 1-feature FeatureCollection, got %+v", fc)
			}
			if fc.Features[0].Geometry.Type != tc.wantType {
				t.Fatalf("wrapped geometry type mismatch: %q", fc.Features[0].Geometry.Type)
			}
		})
	}
}

func TestParseGeoJSONFeatureAndCollection(t *testing.T) {
	featRaw := []byte(`{"type":"Feature","id":"ny","properties":{"name":"New York"},"geometry":{"type":"Point","coordinates":[-74,40.7]}}`)
	fc, err := ParseGeoJSON(featRaw)
	if err != nil {
		t.Fatalf("ParseGeoJSON(Feature): %v", err)
	}
	if len(fc.Features) != 1 || fc.Features[0].ID != "ny" || fc.Features[0].Properties["name"] != "New York" {
		t.Fatalf("unexpected feature: %+v", fc.Features[0])
	}

	fcRaw := []byte(`{"type":"FeatureCollection","features":[
		{"type":"Feature","id":1,"properties":{"a":true},"geometry":{"type":"Point","coordinates":[1,2]}},
		{"type":"Feature","id":2,"properties":{"a":false},"geometry":{"type":"Polygon","coordinates":[[[0,0],[2,0],[2,2],[0,2],[0,0]]]}}
	]}`)
	fc2, err := ParseGeoJSON(fcRaw)
	if err != nil {
		t.Fatalf("ParseGeoJSON(FeatureCollection): %v", err)
	}
	if len(fc2.Features) != 2 || fc2.Features[1].Geometry.Type != "Polygon" {
		t.Fatalf("unexpected FeatureCollection: %+v", fc2)
	}
}

func TestExtractGeometryAndFeatureCollection(t *testing.T) {
	// From map[string]any decoded via json/v2.
	var decoded map[string]any
	raw := []byte(`{"type":"Feature","id":"f1","properties":{"k":"v"},"geometry":{"type":"LineString","coordinates":[[0,0],[10,5]]}}`)
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	g, ok := ExtractGeometry(decoded)
	if !ok || g.Type != "LineString" || len(g.LineString) != 2 {
		t.Fatalf("ExtractGeometry(map Feature) failed: ok=%v g=%+v", ok, g)
	}

	// Data row with a nested "geometry" field and no "type": "Feature".
	row := map[string]any{
		"name": "Row1",
		"geometry": map[string]any{
			"type":        "Point",
			"coordinates": []any{12.5, -3.25},
		},
	}
	g2, ok := ExtractGeometry(row)
	if !ok || g2.Type != "Point" || g2.Point != [2]float64{12.5, -3.25} {
		t.Fatalf("ExtractGeometry(row) failed: ok=%v g=%+v", ok, g2)
	}

	fc, ok := ExtractFeatureCollection(decoded)
	if !ok || len(fc.Features) != 1 || fc.Features[0].ID != "f1" {
		t.Fatalf("ExtractFeatureCollection(map) failed: ok=%v fc=%+v", ok, fc)
	}

	// FeatureCollection -> GeometryCollection via ExtractGeometry.
	gc, ok := ExtractGeometry(fc)
	if !ok || gc.Type != "GeometryCollection" || len(gc.Geometries) != 1 {
		t.Fatalf("ExtractGeometry(*FeatureCollection) failed: ok=%v gc=%+v", ok, gc)
	}
}

// --- 2. TopoJSON v1 Tests ---

func TestParseTopoJSONQuantizedReversedAndMesh(t *testing.T) {
	// Two adjacent unit squares sharing arc 1:
	// Square A ("west"):  (0,0)-(10,0)-(10,10)-(0,10)-(0,0)  using arcs [0, 1]
	// Square B ("east"):  (10,0)-(20,0)-(20,10)-(10,10)-(10,0) using arcs [2, ~1]
	// Quantized with scale=[0.1, 0.1], translate=[0, 0] -> coordinates in [0..20, 0..10]
	// Arc 0: (0,0) -> (0,10) -> (10,10)  in quantized deltas: [[0,0], [0,100], [100,0]]
	// Arc 1: (10,10) -> (10,0) -> (0,0)? Wait: to share ONLY the interior vertical edge (10,10)->(10,0):
	//   Arc 0 (west exterior): (10,0) -> (0,0) -> (0,10) -> (10,10)   deltas: [[100,0], [-100,0], [0,100], [100,0]]
	//   Arc 1 (shared edge):   (10,10) -> (10,0)                      deltas: [[100,100], [0,-100]]
	//   Arc 2 (east exterior): (10,10) -> (20,10) -> (20,0) -> (10,0) deltas: [[100,100], [100,0], [0,-100], [-100,0]]
	//   West ring: [0, 1]   -> (10,0)->(0,0)->(0,10)->(10,10)->(10,0) (CW)
	//   East ring: [2, -2]  -> -2 is ~1 (reversed arc 1: (10,0)->(10,10))
	//                          (10,10)->(20,10)->(20,0)->(10,0)->(10,10) (CW)
	topoJSON := []byte(`{
		"type": "Topology",
		"transform": {
			"scale": [0.1, 0.1],
			"translate": [0, 0]
		},
		"arcs": [
			[[100, 0], [-100, 0], [0, 100], [100, 0]],
			[[100, 100], [0, -100]],
			[[100, 100], [100, 0], [0, -100], [-100, 0]]
		],
		"objects": {
			"squares": {
				"type": "GeometryCollection",
				"geometries": [
					{"type": "Polygon", "id": "west", "properties": {"side": "W"}, "arcs": [[0, 1]]},
					{"type": "Polygon", "id": "east", "properties": {"side": "E"}, "arcs": [[2, -2]]}
				]
			}
		}
	}`)

	// Empty objectName picks the single object "squares".
	fc, err := ParseTopoJSON(topoJSON, "")
	if err != nil {
		t.Fatalf("ParseTopoJSON failed: %v", err)
	}
	if len(fc.Features) != 2 {
		t.Fatalf("want 2 features, got %d", len(fc.Features))
	}

	west := fc.Features[0]
	east := fc.Features[1]
	if west.ID != "west" || west.Properties["side"] != "W" {
		t.Fatalf("unexpected west metadata: %+v", west)
	}
	if east.ID != "east" || east.Properties["side"] != "E" {
		t.Fatalf("unexpected east metadata: %+v", east)
	}

	// Verify west polygon decoded coords.
	wantWest := [][2]float64{{10, 0}, {0, 0}, {0, 10}, {10, 10}, {10, 0}}
	gotWest := west.Geometry.Polygon[0]
	if len(gotWest) != len(wantWest) {
		t.Fatalf("west ring len: want %d, got %d (%v)", len(wantWest), len(gotWest), gotWest)
	}
	for i := range wantWest {
		if !almostEqual(gotWest[i][0], wantWest[i][0], 1e-9) || !almostEqual(gotWest[i][1], wantWest[i][1], 1e-9) {
			t.Fatalf("west[%d]: want %v, got %v", i, wantWest[i], gotWest[i])
		}
	}

	// Verify east polygon decoded coords (using reversed arc -2 == ~1).
	wantEast := [][2]float64{{10, 10}, {20, 10}, {20, 0}, {10, 0}, {10, 10}}
	gotEast := east.Geometry.Polygon[0]
	if len(gotEast) != len(wantEast) {
		t.Fatalf("east ring len: want %d, got %d (%v)", len(wantEast), len(gotEast), gotEast)
	}
	for i := range wantEast {
		if !almostEqual(gotEast[i][0], wantEast[i][0], 1e-9) || !almostEqual(gotEast[i][1], wantEast[i][1], 1e-9) {
			t.Fatalf("east[%d]: want %v, got %v", i, wantEast[i], gotEast[i])
		}
	}

	// Mesh: nil filter includes all 3 arcs once.
	meshAll, err := ParseTopoJSONMesh(topoJSON, "squares", nil)
	if err != nil {
		t.Fatalf("ParseTopoJSONMesh(nil) failed: %v", err)
	}
	if meshAll.Type != "MultiLineString" || len(meshAll.MultiLineString) == 0 {
		t.Fatalf("unexpected meshAll: %+v", meshAll)
	}

	// Mesh: interior borders only (a["id"] != b["id"]) -> ONLY arc 1: (10,10)->(10,0).
	meshInterior, err := ParseTopoJSONMesh(topoJSON, "squares", func(a, b map[string]any) bool {
		return a["id"] != b["id"]
	})
	if err != nil {
		t.Fatalf("ParseTopoJSONMesh(interior) failed: %v", err)
	}
	if len(meshInterior.MultiLineString) != 1 || len(meshInterior.MultiLineString[0]) != 2 {
		t.Fatalf("expected 1 interior segment of 2 points, got %v", meshInterior.MultiLineString)
	}
	if !almostEqual(meshInterior.MultiLineString[0][0][0], 10, 1e-9) || !almostEqual(meshInterior.MultiLineString[0][1][0], 10, 1e-9) {
		t.Fatalf("interior border should lie at lon=10, got %v", meshInterior.MultiLineString[0])
	}

	// Mesh: exterior borders only (a["id"] == b["id"]) -> arcs 0 & 2 stitched into a single closed outer loop!
	meshExterior, err := ParseTopoJSONMesh(topoJSON, "squares", func(a, b map[string]any) bool {
		return a["id"] == b["id"]
	})
	if err != nil {
		t.Fatalf("ParseTopoJSONMesh(exterior) failed: %v", err)
	}
	if len(meshExterior.MultiLineString) != 1 {
		t.Fatalf("expected exterior arcs 0 & 2 stitched into 1 loop, got %d lines: %v", len(meshExterior.MultiLineString), meshExterior.MultiLineString)
	}

	// DecodeTopoJSONFeature & DecodeTopoJSONMesh from decoded map[string]any.
	var topoMap map[string]any
	if err := json.Unmarshal(topoJSON, &topoMap); err != nil {
		t.Fatal(err)
	}
	fcMap, err := DecodeTopoJSONFeature(topoMap, "squares")
	if err != nil || len(fcMap.Features) != 2 {
		t.Fatalf("DecodeTopoJSONFeature failed: err=%v fc=%+v", err, fcMap)
	}
	meshMap, err := DecodeTopoJSONMesh(topoMap, "squares")
	if err != nil || meshMap.Type != "MultiLineString" || len(meshMap.MultiLineString) == 0 {
		t.Fatalf("DecodeTopoJSONMesh failed: err=%v mesh=%+v", err, meshMap)
	}
}

func TestParseTopoJSONMultiPolygonAndNonQuantized(t *testing.T) {
	// Non-quantized TopoJSON (no transform): coordinates are absolute, not delta-encoded.
	raw := []byte(`{
		"type": "Topology",
		"arcs": [
			[[0, 0], [0, 5], [5, 5], [5, 0], [0, 0]],
			[[10, 10], [10, 15], [15, 15], [15, 10], [10, 10]]
		],
		"objects": {
			"islands": {
				"type": "MultiPolygon",
				"id": "archipelago",
				"arcs": [[[0]], [[1]]]
			}
		}
	}`)
	fc, err := ParseTopoJSON(raw, "islands")
	if err != nil {
		t.Fatalf("ParseTopoJSON non-quantized failed: %v", err)
	}
	if len(fc.Features) != 1 || fc.Features[0].Geometry.Type != "MultiPolygon" {
		t.Fatalf("unexpected feature: %+v", fc)
	}
	mp := fc.Features[0].Geometry.MultiPolygon
	if len(mp) != 2 || mp[1][0][2] != [2]float64{15, 15} {
		t.Fatalf("unexpected MultiPolygon coords: %v", mp)
	}
}

// --- 3. Spherical Rotation & Clipping Tests ---

func TestSphericalRotationRoundtrip(t *testing.T) {
	rot := newSphericalRotation(35, -22.5, 17)
	testPts := [][2]float64{
		{0, 0},
		{-73.98, 40.75},
		{139.69, 35.69},
		{-157.86, 21.31},
		{179.5, -45.2},
	}
	for _, pt := range testPts {
		l0, p0 := pt[0]*deg2rad, pt[1]*deg2rad
		l1, p1 := rot.Forward(l0, p0)
		l2, p2 := rot.Invert(l1, p1)
		if !almostEqual(l0, l2, 1e-11) || !almostEqual(p0, p2, 1e-11) {
			t.Fatalf("rotation roundtrip failed for %v: got (%v, %v)", pt, l2*rad2deg, p2*rad2deg)
		}
	}
}

func TestAntimeridianCrossingPolygon(t *testing.T) {
	// Test BOTH CW (d3-geo) and CCW (RFC 7946) polygons spanning 170°E to 170°W, lat -10° to +10°.
	cwPoly := &Geometry{
		Type: "Polygon",
		Polygon: [][][2]float64{{
			{170, -10}, {170, 10}, {-170, 10}, {-170, -10}, {170, -10},
		}},
	}
	ccwPoly := &Geometry{
		Type: "Polygon",
		Polygon: [][][2]float64{{
			{170, -10}, {-170, -10}, {-170, 10}, {170, 10}, {170, -10},
		}},
	}

	proj, err := NewProjection("equirectangular")
	if err != nil {
		t.Fatal(err)
	}
	proj.Scale(180/math.Pi).Translate(180, 90).Precision(0)

	for _, tc := range []struct {
		name string
		g    *Geometry
	}{
		{"CW", cwPoly},
		{"CCW", ccwPoly},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := proj.PathString(tc.g)
			if path == "" {
				t.Fatal("empty PathString for antimeridian polygon")
			}
			// Must split into 2 closed subpaths (2 'Z' commands): one on [0..10] (-180..-170) and one on [350..360] (170..180).
			if zCount := strings.Count(path, "Z"); zCount != 2 {
				t.Fatalf("expected 2 closed subpaths (Z) across antimeridian, got %d in %q", zCount, path)
			}
			// Area in equirectangular (1px = 1deg): great-circle edges from 170°E to 170°W
			// bow slightly poleward to atan(tan(10°)/cos(10°)) ≈ 10.151082° at ±180°,
			// giving exact trapezoid area 2 * 10 * (20 + 20.302164)/2 ≈ 403.0216 sq px.
			// (If inverted to the rest of the world, area would be ~64400.)
			area := proj.Area(tc.g)
			if !almostEqual(area, 403.0216, 0.05) {
				t.Fatalf("antimeridian polygon area: want ~403.0216, got %v (path=%q)", area, path)
			}
		})
	}
	// Test antimeridian-crossing LineString splits into 2 disjoint M...L... segments.
	line := &Geometry{
		Type:       "LineString",
		LineString: [][2]float64{{170, 0}, {-170, 0}},
	}
	linePath := proj.PathString(line)
	if mCount := strings.Count(linePath, "M"); mCount != 2 {
		t.Fatalf("antimeridian LineString should split into 2 M segments, got %d in %q", mCount, linePath)
	}

	// Test South Polar cap (Antarctica-like ring at lat=-70°) closes along the South Pole.
	antarctica := &Geometry{
		Type: "Polygon",
		Polygon: [][][2]float64{{
			{-180, -70}, {-90, -70}, {0, -70}, {90, -70}, {-180, -70},
		}},
	}
	antArea := proj.Area(antarctica)
	// Band from -90° to -70° across 360° in equirectangular (1px/deg) has area ~7200 (slightly curved by 90° great circles).
	if antArea < 6000 || antArea > 9000 {
		t.Fatalf("polar cap area unexpected: got %v (path=%q)", antArea, proj.PathString(antarctica))
	}
}

func TestOrthographicHemisphereClipping(t *testing.T) {
	proj, err := NewProjection("orthographic")
	if err != nil {
		t.Fatal(err)
	}
	proj.Scale(200).Translate(250, 250).Rotate(0, 0, 0)

	// Front center (0, 0) is visible at (250, 250).
	x, y, ok := proj.Project(0, 0)
	if !ok || !almostEqual(x, 250, 1e-6) || !almostEqual(y, 250, 1e-6) {
		t.Fatalf("front point (0,0): got (%v, %v, %v)", x, y, ok)
	}

	// Back of globe (180, 0) and (120, 0) must be clipped (ok == false).
	if _, _, ok := proj.Project(180, 0); ok {
		t.Fatal("expected antipode (180, 0) to be clipped in orthographic")
	}
	if _, _, ok := proj.Project(120, 0); ok {
		t.Fatal("expected back hemisphere (120, 0) to be clipped in orthographic")
	}

	// Polygon completely on the back hemisphere must produce empty path.
	backPoly := &Geometry{
		Type: "Polygon",
		Polygon: [][][2]float64{{
			{150, -10}, {150, 10}, {170, 10}, {170, -10}, {150, -10},
		}},
	}
	if p := proj.PathString(backPoly); p != "" {
		t.Fatalf("expected empty path for back-hemisphere polygon, got %q", p)
	}

	// Polygon straddling the limb (80°..100°E, -10°..+10°N) must be clipped cleanly to front half.
	limbPoly := &Geometry{
		Type: "Polygon",
		Polygon: [][][2]float64{{
			{80, -10}, {80, 10}, {100, 10}, {100, -10}, {80, -10},
		}},
	}
	limbPath := proj.PathString(limbPoly)
	if limbPath == "" || !strings.HasSuffix(limbPath, "Z") {
		t.Fatalf("expected valid clipped polygon path on limb, got %q", limbPath)
	}
	b := proj.Bounds(limbPoly)
	if b[0][0] < 250 || b[1][0] > 450.5 {
		t.Fatalf("limb polygon bounds out of front hemisphere disk: %v", b)
	}

	// Sphere renders a full disk centered at (250, 250) with radius 200.
	sb := proj.Bounds(&Geometry{Type: "Sphere"})
	if !almostEqual(sb[0][0], 50, 2.0) || !almostEqual(sb[1][0], 450, 2.0) ||
		!almostEqual(sb[0][1], 50, 2.0) || !almostEqual(sb[1][1], 450, 2.0) {
		t.Fatalf("orthographic Sphere bounds: want ~[[50,50],[450,450]], got %v", sb)
	}
}

func TestClipExtent2D(t *testing.T) {
	proj, err := NewProjection("identity")
	if err != nil {
		t.Fatal(err)
	}
	proj.ClipExtent(10, 10, 50, 50)

	// Point outside clipExtent is clipped from PathString/Bounds.
	if p := proj.PathString(&Geometry{Type: "Point", Point: [2]float64{5, 5}}); p != "" {
		t.Fatalf("expected clipped point, got %q", p)
	}
	if p := proj.PathString(&Geometry{Type: "Point", Point: [2]float64{25, 25}}); p == "" {
		t.Fatal("expected inside point to render")
	}

	// Large square [0,0]..[100,100] clipped to [10,10]..[50,50] has area 40*40 = 1600.
	sq := &Geometry{
		Type: "Polygon",
		Polygon: [][][2]float64{{
			{0, 0}, {100, 0}, {100, 100}, {0, 100}, {0, 0},
		}},
	}
	if area := proj.Area(sq); !almostEqual(area, 1600, 1e-6) {
		t.Fatalf("clipped square area: want 1600, got %v", area)
	}
}

func TestAdaptiveResampling(t *testing.T) {
	// Long great-circle line along lat=45° from -60° to +60° under conicEqualArea
	// must curve when Precision > 0 (more vertices than 2).
	line := &Geometry{
		Type:       "LineString",
		LineString: [][2]float64{{-60, 45}, {60, 45}},
	}
	pResampled, _ := NewProjection("conicEqualArea")
	pResampled.Scale(300).Translate(400, 300).Precision(0.5)
	pRaw := pResampled.Clone().Precision(0)

	pathResampled := pResampled.PathString(line)
	pathRaw := pRaw.PathString(line)

	lCountResampled := strings.Count(pathResampled, "L")
	lCountRaw := strings.Count(pathRaw, "L")
	if lCountRaw != 1 {
		t.Fatalf("precision=0 should emit 1 L segment, got %d (%q)", lCountRaw, pathRaw)
	}
	if lCountResampled < 8 {
		t.Fatalf("precision=0.5 should adaptively subdivide great circle, got only %d L segments (%q)", lCountResampled, pathResampled)
	}
}

// --- 4. All 17 Projections Tests ---

func TestAll17Projections(t *testing.T) {
	names := []string{
		"mercator",
		"albers",
		"albersUsa",
		"equalEarth",
		"naturalEarth1",
		"equirectangular",
		"orthographic",
		"azimuthalEqualArea",
		"azimuthalEquidistant",
		"conicConformal",
		"conicEqualArea",
		"conicEquidistant",
		"gnomonic",
		"stereographic",
		"transverseMercator",
		"mollweide",
		"identity",
	}

	if _, err := NewProjection("nonExistentProjection"); err == nil {
		t.Fatal("expected error for unknown projection name")
	}

	// Small test box near Kansas City (visible in all 17 projections including albersUsa & gnomonic if centered).
	usBox := &Geometry{
		Type: "Polygon",
		Polygon: [][][2]float64{{
			{-100, 35}, {-100, 42}, {-90, 42}, {-90, 35}, {-100, 35},
		}},
	}
	originBox := &Geometry{
		Type: "Polygon",
		Polygon: [][][2]float64{{
			{-10, -10}, {-10, 10}, {10, 10}, {10, -10}, {-10, -10},
		}},
	}

	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			// Verify case-insensitivity.
			p, err := NewProjection(strings.ToUpper(name))
			if err != nil {
				t.Fatalf("NewProjection(%q) failed: %v", name, err)
			}

			// Pick a point guaranteed to be inside each projection's default domain.
			lon, lat := 0.0, 0.0
			testObj := originBox
			if name == "albers" || name == "albersUsa" {
				lon, lat = -96.0, 38.7
				testObj = usBox
			}

			x, y, ok := p.Project(lon, lat)
			if !ok || !isFinite(x) || !isFinite(y) {
				t.Fatalf("%s.Project(%v,%v) failed: (%v,%v,%v)", name, lon, lat, x, y, ok)
			}

			// Verify FitSize bounds match target [0, 400] x [0, 300].
			fitted := p.Clone().FitSize(400, 300, testObj)
			b := fitted.Bounds(testObj)
			if !isFinite(b[0][0]) || !isFinite(b[1][0]) {
				t.Fatalf("%s.FitSize produced non-finite bounds: %v", name, b)
			}
			if b[0][0] < -1.0 || b[1][0] > 401.0 || b[0][1] < -1.0 || b[1][1] > 301.0 {
				t.Fatalf("%s.FitSize bounds %v exceed [0,400]x[0,300]", name, b)
			}
			// Must fill at least one dimension of [400, 300].
			w := b[1][0] - b[0][0]
			h := b[1][1] - b[0][1]
			if !almostEqual(w, 400, 2.0) && !almostEqual(h, 300, 2.0) {
				t.Fatalf("%s.FitSize did not fill width or height: w=%v h=%v bounds=%v", name, w, h, b)
			}

			// Verify PathString, Area, Centroid are valid.
			ps := fitted.PathString(testObj)
			if !strings.HasPrefix(ps, "M") || !strings.HasSuffix(ps, "Z") {
				t.Fatalf("%s.PathString invalid: %q", name, ps)
			}
			area := fitted.Area(testObj)
			if area <= 0 || !isFinite(area) {
				t.Fatalf("%s.Area invalid: %v", name, area)
			}
			c := fitted.Centroid(testObj)
			if c[0] < b[0][0]-1 || c[0] > b[1][0]+1 || c[1] < b[0][1]-1 || c[1] > b[1][1]+1 {
				t.Fatalf("%s.Centroid %v outside bounds %v", name, c, b)
			}
		})
	}
}

func TestProjectionAnalyticalAccuracy(t *testing.T) {
	// 1. Mercator: (0, 0) -> translate; (90, 0) -> tx + scale*pi/2; (0, 45) -> ty - scale*ln(tan(3*pi/8)).
	m, _ := NewProjection("mercator")
	m.Scale(100).Translate(500, 300)
	x, y, ok := m.Project(90, 45)
	wantX := 500 + 100*(math.Pi/2)
	wantY := 300 - 100*math.Log(math.Tan(3*math.Pi/8))
	if !ok || !almostEqual(x, wantX, 1e-6) || !almostEqual(y, wantY, 1e-6) {
		t.Fatalf("mercator(90,45): want (%v,%v), got (%v,%v,%v)", wantX, wantY, x, y, ok)
	}

	// 2. Gnomonic: (45, 0) -> tx + scale*tan(45°) = tx + scale; (70, 0) clipped at default 60°.
	gn, _ := NewProjection("gnomonic")
	gn.Scale(100).Translate(200, 200)
	x, y, ok = gn.Project(45, 0)
	if !ok || !almostEqual(x, 300, 1e-6) || !almostEqual(y, 200, 1e-6) {
		t.Fatalf("gnomonic(45,0): want (300,200), got (%v,%v,%v)", x, y, ok)
	}
	if _, _, ok := gn.Project(70, 0); ok {
		t.Fatal("gnomonic(70,0) should be clipped by default 60° clipAngle")
	}

	// 3. Stereographic: (90, 0) -> k=1, x = scale, y = 0.
	st, _ := NewProjection("stereographic")
	st.Scale(100).Translate(200, 200)
	x, y, ok = st.Project(90, 0)
	if !ok || !almostEqual(x, 300, 1e-6) || !almostEqual(y, 200, 1e-6) {
		t.Fatalf("stereographic(90,0): want (300,200), got (%v,%v,%v)", x, y, ok)
	}

	// 4. AzimuthalEqualArea: (90, 0) -> x = sqrt(2)*scale.
	aea, _ := NewProjection("azimuthalEqualArea")
	aea.Scale(100).Translate(200, 200)
	x, y, ok = aea.Project(90, 0)
	if !ok || !almostEqual(x, 200+100*math.Sqrt2, 1e-6) || !almostEqual(y, 200, 1e-6) {
		t.Fatalf("azimuthalEqualArea(90,0): got (%v,%v,%v)", x, y, ok)
	}

	// 5. AzimuthalEquidistant: (90, 0) -> x = (pi/2)*scale.
	aeq, _ := NewProjection("azimuthalEquidistant")
	aeq.Scale(100).Translate(200, 200)
	x, y, ok = aeq.Project(90, 0)
	if !ok || !almostEqual(x, 200+100*halfPi, 1e-6) || !almostEqual(y, 200, 1e-6) {
		t.Fatalf("azimuthalEquidistant(90,0): got (%v,%v,%v)", x, y, ok)
	}

	// 6. Mollweide: (180, 0) -> x = 2*sqrt(2)*scale; (0, 90) -> y = -sqrt(2)*scale.
	mol, _ := NewProjection("mollweide")
	mol.Scale(100).Translate(400, 200)
	x, y, ok = mol.Project(180, 0)
	if !ok || !almostEqual(x, 400+200*math.Sqrt2, 1e-6) || !almostEqual(y, 200, 1e-6) {
		t.Fatalf("mollweide(180,0): got (%v,%v,%v)", x, y, ok)
	}
	x, y, ok = mol.Project(0, 90)
	if !ok || !almostEqual(x, 400, 1e-6) || !almostEqual(y, 200-100*math.Sqrt2, 1e-6) {
		t.Fatalf("mollweide(0,90): got (%v,%v,%v)", x, y, ok)
	}

	// 7. EqualEarth: (0, 0) -> translate; symmetric in lon and lat.
	ee, _ := NewProjection("equalEarth")
	ee.Scale(100).Translate(400, 200)
	x1, y1, _ := ee.Project(60, 30)
	x2, y2, _ := ee.Project(-60, -30)
	if !almostEqual((x1+x2)/2, 400, 1e-6) || !almostEqual((y1+y2)/2, 200, 1e-6) {
		t.Fatalf("equalEarth symmetry failed: (%v,%v) vs (%v,%v)", x1, y1, x2, y2)
	}

	// 8. NaturalEarth1: (0, 0) -> translate; (90, 0) -> tx + 0.8707*(pi/2)*scale.
	ne, _ := NewProjection("naturalEarth1")
	ne.Scale(100).Translate(400, 200)
	x, y, ok = ne.Project(90, 0)
	if !ok || !almostEqual(x, 400+100*0.8707*halfPi, 1e-6) || !almostEqual(y, 200, 1e-6) {
		t.Fatalf("naturalEarth1(90,0): got (%v,%v,%v)", x, y, ok)
	}

	// 9. TransverseMercator: along central meridian (0, 45) -> x=tx, y=ty - scale*(pi/4).
	tm, _ := NewProjection("transverseMercator")
	tm.Scale(100).Translate(400, 200)
	x, y, ok = tm.Project(0, 45)
	if !ok || !almostEqual(x, 400, 1e-6) || !almostEqual(y, 200-100*quarterPi, 1e-6) {
		t.Fatalf("transverseMercator(0,45): want (400, %v), got (%v,%v,%v)", 200-100*quarterPi, x, y, ok)
	}

	// 10. Identity with ReflectX / ReflectY.
	id, _ := NewProjection("identity")
	id.Scale(2).Translate(10, 20).ReflectX(true).ReflectY(true)
	x, y, ok = id.Project(5, 7)
	if !ok || !almostEqual(x, 0, 1e-9) || !almostEqual(y, 6, 1e-9) {
		t.Fatalf("identity reflected: want (0, 6), got (%v,%v,%v)", x, y, ok)
	}
}

func TestAlbersUsaComposite(t *testing.T) {
	usa, err := NewProjection("albersUsa")
	if err != nil {
		t.Fatal(err)
	}

	// Lower 48: New York City (-74.006, 40.7128)
	nycX, nycY, ok := usa.Project(-74.006, 40.7128)
	if !ok {
		t.Fatal("albersUsa failed to project NYC")
	}
	// Alaska: Anchorage (-149.9003, 61.2181) -> bottom-left inset (x < 252, y > 378)
	akX, akY, ok := usa.Project(-149.9003, 61.2181)
	if !ok {
		t.Fatal("albersUsa failed to project Anchorage")
	}
	if akX >= 260 || akY <= 370 {
		t.Fatalf("Alaska inset outside expected bottom-left box: (%v, %v)", akX, akY)
	}
	// Hawaii: Honolulu (-157.8583, 21.3069) -> inset right of Alaska (250 < x < 360, y > 425)
	hiX, hiY, ok := usa.Project(-157.8583, 21.3069)
	if !ok {
		t.Fatal("albersUsa failed to project Honolulu")
	}
	if hiX <= akX || hiX >= 365 || hiY <= 420 {
		t.Fatalf("Hawaii inset outside expected position right of Alaska: hi=(%v,%v), ak=(%v,%v)", hiX, hiY, akX, akY)
	}
	// NYC should be well east and north of both insets.
	if nycX <= hiX || nycY >= akY {
		t.Fatalf("NYC (%v,%v) not east/north of insets ak=(%v,%v) hi=(%v,%v)", nycX, nycY, akX, akY, hiX, hiY)
	}

	// Outside all 3 US zones: London (-0.1276, 51.5074) -> ok == false.
	if _, _, ok := usa.Project(-0.1276, 51.5074); ok {
		t.Fatal("albersUsa should return ok=false for London")
	}

	// Stream a FeatureCollection covering Lower 48 + Alaska + Hawaii + London.
	fc := &FeatureCollection{
		Type: "FeatureCollection",
		Features: []*Feature{
			{Type: "Feature", ID: "lower48", Geometry: &Geometry{Type: "Point", Point: [2]float64{-74.006, 40.7128}}},
			{Type: "Feature", ID: "alaska", Geometry: &Geometry{Type: "Point", Point: [2]float64{-149.9003, 61.2181}}},
			{Type: "Feature", ID: "hawaii", Geometry: &Geometry{Type: "Point", Point: [2]float64{-157.8583, 21.3069}}},
			{Type: "Feature", ID: "london", Geometry: &Geometry{Type: "Point", Point: [2]float64{-0.1276, 51.5074}}},
		},
	}
	path := usa.PathString(fc)
	// Exactly 3 point circles (London clipped).
	if count := strings.Count(path, "Z"); count != 3 {
		t.Fatalf("expected 3 visible US points (London clipped), got %d in %q", count, path)
	}

	// FitExtent on albersUsa.
	fitted := usa.Clone().FitExtent([2][2]float64{{20, 20}, {520, 320}}, fc)
	b := fitted.Bounds(fc)
	if b[0][0] < 19 || b[1][0] > 521 || b[0][1] < 19 || b[1][1] > 321 {
		t.Fatalf("albersUsa FitExtent out of bounds: %v", b)
	}
}

// --- 5. PathString, Bounds, Centroid, Area, Graticule Tests ---

func TestPathStringPointCircleFormat(t *testing.T) {
	id, _ := NewProjection("identity")
	id.PointRadius(4.5)
	got := id.PathString(&Geometry{Type: "Point", Point: [2]float64{100, 200}})
	want := "M104.5,200a4.5,4.5,0,1,1,-9,0a4.5,4.5,0,1,1,9,0Z"
	if got != want {
		t.Fatalf("Point PathString mismatch:\nwant: %s\ngot:  %s", want, got)
	}
}

func TestAreaAndCentroidHolesAndFallbacks(t *testing.T) {
	id, _ := NewProjection("identity")

	// 10x10 square with 4x4 hole in the center -> area = 100 - 16 = 84, centroid = (5, 5).
	polyWithHole := &Geometry{
		Type: "Polygon",
		Polygon: [][][2]float64{
			{{0, 0}, {10, 0}, {10, 10}, {0, 10}, {0, 0}},
			{{3, 3}, {3, 7}, {7, 7}, {7, 3}, {3, 3}},
		},
	}
	if area := id.Area(polyWithHole); !almostEqual(area, 84, 1e-9) {
		t.Fatalf("polygon with hole area: want 84, got %v", area)
	}
	c := id.Centroid(polyWithHole)
	if !almostEqual(c[0], 5, 1e-9) || !almostEqual(c[1], 5, 1e-9) {
		t.Fatalf("polygon with hole centroid: want (5,5), got %v", c)
	}

	// Line length-weighted centroid: segment (0,0)->(10,0) len 10 (mid 5,0) + (10,0)->(10,10) len 10 (mid 10,5) -> (7.5, 2.5).
	line := &Geometry{
		Type:       "LineString",
		LineString: [][2]float64{{0, 0}, {10, 0}, {10, 10}},
	}
	lc := id.Centroid(line)
	if !almostEqual(lc[0], 7.5, 1e-9) || !almostEqual(lc[1], 2.5, 1e-9) {
		t.Fatalf("line centroid: want (7.5, 2.5), got %v", lc)
	}
	if id.Area(line) != 0 {
		t.Fatalf("line area should be 0, got %v", id.Area(line))
	}

	// MultiPoint average centroid: (0,0), (6,0), (0,9) -> (2, 3).
	mp := &Geometry{
		Type:       "MultiPoint",
		MultiPoint: [][2]float64{{0, 0}, {6, 0}, {0, 9}},
	}
	pc := id.Centroid(mp)
	if !almostEqual(pc[0], 2, 1e-9) || !almostEqual(pc[1], 3, 1e-9) {
		t.Fatalf("multipoint centroid: want (2, 3), got %v", pc)
	}
}

func TestGraticule(t *testing.T) {
	grat := Graticule(30, 30)
	if grat.Type != "MultiLineString" {
		t.Fatalf("expected MultiLineString, got %q", grat.Type)
	}
	// 12 meridians (-180..150 step 30) + 5 parallels (-60, -30, 0, 30, 60) = 17 lines.
	if len(grat.MultiLineString) != 17 {
		t.Fatalf("expected 17 graticule lines for 30x30, got %d", len(grat.MultiLineString))
	}
	proj, _ := NewProjection("orthographic")
	path := proj.PathString(grat)
	if len(path) == 0 || !strings.HasPrefix(path, "M") {
		t.Fatalf("expected non-empty orthographic graticule path, got %q", path)
	}
}

// --- 6. Concurrency (-race) & Determinism Test ---

func TestProjectionConcurrentSafetyAndDeterminism(t *testing.T) {
	projNames := []string{"mercator", "orthographic", "albersUsa", "mollweide", "equalEarth", "identity"}
	grat := Graticule(30, 30)
	poly := &Geometry{
		Type: "Polygon",
		Polygon: [][][2]float64{{
			{-100, 32}, {-100, 44}, {-85, 44}, {-85, 32}, {-100, 32},
		}},
	}

	for _, name := range projNames {
		p, err := NewProjection(name)
		if err != nil {
			t.Fatal(err)
		}
		if name == "orthographic" {
			p.Rotate(95, -38, 0)
		}

		// Compute baseline deterministically before spawning goroutines.
		wantPath := p.PathString(poly)
		wantGrat := p.PathString(grat)
		wantBounds := p.Bounds(poly)
		wantArea := p.Area(poly)
		wantCentroid := p.Centroid(poly)
		wantX, wantY, wantOK := p.Project(-92, 38)

		const workers = 16
		var wg sync.WaitGroup
		wg.Add(workers)
		for i := 0; i < workers; i++ {
			go func() {
				defer wg.Done()
				for j := 0; j < 20; j++ {
					if got := p.PathString(poly); got != wantPath {
						t.Errorf("%s: PathString mismatch", name)
					}
					if got := p.PathString(grat); got != wantGrat {
						t.Errorf("%s: Graticule PathString mismatch", name)
					}
					if got := p.Bounds(poly); got != wantBounds {
						t.Errorf("%s: Bounds mismatch: %v != %v", name, got, wantBounds)
					}
					if got := p.Area(poly); got != wantArea {
						t.Errorf("%s: Area mismatch: %v != %v", name, got, wantArea)
					}
					gotC := p.Centroid(poly)
					if !(math.IsNaN(wantCentroid[0]) && math.IsNaN(gotC[0])) && gotC != wantCentroid {
						t.Errorf("%s: Centroid mismatch: %v != %v", name, gotC, wantCentroid)
					}
					gx, gy, gok := p.Project(-92, 38)
					if gx != wantX || gy != wantY || gok != wantOK {
						t.Errorf("%s: Project mismatch", name)
					}
					_ = p.Clone()
				}
			}()
		}
		wg.Wait()
	}
}
