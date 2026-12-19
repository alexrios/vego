// Package fonts provides a pure-Go, concurrency-safe font registry, static-over-variable
// weight selection, text width measurement, truncation, and Vega baseline calculations.
package fonts

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/alexrios/vego/assets"
	"github.com/tdewolff/canvas"
	tfont "github.com/tdewolff/font"
)

// MissingOutfitWarning is the exact warning message emitted when the active font
// requests Outfit and no Outfit font file exists in the configured fonts directory.
const MissingOutfitWarning = "aviso: Outfit não encontrada em ~/Library/Fonts; o render cai para Helvetica/Arial"

// FaceMetrics contains scaled vertical font metrics in pixels.
type FaceMetrics struct {
	Ascent    float64
	Descent   float64
	LineGap   float64
	CapHeight float64
	XHeight   float64
}

// Face represents a single immutable decoded SFNT font face.
// Its read-only metric methods are safe for concurrent use across goroutines.
// To rasterize glyphs, each render call must construct its own *canvas.FontFamily
// via NewCanvasFamily and never share it across goroutines.
type Face struct {
	Key       string
	Family    string
	Weight    int
	Italic    bool
	Variable  bool
	Path      string
	SFNTBytes []byte
	SFNT      *tfont.SFNT
}

// HasRune reports whether this face contains a non-missing glyph for r.
func (f *Face) HasRune(r rune) bool {
	if f == nil || f.SFNT == nil {
		return false
	}
	return f.SFNT.GlyphIndex(r) != 0
}

// UnitsPerEm returns the design units-per-em of the font face.
func (f *Face) UnitsPerEm() uint16 {
	if f == nil || f.SFNT == nil {
		return 1000
	}
	if upm := f.SFNT.UnitsPerEm(); upm != 0 {
		return upm
	}
	return 1000
}

// Metrics returns scaled vertical font metrics in pixels at fontSize.
func (f *Face) Metrics(fontSize float64) FaceMetrics {
	if f == nil || f.SFNT == nil {
		return FaceMetrics{
			Ascent:    fontSize * 0.8,
			Descent:   fontSize * 0.2,
			CapHeight: fontSize * 0.7,
			XHeight:   fontSize * 0.5,
		}
	}
	scale := fontSize / float64(f.UnitsPerEm())
	asc, desc, gap := f.SFNT.VerticalMetrics()
	m := FaceMetrics{
		Ascent:  float64(asc) * scale,
		Descent: float64(desc) * scale,
		LineGap: float64(gap) * scale,
	}
	if f.SFNT.OS2 != nil {
		if f.SFNT.OS2.SCapHeight > 0 {
			m.CapHeight = float64(f.SFNT.OS2.SCapHeight) * scale
		} else {
			m.CapHeight = m.Ascent * 0.75
		}
		if f.SFNT.OS2.SxHeight > 0 {
			m.XHeight = float64(f.SFNT.OS2.SxHeight) * scale
		} else {
			m.XHeight = m.Ascent * 0.5
		}
	} else {
		m.CapHeight = m.Ascent * 0.75
		m.XHeight = m.Ascent * 0.5
	}
	return m
}

// Advance returns the horizontal advance width in pixels for rune r at fontSize.
func (f *Face) Advance(r rune, fontSize float64) float64 {
	if f == nil || f.SFNT == nil {
		return fontSize * 0.5
	}
	if r == '\u00a0' && !f.HasRune(r) {
		r = ' '
	}
	gid := f.SFNT.GlyphIndex(r)
	adv := f.SFNT.GlyphAdvance(gid)
	return float64(adv) * fontSize / float64(f.UnitsPerEm())
}

// Kerning returns the horizontal kerning adjustment in pixels between left and right at fontSize.
func (f *Face) Kerning(left, right rune, fontSize float64) float64 {
	if f == nil || f.SFNT == nil {
		return 0
	}
	l := f.SFNT.GlyphIndex(left)
	r := f.SFNT.GlyphIndex(right)
	if l == 0 || r == 0 {
		return 0
	}
	k := f.SFNT.Kerning(l, r)
	return float64(k) * fontSize / float64(f.UnitsPerEm())
}

