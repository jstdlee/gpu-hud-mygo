package main

import "github.com/egoist/mygo/ui"

// The stitch palette (work/stitch/*.html colors), the visual truth.
var (
	colBg          = ui.Hex("#131517")
	colSurface     = ui.Hex("#1A1C1F")
	colSurface2    = ui.Hex("#222428")
	colLine        = ui.Hex("#32353A")
	colInk         = ui.Hex("#EFF1F4")
	colInk2        = ui.Hex("#A8ABB0")
	colMuted       = ui.Hex("#7E8288") // grey, subdued: meter readouts
	colPrimary     = ui.Hex("#24C568")
	colOnPrimary   = ui.Hex("#06220F")
	colPrimarySoft = ui.Hex("#203C28")
	colTertiary    = ui.Hex("#AC9EEB")
	colSuccess     = ui.Hex("#77CC90")
	colWarning     = ui.Hex("#F5BB5C")
	colDanger      = ui.Hex("#FC827A")
	colSecondary   = ui.Hex("#E0E3E8")
)

// paletteSet pairs the themed colour vars with one dark/light value
// each, so 深色模式 can swap the whole stitch palette (D 2026-12-06
// round 5: the switch must really recolour the app). The user's
// 背景颜色/强调色 still override on top.
type paletteSet struct {
	bg, surface, surface2, line        ui.Color
	ink, ink2, muted, secondary        ui.Color
	primary, onPrimary, primarySoft    ui.Color
	tertiary, success, warning, danger ui.Color
}

var darkSet = paletteSet{
	colBg, colSurface, colSurface2, colLine,
	colInk, colInk2, colMuted, colSecondary,
	colPrimary, colOnPrimary, colPrimarySoft,
	colTertiary, colSuccess, colWarning, colDanger,
}

// lightSet is the stitch palette's light translation (D 2026-12-06
// round 8 item 7): the same neutral-gray stage and the same green
// accent role, re-tuned so every text role clears WCAG AA on its
// background — ink 15.9:1 and ink2 8.3:1 on the white surface, muted
// 5.6:1 for the meter readouts, and the semantic colors darkened to
// the 5:1+ band (primary #15803D, success teal #0F766E, warning
// amber-700 #B45309, danger red-700 #B91C1C) so sparklines, category
// labels and warnings stay readable on the light stage. The line color
// sits at ~1.7:1 against the surface: present as a frame, quiet as a
// separator.
var lightSet = paletteSet{
	bg: ui.Hex("#F1F2F4"), surface: ui.Hex("#FFFFFF"), surface2: ui.Hex("#E8EAEE"),
	line: ui.Hex("#C4CAD1"),
	ink:  ui.Hex("#191B1E"), ink2: ui.Hex("#454A52"), muted: ui.Hex("#5F656D"),
	secondary: ui.Hex("#2E3238"),
	primary:   ui.Hex("#15803D"), onPrimary: ui.Hex("#FFFFFF"),
	primarySoft: ui.Hex("#D9F2E3"),
	tertiary:    ui.Hex("#6741D9"), success: ui.Hex("#0F766E"),
	warning: ui.Hex("#B45309"), danger: ui.Hex("#B91C1C"),
}

var paletteIsDark = true

// darkScopeCol / lightScopeCol are the socket-address scope colors
// (as the imgui baseline's scope_color) per mode; the light set keeps
// the four scopes distinguishable while clearing 4.5:1 on white.
var (
	darkScopeCol = [4]ui.Color{
		ui.Hex("#9EA8B3"), // local
		ui.Hex("#F5C04D"), // lan
		ui.Hex("#F2735F"), // all
		ui.Hex("#8CB8FA"), // other
	}
	lightScopeCol = [4]ui.Color{
		ui.Hex("#5B6570"), // local
		ui.Hex("#A16207"), // lan
		ui.Hex("#C2410C"), // all
		ui.Hex("#1D4ED8"), // other
	}
)

// Scope colors for socket addresses; applyPalette swaps the set.
var scopeCol = darkScopeCol

