package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// gib formats bytes as "48.1 GiB".
func gib(b uint64) string { return fmt.Sprintf("%.1f GiB", float64(b)/(1<<30)) }

// gibPair formats two byte counts as a compact "45/122GiB" readout
// (D 2026-12-06 round 6: memory meters are rounded used/total, GiB
// suffixed once, no spaces).
func gibPair(used, total uint64) string {
	return fmt.Sprintf("%.0f/%.0fGiB", float64(used)/(1<<30), float64(total)/(1<<30))
}

// fontSizeScale multiplies every font size by the 字体大小 setting;
// 15 px is the 1:1 design size. applyDerived refreshes it per frame.
var fontSizeScale float32 = 1

// fs scales a design font size by the user's 字体大小 setting.
func fs(v float32) float32 { return v * fontSizeScale }

// showHistoryOn gates the sparklines; applyDerived refreshes it per
// frame from the 显示历史曲线 setting.
var showHistoryOn = true

// mib formats a byte count for the tables: bytes under 1 KiB, whole MiB
// under 1 GiB, and GiB with one decimal above it (D 2026-12-06 round 8
// item 2: a 44.3 GiB process reads 44.3GiB, not 45000+ MiB).
func mib(b uint64) string {
	switch {
	case b < 1024:
		return fmt.Sprintf("%d B", b)
	case b < 1024<<20:
		return fmt.Sprintf("%.0f MiB", float64(b)/(1<<20))
	default:
		return fmt.Sprintf("%.1fGiB", float64(b)/(1<<30))
	}
}

func pct(v int64) string {
	if v < 0 {
		return "--"
	}
	return fmt.Sprintf("%d%%", v)
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// dot is the small status circle.
func dot(c *ui.Context, col ui.Color) ui.Element {
	return ui.Box(c).Width(10).Height(10).Radius(5).Background(col)
}

// The meter row icons are Lucide PNGs embedded with go:embed (icons.go);
// the constants name the embedded files.
const (
	iconGpu    = "circuit-board"
	iconGpuMem = "memory-stick"
	iconCpu    = "cpu"
	iconRam    = "hard-drive"
)

// iconBox is a 14x14 icon element: the named Lucide bitmap, tinted col.
func iconBox(c *ui.Context, name string, col ui.Color) ui.Element {
	return ui.Box(c).Width(14).Height(14).Draw(func(p *ui.Painter, r ui.Rect) {
		drawIconImage(p, r, name, col)
	})
}

// sparkline draws the history graph; it fills all the width left in the
// meter row after the icon, label, readout and bar (D 2026-12-06 round
// 7: the bar is back, and the graph still owns the majority of the row).
func sparkline(c *ui.Context, vals []float64, col ui.Color) ui.Element {
	return ui.Box(c).Grow(1).Height(24).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, colSurface, 4)
		p.Stroke(r, colLine, 4, 1)
		if len(vals) < 2 {
			return
		}
		n := len(vals)
		if n > 60 {
			vals = vals[n-60:]
			n = 60
		}
		pts := make([][2]float32, n)
		for i, v := range vals {
			x := r.X + 3 + (r.W-6)*float32(i)/float32(n-1)
			y := r.Y + r.H - 3 - float32(clamp01(v))*(r.H-6)
			pts[i] = [2]float32{x, y}
		}
		p.Clip(r, 4, func() { p.StrokePolyline(pts, 1.5, col) })
	})
}