// MeasureString measures the advance width in pixels of text at fontSize.
func (f *Face) MeasureString(text string, fontSize float64) float64 {
	if text == "" || fontSize <= 0 {
		return 0
	}
	var w float64
	var prev rune
	hasPrev := false
	for _, ch := range text {
		if ch == '\r' || ch == '\n' {
			continue
		}
		if hasPrev {
			w += f.Kerning(prev, ch, fontSize)
		}
		w += f.Advance(ch, fontSize)
		prev = ch
		hasPrev = true
	}
	return w
}

// NewCanvasFamily creates a fresh tdewolff/canvas FontFamily loaded with this face's
// immutable SFNT bytes. Callers must keep the returned family local to a single render
// pass and never share it across goroutines.
func (f *Face) NewCanvasFamily() (*canvas.FontFamily, error) {
	if f == nil || len(f.SFNTBytes) == 0 {
		return nil, errors.New("font face has no SFNT data")
	}
	fam := canvas.NewFontFamily(f.Family)
	if err := fam.LoadFont(f.SFNTBytes, 0, canvas.FontRegular); err != nil {
		return nil, fmt.Errorf("load canvas font %s (%s): %w", f.Family, f.Key, err)
	}
	return fam, nil
}

type fileCacheKey struct {
	path        string
	size        int64
	modTimeNano int64
}

// fileEntry describes a discovered font file on disk before reading its bytes.
type fileEntry struct {
	path     string
	name     string
	normStem string // lowercase alphanumeric-only stem prefix for matching
	family   string // inferred family name
	weight   int
	italic   bool
	variable bool
}

// Registry discovers system/local fonts lazily, ranks static weights strictly above
// variable [wght] fonts, caches immutable raw font bytes behind sync.RWMutex, and
// guarantees embedded fallback fonts are always available.
type Registry struct {
	fontsDir string
	entries  []fileEntry

	mu        sync.RWMutex
	rawBytes  map[fileCacheKey][]byte
	faceCache map[string]*Face // path -> parsed immutable Face

	fallbackSans []*Face
	fallbackMono []*Face
}

// DefaultFontsDir returns the default user fonts directory (~/Library/Fonts on macOS).
func DefaultFontsDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, "Library", "Fonts")
}

// NewRegistry creates a Registry backed by embedded fallback fonts plus lazy discovery
// in fontsDir. If fontsDir is empty, DefaultFontsDir() is used.
func NewRegistry(fontsDir string) (*Registry, error) {
	if fontsDir == "" {
		fontsDir = DefaultFontsDir()
	}
	return newRegistry(fontsDir)
}

// NewEmbeddedRegistry creates a Registry backed strictly by the embedded fallback fonts,
// without scanning any filesystem directory.
func NewEmbeddedRegistry() (*Registry, error) {
	return newRegistry("")
}

func newRegistry(fontsDir string) (*Registry, error) {
	r := &Registry{
		fontsDir:  fontsDir,
		rawBytes:  make(map[fileCacheKey][]byte),
		faceCache: make(map[string]*Face),
	}
	if err := r.loadEmbeddedFallbacks(); err != nil {
		return nil, err
	}
	if fontsDir != "" {
		r.entries = scanFontDir(fontsDir)
	}
	return r, nil
}

func (r *Registry) loadEmbeddedFallbacks() error {
	for _, ef := range assets.FallbackFonts {
		raw, err := assets.ReadFallbackFont(ef.Path)
		if err != nil {
			return fmt.Errorf("read embedded fallback font %s: %w", ef.Path, err)
		}
		face, err := parseFace(raw, ef.Family, ef.Path, ef.Weight, ef.Italic, false)
		if err != nil {
			return fmt.Errorf("parse embedded fallback font %s: %w", ef.Path, err)
		}
		if ef.Mono {
			r.fallbackMono = append(r.fallbackMono, face)
		} else {
			r.fallbackSans = append(r.fallbackSans, face)
		}
	}
	return nil
}

