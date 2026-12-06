// GPU HUD: a mygo native-UI shell over the Rust hudcore crate.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"hud/core/hudcore"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	sampleOnce := flag.Bool("sample-once", false,
		"take one snapshot, print it as JSON on stdout and exit (used by remote hosts over ssh)")
	flag.Parse()
	if *sampleOnce {
		os.Exit(sampleOnceAndExit())
	}

	if err := hudcore.Load(); err != nil {
		log.Printf("hudcore: %s", err)
	} else {
		log.Printf("%s", hudcore.Version())
	}

	a := newApp()
	go a.sampleLoop()
	go a.remoteSupervisor()

	mygo.App.WhenReady(func() {
		w := mygo.NewWindow(mygo.WindowOptions{
			Title: "GPU HUD",
			Width: hudWidth,
			// Transparent gives the window an RGBA visual and an alpha-aware
			// GL surface (D 2026-12-06 round 7); the 窗口不透明度 slider then
			// drives the whole window surface through window-level
			// opacity (round 8 item 8), applied here at creation and
			// live via applyDerived's SetOpacity.
			Transparent: true,
			Opacity:     clamp01(a.cfg.winOpacity),
			Height:      780,
			Frameless:   true,
			AlwaysOnTop: a.cfg.alwaysOnTop,
			Content:     ui.View(a.view),
		})
		a.win = w
		// 拖放提示 promised drag & drop: the first dropped image file
		// becomes the background image.
		w.OnFileDrop(func(e *mygo.FileDropEvent) {
			for _, p := range e.Paths {
				if imageExts[strings.ToLower(filepath.Ext(p))] {
					a.cfg.imagePath = p
					break
				}
			}
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// sampleOnceAndExit implements --sample-once: load the core, sample once
// with procs and ports, print the Snapshot JSON and exit 0. This is the
// whole remote agent; the Go UI side decodes the same JSON it prints.
func sampleOnceAndExit() int {
	if err := hudcore.Load(); err != nil {
		fmt.Fprintln(os.Stderr, "hudcore:", err)
		return 1
	}
	s, err := hudcore.Sample(true, true)
	if err != nil {
		fmt.Fprintln(os.Stderr, "hudcore:", err)
		return 1
	}
	b, err := json.Marshal(s)
	if err != nil {
		fmt.Fprintln(os.Stderr, "hudcore:", err)
		return 1
	}
	os.Stdout.Write(b)
	os.Stdout.Write([]byte("\n"))
	return 0
}
