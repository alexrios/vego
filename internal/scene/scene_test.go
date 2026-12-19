package scene

import (
	"encoding/json/v2"
	"math"
	"strings"
	"testing"
)

func TestSceneBoundsAndToJSON(t *testing.T) {
	t.Parallel()

	sc := &Scene{
		Width:      400,
		Height:     300,
		Background: "#FFFFFF",
		Padding:    Padding{Top: 10, Right: 20, Bottom: 15, Left: 25},
		Gradients: []LinearGradient{
			{
				ID: "grad-seq",
				X1: 0, Y1: 0, X2: 1, Y2: 0,
				Stops: []GradientStop{
					{Offset: 0, Color: "#EDF8FB"},
					{Offset: 1, Color: "#006D2C"},
				},
			},
		},
		Root: &Group{
			X: 10, Y: 20,
			Items: []Item{
				&Rect{X: 0, Y: 0, Width: 80, Height: 40, Fill: "#2563EB", CornerRadiusTopLeft: 4, CornerRadiusTopRight: 4},
				&Rule{X: 0, Y: 50, X2: 120, Y2: 50, Stroke: "#CBD5E1"},
				&Line{Points: []Point{{X: 10, Y: 60}, {X: 50, Y: 30}, {X: 90, Y: 80}}, Interpolate: "monotone", Stroke: "#2563EB"},
				&Area{Points: []AreaPoint{{X: 0, Y: 20, X2: 0, Y2: 100}, {X: 100, Y: 40, X2: 100, Y2: 100}}, Fill: "#93C5FD"},
				&Symbol{X: 150, Y: 75, Shape: "diamond", Size: 100, Fill: "#EF4444"},
				&Text{X: 10, Y: 10, Lines: []string{"Linha 1", "Linha 2"}, FontSize: 12, Fill: "#0F172A"},
				&Arc{X: 200, Y: 150, InnerRadius: 20, OuterRadius: 50, StartAngle: 0, EndAngle: math.Pi / 2, Fill: "#10B981"},
				&Path{D: "M10,10 L40,10 L25,35 Z", Fill: "#F59E0B"},
			},
		},
	}

	if sc.TotalWidth() != 445 {
		t.Errorf("TotalWidth() = %v, want 445", sc.TotalWidth())
	}
	if sc.TotalHeight() != 325 {
		t.Errorf("TotalHeight() = %v, want 325", sc.TotalHeight())
	}

	b := sc.Bounds()
	if !b.Valid {
		t.Fatalf("expected valid scene bounds")
	}
	// Arc at (200,150) r=50 inside root(10,20) + padding(25,10) reaches x=285, y=230.
	if b.X2 < 284.9 || b.Y2 < 229.9 {
		t.Errorf("unexpected bounds max: %+v", b)
	}

	raw, err := sc.ToJSON()
	if err != nil {
		t.Fatalf("ToJSON() error = %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("ToJSON() produced invalid JSON: %v", err)
	}
	s := string(raw)
	for _, wantType := range []string{`"type":"group"`, `"type":"rect"`, `"type":"rule"`, `"type":"line"`, `"type":"area"`, `"type":"symbol"`, `"type":"text"`, `"type":"arc"`, `"type":"path"`} {
		if !strings.Contains(s, wantType) {
			t.Errorf("ToJSON missing %s in %s", wantType, s)
		}
	}
}

func TestClippedGroupBounds(t *testing.T) {
	t.Parallel()

	g := &Group{
		X: 10, Y: 20, Width: 100, Height: 50, Clip: true,
		Items: []Item{
			&Rect{X: -50, Y: -50, Width: 500, Height: 500, Fill: "#FF0000"},
		},
	}
	b := g.ItemBounds()
	if b.X1 != 10 || b.Y1 != 20 || b.X2 != 110 || b.Y2 != 70 {
		t.Errorf("clipped group bounds = %+v, want [10,20,110,70]", b)
	}
}

func TestRectPathPerCornerRadius(t *testing.T) {
	t.Parallel()

	sharp := RectPath(&Rect{X: 0, Y: 0, Width: 40, Height: 20})
	if got := FormatSVGPath(sharp); !strings.HasPrefix(got, "M0,0 L40,0 L40,20 L0,20 Z") {
		t.Errorf("sharp rect path = %q", got)
	}

	topRounded := RectPath(&Rect{
		X: 0, Y: 0, Width: 40, Height: 20,
		CornerRadiusTopLeft: 4, CornerRadiusTopRight: 4,
	})
	d := FormatSVGPath(topRounded)
	if strings.Count(d, "C") != 2 {
		t.Errorf("expected 2 cubic corners for top-only rounded rect, got %q", d)
	}
}

func TestLineInterpolationsAndGaps(t *testing.T) {
	t.Parallel()

	pts := []Point{
		{X: 0, Y: 100},
		{X: 50, Y: 40},
		{X: 100, Y: 80},
		{X: 150, Y: 20},
	}
	for _, mode := range []string{"linear", "monotone", "monotone-x", "monotone-y", "step", "step-before", "step-after", "basis", "cardinal"} {
		cmds := LinePath(pts, mode, 0)
		d := FormatSVGPath(cmds)
		if !strings.HasPrefix(d, "M0,100 ") {
			t.Errorf("mode %s unexpected start: %q", mode, d)
		}
		if mode == "monotone" || mode == "monotone-x" || mode == "basis" || mode == "cardinal" {
			if !strings.Contains(d, "C") {
				t.Errorf("mode %s expected cubic segments, got %q", mode, d)
			}
		}
	}

	gapped := []Point{
		{X: 0, Y: 10}, {X: 10, Y: 20},
		{Gap: true},
		{X: 30, Y: 40}, {X: 40, Y: 50},
	}
	d := FormatSVGPath(LinePath(gapped, "linear", 0))
	if strings.Count(d, "M") != 2 {
		t.Errorf("expected 2 subpaths for gapped line, got %q", d)
	}
}

func TestAreaPathWithGap(t *testing.T) {
	t.Parallel()

	pts := []AreaPoint{
		{X: 0, Y: 20, X2: 0, Y2: 100},
		{X: 50, Y: 40, X2: 50, Y2: 100},
		{Gap: true},
		{X: 100, Y: 30, X2: 100, Y2: 100},
		{X: 150, Y: 10, X2: 150, Y2: 100},
	}
	d := FormatSVGPath(AreaPath(pts, "vertical", "monotone", 0))
	if strings.Count(d, "Z") != 2 {
		t.Errorf("expected 2 closed area subpaths, got %q", d)
	}
}

func TestAllSymbolShapes(t *testing.T) {
	t.Parallel()

	shapes := []string{
		"circle", "square", "cross", "diamond", "triangle",
		"triangle-up", "triangle-down", "triangle-left", "triangle-right",
		"wedge", "arrow", "stroke",
	}
	for _, sh := range shapes {
		cmds, custom := SymbolPath(sh, 64)
		if custom != "" {
			t.Errorf("shape %q treated as custom path", sh)
		}
		if len(cmds) < 2 {
			t.Errorf("shape %q returned too few commands: %v", sh, cmds)
		}
	}

	cmds, custom := SymbolPath("M-1,-1 L1,1", 64)
	if cmds != nil || custom != "M-1,-1 L1,1" {
		t.Errorf("expected custom SVG path passthrough, got cmds=%v custom=%q", cmds, custom)
	}
}

func TestArcPaths(t *testing.T) {
	t.Parallel()

	pie := ArcPath(&Arc{X: 100, Y: 100, OuterRadius: 50, StartAngle: 0, EndAngle: math.Pi / 2})
	if d := FormatSVGPath(pie); !strings.Contains(d, "A50,50") || !strings.Contains(d, "L100,100") {
		t.Errorf("unexpected pie arc path: %q", d)
	}

	donut := ArcPath(&Arc{
		X: 100, Y: 100, InnerRadius: 25, OuterRadius: 50,
		StartAngle: 0, EndAngle: math.Pi, PadAngle: 0.04, CornerRadius: 4,
	})
	if d := FormatSVGPath(donut); !strings.Contains(d, "A50,50") || !strings.Contains(d, "A25,25") {
		t.Errorf("unexpected rounded donut arc path: %q", d)
	}

	fullRing := ArcPath(&Arc{X: 50, Y: 50, InnerRadius: 20, OuterRadius: 40, StartAngle: 0, EndAngle: 2 * math.Pi})
	if d := FormatSVGPath(fullRing); strings.Count(d, "Z") != 2 {
		t.Errorf("expected 2 closed rings for full donut, got %q", d)
	}
}
