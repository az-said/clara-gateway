//! Egress DLP tap (ADR 0015). Keyed digests of normalized real variants;
//! the router never sees a real PAN.

use crate::commonv1::{MappingEntry, VariantDigestSet};
use crate::detect::deterministic;
use crate::maskv1::{EgressHit, KeyMaterial};
use crate::normalize::{normalize_v1, NORMALIZATION_VERSION};
use crate::rng::hmac;
use crate::types::PiiType;
use base64::Engine as _;
use percent_encoding::percent_decode_str;
use std::collections::HashSet;

pub fn digest_of(key: &[u8], variant: &str) -> Vec<u8> {
    hmac(key, &[normalize_v1(variant).as_bytes()]).to_vec()
}

pub fn compute_digests(mappings: &[MappingEntry], keys: &KeyMaterial) -> VariantDigestSet {
    let key = if !keys.task_key.is_empty() {
        &keys.task_key
    } else {
        &keys.persona_key
    };
    let mut seen = HashSet::new();
    let mut digests = Vec::new();
    for e in mappings {
        // Only *real* variants are digested. Surrogates may travel in the clear.
        for v in &e.real_variants {
            if v.is_empty() {
                continue;
            }
            let d = digest_of(key, v);
            if seen.insert(d.clone()) {
                digests.push(d);
            }
        }
    }
    VariantDigestSet {
        digest_key_id: hex::encode(&hmac(key, &[b"digest-key-id"])[..8]),
        normalization_version: NORMALIZATION_VERSION,
        digests,
    }
}

pub struct ScanOut {
    pub hits: Vec<EgressHit>,
    pub blocked: bool,
}

/// Scan an agent-bound payload. Candidates: deterministic spans, capitalised
/// runs, digit runs, URL-decoded and base64-decoded segments.
pub fn scan(payload: &[u8], digests: &VariantDigestSet, keys: &KeyMaterial) -> ScanOut {
    if digests.normalization_version != 0 && digests.normalization_version != NORMALIZATION_VERSION
    {
        return ScanOut {
            hits: vec![],
            blocked: false,
        };
    }
    let key = if !keys.task_key.is_empty() {
        &keys.task_key
    } else {
        &keys.persona_key
    };
    let set: HashSet<Vec<u8>> = digests.digests.iter().cloned().collect();
    let text = String::from_utf8_lossy(payload);
    let mut hits = Vec::new();
    let mut seen_off = HashSet::new();

    let mut consider = |start: usize, end: usize, raw: &str, ty: PiiType| {
        if raw.is_empty() || end <= start {
            return;
        }
        let d = digest_of(key, raw);
        if set.contains(&d) && seen_off.insert(start) {
            hits.push(EgressHit {
                start: start as u32,
                end: end as u32,
                r#type: ty as i32,
                matched_digest_hex: hex::encode(&d),
            });
        }
    };

    // Deterministic spans on the raw text and on URL-decoded text.
    for (src, offset_map) in expand_views(&text) {
        for sp in deterministic::detect(&src) {
            let (s, e) = map_range(&offset_map, sp.start, sp.end);
            consider(s, e, sp.text(&src), sp.ty);
        }
        for c in crate::detect::candidates::propose(&src) {
            let (s, e) = map_range(&offset_map, c.start, c.end);
            consider(s, e, &c.text, c.hint.unwrap_or(PiiType::Unspecified));
        }
    }

    hits.sort_by_key(|h| h.start);
    let blocked = !hits.is_empty();
    ScanOut { hits, blocked }
}

/// Views of the payload the tap must also search: raw, URL-decoded, and
/// each base64-looking token decoded. `offset_map[i]` is the original
/// offset of decoded byte i (best-effort; decoded views map to 0).
fn expand_views(text: &str) -> Vec<(String, Vec<usize>)> {
    let mut views = vec![(text.to_string(), (0..text.len()).collect())];
    if let Ok(dec) = percent_decode_str(text).decode_utf8() {
        if dec.as_ref() != text {
            views.push((dec.into_owned(), vec![]));
        }
    }
    // Base64 tokens ≥ 8 chars.
    let mut start = None;
    for (i, c) in text.char_indices() {
        let b64 = c.is_ascii_alphanumeric() || c == '+' || c == '/' || c == '=';
        if b64 && start.is_none() {
            start = Some(i);
        }
        if !b64 {
            if let Some(s) = start.take() {
                push_b64(&mut views, text, s, i);
            }
        }
    }
    if let Some(s) = start {
        push_b64(&mut views, text, s, text.len());
    }
    views
}

fn push_b64(views: &mut Vec<(String, Vec<usize>)>, text: &str, s: usize, e: usize) {
    let tok = &text[s..e];
    if tok.len() < 8 || tok.len() % 4 != 0 {
        return;
    }
    if let Ok(bytes) = base64::engine::general_purpose::STANDARD.decode(tok) {
        if let Ok(s) = String::from_utf8(bytes) {
            if s.chars().any(|c| c.is_ascii_alphanumeric()) {
                views.push((s, vec![]));
            }
        }
    }
}

fn map_range(map: &[usize], start: usize, end: usize) -> (usize, usize) {
    if map.is_empty() || start >= map.len() {
        return (start, end);
    }
    let s = map[start];
    let e = map.get(end.saturating_sub(1)).copied().unwrap_or(s) + 1;
    (s, e)
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::commonv1::SurrogateScope;
    use crate::mapping::build_entry;

    fn keys() -> KeyMaterial {
        KeyMaterial {
            persona_key: b"pk".repeat(16),
            task_key: b"tk".repeat(16),
        }
    }

    #[test]
    fn blocks_real_name_in_json_and_base64() {
        let e = build_entry(
            PiiType::PersonName,
            SurrogateScope::Persona,
            "Alice Chen",
            "Dana Cohen",
        );
        let d = compute_digests(&[e], &keys());
        let raw = br#"{"traveler":"Alice Chen"}"#;
        assert!(scan(raw, &d, &keys()).blocked);
        let b64 = base64::engine::general_purpose::STANDARD.encode("Alice Chen");
        assert!(scan(b64.as_bytes(), &d, &keys()).blocked);
        assert!(!scan(br#"{"traveler":"Dana Cohen"}"#, &d, &keys()).blocked);
    }

    #[test]
    fn same_digest_across_renderings() {
        let k = keys();
        // v1 keeps letter order, so ticket LAST/FIRST is a *different*
        // digest — that is why we hash every variant, not just canonical.
        assert_eq!(
            digest_of(&k.task_key, "Alice Chen"),
            digest_of(&k.task_key, "alice  chen")
        );
        assert_eq!(
            digest_of(&k.task_key, "+1 (212) 555-0147"),
            digest_of(&k.task_key, "1-212-555-0147")
        );
    }
}
