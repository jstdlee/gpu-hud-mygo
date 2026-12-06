//! Snapshot data types, serialized to the JSON schema of CONTRACT.md.
//! All fields always present; -1 / "" mean "unknown".

use serde::Serialize;

#[derive(Serialize, Default)]
pub struct Gpu {
    pub vendor: String,
    pub name: String,
    pub util: i64,
    pub mem_util: i64,
    pub mem_used: u64,
    pub mem_total: u64,
    pub unified: bool,
    pub temp_c: i64,
    pub power_w: f64,
    pub power_limit_w: f64,
    pub clock_mhz: i64,
    pub mem_clock_mhz: i64,
    pub fan_pct: i64,
}

#[derive(Serialize)]
pub struct GpuProc {
    pub pid: u32,
    pub ppid: i64, // parent pid from /proc/<pid>/stat; -1 when unknown
    pub gpu: i64,
    pub name: String,
    pub mem_bytes: u64,
    pub sm_util: i64,
    pub cpu_pct: f64,
}

#[derive(Serialize)]
pub struct SysProc {
    pub pid: u32,
    pub ppid: i64, // parent pid from /proc/<pid>/stat; -1 when unknown
    pub name: String,
    pub cpu_pct: f64,
    pub rss: u64,
    pub gpu_mem: u64,
}

#[derive(Serialize)]
pub struct Sock {
    pub port: u32,
    pub proto: String, // "tcp" | "udp"
    pub addr: String,
    pub scope: String, // local | lan | all | other
    pub pid: u32,
}

#[derive(Serialize)]
pub struct Addr {
    pub iface: String,
    pub addr: String,
    pub prefix: u32,
}

#[derive(Serialize, Default)]
pub struct Snapshot {
    pub seq: u64,
    pub error: Option<String>,
    pub hostname: String,
    pub gpus: Vec<Gpu>,
    pub cpu_util: f64,
    pub ram_used: u64,
    pub ram_total: u64,
    pub swap_used: u64,
    pub swap_total: u64,
    pub gpu_procs: Vec<GpuProc>,
    pub sys_procs: Vec<SysProc>,
    pub socks: Vec<Sock>,
    pub addrs: Vec<Addr>,
}

impl Snapshot {
    pub fn new(seq: u64, hostname: String) -> Self {
        Snapshot {
            seq,
            hostname,
            ..Default::default()
        }
    }
}

/// -1-style unknown defaults for Gpu.
pub fn unknown_gpu() -> Gpu {
    Gpu {
        util: -1,
        mem_util: -1,
        temp_c: -1,
        power_w: -1.0,
        power_limit_w: -1.0,
        clock_mhz: -1,
        mem_clock_mhz: -1,
        fan_pct: -1,
        ..Default::default()
    }
}
