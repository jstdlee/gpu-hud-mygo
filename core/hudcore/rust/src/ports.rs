//! Listening TCP / bound UDP sockets from /proc/net/*, with inode→pid map.

use std::collections::HashMap;

use crate::proc::read_file;
use crate::types::Sock;

fn hex4_to_ip(h: &str) -> Option<String> {
    // Little-endian 8 hex chars, as in /proc/net/tcp.
    if h.len() != 8 { return None; }
    let b = u32::from_str_radix(h, 16).ok()?;
    Some(format!("{}.{}.{}.{}", b & 0xff, (b >> 8) & 0xff, (b >> 16) & 0xff, (b >> 24) & 0xff))
}

fn hex16_to_ip6(h: &str) -> Option<String> {
    if h.len() != 32 { return None; }
    let mut words = [0u16; 4];
    for i in 0..4 {
        words[i] = u16::from_str_radix(&h[i * 8..i * 8 + 8], 16).ok()?;
    }
    Some(format!(
        "{:04x}:{:04x}:{:04x}:{:04x}:{:04x}:{:04x}:{:04x}:{:04x}",
        words[0].swap_bytes(), words[1].swap_bytes(), words[2].swap_bytes(), words[3].swap_bytes(),
        words[0], words[1], words[2], words[3]
    ))
}

/// local | lan | all | other — same buckets as the C++ baseline.
pub fn scope(ip: &str) -> &'static str {
    if ip == "0.0.0.0" || ip == "::" { return "all"; }
    if ip.starts_with("127.") || ip == "::1" { return "local"; }
    if ip.starts_with("10.") || ip.starts_with("192.168.") { return "lan"; }
    if ip.starts_with("172.") {
        // 172.16.0.0/12
        if let Some(second) = ip.split('.').nth(1).and_then(|s| s.parse::<u32>().ok()) {
            if (16..=31).contains(&second) { return "lan"; }
        }
    }
    "other"
}

/// inode → pid map by scanning /proc/*/fd once.
fn inode_pid_map() -> HashMap<u64, u32> {
    let mut m = HashMap::new();
    let Ok(entries) = std::fs::read_dir("/proc") else { return m };
    for e in entries.flatten() {
        let Ok(pid) = e.file_name().to_string_lossy().parse::<u32>() else { continue };
        let fd_dir = format!("/proc/{}/fd", pid);
        let Ok(fds) = std::fs::read_dir(&fd_dir) else { continue };
        for fd in fds.flatten() {
            if let Ok(link) = std::fs::read_link(fd.path()) {
                let s = link.to_string_lossy().to_string();
                if let Some(inode) = s.strip_prefix("socket:[") {
                    if let Some(inode) = inode.strip_suffix(']') {
                        if let Ok(i) = inode.parse::<u64>() {
                            m.entry(i).or_insert(pid);
                        }
                    }
                }
            }
        }
    }
    m
}

fn parse_table(path: &str, proto: &str, v6: bool, out: &mut Vec<(Sock, u64)>) {
    let Ok(body) = std::fs::read_to_string(path) else { return };
    for line in body.lines().skip(1) {
        let f: Vec<&str> = line.split_whitespace().collect();
        if f.len() < 10 { continue; }
        // state: 0A = TCP LISTEN; for UDP include bound sockets (state 07 or any).
        let state = u32::from_str_radix(f[3], 16).unwrap_or(0);
        if proto == "tcp" && state != 0x0A { continue; }
        let local = f[1];
        let (ip_hex, port_hex) = match local.rsplit_once(':') {
            Some(x) => x,
            None => continue,
        };
        let port = u32::from_str_radix(port_hex, 16).unwrap_or(0);
        let ip = if v6 { hex16_to_ip6(ip_hex) } else { hex4_to_ip(ip_hex) };
        let Some(ip) = ip else { continue };
        let inode: u64 = f[9].parse().unwrap_or(0);
        let sc = scope(&ip).to_string();
        out.push((
            Sock {
                port,
                proto: proto.to_string(),
                addr: ip,
                scope: sc,
                pid: 0,
            },
            inode,
        ));
    }
}

/// All listening/bound sockets, deduped by (proto, port, addr), pid resolved.
pub fn collect() -> Vec<Sock> {
    let mut raw: Vec<(Sock, u64)> = Vec::new();
    parse_table("/proc/net/tcp", "tcp", false, &mut raw);
    parse_table("/proc/net/tcp6", "tcp", true, &mut raw);
    parse_table("/proc/net/udp", "udp", false, &mut raw);
    parse_table("/proc/net/udp6", "udp", true, &mut raw);
    let pids = inode_pid_map();
    let mut seen = std::collections::HashSet::new();
    let mut out = Vec::new();
    for (mut s, inode) in raw {
        if !seen.insert((s.proto.clone(), s.port, s.addr.clone())) {
            continue;
        }
        s.pid = pids.get(&inode).copied().unwrap_or(0);
        out.push(s);
    }
    out.sort_by_key(|s| (s.port, s.proto.clone()));
    out
}

use crate::types::Addr;

/// Interface IPv4/IPv6 addresses via getifaddrs.
pub fn addrs() -> Vec<Addr> {
    let mut out = Vec::new();
    unsafe {
        let mut head: *mut libc::ifaddrs = std::ptr::null_mut();
        if libc::getifaddrs(&mut head) != 0 {
            return out;
        }
        let mut cur = head;
        while !cur.is_null() {
            let ifa = &*cur;
            cur = ifa.ifa_next;
            let name = std::ffi::CStr::from_ptr(ifa.ifa_name).to_string_lossy().to_string();
            if ifa.ifa_addr.is_null() {
                continue;
            }
            let sa = ifa.ifa_addr;
            let family = (*sa).sa_family as i32;
            if family == libc::AF_INET {
                let sin = sa as *const libc::sockaddr_in;
                let ip = u32::from_be((*sin).sin_addr.s_addr);
                out.push(Addr {
                    iface: name.clone(),
                    addr: format!("{}.{}.{}.{}", ip & 0xff, (ip >> 8) & 0xff, (ip >> 16) & 0xff, (ip >> 24) & 0xff),
                    prefix: 0,
                });
            }
        }
        libc::freeifaddrs(head);
    }
    out
}
