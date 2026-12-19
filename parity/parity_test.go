//go:build parity

package parity_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json/v2"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alexrios/vego"
)

type chromeBaselineEntry struct {
	Width       float64  `json:"width"`
	Height      float64  `json:"height"`
	TextCount   int      `json:"text_count"`
	SampleTexts []string `json:"sample_texts"`
}

type paritySpecCase struct {
	name            string
	wantSubstrings  []string
	wantColors      []string
	wantPathMin     int
	checkDarkMode   bool
	minPNG2xWidth   int
	minPNG2xHeight  int
	requireTextElem bool
}

var parityCorpus = []paritySpecCase{
	{
		name:            "00_canonical_mau",
		wantSubstrings:  []string{"MAU cresceu 13%", "mai/26", "ago/26", "10.000"},
		wantColors:      []string{"#FFFFFF", "#0072B2"},
		checkDarkMode:   true,
		minPNG2xWidth:   600,
		minPNG2xHeight:  400,
		requireTextElem: true,
	},
	{
		name:            "01_horizontal_sorted_bar",
		wantSubstrings:  []string{"Suporte técnico", "4.000", "Chamados resolvidos (un)"},
		wantColors:      []string{"#FFFFFF", "#0072B2"},
		requireTextElem: true,
	},
	{
		name:            "02_ranking_emphasis",
		wantSubstrings:  []string{"Pagamentos", "Core API", "184", "152"},
		wantColors:      []string{"#FFFFFF", "#0072B2", "#CBD5E1"},
		requireTextElem: true,
	},
	{
		name:            "03_single_series_time_line",
		wantSubstrings:  []string{"Latência p95", "mai/26", "ago/26"},
		wantColors:      []string{"#FFFFFF", "#0072B2"},
		requireTextElem: true,
	},
	{
		name:            "04_multi_series_line_direct_labels",
		wantSubstrings:  []string{"Web", "iOS", "Android", "Adoção (%)"},
		wantColors:      []string{"#FFFFFF", "#0072B2", "#D55E00", "#009E73"},
		requireTextElem: true,
	},
	{
		name:            "05_dumbbell_slope",
		wantSubstrings:  []string{"Checkout", "Billing", "Q1", "Q2", "Cobertura (%)"},
		wantColors:      []string{"#FFFFFF", "#0072B2", "#93C5FD"},
		requireTextElem: true,
	},
	{
		name:            "06a_stacked_bar",
		wantSubstrings:  []string{"Parcerias B2B", "Venda direta", "Autoatendimento", "Participação (%)"},
		wantColors:      []string{"#FFFFFF", "#0072B2", "#D55E00", "#009E73"},
		requireTextElem: true,
	},
	{
		name:            "06b_arc_donut_3slice",
		wantSubstrings:  []string{"B2B 56%", "Direta 29%", "Self 15%", "Canal"},
		wantColors:      []string{"#FFFFFF", "#0072B2", "#D55E00", "#009E73"},
		wantPathMin:     3,
		requireTextElem: true,
	},
	{
		name:            "07_stacked_area_100pct",
		wantSubstrings:  []string{"Orgânico", "Parcerias", "Pago", "Participação (%)"},
		wantColors:      []string{"#FFFFFF", "#0072B2", "#D55E00", "#009E73"},
		requireTextElem: true,
	},
	{
		name:            "08a_histogram_bin",
		wantSubstrings:  []string{"Latência (ms)", "Requisições (un)"},
		wantColors:      []string{"#FFFFFF", "#0072B2"},
		requireTextElem: true,
	},
	{
		name:            "08b_kde_density",
		wantSubstrings:  []string{"Latência (ms)", "Densidade (prob/ms)"},
		wantColors:      []string{"#FFFFFF", "#0072B2"},
		requireTextElem: true,
	},
	{
		name:            "09_boxplot_by_group",
		wantSubstrings:  []string{"Auth", "Billing", "Catalog", "Search", "Latência (ms)"},
		wantColors:      []string{"#FFFFFF"},
		requireTextElem: true,
	},
	{
		name:            "10_scatter_regression_outliers",
		wantSubstrings:  []string{"/search", "/export", "Volume (req/min)", "Latência p95 (ms)"},
		wantColors:      []string{"#FFFFFF", "#0072B2"},
		requireTextElem: true,
	},
	{
		name:            "11_diverging_bar_zero",
		wantSubstrings:  []string{"Sudeste", "Norte", "Desvio da meta (pp)"},
		wantColors:      []string{"#FFFFFF"},
		requireTextElem: true,
	},
	{
		name:            "12_diverging_stacked_bar",
		wantSubstrings:  []string{"Deploy contínuo", "Observabilidade", "Documentação", "Neutro"},
		wantColors:      []string{"#FFFFFF", "#D55E00", "#0072B2"},
		requireTextElem: true,
	},
	{
		name:            "13_heatmap_sequential_gradient",
		wantSubstrings:  []string{"Seg", "Dom", "00h", "12h", "Req/h (mil)"},
		wantColors:      []string{"#FFFFFF"},
		requireTextElem: true,
	},
	{
		name:            "14_funnel_horizontal_bar",
		wantSubstrings:  []string{"1. Visita", "5. Retenção 30d", "12.400 (100%)", "1.610 (13%)"},
		wantColors:      []string{"#FFFFFF"},
		requireTextElem: true,
	},
	{
		name:            "15a_choropleth_geoshape",
		wantSubstrings:  []string{"Sudeste e Sul lideram", "Adoção (/100k)"},
		wantColors:      []string{"#FFFFFF"},
		wantPathMin:     5,
		requireTextElem: true,
	},
	{
		name:            "15b_proportional_bubble_geo",
		wantSubstrings:  []string{"São Paulo e Rio", "Pedidos (un)"},
		wantColors:      []string{"#FFFFFF", "#0072B2"},
		wantPathMin:     5,
		requireTextElem: true,
	},
	{
		name:            "16_small_multiples_facet",
		wantSubstrings:  []string{"Alpha", "Beta", "Gamma", "Delta", "Epsilon", "Zeta", "0,0%"},
		wantColors:      []string{"#FFFFFF", "#0072B2"},
		requireTextElem: true,
	},
	{
		name:            "17a_grouped_bar_xoffset",
		wantSubstrings:  []string{"Q1", "Q2", "Q3", "Q4", "2025", "2026", "R$ "},
		wantColors:      []string{"#FFFFFF", "#0072B2", "#D55E00"},
		requireTextElem: true,
	},
	{
		name:            "17b_concat_hconcat_vconcat",
		wantSubstrings:  []string{"abr/26", "ago/26", "Volume (mi req)", "Disponibilidade (%)", "Incidentes sev-2 (un)"},
		wantColors:      []string{"#FFFFFF", "#0072B2"},
		checkDarkMode:   true,
		requireTextElem: true,
	},
}

