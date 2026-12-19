package render

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"image"
	stdcolor "image/color"
	"image/png"
	"io"
	"math"
	"strings"
	"sync"
	"testing"

	"github.com/alexrios/vego/internal/fonts"
	"github.com/alexrios/vego/internal/scene"
)

func assertValidXML(t *testing.T, data []byte) {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		_, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return
		}
		if err != nil {
			t.Fatalf("invalid XML: %v\nSVG:\n%s", err, string(data))
		}
	}
}

func assertRGBNear(t *testing.T, label string, got stdcolor.RGBA, wantR, wantG, wantB uint8, tol int) {
	t.Helper()
	diff := func(a, b uint8) int {
		d := int(a) - int(b)
		if d < 0 {
			return -d
		}
		return d
	}
	if diff(got.R, wantR) > tol || diff(got.G, wantG) > tol || diff(got.B, wantB) > tol {
		t.Errorf("%s: got RGBA(%d,%d,%d,%d), want RGB(%d,%d,%d) ±%d", label, got.R, got.G, got.B, got.A, wantR, wantG, wantB, tol)
	}
}

func TestSVGXMLValidityRealTextAndDeterminism(t *testing.T) {
	t.Parallel()

	reg, err := fonts.NewEmbeddedRegistry()
	if err != nil {
		t.Fatal(err)
	}

	sc := &scene.Scene{
		Width:      400,
		Height:     240,
		Background: "#ABCDEF",
		Padding:    scene.Padding{Top: 10, Right: 10, Bottom: 10, Left: 10},
		Root: &scene.Group{
			Role: "chart",
			Items: []scene.Item{
				&scene.Rect{
					X: 20, Y: 40, Width: 60, Height: 120,
					Fill: "#2563EB", CornerRadiusTopLeft: 4, CornerRadiusTopRight: 4,
					AriaLabel: "k: A & B; v: 12,5",
				},
				&scene.Text{
					X: 20, Y: 20,
					Text:       "ProjectOmega & <MAU> 10.000 (mai/26)",
					Font:       "Outfit, Helvetica, Arial, sans-serif",
					FontSize:   14,
					FontWeight: 600,
					Baseline:   "top",
					Fill:       "#0F172A",
				},
				&scene.Text{
					X: 20, Y: 180,
					Lines:    []string{"Linha 1", "Linha 2"},
					Font:     "Outfit, sans-serif",
					FontSize: 11,
					Limit:    150,
					Fill:     "#334155",
				},
			},
		},
	}

	ctx := context.Background()
	svg1, err := RenderSVG(ctx, sc, Options{Fonts: reg})
	if err != nil {
		t.Fatalf("RenderSVG() error = %v", err)
	}
	svg2, err := RenderSVG(ctx, sc, Options{Fonts: reg})
	if err != nil {
		t.Fatalf("RenderSVG() 2nd error = %v", err)
	}
	if !bytes.Equal(svg1, svg2) {
		t.Fatalf("SVG output is not deterministic across repeated calls")
	}

	assertValidXML(t, svg1)

	str := string(svg1)
	for _, want := range []string{
		`version="1.1"`,
		`viewBox="0 0 420 260"`,
		`fill="#ABCDEF"`,
		`aria-label="k: A &amp; B; v: 12,5"`,
		`<text `,
		`font-family="Outfit, Helvetica, Arial, sans-serif"`,
		`font-weight="600"`,
		`ProjectOmega &amp; &lt;MAU&gt; 10.000 (mai/26)`,
		`<tspan `,
		`Linha 1`,
		`Linha 2`,
	} {
		if !strings.Contains(str, want) {
			t.Errorf("SVG missing %q\nSVG:\n%s", want, str)
		}
	}
}

