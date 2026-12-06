package main

import (
	"bytes"
	"embed"
	"image/png"
	"sync"

	"github.com/egoist/mygo/ui"
)

// The Lucide icon set (ISC license) ships with the binary: icons/*.png
// are 48×48 (2× of the 24 px grid) single-colour white line renderings,
// embedded with go:embed and tinted at draw time through
// ImageOptions.Tint so they follow the semantic and grey text colours
// of the stitch palette (D 2026-12-06 round 7). The old hand-drawn
// glyphs are gone; the sort arrows stay text.

//go:embed icons/*.png
var iconFS embed.FS

var (
	iconOnce  sync.Once
	iconCache = map[string]*ui.Bitmap{}
)

// icon returns the decoded bitmap of icons/<name>.png, decoding the
// whole set once on first use. Unknown names return nil, and callers
// simply draw nothing.
func icon(name string) *ui.Bitmap {
	iconOnce.Do(func() {
		ents, err := iconFS.ReadDir("icons")
		if err != nil {
			return
		}
		for _, e := range ents {
			b, err := iconFS.ReadFile("icons/" + e.Name())
			if err != nil {
				continue
			}
			img, err := png.Decode(bytes.NewReader(b))
			if err != nil {
				continue
			}
			iconCache[e.Name()[:len(e.Name())-len(".png")]] = ui.NewBitmap(img)
		}
	})
	return iconCache[name]
}

// drawIconImage paints the named icon centred inside r, scaled to fit
// and tinted col — white pixels multiplied by col, so any colour works.
func drawIconImage(p *ui.Painter, r ui.Rect, name string, col ui.Color) {
	b := icon(name)
	if b == nil {
		return
	}
	nw, nh := ui.ImageSize(b)
	if nw <= 0 || nh <= 0 {
		return
	}
	k := min(r.W/float32(nw), r.H/float32(nh))
	w, h := float32(nw)*k, float32(nh)*k
	p.ImageRegion(b, ui.Rect{}, ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + (r.H-h)/2, W: w, H: h},
		ui.ImageOptions{Tint: col})
}

// iconDraw is the draw callback iconButton takes for a named Lucide
// icon in a colour chosen per frame.
func iconDraw(name string, col ui.Color) func(p *ui.Painter, r ui.Rect) {
	return func(p *ui.Painter, r ui.Rect) { drawIconImage(p, r, name, col) }
}