func TestParityCorpusAll17FormsAndCanonicalMAU(t *testing.T) {
	t.Parallel()

	testdataDir := filepath.Join(".", "testdata")
	neutralTheme := mustLoadJSONObject(t, filepath.Join(testdataDir, "neutral_theme.json"))
	neutralDark := mustLoadJSONObject(t, filepath.Join(testdataDir, "neutral_theme_dark.json"))
	baseline := mustLoadBaseline(t, filepath.Join(testdataDir, "chrome_baseline.json"))

	outDir := strings.TrimSpace(os.Getenv("VEGO_PARITY_OUT_DIR"))
	if outDir != "" {
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			t.Fatalf("mkdir VEGO_PARITY_OUT_DIR: %v", err)
		}
	}

	for _, tc := range parityCorpus {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			specPath := filepath.Join(testdataDir, tc.name+".vl.json")
			specObj := mustLoadJSONObject(t, specPath)
			if err := embedLocalData(specObj, testdataDir); err != nil {
				t.Fatalf("embedLocalData(%s): %v", tc.name, err)
			}

			// Merge neutral light theme beneath spec.config (spec wins).
			specCfg, _ := specObj["config"].(map[string]any)
			specObj["config"] = deepMerge(neutralTheme, specCfg)

			specBytes, err := json.Marshal(specObj)
			if err != nil {
				t.Fatalf("marshal prepared spec: %v", err)
			}

			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()

			res, err := vego.RenderVegaLite(
				ctx,
				specBytes,
				vego.WithFormat(vego.FormatBoth),
				vego.WithScale(2),
				vego.WithFormatLocale(vego.PtBRFormat()),
				vego.WithTimeFormatLocale(vego.PtBRTimeFormat()),
			)
			if err != nil {
				t.Fatalf("vego.RenderVegaLite(%s) error: %v", tc.name, err)
			}
			if len(res.SVG) == 0 {
				t.Fatalf("%s: empty SVG output", tc.name)
			}
			if len(res.PNG) == 0 {
				t.Fatalf("%s: empty PNG output", tc.name)
			}

			if outDir != "" {
				_ = os.WriteFile(filepath.Join(outDir, tc.name+".svg"), res.SVG, 0o644)
				_ = os.WriteFile(filepath.Join(outDir, tc.name+".png"), res.PNG, 0o644)
			}

			// 1. Validate well-formed XML and parse SVG geometry/text stats.
			stats := parseAndValidateSVG(t, res.SVG)
			if stats.width <= 0 || stats.height <= 0 {
				t.Fatalf("%s: invalid SVG dimensions %.1fx%.1f", tc.name, stats.width, stats.height)
			}
			if tc.requireTextElem && stats.textCount == 0 {
				t.Errorf("%s: SVG has zero <text> elements (must emit real <text> for leakcheck)", tc.name)
			}
			if tc.wantPathMin > 0 && stats.pathCount < tc.wantPathMin {
				t.Errorf("%s: SVG path count = %d, want >= %d", tc.name, stats.pathCount, tc.wantPathMin)
			}

			// 2. Check expected pt-BR strings, labels, and theme colors.
			svgStr := string(res.SVG)
			for _, sub := range tc.wantSubstrings {
				if !strings.Contains(svgStr, sub) {
					t.Errorf("%s: SVG missing expected text %q", tc.name, sub)
				}
			}
			svgLower := strings.ToLower(svgStr)
			for _, col := range tc.wantColors {
				if !strings.Contains(svgLower, strings.ToLower(col)) {
					t.Errorf("%s: SVG missing expected color %q", tc.name, col)
				}
			}

			// 3. Check bounding-box non-overlap on sibling text elements sharing a coordinate group.
			if collisions := detectExactTextCollisions(stats.textNodes); len(collisions) > 0 {
				t.Errorf("%s: detected exact text label collisions: %v", tc.name, collisions)
			}

			// 4. Validate PNG decoding, 2x dimensions, and non-blank visual content.
			img, pngW, pngH := decodePNG(t, res.PNG)
			wantW := int(math.Round(stats.width * 2))
			wantH := int(math.Round(stats.height * 2))
			if absInt(pngW-wantW) > 4 || absInt(pngH-wantH) > 4 {
				t.Errorf("%s: 2x PNG dimensions = %dx%d, want ~%dx%d (from SVG %.1fx%.1f)",
					tc.name, pngW, pngH, wantW, wantH, stats.width, stats.height)
			}
			if tc.minPNG2xWidth > 0 && pngW < tc.minPNG2xWidth {
				t.Errorf("%s: 2x PNG width = %d, want >= %d", tc.name, pngW, tc.minPNG2xWidth)
			}
			if tc.minPNG2xHeight > 0 && pngH < tc.minPNG2xHeight {
				t.Errorf("%s: 2x PNG height = %d, want >= %d", tc.name, pngH, tc.minPNG2xHeight)
			}
			if !hasNonTrivialPixels(img) {
				t.Errorf("%s: rendered PNG appears blank (uniform color)", tc.name)
			}

			// 5. Differential dimension sanity against Chrome reference baseline.
			if ref, ok := baseline[tc.name]; ok {
				if stats.width < ref.Width*0.5 || stats.width > ref.Width*2.0 {
					t.Errorf("%s: SVG width %.1f far from Chrome baseline %.1f", tc.name, stats.width, ref.Width)
				}
				if stats.height < ref.Height*0.5 || stats.height > ref.Height*2.0 {
					t.Errorf("%s: SVG height %.1f far from Chrome baseline %.1f", tc.name, stats.height, ref.Height)
				}
			}

			// 6. Optional dark-mode parity check.
			if tc.checkDarkMode {
				darkObj := mustLoadJSONObject(t, specPath)
				if err := embedLocalData(darkObj, testdataDir); err != nil {
					t.Fatalf("embedLocalData dark(%s): %v", tc.name, err)
				}
				darkCfg := deepMerge(neutralTheme, neutralDark)
				origCfg, _ := darkObj["config"].(map[string]any)
				darkObj["config"] = deepMerge(darkCfg, origCfg)
				darkBytes, err := json.Marshal(darkObj)
				if err != nil {
					t.Fatalf("marshal dark spec: %v", err)
				}

				darkRes, err := vego.RenderVegaLite(
					ctx,
					darkBytes,
					vego.WithFormat(vego.FormatBoth),
					vego.WithScale(2),
					vego.WithFormatLocale(vego.PtBRFormat()),
					vego.WithTimeFormatLocale(vego.PtBRTimeFormat()),
				)
				if err != nil {
					t.Fatalf("vego.RenderVegaLite dark(%s) error: %v", tc.name, err)
				}
				if !strings.Contains(strings.ToLower(string(darkRes.SVG)), "#0f172a") {
					t.Errorf("%s (dark): SVG missing dark background #0F172A", tc.name)
				}
				darkImg, _, _ := decodePNG(t, darkRes.PNG)
				r, g, b, a := darkImg.At(2, 2).RGBA()
				if r>>8 != 0x0F || g>>8 != 0x17 || b>>8 != 0x2A || a>>8 != 0xFF {
					t.Errorf("%s (dark): corner pixel = RGBA(%d,%d,%d,%d), want #0F172A",
						tc.name, r>>8, g>>8, b>>8, a>>8)
				}
				if outDir != "" {
					_ = os.WriteFile(filepath.Join(outDir, tc.name+"_dark.png"), darkRes.PNG, 0o644)
				}
			}
		})
	}
}

