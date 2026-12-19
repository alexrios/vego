package fonts

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/alexrios/vego/assets"
)

func TestEmbeddedFallbacksAndPortugueseGlyphs(t *testing.T) {
	t.Parallel()

	reg, err := NewEmbeddedRegistry()
	if err != nil {
		t.Fatalf("NewEmbeddedRegistry() error = %v", err)
	}

	// Verify distinct weights resolve cleanly.
	f400 := reg.Resolve("Helvetica, Arial, sans-serif", 400, false)
	f500 := reg.Resolve("Helvetica, Arial, sans-serif", 500, false)
	f700 := reg.Resolve("Helvetica, Arial, sans-serif", 700, false)
	fItalic := reg.Resolve("sans-serif", 400, true)
	fMono := reg.Resolve("JetBrains Mono, monospace", 400, false)

	if f400.Weight != 400 || f400.Italic {
		t.Errorf("expected 400 normal, got weight=%d italic=%v", f400.Weight, f400.Italic)
	}
	if f500.Weight != 500 {
		t.Errorf("expected 500, got weight=%d", f500.Weight)
	}
	if f700.Weight != 700 {
		t.Errorf("expected 700, got weight=%d", f700.Weight)
	}
	if !fItalic.Italic {
		t.Errorf("expected italic face")
	}
	if fMono.Family != "Go Mono" {
		t.Errorf("expected Go Mono fallback, got %q", fMono.Family)
	}

	// Verify Portuguese diacritics and common chart symbols exist in fallback sans.
	for _, r := range "áàâãéêíóôõúçÁÀÂÃÉÊÍÓÔÕÚÇR$%–—…" {
		if !f400.HasRune(r) {
			t.Errorf("embedded Go-Regular missing glyph for %q (U+%04X)", r, r)
		}
	}

	w := reg.MeasureWidth("sans-serif", 400, false, 12, "Receita mensal (R$ 1.250,00)")
	if w <= 50 {
		t.Errorf("MeasureWidth too small: %v", w)
	}
	wBold := reg.MeasureWidth("sans-serif", 700, false, 12, "Receita mensal (R$ 1.250,00)")
	if wBold <= 50 {
		t.Errorf("bold MeasureWidth too small: %v", wBold)
	}
}

