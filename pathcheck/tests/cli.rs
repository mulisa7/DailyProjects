use std::fs;
use std::os::unix::fs::{symlink, PermissionsExt};
use std::path::{Path, PathBuf};
use std::process::Command;

fn tmp(name: &str) -> PathBuf {
    let d = std::env::temp_dir().join(format!("pathcheck-{}-{}", std::process::id(), name));
    let _ = fs::remove_dir_all(&d);
    fs::create_dir_all(&d).unwrap();
    d
}

fn mkdir(p: &Path, mode: u32) -> PathBuf {
    fs::create_dir_all(p).unwrap();
    fs::set_permissions(p, fs::Permissions::from_mode(mode)).unwrap();
    p.to_path_buf()
}

fn script(dir: &Path, name: &str, mode: u32) -> PathBuf {
    let f = dir.join(name);
    fs::write(&f, format!("#!/bin/sh\necho {name}\n")).unwrap();
    fs::set_permissions(&f, fs::Permissions::from_mode(mode)).unwrap();
    f
}

fn run(args: &[&str]) -> (i32, String, String) {
    let o = Command::new(env!("CARGO_BIN_EXE_pathcheck"))
        .args(args)
        .env_remove("PATH")
        .output()
        .unwrap();
    (
        o.status.code().unwrap(),
        String::from_utf8_lossy(&o.stdout).into_owned(),
        String::from_utf8_lossy(&o.stderr).into_owned(),
    )
}

fn p(parts: &[&Path]) -> String {
    parts.iter().map(|x| x.to_string_lossy().into_owned()).collect::<Vec<_>>().join(":")
}

#[test]
fn clean_path_exits_zero() {
    let t = tmp("clean");
    let a = mkdir(&t.join("a"), 0o755);
    let b = mkdir(&t.join("b"), 0o755);
    let (code, out, _) = run(&["--path", &p(&[&a, &b])]);
    assert_eq!(code, 0, "{out}");
    assert!(out.contains("ok: 2 PATH entries"));
}

#[test]
fn missing_directory_is_reported_with_position() {
    let t = tmp("missing");
    let a = mkdir(&t.join("a"), 0o755);
    let gone = t.join("gone");
    let (code, out, _) = run(&["--path", &p(&[&a, &gone])]);
    assert_eq!(code, 1);
    assert!(out.contains("missing"));
    assert!(out.contains("#2"));
}

#[test]
fn file_in_path_is_not_a_directory() {
    let t = tmp("file");
    let f = t.join("afile");
    fs::write(&f, "x").unwrap();
    let (code, out, _) = run(&["--path", &f.to_string_lossy()]);
    assert_eq!(code, 1);
    assert!(out.contains("not-a-directory"));
}

#[test]
fn empty_entries_are_flagged() {
    let t = tmp("empty");
    let a = mkdir(&t.join("a"), 0o755);
    let s = format!("{}:", a.display());
    let (code, out, _) = run(&["--path", &s]);
    assert_eq!(code, 1);
    assert!(out.contains("empty entry"));
    let s = format!("{}::{}", a.display(), a.display());
    let (_, out, _) = run(&["--path", &s]);
    assert!(out.contains("#2"));
}

#[test]
fn relative_entries_are_flagged() {
    let (code, out, _) = run(&["--path", ".:bin"]);
    assert_eq!(code, 1);
    assert_eq!(out.matches("relative").count() >= 2, true, "{out}");
}

#[test]
fn duplicates_are_notes_unless_strict() {
    let t = tmp("dup");
    let a = mkdir(&t.join("a"), 0o755);
    let slash = format!("{}/", a.display());
    let s = format!("{}:{}", a.display(), slash);
    let (code, out, _) = run(&["--path", &s]);
    assert_eq!(code, 0, "{out}");
    assert!(out.contains("duplicate"));
    assert!(out.contains("position 1"));
    let (code, _, _) = run(&["--strict", "--path", &s]);
    assert_eq!(code, 1);
}

#[test]
fn symlinked_duplicate_directory_is_detected() {
    let t = tmp("symdup");
    let a = mkdir(&t.join("a"), 0o755);
    let link = t.join("link");
    symlink(&a, &link).unwrap();
    let (_, out, _) = run(&["--path", &p(&[&a, &link])]);
    assert!(out.contains("same directory as position 1"), "{out}");
}

#[test]
fn world_writable_directory_warns() {
    let t = tmp("ww");
    let w = mkdir(&t.join("w"), 0o777);
    let (code, out, _) = run(&["--path", &w.to_string_lossy()]);
    assert_eq!(code, 1);
    assert!(out.contains("world-writable"));
}

#[test]
fn sticky_world_writable_directory_is_accepted() {
    let t = tmp("sticky");
    let w = mkdir(&t.join("w"), 0o1777);
    let (code, out, _) = run(&["--path", &w.to_string_lossy()]);
    assert_eq!(code, 0, "{out}");
}