// FontsDir returns the directory configured for external font discovery.
func (r *Registry) FontsDir() string {
	return r.fontsDir
}

// HasFamily reports whether at least one font file matching family was discovered in fontsDir.
func (r *Registry) HasFamily(family string) bool {
	target := normalizeFamilyToken(family)
	if target == "" {
		return false
	}
	for _, e := range r.entries {
		if matchesFamily(e, target) {
			return true
		}
	}
	return false
}

// CheckFontWarning returns MissingOutfitWarning if activeFont requests Outfit and no Outfit
// font file was found in the registry's fonts directory. Otherwise it returns "".
func (r *Registry) CheckFontWarning(activeFont string) string {
	if !strings.Contains(strings.ToLower(activeFont), "outfit") {
		return ""
	}
	if r.HasFamily("outfit") {
		return ""
	}
	return MissingOutfitWarning
}

// Resolve selects the best matching *Face for a CSS font-family stack, weight (100..900),
// and italic style. Static weight files are strictly ranked above variable [wght] files.
// Always returns a non-nil Face (falling back to embedded Go Sans or Go Mono).
func (r *Registry) Resolve(fontFamily string, weight int, italic bool) *Face {
	weight = normalizeWeight(weight)
	families := parseFontFamilyStack(fontFamily)

	wantsMono := false
	for _, fam := range families {
		norm := normalizeFamilyToken(fam)
		if norm == "" {
			continue
		}
		if isMonospaceName(norm) {
			wantsMono = true
		}
		if isGenericFamily(norm) {
			continue
		}
		if face := r.resolveDiscovered(norm, weight, italic); face != nil {
			return face
		}
	}

	if wantsMono && len(r.fallbackMono) > 0 {
		return selectBestFace(r.fallbackMono, weight, italic)
	}
	return selectBestFace(r.fallbackSans, weight, italic)
}

// MeasureWidth returns the exact horizontal advance width in pixels of text rendered in
// the resolved face for (fontFamily, weight, italic, size).
func (r *Registry) MeasureWidth(fontFamily string, weight int, italic bool, size float64, text string) float64 {
	if text == "" || size <= 0 {
		return 0
	}
	face := r.Resolve(fontFamily, weight, italic)
	return face.MeasureString(text, size)
}

// MeasureMetrics returns scaled vertical font metrics in pixels for the resolved face.
func (r *Registry) MeasureMetrics(fontFamily string, weight int, italic bool, size float64) FaceMetrics {
	face := r.Resolve(fontFamily, weight, italic)
	return face.Metrics(size)
}

