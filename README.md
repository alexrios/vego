# vego

[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Pure Go offline [Vega-Lite v5](https://vega.github.io/vega-lite/) renderer — single static binary (`CGO_ENABLED=0`) and Go library.

Rendering charts shouldn't require shipping headless Chrome, Node.js, or bundled `vega.min.js` / `vega-lite.min.js` scripts just to turn a declarative JSON spec into an SVG or PNG. **vego** parses, transforms, lays out, and renders Vega-Lite v5 specs natively in Go with zero browser, zero JavaScript, zero CGO, and zero network calls.

## Why vego

| | **vego** (Pure Go) | Headless Chrome + `vega-lite.min.js` / `vega.min.js` |
| :--- | :--- | :--- |
| **Runtime** | Single static binary (`CGO_ENABLED=0`) | Chromium / Chrome + JS runtime + ~1.5 MB JS bundles |
| **Network** | **0 sockets** (100% offline, rejects remote `data.url`) | Browser sandbox + optional external font/data fetches |
| **SVG + 2× PNG render** | **~50–65 ms** (single pass) | ~1,500 ms+ (browser cold start + DOM/canvas export) |
| **SVG text** | Real `<text>` elements (searchable, leak-checkable) | Depends on renderer config |
| **Embeddable** | `import "github.com/alexrios/vego"` | Subprocess / CDP only |

## Install

```sh
go install github.com/alexrios/vego/cmd/vego@latest # CLI binary via the Go toolchain
go get github.com/alexrios/vego                     # or use as a Go library
```

Prebuilt static binaries (`darwin`/`linux`, `amd64`/`arm64`) are attached to each [GitHub Release](https://github.com/alexrios/vego/releases). Homebrew tap support is coming soon.

## CLI

```sh
vego render chart.vl.json -o chart.svg
vego render chart.vl.json -o chart.svg -o chart.png --scale 2
vego render chart.vl.json -o chart.png --theme theme.json --locale pt-BR
cat chart.vl.json | vego render - -o - --format svg > chart.svg
vego version
```

**Flags (`vego render <spec.vl.json|->`)**:
Flags and positional arguments accept any order.
`-o, --out <file|->` (repeatable; infers `.svg` or `.png` from extension, or `-` for stdout; single-pass dual render when both `.svg` and `.png` are given), `--format <svg|png>` (required when `-o -` or ambiguous extension), `--scale <float>` (PNG scale factor, default `2`), `--config <file.json>` / `--theme <file.json>` (repeatable config layers merged beneath `spec.config`), `--locale <en-US|pt-BR>` (default `en-US`), `--fonts-dir <dir>`, `--max-pixels <int>`, `--timeout <duration>` (default `30s`).

File writes are atomic (errors never clobber existing files). Local relative `.csv` / `.json` `data.url` references are resolved offline relative to the spec file; remote `http://` and `https://` URLs are rejected.

**Exit codes:** `0` success · `1` spec, render, or I/O error · `2` CLI usage error.

## Go Library

```go
res, err := vego.RenderVegaLite(
	ctx,
	specJSON,
	vego.WithFormat(vego.FormatBoth),
	vego.WithScale(2),
	vego.WithConfigJSON(themeJSON),
	vego.WithFormatLocale(vego.PtBRFormat()),
	vego.WithTimeFormatLocale(vego.PtBRTimeFormat()),
)
// res.SVG, res.PNG, res.Width, res.Height, res.Warnings
```

Available options: `WithFormat` (`FormatSVG`, `FormatPNG`, `FormatBoth`), `WithScale`, `WithConfig`, `WithConfigJSON`, `WithFormatLocale`, `WithTimeFormatLocale`, `WithFontsDir`, `WithMaxPixels`. Built-in locales: `EnUS()`, `PtBR()` (plus separate `Format` / `TimeFormat` helpers).

## Supported Vega-Lite v5 Features

- **Marks**: `bar`, `line`, `area`, `point`, `circle`, `square`, `rect`, `rule`, `tick`, `text`, `trail`, `arc` (pie/donut), `geoshape`, plus composite `boxplot`, `errorbar`, and `errorband`.
- **Transforms**: `filter`, `calculate` (Vega expression engine), `timeUnit`, `bin`, `aggregate`, `joinaggregate`, `window`, `stack`, `fold`, `flatten`, `pivot`, `impute`, `lookup`, `density` (KDE), `regression`, `loess`, `quantile`, and `sample`.
- **Scales & Colors**: `linear`, `log`, `pow`, `sqrt`, `symlog`, `time`, `utc`, `band`, `point`, `ordinal`, `sequential`, `quantile`, `quantize`, `threshold`, `bin-ordinal`, `identity`, `xOffset`/`yOffset` grouped bars, and built-in Vega color schemes.
- **Composition & Guides**: `layer`, `hconcat`, `vconcat`, `concat`, `facet` (`row`/`column`/wrapped small multiples), `repeat`, `resolve`, axes, legends (symbol, gradient, discrete), headers, titles, and subtitles.
- **Geo**: GeoJSON and TopoJSON decoding with 17 Vega map projections (`mercator`, `naturalEarth1`, `equalEarth`, `albers`, `albersUsa`, `equirectangular`, `orthographic`, `conicEqualArea`, `conicConformal`, `conicEquidistant`, `azimuthalEqualArea`, `azimuthalEquidistant`, `stereographic`, `gnomonic`, `mollweide`, `transverseMercator`, `identity`) and `fit` sizing.
- **Formatting & Fonts**: `d3-format` and `d3-time-format` with `en-US` and `pt-BR` locales, local font discovery (preferring static weights over variable fonts), and 6 embedded Go Fonts (`BSD-3-Clause`) for zero-dependency headless rendering.

## Non-Goals

- **Interactive features**: `params`, `selection`, `bind`, tooltips, hover states, and dynamic signals (static export only).
- **Raw Vega v5 specs**: `vego` compiles Vega-Lite v5 directly without an intermediate Vega v5 runtime.
- **Network I/O**: remote `data.url` fetches (`http://`, `https://`) are intentionally unsupported.

## Dev & Releases

```sh
mise run check                     # gofmt + go vet + race tests + build
mise run test:parity               # 22-spec Vega-Lite v5 parity corpus
mise run release:check             # validate .goreleaser.yaml
mise run release:snapshot          # build darwin/linux amd64/arm64 snapshots
```

## License

[MIT](LICENSE). Embedded Go Fonts (`BSD-3-Clause`) and pure-Go dependency notices live in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
