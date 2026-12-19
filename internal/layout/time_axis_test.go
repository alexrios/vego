package layout

import (
	"math"
	"testing"

	"github.com/alexrios/vego/internal/scene"
)

func TestTimeAxisTickCountAndScalePadding(t *testing.T) {
	t.Parallel()

	t.Run("tickCount month string produces monthly ticks", func(t *testing.T) {
		t.Parallel()
		raw := `{
  "width": 500,
  "height": 200,
  "data": {"values": [
    {"d": "2025-01-01", "v": 10},
    {"d": "2025-02-01", "v": 20},
    {"d": "2025-03-01", "v": 15},
    {"d": "2025-04-01", "v": 30},
    {"d": "2025-05-01", "v": 25},
    {"d": "2025-06-01", "v": 35}
  ]},
  "mark": "line",
  "encoding": {
    "x": {
      "field": "d",
      "type": "temporal",
      "scale": {"nice": false},
      "axis": {"tickCount": "month", "format": "%Y-%m", "labelOverlap": false}
    },
    "y": {"field": "v", "type": "quantitative"}
  }
}`
		sc := compileForTest(t, raw)
		labels := collectBottomAxisLabels(sc.Root)
		want := []string{"2025-01", "2025-02", "2025-03", "2025-04", "2025-05", "2025-06"}
		if len(labels) != len(want) {
			t.Fatalf("got labels %v, want %v", labels, want)
		}
		for i := range want {
			if labels[i] != want[i] {
				t.Errorf("label[%d] = %q, want %q", i, labels[i], want[i])
			}
		}
	})

	t.Run("tickCount interval object step 2", func(t *testing.T) {
		t.Parallel()
		raw := `{
  "width": 500,
  "height": 200,
  "data": {"values": [
    {"d": "2025-01-01", "v": 10},
    {"d": "2025-07-01", "v": 35}
  ]},
  "mark": "line",
  "encoding": {
    "x": {
      "field": "d",
      "type": "temporal",
      "scale": {"nice": false},
      "axis": {"tickCount": {"interval": "month", "step": 2}, "format": "%Y-%m", "labelOverlap": false}
    },
    "y": {"field": "v", "type": "quantitative"}
  }
}`
		sc := compileForTest(t, raw)
		labels := collectBottomAxisLabels(sc.Root)
		want := []string{"2025-01", "2025-03", "2025-05", "2025-07"}
		if len(labels) != len(want) {
			t.Fatalf("got labels %v, want %v", labels, want)
		}
		for i := range want {
			if labels[i] != want[i] {
				t.Errorf("label[%d] = %q, want %q", i, labels[i], want[i])
			}
		}
	})

	t.Run("temporal scale.padding insets min and max points", func(t *testing.T) {
		t.Parallel()
		raw := `{
  "width": 300,
  "height": 200,
  "data": {"values": [
    {"d": "2025-01-01", "v": 10},
    {"d": "2025-06-01", "v": 20}
  ]},
  "mark": "point",
  "encoding": {
    "x": {
      "field": "d",
      "type": "temporal",
      "scale": {"nice": false, "padding": 15}
    },
    "y": {"field": "v", "type": "quantitative"}
  }
}`
		sc := compileForTest(t, raw)
		var xs []float64
		for _, it := range collectItems(sc.Root) {
			if sym, ok := it.(*scene.Symbol); ok && sym.Class == "mark-symbol" {
				xs = append(xs, sym.X)
			}
		}
		if len(xs) != 2 {
			t.Fatalf("got %d symbols, want 2", len(xs))
		}
		if math.Abs(xs[0]-15) > 1e-6 || math.Abs(xs[1]-285) > 1e-6 {
			t.Errorf("symbol X positions = %v, want [15, 285]", xs)
		}
	})

	t.Run("config.scale.continuousPadding applies to temporal scale", func(t *testing.T) {
		t.Parallel()
		raw := `{
  "width": 300,
  "height": 200,
  "config": {"scale": {"continuousPadding": 20}},
  "data": {"values": [
    {"d": "2025-01-01", "v": 10},
    {"d": "2025-06-01", "v": 20}
  ]},
  "mark": "point",
  "encoding": {
    "x": {
      "field": "d",
      "type": "temporal",
      "scale": {"nice": false}
    },
    "y": {"field": "v", "type": "quantitative"}
  }
}`
		sc := compileForTest(t, raw)
		var xs []float64
		for _, it := range collectItems(sc.Root) {
			if sym, ok := it.(*scene.Symbol); ok && sym.Class == "mark-symbol" {
				xs = append(xs, sym.X)
			}
		}
		if len(xs) != 2 {
			t.Fatalf("got %d symbols, want 2", len(xs))
		}
		if math.Abs(xs[0]-20) > 1e-6 || math.Abs(xs[1]-280) > 1e-6 {
			t.Errorf("symbol X positions = %v, want [20, 280]", xs)
		}
	})
}

func collectBottomAxisLabels(root *scene.Group) []string {
	var labels []string
	var walk func(g *scene.Group)
	walk = func(g *scene.Group) {
		if g == nil {
			return
		}
		// Bottom axis group sits at Y > 0 (plotH) and X == 0.
		if g.Role == "axis" && g.Y > 0 {
			for _, it := range g.Items {
				if txt, ok := it.(*scene.Text); ok && txt.Class == "role-axis-label" {
					labels = append(labels, txt.Text)
				}
			}
			return
		}
		for _, it := range g.Items {
			if sub, ok := it.(*scene.Group); ok {
				walk(sub)
			}
		}
	}
	walk(root)
	return labels
}
