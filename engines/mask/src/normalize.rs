//! Canonicalization (per type, for mapping keys) and the DLP normalization
//! profile (ADR 0015). The DLP profile is mirrored byte-for-byte in Go
//! (`internal/dlp`) and pinned by `testdata/golden/dlp.json`.

use crate::types::PiiType;
use unicode_normalization::UnicodeNormalization;

/// Version of [`normalize_v1`]; carried in `VariantDigestSet.normalization_version`.
pub const NORMALIZATION_VERSION: u32 = 1;

/// DLP normalization v1: NFKC, lowercase, keep only alphanumerics.
/// "Alice Chen" → "alicechen"; "+1 (212) 555-0147" → "12125550147";
/// "alice.chen@x.com" → "alicechenxcom". Deliberately lossy so every
/// rendering of a value collapses to the same digest.
pub fn normalize_v1(s: &str) -> String {
    s.nfkc()
        .flat_map(|c| c.to_lowercase())
        .filter(|c| c.is_alphanumeric())
        .collect()
}

/// Canonical form of a real/surrogate value for its type. This is the key
/// under which mappings are stored and the HMAC input for generation.
pub fn canonical(t: PiiType, raw: &str) -> String {
    let s = raw.trim();
    match t {
        PiiType::Email => s.to_lowercase(),
        PiiType::Phone => {
            let d = digits_only(s);
            // Assume North American numbers given without country code.
            if d.len() == 10 {
                format!("+1{d}")
            } else if s.starts_with('+') || d.len() > 10 {
                format!("+{d}")
            } else {
                d
            }
        }
        PiiType::CardPan | PiiType::Iban | PiiType::NationalId | PiiType::OneTimeCode => s
            .chars()
            .filter(|c| c.is_alphanumeric())
            .collect::<String>()
            .to_uppercase(),
        PiiType::PassportNumber | PiiType::BookingReference | PiiType::LoyaltyNumber => s
            .chars()
            .filter(|c| c.is_alphanumeric())
            .collect::<String>()
            .to_uppercase(),
        PiiType::DateOfBirth => parse_date_loose(s).unwrap_or_else(|| s.to_string()),
        PiiType::PersonName => collapse_ws(s)
            .split(' ')
            .map(title_case)
            .collect::<Vec<_>>()
            .join(" "),
        PiiType::CardExpiry => {
            let d = digits_only(s);
            if d.len() == 4 {
                format!("{}/{}", &d[..2], &d[2..])
            } else if d.len() == 6 {
                format!("{}/{}", &d[..2], &d[4..])
            } else {
                s.to_string()
            }
        }
        _ => collapse_ws(s),
    }
}

pub fn digits_only(s: &str) -> String {
    s.chars().filter(|c| c.is_ascii_digit()).collect()
}

pub fn collapse_ws(s: &str) -> String {
    s.split_whitespace().collect::<Vec<_>>().join(" ")
}

/// "mOREAU" → "Moreau"; keeps hyphenated parts: "alvarez-berg" → "Alvarez-Berg".
pub fn title_case(word: &str) -> String {
    word.split('-')
        .map(|part| {
            let mut cs = part.chars();
            match cs.next() {
                Some(f) => f.to_uppercase().collect::<String>() + &cs.as_str().to_lowercase(),
                None => String::new(),
            }
        })
        .collect::<Vec<_>>()
        .join("-")
}