func TestPNGScale1xVs2xAndCornerRGB(t *testing.T) {
	t.Parallel()

	reg, err := fonts.NewEmbeddedRegistry()
	if err != nil {
		t.Fatal(err)
	}

	sc := &scene.Scene{
		Width:      300,
		Height:     200,
		Background: "#0F172A",
		Root: &scene.Group{
			Items: []scene.Item{
				&scene.Rect{X: 100, Y: 50, Width: 100, Height: 100, Fill: "#22C55E"},
				&scene.Text{X: 150, Y: 30, Text: "Título 12,5%", Align: "center", Baseline: "middle", FontSize: 14, Fill: "#F8FAFC"},
			},
		},
	}

	ctx := context.Background()
	png1, err := RenderPNG(ctx, sc, Options{Scale: 1, Fonts: reg})
	if err != nil {
		t.Fatalf("RenderPNG 1x error = %v", err)
	}
	png2, err := RenderPNG(ctx, sc, Options{Scale: 2, Fonts: reg})
	if err != nil {
		t.Fatalf("RenderPNG 2x error = %v", err)
	}

	img1, err := png.Decode(bytes.NewReader(png1))
	if err != nil {
		t.Fatalf("decode 1x PNG: %v", err)
	}
	img2, err := png.Decode(bytes.NewReader(png2))
	if err != nil {
		t.Fatalf("decode 2x PNG: %v", err)
	}

	b1, b2 := img1.Bounds(), img2.Bounds()
	if b1.Dx() != 300 || b1.Dy() != 200 {
		t.Fatalf("1x bounds = %dx%d, want 300x200", b1.Dx(), b1.Dy())
	}
	if b2.Dx() != 600 || b2.Dy() != 400 {
		t.Fatalf("2x bounds = %dx%d, want 600x400", b2.Dx(), b2.Dy())
	}

	// Verify dark background corner RGB (#0F172A = 15, 23, 42) and center green rect (#22C55E = 34, 197, 94).
	corner := stdcolor.RGBAModel.Convert(img2.At(2, 2)).(stdcolor.RGBA)
	assertRGBNear(t, "dark corner", corner, 0x0F, 0x17, 0x2A, 1)

	center := stdcolor.RGBAModel.Convert(img2.At(300, 200)).(stdcolor.RGBA)
	assertRGBNear(t, "center green rect", center, 0x22, 0xC5, 0x5E, 1)
}

func TestClippedPanelPNGAndSVG(t *testing.T) {
	t.Parallel()

	sc := &scene.Scene{
		Width:      200,
		Height:     200,
		Background: "#FFFFFF",
		Root: &scene.Group{
			Items: []scene.Item{
				&scene.Group{
					X: 50, Y: 50, Width: 100, Height: 100, Clip: true,
					Items: []scene.Item{
						// Intentionally overflows well outside the [50,150]x[50,150] clip box.
						&scene.Rect{X: -40, Y: -40, Width: 180, Height: 180, Fill: "#EF4444"},
					},
				},
			},
		},
	}

	ctx := context.Background()
	svgBytes, err := RenderSVG(ctx, sc, Options{})
	if err != nil {
		t.Fatalf("RenderSVG clipped error = %v", err)
	}
	assertValidXML(t, svgBytes)
	if !strings.Contains(string(svgBytes), "<clipPath ") || !strings.Contains(string(svgBytes), `clip-path="url(#vego-clip-1)"`) {
		t.Errorf("SVG missing clipPath definition or reference:\n%s", string(svgBytes))
	}

	img, err := RenderToImage(ctx, sc, Options{Scale: 1})
	if err != nil {
		t.Fatalf("RenderToImage clipped error = %v", err)
	}

	// Inside clip box [50,150]x[50,150]: red (#EF4444 = 239, 68, 68).
	assertRGBNear(t, "inside clip (100,100)", img.RGBAAt(100, 100), 0xEF, 0x44, 0x44, 1)
	// Outside clip box (but inside overflowing rect [10,190]): must remain white background!
	assertRGBNear(t, "outside clip left (30,100)", img.RGBAAt(30, 100), 255, 255, 255, 0)
	assertRGBNear(t, "outside clip top (100,30)", img.RGBAAt(100, 30), 255, 255, 255, 0)
	assertRGBNear(t, "outside clip right (170,100)", img.RGBAAt(170, 100), 255, 255, 255, 0)
	assertRGBNear(t, "outside clip bottom (100,170)", img.RGBAAt(100, 170), 255, 255, 255, 0)
}

