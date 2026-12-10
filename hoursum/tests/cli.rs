use std::io::Write;
use std::process::{Command, Stdio};

fn run(args: &[&str], input: &str) -> (i32, String, String) {
    let mut c = Command::new(env!("CARGO_BIN_EXE_hoursum"))
        .args(args)
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .unwrap();
    c.stdin.take().unwrap().write_all(input.as_bytes()).unwrap();
    let o = c.wait_with_output().unwrap();
    (
        o.status.code().unwrap(),
        String::from_utf8_lossy(&o.stdout).into(),
        String::from_utf8_lossy(&o.stderr).into(),
    )
}

const LOG: &str = "2026-03-02\n9:00-12:30 acme site\n13:00-14:00 beta\n\n2026-03-03\n9-10am,11:00-11:30 acme\n";

#[test]
fn totals_from_stdin() {
    let (code, out, _) = run(&[], LOG);
    assert_eq!(code, 0);
    assert!(out.contains("acme"));
    assert!(out.contains("Total: 6h00m (6.00 hours)"), "{}", out);
}

#[test]
fn empty_input_says_so() {
    let (code, out, _) = run(&[], "  \n# nothing\n");
    assert_eq!(code, 0);
    assert_eq!(out, "No time entries found.\n");
}

#[test]
fn bad_line_exits_1_but_reports_rest() {
    let (code, out, err) = run(&[], "9:00-10:00 a\n25:00-26:00 b\n");
    assert_eq!(code, 1);
    assert!(err.contains("line 2"));
    assert!(out.contains("Total: 1h00m"));
}

#[test]
fn bad_option_exits_2() {
    assert_eq!(run(&["--nope"], "").0, 2);
    assert_eq!(run(&["--round", "0"], "").0, 2);
    assert_eq!(run(&["--from", "2026-13-01"], "").0, 2);
    assert_eq!(run(&["--rate"], "").0, 2);
    assert_eq!(run(&["--from", "2026-05-01", "--to", "2026-04-01"], "").0, 2);
}

#[test]
fn missing_file_exits_2() {
    let (code, _, err) = run(&["/no/such/file.txt"], "");
    assert_eq!(code, 2);
    assert!(err.contains("cannot read"));
}

#[test]
fn csv_and_rate() {
    let (_, out, _) = run(&["--csv"], LOG);
    assert!(out.starts_with("project,minutes,hours\nacme,300,5.00\n"));
    let (_, out, _) = run(&["--rate", "40"], LOG);
    assert!(out.contains("At 40.00 per hour: 240.00"), "{}", out);
}

#[test]
fn filters_and_rounding() {
    let (_, out, _) = run(&["--from", "2026-03-03"], LOG);
    assert!(out.contains("Total: 1h30m"));
    let (_, out, _) = run(&["--project", "BETA", "--round", "45"], LOG);
    assert!(out.contains("Total: 1h30m"), "{}", out);
}

#[test]
fn overlap_warning() {
    let (code, _, err) = run(&[], "2026-03-02\n9-11 a\n10-12 b\n");
    assert_eq!(code, 0);
    assert!(err.contains("overlap"));
}