type textNode struct {
	groupKey string
	x, y     float64
	fontSize float64
	text     string
}

type svgStats struct {
	width     float64
	height    float64
	textCount int
	pathCount int
	textNodes []textNode
}

func parseAndValidateSVG(t *testing.T, raw []byte) svgStats {
	t.Helper()
	var stats svgStats
	dec := xml.NewDecoder(bytes.NewReader(raw))

	var groupStack []string
	var inText bool
	var curText textNode

	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("invalid SVG XML: %v", err)
		}
		switch el := tok.(type) {
		case xml.StartElement:
			switch el.Name.Local {
			case "svg":
				for _, a := range el.Attr {
					switch a.Name.Local {
					case "width":
						stats.width = parseSVGFloat(a.Value)
					case "height":
						stats.height = parseSVGFloat(a.Value)
					}
				}
			case "g":
				tf := ""
				for _, a := range el.Attr {
					if a.Name.Local == "transform" {
						tf = a.Value
					}
				}
				groupStack = append(groupStack, tf)
			case "path":
				stats.pathCount++
			case "text":
				stats.textCount++
				inText = true
				curText = textNode{
					groupKey: strings.Join(groupStack, "|"),
					fontSize: 11,
				}
				for _, a := range el.Attr {
					switch a.Name.Local {
					case "x":
						curText.x = parseSVGFloat(a.Value)
					case "y":
						curText.y = parseSVGFloat(a.Value)
					case "font-size":
						if fs := parseSVGFloat(a.Value); fs > 0 {
							curText.fontSize = fs
						}
					case "transform":
						curText.groupKey += "|" + a.Value
					}
				}
			}
		case xml.CharData:
			if inText {
				curText.text += string(el)
			}
		case xml.EndElement:
			switch el.Name.Local {
			case "g":
				if len(groupStack) > 0 {
					groupStack = groupStack[:len(groupStack)-1]
				}
			case "text":
				curText.text = strings.TrimSpace(curText.text)
				if curText.text != "" {
					stats.textNodes = append(stats.textNodes, curText)
				}
				inText = false
			}
		}
	}
	return stats
}