// meterRow is one line of a host block: icon, a narrow label, a
// compact grey readout, a fixed ~96 px proportional bar, then the
// history graph filling the rest of the row (D 2026-12-06 round 7: the
// bar is restored; the graph stays the majority of the row). Bar and
// graph carry one semantic color from loadCol (green/orange/red at
// 60/85).
func meterRow(c *ui.Context, name string, label string, frac float64, text string, hist []float64) {
	col := loadCol(frac)
	frac = clamp01(frac)
	ui.Row(c).Gap(8).Children(func() {
		iconBox(c, name, colInk2)
		ui.Text(c, label).FontSize(fs(12)).TextColor(colInk).Width(80)
		// 100 keeps "112/122GiB" on one line at the 15 px design size.
		ui.Text(c, text).FontSize(fs(11)).Font("monospace").TextColor(colMuted).Width(100)
		ui.Box(c).Width(96).Height(10).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, colSurface2, 5) // track
			if w := r.W * float32(frac); w > 2 {
				p.Fill(ui.Rect{X: r.X, Y: r.Y, W: w, H: r.H}, col, 5)
			}
		})
		if showHistoryOn {
			sparkline(c, hist, col)
		}
	})
}

// tableFrame wraps a table's header and rows in a 1 px outline so the
// table's edges read against the backdrop (D 2026-12-06 round 7).
func tableFrame(c *ui.Context, fn func()) {
	ui.Column(c).Border(1, colLine).Radius(4).Children(fn)
}

// headerDraw paints a table header row's furniture: thin, low-contrast
// vertical column separators at the given x offsets (content-box
// coordinates) and the 1 px underline below the header.
func headerDraw(seps ...float32) func(p *ui.Painter, r ui.Rect) {
	return func(p *ui.Painter, r ui.Rect) {
		for _, x := range seps {
			p.Line(r.X+x, r.Y+3, r.X+x, r.Y+r.H-3, 1, colLine)
		}
		p.Line(r.X, r.Y+r.H-0.5, r.X+r.W, r.Y+r.H-0.5, 1, colLine)
	}
}

// rowSepDraw paints the same thin column separators inside a body row.
func rowSepDraw(seps ...float32) func(p *ui.Painter, r ui.Rect) {
	return func(p *ui.Painter, r ui.Rect) {
		for _, x := range seps {
			p.Line(r.X+x, r.Y+2, r.X+x, r.Y+r.H-2, 1, colLine)
		}
	}
}

// sortHeader is a table column header that cycles its sort on click:
// desc, asc, then back to the table's default order (sort.go colSort).
// st must point at the app's own field so the state survives frames.
func sortHeader(c *ui.Context, st *colSort, label string, width float32, col int) {
	text, colr := label, colInk
	if st.is(col) {
		text, colr = label+st.arrow(), colPrimary
	}
	t := ui.Text(c, text).FontSize(fs(11)).TextColor(colr)
	if width > 0 {
		t.Width(width)
	}
	if t.Clicked() {
		st.cycle(col)
	}
}

// chipToggle is a small pill button in the stitch's chip style: a soft
// rounded background that highlights when active. The label must live
// inside the Children callback so it is part of the clickable pill.
func chipToggle(c *ui.Context, label string, active bool, tap func()) {
	bg := colSurface2
	colText := colInk2
	if active {
		bg, colText = colPrimarySoft, colPrimary
	}
	e := ui.Row(c).Height(20).Padding(1, 8).Background(bg).Radius(4).Children(func() {
		t := ui.Text(c, label).FontSize(fs(11)).TextColor(colText)
		if active {
			t.Bold()
		}
	})
	if e.Clicked() {
		tap()
	}
}

// underlineTab is one clickable tab: text with an underline when chosen.
func underlineTab(c *ui.Context, label string, selected bool, tap func()) {
	colText, colLine := colInk, ui.Color{}
	if selected {
		colText, colLine = colPrimary, colPrimary
	}
	col := ui.Column(c).Gap(3).Children(func() {
		t := ui.Text(c, label).FontSize(fs(12)).TextColor(colText)
		if selected {
			t.Bold()
		}
		ui.Box(c).Height(2).Radius(1).Background(colLine)
	})
	if col.Clicked() {
		tap()
	}
}

