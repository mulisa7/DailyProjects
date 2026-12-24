use unseen::*;

fn codes(t: &str, min: Severity) -> Vec<u32> {
    scan_text(t, min).iter().map(|f| f.code).collect()
}

#[test]
fn clean_ascii_has_no_findings() {
    assert!(scan_text("fn main() {\n    println!(\"hi\");\n}\n", Severity::Low).is_empty());
}

#[test]
fn empty_input_is_clean() {
    assert!(scan_text("", Severity::Low).is_empty());
}

#[test]
fn trojan_source_bidi_override_is_high() {
    let f = scan_text("if (x != \"user\u{202E} \u{2066}\") {", Severity::Low);
    assert_eq!(f.len(), 2);
    assert!(f.iter().all(|x| x.severity == Severity::High));
    assert_eq!(f[0].code, 0x202E);
    assert_eq!(f[0].col, 15);
}

#[test]
fn context_never_contains_the_raw_character() {
    let f = scan_text("a\u{202E}b", Severity::Low);
    assert_eq!(f[0].context, "a<U+202E>b");
}

#[test]
fn zero_width_space_is_medium() {
    let f = scan_text("va\u{200B}r x", Severity::Low);
    assert_eq!(f[0].severity, Severity::Medium);
    assert_eq!(f[0].col, 3);
}

#[test]
fn line_and_column_are_one_based_and_char_based() {
    let f = scan_text("ok\nh\u{e9}llo\u{200B}\n", Severity::Low);
    assert_eq!((f[0].line, f[0].col), (2, 6));
}

#[test]
fn bom_at_start_is_low_but_later_is_medium() {
    assert_eq!(scan_text("\u{FEFF}abc", Severity::Low)[0].severity, Severity::Low);
    assert!(scan_text("\u{FEFF}abc", Severity::Medium).is_empty());
    assert_eq!(scan_text("abc\u{FEFF}", Severity::Low)[0].severity, Severity::Medium);
    assert_eq!(scan_text("a\n\u{FEFF}b", Severity::Low)[0].severity, Severity::Medium);
}

#[test]
fn emoji_zwj_sequence_is_not_flagged() {
    let family = "\u{1F468}\u{200D}\u{1F469}\u{200D}\u{1F467}";
    assert!(scan_text(family, Severity::Low).is_empty());
}

#[test]
fn lone_zwj_between_letters_is_flagged() {
    assert_eq!(codes("a\u{200D}b", Severity::Low), vec![0x200D]);
}

#[test]
fn emoji_variation_selector_is_fine_but_stray_one_is_not() {
    assert!(scan_text("\u{2764}\u{FE0F}", Severity::Low).is_empty());
    assert!(scan_text("1\u{FE0F}\u{20E3}", Severity::Low).is_empty());
    let f = scan_text("let a\u{FE0F} = 1;", Severity::Low);
    assert_eq!(f[0].severity, Severity::High);
}

#[test]
fn glassworm_style_variation_selectors_supplement_and_tags() {
    let s = "x\u{E0100}\u{E0101}y\u{E0041}";
    let f = scan_text(s, Severity::High);
    assert_eq!(f.len(), 3);
}

#[test]
fn private_use_is_high() {
    assert_eq!(scan_text("a\u{E000}", Severity::High)[0].code, 0xE000);
}

#[test]
fn persian_zwnj_between_letters_is_low() {
    let f = scan_text("\u{0645}\u{200C}\u{0646}", Severity::Low);
    assert_eq!(f[0].severity, Severity::Low);
    let g = scan_text("a\u{200C}b", Severity::Low);
    assert_eq!(g[0].severity, Severity::Medium);
}

#[test]
fn nbsp_is_low_and_filtered_by_default_threshold() {
    assert_eq!(scan_text("a\u{00A0}b", Severity::Low).len(), 1);
    assert!(scan_text("a\u{00A0}b", Severity::Medium).is_empty());
}

#[test]
fn tabs_and_crlf_are_not_flagged() {
    assert!(scan_text("a\tb\r\nc\r\n", Severity::Low).is_empty());
}

#[test]
fn control_characters_are_flagged() {
    assert_eq!(codes("a\u{0007}b\u{001B}", Severity::Medium), vec![7, 0x1B]);
}

#[test]
fn context_is_truncated_for_long_lines() {
    let line = format!("{}\u{200B}{}", "a".repeat(200), "b".repeat(200));
    let f = scan_text(&line, Severity::Low);
    assert!(f[0].context.ends_with("..."));
    assert!(f[0].context.len() < 120);
}

#[test]
fn severity_parse() {
    assert_eq!(Severity::parse("HIGH"), Some(Severity::High));
    assert_eq!(Severity::parse("nope"), None);
}

#[test]
fn ordinary_non_ascii_text_is_clean() {
    assert!(scan_text("caf\u{e9} \u{65e5}\u{672c}\u{8a9e} \u{3b1}\u{3b2}\u{3b3} \u{1F600}", Severity::Low).is_empty());
}
