package main

import (
	"fmt"
	"log"
	"strings"
	"time"

	"hud/core/hudcore"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// idleFrameDelay caps the render rate while no reading changes: the
// view is data-driven (D 2026-12-06 round 8 item 6) — a changed
// snapshot asks for a frame at once, an idle one waits ~7 fps — so an
// untouched dashboard costs a fraction of the old per-vsync render
// (measured 25% → ~4% at idle; pointer events still rebuild on their
// own, so interaction stays immediate).
const idleFrameDelay = 150 * time.Millisecond

// view is the mygo native UI entry: rebuild everything and schedule the
// next frame — immediately when the data changed, at idleFrameDelay
// otherwise (item 6); pointer, key and window events rebuild on their
// own. Each frame also syncs the derived settings state (font scale,
// window size, always-on-top) and schedules a debounced config save.
func (a *app) view(c *ui.Context) {
	a.fpsTick()
	if sig := a.dataSig(); sig != a.lastSig {
		a.lastSig = sig
		c.AnimationFrame()
	} else {
		c.After(idleFrameDelay)
	}
	a.applyDerived()
	a.watchCfg()
	// The root background is fully opaque; the 窗口不透明度 slider
	// (round 8 item 8) turns the whole window surface — background and
	// content alike — transparent through window-level opacity applied
	// in applyDerived, not through per-layer alpha any more.
	root := ui.Themed(c, a.hudTheme()).Fill().
		Background(ui.Color{R: a.cfg.bgColor.R, G: a.cfg.bgColor.G, B: a.cfg.bgColor.B, A: 255})
	if a.cfg.imagePath != "" {
		root = root.Draw(func(p *ui.Painter, r ui.Rect) { a.drawBackground(p, r) })
	}
	root.Children(func() {
		a.body(c)
	})
}

// drawBackground paints the settings' background image into r, behind
// every child: 背景不透明度 × 图片不透明度 scales it through
// ImageOptions.Tint (the renderer ignores baked-in per-pixel alpha),
// 图片缩放 scales it, and 图片模式 picks tiling, cover, contain or
// centring. A missing or undecodable image paints nothing.
func (a *app) drawBackground(p *ui.Painter, r ui.Rect) {
	alpha := clamp01(a.cfg.bgOpacity) * clamp01(a.cfg.imageOpacity)
	if alpha <= 0.003 {
		return
	}
	b := a.backgroundImage()
	if b == nil || r.W <= 0 || r.H <= 0 {
		return
	}
	nw, nh := ui.ImageSize(b)
	if nw <= 0 || nh <= 0 {
		return
	}
	opts := ui.ImageOptions{Tint: ui.Color{R: 255, G: 255, B: 255, A: uint8(alpha * 255)}}
	sc := float32(clamp01(a.cfg.imageScale) + 0.1) // slider floor 0.1 keeps this ≥ 0.2
	switch a.cfg.imageMode {
	case "tile":
		tw, th := nw*sc, nh*sc
		if tw < 4 || th < 4 {
			return
		}
		for y := r.Y; y < r.Y+r.H; y += th {
			for x := r.X; x < r.X+r.W; x += tw {
				p.ImageRegion(b, ui.Rect{}, ui.Rect{X: x, Y: y, W: tw, H: th}, opts)
			}
		}
	case "center":
		w, h := nw*sc, nh*sc
		p.ImageRegion(b, ui.Rect{}, ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + (r.H-h)/2, W: w, H: h}, opts)
	case "fill":
		k := max(r.W/nw, r.H/nh) * sc
		w, h := nw*k, nh*k
		p.ImageRegion(b, ui.Rect{}, ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + (r.H-h)/2, W: w, H: h}, opts)
	default: // "fit"
		k := min(r.W/nw, r.H/nh) * sc
		w, h := nw*k, nh*k
		p.ImageRegion(b, ui.Rect{}, ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + (r.H-h)/2, W: w, H: h}, opts)
	}
}

