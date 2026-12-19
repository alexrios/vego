package color

import "testing"

func TestParseCSSColors(t *testing.T) {
	t.Parallel()

	cases := []struct {
		in   string
		want RGBA
		hex  string
	}{
		{"#f0a", RGBA{R: 255, G: 0, B: 170, A: 255}, "#ff00aa"},
		{"#f0a8", RGBA{R: 255, G: 0, B: 170, A: 136}, "#ff00aa88"},
		{"#0F172A", RGBA{R: 15, G: 23, B: 42, A: 255}, "#0f172a"},
		{"#0F172A80", RGBA{R: 15, G: 23, B: 42, A: 128}, "#0f172a80"},
		{"rgb(255, 128, 0)", RGBA{R: 255, G: 128, B: 0, A: 255}, "#ff8000"},
		{"rgba(255, 0, 128, 0.5)", RGBA{R: 255, G: 0, B: 128, A: 128}, "#ff008080"},
		{"rgb(100% 0% 50% / 50%)", RGBA{R: 255, G: 0, B: 128, A: 128}, "#ff008080"},
		{"hsl(120, 100%, 50%)", RGBA{R: 0, G: 255, B: 0, A: 255}, "#00ff00"},
		{"hsla(240deg 100% 50% / 0.25)", RGBA{R: 0, G: 0, B: 255, A: 64}, "#0000ff40"},
		{"steelblue", RGBA{R: 70, G: 130, B: 180, A: 255}, "#4682b4"},
		{"RebeccaPurple", RGBA{R: 102, G: 51, B: 153, A: 255}, "#663399"},
		{"transparent", RGBA{R: 0, G: 0, B: 0, A: 0}, "#00000000"},
		{"none", RGBA{None: true}, "none"},
	}

	for _, tc := range cases {
		got, err := Parse(tc.in)
		if err != nil {
			t.Fatalf("Parse(%q) error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Errorf("Parse(%q) = %+v, want %+v", tc.in, got, tc.want)
		}
		if got.FormatHex() != tc.hex {
			t.Errorf("Parse(%q).FormatHex() = %q, want %q", tc.in, got.FormatHex(), tc.hex)
		}
	}

	for _, bad := range []string{"", "#12", "#gggggg", "rgb(1,2)", "notacolor"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) succeeded, expected error", bad)
		}
	}
}

func TestInterpolationAndRamps(t *testing.T) {
	t.Parallel()

	a := MustParse("#000000")
	b := MustParse("#ffffff")

	for _, space := range []Space{SpaceRGB, SpaceLab, SpaceOKLab} {
		if got := Interpolate(a, b, 0, space); got != a {
			t.Errorf("Interpolate(%s, 0) = %+v, want %+v", space, got, a)
		}
		if got := Interpolate(a, b, 1, space); got != b {
			t.Errorf("Interpolate(%s, 1) = %+v, want %+v", space, got, b)
		}
		mid := Interpolate(a, b, 0.5, space)
		if mid.R < 90 || mid.R > 160 || mid.R != mid.G || mid.G != mid.B {
			t.Errorf("Interpolate(%s, 0.5) grayscale midpoint out of range: %+v", space, mid)
		}
	}

	ramp, err := ParseRamp([]string{"#ff0000", "#00ff00", "#0000ff"}, SpaceOKLab)
	if err != nil {
		t.Fatalf("ParseRamp error: %v", err)
	}
	if got := ramp.At(0); got != MustParse("#ff0000") {
		t.Errorf("ramp.At(0) = %s, want #ff0000", got.FormatHex())
	}
	if got := ramp.At(0.5); got != MustParse("#00ff00") {
		t.Errorf("ramp.At(0.5) = %s, want #00ff00", got.FormatHex())
	}
	if got := ramp.At(1); got != MustParse("#0000ff") {
		t.Errorf("ramp.At(1) = %s, want #0000ff", got.FormatHex())
	}
	if stops := ramp.Stops(5); len(stops) != 5 || stops[0].Offset != 0 || stops[4].Offset != 1 {
		t.Errorf("unexpected ramp stops: %+v", stops)
	}

	if cols, ok := Scheme("viridis"); !ok || len(cols) < 5 {
		t.Errorf("expected viridis scheme, got ok=%v len=%d", ok, len(cols))
	}
}
