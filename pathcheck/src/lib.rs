//! Audit of a PATH string. Unix only: it relies on permission bits.

use std::collections::HashMap;
use std::fs;
use std::os::unix::fs::PermissionsExt;
use std::path::{Path, PathBuf};

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Severity {
    Warn,
    Note,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Kind {
    Empty,
    Relative,
    Missing,
    NotDir,
    Unreadable,
    Duplicate,
    WorldWritable,
    Shadowed,
}

impl Kind {
    pub fn label(self) -> &'static str {
        match self {
            Kind::Empty => "empty",
            Kind::Relative => "relative",
            Kind::Missing => "missing",
            Kind::NotDir => "not-a-directory",
            Kind::Unreadable => "unreadable",
            Kind::Duplicate => "duplicate",
            Kind::WorldWritable => "world-writable",
            Kind::Shadowed => "shadowed",
        }
    }
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Finding {
    pub severity: Severity,
    pub kind: Kind,
    /// 1-based position in PATH, 0 when the finding is about a command.
    pub index: usize,
    pub message: String,
}

/// Directories that normally hold the system's own commands.
const SYSTEM_DIRS: &[&str] = &["/bin", "/sbin", "/usr/bin", "/usr/sbin"];

pub fn split_path(path: &str) -> Vec<String> {
    if path.is_empty() {
        return Vec::new();
    }
    path.split(':').map(|s| s.to_string()).collect()
}

fn is_executable_file(p: &Path) -> bool {
    match fs::metadata(p) {
        Ok(m) => m.is_file() && m.permissions().mode() & 0o111 != 0,
        Err(_) => false,
    }
}

fn is_system_dir(entry: &str) -> bool {
    let trimmed = entry.trim_end_matches('/');
    SYSTEM_DIRS.contains(&trimmed)
}

/// Check the directory entries of a PATH string.
pub fn check_entries(path: &str) -> Vec<Finding> {
    let mut out = Vec::new();
    let entries = split_path(path);
    let mut seen: HashMap<PathBuf, usize> = HashMap::new();
    let mut first_system: Option<usize> = None;
    for (i, e) in entries.iter().enumerate() {
        if is_system_dir(e) && first_system.is_none() {
            first_system = Some(i + 1);
        }
    }
    for (i, entry) in entries.iter().enumerate() {
        let idx = i + 1;
        if entry.is_empty() {
            out.push(Finding {
                severity: Severity::Warn,
                kind: Kind::Empty,
                index: idx,
                message: "empty entry; the shell treats it as the current directory".into(),
            });
            continue;
        }
        if !entry.starts_with('/') {
            out.push(Finding {
                severity: Severity::Warn,
                kind: Kind::Relative,
                index: idx,
                message: format!("{entry:?} is relative, so it changes meaning with the current directory"),
            });
        }
        let meta = match fs::metadata(entry) {
            Ok(m) => m,
            Err(e) if e.kind() == std::io::ErrorKind::NotFound => {
                out.push(Finding {
                    severity: Severity::Warn,
                    kind: Kind::Missing,
                    index: idx,
                    message: format!("{entry} does not exist"),
                });
                continue;
            }
            Err(e) => {
                out.push(Finding {
                    severity: Severity::Warn,
                    kind: Kind::Unreadable,
                    index: idx,
                    message: format!("{entry} cannot be inspected: {e}"),
                });
                continue;
            }
        };
        if !meta.is_dir() {
            out.push(Finding {
                severity: Severity::Warn,
                kind: Kind::NotDir,
                index: idx,
                message: format!("{entry} exists but is not a directory"),
            });
            continue;
        }
        if fs::read_dir(entry).is_err() {
            out.push(Finding {
                severity: Severity::Warn,
                kind: Kind::Unreadable,
                index: idx,
                message: format!("{entry} cannot be listed, commands in it cannot be found"),
            });
        }
        let canon = fs::canonicalize(entry).unwrap_or_else(|_| PathBuf::from(entry));
        if let Some(&first) = seen.get(&canon) {
            out.push(Finding {
                severity: Severity::Note,
                kind: Kind::Duplicate,
                index: idx,
                message: if canon.to_string_lossy() == entry.trim_end_matches('/') {
                    format!("{entry} already appears at position {first}")
                } else {
                    format!("{entry} is the same directory as position {first} ({})", canon.display())
                },
            });
        } else {
            seen.insert(canon, idx);
        }
        let mode = meta.permissions().mode();
        // World-writable without the sticky bit lets any user plant a command.
        if mode & 0o002 != 0 && mode & 0o1000 == 0 {
            let before_system = first_system.map_or(false, |s| idx < s);
            let extra = if before_system {
                ", and it comes before the system directories, so it can override system commands"
            } else {
                ""
            };
            out.push(Finding {
                severity: Severity::Warn,
                kind: Kind::WorldWritable,
                index: idx,
                message: format!("{entry} is writable by every user{extra}"),
            });
        }
    }
    out
}

/// One place a command name was found.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Hit {
    pub index: usize,
    pub path: PathBuf,
    pub real: PathBuf,
}

