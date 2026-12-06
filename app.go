package main

import (
	"fmt"
	"log"
	"math"
	"os"
	"strings"
	"sync"
	"time"

	"hud/core/hudcore"

	"github.com/egoist/mygo"
)

const histLen = 90 // sparkline samples kept per meter

// hostState is one machine: its latest snapshot and sparkline history.
// Index 0 of app.hosts is always the local machine; remote hosts follow,
// each sampled over ssh by its own goroutine.
type hostState struct {
	target string // ssh target as configured; "" for the local machine
	local  bool
	snap   *hudcore.Snapshot
	hist   [4][]float64 // 0 gpu util, 1 gpu mem frac, 2 cpu frac, 3 ram frac
	err    string
	online bool // false after 2 consecutive remote failures
	fails  int
}

// app holds the per-host snapshots plus all UI state. The sampler
// goroutines write under mu; the UI reads once per frame.
type app struct {
	mu    sync.Mutex
	hosts []*hostState // index 0 local, then each enabled remote

	// UI state.
	collapsed     bool
	settingsWin   *mygo.Window // the settings' own OS window (round 7 item 11); nil while closed
	settingsTitle string       // the settings window's current title, for language sync
	selectedHost  int          // index into hosts; the list below shows this host
	listTab       int          // 0 gpu procs, 1 all procs, 2 ports
	scope         [4]bool
	showUDP       bool
	procTree      bool           // process tabs: tree view by ppid instead of flat
	treeCollapsed map[int64]bool // pids whose children are hidden in tree view
	gpuSort       colSort        // sort state of the GPU process table
	sysSort       colSort        // sort state of the all-process table
	portSort      colSort        // sort state of the port table
	cfg           settings

	win *mygo.Window

	// In-app file browser (the 浏览... button), rooted at $HOME.
	fileBrowserOpen bool
	fbDir           string
	fbEntries       []fbEntry
	fbDirCached     string

	// Background image cache: the decoded source, its bitmap with the
	// opacity baked in, and when the file was last stat'ed.
	bgc      *bgCache
	bgStatAt time.Time
	bgErr    string

	// Debounced config persistence.
	saveTimer      *time.Timer
	savedCfg       string
	lastIntervalMS float64
	// lastWinOpacity is the window opacity already pushed to the OS
	// windows; applyDerived only calls SetOpacity when it differs.
	lastWinOpacity float64

	// FPS of UI frames, counted in the view.
	fps      float64
	fpsN     int
	fpsSince time.Time

	// lastSig is the data fingerprint of the frame before the current
	// one; the view compares it to decide between an immediate redraw
	// and the idle frame delay (round 8 item 6). View-goroutine only.
	lastSig [hostSigMax * sigLen]uint64
}

// hostSigMax is how many hosts the data fingerprint covers, sigLen the
// words per host (GPU util, GPU mem used, CPU %, RAM used, and the
// three list lengths).
const (
	hostSigMax = 3
	sigLen     = 6
)

// dataSig fingerprints what the dashboard shows across the first
// hostSigMax hosts. The samplers replace each snapshot every tick even
// when the readings are identical, so the fingerprint reads values, not
// pointers or sequence numbers: an idle machine keeps the same
// fingerprint and the view stays at the idle frame rate.
func (a *app) dataSig() (sig [hostSigMax * sigLen]uint64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i, h := range a.hosts {
		if i >= hostSigMax {
			break
		}
		s := h.snap
		if s == nil {
			continue
		}
		o := i * sigLen
		if len(s.Gpus) > 0 {
			sig[o] = uint64(s.Gpus[0].Util)
			sig[o+1] = s.Gpus[0].MemUsed
		}
		sig[o+2] = math.Float64bits(s.CpuUtil)
		sig[o+3] = s.RamUsed
		sig[o+4] = uint64(len(s.GpuProcs))
		sig[o+5] = uint64(len(s.SysProcs)) | uint64(len(s.Socks))<<32
	}
	return sig
}

func newApp() *app {
	a := &app{}
	a.treeCollapsed = map[int64]bool{}
	a.scope = [4]bool{true, true, true, true}
	// Settings: the stitch's defaults, overlaid with whatever was
	// persisted last run (~/.config/gpu-hud-mygo/config.json).
	a.cfg = loadSettings()
	a.savedCfg = a.cfgJSON()
	a.hosts = []*hostState{{local: true, online: true}}
	a.fpsSince = time.Now()
	return a
}

