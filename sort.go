package main

import (
	"sort"
	"strings"

	"hud/core/hudcore"
)

// colSort is one table's column-sort state, kept on the app so it
// survives host switching. dir: 0 default order (no arrow), 1 desc, 2 asc.
type colSort struct {
	col int // column index; -1 when dir is 0
	dir int
}

// cycle advances a click on column col: first click sorts desc, second
// asc, third returns to the table's default order.
func (s *colSort) cycle(col int) {
	if s.col != col || s.dir == 0 {
		*s = colSort{col: col, dir: 1}
		return
	}
	s.dir = (s.dir + 1) % 3
	if s.dir == 0 {
		s.col = -1
	}
}

func (s colSort) active() bool { return s.dir != 0 }

// arrow is the ↓/↑ marker appended to the active column's header.
func (s colSort) arrow() string {
	switch s.dir {
	case 1:
		return " ↓"
	case 2:
		return " ↑"
	}
	return ""
}

// is marks whether column col is the actively sorted one.
func (s colSort) is(col int) bool { return s.active() && s.col == col }

func lessName(a, b string) bool { return strings.ToLower(a) < strings.ToLower(b) }

// gpuAsc is the ascending comparator of column col on GPU processes:
// 0 name, 1 pid, 2 mem, 3 sm, 4 cpu.
func gpuAsc(col int, x, y hudcore.GpuProc) bool {
	switch col {
	case 0:
		return lessName(x.Name, y.Name)
	case 1:
		return x.Pid < y.Pid
	case 2:
		return x.MemBytes < y.MemBytes
	case 3:
		return x.SmUtil < y.SmUtil
	default:
		return x.CpuPct < y.CpuPct
	}
}

// sysAsc is the ascending comparator of column col on system processes:
// 0 name, 1 pid, 2 cpu, 3 mem.
func sysAsc(col int, x, y hudcore.SysProc) bool {
	switch col {
	case 0:
		return lessName(x.Name, y.Name)
	case 1:
		return x.Pid < y.Pid
	case 3:
		return x.Rss < y.Rss
	default:
		return x.CpuPct < y.CpuPct
	}
}

// sortGpuProcs applies colSort to a GPU process list; the default order
// (dir 0) is the core's own order: mem desc, then sm_util desc.
func sortGpuProcs(v []hudcore.GpuProc, s colSort) {
	if !s.active() {
		return
	}
	if s.dir == 1 { // desc
		sort.SliceStable(v, func(i, j int) bool { return gpuAsc(s.col, v[j], v[i]) })
	} else {
		sort.SliceStable(v, func(i, j int) bool { return gpuAsc(s.col, v[i], v[j]) })
	}
}

// sortSysProcs applies colSort to a system process list; the default
// order is the core's cpu_pct desc.
func sortSysProcs(v []hudcore.SysProc, s colSort) {
	if !s.active() {
		return
	}
	if s.dir == 1 {
		sort.SliceStable(v, func(i, j int) bool { return sysAsc(s.col, v[j], v[i]) })
	} else {
		sort.SliceStable(v, func(i, j int) bool { return sysAsc(s.col, v[i], v[j]) })
	}
}

// ---------------------------------------------------------------------------
// Process tree (Tree view of the process tabs): nodes are linked by ppid;
// orphans and processes whose parent is not in the list sit at the root.
// ---------------------------------------------------------------------------

// treeNode is one process in the tree; idx is its index in the source
// slice so the renderer can pull the row's fields.
type treeNode struct {
	pid  uint32
	idx  int
	kids []*treeNode
}

// buildTree links (pid, ppid) pairs into a forest. A node whose ppid is
// unknown, zero, itself, or missing from the list becomes a root; any
// node unreachable from the roots (a reparent race) also becomes a root.
func buildTree(ids, ppids []int64) []*treeNode {
	nodes := make(map[int64]*treeNode, len(ids))
	for i, id := range ids {
		nodes[id] = &treeNode{pid: uint32(id), idx: i}
	}
	var roots []*treeNode
	attached := make(map[int64]bool, len(ids))
	for i, id := range ids {
		n := nodes[id]
		if p, ok := nodes[ppids[i]]; ok && p != n {
			p.kids = append(p.kids, n)
			attached[id] = true
		}
	}
	seen := make(map[*treeNode]bool, len(ids))
	var mark func(n *treeNode)
	mark = func(n *treeNode) {
		if seen[n] {
			return
		}
		seen[n] = true
		for _, k := range n.kids {
			mark(k)
		}
	}
	for _, id := range ids {
		if !attached[id] {
			roots = append(roots, nodes[id])
			mark(nodes[id])
		}
	}
	// Safety: nodes left unreachable by a reparent-race cycle also
	// become roots so no process ever disappears from tree view.
	for _, id := range ids {
		if !seen[nodes[id]] {
			roots = append(roots, nodes[id])
			mark(nodes[id])
		}
	}
	return roots
}

// sortTreeKids sorts each level's siblings with asc (desc flips it),
// so a column sort in tree view orders nodes within their level.
func sortTreeKids(nodes []*treeNode, desc bool, less func(a, b *treeNode) bool) {
	if len(nodes) == 0 {
		return
	}
	cmp := less
	if desc {
		cmp = func(a, b *treeNode) bool { return less(b, a) }
	}
	sort.SliceStable(nodes, func(i, j int) bool { return cmp(nodes[i], nodes[j]) })
	for _, n := range nodes {
		sortTreeKids(n.kids, desc, less)
	}
}
