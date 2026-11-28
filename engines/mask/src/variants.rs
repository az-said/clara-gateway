//! Variant expansion (spec §6.2 "canonical + variants").
//!
//! For each mapping we store the canonical value and the set of renderings
//! a site, an agent or a ticket might use. Outbound masking scans for real
//! variants; inbound detokenization scans for surrogate variants. The Go
//! canary gate (`internal/canary/variants.go`) is the CI mirror of this
//! list; `testdata/golden/variants.json` pins both.

use crate::normalize::{digits_only, parse_date_loose};
use crate::types::PiiType;
use std::collections::BTreeSet;

/// Expand a canonical value into its renderings. The canonical value is
/// always the first element. Matching is case-insensitive downstream, so
/// case variants are not enumerated here.
pub fn expand(t: PiiType, canonical: &str) -> Vec<String> {
    let mut out: Vec<String> = vec![canonical.to_string()];
    match t {
        PiiType::PersonName => expand_name(canonical, &mut out),
        PiiType::Email => {
            out.push(percent_encode_at(canonical));
            if let Some(at) = canonical.find('@') {
                out.push(format!("{} at {}", &canonical[..at], &canonical[at + 1..]));
            }
        }
        PiiType::Phone => expand_phone(canonical, &mut out),
        PiiType::CardPan => {
            let d = digits_only(canonical);
            out.push(d.clone());
            if d.len() == 16 {
                let g = [&d[0..4], &d[4..8], &d[8..12], &d[12..16]];
                out.push(g.join(" "));
                out.push(g.join("-"));
                out.push(g.join("."));
            } else if d.len() == 15 {
                // Amex 4-6-5
                out.push(format!("{} {} {}", &d[0..4], &d[4..10], &d[10..15]));
                out.push(format!("{}-{}-{}", &d[0..4], &d[4..10], &d[10..15]));
            }
        }
        PiiType::DateOfBirth => expand_date(canonical, &mut out),
        PiiType::PassportNumber
        | PiiType::NationalId
        | PiiType::BookingReference
        | PiiType::LoyaltyNumber => {
            if canonical.len() > 4 {
                out.push(format!("{} {}", &canonical[..1], &canonical[1..]));
            }
            if canonical.len() == 9 {
                out.push(format!(
                    "{} {} {}",
                    &canonical[..3],
                    &canonical[3..6],
                    &canonical[6..]
                ));
            }
        }
        PiiType::Iban => {
            let compact: String = canonical.chars().filter(|c| c.is_alphanumeric()).collect();
            out.push(compact.clone());
            out.push(
                compact
                    .as_bytes()
                    .chunks(4)
                    .map(|c| std::str::from_utf8(c).unwrap_or(""))
                    .collect::<Vec<_>>()
                    .join(" "),
            );
        }
        PiiType::StreetAddress => {
            for (long, short) in STREET_ABBREV {
                if let Some(stem) = canonical.strip_suffix(&format!(" {long}")) {
                    out.push(format!("{stem} {short}"));
                }
                if let Some(stem) = canonical.strip_suffix(&format!(" {short}")) {
                    out.push(format!("{stem} {long}"));
                }
            }
        }
        _ => {}
    }
    dedupe_keep_order(out)
}

fn expand_name(canonical: &str, out: &mut Vec<String>) {
    let parts: Vec<&str> = canonical.split_whitespace().collect();
    if parts.len() < 2 {
        return;
    }
    let given = parts[0];
    let family = parts[parts.len() - 1];
    let gi = given
        .chars()
        .next()
        .map(|c| c.to_string())
        .unwrap_or_default();
    let fi = family
        .chars()
        .next()
        .map(|c| c.to_string())
        .unwrap_or_default();
    out.extend([
        format!("{family}, {given}"),
        format!("{family}/{given}"),
        format!("{given} {fi}."),
        format!("{gi}. {family}"),
        format!("{given}{family}"),
        format!("{given}.{family}"),
        format!("{given}_{family}"),
        format!("{family} {given}"),
        family.to_string(),
        given.to_string(),
    ]);
    if parts.len() > 2 {
        // Drop middle names: "Alice Mei Chen" → "Alice Chen".
        out.push(format!("{given} {family}"));
        // Ticket form with all given names: CHEN/ALICE MEI
        out.push(format!("{}/{}", family, parts[..parts.len() - 1].join(" ")));
    }
}