// Port category colors (as the baseline's cat_color, tuned to the
// stitch), with light-mode counterparts darkened for the white stage.
var (
	darkCats = [5]ui.Color{
		ui.Hex("#AC9EEB"), // LLM
		ui.Hex("#73B3FF"), // web
		ui.Hex("#FFA94D"), // proxy
		ui.Hex("#77CC90"), // service
		ui.Hex("#A8ABB0"), // other
	}
	lightCats = [5]ui.Color{
		ui.Hex("#6741D9"),
		ui.Hex("#1D4ED8"),
		ui.Hex("#B45309"),
		ui.Hex("#15803D"),
		ui.Hex("#565A60"),
	}
	catLLM     = darkCats[0]
	catWeb     = darkCats[1]
	catProxy   = darkCats[2]
	catService = darkCats[3]
	catOther   = darkCats[4]
)

// applyPalette swaps the colour vars between the dark and light stitch
// palettes when 深色模式 flips; it is a no-op while the palette already
// matches the setting. The scope and category colors swap with it so
// the table stays readable on either stage (round 8 item 7).
func applyPalette(dark bool) {
	if dark == paletteIsDark {
		return
	}
	paletteIsDark = dark
	set := lightSet
	cats := lightCats
	scope := lightScopeCol
	if dark {
		set = darkSet
		cats = darkCats
		scope = darkScopeCol
	}
	colBg, colSurface, colSurface2, colLine = set.bg, set.surface, set.surface2, set.line
	colInk, colInk2, colMuted, colSecondary = set.ink, set.ink2, set.muted, set.secondary
	colPrimary, colOnPrimary, colPrimarySoft = set.primary, set.onPrimary, set.primarySoft
	colTertiary, colSuccess, colWarning, colDanger = set.tertiary, set.success, set.warning, set.danger
	scopeCol = scope
	catLLM, catWeb, catProxy, catService, catOther = cats[0], cats[1], cats[2], cats[3], cats[4]
}

// hudTheme recolors the mygo dark theme to the stitch palette, with the
// user's 背景颜色 / 强调色 settings applied (D 2026-12-06 round 5: the
// settings' colour wells must really recolour the app).
func (a *app) hudTheme() *ui.Theme {
	t := ui.DarkTheme()
	if !a.cfg.darkMode {
		t = ui.LightTheme()
	}
	if a.cfg.bgColor.A > 0 {
		t.Background = a.cfg.bgColor
	}
	if a.cfg.accent.A > 0 {
		t.Accent = a.cfg.accent
		t.AccentHover = a.cfg.accent
		t.AccentPressed = a.cfg.accent
		t.InactiveAccent = a.cfg.accent
	}
	t.Surface = colSurface
	t.SurfaceHover = colSurface2
	t.SurfacePressed = colSurface2
	t.Border = colLine
	t.Text = colInk
	t.TextMuted = colInk2
	t.AccentText = colOnPrimary
	t.Danger = colDanger
	t.Warning = colWarning
	t.Success = colSuccess
	t.InactiveAccent = colPrimary
	t.Radius = 6
	return t
}

// loadCol colors a meter bar by fraction, one solid color per band
// (D 2026-12-06): green below 60%, orange from 60%, red from 85%.
func loadCol(frac float64) ui.Color {
	switch {
	case frac >= 0.85:
		return colDanger
	case frac >= 0.60:
		return colWarning
	default:
		return colPrimary
	}
}

// hostPalettes tints each host's status dot (D 2026-12-06: meter bars
// are single-semantic-color via loadCol on every host; the palette only
// keeps hosts tellable at a glance). Order: GPU, GPU mem, CPU, RAM.
var hostPalettes = [3][4]ui.Color{
	{colPrimary, colTertiary, colPrimary, colPrimary},
	{colTertiary, ui.Hex("#73B3FF"), ui.Hex("#8CB8FA"), ui.Hex("#FF7AC6")},
	{colWarning, ui.Hex("#FFA94D"), ui.Hex("#F5C04D"), ui.Hex("#F2735F")},
}

func hostPalette(i int) [4]ui.Color {
	return hostPalettes[i%len(hostPalettes)]
}
