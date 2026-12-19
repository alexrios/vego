package layout

import (
	"context"
	"math"
	"testing"

	"github.com/alexrios/vego/internal/format"
	"github.com/alexrios/vego/internal/scene"
	"github.com/alexrios/vego/internal/spec"
)

func compileForTest(t *testing.T, raw string, theme ...map[string]any) *scene.Scene {
	t.Helper()
	s, err := spec.Parse([]byte(raw), theme...)
	if err != nil {
		t.Fatalf("spec.Parse: %v", err)
	}
	sc, err := Compile(context.Background(), s, CompileOptions{
		FormatLocale:     format.PtBRFormat(),
		TimeFormatLocale: format.PtBRTimeFormat(),
	})
	if err != nil {
		t.Fatalf("layout.Compile: %v", err)
	}
	return sc
}

func collectItems(g *scene.Group) []scene.Item {
	if g == nil {
		return nil
	}
	var out []scene.Item
	for _, it := range g.Items {
		out = append(out, it)
		if sub, ok := it.(*scene.Group); ok {
			out = append(out, collectItems(sub)...)
		}
	}
	return out
}

func TestBarCornerRadiusEndOrientationAndNegative(t *testing.T) {
	t.Parallel()

	t.Run("vertical positive and negative bars", func(t *testing.T) {
		t.Parallel()
		raw := `{
  "data": {"values": [{"k": "Pos", "v": 10}, {"k": "Neg", "v": -5}]},
  "mark": {"type": "bar", "cornerRadiusEnd": 4},
  "encoding": {
    "x": {"field": "k", "type": "nominal", "sort": null},
    "y": {"field": "v", "type": "quantitative"}
  }
}`
		sc := compileForTest(t, raw)
		var rects []*scene.Rect
		for _, it := range collectItems(sc.Root) {
			if r, ok := it.(*scene.Rect); ok && r.Class == "mark-rect" {
				rects = append(rects, r)
			}
		}
		if len(rects) != 2 {
			t.Fatalf("got %d bar rects, want 2", len(rects))
		}
		// Positive vertical bar rounds top corners.
		if rects[0].CornerRadiusTopLeft != 4 || rects[0].CornerRadiusTopRight != 4 || rects[0].CornerRadiusBottomLeft != 0 {
			t.Errorf("positive vertical bar radii = (%v,%v,%v,%v), want top=4",
				rects[0].CornerRadiusTopLeft, rects[0].CornerRadiusTopRight, rects[0].CornerRadiusBottomRight, rects[0].CornerRadiusBottomLeft)
		}
		// Negative vertical bar rounds bottom corners.
		if rects[1].CornerRadiusBottomLeft != 4 || rects[1].CornerRadiusBottomRight != 4 || rects[1].CornerRadiusTopLeft != 0 {
			t.Errorf("negative vertical bar radii = (%v,%v,%v,%v), want bottom=4",
				rects[1].CornerRadiusTopLeft, rects[1].CornerRadiusTopRight, rects[1].CornerRadiusBottomRight, rects[1].CornerRadiusBottomLeft)
		}
	})

	t.Run("horizontal positive and negative bars", func(t *testing.T) {
		t.Parallel()
		raw := `{
  "data": {"values": [{"k": "Pos", "v": 10}, {"k": "Neg", "v": -5}]},
  "mark": {"type": "bar", "cornerRadiusEnd": 3},
  "encoding": {
    "y": {"field": "k", "type": "nominal", "sort": null},
    "x": {"field": "v", "type": "quantitative"}
  }
}`
		sc := compileForTest(t, raw)
		var rects []*scene.Rect
		for _, it := range collectItems(sc.Root) {
			if r, ok := it.(*scene.Rect); ok && r.Class == "mark-rect" {
				rects = append(rects, r)
			}
		}
		if len(rects) != 2 {
			t.Fatalf("got %d bar rects, want 2", len(rects))
		}
		if rects[0].CornerRadiusTopRight != 3 || rects[0].CornerRadiusBottomRight != 3 || rects[0].CornerRadiusTopLeft != 0 {
			t.Errorf("positive horizontal bar radii = (%v,%v,%v,%v), want right=3",
				rects[0].CornerRadiusTopLeft, rects[0].CornerRadiusTopRight, rects[0].CornerRadiusBottomRight, rects[0].CornerRadiusBottomLeft)
		}
		if rects[1].CornerRadiusTopLeft != 3 || rects[1].CornerRadiusBottomLeft != 3 || rects[1].CornerRadiusTopRight != 0 {
			t.Errorf("negative horizontal bar radii = (%v,%v,%v,%v), want left=3",
				rects[1].CornerRadiusTopLeft, rects[1].CornerRadiusTopRight, rects[1].CornerRadiusBottomRight, rects[1].CornerRadiusBottomLeft)
		}
	})
}