func (a *app) body(c *ui.Context) {
	ui.Column(c).Fill().Children(func() {
		a.header(c)
		if !a.collapsed {
			ui.Scroll(c).Fill().Children(func() {
				ui.Column(c).Fill().Padding(12, 12, 12, 12).Gap(10).Children(func() {
					a.hostBlocks(c)
					a.hostChips(c)
					a.listTabs(c)
					switch a.listTab {
					case 1:
						a.procTable(c)
					case 2:
						a.portsPanel(c)
					default:
						a.gpuProcTable(c)
					}
				})
			})
		}
		if a.fileBrowserOpen {
			a.fileBrowserPanel(c)
		}
	})
}

// header is the drag handle: title at the left, actions at the right.
// The pin button toggles 窗口置顶 live (applyDerived pushes it to the
// window); 锁定位置 removes the drag region entirely.
func (a *app) header(c *ui.Context) {
	row := ui.Row(c).Height(42).Padding(12, 10, 8, 12).Gap(8)
	if !a.cfg.lockPos {
		row = row.DragWindow()
	}
	row.Children(func() {
		dot(c, colPrimary)
		ui.Text(c, "GPU HUD").FontSize(fs(15)).Bold().TextColor(colPrimary)
		ui.Box(c).Grow(1)
		// 复制全部 is a pure copy icon now (D 2026-12-06 round 7).
		iconButtonIcon(c, "copy", colInk2, a.copyAll)
		pinCol := colInk2
		if a.cfg.alwaysOnTop {
			pinCol = colPrimary
		}
		iconButtonIcon(c, "pin", pinCol, func() { a.cfg.alwaysOnTop = !a.cfg.alwaysOnTop })
		collapseIcon := "chevron-down"
		if a.collapsed {
			collapseIcon = "chevron-up"
		}
		iconButtonIcon(c, collapseIcon, colInk2, func() { a.collapsed = !a.collapsed })
		iconButtonIcon(c, "settings", colInk2, a.toggleSettings)
		iconButtonIcon(c, "x", colInk2, a.close)
	})
}

// hostBlocks stacks one block per available host — the local machine
// first, then each enabled remote — with a thin divider between them.
func (a *app) hostBlocks(c *ui.Context) {
	a.mu.Lock()
	hosts := append([]*hostState(nil), a.hosts...)
	a.mu.Unlock()

	if len(hosts) == 0 || (hosts[0].snap == nil && hosts[0].err == "") {
		ui.Text(c, tr("sampling")).FontSize(fs(12)).TextColor(colInk2)
		return
	}
	for i, h := range hosts {
		if i > 0 {
			ui.Box(c).Height(1).Background(colLine)
		}
		a.hostBlock(c, h, i)
	}
}

