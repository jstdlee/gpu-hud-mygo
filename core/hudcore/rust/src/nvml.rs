//! NVML loaded at runtime with libloading. No build-time CUDA dependency.

use std::collections::HashMap;
use libloading::{Library, Symbol};

const SUCCESS: i32 = 0;
type Dev = u64; // nvmlDevice_t is a pointer-sized value

#[repr(C)]
#[derive(Default)]
pub struct Utilization { pub gpu: u32, pub memory: u32 }

#[repr(C)]
#[derive(Default)]
pub struct Memory { pub total: u64, pub free: u64, pub used: u64 }

#[repr(C)]
#[derive(Clone)]
pub struct ProcInfo {
    pub pid: u32,
    pub used_gpu_memory: u64,
    pub gpu_instance_id: u32,
    pub compute_instance_id: u32,
}

#[repr(C)]
pub struct ProcUtilSample {
    pub pid: u32,
    pub timestamp: u64,
    pub sm_util: u32,
    pub memory_util: u32,
}

pub struct Nvml {
    _lib: Library,
    pub name: Option<unsafe extern "C" fn(Dev, *mut i8, usize) -> i32>,
    pub util_rates: Option<unsafe extern "C" fn(Dev, *mut Utilization) -> i32>,
    pub mem_info: Option<unsafe extern "C" fn(Dev, *mut Memory) -> i32>,
    pub temp: Option<unsafe extern "C" fn(Dev, u32, *mut u32) -> i32>,
    pub power: Option<unsafe extern "C" fn(Dev, *mut u32) -> i32>,
    pub power_limit: Option<unsafe extern "C" fn(Dev, *mut u32) -> i32>,
    pub clock: Option<unsafe extern "C" fn(Dev, u32, *mut u32) -> i32>,
    pub handle: Option<unsafe extern "C" fn(u32, *mut Dev) -> i32>,
    pub compute_procs: Option<unsafe extern "C" fn(Dev, *mut u32, *mut ProcInfo) -> i32>,
    pub graphics_procs: Option<unsafe extern "C" fn(Dev, *mut u32, *mut ProcInfo) -> i32>,
    pub proc_util: Option<unsafe extern "C" fn(Dev, *mut ProcUtilSample, *mut u32, u64) -> i32>,
    pub count: u64,
    pub last_ts: HashMap<u64, u64>,
}

fn sym<T: Copy>(lib: &Library, names: &[&str]) -> Option<T> {
    for &n in names {
        if let Ok(s) = unsafe { lib.get::<T>(n.as_bytes()) } {
            return Some(unsafe { *s });
        }
    }
    None
}

impl Nvml {
    /// dlopen libnvidia-ml.so.1 and resolve symbols; None when unavailable.
    pub fn try_load() -> Option<Nvml> {
        unsafe {
            let lib = Library::new("libnvidia-ml.so.1")
                .or_else(|_| Library::new("libnvidia-ml.so"))
                .ok()?;
            let init: unsafe extern "C" fn() -> i32 =
                sym(&lib, &["nvmlInit_v2", "nvmlInit"])?;
            if unsafe { init() } != SUCCESS {
                return None;
            }
            let count_fn: unsafe extern "C" fn(*mut u32) -> i32 =
                sym(&lib, &["nvmlDeviceGetCount_v2", "nvmlDeviceGetCount"])?;
            let mut n = 0u32;
            if count_fn(&mut n) != SUCCESS {
                return None;
            }
            let name = sym::<unsafe extern "C" fn(Dev, *mut i8, usize) -> i32>(
                &lib, &["nvmlDeviceGetName"]);
            let util_rates = sym::<unsafe extern "C" fn(Dev, *mut Utilization) -> i32>(
                &lib, &["nvmlDeviceGetUtilizationRates"]);
            let mem_info = sym::<unsafe extern "C" fn(Dev, *mut Memory) -> i32>(
                &lib, &["nvmlDeviceGetMemoryInfo"]);
            let temp = sym::<unsafe extern "C" fn(Dev, u32, *mut u32) -> i32>(
                &lib, &["nvmlDeviceGetTemperature"]);
            let power = sym::<unsafe extern "C" fn(Dev, *mut u32) -> i32>(
                &lib, &["nvmlDeviceGetPowerUsage"]);
            let power_limit = sym::<unsafe extern "C" fn(Dev, *mut u32) -> i32>(
                &lib, &["nvmlDeviceGetEnforcedPowerLimit"]);
            let clock = sym::<unsafe extern "C" fn(Dev, u32, *mut u32) -> i32>(
                &lib, &["nvmlDeviceGetClockInfo"]);
            let handle = sym::<unsafe extern "C" fn(u32, *mut Dev) -> i32>(
                &lib, &["nvmlDeviceGetHandleByIndex_v2", "nvmlDeviceGetHandleByIndex"]);
            let compute_procs = sym::<unsafe extern "C" fn(Dev, *mut u32, *mut ProcInfo) -> i32>(
                &lib,
                &[
                    "nvmlDeviceGetComputeRunningProcesses_v3",
                    "nvmlDeviceGetComputeRunningProcesses_v2",
                ]);
            let graphics_procs = sym::<unsafe extern "C" fn(Dev, *mut u32, *mut ProcInfo) -> i32>(
                &lib,
                &[
                    "nvmlDeviceGetGraphicsRunningProcesses_v3",
                    "nvmlDeviceGetGraphicsRunningProcesses_v2",
                ]);
            let proc_util = sym::<unsafe extern "C" fn(Dev, *mut ProcUtilSample, *mut u32, u64) -> i32>(
                &lib, &["nvmlDeviceGetProcessUtilization"]);
            Some(Nvml {
                _lib: lib,
                name,
                util_rates,
                mem_info,
                temp,
                power,
                power_limit,
                clock,
                handle,
                compute_procs,
                graphics_procs,
                proc_util,
                count: n as u64,
                last_ts: HashMap::new(),
            })
        }
    }
}