/// Parse common date renderings into ISO `YYYY-MM-DD`. Ambiguous `a/b/yyyy`
/// is read as US `m/d/yyyy` unless the first field exceeds 12.
pub fn parse_date_loose(s: &str) -> Option<String> {
    use time::{format_description::FormatItem, macros::format_description, Date};
    const FORMATS: &[&[FormatItem<'static>]] = &[
        format_description!("[year]-[month]-[day]"),
        format_description!("[year][month][day]"),
        format_description!("[month]/[day]/[year]"),
        format_description!("[month padding:none]/[day padding:none]/[year]"),
        format_description!("[day]/[month]/[year]"),
        format_description!("[day padding:none]/[month padding:none]/[year]"),
        format_description!("[day].[month].[year]"),
        format_description!("[day]-[month]-[year]"),
        format_description!("[month repr:long] [day padding:none], [year]"),
        format_description!("[day padding:none] [month repr:long] [year]"),
        format_description!("[month repr:short] [day padding:none], [year]"),
        format_description!("[day] [month repr:short] [year]"),
        format_description!("[day padding:none] [month repr:short] [year]"),
    ];
    let t = s.trim();
    // Airline ticket form: 14MAR87 / 14MAR1987 (any case).
    if let Some(iso) = parse_ticket_date(t) {
        return Some(iso);
    }
    // Disambiguate a/b/yyyy: if first > 12 it must be d/m.
    let slash: Vec<&str> = t.split('/').collect();
    let prefer_dmy = slash.len() == 3 && slash[0].parse::<u32>().map(|v| v > 12).unwrap_or(false);
    let order: Vec<usize> = if prefer_dmy {
        vec![0, 1, 4, 5, 2, 3, 6, 7, 8, 9, 10, 11, 12, 13, 14]
    } else {
        (0..FORMATS.len()).collect()
    };
    for i in order {
        if let Ok(d) = Date::parse(t, FORMATS[i]) {
            return Some(format!(
                "{:04}-{:02}-{:02}",
                d.year(),
                d.month() as u8,
                d.day()
            ));
        }
    }
    None
}

fn parse_ticket_date(t: &str) -> Option<String> {
    let b = t.as_bytes();
    if !(b.len() == 7 || b.len() == 9)
        || !b[..2].iter().all(u8::is_ascii_digit)
        || !b[2..5].iter().all(u8::is_ascii_alphabetic)
        || !b[5..].iter().all(u8::is_ascii_digit)
    {
        return None;
    }
    let day: u8 = t[..2].parse().ok()?;
    let mon = match t[2..5].to_ascii_uppercase().as_str() {
        "JAN" => 1,
        "FEB" => 2,
        "MAR" => 3,
        "APR" => 4,
        "MAY" => 5,
        "JUN" => 6,
        "JUL" => 7,
        "AUG" => 8,
        "SEP" => 9,
        "OCT" => 10,
        "NOV" => 11,
        "DEC" => 12,
        _ => return None,
    };
    let mut year: i32 = t[5..].parse().ok()?;
    if b.len() == 7 {
        // Two-digit year: DOBs are in the past; pivot on the current century.
        year += if year <= 26 { 2000 } else { 1900 };
    }
    let m = time::Month::try_from(mon as u8).ok()?;
    time::Date::from_calendar_date(year, m, day).ok()?;
    Some(format!("{year:04}-{mon:02}-{day:02}"))
}

/// Case style of a matched string, so a replacement can mimic it.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum CaseStyle {
    Upper,
    Lower,
    Title,
    Mixed,
}

pub fn case_style(s: &str) -> CaseStyle {
    let letters: Vec<char> = s.chars().filter(|c| c.is_alphabetic()).collect();
    if letters.is_empty() {
        return CaseStyle::Mixed;
    }
    if letters.iter().all(|c| c.is_uppercase()) {
        return CaseStyle::Upper;
    }
    if letters.iter().all(|c| c.is_lowercase()) {
        return CaseStyle::Lower;
    }
    let words_title = s
        .split(|c: char| !c.is_alphabetic())
        .filter(|w| !w.is_empty())
        .all(|w| {
            let mut cs = w.chars();
            cs.next().map(|f| f.is_uppercase()).unwrap_or(false) && cs.all(|c| c.is_lowercase())
        });
    if words_title {
        CaseStyle::Title
    } else {
        CaseStyle::Mixed
    }
}

pub fn apply_case(style: CaseStyle, s: &str) -> String {
    match style {
        CaseStyle::Upper => s.to_uppercase(),
        CaseStyle::Lower => s.to_lowercase(),
        CaseStyle::Title => s.split(' ').map(title_case).collect::<Vec<_>>().join(" "),
        CaseStyle::Mixed => s.to_string(),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn normalize_collapses_renderings() {
        assert_eq!(normalize_v1("Alice Chen"), "alicechen");
        assert_eq!(normalize_v1("CHEN/ALICE"), "chenalice");
        assert_eq!(normalize_v1("+1 (212) 555-0147"), "12125550147");
        assert_eq!(normalize_v1("alice.chen@x.com"), "alicechenxcom");
        assert_eq!(normalize_v1("Ａｌｉｃｅ"), "alice"); // NFKC fullwidth
    }

    #[test]
    fn dates() {
        for s in [
            "1987-03-14",
            "03/14/1987",
            "14/03/1987",
            "3/14/1987",
            "14.03.1987",
            "March 14, 1987",
            "14 Mar 1987",
            "14MAR87",
            "19870314",
        ] {
            assert_eq!(parse_date_loose(s).as_deref(), Some("1987-03-14"), "{s}");
        }
        assert_eq!(parse_date_loose("not a date"), None);
    }

    #[test]
    fn canonical_forms() {
        assert_eq!(
            canonical(PiiType::PersonName, "  aLICE   chen "),
            "Alice Chen"
        );
        assert_eq!(canonical(PiiType::Phone, "(212) 555-0147"), "+12125550147");
        assert_eq!(
            canonical(PiiType::CardPan, "4539 8721 0045 1182"),
            "4539872100451182"
        );
        assert_eq!(
            canonical(PiiType::Email, "Alice.Chen@Example.COM"),
            "alice.chen@example.com"
        );
        assert_eq!(canonical(PiiType::CardExpiry, "1239"), "12/39");
    }

    #[test]
    fn case_styles() {
        assert_eq!(case_style("ALICE CHEN"), CaseStyle::Upper);
        assert_eq!(case_style("alice"), CaseStyle::Lower);
        assert_eq!(case_style("Alice Chen"), CaseStyle::Title);
        assert_eq!(case_style("aLiCe"), CaseStyle::Mixed);
        assert_eq!(apply_case(CaseStyle::Upper, "Dana Cohen"), "DANA COHEN");
    }
}