// hostBlock renders one machine's block: header line plus the four meter
// rows. The host's palette tints only the status dot (D 2026-12-06);
// the meter graphs carry one semantic color from loadCol on every host.
func (a *app) hostBlock(c *ui.Context, h *hostState, idx int) {
	pal := hostPalette(idx)

	snap := h.snap
	var hist [4][]float64
	for i := range h.hist {
		hist[i] = append([]float64(nil), h.hist[i]...)
	}

	name := h.target
	if h.local {
		name = tr("local")
		if snap != nil && snap.Hostname != "" {
			name = snap.Hostname
		}
	}
	nameCol := colPrimary
	dotCol := pal[0]
	if !h.online {
		nameCol, dotCol = colInk2, colInk2
	}

	// Host header line: status dot, name, GPU name, temp/power/clock,
	// local/remote chip and an 离线 chip when the host is unreachable.
	right := ""
	var g *hudcore.Gpu
	if snap != nil && len(snap.Gpus) > 0 {
		g = &snap.Gpus[0]
		parts := []string{}
		if g.TempC >= 0 {
			parts = append(parts, fmt.Sprintf("%d°C", g.TempC))
		}
		if g.PowerW >= 0 {
			parts = append(parts, fmt.Sprintf("%.0fW", g.PowerW))
		}
		if g.ClockMHz >= 0 {
			parts = append(parts, fmt.Sprintf("%dMHz", g.ClockMHz))
		}
		right = strings.Join(parts, " ")
	}
	ui.Row(c).Gap(8).Children(func() {
		dot(c, dotCol)
		ui.Text(c, name).FontSize(fs(13)).Bold().TextColor(nameCol)
		if g != nil {
			ui.Text(c, g.Name).FontSize(fs(12)).TextColor(colInk2)
		}
		ui.Box(c).Grow(1)
		if right != "" {
			ui.Text(c, right).FontSize(fs(11)).Font("monospace").TextColor(colInk2)
		}
		chipKey := "remote"
		if h.local {
			chipKey = "local"
		}
		ui.Text(c, tr(chipKey)).FontSize(fs(11)).TextColor(colInk2)
		if !h.online {
			ui.Text(c, tr("offline")).FontSize(fs(11)).TextColor(colDanger)
		}
	})

	if snap == nil {
		msg := tr("waiting")
		if !h.online && h.err != "" {
			msg = tr("offlinePfx") + h.err
		} else if h.err != "" {
			msg = tr("errorPfx") + h.err
		}
		ui.Text(c, msg).FontSize(fs(11)).TextColor(colInk2)
		return
	}
	if snap.Error != nil && len(snap.Gpus) == 0 {
		ui.Text(c, tr("errorPfx")+*snap.Error).FontSize(fs(12)).TextColor(colDanger)
	}

	// GPU util.
	gpuFrac, gpuText := 0.0, pct(gInt64(g, func(x *hudcore.Gpu) int64 { return x.Util }))
	if g != nil {
		gpuFrac = float64(max(g.Util, 0)) / 100
	}
	meterRow(c, iconGpu, "GPU", gpuFrac, gpuText, hist[0])

	// GPU memory (unified).
	gpuMemFrac, gpuMemText := 0.0, "--"
	if g != nil {
		if g.MemTotal > 0 {
			gpuMemFrac = float64(g.MemUsed) / float64(g.MemTotal)
			gpuMemText = gibPair(g.MemUsed, g.MemTotal)
		}
	}
	meterRow(c, iconGpuMem, tr("gpuMem"), gpuMemFrac, gpuMemText, hist[1])

	// CPU.
	cpuFrac := clamp01(fracOf(snap.CpuUtil))
	cpuText := "--"
	if snap.CpuUtil >= 0 {
		cpuText = fmt.Sprintf("%.0f%%", snap.CpuUtil)
	}
	meterRow(c, iconCpu, "CPU", cpuFrac, cpuText, hist[2])

	// RAM.
	ramFrac := 0.0
	ramText := "--"
	if snap.RamTotal > 0 {
		ramFrac = float64(snap.RamUsed) / float64(snap.RamTotal)
		ramText = gibPair(snap.RamUsed, snap.RamTotal)
	}
	meterRow(c, iconRam, tr("memory"), ramFrac, ramText, hist[3])
}

// hostChips is the selector row under the blocks: one chip per host;
// clicking one switches the list below to that host. The local machine
// is the default choice.
func (a *app) hostChips(c *ui.Context) {
	a.mu.Lock()
	hosts := append([]*hostState(nil), a.hosts...)
	selIdx := a.selectedHost
	a.mu.Unlock()

	ui.Row(c).Gap(14).Children(func() {
		for i, h := range hosts {
			i, h := i, h
			chipText := h.target
			if h.local {
				chipText = tr("local")
			}
			colText := colInk2
			dotCol := colInk2
			if h.online {
				dotCol = hostPalette(i)[0]
			}
			if i == selIdx {
				colText = colPrimary
			}
			ui.Row(c).Gap(6).Children(func() {
				dot(c, dotCol)
				t := ui.Text(c, chipText).FontSize(fs(12)).TextColor(colText)
				if i == selIdx {
					t.Bold()
				}
				if t.Clicked() {
					a.mu.Lock()
					a.selectedHost = i
					a.mu.Unlock()
				}
			})
		}
	})
}

func gInt64(g *hudcore.Gpu, f func(*hudcore.Gpu) int64) int64 {
	if g == nil {
		return -1
	}
	return f(g)
}

