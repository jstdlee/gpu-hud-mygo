package main

import (
	"fmt"
	"sort"

	"hud/core/hudcore"

	"github.com/egoist/mygo/ui"
)

var scopeKeys = [4]string{"scopeLocal", "scopeLan", "scopeAll", "scopeOther"}

// portCols are the port table's columns: port, address and category
// keep narrow draggable widths, the process column grows so the table
// fills the window (D 2026-12-06 round 8 items 1 and 4).
var portCols = []tableCol{
	{key: "port.port", def: 56, min: 40},
	{key: "port.addr", def: 150, min: 60},
	{key: "port.type", def: 64, min: 44},
	{grow: true},
}

var portLabels = []string{"colPort", "colAddr", "colType", "colProc"}

func scopeIndex(name string) int {
	switch name {
	case "local":
		return 0
	case "lan":
		return 1
	case "all":
		return 2
	default:
		return 3
	}
}

// portsPanel is the 端口 list tab of the selected host: interface
// addresses, scope filter checkboxes and the socket table.
func (a *app) portsPanel(c *ui.Context) {
	a.mu.Lock()
	var addrs []hudcore.Addr
	var socks []hudcore.Sock
	var sysProcs []hudcore.SysProc
	if h := a.selected(); h != nil && h.snap != nil {
		addrs = h.snap.Addrs
		socks = h.snap.Socks
		sysProcs = h.snap.SysProcs
	}
	cfg := a.cfg
	a.mu.Unlock()

	// IP line: the addresses wrap onto as many lines as they need
	// (D 2026-12-06 round 8 item 3) instead of overflowing the window.
	if len(addrs) > 0 {
		ui.Row(c).Gap(10).Wrap().Children(func() {
			ui.Text(c, tr("ip")).FontSize(fs(11)).TextColor(colInk2)
			for _, ad := range addrs {
				ad := ad
				ui.Text(c, ad.Addr).FontSize(fs(11)).Font("monospace").TextColor(colWarning)
			}
		})
	}

	// Scope checkboxes with counts.
	counts := [4]int{}
	for _, s := range socks {
		if s.Proto == "udp" {
			continue
		}
		counts[scopeIndex(s.Scope)]++
	}
	ui.Row(c).Gap(10).Children(func() {
		for i := range scopeKeys {
			i := i
			label := fmt.Sprintf("%s %d", tr(scopeKeys[i]), counts[i])
			col := colInk
			if i == 2 { // 全部接口 shows in danger, as the stitch does
				col = colDanger
			}
			ui.Checkbox(c, &a.scope[i], label).FontSize(fs(11)).TextColor(col)
		}
		ui.Checkbox(c, &a.showUDP, "UDP").FontSize(fs(11))
	})

	// Filter into rows carrying their category and process name.
	type portRow struct {
		s    hudcore.Sock
		cat  portCat
		proc string
	}
	procName := make(map[uint32]string, len(sysProcs))
	for _, p := range sysProcs {
		procName[p.Pid] = p.Name
	}
	rows := make([]portRow, 0, len(socks))
	for _, s := range socks {
		if s.Proto == "udp" && !a.showUDP {
			continue
		}
		if !a.scope[scopeIndex(s.Scope)] {
			continue
		}
		rows = append(rows, portRow{s: s, cat: classifyPort(s.Port, s.Proto, procName[s.Pid], cfg), proc: procName[s.Pid]})
	}
	// Default order is the core's port asc; a column sort reorders.
	ps := a.portSort
	if ps.active() {
		asc := func(x, y portRow) bool {
			switch ps.col {
			case 1:
				return x.s.Addr < y.s.Addr
			case 2:
				return x.cat.name < y.cat.name
			case 3:
				return lessName(x.proc, y.proc)
			default:
				return x.s.Port < y.s.Port
			}
		}
		if ps.dir == 1 {
			sort.SliceStable(rows, func(i, j int) bool { return asc(rows[j], rows[i]) })
		} else {
			sort.SliceStable(rows, func(i, j int) bool { return asc(rows[i], rows[j]) })
		}
	}

	// Table: 1 px frame around header and rows, underlined header, thin
	// column separators (D 2026-12-06 round 7). Every column sorts. The
	// process column grows so the table fills the window (round 8
	// item 1); the boundaries drag (item 4); address cells wrap onto
	// multiple lines and rows grow to fit (item 3).
	widths := a.colWidthsOf(portCols)
	seps := colSepX(widths)
	tableFrame(c, func() {
		ui.Row(c).Height(26).Padding(0, 8).Background(colSurface2).Draw(headerDraw()).Children(func() {
			for i := range portCols {
				w := float32(0)
				if !portCols[i].grow {
					w = widths[i]
				}
				sortHeader(c, &a.portSort, tr(portLabels[i]), w, i)
				if i < len(portCols)-1 {
					a.colHandle(c, portCols, i)
				}
			}
		})
		for _, r := range rows {
			s := r.s
			ui.Row(c).Padding(3, 8).Draw(rowSepDraw(seps...)).Children(func() {
				ui.Text(c, fmt.Sprint(s.Port)).FontSize(fs(12)).Font("monospace").TextColor(colInk).Width(widths[0])
				colSpacer(c)
				ui.Text(c, s.Addr).FontSize(fs(11)).Font("monospace").
					TextColor(scopeCol[scopeIndex(s.Scope)]).Width(widths[1]).Wrap()
				colSpacer(c)
				ui.Text(c, tr(r.cat.name)).FontSize(fs(11)).TextColor(r.cat.col).Width(widths[2])
				colSpacer(c)
				ui.Text(c, r.proc).FontSize(fs(11)).Font("monospace").TextColor(colInk2).Grow(1).SingleLine()
			})
		}
	})
	if len(rows) == 0 {
		ui.Text(c, tr("noPorts")).FontSize(fs(11)).TextColor(colInk2).Padding(4, 8)
	}
	ui.Text(c, trf("total", len(rows))).FontSize(fs(11)).TextColor(colInk2).Padding(4, 8)
}
