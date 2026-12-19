# Third-party notices

`vego` is a pure-Go (`CGO_ENABLED=0`) offline Vega-Lite v5 renderer. It embeds
permissively licensed fallback TrueType fonts and builds on pure-Go rendering
and font-parsing packages.

## Embedded Fonts

### Go Font Family (`golang.org/x/image/font/gofont`)

`assets/fonts/` embeds six static TrueType faces (`Go-Regular.ttf`,
`Go-Medium.ttf`, `Go-Bold.ttf`, `Go-Italic.ttf`, `Go-Bold-Italic.ttf`, and
`Go-Mono.ttf`) so headless and CI environments render deterministic typography
without external system fonts.

- Upstream project: https://pkg.go.dev/golang.org/x/image/font/gofont
- Copyright: Copyright (c) 2016 Bigelow & Holmes Inc. All rights reserved.
- SPDX license identifier: `BSD-3-Clause`
- Full license text: [assets/fonts/LICENSE.gofont](assets/fonts/LICENSE.gofont)

## Pure-Go Dependencies

### `github.com/tdewolff/canvas`

Vector path construction, affine transformations, and pure-Go 2D PNG
rasterization.

- Upstream project: https://github.com/tdewolff/canvas
- Version: `v0.0.0-20261118111642-891200a8cf2b`
- SPDX license identifier: `MIT`

### `github.com/tdewolff/font`

Pure-Go SFNT/TrueType/OpenType/WOFF/WOFF2 decoding, glyph metrics, and kerning.

- Upstream project: https://github.com/tdewolff/font
- Version: `v0.0.0-20260822205238-d0d2f004b117`
- SPDX license identifier: `MIT`

### `golang.org/x/image`

Supplementary Go image, vector rasterizer, and font packages (transitive via
`tdewolff/canvas`).

- Upstream project: https://pkg.go.dev/golang.org/x/image
- Version: `v0.48.0`
- SPDX license identifier: `BSD-3-Clause`

### `golang.org/x/text`

Supplementary Go Unicode and text-processing packages (transitive via
`tdewolff/canvas`).

- Upstream project: https://pkg.go.dev/golang.org/x/text
- Version: `v0.44.0`
- SPDX license identifier: `BSD-3-Clause`