// listTabs switches between the three lists; the count is the selected
// host's GPU process count.
func (a *app) listTabs(c *ui.Context) {
	n := 0
	a.mu.Lock()
	if h := a.selected(); h != nil && h.snap != nil {
		n = len(h.snap.GpuProcs)
	}
	a.mu.Unlock()
	ui.Row(c).Gap(16).Children(func() {
		underlineTab(c, trf("tabGpuProcs", n), a.listTab == 0, func() { a.listTab = 0 })
		underlineTab(c, tr("tabAllProcs"), a.listTab == 1, func() { a.listTab = 1 })
		underlineTab(c, tr("tabPorts"), a.listTab == 2, func() { a.listTab = 2 })
	})
}

// treeToggle is the Tree/Flat chip pair, in the stitch's chip style.
// Round 8 item 9 moved it out of the table's header row onto its own
// right-aligned row above the table, so the header row's width belongs
// to the columns alone.
func (a *app) treeToggle(c *ui.Context) {
	ui.Row(c).Gap(6).Children(func() {
		ui.Box(c).Grow(1)
		chipToggle(c, "Tree", a.procTree, func() { a.procTree = true })
		chipToggle(c, "Flat", !a.procTree, func() { a.procTree = false })
	})
}

// treeRow draws one process row in tree view: one vertical guide line
// per ancestor level, then a caret when the node has children (clicking
// it folds/unfolds the subtree), then the row's own cells.
func (a *app) treeRow(c *ui.Context, depth int, n *treeNode, seps []float32, cells func(*ui.Context)) {
	ui.Row(c).Height(24).Padding(0, 8).Draw(rowSepDraw(seps...)).Children(func() {
		for d := 0; d < depth; d++ {
			ui.Box(c).Width(14).Height(24).Draw(func(p *ui.Painter, r ui.Rect) {
				p.Line(r.X+7, r.Y+3, r.X+7, r.Y+r.H-3, 1, colLine)
			})
		}
		if len(n.kids) > 0 {
			pid := int64(n.pid)
			coll := a.treeCollapsed[pid]
			caret := "chevron-right"
			if coll {
				caret = "chevron-down"
			}
			b := ui.Box(c).Width(14).Height(24).Draw(func(p *ui.Painter, r ui.Rect) {
				drawIconImage(p, ui.Rect{X: r.X + 2, Y: r.Y + 5, W: 10, H: 14}, caret, colInk2)
			})
			if b.Clicked() {
				a.treeCollapsed[pid] = !coll
			}
		} else {
			ui.Box(c).Width(14).Height(24)
		}
		cells(c)
	})
}

// walkTree renders a forest depth-first; collapsed subtrees stop the
// recursion. cells draws one row's columns for source index idx.
func (a *app) walkTree(c *ui.Context, nodes []*treeNode, depth int, seps []float32, cells func(c *ui.Context, idx int)) {
	for _, n := range nodes {
		n := n
		a.treeRow(c, depth, n, seps, func(c *ui.Context) { cells(c, n.idx) })
		if !a.treeCollapsed[int64(n.pid)] {
			a.walkTree(c, n.kids, depth+1, seps, cells)
		}
	}
}

// gpuCols are the GPU process table's columns: the name column grows
// to fill the window (D 2026-12-06 round 8 item 1), the numeric ones
// keep narrow fixed widths that the boundary handles can drag (item 4).
var gpuCols = []tableCol{
	{grow: true},
	{key: "gpu.pid", def: 70, min: 40},
	{key: "gpu.mem", def: 90, min: 56},
	{key: "gpu.sm", def: 50, min: 36},
	{key: "gpu.cpu", def: 50, min: 36},
}

