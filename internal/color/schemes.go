package color

import "strings"

// SchemeHex returns the hex palette for a standard Vega color scheme name (case-insensitive).
// Returns a fresh slice copy to avoid shared mutable state.
func SchemeHex(name string) ([]string, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "tableau10", "category":
		return []string{"#4c78a8", "#f58518", "#e45756", "#72b7b2", "#54a24b", "#eeca3b", "#b279a2", "#ff9da6", "#9d755d", "#bab0ac"}, true
	case "category10":
		return []string{"#1f77b4", "#ff7f0e", "#2ca02c", "#d62728", "#9467bd", "#8c564b", "#e377c2", "#7f7f7f", "#bcbd22", "#17becf"}, true
	case "set1":
		return []string{"#e41a1c", "#377eb8", "#4daf4a", "#984ea3", "#ff7f00", "#ffff33", "#a65628", "#f781bf", "#999999"}, true
	case "set2":
		return []string{"#66c2a5", "#fc8d62", "#8da0cb", "#e78ac3", "#a6d854", "#ffd92f", "#e5c494", "#b3b3b3"}, true
	case "dark2":
		return []string{"#1b9e77", "#d95f02", "#7570b3", "#e7298a", "#66a61e", "#e6ab02", "#a6761d", "#666666"}, true
	case "paired":
		return []string{"#a6cee3", "#1f78b4", "#b2df8a", "#33a02c", "#fb9a99", "#e31a1c", "#fdbf6f", "#ff7f00", "#cab2d6", "#6a3d9a", "#ffff99", "#b15928"}, true
	case "viridis":
		return []string{"#440154", "#482878", "#3e4989", "#31688e", "#26828e", "#1f9e89", "#35b779", "#6ece58", "#b5de2b", "#fde725"}, true
	case "magma":
		return []string{"#000004", "#180f3d", "#440f76", "#721f81", "#9e2f7f", "#cd4071", "#f1605d", "#fd9668", "#feca8d", "#fcfdbf"}, true
	case "inferno":
		return []string{"#000004", "#1b0c41", "#4a0c6b", "#781c6d", "#a52c60", "#cf4446", "#ed6925", "#fb9b06", "#f7d13d", "#fcffa4"}, true
	case "plasma":
		return []string{"#0d0887", "#46039f", "#7201a8", "#9c179e", "#bd3786", "#d8576b", "#ed7953", "#fb9f3a", "#fdca26", "#f0f921"}, true
	case "cividis":
		return []string{"#002051", "#0a326a", "#2b446e", "#4d566d", "#696970", "#827c75", "#9c9276", "#b8aa70", "#d8c463", "#fdea45"}, true
	case "blues":
		return []string{"#f7fbff", "#deebf7", "#c6dbef", "#9ecae1", "#6baed6", "#4292c6", "#2171b5", "#08519c", "#08306b"}, true
	case "greens":
		return []string{"#f7fcf5", "#e5f5e0", "#c7e9c0", "#a1d99b", "#74c476", "#41ab5d", "#238b45", "#006d2c", "#00441b"}, true
	case "greys":
		return []string{"#ffffff", "#f0f0f0", "#d9d9d9", "#bdbdbd", "#969696", "#737373", "#525252", "#252525", "#000000"}, true
	case "oranges":
		return []string{"#fff5eb", "#fee6ce", "#fdd0a2", "#fdae6b", "#fd8d3c", "#f16913", "#d94801", "#a63603", "#7f2704"}, true
	case "purples":
		return []string{"#fcfbfd", "#efedf5", "#dadaeb", "#bcbddc", "#9e9ac8", "#807dba", "#6a51a3", "#54278f", "#3f007d"}, true
	case "reds":
		return []string{"#fff5f0", "#fee0d2", "#fcbba1", "#fc9272", "#fb6a4a", "#ef3b2c", "#cb181d", "#a50f15", "#67000d"}, true
	case "tealblues":
		return []string{"#bce4d8", "#94d4d2", "#72c2cd", "#57aec8", "#4298c1", "#3481b7", "#2e6aa7", "#2d5394", "#2c3d7f"}, true
	case "yellowgreenblue":
		return []string{"#ffffd9", "#edf8b1", "#c7e9b4", "#7fcdbb", "#41b6c4", "#1d91c0", "#225ea8", "#253494", "#081d58"}, true
	case "redblue":
		return []string{"#67001f", "#b2182b", "#d6604d", "#f4a582", "#fddbc7", "#f7f7f7", "#d1e5f0", "#92c5de", "#4393c3", "#2166ac", "#053061"}, true
	case "redyellowblue":
		return []string{"#a50026", "#d73027", "#f46d43", "#fdae61", "#fee090", "#ffffbf", "#e0f3f8", "#abd9e9", "#74add1", "#4575b4", "#313695"}, true
	case "redyellowgreen":
		return []string{"#a50026", "#d73027", "#f46d43", "#fdae61", "#fee08b", "#ffffbf", "#d9ef8b", "#a6d96a", "#66bd63", "#1a9850", "#006837"}, true
	case "blueorange":
		return []string{"#123f5a", "#23648a", "#438bb8", "#7db4d7", "#bdd8e9", "#f7f7f7", "#fad4b2", "#f2a467", "#de742c", "#b54c13", "#7f2c06"}, true
	case "purpleorange":
		return []string{"#2d004b", "#542788", "#8073ac", "#b2abd2", "#d8daeb", "#f7f7f7", "#fee0b6", "#fdb863", "#e08214", "#b35806", "#7f3b08"}, true
	default:
		return nil, false
	}
}

// Scheme returns parsed RGBA colors for a named Vega color scheme.
func Scheme(name string) ([]RGBA, bool) {
	hexes, ok := SchemeHex(name)
	if !ok {
		return nil, false
	}
	out := make([]RGBA, len(hexes))
	for i, h := range hexes {
		out[i] = MustParse(h)
	}
	return out, true
}