func TestCompositeMarksErrorbarErrorbandAndRepeat(t *testing.T) {
	t.Parallel()

	t.Run("errorbar and errorband", func(t *testing.T) {
		t.Parallel()
		raw := `{
  "data": {"values": [
    {"g": 1, "y": 10}, {"g": 1, "y": 14}, {"g": 1, "y": 18},
    {"g": 2, "y": 20}, {"g": 2, "y": 24}, {"g": 2, "y": 28}
  ]},
  "layer": [
    {
      "mark": {"type": "errorband", "extent": "stdev"},
      "encoding": {"x": {"field": "g", "type": "quantitative"}, "y": {"field": "y", "type": "quantitative"}}
    },
    {
      "mark": {"type": "errorbar", "extent": "stdev", "ticks": true},
      "encoding": {"x": {"field": "g", "type": "quantitative"}, "y": {"field": "y", "type": "quantitative"}}
    }
  ]
}`
		sc := compileForTest(t, raw)
		items := collectItems(sc.Root)
		hasArea, hasRule := false, false
		for _, it := range items {
			switch x := it.(type) {
			case *scene.Area:
				if x.Class == "mark-area" {
					hasArea = true
				}
			case *scene.Rule:
				if x.Class == "mark-rule" {
					hasRule = true
				}
			}
		}
		if !hasArea || !hasRule {
			t.Fatalf("expected errorband area (%v) and errorbar rule (%v)", hasArea, hasRule)
		}
	})

	t.Run("repeat column composition", func(t *testing.T) {
		t.Parallel()
		raw := `{
  "data": {"values": [{"x": "A", "m1": 10, "m2": 20}, {"x": "B", "m1": 15, "m2": 25}]},
  "repeat": {"column": ["m1", "m2"]},
  "spec": {
    "width": 120,
    "height": 100,
    "mark": "bar",
    "encoding": {
      "x": {"field": "x", "type": "nominal"},
      "y": {"field": {"repeat": "column"}, "type": "quantitative"}
    }
  }
}`
		sc := compileForTest(t, raw)
		if sc.Width < 240 {
			t.Fatalf("expected repeat column width >= 240, got %.1f", sc.Width)
		}
	})

	t.Run("autosize fit constrains width", func(t *testing.T) {
		t.Parallel()
		raw := `{
  "width": 320,
  "height": 200,
  "autosize": "fit",
  "data": {"values": [{"a": "Alpha", "b": 10}, {"a": "Beta", "b": 25}]},
  "mark": "bar",
  "encoding": {
    "x": {"field": "a", "type": "nominal"},
    "y": {"field": "b", "type": "quantitative", "axis": {"title": "Value"}}
  }
}`
		sc := compileForTest(t, raw)
		if math.Abs(sc.Width-320) > 12 {
			t.Errorf("autosize=fit width = %.1f, expected close to 320", sc.Width)
		}
	})

	t.Run("facet row headers and plot frames align across panels with asymmetric symbol overhang", func(t *testing.T) {
		t.Parallel()
		raw := `{
  "data": {"values": [
    {"g": "Alpha", "x": 1, "y": 10}, {"g": "Alpha", "x": 2, "y": 12},
    {"g": "Beta", "x": 1, "y": 8},   {"g": "Beta", "x": 2, "y": 9},
    {"g": "Gamma", "x": 1, "y": 22}, {"g": "Gamma", "x": 2, "y": 18}
  ]},
  "facet": {"field": "g", "type": "nominal"},
  "columns": 3,
  "spec": {
    "width": 120,
    "height": 90,
    "mark": {"type": "line", "point": true},
    "encoding": {
      "x": {"field": "x", "type": "quantitative"},
      "y": {"field": "y", "type": "quantitative"}
    }
  }
}`
		sc := compileForTest(t, raw)
		var hdrYs, plotYs []float64
		var walk func(g *scene.Group, ox, oy float64)
		walk = func(g *scene.Group, ox, oy float64) {
			if g == nil {
				return
			}
			gx, gy := ox+g.X, oy+g.Y
			if g.Class == "plot-frame" {
				plotYs = append(plotYs, gy)
			}
			for _, it := range g.Items {
				switch x := it.(type) {
				case *scene.Group:
					walk(x, gx, gy)
				case *scene.Text:
					if x.Class == "role-header-label" {
						hdrYs = append(hdrYs, gy+x.Y)
					}
				}
			}
		}
		walk(sc.Root, 0, 0)
		if len(hdrYs) != 3 || len(plotYs) != 3 {
			t.Fatalf("expected 3 facet headers and 3 plot frames, got %d / %d", len(hdrYs), len(plotYs))
		}
		for i := 1; i < 3; i++ {
			if math.Abs(hdrYs[i]-hdrYs[0]) > 0.01 {
				t.Errorf("facet header[%d] Y=%.3f != header[0] Y=%.3f", i, hdrYs[i], hdrYs[0])
			}
			if math.Abs(plotYs[i]-plotYs[0]) > 0.01 {
				t.Errorf("facet plot-frame[%d] Y=%.3f != plot-frame[0] Y=%.3f", i, plotYs[i], plotYs[0])
			}
		}
	})
}
