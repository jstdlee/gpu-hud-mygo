//! /proc-based sampling: CPU util, RAM/swap, per-process CPU%/RSS.
//! Same semantics as the C++ baseline: top-style deltas.

use std::fs;

pub fn read_file(p: &str) -> String {
    fs::read_to_string(p).unwrap_or_default()
}

/// Whole-system CPU utilization in % from two /proc/stat snapshots.
pub struct Cpu {
    prev_total: u64,
    prev_idle: u64,
}

impl Cpu {
    pub fn new() -> Cpu {
        Cpu { prev_total: 0, prev_idle: 0 }
    }

    fn snap() -> (u64, u64) {
        for line in read_file("/proc/stat").lines() {
            if let Some(rest) = line.strip_prefix("cpu ") {
                let f: Vec<u64> = rest.split_whitespace().filter_map(|x| x.parse().ok()).collect();
                if f.len() >= 5 {
                    let idle = f[3] + f.get(4).copied().unwrap_or(0);
                    let total: u64 = f.iter().sum();
                    return (total, idle);
                }
            }
        }
        (0, 0)
    }

    pub fn sample(&mut self) -> f64 {
        let (total, idle) = Cpu::snap();
        let dt = total.saturating_sub(self.prev_total);
        let di = idle.saturating_sub(self.prev_idle);
        self.prev_total = total;
        self.prev_idle = idle;
        if dt == 0 { 0.0 } else { (dt - di) as f64 * 100.0 / dt as f64 }
    }
}

/// RAM and swap from /proc/meminfo (values in kB).
pub fn meminfo() -> (u64, u64, u64, u64) {
    let mut total = 0u64;
    let mut free = 0u64;
    let mut avail = 0u64;
    let mut swap_total = 0u64;
    let mut swap_free = 0u64;
    for line in read_file("/proc/meminfo").lines() {
        let mut it = line.split_whitespace();
        match it.next() {
            Some("MemTotal:") => total = it.next().and_then(|v| v.parse().ok()).unwrap_or(0),
            Some("MemFree:") => free = it.next().and_then(|v| v.parse().ok()).unwrap_or(0),
            Some("MemAvailable:") => avail = it.next().and_then(|v| v.parse().ok()).unwrap_or(0),
            Some("SwapTotal:") => swap_total = it.next().and_then(|v| v.parse().ok()).unwrap_or(0),
            Some("SwapFree:") => swap_free = it.next().and_then(|v| v.parse().ok()).unwrap_or(0),
            _ => {}
        }
    }
    let used = total.saturating_sub(if avail > 0 { avail } else { free });
    (used * 1024, total * 1024, swap_total.saturating_sub(swap_free) * 1024, swap_total * 1024)
}

/// Parent pid of one process from /proc/<pid>/stat; -1 when unreadable.
pub fn ppid_of(pid: u32) -> i64 {
    let stat = read_file(&format!("/proc/{}/stat", pid));
    let close = match (stat.find('('), stat.rfind(')')) {
        (Some(a), Some(b)) if b > a => b,
        _ => return -1,
    };
    stat[close + 1..].split_whitespace().nth(1).and_then(|s| s.parse().ok()).unwrap_or(-1)
}

pub fn now_ms() -> u64 {
    std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .map(|d| d.as_millis() as u64)
        .unwrap_or(0)
}

/// Per-process CPU% and RSS, top-style delta over consecutive samples.
pub struct ProcSampler {
    prev: std::collections::HashMap<u32, u64>,
    interval_ms: u64,
}

impl ProcSampler {
    pub fn new(interval_ms: u64) -> ProcSampler {
        ProcSampler { prev: std::collections::HashMap::new(), interval_ms }
    }

    /// (pid, name, cpu_pct, rss_bytes, ppid) sorted by cpu_pct desc.
    pub fn sample(&mut self) -> Vec<(u32, String, f64, u64, i64)> {
        let mut cur = std::collections::HashMap::new();
        let mut out = Vec::new();
        let Ok(entries) = std::fs::read_dir("/proc") else { return out };
        for e in entries.flatten() {
            let Ok(pid) = e.file_name().to_string_lossy().parse::<u32>() else { continue };
            let stat = read_file(&format!("/proc/{}/stat", pid));
            let (comm, rest) = match (stat.find('('), stat.rfind(')')) {
                (Some(a), Some(b)) if b > a => (stat[a + 1..b].to_string(), &stat[b + 1..]),
                _ => continue,
            };
            let f: Vec<&str> = rest.split_whitespace().collect();
            if f.len() < 22 { continue; }
            // After "pid (comm)": f[0] = state, f[1] = ppid, ...
            let ppid: i64 = f[1].parse().unwrap_or(-1);
            let utime: u64 = f[10].parse().unwrap_or(0);
            let stime: u64 = f[11].parse().unwrap_or(0);
            let rss = f[21].parse::<u64>().unwrap_or(0) * 4096;
            let j = utime + stime;
            cur.insert(pid, j);
            let pct = match self.prev.get(&pid) {
                Some(&pj) => {
                    let dj = j.saturating_sub(pj) as f64;
                    let wall = self.interval_ms as f64 / 1000.0;
                    if wall <= 0.0 { 0.0 } else { dj / 100.0 / wall * 100.0 }
                }
                None => 0.0,
            };
            out.push((pid, comm, pct, rss, ppid));
        }
        self.prev = cur;
        out.sort_by(|a, b| b.2.partial_cmp(&a.2).unwrap_or(std::cmp::Ordering::Equal));
        out.truncate(64);
        out
    }
}