// gpuProcTable lists the selected host's GPU processes: name, pid, mem,
// SM, CPU. Flat view keeps the core's order; tree view nests by ppid;
// every column header sorts (tree view sorts siblings within a level).
func (a *app) gpuProcTable(c *ui.Context) {
	a.mu.Lock()
	var procs []hudcore.GpuProc
	if h := a.selected(); h != nil {
		procs = append([]hudcore.GpuProc(nil), snapshotProcs(h.snap)...)
	}
	gs := a.gpuSort
	tree := a.procTree
	a.mu.Unlock()
	sortGpuProcs(procs, gs)

	widths := a.colWidthsOf(gpuCols)
	seps := colSepX(widths)

	cells := func(p hudcore.GpuProc) func(*ui.Context) {
		return func(c *ui.Context) {
			ui.Text(c, p.Name).FontSize(fs(12)).Font("monospace").TextColor(colInk).Grow(1).SingleLine()
			colSpacer(c)
			ui.Text(c, fmt.Sprint(p.Pid)).FontSize(fs(11)).Font("monospace").TextColor(colInk).Width(widths[1])
			colSpacer(c)
			ui.Text(c, mib(p.MemBytes)).FontSize(fs(11)).Font("monospace").TextColor(colInk2).Width(widths[2])
			colSpacer(c)
			ui.Text(c, pct(p.SmUtil)).FontSize(fs(11)).Font("monospace").TextColor(colInk2).Width(widths[3])
			ui.Text(c, fmt.Sprintf("%.0f%%", p.CpuPct)).FontSize(fs(11)).Font("monospace").
				TextColor(cpuCol(p.CpuPct))
		}
	}

	labels := []string{tr("colProc"), tr("colPid"), tr("colMem"), tr("colSm"), tr("colCpu")}
	a.treeToggle(c)
	tableFrame(c, func() {
		ui.Row(c).Height(26).Padding(0, 8).Background(colSurface2).Draw(headerDraw()).Children(func() {
			for i := range gpuCols {
				w := float32(0)
				if !gpuCols[i].grow {
					w = widths[i]
				}
				sortHeader(c, &a.gpuSort, labels[i], w, i)
				if i < len(gpuCols)-1 {
					a.colHandle(c, gpuCols, i)
				}
			}
		})
		if tree && len(procs) > 0 {
			ids := make([]int64, len(procs))
			ppids := make([]int64, len(procs))
			for i, p := range procs {
				ids[i], ppids[i] = int64(p.Pid), p.Ppid
			}
			roots := buildTree(ids, ppids)
			sortTreeKids(roots, gs.dir == 1, func(x, y *treeNode) bool {
				if gs.active() {
					return gpuAsc(gs.col, procs[x.idx], procs[y.idx])
				}
				return x.idx < y.idx // default: core order within a level
			})
			a.walkTree(c, roots, 0, seps, func(c *ui.Context, idx int) { cells(procs[idx])(c) })
		} else {
			for _, p := range procs {
				ui.Row(c).Height(24).Padding(0, 8).Draw(rowSepDraw(seps...)).Children(func() { cells(p)(c) })
			}
		}
	})
	ui.Text(c, trf("total", len(procs))).FontSize(fs(11)).TextColor(colInk2).Padding(4, 8)
}

func cpuCol(v float64) ui.Color {
	switch {
	case v >= 70:
		return colDanger
	case v >= 30:
		return colWarning
	default:
		return colInk2
	}
}

func snapshotProcs(s *hudcore.Snapshot) []hudcore.GpuProc {
	if s == nil {
		return nil
	}
	return s.GpuProcs
}

// sysCols are the all-process table's columns: the name column grows
// to fill the window (round 8 item 1), the numeric ones are narrow and
// draggable (item 4).
var sysCols = []tableCol{
	{grow: true},
	{key: "sys.pid", def: 70, min: 40},
	{key: "sys.cpu", def: 60, min: 40},
	{key: "sys.mem", def: 84, min: 50},
}

