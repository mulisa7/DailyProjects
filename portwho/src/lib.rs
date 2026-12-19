//! Parsing and lookup logic for portwho. Reads a /proc-style tree so tests can use a fake one.
use std::collections::HashMap;
use std::fs;
use std::path::Path;

#[derive(Debug, Clone, PartialEq)]
pub struct Socket {
    pub proto: &'static str,
    pub addr: String,
    pub port: u16,
    pub inode: u64,
}

#[derive(Debug, Clone, PartialEq)]
pub struct Owner {
    pub pid: u32,
    pub name: String,
    pub cmdline: String,
    pub cwd: String,
}

#[derive(Debug, Clone, PartialEq)]
pub struct Entry {
    pub socket: Socket,
    pub owners: Vec<Owner>,
}

fn hex_ipv4(s: &str) -> Option<String> {
    if s.len() != 8 {
        return None;
    }
    let v = u32::from_str_radix(s, 16).ok()?;
    // /proc prints the address as a little-endian u32 on little-endian hosts.
    let b = v.to_le_bytes();
    Some(format!("{}.{}.{}.{}", b[0], b[1], b[2], b[3]))
}

fn hex_ipv6(s: &str) -> Option<String> {
    if s.len() != 32 {
        return None;
    }
    let mut bytes = [0u8; 16];
    for w in 0..4 {
        let word = u32::from_str_radix(&s[w * 8..w * 8 + 8], 16).ok()?;
        bytes[w * 4..w * 4 + 4].copy_from_slice(&word.to_le_bytes());
    }
    let mut groups = [0u16; 8];
    for i in 0..8 {
        groups[i] = ((bytes[i * 2] as u16) << 8) | bytes[i * 2 + 1] as u16;
    }
    if groups.iter().all(|g| *g == 0) {
        return Some("::".into());
    }
    if groups[..5].iter().all(|g| *g == 0) && groups[5] == 0xffff {
        return Some(format!("{}.{}.{}.{}", bytes[12], bytes[13], bytes[14], bytes[15]));
    }
    if groups[..7].iter().all(|g| *g == 0) && groups[7] == 1 {
        return Some("::1".into());
    }
    Some(groups.iter().map(|g| format!("{:x}", g)).collect::<Vec<_>>().join(":"))
}

/// Parse one /proc/net/{tcp,tcp6,udp,udp6} file. For TCP only LISTEN (0A) rows are kept;
/// for UDP only bound sockets with no peer. Malformed rows are skipped and counted.
pub fn parse_net(text: &str, proto: &'static str, v6: bool) -> (Vec<Socket>, usize) {
    let mut out = Vec::new();
    let mut bad = 0;
    for (i, line) in text.lines().enumerate() {
        if i == 0 || line.trim().is_empty() {
            continue;
        }
        let f: Vec<&str> = line.split_whitespace().collect();
        if f.len() < 10 {
            bad += 1;
            continue;
        }
        let (local, remote, state) = (f[1], f[2], f[3]);
        let Some((a, p)) = local.split_once(':') else { bad += 1; continue };
        let addr = if v6 { hex_ipv6(a) } else { hex_ipv4(a) };
        let (Some(addr), Ok(port), Ok(inode)) =
            (addr, u16::from_str_radix(p, 16), f[9].parse::<u64>())
        else {
            bad += 1;
            continue;
        };
        let keep = if proto == "tcp" {
            state == "0A"
        } else {
            remote.starts_with("00000000:0000") || remote.starts_with("00000000000000000000000000000000:0000")
        };
        if keep {
            out.push(Socket { proto, addr, port, inode });
        }
    }
    (out, bad)
}

fn read_trim(p: &Path) -> String {
    fs::read(p)
        .map(|b| String::from_utf8_lossy(&b).trim_end_matches('\0').trim().to_string())
        .unwrap_or_default()
}

/// Map socket inode -> owners by scanning <root>/<pid>/fd. Unreadable processes are skipped.
pub fn owners_by_inode(root: &Path) -> HashMap<u64, Vec<Owner>> {
    let mut map: HashMap<u64, Vec<Owner>> = HashMap::new();
    let Ok(rd) = fs::read_dir(root) else { return map };
    let mut pids: Vec<u32> = rd
        .flatten()
        .filter_map(|e| e.file_name().to_str().and_then(|s| s.parse().ok()))
        .collect();
    pids.sort();
    for pid in pids {
        let dir = root.join(pid.to_string());
        let Ok(fds) = fs::read_dir(dir.join("fd")) else { continue };
        let mut inodes = Vec::new();
        for fd in fds.flatten() {
            if let Ok(t) = fs::read_link(fd.path()) {
                let t = t.to_string_lossy().to_string();
                if let Some(n) = t.strip_prefix("socket:[").and_then(|x| x.strip_suffix(']')) {
                    if let Ok(n) = n.parse::<u64>() {
                        inodes.push(n);
                    }
                }
            }
        }
        if inodes.is_empty() {
            continue;
        }
        let cmd = read_trim(&dir.join("cmdline")).replace('\0', " ");
        let cmd = fs::read(dir.join("cmdline"))
            .map(|b| String::from_utf8_lossy(&b).split('\0').filter(|s| !s.is_empty()).collect::<Vec<_>>().join(" "))
            .unwrap_or(cmd);
        let owner = Owner {
            pid,
            name: read_trim(&dir.join("comm")),
            cmdline: cmd,
            cwd: fs::read_link(dir.join("cwd")).map(|p| p.to_string_lossy().to_string()).unwrap_or_default(),
        };
        inodes.sort();
        inodes.dedup();
        for n in inodes {
            map.entry(n).or_default().push(owner.clone());
        }
    }
    map
}