// applyDerived pushes the settings that live outside a.cfg into the
// world: the font scale every fs() reads, the sparkline gate, the
// window's width and always-on-top state. Called once per frame from
// the view; each push only fires when the value actually differs.
func (a *app) applyDerived() {
	fontSizeScale = float32(a.cfg.fontSize / 15)
	showHistoryOn = a.cfg.showHistory
	langEn = a.cfg.language == "English"
	applyPalette(a.cfg.darkMode)
	w := a.win
	if w == nil || w.IsDestroyed() {
		return
	}
	if w.IsAlwaysOnTop() != a.cfg.alwaysOnTop {
		w.SetAlwaysOnTop(a.cfg.alwaysOnTop)
	}
	// The settings window follows 窗口置顶 and 语言 while it is open.
	if sw := a.settingsWin; sw != nil && !sw.IsDestroyed() {
		if sw.IsAlwaysOnTop() != a.cfg.alwaysOnTop {
			sw.SetAlwaysOnTop(a.cfg.alwaysOnTop)
		}
		if t := "GPU HUD · " + tr("settings"); t != a.settingsTitle {
			a.settingsTitle = t
			sw.SetTitle(t)
		}
	}
	// The single 窗口不透明度 slider (round 8 item 8) drives the whole
	// window surface through mygo's window-level opacity — background
	// and content together, composited by the WM — on both windows.
	if a.cfg.winOpacity != a.lastWinOpacity {
		a.lastWinOpacity = a.cfg.winOpacity
		v := clamp01(a.cfg.winOpacity)
		w.SetOpacity(v)
		if sw := a.settingsWin; sw != nil && !sw.IsDestroyed() {
			sw.SetOpacity(v)
		}
	}
	if a.cfg.intervalMS != a.lastIntervalMS {
		a.lastIntervalMS = a.cfg.intervalMS
		log.Printf("采样间隔 %.0fms", a.cfg.intervalMS)
	}
}

// sampleLoop reads a local snapshot every cfg.intervalMs and pushes it
// into the local host's sparkline history.
func (a *app) sampleLoop() {
	for {
		s, err := hudcore.Sample(true, true)
		a.mu.Lock()
		h := a.hosts[0]
		if err != nil {
			h.err = err.Error()
		} else {
			h.err = ""
			h.online = true
			a.pushLocked(h, s)
			h.snap = s
		}
		a.mu.Unlock()
		time.Sleep(a.interval())
	}
}

// selected returns the host the lists below show; callers hold mu.
func (a *app) selected() *hostState {
	if len(a.hosts) == 0 {
		return nil
	}
	if a.selectedHost >= len(a.hosts) || a.selectedHost < 0 {
		a.selectedHost = 0
	}
	return a.hosts[a.selectedHost]
}

func (a *app) interval() time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	return time.Duration(a.cfg.intervalMS) * time.Millisecond
}

// pushLocked appends one reading to a host's sparkline histories.
func (a *app) pushLocked(h *hostState, s *hudcore.Snapshot) {
	var g *hudcore.Gpu
	if len(s.Gpus) > 0 {
		g = &s.Gpus[0]
	}
	frac := func(used, total uint64) float64 {
		if total == 0 {
			return 0
		}
		return float64(used) / float64(total)
	}
	util := func(v int64) float64 {
		if v < 0 {
			return 0
		}
		return float64(v) / 100
	}
	var gpuMemFrac float64
	if g != nil {
		gpuMemFrac = frac(g.MemUsed, g.MemTotal)
	}
	vals := [4]float64{util(gUtil(g)), gpuMemFrac, fracOf(s.CpuUtil), frac(s.RamUsed, s.RamTotal)}
	for i, v := range vals {
		h.hist[i] = append(h.hist[i], v)
		if len(h.hist[i]) > histLen {
			h.hist[i] = h.hist[i][len(h.hist[i])-histLen:]
		}
	}
	if h.local {
		a.resolveSockNames(s)
	}
}

// resolveSockNames fills the process names of socket owners that the
// core's top-64 sys_procs list does not carry, reading /proc directly.
// Done once per sample so the 60 fps view never touches the filesystem.
func (a *app) resolveSockNames(s *hudcore.Snapshot) {
	known := make(map[uint32]bool, len(s.SysProcs))
	for _, p := range s.SysProcs {
		known[p.Pid] = true
	}
	for i := range s.Socks {
		if s.Socks[i].Pid == 0 || known[s.Socks[i].Pid] {
			continue
		}
		b, err := os.ReadFile(fmt.Sprintf("/proc/%d/comm", s.Socks[i].Pid))
		if err != nil {
			continue
		}
		name := strings.TrimSpace(string(b))
		if name == "" {
			continue
		}
		s.SysProcs = append(s.SysProcs, hudcore.SysProc{Pid: s.Socks[i].Pid, Ppid: -1, Name: name})
		known[s.Socks[i].Pid] = true
	}
}

func gUtil(g *hudcore.Gpu) int64 {
	if g == nil {
		return -1
	}
	return g.Util
}

func fracOf(v float64) float64 {
	if v < 0 {
		return 0
	}
	return v / 100
}

// fpsTick counts a rendered frame and reports the rate once a second.
func (a *app) fpsTick() {
	a.fpsN++
	now := time.Now()
	if d := now.Sub(a.fpsSince); d >= time.Second {
		a.fps = float64(a.fpsN) / d.Seconds()
		a.fpsN = 0
		a.fpsSince = now
		log.Printf("fps=%.1f", a.fps)
	}
}

func (a *app) close() {
	// The settings window closes with the main window (round 7 item 11).
	if w := a.settingsWin; w != nil && !w.IsDestroyed() {
		w.Close()
	}
	if w := a.win; w != nil {
		w.Close()
	} else {
		mygo.App.Quit()
	}
}
