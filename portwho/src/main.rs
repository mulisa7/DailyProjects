use portwho::*;
use std::io::Write;
use std::path::PathBuf;
use std::process::exit;

const HELP: &str = "portwho - show which process listens on which port (Linux)

Usage: portwho [PORT...] [options]

  PORT           only show these ports; exit 1 if none of them is in use
Options:
  -l, --long     also show the full command line
      --json     JSON output
      --tcp      TCP only
      --udp      UDP only
      --proc DIR read DIR instead of /proc (for testing)
  -h, --help     this help

Exit codes: 0 found, 1 requested port(s) not in use or nothing listening, 2 usage or system error.
Processes owned by other users are only visible when run as root.
";

fn main() {
    let args: Vec<String> = std::env::args().skip(1).collect();
    let mut ports = Vec::new();
    let (mut long, mut json, mut tcp, mut udp) = (false, false, false, false);
    let mut proc = PathBuf::from("/proc");
    let mut i = 0;
    while i < args.len() {
        match args[i].as_str() {
            "-h" | "--help" => { print!("{}", HELP); return; }
            "-l" | "--long" => long = true,
            "--json" => json = true,
            "--tcp" => tcp = true,
            "--udp" => udp = true,
            "--proc" => {
                i += 1;
                match args.get(i) {
                    Some(d) => proc = PathBuf::from(d),
                    None => { eprintln!("portwho: --proc needs a directory"); exit(2); }
                }
            }
            a if a.starts_with('-') => { eprintln!("portwho: unknown option {}", a); exit(2); }
            a => match parse_port(a) {
                Ok(p) => ports.push(p),
                Err(e) => { eprintln!("portwho: {}", e); exit(2); }
            },
        }
        i += 1;
    }
    if tcp && udp { eprintln!("portwho: --tcp and --udp cannot be combined"); exit(2); }
    let (mut entries, bad) = match collect(&proc) {
        Ok(r) => r,
        Err(e) => { eprintln!("portwho: {}", e); exit(2); }
    };
    if tcp { entries.retain(|e| e.socket.proto == "tcp"); }
    if udp { entries.retain(|e| e.socket.proto == "udp"); }
    if !ports.is_empty() { entries.retain(|e| ports.contains(&e.socket.port)); }
    if bad > 0 { eprintln!("portwho: skipped {} malformed rows", bad); }
    let mut out = std::io::stdout();
    if json {
        let _ = writeln!(out, "{}", render_json(&entries));
    } else if entries.is_empty() {
        if ports.is_empty() { println!("Nothing is listening."); }
        else { println!("Nothing is listening on {}.", ports.iter().map(|p| p.to_string()).collect::<Vec<_>>().join(", ")); }
    } else {
        let _ = write!(out, "{}", render_table(&entries, long));
        let h = hidden_count(&entries);
        if h > 0 { eprintln!("portwho: {} socket(s) have no visible owner (try running as root)", h); }
    }
    exit(if entries.is_empty() { 1 } else { 0 });
}