// Truncate truncates text with ellipsis (default "…") so its measured width does not
// exceed limit pixels. If limit <= 0 or text already fits, text is returned unchanged.
func (r *Registry) Truncate(fontFamily string, weight int, italic bool, size float64, text string, limit float64, ellipsis string) string {
	if limit <= 0 || text == "" || size <= 0 {
		return text
	}
	face := r.Resolve(fontFamily, weight, italic)
	if face.MeasureString(text, size) <= limit {
		return text
	}
	if ellipsis == "" {
		ellipsis = "\u2026"
	}
	ellW := face.MeasureString(ellipsis, size)
	budget := limit - ellW
	if budget <= 0 {
		return ellipsis
	}

	runes := []rune(text)
	lo, hi := 0, len(runes)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if face.MeasureString(string(runes[:mid]), size) <= budget {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return strings.TrimRight(string(runes[:lo]), " ") + ellipsis
}

// BaselineOffset returns the Vega-compatible vertical baseline offset in pixels from
// the anchor Y coordinate to the alphabetic baseline.
// Matches vega-scenegraph/src/util/text.js:
//   - "top":         round(0.79 * h)
//   - "middle":      round(0.30 * h)
//   - "bottom":      round(-0.21 * h)
//   - "line-top":    round(0.29 * h + 0.5 * lineHeight)
//   - "line-bottom": round(0.29 * h - 0.5 * lineHeight)
//   - "alphabetic" / "": 0
func BaselineOffset(baseline string, fontSize, lineHeight float64) float64 {
	if lineHeight <= 0 {
		lineHeight = fontSize + 2
	}
	switch strings.ToLower(strings.TrimSpace(baseline)) {
	case "top":
		return math.Round(0.79 * fontSize)
	case "middle":
		return math.Round(0.30 * fontSize)
	case "bottom":
		return math.Round(-0.21 * fontSize)
	case "line-top":
		return math.Round(0.29*fontSize + 0.5*lineHeight)
	case "line-bottom":
		return math.Round(0.29*fontSize - 0.5*lineHeight)
	default:
		return 0
	}
}

// ParseFontWeight converts Vega-Lite fontWeight values (int, float64, "normal", "bold",
// "lighter", "bolder", or numeric string like "600") to a CSS numeric weight (100..900).
func ParseFontWeight(v any) int {
	switch w := v.(type) {
	case int:
		return normalizeWeight(w)
	case int64:
		return normalizeWeight(int(w))
	case float64:
		return normalizeWeight(int(math.Round(w)))
	case string:
		s := strings.ToLower(strings.TrimSpace(w))
		switch s {
		case "", "normal", "regular":
			return 400
		case "bold", "bolder":
			return 700
		case "lighter", "light":
			return 300
		case "medium":
			return 500
		case "semibold", "semi-bold", "demibold":
			return 600
		case "extrabold", "extra-bold", "ultrabold":
			return 800
		case "black", "heavy":
			return 900
		case "thin":
			return 100
		case "extralight", "extra-light", "ultralight":
			return 200
		default:
			if n, err := strconv.Atoi(s); err == nil {
				return normalizeWeight(n)
			}
			return 400
		}
	default:
		return 400
	}
}

func (r *Registry) resolveDiscovered(normFamily string, weight int, italic bool) *Face {
	var staticCandidates, varCandidates []fileEntry
	for _, e := range r.entries {
		if !matchesFamily(e, normFamily) {
			continue
		}
		if e.variable {
			varCandidates = append(varCandidates, e)
		} else {
			staticCandidates = append(staticCandidates, e)
		}
	}

	// Strictly rank static weight files above variable [wght] files because
	// tdewolff/font does not instantiate variable font axes.
	if len(staticCandidates) > 0 {
		sortFileCandidates(staticCandidates, weight, italic)
		// Try loading candidates in ranked order; verify SFNT is not actually variable.
		var deferredVar []*Face
		for _, cand := range staticCandidates {
			face, err := r.loadFileFace(cand)
			if err != nil {
				continue
			}
			if face.Variable {
				deferredVar = append(deferredVar, face)
				continue
			}
			return face
		}
		if len(deferredVar) > 0 {
			return selectBestFace(deferredVar, weight, italic)
		}
	}

	if len(varCandidates) > 0 {
		sortFileCandidates(varCandidates, weight, italic)
		for _, cand := range varCandidates {
			face, err := r.loadFileFace(cand)
			if err == nil {
				return face
			}
		}
	}
	return nil
}

func (r *Registry) loadFileFace(e fileEntry) (*Face, error) {
	r.mu.RLock()
	if face, ok := r.faceCache[e.path]; ok {
		r.mu.RUnlock()
		return face, nil
	}
	r.mu.RUnlock()

	raw, err := r.readFileCached(e.path)
	if err != nil {
		return nil, err
	}
	face, err := parseFace(raw, e.family, e.path, e.weight, e.italic, e.variable)
	if err != nil {
		return nil, err
	}

	r.mu.Lock()
	if existing, ok := r.faceCache[e.path]; ok {
		r.mu.Unlock()
		return existing, nil
	}
	r.faceCache[e.path] = face
	r.mu.Unlock()
	return face, nil
}

func (r *Registry) readFileCached(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	key := fileCacheKey{
		path:        path,
		size:        info.Size(),
		modTimeNano: info.ModTime().UnixNano(),
	}

	r.mu.RLock()
	if b, ok := r.rawBytes[key]; ok {
		r.mu.RUnlock()
		return b, nil
	}
	r.mu.RUnlock()

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	r.mu.Lock()
	r.rawBytes[key] = data
	r.mu.Unlock()
	return data, nil
}

func parseFace(raw []byte, family, path string, weight int, italic, variable bool) (*Face, error) {
	sfntBytes, err := tfont.ToSFNT(raw)
	if err != nil {
		return nil, fmt.Errorf("convert font %s to SFNT: %w", path, err)
	}
	sfnt, err := tfont.ParseSFNT(sfntBytes, 0)
	if err != nil {
		return nil, fmt.Errorf("parse SFNT %s: %w", path, err)
	}

	// Detect OpenType variable fonts via presence of the fvar table.
	if _, hasFvar := sfnt.Tables["fvar"]; hasFvar {
		variable = true
	}

	// Refine weight/italic from OS/2 table if filename didn't give an explicit non-default signal.
	if sfnt.OS2 != nil {
		if weight == 400 && !variable && sfnt.OS2.UsWeightClass >= 100 && sfnt.OS2.UsWeightClass <= 900 {
			weight = int(sfnt.OS2.UsWeightClass)
		}
		if !italic && (sfnt.OS2.FsSelection&0x0201) != 0 {
			italic = true
		}
	}

	sum := sha256.Sum256(sfntBytes)
	key := hex.EncodeToString(sum[:8])
	return &Face{
		Key:       key,
		Family:    family,
		Weight:    normalizeWeight(weight),
		Italic:    italic,
		Variable:  variable,
		Path:      path,
		SFNTBytes: sfntBytes,
		SFNT:      sfnt,
	}, nil
}

func scanFontDir(dir string) []fileEntry {
	dirEntries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []fileEntry
	for _, de := range dirEntries {
		if de.IsDir() {
			continue
		}
		name := de.Name()
		lower := strings.ToLower(name)
		if !isSupportedFontExt(filepath.Ext(lower)) {
			continue
		}
		stem := strings.TrimSuffix(name, filepath.Ext(name))
		family, weight, italic, variable := parseFilenameMeta(stem)
		out = append(out, fileEntry{
			path:     filepath.Join(dir, name),
			name:     name,
			normStem: normalizeFamilyToken(family),
			family:   family,
			weight:   weight,
			italic:   italic,
			variable: variable,
		})
	}
	slices.SortFunc(out, func(a, b fileEntry) int {
		return cmp.Compare(a.name, b.name)
	})
	return out
}

func isSupportedFontExt(ext string) bool {
	switch ext {
	case ".ttf", ".otf", ".woff2", ".woff":
		return true
	default:
		return false
	}
}

func parseFilenameMeta(stem string) (family string, weight int, italic, variable bool) {
	lower := strings.ToLower(stem)
	variable = strings.Contains(lower, "[wght]") ||
		strings.Contains(lower, "[") ||
		strings.Contains(lower, "variable")
	italic = strings.Contains(lower, "italic") || strings.Contains(lower, "oblique")

	switch {
	case strings.Contains(lower, "extralight") || strings.Contains(lower, "extra-light") || strings.Contains(lower, "ultralight"):
		weight = 200
	case strings.Contains(lower, "extrabold") || strings.Contains(lower, "extra-bold") || strings.Contains(lower, "ultrabold"):
		weight = 800
	case strings.Contains(lower, "semibold") || strings.Contains(lower, "semi-bold") || strings.Contains(lower, "demibold"):
		weight = 600
	case strings.Contains(lower, "thin"):
		weight = 100
	case strings.Contains(lower, "light"):
		weight = 300
	case strings.Contains(lower, "medium"):
		weight = 500
	case strings.Contains(lower, "black") || strings.Contains(lower, "heavy"):
		weight = 900
	case strings.Contains(lower, "bold"):
		weight = 700
	default:
		weight = 400
	}

	// Extract family portion before '-', '_', or '['.
	fam := stem
	if idx := strings.IndexAny(fam, "-_["); idx > 0 {
		fam = fam[:idx]
	}
	fam = strings.TrimSpace(fam)
	if fam == "" {
		fam = stem
	}
	return fam, weight, italic, variable
}

func matchesFamily(e fileEntry, normTarget string) bool {
	if e.normStem == normTarget {
		return true
	}
	// Also match prefix for multi-word filenames like "OutfitRegular" or "Outfit[wght]".
	normFile := normalizeFamilyToken(strings.TrimSuffix(e.name, filepath.Ext(e.name)))
	return strings.HasPrefix(normFile, normTarget) &&
		(len(normFile) == len(normTarget) || !isWordContinuation(normFile, normTarget))
}

func isWordContinuation(normFile, normTarget string) bool {
	// Allow suffix tokens like regular, bold, semibold, medium, light, thin, black, italic, wght, variable.
	rest := normFile[len(normTarget):]
	for _, tok := range []string{
		"regular", "normal", "bold", "semibold", "medium", "light",
		"extralight", "extrabold", "thin", "black", "heavy",
		"italic", "oblique", "wght", "variable", "vf", "static",
	} {
		if strings.HasPrefix(rest, tok) {
			return false
		}
	}
	return true
}

func sortFileCandidates(cands []fileEntry, reqWeight int, reqItalic bool) {
	slices.SortFunc(cands, func(a, b fileEntry) int {
		return cmpWeightMatch(
			a.variable, a.italic, a.weight, a.name,
			b.variable, b.italic, b.weight, b.name,
			reqWeight, reqItalic,
		)
	})
}

func selectBestFace(faces []*Face, reqWeight int, reqItalic bool) *Face {
	if len(faces) == 0 {
		return nil
	}
	best := faces[0]
	for _, f := range faces[1:] {
		if cmpWeightMatch(
			f.Variable, f.Italic, f.Weight, f.Key,
			best.Variable, best.Italic, best.Weight, best.Key,
			reqWeight, reqItalic,
		) < 0 {
			best = f
		}
	}
	return best
}

// cmpWeightMatch orders candidate A before B (returns <0) based on:
//  1. Static strictly before variable.
//  2. Matching italic style.
//  3. Nearest weight distance |w - reqWeight|.
//  4. Deterministic tie-breaker when equidistant (e.g., req=500 with 400 and 600):
//     prefer heavier weight when reqWeight >= 500, lighter when reqWeight < 500.
//  5. Lexical name/key tie-breaker for full determinism.
func cmpWeightMatch(
	aVar, aItalic bool, aWeight int, aID string,
	bVar, bItalic bool, bWeight int, bID string,
	reqWeight int, reqItalic bool,
) int {
	if aVar != bVar {
		if !aVar {
			return -1
		}
		return 1
	}
	aItalicMatch := aItalic == reqItalic
	bItalicMatch := bItalic == reqItalic
	if aItalicMatch != bItalicMatch {
		if aItalicMatch {
			return -1
		}
		return 1
	}
	aDist := absInt(aWeight - reqWeight)
	bDist := absInt(bWeight - reqWeight)
	if aDist != bDist {
		return cmp.Compare(aDist, bDist)
	}
	if aWeight != bWeight {
		if reqWeight >= 500 {
			return cmp.Compare(bWeight, aWeight) // prefer heavier (e.g. 500 -> 600)
		}
		return cmp.Compare(aWeight, bWeight) // prefer lighter
	}
	return cmp.Compare(aID, bID)
}

func parseFontFamilyStack(stack string) []string {
	if strings.TrimSpace(stack) == "" {
		return nil
	}
	parts := strings.Split(stack, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		p = strings.Trim(p, `"'`)
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func normalizeFamilyToken(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func isGenericFamily(norm string) bool {
	switch norm {
	case "sansserif", "serif", "monospace", "cursive", "fantasy", "systemui", "uisansserif", "uimonospace":
		return true
	default:
		return false
	}
}

func isMonospaceName(norm string) bool {
	return strings.Contains(norm, "mono") ||
		strings.Contains(norm, "courier") ||
		strings.Contains(norm, "consolas") ||
		strings.Contains(norm, "menlo") ||
		strings.Contains(norm, "code")
}

func normalizeWeight(w int) int {
	if w <= 0 {
		return 400
	}
	if w < 100 {
		return 100
	}
	if w > 900 {
		return 900
	}
	return w
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
