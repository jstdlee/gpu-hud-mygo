//! hudcore — GPU HUD sampling engine behind a C ABI for Go (mygo ffi).
//! See ../../CONTRACT.md for the JSON schema and ABI.

mod demo;
mod nvml;
mod ports;
mod proc;
mod types;

use std::sync::Mutex;
use types::Snapshot;

pub const VERSION: &str = "0.1.0";

struct State {
    seq: u64,
    cpu: proc::Cpu,
    procs: proc::ProcSampler,
    nvml: Option<nvml::Nvml>,
    nvml_tried: bool,
    demo: bool,
}

fn state() -> &'static Mutex<State> {
    static STATE: OnceLock<Mutex<State>> = OnceLock::new();
    STATE.get_or_init(|| {
        Mutex::new(State {
            seq: 0,
            cpu: proc::Cpu::new(),
            procs: proc::ProcSampler::new(1000),
            nvml: None,
            nvml_tried: false,
            demo: std::env::var("HUDCORE_DEMO").map(|v| v == "1").unwrap_or(false),
        })
    })
}

use std::sync::OnceLock;

fn hostname() -> String {
    std::fs::read_to_string("/proc/sys/kernel/hostname")
        .map(|s| s.trim().to_string())
        .unwrap_or_else(|_| "localhost".into())
}

/// Take one sample. Demo mode when HUDCORE_DEMO=1 or no NVML available.
pub fn sample() -> Snapshot {
    let st = state();
    let mut st = st.lock().unwrap_or_else(|e| e.into_inner());
    st.seq += 1;
    if st.demo {
        return demo::demo(st.seq, hostname());
    }
    if !st.nvml_tried {
        st.nvml_tried = true;
        st.nvml = nvml::Nvml::try_load();
    }
    let mut s = Snapshot::new(st.seq, hostname());
    let (ru, rt, su, stotal) = proc::meminfo();
    s.ram_used = ru;
    s.ram_total = rt;
    s.swap_used = su;
    s.swap_total = stotal;
    s.cpu_util = st.cpu.sample();
    for (pid, name, pct, rss, ppid) in st.procs.sample() {
        s.sys_procs.push(types::SysProc { pid, ppid, name, cpu_pct: pct, rss, gpu_mem: 0 });
    }
    s.socks = ports::collect();
    s.addrs = ports::addrs();
    if let Some(nv) = st.nvml.as_ref() {
        nvml::fill(&mut s, nv);
    } else {
        // No NVML: fall back to demo so the UI always has something to draw.
        return demo::demo(st.seq, hostname());
    }
    s
}

// ---------------------------------------------------------------------------
// C ABI (CONTRACT.md). Go calls these via mygo ffi.
// ---------------------------------------------------------------------------

use std::ffi::{c_char, c_int, CString};

#[no_mangle]
pub extern "C" fn hudcore_version() -> *const c_char {
    static S: OnceLock<CString> = OnceLock::new();
    S.get_or_init(|| CString::new(format!("hudcore {}", VERSION)).unwrap())
        .as_ptr()
}

fn to_cjson(s: Snapshot) -> *mut c_char {
    match serde_json::to_string(&s) {
        Ok(j) => match CString::new(j) {
            Ok(c) => c.into_raw(),
            Err(_) => std::ptr::null_mut(),
        },
        Err(_) => std::ptr::null_mut(),
    }
}

#[no_mangle]
pub extern "C" fn hudcore_sample(want_sys_procs: c_int, want_ports: c_int) -> *mut c_char {
    let mut s = match std::panic::catch_unwind(sample) {
        Ok(s) => s,
        Err(_) => {
            let mut s = Snapshot::new(0, hostname());
            s.error = Some("sample panicked".into());
            s
        }
    };
    if want_sys_procs == 0 {
        s.sys_procs.clear();
    }
    if want_ports == 0 {
        s.socks.clear();
        s.addrs.clear();
    }
    to_cjson(s)
}

#[no_mangle]
pub extern "C" fn hudcore_free(p: *mut c_char) {
    if !p.is_null() {
        unsafe { drop(CString::from_raw(p)) };
    }
}

/// Stretch: build a snapshot from remote-host text (ssh-fetched files).
/// Minimal implementation for now: fills error field, returns JSON.
#[no_mangle]
pub extern "C" fn hudcore_parse_remote(
    _nvidia_smi_csv: *const c_char,
    _meminfo: *const c_char,
    _stat: *const c_char,
    _net_tcp: *const c_char,
    _net_udp: *const c_char,
    _ps_out: *const c_char,
    _ip_json: *const c_char,
) -> *mut c_char {
    let mut s = Snapshot::new(0, "remote".into());
    s.error = Some("hudcore_parse_remote: not implemented yet".into());
    to_cjson(s)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn demo_snapshot_is_valid_json() {
        std::env::set_var("HUDCORE_DEMO", "1");
        let s = sample();
        assert_eq!(s.seq, 1);
        assert_eq!(s.gpus.len(), 1);
        assert!(s.gpus[0].unified);
        assert!(!s.gpu_procs.is_empty());
        assert!(!s.socks.is_empty());
        let j = serde_json::to_string(&s).unwrap();
        assert!(j.contains("\"gpus\""));
    }

    #[test]
    fn version_string() {
        let p = hudcore_version();
        assert!(!p.is_null());
    }
}
