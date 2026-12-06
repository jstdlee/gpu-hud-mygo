//! Synthetic snapshot for environments without NVML (containers, CI).

use crate::types::{unknown_gpu, Addr, Gpu, GpuProc, Sock, SysProc};

fn lcg(seed: u64) -> u64 {
    seed.wrapping_mul(6364136223846793005).wrapping_add(1442695040888963407)
}

fn frac(seed: u64) -> f64 {
    (lcg(seed) >> 33) as f64 / (u32::MAX as f64)
}

const GPU_PROCS: &[(&str, u64)] = &[
    ("ollama", 6_800), ("vllm", 12_400), ("python3", 3_200),
    ("comfyui", 9_600), ("sglang", 15_300), ("node", 820),
    ("triton", 2_900), ("llama_cpp", 8_900),
];

const SOCKS: &[(u32, &str, &str, &str)] = &[
    (11434, "tcp", "127.0.0.1", "local"), (8188, "tcp", "0.0.0.0", "all"),
    (3000, "tcp", "0.0.0.0", "all"), (9090, "tcp", "127.0.0.1", "local"),
    (8889, "tcp", "192.168.100.10", "lan"), (8887, "tcp", "192.168.100.10", "lan"),
    (3425, "tcp", "127.0.0.1", "local"), (5173, "tcp", "0.0.0.0", "all"),
    (5353, "udp", "0.0.0.0", "all"), (1234, "tcp", "127.0.0.1", "local"),
];

/// Build one synthetic snapshot. seq drives the drift.
pub fn demo(seq: u64, hostname: String) -> crate::types::Snapshot {
    let mut s = crate::types::Snapshot::new(seq, hostname);
    let mut g = unknown_gpu();
    g.vendor = "NVIDIA".into();
    g.name = "NVIDIA GB10".into();
    g.util = (10.0 + frac(seq * 7) * 60.0) as i64;
    g.mem_util = (20.0 + frac(seq * 13) * 40.0) as i64;
    g.unified = true;
    g.temp_c = (45.0 + frac(seq * 3) * 25.0) as i64;
    g.power_w = 20.0 + frac(seq * 5) * 60.0;
    g.power_limit_w = 120.0;
    g.clock_mhz = (900.0 + frac(seq * 11) * 800.0) as i64;
    g.mem_clock_mhz = 2_000;
    g.fan_pct = (30.0 + frac(seq * 17) * 40.0) as i64;
    s.gpus.push(g);

    s.cpu_util = 5.0 + frac(seq * 19) * 70.0;
    s.ram_total = 115_000_000_000;
    s.ram_used = ((0.3 + frac(seq * 23) * 0.3) * s.ram_total as f64) as u64;
    s.swap_total = 8_000_000_000;
    s.swap_used = s.swap_total / 4;

    let mut proc_sum = 0u64;
    for (i, (name, base_mb)) in GPU_PROCS.iter().enumerate() {
        let mem = (base_mb * 1_000_000) as f64 * (0.8 + frac(seq * 29 + i as u64) * 0.4);
        proc_sum += mem as u64;
        s.gpu_procs.push(GpuProc {
            pid: 1000 + i as u32 * 137,
            // Binary-tree shape so demo mode shows a real tree: process
            // i's parent is process (i-1)/2, the root hangs off init.
            ppid: if i == 0 { 1 } else { 1000 + ((i - 1) / 2) as u32 * 137 } as i64,
            gpu: 0,
            name: name.to_string(),
            mem_bytes: mem as u64,
            sm_util: (frac(seq * 31 + i as u64) * 90.0) as i64,
            cpu_pct: frac(seq * 37 + i as u64) * 40.0,
        });
    }
    if let Some(g) = s.gpus.first_mut() {
        g.mem_used = proc_sum;
        g.mem_total = s.ram_total;
    }

    let sys_names = ["chrome", "firefox", "code", "docker", "containerd",
        "nginx", "postgres", "redis", "ssh", "systemd", "alma", "node"];
    for (i, name) in sys_names.iter().enumerate() {
        s.sys_procs.push(SysProc {
            pid: 2000 + i as u32 * 53,
            // Same binary-tree shape as the gpu procs above.
            ppid: if i == 0 { 1 } else { (2000 + ((i - 1) / 2) as u32 * 53) as i64 },
            name: name.to_string(),
            cpu_pct: frac(seq * 41 + i as u64) * 60.0,
            rss: (50.0 + frac(seq * 43 + i as u64) * 2000.0) as u64 * 1_000_000,
            gpu_mem: 0,
        });
    }
    for (i, (port, proto, addr, sc)) in SOCKS.iter().enumerate() {
        s.socks.push(Sock {
            port: *port,
            proto: proto.to_string(),
            addr: addr.to_string(),
            scope: sc.to_string(),
            pid: 3000 + i as u32 * 17,
        });
    }
    s.addrs.push(Addr { iface: "lo".into(), addr: "127.0.0.1".into(), prefix: 8 });
    s.addrs.push(Addr { iface: "wlan0".into(), addr: "192.168.100.10".into(), prefix: 24 });
    s
}
