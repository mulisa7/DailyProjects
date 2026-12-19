use portwho::*;
use std::fs;
use std::os::unix::fs::symlink;
use std::path::{Path, PathBuf};
use std::process::Command;

const TCP: &str = "  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n   0: 0100007F:1F90 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 5001 1 0 100 0 0 10 0\n   1: 00000000:0016 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 5002 1 0 100 0 0 10 0\n   2: 0100007F:D000 0100007F:1F90 01 00000000:00000000 00:00000000 00000000  1000        0 5003 1 0 100 0 0 10 0\n";
const TCP6: &str = "  sl  local_address rem_address st tx rx tr tm retr uid timeout inode\n   0: 00000000000000000000000001000000:0BB8 00000000000000000000000000000000:0000 0A 0:0 0:0 0 1000 0 5004 1\n   1: 00000000000000000000000000000000:1388 00000000000000000000000000000000:0000 0A 0:0 0:0 0 1000 0 5006 1\n";
const UDP: &str = "  sl  local_address rem_address st tx rx tr tm retr uid timeout inode\n   0: 00000000:0035 00000000:0000 07 0:0 0:0 0 0 0 5005 2\n   1: 0100007F:9999 0100007F:0035 01 0:0 0:0 0 0 0 5007 2\n";

fn fake(name: &str) -> PathBuf {
    let d = std::env::temp_dir().join(format!("portwho-{}-{}", name, std::process::id()));
    let _ = fs::remove_dir_all(&d);
    fs::create_dir_all(d.join("net")).unwrap();
    fs::write(d.join("net/tcp"), TCP).unwrap();
    fs::write(d.join("net/tcp6"), TCP6).unwrap();
    fs::write(d.join("net/udp"), UDP).unwrap();
    // pid 42 owns 5001 (port 8080), with a project cwd
    let p = d.join("42");
    fs::create_dir_all(p.join("fd")).unwrap();
    symlink("socket:[5001]", p.join("fd/3")).unwrap();
    symlink("/dev/null", p.join("fd/0")).unwrap();
    symlink("/home/me/webapp", p.join("cwd")).unwrap();
    fs::write(p.join("comm"), "node\n").unwrap();
    fs::write(p.join("cmdline"), b"node\0server.js\0--port\x008080\0").unwrap();
    // pid 7 owns the udp 53 socket
    let q = d.join("7");
    fs::create_dir_all(q.join("fd")).unwrap();
    symlink("socket:[5005]", q.join("fd/4")).unwrap();
    fs::write(q.join("comm"), "dnsd\n").unwrap();
    // non-pid directory and a pid dir with no fd access must be ignored
    fs::create_dir_all(d.join("self")).unwrap();
    fs::create_dir_all(d.join("99")).unwrap();
    d
}

fn run(root: &Path, args: &[&str]) -> (i32, String, String) {
    let o = Command::new(env!("CARGO_BIN_EXE_portwho")).args(args).arg("--proc").arg(root).output().unwrap();
    (o.status.code().unwrap(), String::from_utf8_lossy(&o.stdout).into(), String::from_utf8_lossy(&o.stderr).into())
}

#[test]
fn parses_tcp_listeners_only() {
    let (s, bad) = parse_net(TCP, "tcp", false);
    assert_eq!(bad, 0);
    assert_eq!(s.len(), 2);
    assert_eq!((s[0].addr.as_str(), s[0].port, s[0].inode), ("127.0.0.1", 8080, 5001));
    assert_eq!((s[1].addr.as_str(), s[1].port), ("0.0.0.0", 22));
}

#[test]
fn parses_ipv6_and_udp() {
    let (s, _) = parse_net(TCP6, "tcp", true);
    assert_eq!(s[0].addr, "::1");
    assert_eq!(s[0].port, 3000);
    assert_eq!(s[1].addr, "::");
    let (u, _) = parse_net(UDP, "udp", false);
    assert_eq!(u.len(), 1); // connected udp socket dropped
    assert_eq!(u[0].port, 53);
}