/// All executables called `name` along PATH, in lookup order.
/// Relative and empty entries are skipped: they are reported by `check_entries`.
pub fn find_command(path: &str, name: &str) -> Vec<Hit> {
    let mut hits = Vec::new();
    if name.is_empty() || name.contains('/') {
        return hits;
    }
    for (i, entry) in split_path(path).iter().enumerate() {
        if entry.is_empty() || !entry.starts_with('/') {
            continue;
        }
        let candidate = Path::new(entry).join(name);
        if is_executable_file(&candidate) {
            let real = fs::canonicalize(&candidate).unwrap_or_else(|_| candidate.clone());
            // The same file reached through another PATH entry is not a second match.
            if hits.iter().any(|h: &Hit| h.real == real) {
                continue;
            }
            hits.push(Hit { index: i + 1, path: candidate, real });
        }
    }
    hits
}

/// Commands that exist in more than one directory as different files.
/// Returns (name, hits) sorted by name; the first hit is the one that runs.
pub fn find_shadows(path: &str) -> Vec<(String, Vec<Hit>)> {
    let mut by_name: HashMap<String, Vec<Hit>> = HashMap::new();
    let mut seen_dirs: Vec<PathBuf> = Vec::new();
    for (i, entry) in split_path(path).iter().enumerate() {
        if entry.is_empty() || !entry.starts_with('/') {
            continue;
        }
        let canon = match fs::canonicalize(entry) {
            Ok(c) => c,
            Err(_) => continue,
        };
        if seen_dirs.contains(&canon) {
            continue; // a duplicate directory would shadow itself
        }
        seen_dirs.push(canon);
        let rd = match fs::read_dir(entry) {
            Ok(r) => r,
            Err(_) => continue,
        };
        for item in rd.flatten() {
            let name = match item.file_name().into_string() {
                Ok(n) => n,
                Err(_) => continue,
            };
            let p = item.path();
            if !is_executable_file(&p) {
                continue;
            }
            let real = fs::canonicalize(&p).unwrap_or_else(|_| p.clone());
            by_name.entry(name).or_default().push(Hit { index: i + 1, path: p, real });
        }
    }
    let mut result: Vec<(String, Vec<Hit>)> = by_name
        .into_iter()
        .filter_map(|(name, hits)| {
            // Different directories that resolve to the same file are not a conflict.
            let distinct: Vec<Hit> = hits.into_iter().fold(Vec::new(), |mut acc: Vec<Hit>, h| {
                if !acc.iter().any(|a| a.real == h.real) {
                    acc.push(h);
                }
                acc
            });
            if distinct.len() > 1 { Some((name, distinct)) } else { None }
        })
        .collect();
    result.sort_by(|a, b| a.0.cmp(&b.0));
    result
}

pub fn shadow_findings(path: &str) -> Vec<Finding> {
    find_shadows(path)
        .into_iter()
        .map(|(name, hits)| {
            let others: Vec<String> = hits[1..].iter().map(|h| h.path.display().to_string()).collect();
            Finding {
                severity: Severity::Note,
                kind: Kind::Shadowed,
                index: 0,
                message: format!(
                    "{name}: {} runs, hiding {}",
                    hits[0].path.display(),
                    others.join(", ")
                ),
            }
        })
        .collect()
}

pub fn render(f: &Finding) -> String {
    let sev = match f.severity {
        Severity::Warn => "warn",
        Severity::Note => "note",
    };
    if f.index == 0 {
        format!("{sev:<5} {:<15} {}", f.kind.label(), f.message)
    } else {
        format!("{sev:<5} {:<15} #{}: {}", f.kind.label(), f.index, f.message)
    }
}