func TestGradientBarPNGAndSVG(t *testing.T) {
	t.Parallel()

	grad := scene.LinearGradient{
		ID: "legend-grad",
		X1: 0, Y1: 0, X2: 1, Y2: 0,
		Stops: []scene.GradientStop{
			{Offset: 0, Color: "#FF0000"},
			{Offset: 1, Color: "#0000FF"},
		},
	}
	vGrad := &scene.LinearGradient{
		ID: "legend-vert",
		X1: 0, Y1: 1, X2: 0, Y2: 0, // bottom red -> top blue
		Stops: []scene.GradientStop{
			{Offset: 0, Color: "#FF0000"},
			{Offset: 1, Color: "#0000FF"},
		},
	}

	sc := &scene.Scene{
		Width:      240,
		Height:     120,
		Background: "#FFFFFF",
		Gradients:  []scene.LinearGradient{grad},
		Root: &scene.Group{
			Items: []scene.Item{
				&scene.Rect{X: 20, Y: 20, Width: 160, Height: 24, Fill: "url(#legend-grad)"},
				&scene.Rect{X: 200, Y: 20, Width: 20, Height: 80, FillGradient: vGrad},
			},
		},
	}

	ctx := context.Background()
	svgBytes, err := RenderSVG(ctx, sc, Options{})
	if err != nil {
		t.Fatalf("RenderSVG gradient error = %v", err)
	}
	assertValidXML(t, svgBytes)
	svgStr := string(svgBytes)
	for _, want := range []string{`id="legend-grad"`, `id="legend-vert"`, `fill="url(#legend-grad)"`, `fill="url(#legend-vert)"`} {
		if !strings.Contains(svgStr, want) {
			t.Errorf("SVG missing %q", want)
		}
	}

	img, err := RenderToImage(ctx, sc, Options{Scale: 1})
	if err != nil {
		t.Fatalf("RenderToImage gradient error = %v", err)
	}

	// Horizontal gradient at x in [20, 180], y = 32: left red, mid purple, right blue.
	assertRGBNear(t, "h-grad left", img.RGBAAt(21, 32), 254, 0, 1, 6)
	assertRGBNear(t, "h-grad mid", img.RGBAAt(100, 32), 127, 0, 127, 8)
	assertRGBNear(t, "h-grad right", img.RGBAAt(178, 32), 1, 0, 254, 6)

	// Vertical gradient (Y1=1 bottom red -> Y2=0 top blue) at x = 210, y in [20, 100].
	assertRGBNear(t, "v-grad top (blue)", img.RGBAAt(210, 21), 2, 0, 253, 8)
	assertRGBNear(t, "v-grad bottom (red)", img.RGBAAt(210, 98), 253, 0, 2, 8)
}

func TestAllMarksSVGAndPNG(t *testing.T) {
	t.Parallel()

	reg, err := fonts.NewEmbeddedRegistry()
	if err != nil {
		t.Fatal(err)
	}

	items := []scene.Item{
		&scene.Rect{X: 10, Y: 10, Width: 60, Height: 30, CornerRadius: 6, Fill: "#3B82F6", Stroke: "#1D4ED8", StrokeWidth: 1.5},
		&scene.Rule{X: 10, Y: 55, X2: 380, Y2: 55, Stroke: "#94A3B8", StrokeWidth: 1, StrokeDash: []float64{4, 2}},
		&scene.Line{
			Points:      []scene.Point{{X: 20, Y: 120}, {X: 80, Y: 80}, {X: 140, Y: 110}, {X: 200, Y: 70}},
			Interpolate: "monotone", Stroke: "#10B981", StrokeWidth: 2.5, StrokeCap: "round", StrokeJoin: "round",
		},
		&scene.Area{
			Points: []scene.AreaPoint{
				{X: 20, Y: 180, X2: 20, Y2: 220},
				{X: 100, Y: 150, X2: 100, Y2: 220},
				{X: 180, Y: 170, X2: 180, Y2: 220},
			},
			Interpolate: "basis", Fill: "#60A5FA", FillOpacity: 0.4, Stroke: "#2563EB", StrokeWidth: 1,
		},
		&scene.Arc{
			X: 300, Y: 140, InnerRadius: 25, OuterRadius: 55,
			StartAngle: 0, EndAngle: math.Pi * 1.2, PadAngle: 0.03, CornerRadius: 3,
			Fill: "#F59E0B", Stroke: "#FFFFFF", StrokeWidth: 1.5,
		},
		&scene.Path{
			X: 240, Y: 210, D: "M0,0 L40,5 L30,35 L-5,25 Z",
			Fill: "#8B5CF6", Stroke: "#4C1D95", StrokeWidth: 1,
		},
		&scene.Text{
			X: 350, Y: 220, Text: "Rotacionado", Angle: -45, Align: "right", Baseline: "middle",
			FontSize: 12, FontWeight: 700, Fill: "#0F172A",
		},
	}

	shapes := []string{
		"circle", "square", "cross", "diamond", "triangle",
		"triangle-up", "triangle-down", "triangle-left", "triangle-right",
		"wedge", "arrow", "stroke",
	}
	for i, sh := range shapes {
		items = append(items, &scene.Symbol{
			X: 20 + float64(i)*28, Y: 260, Shape: sh, Size: 100,
			Fill: "#EC4899", Stroke: "#831843", StrokeWidth: 1,
		})
	}

	sc := &scene.Scene{
		Width:      400,
		Height:     300,
		Background: "#FFFFFF",
		Root:       &scene.Group{Items: items},
	}

	ctx := context.Background()
	svgBytes, err := RenderSVG(ctx, sc, Options{Fonts: reg})
	if err != nil {
		t.Fatalf("RenderSVG all marks error = %v", err)
	}
	assertValidXML(t, svgBytes)

	img, err := RenderToImage(ctx, sc, Options{Scale: 2, Fonts: reg})
	if err != nil {
		t.Fatalf("RenderToImage all marks error = %v", err)
	}
	if img.Bounds() != image.Rect(0, 0, 800, 600) {
		t.Fatalf("unexpected bounds %v", img.Bounds())
	}

	// Verify non-blank pixels exist across the rendered image.
	nonWhite := 0
	for y := 0; y < img.Bounds().Dy(); y += 4 {
		for x := 0; x < img.Bounds().Dx(); x += 4 {
			c := img.RGBAAt(x, y)
			if c.R != 255 || c.G != 255 || c.B != 255 {
				nonWhite++
			}
		}
	}
	if nonWhite < 200 {
		t.Fatalf("expected substantial rendered content, found only %d non-white sampled pixels", nonWhite)
	}
}