#[test]
fn world_writable_before_system_dirs_mentions_override() {
    let t = tmp("wwsys");
    let w = mkdir(&t.join("w"), 0o777);
    let s = format!("{}:/usr/bin", w.display());
    let (_, out, _) = run(&["--path", &s]);
    assert!(out.contains("override system commands"), "{out}");
    let s = format!("/usr/bin:{}", w.display());
    let (_, out, _) = run(&["--path", &s]);
    assert!(!out.contains("override system commands"), "{out}");
}

#[test]
fn shadowed_commands_listed_only_with_flag() {
    let t = tmp("shadow");
    let a = mkdir(&t.join("a"), 0o755);
    let b = mkdir(&t.join("b"), 0o755);
    script(&a, "tool", 0o755);
    script(&b, "tool", 0o755);
    script(&b, "unique", 0o755);
    let s = p(&[&a, &b]);
    let (code, out, _) = run(&["--path", &s]);
    assert_eq!(code, 0);
    assert!(!out.contains("shadowed"));
    let (code, out, _) = run(&["--shadows", "--path", &s]);
    assert_eq!(code, 0);
    assert!(out.contains("tool:"), "{out}");
    assert!(!out.contains("unique"));
}

#[test]
fn non_executable_files_and_same_target_links_do_not_shadow() {
    let t = tmp("noshadow");
    let a = mkdir(&t.join("a"), 0o755);
    let b = mkdir(&t.join("b"), 0o755);
    let real = script(&a, "tool", 0o755);
    symlink(&real, b.join("tool")).unwrap();
    script(&b, "data", 0o644);
    script(&a, "data", 0o755);
    let (_, out, _) = run(&["--shadows", "--path", &p(&[&a, &b])]);
    assert!(!out.contains("tool:"), "{out}");
    assert!(!out.contains("data:"), "{out}");
}

#[test]
fn which_lists_matches_in_lookup_order() {
    let t = tmp("which");
    let a = mkdir(&t.join("a"), 0o755);
    let b = mkdir(&t.join("b"), 0o755);
    script(&a, "tool", 0o755);
    script(&b, "tool", 0o755);
    let (code, out, _) = run(&["which", "tool", "--path", &p(&[&a, &b])]);
    assert_eq!(code, 0);
    let lines: Vec<&str> = out.lines().collect();
    assert_eq!(lines.len(), 2);
    assert!(lines[0].starts_with("runs"));
    assert!(lines[1].starts_with("hidden"));
}

#[test]
fn which_missing_command_exits_one() {
    let t = tmp("which-miss");
    let a = mkdir(&t.join("a"), 0o755);
    let (code, _, err) = run(&["which", "nope", "--path", &a.to_string_lossy()]);
    assert_eq!(code, 1);
    assert!(err.contains("not found"));
}

#[test]
fn which_rejects_names_with_slash_and_missing_name() {
    let t = tmp("which-bad");
    let a = mkdir(&t.join("a"), 0o755);
    let (code, _, _) = run(&["which", "../x", "--path", &a.to_string_lossy()]);
    assert_eq!(code, 1);
    let (code, _, err) = run(&["which"]);
    assert_eq!(code, 2);
    assert!(err.contains("which needs"));
}

#[test]
fn empty_path_string_reports_and_exits_one() {
    let (code, out, _) = run(&["--path", ""]);
    assert_eq!(code, 1);
    assert!(out.contains("PATH is empty"));
}

#[test]
fn unset_path_without_flag_is_usage_error() {
    let (code, _, err) = run(&[]);
    assert_eq!(code, 2);
    assert!(err.contains("PATH is not set"));
}

#[test]
fn bad_arguments_exit_two() {
    let (code, _, err) = run(&["--bogus"]);
    assert_eq!(code, 2);
    assert!(err.contains("unknown option"));
    let (code, _, err) = run(&["--path"]);
    assert_eq!(code, 2);
    assert!(err.contains("needs a value"));
    let (code, _, _) = run(&["extra", "args", "here"]);
    assert_eq!(code, 2);
}

#[test]
fn help_exits_zero() {
    let (code, out, _) = run(&["--help"]);
    assert_eq!(code, 0);
    assert!(out.contains("usage:"));
}

#[test]
fn reads_path_from_environment() {
    let t = tmp("env");
    let a = mkdir(&t.join("a"), 0o755);
    let o = Command::new(env!("CARGO_BIN_EXE_pathcheck"))
        .env("PATH", &a)
        .output()
        .unwrap();
    assert_eq!(o.status.code(), Some(0));
}

#[test]
fn unreadable_directory_warns() {
    let t = tmp("unread");
    let a = mkdir(&t.join("a"), 0o311);
    let (code, out, _) = run(&["--path", &a.to_string_lossy()]);
    // running as root can still list it, so only assert when listing is denied
    if fs::read_dir(&a).is_err() {
        assert_eq!(code, 1);
        assert!(out.contains("unreadable"));
    }
}

#[test]
fn which_ignores_same_file_reached_twice() {
    let t = tmp("which-same");
    let a = mkdir(&t.join("a"), 0o755);
    let link = t.join("link");
    symlink(&a, &link).unwrap();
    script(&a, "tool", 0o755);
    let (code, out, _) = run(&["which", "tool", "--path", &p(&[&a, &link])]);
    assert_eq!(code, 0);
    assert_eq!(out.lines().count(), 1, "{out}");
}
