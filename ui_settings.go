package main

import (
	"fmt"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The settings live in their own OS window (D 2026-12-06 round 7 item
// 11): an in-window overlay felt boxed into the main window, so 设置 is
// now a separate mygo window that opens at the main window's right edge
// (main x + width + a margin, y aligned) and the window manager moves
// it anywhere on the desktop like any other window. The main window's
// 设置 button opens it or focuses it; its close button, Escape and the
// main window's own exit all close it.

// toggleSettings opens the settings window when closed, focuses it
// when it is already open.
func (a *app) toggleSettings() {
	if w := a.settingsWin; w != nil && !w.IsDestroyed() {
		w.Focus()
		return
	}
	a.openSettings()
}

// openSettings creates the settings window at the main window's right
// edge. Its title and always-on-top state follow the settings while it
// is open (applyDerived).
func (a *app) openSettings() {
	x, y := 120, 120
	if mw := a.win; mw != nil && !mw.IsDestroyed() {
		if b := mw.Bounds(); b.Width > 0 {
			x, y = b.X+b.Width+12, b.Y
		}
	}
	title := "GPU HUD · " + tr("settings")
	sw := mygo.NewWindow(mygo.WindowOptions{
		Title:  title,
		Width:  460,
		Height: 660,
		X:      x,
		Y:      y,
		// Frameless (D 2026-12-06 round 8 item 5): the window keeps its
		// own title row — drag region and close button — so the OS
		// decorations would only double the chrome. Opacity follows the
		// shared 窗口不透明度 (round 8 item 8).
		Frameless:   true,
		Opacity:     clamp01(a.cfg.winOpacity),
		AlwaysOnTop: a.cfg.alwaysOnTop,
		Content:     ui.View(a.settingsView),
	})
	a.settingsWin = sw
	a.settingsTitle = title
	sw.OnClosed(func() { a.settingsWin = nil })
}

// closeSettings closes the settings window when it is open.
func (a *app) closeSettings() {
	if w := a.settingsWin; w != nil && !w.IsDestroyed() {
		w.Close()
	}
}

// settingsView is the settings window's content: an opaque themed root,
// a title row (a drag region as well, and the close button), and the
// scrollable settings sections.
func (a *app) settingsView(c *ui.Context) {
	if c.KeyDown(ui.KeyEscape) {
		a.closeSettings()
		return
	}
	root := ui.Themed(c, a.hudTheme()).Fill().Background(colBg)
	root.Children(func() {
		ui.Column(c).Fill().Children(func() {
			title := ui.Row(c).Height(38).Padding(14, 10, 8, 14).Gap(8).DragWindow()
			title.Children(func() {
				ui.Text(c, tr("settings")).FontSize(fs(14)).Bold().TextColor(colPrimary)
				ui.Box(c).Grow(1)
				iconButtonIcon(c, "x", colInk2, a.closeSettings)
			})
			ui.Scroll(c).Fill().Children(func() {
				ui.Column(c).Fill().Padding(14).Gap(14).Children(func() {
					a.settingsAppearance(c)
					a.settingsBackground(c)
					a.settingsBehavior(c)
					a.settingsRemotes(c)
					a.settingsPortRanges(c)
					a.settingsFooter(c)
				})
			})
		})
	})
}

func settingsSection(c *ui.Context, title string, fn func()) {
	ui.Column(c).Gap(8).Children(func() {
		ui.Text(c, title).FontSize(fs(12)).Bold().TextColor(colPrimary)
		fn()
	})
}

func settingsRow(c *ui.Context, label string, fn func()) {
	ui.Row(c).Gap(10).Children(func() {
		ui.Text(c, label).FontSize(fs(12)).TextColor(colInk2).Width(120)
		ui.Row(c).Grow(1).Gap(8).Children(fn)
	})
}

func (a *app) settingsAppearance(c *ui.Context) {
	settingsSection(c, tr("appearance"), func() {
		settingsRow(c, tr("darkMode"), func() {
			on := a.cfg.darkMode
			if ui.Switch(c, &on).Changed() {
				a.cfg.darkMode = on
				// Carry the background colour to the mode's default so a
				// stored dark backdrop cannot mask the light palette.
				a.cfg.bgColor = ui.Hex(map[bool]string{true: "#0D0F12", false: "#F2F3F5"}[on])
			}
			ui.Text(c, tr(map[bool]string{true: "on", false: "off"}[a.cfg.darkMode])).FontSize(fs(11)).TextColor(colInk2)
		})
		settingsRow(c, tr("language"), func() {
			langs := []string{"简体中文", "English"}
			ui.Select(c, &a.cfg.language, langs)
		})
		// The single 窗口不透明度 slider (round 8 item 8) replaces the
		// old winAlpha + contentOpa pair: it drives window-level
		// opacity on both windows via applyDerived, live.
		settingsRow(c, tr("winOpacity"), func() {
			if ui.Slider(c, &a.cfg.winOpacity, 0, 1).Changed() {
			}
			ui.Text(c, fmt.Sprintf("%.2f", a.cfg.winOpacity)).FontSize(fs(11)).Font("monospace").TextColor(colInk2)
		})
		settingsRow(c, tr("bgOpacity"), func() {
			if ui.Slider(c, &a.cfg.bgOpacity, 0, 1).Changed() {
			}
			ui.Text(c, fmt.Sprintf("%.2f", a.cfg.bgOpacity)).FontSize(fs(11)).Font("monospace").TextColor(colInk2)
		})
		settingsRow(c, tr("bgColor"), func() {
			ui.ColorWell(c, &a.cfg.bgColor)
		})
		settingsRow(c, tr("accent"), func() {
			ui.ColorWell(c, &a.cfg.accent)
		})
		settingsRow(c, tr("fontSize"), func() {
			if ui.Slider(c, &a.cfg.fontSize, 10, 24).Changed() {
			}
			ui.Text(c, fmt.Sprintf("%.0f px", a.cfg.fontSize)).FontSize(fs(11)).Font("monospace").TextColor(colInk2)
		})
	})
}

// modeLabels are the image-mode options in the active language; the
// selection is stored as the internal key (config.go modeKeys).
func modeLabels() []string {
	return []string{tr("modeTile"), tr("modeFill"), tr("modeFit"), tr("modeCenter")}
}

func (a *app) settingsBackground(c *ui.Context) {
	settingsSection(c, tr("bgImage"), func() {
		ui.TextInput(c, &a.cfg.imagePath).Placeholder("/path/to/image.png").FontSize(fs(11))
		ui.Row(c).Gap(8).Children(func() {
			if ui.Button(c, tr("browse")).FontSize(fs(11)).Clicked() {
				a.openFileBrowser()
			}
			if ui.Button(c, tr("clear")).FontSize(fs(11)).Clicked() {
				a.cfg.imagePath = ""
			}
		})
		settingsRow(c, tr("imageMode"), func() {
			labels := modeLabels()
			cur := migrateImageMode(a.cfg.imageMode)
			idx := 0
			for i, k := range modeKeys {
				if k == cur {
					idx = i
					break
				}
			}
			sel := labels[idx]
			if ui.Select(c, &sel, labels).Changed() {
				for i, l := range labels {
					if l == sel {
						a.cfg.imageMode = modeKeys[i]
						break
					}
				}
			}
		})
		settingsRow(c, tr("imageScale"), func() {
			if ui.Slider(c, &a.cfg.imageScale, 0.1, 3).Changed() {
			}
			ui.Text(c, fmt.Sprintf("%.2f×", a.cfg.imageScale)).FontSize(fs(11)).Font("monospace").TextColor(colInk2)
		})
		settingsRow(c, tr("imageOpacity"), func() {
			if ui.Slider(c, &a.cfg.imageOpacity, 0, 1).Changed() {
			}
			ui.Text(c, fmt.Sprintf("%.2f", a.cfg.imageOpacity)).FontSize(fs(11)).Font("monospace").TextColor(colInk2)
		})
		ui.Text(c, tr("dragHint")).FontSize(fs(10)).TextColor(colInk2)
	})
}

func (a *app) settingsBehavior(c *ui.Context) {
	settingsSection(c, tr("behavior"), func() {
		checkRow(c, &a.cfg.alwaysOnTop, tr("alwaysOnTop"))
		checkRow(c, &a.cfg.lockPos, tr("lockPos"))
		checkRow(c, &a.cfg.showHistory, tr("showHistory"))
		settingsRow(c, tr("refreshInterval"), func() {
			if ui.Slider(c, &a.cfg.intervalMS, 250, 5000).Changed() {
			}
			ui.Text(c, fmt.Sprintf("%.0f ms", a.cfg.intervalMS)).FontSize(fs(11)).Font("monospace").TextColor(colInk2)
		})
	})
}

func checkRow(c *ui.Context, on *bool, label string) {
	ui.Row(c).Gap(8).Children(func() {
		ui.Checkbox(c, on, label).FontSize(fs(12))
	})
}

func (a *app) settingsRemotes(c *ui.Context) {
	settingsSection(c, tr("remoteHosts"), func() {
		for i := range a.cfg.remotes {
			i := i
			r := &a.cfg.remotes[i]
			dotCol := colInk2
			if r.enabled {
				dotCol = colSuccess
			}
			ui.Row(c).Gap(8).Children(func() {
				dot(c, dotCol)
				ui.Text(c, r.name).FontSize(fs(12)).Font("monospace").TextColor(colInk)
				ui.Box(c).Grow(1)
				toggle := tr("disable")
				if !r.enabled {
					toggle = tr("enable")
				}
				if ui.Button(c, toggle).FontSize(fs(11)).Clicked() {
					r.enabled = !r.enabled
				}
				iconButtonIcon(c, "x", colInk2, func() {
					a.cfg.remotes = append(a.cfg.remotes[:i], a.cfg.remotes[i+1:]...)
				})
			})
		}
		ui.Row(c).Gap(8).Children(func() {
			ui.TextInput(c, &a.cfg.addRemote).Placeholder(tr("remotePh")).FontSize(fs(11)).Grow(1)
			if ui.Button(c, tr("add")).FontSize(fs(11)).Clicked() && a.cfg.addRemote != "" {
				a.cfg.remotes = append(a.cfg.remotes, remoteCfg{name: a.cfg.addRemote, enabled: true})
				a.cfg.addRemote = ""
			}
		})
		ui.Text(c, tr("remoteHelp")).FontSize(10).TextColor(colInk2).Wrap()
	})
}

func (a *app) settingsPortRanges(c *ui.Context) {
	settingsSection(c, tr("portCats"), func() {
		settingsRow(c, tr("portLLM"), func() {
			ui.TextInput(c, &a.cfg.portLLM).FontSize(fs(11)).Font("monospace").Grow(1)
		})
		settingsRow(c, tr("portWeb"), func() {
			ui.TextInput(c, &a.cfg.portWeb).FontSize(fs(11)).Font("monospace").Grow(1)
		})
		settingsRow(c, tr("portProxy"), func() {
			ui.TextInput(c, &a.cfg.portProxy).FontSize(fs(11)).Font("monospace").Grow(1)
		})
		ui.Text(c, tr("portRangeHint")).FontSize(fs(10)).TextColor(colInk2)
	})
}

func (a *app) settingsFooter(c *ui.Context) {
	ui.Row(c).Gap(8).Children(func() {
		if ui.Button(c, tr("resetDefaults")).FontSize(fs(11)).Clicked() {
			a.cfg = defaultSettings()
		}
		ui.Box(c).Grow(1)
		if ui.Button(c, tr("quit")).FontSize(fs(11)).Clicked() {
			a.closeSettings()
		}
	})
}