func detectExactTextCollisions(nodes []textNode) []string {
	var collisions []string
	for i := range len(nodes) {
		for j := i + 1; j < len(nodes); j++ {
			a, b := nodes[i], nodes[j]
			if a.groupKey != b.groupKey {
				continue
			}
			if math.Abs(a.x-b.x) < 1.0 && math.Abs(a.y-b.y) < 1.0 {
				collisions = append(collisions, fmt.Sprintf("%q vs %q at (%.1f,%.1f)", a.text, b.text, a.x, a.y))
			}
		}
	}
	return collisions
}

func parseSVGFloat(s string) float64 {
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(s, "px"), "pt"))
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

func decodePNG(t *testing.T, raw []byte) (image.Image, int, int) {
	t.Helper()
	if !bytes.HasPrefix(raw, []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatalf("missing PNG magic header")
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("png.Decode: %v", err)
	}
	b := img.Bounds()
	return img, b.Dx(), b.Dy()
}

func hasNonTrivialPixels(img image.Image) bool {
	b := img.Bounds()
	if b.Empty() {
		return false
	}
	r0, g0, b0, a0 := img.At(b.Min.X, b.Min.Y).RGBA()
	stepX := max(1, b.Dx()/40)
	stepY := max(1, b.Dy()/40)
	diffCount := 0
	for y := b.Min.Y; y < b.Max.Y; y += stepY {
		for x := b.Min.X; x < b.Max.X; x += stepX {
			r, g, bl, a := img.At(x, y).RGBA()
			if r != r0 || g != g0 || bl != b0 || a != a0 {
				diffCount++
				if diffCount >= 20 {
					return true
				}
			}
		}
	}
	return false
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func mustLoadJSONObject(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var root any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatalf("unmarshal %s: %v", path, err)
	}
	obj, ok := root.(map[string]any)
	if !ok {
		t.Fatalf("%s: root is not a JSON object", path)
	}
	return obj
}

