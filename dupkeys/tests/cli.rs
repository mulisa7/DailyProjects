use dupkeys::*;
use std::io::Write;
use std::process::{Command, Stdio};

fn o() -> Options { Options::default() }

#[test]
fn clean_document() {
    let (d, e) = scan(r#"{"a":1,"b":{"a":2},"c":[{"a":1},{"a":2}]}"#, &o());
    assert!(d.is_empty() && e.is_none());
}
#[test]
fn top_level_duplicate_with_position() {
    let (d, e) = scan("{\n  \"a\": 1,\n  \"a\": 2\n}", &o());
    assert!(e.is_none());
    assert_eq!(d.len(), 1);
    assert_eq!(d[0].key, "a");
    assert_eq!(d[0].first, (2, 3));
    assert_eq!(d[0].again, (3, 3));
    assert_eq!(d[0].path, "(root)");
}
#[test]
fn nested_path_and_array_index() {
    let (d, _) = scan(r#"{"x":[{"k":1},{"k":1,"k":2}]}"#, &o());
    assert_eq!(d[0].path, ".x[1]");
}
#[test]
fn escaped_key_matches_plain() {
    let (d, _) = scan(r#"{"a":1,"\u0061":2}"#, &o());
    assert_eq!(d.len(), 1);
}
#[test]
fn surrogate_pair_keys() {
    let (d, e) = scan(r#"{"\ud83d\ude00":1,"😀":2}"#, &o());
    assert!(e.is_none());
    assert_eq!(d.len(), 1);
}
#[test]
fn same_key_in_sibling_objects_is_fine() {
    let (d, _) = scan(r#"[{"a":1},{"a":2}]"#, &o());
    assert!(d.is_empty());
}
#[test]
fn triple_key_reports_twice() {
    let (d, _) = scan(r#"{"a":1,"a":2,"a":3}"#, &o());
    assert_eq!(d.len(), 2);
}
#[test]
fn case_folding_is_opt_in() {
    let (d, _) = scan(r#"{"Name":1,"name":2}"#, &o());
    assert!(d.is_empty());
    let (d, _) = scan(r#"{"Name":1,"name":2}"#, &Options { fold_case: true });
    assert_eq!(d.len(), 1);
    assert!(d[0].case_only);
}
#[test]
fn syntax_errors() {
    for bad in ["{", "[1,]", r#"{"a":1,}"#, r#"{"a" 1}"#, "{'a':1}", "01", "1.", "tru", r#""abc"#, "{} x", r#""\x""#, "\"a\nb\""] {
        let (_, e) = scan(bad, &o());
        assert!(e.is_some(), "should fail: {:?}", bad);
    }
}
#[test]
fn duplicates_before_error_are_kept() {
    let (d, e) = scan(r#"{"a":1,"a":2,"b":}"#, &o());
    assert_eq!(d.len(), 1);
    assert!(e.is_some());
}
#[test]
fn deep_nesting_does_not_overflow() {
    let s = "[".repeat(100000);
    let (_, e) = scan(&s, &o());
    assert!(e.unwrap().msg.contains("deep"));
}
#[test]
fn bom_and_scalars() {
    assert!(scan("\u{FEFF}{\"a\":1}", &o()).1.is_none());
    assert!(scan("42", &o()).1.is_none());
    assert!(scan("-1.5e+3", &o()).1.is_none());
    assert!(scan("{}", &o()).1.is_none());
    assert!(scan("[]", &o()).1.is_none());
}
#[test]
fn column_counts_characters() {
    let (d, _) = scan("{\"é\":1,\"a\":1,\"a\":2}", &o());
    assert_eq!(d[0].again.1, 14); // 14th character; the é is 2 bytes but 1 column
}
#[test]
fn ndjson_lines() {
    let (d, e) = scan_ndjson("{\"a\":1,\"a\":2}\n\n{\"b\":1}\n{bad}\n", &o());
    assert_eq!(d.len(), 1);
    assert_eq!(d[0].again.0, 1);
    assert_eq!(e.len(), 1);
    assert_eq!(e[0].line, 4);
}

fn run_bin(args: &[&str], input: &str) -> (i32, String, String) {
    let mut c = Command::new(env!("CARGO_BIN_EXE_dupkeys"))
        .args(args).stdin(Stdio::piped()).stdout(Stdio::piped()).stderr(Stdio::piped()).spawn().unwrap();
    c.stdin.take().unwrap().write_all(input.as_bytes()).unwrap();
    let r = c.wait_with_output().unwrap();
    (r.status.code().unwrap(), String::from_utf8_lossy(&r.stdout).into(), String::from_utf8_lossy(&r.stderr).into())
}

#[test]
fn cli_clean_exit_0() {
    let (c, out, _) = run_bin(&[], r#"{"a":1}"#);
    assert_eq!(c, 0);
    assert!(out.contains("no duplicate keys"));
}
#[test]
fn cli_dup_exit_1() {
    let (c, out, _) = run_bin(&[], r#"{"a":1,"a":2}"#);
    assert_eq!(c, 1);
    assert!(out.contains("<stdin>:1:8: duplicate key \"a\""));
}
#[test]
fn cli_empty_input_exit_2() {
    let (c, _, err) = run_bin(&[], "  \n");
    assert_eq!(c, 2);
    assert!(err.contains("empty"));
}
#[test]
fn cli_missing_file_and_bad_option() {
    let (c, _, err) = run_bin(&["/no/such/file.json"], "");
    assert_eq!(c, 2);
    assert!(err.contains("/no/such/file.json"));
    assert_eq!(run_bin(&["--bogus"], "").0, 2);
}
#[test]
fn cli_invalid_utf8() {
    let mut c = Command::new(env!("CARGO_BIN_EXE_dupkeys")).stdin(Stdio::piped()).stdout(Stdio::piped()).stderr(Stdio::piped()).spawn().unwrap();
    c.stdin.take().unwrap().write_all(&[b'{', 0xff, b'}']).unwrap();
    let r = c.wait_with_output().unwrap();
    assert_eq!(r.status.code(), Some(2));
}
#[test]
fn cli_file_and_ndjson_flags() {
    let dir = std::env::temp_dir().join(format!("dupkeys-test-{}", std::process::id()));
    std::fs::create_dir_all(&dir).unwrap();
    let f = dir.join("a.jsonl");
    std::fs::write(&f, "{\"x\":1}\n{\"A\":1,\"a\":2}\n").unwrap();
    let p = f.to_str().unwrap();
    assert_eq!(run_bin(&["--ndjson", p], "").0, 0);
    let (c, out, _) = run_bin(&["--ndjson", "--ignore-case", p], "");
    assert_eq!(c, 1);
    assert!(out.contains("differs only by case"));
    assert!(out.contains(":2:"));
    std::fs::remove_dir_all(&dir).unwrap();
}