// iconButton is a small square header button with a drawn glyph.
func iconButton(c *ui.Context, draw func(p *ui.Painter, r ui.Rect), tap func()) {
	b := ui.Box(c).Width(26).Height(26).Radius(5).Background(colSurface).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Stroke(r, colLine, 5, 1)
		draw(p, r)
	})
	if b.Clicked() {
		tap()
	}
}

// iconButtonIcon is iconButton for one embedded Lucide icon: the icon
// is drawn 16 px inside the 26 px button, tinted col.
func iconButtonIcon(c *ui.Context, name string, col ui.Color, tap func()) {
	iconButton(c, func(p *ui.Painter, r ui.Rect) {
		drawIconImage(p, ui.Rect{X: r.X + 5, Y: r.Y + 5, W: r.W - 10, H: r.H - 10}, name, col)
	}, tap)
}

// colHandleW is the flow width a table's boundary drag handles take in
// a header row; body rows carry matching spacers so the columns line up
// (D 2026-12-06 round 8 item 4).
const colHandleW = 6

// tableCol is one column of a resizable table. key names the width
// persisted in the settings ("gpu.pid" & co.); grow marks the column
// that takes all the row's remaining width, so the table always fills
// the window; def and min bound the drag.
type tableCol struct {
	key  string
	def  float32
	min  float32
	grow bool
}

// colWidthsOf resolves a table's column widths: the persisted drag
// width when there is one, the column's default otherwise. The grow
// column resolves to 0 — flex fills it at layout time.
func (a *app) colWidthsOf(cols []tableCol) []float32 {
	out := make([]float32, len(cols))
	for i, col := range cols {
		if col.grow {
			continue
		}
		if w, ok := a.cfg.colWidths[col.key]; ok && w >= float64(col.min) {
			out[i] = float32(w)
		} else {
			out[i] = col.def
		}
	}
	return out
}

// colSepX returns the x offset of every column boundary in the row's
// content-box coordinates: the cumulative column widths plus the drag
// handles' flow width, each boundary at its handle's centre.
func colSepX(widths []float32) []float32 {
	var out []float32
	x := float32(0)
	for i := 0; i < len(widths)-1; i++ {
		x += widths[i] + colHandleW
		out = append(out, x-colHandleW/2)
	}
	return out
}

// dragColCol adjusts one boundary's width after a drag: the fixed
// column left of the boundary, or — when that column grows with the
// table — the first fixed column right of it. The width persists in
// the settings (watchCfg writes config.json).
func (a *app) dragColCol(cols []tableCol, i int, dx float32) {
	target := i
	if cols[i].grow {
		target = i + 1
		dx = -dx
	}
	if cols[target].grow {
		return
	}
	w := a.colWidthsOf(cols)[target] + dx
	w = max(w, cols[target].min)
	w = min(w, 480)
	if a.cfg.colWidths == nil {
		a.cfg.colWidths = map[string]float64{}
	}
	a.cfg.colWidths[cols[target].key] = float64(w)
}

// colHandle draws one boundary's drag handle inside a table header:
// an invisible strip with a resize cursor carrying the boundary line,
// which brightens while hovered or dragged. Pressing it and moving
// resizes the column (dragColCol); frames keep coming while the press
// lasts, so the drag is smooth.
func (a *app) colHandle(c *ui.Context, cols []tableCol, i int) {
	h := ui.Box(c).Width(colHandleW).Height(26).Cursor(ui.CursorResizeEW)
	held := false
	if dx, _, ok := h.Dragged(); ok {
		held = true
		if dx != 0 {
			a.dragColCol(cols, i, dx)
		}
	}
	line := colLine
	if held || h.Hovered() {
		line = colPrimary
	}
	h.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Line(r.X+r.W/2, r.Y+3, r.X+r.W/2, r.Y+r.H-3, 1, line)
	})
}

// colSpacer is the body-row counterpart of a header's drag handle:
// the same flow width, invisible, keeping the columns aligned.
func colSpacer(c *ui.Context) {
	ui.Box(c).Width(colHandleW).Height(24)
}