func mustLoadBaseline(t *testing.T, path string) map[string]chromeBaselineEntry {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read baseline %s: %v", path, err)
	}
	var out map[string]chromeBaselineEntry
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal baseline: %v", err)
	}
	return out
}

func deepMerge(base, extra map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(extra))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range extra {
		extraMap, extraIsMap := v.(map[string]any)
		baseMap, baseIsMap := out[k].(map[string]any)
		if extraIsMap && baseIsMap {
			out[k] = deepMerge(baseMap, extraMap)
		} else {
			out[k] = v
		}
	}
	return out
}

func embedLocalData(node map[string]any, baseDir string) error {
	for _, key := range []string{"layer", "concat", "hconcat", "vconcat"} {
		arr, ok := node[key].([]any)
		if !ok {
			continue
		}
		for _, item := range arr {
			if sub, ok := item.(map[string]any); ok {
				if err := embedLocalData(sub, baseDir); err != nil {
					return err
				}
			}
		}
	}
	if sub, ok := node["spec"].(map[string]any); ok {
		if err := embedLocalData(sub, baseDir); err != nil {
			return err
		}
	}
	dataMap, ok := node["data"].(map[string]any)
	if !ok {
		return nil
	}
	rawURL, _ := dataMap["url"].(string)
	if rawURL == "" || strings.Contains(rawURL, "://") {
		return nil
	}
	resolved := rawURL
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(baseDir, resolved)
	}
	isCSV := strings.EqualFold(filepath.Ext(resolved), ".csv")
	var values any
	if isCSV {
		raw, err := os.ReadFile(resolved)
		if err != nil {
			return err
		}
		raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
		r := csv.NewReader(bytes.NewReader(raw))
		r.FieldsPerRecord = -1
		headers, err := r.Read()
		if err != nil {
			return err
		}
		rows := make([]any, 0)
		for {
			rec, err := r.Read()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return err
			}
			row := make(map[string]any, len(headers))
			for i, h := range headers {
				if i < len(rec) {
					row[h] = rec[i]
				}
			}
			rows = append(rows, row)
		}
		values = rows
	} else {
		raw, err := os.ReadFile(resolved)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &values); err != nil {
			return err
		}
	}
	newData := map[string]any{"values": values}
	if rawFmt, hasFmt := dataMap["format"]; hasFmt {
		newData["format"] = rawFmt
	}
	node["data"] = newData
	return nil
}
