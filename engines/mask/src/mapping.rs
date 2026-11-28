//! Mapping table helpers: build entries, Aho-Corasick replace with
//! case-preserving counterpart variants (spec §6.2).

use crate::commonv1::{MappingEntry, SurrogateScope};
use crate::normalize::{apply_case, case_style};
use crate::rng::hmac;
use crate::types::PiiType;
use crate::variants;
use aho_corasick::{AhoCorasick, MatchKind};

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Direction {
    /// Real variants → surrogate counterparts (outbound).
    Tokenize,
    /// Surrogate variants → real counterparts (inbound).
    Detokenize,
}

pub fn build_entry(
    ty: PiiType,
    scope: SurrogateScope,
    real: &str,
    surrogate: &str,
) -> MappingEntry {
    let real_c = crate::normalize::canonical(ty, real);
    let sur_c = crate::normalize::canonical(ty, surrogate);
    MappingEntry {
        entry_id: hex::encode(
            &hmac(
                sur_c.as_bytes(),
                &[ty.label().as_bytes(), real_c.as_bytes()],
            )[..16],
        ),
        r#type: ty as i32,
        scope: scope as i32,
        real_canonical: real_c.clone(),
        real_variants: variants::expand(ty, &real_c),
        surrogate_canonical: sur_c.clone(),
        surrogate_variants: variants::expand(ty, &sur_c),
        created_at: None,
    }
}

/// Replace every needle in `text` using the mapping table. Longest match
/// wins. The replacement is the counterpart variant at the same index
/// when possible, with the matched span's case style applied.
pub fn replace(
    text: &str,
    entries: &[MappingEntry],
    dir: Direction,
) -> (String, Vec<crate::detect::Span>) {
    let mut needles: Vec<String> = Vec::new();
    let mut meta: Vec<(usize, usize)> = Vec::new(); // (entry_idx, variant_idx)
    for (ei, e) in entries.iter().enumerate() {
        let src = match dir {
            Direction::Tokenize => &e.real_variants,
            Direction::Detokenize => &e.surrogate_variants,
        };
        for (vi, v) in src.iter().enumerate() {
            if v.is_empty() {
                continue;
            }
            needles.push(v.clone());
            meta.push((ei, vi));
        }
    }
    if needles.is_empty() {
        return (text.to_string(), vec![]);
    }
    let ac = AhoCorasick::builder()
        .ascii_case_insensitive(true)
        .match_kind(MatchKind::LeftmostLongest)
        .build(&needles)
        .expect("valid patterns");

    let mut out = String::with_capacity(text.len());
    let mut replaced = Vec::new();
    let mut last = 0usize;
    for m in ac.find_iter(text) {
        if m.start() < last {
            continue;
        }
        out.push_str(&text[last..m.start()]);
        let (ei, vi) = meta[m.pattern().as_usize()];
        let e = &entries[ei];
        let dst = match dir {
            Direction::Tokenize => &e.surrogate_variants,
            Direction::Detokenize => &e.real_variants,
        };
        let counterpart = dst.get(vi).cloned().unwrap_or_else(|| match dir {
            Direction::Tokenize => e.surrogate_canonical.clone(),
            Direction::Detokenize => e.real_canonical.clone(),
        });
        let styled = apply_case(case_style(&text[m.start()..m.end()]), &counterpart);
        let start = out.len();
        out.push_str(&styled);
        replaced.push(crate::detect::Span {
            start,
            end: out.len(),
            ty: PiiType::try_from(e.r#type).unwrap_or(PiiType::Unspecified),
            confidence: 1.0,
            stage: crate::types::DetectionStage::Unspecified,
            rule_field: String::new(),
        });
        last = m.end();
    }
    out.push_str(&text[last..]);
    (out, replaced)
}

/// True if `value` (canonicalized) already exists as a real or surrogate
/// in `entries`, or equals something in `forbidden`.
pub fn collides(value: &str, ty: PiiType, entries: &[MappingEntry], forbidden: &[String]) -> bool {
    let c = crate::normalize::canonical(ty, value);
    let n = crate::normalize::normalize_v1(&c);
    if forbidden
        .iter()
        .any(|f| crate::normalize::normalize_v1(f) == n)
    {
        return true;
    }
    entries.iter().any(|e| {
        crate::normalize::normalize_v1(&e.real_canonical) == n
            || crate::normalize::normalize_v1(&e.surrogate_canonical) == n
    })
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn ticket_form_round_trip() {
        let e = build_entry(
            PiiType::PersonName,
            SurrogateScope::Persona,
            "Alice Chen",
            "Dana Cohen",
        );
        let (masked, _) = replace("Passenger CHEN/ALICE", &[e.clone()], Direction::Tokenize);
        assert_eq!(masked, "Passenger COHEN/DANA");
        let (real, _) = replace(&masked, &[e], Direction::Detokenize);
        assert_eq!(real, "Passenger CHEN/ALICE");
    }
}