func TestDimensionSafetyCapsAndContextCancellation(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	tooWide := &scene.Scene{Width: 10000, Height: 100, Root: &scene.Group{}}
	if _, err := RenderToImage(ctx, tooWide, Options{Scale: 2}); err == nil {
		t.Errorf("expected error for width 20000 > MaxWidth %d", MaxWidth)
	}

	tooManyPixels := &scene.Scene{Width: 9000, Height: 9000, Root: &scene.Group{}}
	if _, err := RenderToImage(ctx, tooManyPixels, Options{Scale: 1}); err == nil {
		t.Errorf("expected error for 81M pixels > MaxPixels %d", MaxPixels)
	}

	customCap := &scene.Scene{Width: 500, Height: 500, Root: &scene.Group{}}
	if _, err := RenderToImage(ctx, customCap, Options{Scale: 1, MaxPixels: 100_000}); err == nil {
		t.Errorf("expected error for custom MaxPixels cap")
	}

	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	small := &scene.Scene{Width: 100, Height: 100, Background: "#FFFFFF", Root: &scene.Group{}}
	if _, err := RenderPNG(canceled, small, Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("RenderPNG canceled err = %v, want context.Canceled", err)
	}
	if _, err := RenderSVG(canceled, small, Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("RenderSVG canceled err = %v, want context.Canceled", err)
	}
}

func TestParallelRenderRaceFree(t *testing.T) {
	t.Parallel()

	reg, err := fonts.NewEmbeddedRegistry()
	if err != nil {
		t.Fatal(err)
	}

	sc := &scene.Scene{
		Width:      320,
		Height:     200,
		Background: "#FFFFFF",
		Root: &scene.Group{
			Items: []scene.Item{
				&scene.Rect{X: 20, Y: 40, Width: 80, Height: 120, Fill: "#2563EB", CornerRadiusTopLeft: 4, CornerRadiusTopRight: 4},
				&scene.Text{X: 20, Y: 20, Text: "Receita: R$ 1.250,00", Font: "Outfit, sans-serif", FontSize: 13, FontWeight: 600, Fill: "#0F172A"},
				&scene.Group{
					X: 120, Y: 40, Width: 160, Height: 120, Clip: true,
					Items: []scene.Item{
						&scene.Symbol{X: 80, Y: 60, Shape: "circle", Size: 120, Fill: "#10B981"},
					},
				},
			},
		},
	}

	ctx := context.Background()
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			if _, err := RenderSVG(ctx, sc, Options{Fonts: reg}); err != nil {
				t.Errorf("parallel RenderSVG error: %v", err)
			}
			if _, err := RenderPNG(ctx, sc, Options{Scale: 2, Fonts: reg}); err != nil {
				t.Errorf("parallel RenderPNG error: %v", err)
			}
		})
	}
	wg.Wait()
}