use std::ffi::CStr;
use crate::types::{unknown_gpu, GpuProc, Snapshot};

/// Fill snapshot GPUs and GPU processes from NVML.
pub fn fill(snap: &mut Snapshot, nv: &Nvml) {
    let Some(handle_fn) = nv.handle else { return };
    for i in 0..nv.count {
        let mut dev: Dev = 0;
        if unsafe { handle_fn(i as u32, &mut dev) } != SUCCESS { continue; }
        let mut g = unknown_gpu();
        g.vendor = "NVIDIA".into();
        if let Some(f) = nv.name {
            let mut buf = [0u8; 96];
            if unsafe { f(dev, buf.as_mut_ptr() as *mut i8, 96) } == SUCCESS {
                g.name = unsafe { CStr::from_ptr(buf.as_ptr()).to_string_lossy().into_owned() };
            }
        }
        if let Some(f) = nv.util_rates {
            let mut u = Utilization::default();
            if unsafe { f(dev, &mut u) } == SUCCESS {
                g.util = u.gpu as i64;
                g.mem_util = u.memory as i64;
            }
        }
        let mut unified = false;
        match nv.mem_info {
            Some(f) => {
                let mut m = Memory::default();
                if unsafe { f(dev, &mut m) } == SUCCESS && m.total > 0 {
                    g.mem_used = m.used;
                    g.mem_total = m.total;
                } else {
                    unified = true;
                }
            }
            None => unified = true,
        }
        if let Some(f) = nv.temp {
            let mut v = 0u32;
            if unsafe { f(dev, 0, &mut v) } == SUCCESS { g.temp_c = v as i64; }
        }
        if let Some(f) = nv.power {
            let mut v = 0u32;
            if unsafe { f(dev, &mut v) } == SUCCESS { g.power_w = v as f64 / 1000.0; }
        }
        if let Some(f) = nv.power_limit {
            let mut v = 0u32;
            if unsafe { f(dev, &mut v) } == SUCCESS { g.power_limit_w = v as f64 / 1000.0; }
        }
        if let Some(f) = nv.clock {
            let mut v = 0u32;
            if unsafe { f(dev, 0, &mut v) } == SUCCESS { g.clock_mhz = v as i64; }
            if unsafe { f(dev, 2, &mut v) } == SUCCESS { g.mem_clock_mhz = v as i64; }
        }
        g.unified = unified;
        let mut procs = collect_procs(nv, dev, i as i64);
        if unified {
            let sum: u64 = procs.iter().map(|p| p.mem_bytes).sum();
            g.mem_used = sum;
            g.mem_total = snap.ram_total;
        }
        snap.gpus.push(g);
        snap.gpu_procs.append(&mut procs);
    }
}

const INSUFFICIENT: i32 = 4;

/// Compute + graphics processes merged by pid (same as the C++ baseline).
fn collect_procs(nv: &Nvml, dev: Dev, gpu: i64) -> Vec<GpuProc> {
    let mut by_pid: std::collections::BTreeMap<u32, GpuProc> = std::collections::BTreeMap::new();
    for f in [nv.compute_procs, nv.graphics_procs].into_iter().flatten() {
        let mut cnt = 64u32;
        let mut buf = vec![
            ProcInfo { pid: 0, used_gpu_memory: 0, gpu_instance_id: 0, compute_instance_id: 0 };
            64
        ];
        let r = unsafe { f(dev, &mut cnt, buf.as_mut_ptr()) };
        if r != SUCCESS && r != INSUFFICIENT { continue; }
        for k in 0..(cnt as usize).min(64) {
            let p = &buf[k];
            let e = by_pid.entry(p.pid).or_insert(GpuProc {
                pid: p.pid, ppid: -1, gpu, name: String::new(),
                mem_bytes: 0, sm_util: 0, cpu_pct: 0.0,
            });
            if p.used_gpu_memory != u64::MAX {
                e.mem_bytes = e.mem_bytes.max(p.used_gpu_memory);
            }
        }
    }
    let mut out: Vec<GpuProc> = by_pid.into_values().collect();
    for p in out.iter_mut() {
        p.name = std::fs::read_to_string(format!("/proc/{}/comm", p.pid))
            .map(|s| s.trim().to_string())
            .unwrap_or_else(|_| format!("pid{}", p.pid));
        p.ppid = crate::proc::ppid_of(p.pid);
    }
    out
}
