use exitwhy::*;

fn srcs(e: &Explanation) -> Vec<&str> {
    e.meanings.iter().map(|m| m.source.as_str()).collect()
}

#[test]
fn zero_is_success() {
    let e = explain("0", None).unwrap();
    assert_eq!(e.meanings[0].text, "success");
}

#[test]
fn signal_137_is_sigkill() {
    let e = explain("137", None).unwrap();
    assert!(e.meanings.iter().any(|m| m.text.contains("SIGKILL")));
    assert!(e.meanings.iter().any(|m| m.text.contains("128 + 9")));
}

#[test]
fn signal_143_and_139_and_130() {
    assert!(explain("143", None).unwrap().meanings[0].text.contains("SIGTERM"));
    assert!(explain("139", None).unwrap().meanings[0].text.contains("SIGSEGV"));
    assert!(explain("130", None).unwrap().meanings[0].text.contains("SIGINT"));
}

#[test]
fn unnamed_signal_still_explained() {
    let e = explain("190", None).unwrap();
    assert!(e.meanings[0].text.contains("signal 62"));
}

#[test]
fn command_not_found() {
    assert!(explain("127", None).unwrap().meanings[0].text.contains("not found"));
    assert!(explain("126", None).unwrap().meanings[0].text.contains("not executable"));
}

#[test]
fn sysexits_range() {
    let e = explain("78", None).unwrap();
    assert!(e.meanings[0].text.contains("EX_CONFIG"));
    assert!(e.notes.iter().any(|n| n.contains("sysexits")));
}

#[test]
fn unknown_code_says_application_defined() {
    let e = explain("42", None).unwrap();
    assert!(e.meanings.is_empty());
    assert!(e.notes[0].contains("application-defined"));
}

#[test]
fn out_of_range_wraps() {
    let e = explain("256", None).unwrap();
    assert_eq!(e.code, 0);
    assert!(e.notes[0].contains("mod 256"));
    let e = explain("-1", None).unwrap();
    assert_eq!(e.code, 255);
    assert!(e.notes.iter().any(|n| n.contains("-1")));
}

#[test]
fn hex_input() {
    assert_eq!(explain("0x89", None).unwrap().code, 137);
    assert_eq!(explain("0X7F", None).unwrap().code, 127);
}

#[test]
fn windows_access_violation() {
    let e = explain("3221225477", None).unwrap();
    assert!(e.meanings[0].text.contains("ACCESS_VIOLATION"));
    let e = explain("0xC0000005", None).unwrap();
    assert!(e.meanings[0].source == "windows");
}

#[test]
fn tool_specific_meanings() {
    let e = explain("28", Some("curl")).unwrap();
    assert_eq!(srcs(&e), vec!["curl"]);
    assert!(e.meanings[0].text.contains("timed out"));
    let e = explain("1", Some("grep")).unwrap();
    assert!(e.meanings.iter().any(|m| m.source == "grep" && m.text.contains("no lines")));
    let e = explain("255", Some("ssh")).unwrap();
    assert!(e.meanings.iter().any(|m| m.source == "ssh"));
}

#[test]
fn tool_without_entry_adds_note() {
    let e = explain("99", Some("curl")).unwrap();
    assert!(e.notes.iter().any(|n| n.contains("No specific entry for curl")));
}

#[test]
fn invalid_input_errors() {
    assert!(explain("abc", None).is_err());
    assert!(explain("", None).is_err());
    assert!(explain("   ", None).is_err());
    assert!(explain("12.5", None).is_err());
    assert!(explain("0xZZ", None).is_err());
    assert!(explain("99999999999999999999999", None).is_err());
    assert!(explain("1", Some("nope")).unwrap_err().contains("unknown tool"));
}

#[test]
fn whitespace_is_trimmed() {
    assert_eq!(explain("  127\n", None).unwrap().code, 127);
}

#[test]
fn text_render_mentions_reading() {
    let t = render_text(&explain("0x89", None).unwrap());
    assert!(t.starts_with("exit 0x89 (read as 137)"));
    let t = render_text(&explain("2", None).unwrap());
    assert!(t.starts_with("exit 2\n"));
}

#[test]
fn json_is_escaped_and_shaped() {
    let j = render_json(&[explain("3", Some("curl")).unwrap(), explain("131", None).unwrap()]);
    assert!(j.starts_with("[{") && j.ends_with("}]"));
    assert!(j.contains("\"code\":131"));
    assert!(j.contains("Ctrl+Backslash"));
    assert_eq!(render_json(&[]), "[]");
}

#[test]
fn list_covers_known_codes_only() {
    let l = list_all(None).unwrap();
    assert!(l.contains("137"));
    assert!(!l.lines().any(|x| x.trim_start().starts_with("42 ")));
    assert!(list_all(Some("zzz")).is_err());
    assert!(list_all(Some("curl")).unwrap().contains("resolve host"));
}

#[test]
fn binary_end_to_end() {
    use std::io::Write;
    use std::process::{Command, Stdio};
    let bin = env!("CARGO_BIN_EXE_exitwhy");
    let out = Command::new(bin).args(["--tool", "curl", "28"]).output().unwrap();
    assert!(out.status.success());
    assert!(String::from_utf8_lossy(&out.stdout).contains("timed out"));
    let out = Command::new(bin).arg("-1").output().unwrap();
    assert!(String::from_utf8_lossy(&out.stdout).contains("read as 255"));
    let out = Command::new(bin).arg("bogus").output().unwrap();
    assert_eq!(out.status.code(), Some(1));
    let out = Command::new(bin).arg("--wat").output().unwrap();
    assert_eq!(out.status.code(), Some(2));
    let out = Command::new(bin).args(["--tool", "x", "1"]).output().unwrap();
    assert_eq!(out.status.code(), Some(2));
    let mut c = Command::new(bin).stdin(Stdio::piped()).stdout(Stdio::piped()).spawn().unwrap();
    c.stdin.take().unwrap().write_all(b"137\n127 0\n").unwrap();
    let out = c.wait_with_output().unwrap();
    let s = String::from_utf8_lossy(&out.stdout);
    assert!(s.contains("SIGKILL") && s.contains("not found") && s.contains("success"));
    let mut c = Command::new(bin).stdin(Stdio::piped()).stderr(Stdio::piped()).spawn().unwrap();
    drop(c.stdin.take());
    assert_eq!(c.wait().unwrap().code(), Some(2));
}