#[test]
fn malformed_rows_are_counted_not_fatal() {
    let t = "header\n garbage line\n 0: ZZZZ:1F90 00000000:0000 0A a b c d e 1 1\n";
    let (s, bad) = parse_net(t, "tcp", false);
    assert!(s.is_empty());
    assert_eq!(bad, 2);
    assert_eq!(parse_net("", "tcp", false), (vec![], 0));
}

#[test]
fn port_validation() {
    assert_eq!(parse_port("8080"), Ok(8080));
    assert!(parse_port("0").is_err());
    assert!(parse_port("65536").is_err());
    assert!(parse_port("-1").is_err());
    assert!(parse_port("http").is_err());
    assert!(parse_port("").is_err());
}

#[test]
fn collect_joins_owner() {
    let d = fake("collect");
    let (e, bad) = collect(&d).unwrap();
    assert_eq!(bad, 0);
    let web = e.iter().find(|x| x.socket.port == 8080).unwrap();
    assert_eq!(web.owners[0].pid, 42);
    assert_eq!(web.owners[0].name, "node");
    assert_eq!(web.owners[0].cwd, "/home/me/webapp");
    assert_eq!(web.owners[0].cmdline, "node server.js --port 8080");
    let ssh = e.iter().find(|x| x.socket.port == 22).unwrap();
    assert!(ssh.owners.is_empty());
    assert_eq!(hidden_count(&e), 3);
    assert!(e.windows(2).all(|w| w[0].socket.port <= w[1].socket.port));
}

#[test]
fn missing_proc_is_error() {
    assert!(collect(Path::new("/nonexistent-proc-dir")).is_err());
}

#[test]
fn cli_port_found_and_not_found() {
    let d = fake("cli1");
    let (c, out, _) = run(&d, &["8080"]);
    assert_eq!(c, 0);
    assert!(out.contains("node") && out.contains("/home/me/webapp"));
    let (c, out, _) = run(&d, &["9"]);
    assert_eq!(c, 1);
    assert!(out.contains("Nothing is listening on 9"));
}

#[test]
fn cli_bad_args() {
    let d = fake("cli2");
    assert_eq!(run(&d, &["99999"]).0, 2);
    assert_eq!(run(&d, &["abc"]).0, 2);
    assert_eq!(run(&d, &["--nope"]).0, 2);
    assert_eq!(run(&d, &["--tcp", "--udp"]).0, 2);
    assert_eq!(run(Path::new("/nonexistent-proc-dir"), &[]).0, 2);
}

#[test]
fn cli_filters_and_json() {
    let d = fake("cli3");
    let (c, out, _) = run(&d, &["--udp"]);
    assert_eq!(c, 0);
    assert!(out.contains("dnsd") && !out.contains("8080"));
    let (_, out, _) = run(&d, &["--json", "8080"]);
    assert!(out.starts_with("[{\"proto\":\"tcp\"") && out.contains("\"pid\":42"));
    let (c, out, _) = run(&d, &["--json", "1"]);
    assert_eq!((c, out.trim()), (1, "[]"));
    let (_, out, _) = run(&d, &["-l", "8080"]);
    assert!(out.contains("server.js --port 8080"));
}

#[test]
fn json_escapes() {
    let e = Entry {
        socket: Socket { proto: "tcp", addr: "0.0.0.0".into(), port: 1, inode: 1 },
        owners: vec![Owner { pid: 1, name: "a\"b".into(), cmdline: "x\\y\n".into(), cwd: "".into() }],
    };
    let j = render_json(&[e]);
    assert!(j.contains("a\\\"b") && j.contains("x\\\\y\\n"));
}

#[test]
fn real_proc_smoke() {
    if Path::new("/proc/net/tcp").exists() {
        let l = std::net::TcpListener::bind("127.0.0.1:0").unwrap();
        let port = l.local_addr().unwrap().port();
        let (e, _) = collect(Path::new("/proc")).unwrap();
        let hit = e.iter().find(|x| x.socket.port == port).expect("own listener visible");
        assert_eq!(hit.owners[0].pid, std::process::id());
    }
}