fn expand_phone(canonical: &str, out: &mut Vec<String>) {
    let d = digits_only(canonical);
    out.push(d.clone());
    if d.len() == 11 && d.starts_with('1') {
        let nat = &d[1..];
        let (a, b, l) = (&nat[0..3], &nat[3..6], &nat[6..]);
        out.extend([
            format!("({a}) {b}-{l}"),
            format!("{a}-{b}-{l}"),
            format!("{a}.{b}.{l}"),
            format!("{a} {b} {l}"),
            format!("+1 {a} {b} {l}"),
            format!("+1-{a}-{b}-{l}"),
            format!("+1 ({a}) {b}-{l}"),
            format!("1-{a}-{b}-{l}"),
            nat.to_string(),
        ]);
    } else if d.len() > 10 {
        // Generic international: +CC rest, spaced in 3s.
        out.push(format!("+{d}"));
        out.push(format!("00{d}"));
    }
}

fn expand_date(canonical: &str, out: &mut Vec<String>) {
    let Some(iso) = parse_date_loose(canonical) else {
        return;
    };
    let Ok(d) = time::Date::parse(
        &iso,
        &time::macros::format_description!("[year]-[month]-[day]"),
    ) else {
        return;
    };
    let (y, m, day) = (d.year(), d.month() as u8, d.day());
    let month_long = month_name(m);
    let month_short = &month_long[..3];
    let yy = y % 100;
    out.extend([
        iso.clone(),
        format!("{m:02}/{day:02}/{y}"),
        format!("{day:02}/{m:02}/{y}"),
        format!("{m}/{day}/{y}"),
        format!("{day}/{m}/{y}"),
        format!("{day:02}.{m:02}.{y}"),
        format!("{day:02}-{m:02}-{y}"),
        format!("{y}/{m:02}/{day:02}"),
        format!("{month_long} {day}, {y}"),
        format!("{day} {month_long} {y}"),
        format!("{month_short} {day}, {y}"),
        format!("{day:02} {month_short} {y}"),
        format!("{day} {month_short} {y}"),
        format!("{day:02}{}{yy:02}", month_short.to_uppercase()),
        format!("{day:02}{}{y}", month_short.to_uppercase()),
        format!("{y}{m:02}{day:02}"),
        format!("{m:02}/{day:02}/{yy:02}"),
    ]);
}

fn month_name(m: u8) -> &'static str {
    [
        "January",
        "February",
        "March",
        "April",
        "May",
        "June",
        "July",
        "August",
        "September",
        "October",
        "November",
        "December",
    ][(m as usize).saturating_sub(1).min(11)]
}

fn percent_encode_at(s: &str) -> String {
    s.replace('@', "%40")
}

const STREET_ABBREV: &[(&str, &str)] = &[
    ("Lane", "Ln"),
    ("Avenue", "Ave"),
    ("Road", "Rd"),
    ("Court", "Ct"),
    ("Drive", "Dr"),
    ("Terrace", "Ter"),
    ("Street", "St"),
    ("Boulevard", "Blvd"),
    ("Place", "Pl"),
];

fn dedupe_keep_order(xs: Vec<String>) -> Vec<String> {
    let mut seen = BTreeSet::new();
    xs.into_iter()
        .filter(|x| !x.trim().is_empty() && seen.insert(x.to_lowercase()))
        .collect()
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn name_variants_cover_ticket_forms() {
        let v = expand(PiiType::PersonName, "Alice Chen");
        for want in [
            "Alice Chen",
            "Chen, Alice",
            "Chen/Alice",
            "A. Chen",
            "Alice C.",
            "AliceChen",
            "Chen",
        ] {
            assert!(v.iter().any(|x| x == want), "missing {want}: {v:?}");
        }
    }

    #[test]
    fn date_variants() {
        let v = expand(PiiType::DateOfBirth, "1987-03-14");
        for want in [
            "03/14/1987",
            "14/03/1987",
            "March 14, 1987",
            "14MAR87",
            "19870314",
        ] {
            assert!(v.iter().any(|x| x == want), "missing {want}: {v:?}");
        }
    }

    #[test]
    fn phone_variants() {
        let v = expand(PiiType::Phone, "+12125550147");
        for want in [
            "(212) 555-0147",
            "212.555.0147",
            "2125550147",
            "+1 212 555 0147",
        ] {
            assert!(v.iter().any(|x| x == want), "missing {want}: {v:?}");
        }
    }
}
