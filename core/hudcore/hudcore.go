// Package hudcore binds the Rust hudcore crate (libhudcore.so) with the
// mygo ffi package, decoding its JSON snapshots into Go structs.
//
// Load loads and binds the library; Sample and Version need it first.
// The library is found by the ffi package: $MYGO_NATIVE_HUDCORE, the
// executable's directory, then .mygo/native/<goos>-<goarch>/.
package hudcore

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"unsafe"

	"github.com/egoist/mygo/ffi"
)

//go:embed mygo-plugin.json
var manifest []byte

var lib = ffi.New("hudcore", manifest)

// fns are the crate's C ABI functions, bound by name.
var fns struct {
	Version func() string                         `ffi:"hudcore_version"`
	Sample  func(sys, ports int32) unsafe.Pointer `ffi:"hudcore_sample"`
	Free    func(p unsafe.Pointer)                `ffi:"hudcore_free"`
}

// Load loads libhudcore and binds its functions. Calling it more often is
// cheap and safe from any goroutine.
func Load() error { return lib.Bind(&fns) }

// A GPU as reported by the crate; -1 fields are unknown.
type Gpu struct {
	Vendor      string  `json:"vendor"`
	Name        string  `json:"name"`
	Util        int64   `json:"util"`
	MemUtil     int64   `json:"mem_util"`
	MemUsed     uint64  `json:"mem_used"`
	MemTotal    uint64  `json:"mem_total"`
	Unified     bool    `json:"unified"`
	TempC       int64   `json:"temp_c"`
	PowerW      float64 `json:"power_w"`
	PowerLimitW float64 `json:"power_limit_w"`
	ClockMHz    int64   `json:"clock_mhz"`
	MemClockMHz int64   `json:"mem_clock_mhz"`
	FanPct      int64   `json:"fan_pct"`
}

// A process using the GPU.
type GpuProc struct {
	Pid      uint32  `json:"pid"`
	Ppid     int64   `json:"ppid"` // parent pid; -1 unknown
	Gpu      int64   `json:"gpu"`
	Name     string  `json:"name"`
	MemBytes uint64  `json:"mem_bytes"`
	SmUtil   int64   `json:"sm_util"`
	CpuPct   float64 `json:"cpu_pct"`
}

// A system process, only filled when wanted.
type SysProc struct {
	Pid    uint32  `json:"pid"`
	Ppid   int64   `json:"ppid"` // parent pid; -1 unknown
	Name   string  `json:"name"`
	CpuPct float64 `json:"cpu_pct"`
	Rss    uint64  `json:"rss"`
	GpuMem uint64  `json:"gpu_mem"`
}

// A listening (tcp) or bound (udp) socket.
type Sock struct {
	Port  uint32 `json:"port"`
	Proto string `json:"proto"` // tcp | udp
	Addr  string `json:"addr"`
	Scope string `json:"scope"` // local | lan | all | other
	Pid   uint32 `json:"pid"`
}

// An interface address.
type Addr struct {
	Iface  string `json:"iface"`
	Addr   string `json:"addr"`
	Prefix uint32 `json:"prefix"`
}

// Snapshot is one machine reading; all fields always present.
type Snapshot struct {
	Seq       uint64    `json:"seq"`
	Error     *string   `json:"error"`
	Hostname  string    `json:"hostname"`
	Gpus      []Gpu     `json:"gpus"`
	CpuUtil   float64   `json:"cpu_util"`
	RamUsed   uint64    `json:"ram_used"`
	RamTotal  uint64    `json:"ram_total"`
	SwapUsed  uint64    `json:"swap_used"`
	SwapTotal uint64    `json:"swap_total"`
	GpuProcs  []GpuProc `json:"gpu_procs"`
	SysProcs  []SysProc `json:"sys_procs"`
	Socks     []Sock    `json:"socks"`
	Addrs     []Addr    `json:"addrs"`
}

// Sample takes one synchronous reading from the crate. The first reading
// of a boot reports CpuUtil -1 while the crate warms its delta baseline.
func Sample(wantSysProcs, wantPorts bool) (*Snapshot, error) {
	if err := lib.Bind(&fns); err != nil {
		return nil, err
	}
	var a, b int32
	if wantSysProcs {
		a = 1
	}
	if wantPorts {
		b = 1
	}
	p := fns.Sample(a, b)
	if p == nil {
		return nil, errors.New("hudcore: sample returned null")
	}
	defer fns.Free(p)
	var s Snapshot
	if err := json.Unmarshal([]byte(ffi.GoString(p)), &s); err != nil {
		return nil, fmt.Errorf("hudcore: decode snapshot: %w", err)
	}
	return &s, nil
}

// Version returns the crate's version string, e.g. "hudcore 0.1.0".
func Version() string {
	if err := lib.Bind(&fns); err != nil {
		return "hudcore: " + err.Error()
	}
	return fns.Version()
}