/// Collect all listening sockets under `root` joined with their owners, sorted by port.
/// Returns entries and the number of malformed rows skipped.
pub fn collect(root: &Path) -> Result<(Vec<Entry>, usize), String> {
    let net = root.join("net");
    if !net.is_dir() {
        return Err(format!("{} not found; portwho needs a Linux /proc", net.display()));
    }
    let mut socks = Vec::new();
    let mut bad = 0;
    for (file, proto, v6) in [("tcp", "tcp", false), ("tcp6", "tcp", true), ("udp", "udp", false), ("udp6", "udp", true)] {
        if let Ok(t) = fs::read(net.join(file)) {
            let (s, b) = parse_net(&String::from_utf8_lossy(&t), proto, v6);
            socks.extend(s);
            bad += b;
        }
    }
    let owners = owners_by_inode(root);
    let mut entries: Vec<Entry> = socks
        .into_iter()
        .map(|s| {
            let o = owners.get(&s.inode).cloned().unwrap_or_default();
            Entry { socket: s, owners: o }
        })
        .collect();
    entries.sort_by(|a, b| (a.socket.port, a.socket.proto, &a.socket.addr).cmp(&(b.socket.port, b.socket.proto, &b.socket.addr)));
    Ok((entries, bad))
}

pub fn parse_port(s: &str) -> Result<u16, String> {
    match s.trim().parse::<u32>() {
        Ok(n) if (1..=65535).contains(&n) => Ok(n as u16),
        Ok(_) => Err(format!("port out of range (1-65535): {}", s)),
        Err(_) => Err(format!("not a port number: {:?}", s)),
    }
}

fn json_str(s: &str) -> String {
    let mut o = String::from("\"");
    for c in s.chars() {
        match c {
            '"' => o.push_str("\\\""),
            '\\' => o.push_str("\\\\"),
            '\n' => o.push_str("\\n"),
            '\t' => o.push_str("\\t"),
            c if (c as u32) < 0x20 => o.push_str(&format!("\\u{:04x}", c as u32)),
            c => o.push(c),
        }
    }
    o.push('"');
    o
}

pub fn render_json(entries: &[Entry]) -> String {
    let items: Vec<String> = entries
        .iter()
        .map(|e| {
            let owners: Vec<String> = e
                .owners
                .iter()
                .map(|o| {
                    format!(
                        "{{\"pid\":{},\"name\":{},\"cmdline\":{},\"cwd\":{}}}",
                        o.pid, json_str(&o.name), json_str(&o.cmdline), json_str(&o.cwd)
                    )
                })
                .collect();
            format!(
                "{{\"proto\":\"{}\",\"addr\":{},\"port\":{},\"owners\":[{}]}}",
                e.socket.proto, json_str(&e.socket.addr), e.socket.port, owners.join(",")
            )
        })
        .collect();
    format!("[{}]", items.join(","))
}

pub fn render_table(entries: &[Entry], long: bool) -> String {
    let mut s = String::new();
    s.push_str(&format!("{:<6} {:<5} {:<24} {:<7} {:<16} {}\n", "PORT", "PROTO", "ADDRESS", "PID", "PROCESS", if long { "COMMAND / FOLDER" } else { "FOLDER" }));
    for e in entries {
        let (pid, name, cwd, cmd) = match e.owners.first() {
            Some(o) => (o.pid.to_string(), o.name.clone(), o.cwd.clone(), o.cmdline.clone()),
            None => ("-".into(), "(not visible)".into(), String::new(), String::new()),
        };
        let extra = if long && !cmd.is_empty() { format!("{}  [{}]", cmd, cwd) } else { cwd };
        s.push_str(&format!("{:<6} {:<5} {:<24} {:<7} {:<16} {}\n", e.socket.port, e.socket.proto, e.socket.addr, pid, name, extra));
    }
    s
}

/// Warn about rows whose owner could not be read (usually another user's process).
pub fn hidden_count(entries: &[Entry]) -> usize {
    entries.iter().filter(|e| e.owners.is_empty()).count()
}
