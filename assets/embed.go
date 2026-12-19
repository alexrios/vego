// Package assets embeds compact, permissively licensed fallback TrueType fonts
// so headless Linux/CI environments never fail or render missing-glyph boxes when
// system fonts (such as Outfit) are unavailable.
//
// Embedded fonts:
//   - Go Regular (400), Go Medium (500), Go Bold (700), Go Italic (400 italic),
//     Go Bold Italic (700 italic), and Go Mono (400 monospace).
//   - Origin: golang.org/x/image/font/gofont/ttfs (created by Bigelow & Holmes Inc.
//     for the Go project).
//   - License: BSD-3-Clause (see fonts/LICENSE.gofont).
package assets

import "embed"

// FontsFS embeds the fallback TrueType fonts and their license notice.
//
//go:embed fonts/*.ttf fonts/LICENSE.gofont
var FontsFS embed.FS

// FallbackFont describes a single embedded fallback font face.
type FallbackFont struct {
	Name   string
	Family string
	Weight int
	Italic bool
	Mono   bool
	Path   string
}

// FallbackFonts lists all embedded fallback font faces in deterministic order.
var FallbackFonts = []FallbackFont{
	{Name: "Go-Regular", Family: "Go", Weight: 400, Italic: false, Mono: false, Path: "fonts/Go-Regular.ttf"},
	{Name: "Go-Medium", Family: "Go", Weight: 500, Italic: false, Mono: false, Path: "fonts/Go-Medium.ttf"},
	{Name: "Go-Bold", Family: "Go", Weight: 700, Italic: false, Mono: false, Path: "fonts/Go-Bold.ttf"},
	{Name: "Go-Italic", Family: "Go", Weight: 400, Italic: true, Mono: false, Path: "fonts/Go-Italic.ttf"},
	{Name: "Go-Bold-Italic", Family: "Go", Weight: 700, Italic: true, Mono: false, Path: "fonts/Go-Bold-Italic.ttf"},
	{Name: "Go-Mono", Family: "Go Mono", Weight: 400, Italic: false, Mono: true, Path: "fonts/Go-Mono.ttf"},
}

// ReadFallbackFont returns the raw TTF bytes of an embedded fallback font.
func ReadFallbackFont(path string) ([]byte, error) {
	return FontsFS.ReadFile(path)
}
