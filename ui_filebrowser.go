package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
)

// The 浏览... button opens this in-app modal file browser — no external
// dialog dependency (D 2026-12-06 round 5). It is rooted at $HOME,
// lists directories plus image files only (png/jpg/jpeg/webp/bmp),
// climbs with "..", and fills the settings' imagePath with the clicked
// file's absolute path.

// imageExts are the file extensions the browser offers.
var imageExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".bmp": true,
}

// fbEntry is one row of the browser: a directory or an image file.
type fbEntry struct {
	name string
	path string
	dir  bool
}

// openFileBrowser opens the modal at $HOME (or keeps the current dir
// when it is already open there).
func (a *app) openFileBrowser() {
	if a.fbDir == "" {
		if home, err := os.UserHomeDir(); err == nil {
			a.fbDir = home
		} else {
			a.fbDir = "/"
		}
	}
	a.fileBrowserOpen = true
}

// fbList reads and caches the entries of the current directory:
// directories first, then image files, each alphabetically.
func (a *app) fbList() []fbEntry {
	if a.fbDirCached == a.fbDir && a.fbEntries != nil {
		return a.fbEntries
	}
	ents, err := os.ReadDir(a.fbDir)
	if err != nil {
		a.fbDirCached = a.fbDir
		a.fbEntries = []fbEntry{} // show the empty state, not a crash
		return a.fbEntries
	}
	var dirs, imgs []fbEntry
	for _, e := range ents {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		p := filepath.Join(a.fbDir, name)
		if e.IsDir() {
			dirs = append(dirs, fbEntry{name: name + "/", path: p, dir: true})
		} else if imageExts[strings.ToLower(filepath.Ext(name))] {
			imgs = append(imgs, fbEntry{name: name, path: p})
		}
	}
	sort.Slice(dirs, func(i, j int) bool { return dirs[i].name < dirs[j].name })
	sort.Slice(imgs, func(i, j int) bool { return imgs[i].name < imgs[j].name })
	a.fbDirCached = a.fbDir
	a.fbEntries = append(dirs, imgs...)
	return a.fbEntries
}

// fileBrowserPanel is the modal itself, drawn over the settings panel.
func (a *app) fileBrowserPanel(c *ui.Context) {
	ui.Modal(c, &a.fileBrowserOpen, func() {
		ui.Column(c).Width(480).MaxHeight(560).Background(colSurface).Radius(10).
			Border(1, colLine).Children(func() {
			ui.Row(c).Height(38).Padding(14, 10, 8, 14).Gap(8).Children(func() {
				ui.Text(c, tr("chooseBg")).FontSize(fs(14)).Bold().TextColor(colPrimary)
				ui.Box(c).Grow(1)
				iconButtonIcon(c, "x", colInk2, func() { a.fileBrowserOpen = false })
			})
			ui.Text(c, a.fbDir).FontSize(fs(10)).Font("monospace").TextColor(colInk2).
				Padding(0, 14).SingleLine()
			ui.Box(c).Height(1).Background(colLine)
			ui.Scroll(c).Fill().Children(func() {
				ui.Column(c).Fill().Padding(8, 10).Gap(2).Children(func() {
					if parent := filepath.Dir(a.fbDir); parent != a.fbDir {
						fbRow(c, "..", parent, true, func() {
							a.fbDir, a.fbDirCached = parent, ""
						})
					}
					ents := a.fbList()
					if len(ents) == 0 {
						ui.Text(c, tr("fbEmpty")).FontSize(fs(11)).TextColor(colInk2).Padding(6, 4)
					}
					for _, e := range ents {
						e := e
						fbRow(c, e.name, e.path, e.dir, func() {
							if e.dir {
								a.fbDir, a.fbDirCached = e.path, ""
								return
							}
							abs, err := filepath.Abs(e.path)
							if err != nil {
								abs = e.path
							}
							a.cfg.imagePath = abs
							a.fileBrowserOpen = false
						})
					}
				})
			})
		})
	})
}

// fbRow is one clickable row: a folder or an image file name.
func fbRow(c *ui.Context, name, path string, dir bool, tap func()) {
	colText := colInk
	if !dir {
		colText = colTertiary
	}
	e := ui.Row(c).Height(26).Padding(0, 8).Radius(4).Children(func() {
		ui.Text(c, name).FontSize(fs(12)).Font("monospace").TextColor(colText).SingleLine()
	})
	if e.Hovered() {
		e.Background(colSurface2)
	}
	if e.Clicked() {
		tap()
	}
}
