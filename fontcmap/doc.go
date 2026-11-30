// Package fontcmap reads which Unicode characters a WOFF2 font can draw, from
// the font's own cmap table. It decodes the WOFF2 table directory and Brotli
// stream within fixed bounds and reads one Unicode subtable: format 12 for the
// full Unicode range, otherwise format 4 for the Basic Multilingual Plane.
// It does not rasterize, shape text or rebuild transformed glyph tables.
package fontcmap
