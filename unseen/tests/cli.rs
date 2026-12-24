use std::fs;
use std::path::PathBuf;
use std::process::Command;

fn tmp(name: &str) -> PathBuf {
    let d = std::env::temp_dir().join(format!("unseen-test-{}-{}", std::process::id(), name));
    let _ = fs::remove_dir_all(&d);
    fs::create_dir_all(&d).unwrap();
    d
}

fn run(args: &[&str]) -> (i32, String, String) {
    let o = Command::new(env!("CARGO_BIN_EXE_unseen")).args(args).output().unwrap();
    (
        o.status.code().unwrap(),
        String::from_utf8_lossy(&o.stdout).to_string(),
        String::from_utf8_lossy(&o.stderr).to_string(),
    )
}

#[test]
fn clean_file_exits_zero() {
    let d = tmp("clean");
    fs::write(d.join("a.txt"), "hello\n").unwrap();
    let (code, out, err) = run(&[d.join("a.txt").to_str().unwrap()]);
    assert_eq!(code, 0);
    assert!(out.is_empty());
    assert!(err.contains("0 finding"));
}

#[test]
fn finding_exits_one_and_prints_code_point_not_raw_char() {
    let d = tmp("hit");
    fs::write(d.join("a.js"), "var a = 1;\nvar b\u{202E} = 2;\n").unwrap();
    let (code, out, _) = run(&[d.to_str().unwrap()]);
    assert_eq!(code, 1);
    assert!(out.contains("a.js:2:6: U+202E RIGHT-TO-LEFT OVERRIDE [high]"));
    assert!(!out.contains('\u{202E}'));
}

#[test]
fn directory_walk_skips_git_and_binary_files() {
    let d = tmp("walk");
    fs::create_dir_all(d.join(".git")).unwrap();
    fs::write(d.join(".git/x"), "a\u{202E}").unwrap();
    fs::write(d.join("bin.dat"), [0u8, 1, 2, 0xE2, 0x80, 0xAE]).unwrap();
    fs::write(d.join("latin1.txt"), [0x63u8, 0x61, 0x66, 0xE9]).unwrap();
    let (code, _, err) = run(&[d.to_str().unwrap()]);
    assert_eq!(code, 0);
    assert!(err.contains("skipped 2"));
}

#[test]
fn min_filter_and_default_threshold() {
    let d = tmp("min");
    fs::write(d.join("a.txt"), "a\u{00A0}b\n").unwrap();
    let p = d.join("a.txt");
    assert_eq!(run(&[p.to_str().unwrap()]).0, 0);
    assert_eq!(run(&["--min", "low", p.to_str().unwrap()]).0, 1);
}

#[test]
fn json_output() {
    let d = tmp("json");
    fs::write(d.join("a.txt"), "x\u{200B}\n").unwrap();
    let (code, out, _) = run(&["--json", d.join("a.txt").to_str().unwrap()]);
    assert_eq!(code, 1);
    assert!(out.starts_with("[{\"file\":"));
    assert!(out.contains("\"code\":\"U+200B\""));
    assert!(out.contains("\"severity\":\"medium\""));
}

#[test]
fn json_output_empty_array_when_clean() {
    let d = tmp("jsonclean");
    fs::write(d.join("a.txt"), "x\n").unwrap();
    let (code, out, _) = run(&["--json", d.join("a.txt").to_str().unwrap()]);
    assert_eq!(code, 0);
    assert_eq!(out.trim(), "[]");
}

#[test]
fn no_args_is_usage_error() {
    let (code, _, err) = run(&[]);
    assert_eq!(code, 2);
    assert!(err.contains("no paths given"));
}

#[test]
fn bad_severity_and_unknown_option() {
    assert_eq!(run(&["--min", "extreme", "."]).0, 2);
    let (code, _, err) = run(&["--bogus", "."]);
    assert_eq!(code, 2);
    assert!(err.contains("unknown option"));
    assert_eq!(run(&["--min"]).0, 2);
}

#[test]
fn missing_path_is_error() {
    let (code, _, err) = run(&["/definitely/not/here"]);
    assert_eq!(code, 2);
    assert!(err.contains("/definitely/not/here"));
}

#[test]
fn empty_directory_says_nothing_found() {
    let d = tmp("empty");
    let (code, _, err) = run(&[d.to_str().unwrap()]);
    assert_eq!(code, 0);
    assert!(err.contains("no files found"));
}

#[test]
fn empty_file_is_clean() {
    let d = tmp("emptyfile");
    fs::write(d.join("e.txt"), "").unwrap();
    assert_eq!(run(&[d.join("e.txt").to_str().unwrap()]).0, 0);
}

#[test]
fn quiet_suppresses_findings_but_keeps_exit_code() {
    let d = tmp("quiet");
    fs::write(d.join("a.txt"), "a\u{202E}\n").unwrap();
    let (code, out, _) = run(&["-q", d.to_str().unwrap()]);
    assert_eq!(code, 1);
    assert!(out.is_empty());
}