// procTable lists the selected host's system processes; flat view keeps
// the core's cpu desc, tree view nests by ppid, headers all sort.
func (a *app) procTable(c *ui.Context) {
	a.mu.Lock()
	var procs []hudcore.SysProc
	if h := a.selected(); h != nil && h.snap != nil {
		procs = append([]hudcore.SysProc(nil), h.snap.SysProcs...)
	}
	ss := a.sysSort
	tree := a.procTree
	a.mu.Unlock()
	sortSysProcs(procs, ss)

	widths := a.colWidthsOf(sysCols)
	seps := colSepX(widths)

	cells := func(p hudcore.SysProc) func(*ui.Context) {
		return func(c *ui.Context) {
			ui.Text(c, p.Name).FontSize(fs(12)).Font("monospace").TextColor(colInk).Grow(1).SingleLine()
			colSpacer(c)
			ui.Text(c, fmt.Sprint(p.Pid)).FontSize(fs(11)).Font("monospace").TextColor(colInk2).Width(widths[1])
			colSpacer(c)
			ui.Text(c, fmt.Sprintf("%.1f%%", p.CpuPct)).FontSize(fs(11)).Font("monospace").
				TextColor(cpuCol(p.CpuPct)).Width(widths[2])
			colSpacer(c)
			// p.Rss is already bytes (the Rust core multiplies the
			// /proc stat page count by 4096); the extra ×1024 this had
			// showed every RSS 1024× too large (round 8 item 2).
			ui.Text(c, mib(p.Rss)).FontSize(fs(11)).Font("monospace").TextColor(colInk2)
		}
	}

	labels := []string{tr("colProc"), tr("colPid"), tr("colCpu"), tr("colMem")}
	a.treeToggle(c)
	tableFrame(c, func() {
		ui.Row(c).Height(26).Padding(0, 8).Background(colSurface2).Draw(headerDraw()).Children(func() {
			for i := range sysCols {
				w := float32(0)
				if !sysCols[i].grow {
					w = widths[i]
				}
				sortHeader(c, &a.sysSort, labels[i], w, i)
				if i < len(sysCols)-1 {
					a.colHandle(c, sysCols, i)
				}
			}
		})
		if tree && len(procs) > 0 {
			ids := make([]int64, len(procs))
			ppids := make([]int64, len(procs))
			for i, p := range procs {
				ids[i], ppids[i] = int64(p.Pid), p.Ppid
			}
			roots := buildTree(ids, ppids)
			sortTreeKids(roots, ss.dir == 1, func(x, y *treeNode) bool {
				if ss.active() {
					return sysAsc(ss.col, procs[x.idx], procs[y.idx])
				}
				return x.idx < y.idx
			})
			a.walkTree(c, roots, 0, seps, func(c *ui.Context, idx int) { cells(procs[idx])(c) })
		} else {
			for _, p := range procs {
				ui.Row(c).Height(24).Padding(0, 8).Draw(rowSepDraw(seps...)).Children(func() { cells(p)(c) })
			}
		}
	})
	ui.Text(c, trf("total", len(procs))).FontSize(fs(11)).TextColor(colInk2).Padding(4, 8)
}

// copyAll puts the selected host's plain-text report on the clipboard.
func (a *app) copyAll() {
	a.mu.Lock()
	var s *hudcore.Snapshot
	if h := a.selected(); h != nil {
		s = h.snap
	}
	a.mu.Unlock()
	if s == nil {
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "GPU HUD — %s — seq %d\n", s.Hostname, s.Seq)
	for _, g := range s.Gpus {
		fmt.Fprintf(&b, "%s: util %s, mem %s/%s, %d°C, %.0fW, %dMHz\n",
			g.Name, pct(g.Util), gib(g.MemUsed), gib(g.MemTotal), g.TempC, g.PowerW, g.ClockMHz)
	}
	fmt.Fprintf(&b, "CPU %.0f%%, RAM %s/%s\n", s.CpuUtil, gib(s.RamUsed), gib(s.RamTotal))
	for _, p := range s.GpuProcs {
		fmt.Fprintf(&b, "gpu proc %d %s %s SM %s CPU %.0f%%\n", p.Pid, p.Name, mib(p.MemBytes), pct(p.SmUtil), p.CpuPct)
	}
	err := mygo.Clipboard.Write(transfer.New(transfer.NewItem(
		transfer.Bytes(transfer.Text, []byte(b.String())))))
	if err != nil {
		log.Printf("copy: %s", err)
	}
}