func TestStaticRankedAboveVariableFonts(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	regBytes, err := assets.ReadFallbackFont("fonts/Go-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	medBytes, err := assets.ReadFallbackFont("fonts/Go-Medium.ttf")
	if err != nil {
		t.Fatal(err)
	}
	boldBytes, err := assets.ReadFallbackFont("fonts/Go-Bold.ttf")
	if err != nil {
		t.Fatal(err)
	}

	// Simulate ~/Library/Fonts having Outfit[wght].ttf alongside static Outfit weights.
	files := map[string][]byte{
		"Outfit[wght].ttf":    regBytes,
		"Outfit-Regular.ttf":  regBytes,
		"Outfit-SemiBold.ttf": medBytes,
		"Outfit-Bold.ttf":     boldBytes,
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(tmp, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	reg, err := NewRegistry(tmp)
	if err != nil {
		t.Fatalf("NewRegistry() error = %v", err)
	}
	if warn := reg.CheckFontWarning("Outfit, Helvetica, Arial, sans-serif"); warn != "" {
		t.Fatalf("expected no warning when Outfit exists, got %q", warn)
	}

	cases := []struct {
		reqWeight int
		wantBase  string
	}{
		{400, "Outfit-Regular.ttf"},
		{500, "Outfit-SemiBold.ttf"}, // equidistant 400 vs 600 -> deterministic heavier (600)
		{600, "Outfit-SemiBold.ttf"},
		{700, "Outfit-Bold.ttf"},
		{300, "Outfit-Regular.ttf"},
	}
	for _, tc := range cases {
		face := reg.Resolve("Outfit, Helvetica, sans-serif", tc.reqWeight, false)
		if face == nil {
			t.Fatalf("weight %d resolved to nil", tc.reqWeight)
		}
		if face.Variable {
			t.Errorf("weight %d resolved to variable font %s; must prefer static", tc.reqWeight, face.Path)
		}
		if filepath.Base(face.Path) != tc.wantBase {
			t.Errorf("weight %d: got %s, want %s", tc.reqWeight, filepath.Base(face.Path), tc.wantBase)
		}
	}
}

func TestVariableFontUsedOnlyWhenNoStaticExists(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	regBytes, err := assets.ReadFallbackFont("fonts/Go-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "Outfit[wght].ttf"), regBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	reg, err := NewRegistry(tmp)
	if err != nil {
		t.Fatalf("NewRegistry() error = %v", err)
	}
	face := reg.Resolve("Outfit", 600, false)
	if filepath.Base(face.Path) != "Outfit[wght].ttf" {
		t.Errorf("expected variable fallback Outfit[wght].ttf, got %s", face.Path)
	}
}

func TestMissingOutfitWarning(t *testing.T) {
	t.Parallel()

	emptyDir := t.TempDir()
	reg, err := NewRegistry(emptyDir)
	if err != nil {
		t.Fatalf("NewRegistry() error = %v", err)
	}

	got := reg.CheckFontWarning("Outfit, Helvetica, Arial, sans-serif")
	want := "aviso: Outfit não encontrada em ~/Library/Fonts; o render cai para Helvetica/Arial"
	if got != want {
		t.Errorf("CheckFontWarning() = %q, want %q", got, want)
	}
	if got2 := reg.CheckFontWarning("Helvetica, Arial, sans-serif"); got2 != "" {
		t.Errorf("non-Outfit font should not warn, got %q", got2)
	}
}

func TestTruncateAndBaselineOffsets(t *testing.T) {
	t.Parallel()

	reg, err := NewEmbeddedRegistry()
	if err != nil {
		t.Fatal(err)
	}

	full := "Departamento de Engenharia de Plataforma e Confiabilidade"
	fullW := reg.MeasureWidth("sans-serif", 400, false, 12, full)
	trunc := reg.Truncate("sans-serif", 400, false, 12, full, 90, "")
	if !strings.HasSuffix(trunc, "\u2026") {
		t.Errorf("expected ellipsis suffix, got %q", trunc)
	}
	truncW := reg.MeasureWidth("sans-serif", 400, false, 12, trunc)
	if truncW > 90+0.01 {
		t.Errorf("truncated width %v exceeds limit 90 (text=%q)", truncW, trunc)
	}
	if same := reg.Truncate("sans-serif", 400, false, 12, full, fullW+10, ""); same != full {
		t.Errorf("expected unchanged string when within limit, got %q", same)
	}

	// Vega baseline offsets at h=10, lineHeight=12.
	if got := BaselineOffset("top", 10, 12); got != 8 {
		t.Errorf("top offset = %v, want 8", got)
	}
	if got := BaselineOffset("middle", 10, 12); got != 3 {
		t.Errorf("middle offset = %v, want 3", got)
	}
	if got := BaselineOffset("bottom", 10, 12); got != -2 {
		t.Errorf("bottom offset = %v, want -2", got)
	}
	if got := BaselineOffset("line-top", 10, 12); got != 9 {
		t.Errorf("line-top offset = %v, want 9", got)
	}
	if got := BaselineOffset("line-bottom", 10, 12); got != -3 {
		t.Errorf("line-bottom offset = %v, want -3", got)
	}
	if got := BaselineOffset("alphabetic", 10, 12); got != 0 {
		t.Errorf("alphabetic offset = %v, want 0", got)
	}
}

func TestRegistryConcurrentRaceFree(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	regBytes, err := assets.ReadFallbackFont("fonts/Go-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	boldBytes, err := assets.ReadFallbackFont("fonts/Go-Bold.ttf")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "Outfit-Regular.ttf"), regBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "Outfit-Bold.ttf"), boldBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	reg, err := NewRegistry(tmp)
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for g := range 16 {
		wg.Go(func() {
			for i := range 25 {
				w := 400
				if (g+i)%2 == 1 {
					w = 700
				}
				face := reg.Resolve("Outfit, sans-serif", w, false)
				_ = reg.MeasureWidth("Outfit", w, false, 14, "MAU mensal: 10.000 (mai/26)")
				_ = reg.Truncate("Outfit", w, false, 12, "Texto longo para truncar em paralelo", 60, "…")
				cfFam, err := face.NewCanvasFamily()
				if err != nil {
					t.Errorf("NewCanvasFamily error: %v", err)
					return
				}
				_ = cfFam.Face(12)
			}
		})
	}
	wg.Wait()
}

func TestParseFontWeightAndHostOutfitStaticPreference(t *testing.T) {
	t.Parallel()

	if got := ParseFontWeight("bold"); got != 700 {
		t.Errorf("ParseFontWeight(bold) = %d, want 700", got)
	}
	if got := ParseFontWeight("600"); got != 600 {
		t.Errorf("ParseFontWeight(600) = %d, want 600", got)
	}
	if got := ParseFontWeight(float64(500)); got != 500 {
		t.Errorf("ParseFontWeight(500.0) = %d, want 500", got)
	}

	// If the host has Outfit installed in ~/Library/Fonts (incl. Outfit[wght].ttf alongside
	// static TTFs), verify that static weights strictly win over variable Outfit[wght].ttf.
	defaultDir := DefaultFontsDir()
	if defaultDir == "" {
		return
	}
	reg, err := NewRegistry(defaultDir)
	if err != nil {
		t.Fatalf("NewRegistry(DefaultFontsDir) error = %v", err)
	}
	if !reg.HasFamily("outfit") {
		return
	}
	for _, w := range []int{400, 500, 600, 700} {
		face := reg.Resolve("Outfit, Helvetica, Arial, sans-serif", w, false)
		if face == nil {
			t.Fatalf("Resolve(Outfit, %d) returned nil", w)
		}
		if face.Variable {
			t.Errorf("host ~/Library/Fonts resolved weight %d to variable font %s instead of static weight", w, face.Path)
		}
	}
}
