//! Incremental DOM-delta masking (§6.3). Deterministic stage always runs,
//! even when the per-frame neural budget is exhausted.

use crate::commonv1::MappingEntry;
use crate::detect::{DetectError, Pipeline};
use crate::maskv1::{DetectorOptions, DomNode, KeyMaterial, SiteContext};
use crate::tokenize;
use crate::types::DetectorMode;
use sha2::{Digest, Sha256};

const MASKABLE_ATTRS: &[&str] = &["value", "placeholder", "alt", "title", "href"];

pub struct DomOut {
    pub masked: Vec<DomNode>,
    pub new_entries: Vec<MappingEntry>,
    pub detector_mode: DetectorMode,
    pub degraded: bool,
    pub degraded_reasons: Vec<String>,
}

pub fn mask_nodes(
    pipeline: &Pipeline,
    nodes: &[DomNode],
    site: Option<&SiteContext>,
    opts: &DetectorOptions,
    keys: &KeyMaterial,
    existing: &[MappingEntry],
    classify_budget: u32,
) -> Result<DomOut, DetectError> {
    let mut existing = existing.to_vec();
    let mut new_entries = Vec::new();
    let mut masked = Vec::new();
    let mut degraded = false;
    let mut reasons = Vec::new();
    let mut classified = 0u32;
    let budget = if classify_budget == 0 {
        u32::MAX
    } else {
        classify_budget
    };

    for n in nodes {
        if is_canvas_or_auth_image(n) {
            degraded = true;
            reasons.push(format!("node {} blurred (canvas/img)", n.node_id));
        }
        let mut node_opts = opts.clone();
        if classified >= budget && !opts.deterministic_only {
            node_opts.deterministic_only = true;
            degraded = true;
            if !reasons.iter().any(|r| r.contains("budget")) {
                reasons
                    .push("classify_budget exhausted; remaining nodes deterministic-only".into());
            }
        }
        let mut out_node = n.clone();
        if !n.text.is_empty() {
            let t = tokenize::tokenize(pipeline, &n.text, site, &node_opts, keys, &existing, &[])?;
            out_node.text = t.masked_text;
            existing.extend(t.new_entries.iter().cloned());
            new_entries.extend(t.new_entries);
            classified = classified.saturating_add(1);
        }
        let keys_list: Vec<String> = n.attributes.keys().cloned().collect();
        for k in keys_list {
            if !maskable_attr(&k) {
                continue;
            }
            let Some(v) = n.attributes.get(&k) else {
                continue;
            };
            if v.is_empty() {
                continue;
            }
            let to_mask = if k.eq_ignore_ascii_case("href") {
                query_and_path(v)
            } else {
                v.clone()
            };
            let t = tokenize::tokenize(pipeline, &to_mask, site, &node_opts, keys, &existing, &[])?;
            existing.extend(t.new_entries.iter().cloned());
            new_entries.extend(t.new_entries);
            if k.eq_ignore_ascii_case("href") {
                out_node
                    .attributes
                    .insert(k, stitch_href(v, &t.masked_text));
            } else {
                out_node.attributes.insert(k, t.masked_text);
            }
            classified = classified.saturating_add(1);
        }
        out_node.content_hash =
            sha256(format!("{}{}", out_node.text, attr_fingerprint(&out_node)).as_bytes());
        masked.push(out_node);
    }

    let mode = if classified > budget && opts.deterministic_only == false {
        // Mixed: report full mode but degraded=true (budget path is requested
        // deterministic-only for the overflow, not a silent fallback).
        if opts.jev_enabled {
            DetectorMode::WhitelistDeterministicLayaJev
        } else {
            DetectorMode::WhitelistDeterministicLaya
        }
    } else if opts.deterministic_only {
        DetectorMode::DeterministicOnlyRequested
    } else {
        DetectorMode::WhitelistDeterministicLaya
    };

    Ok(DomOut {
        masked,
        new_entries,
        detector_mode: mode,
        degraded,
        degraded_reasons: reasons,
    })
}

fn maskable_attr(k: &str) -> bool {
    let k = k.to_ascii_lowercase();
    MASKABLE_ATTRS.contains(&k.as_str()) || k.starts_with("aria-") || k.starts_with("data-")
}

fn is_canvas_or_auth_image(n: &DomNode) -> bool {
    let tag = n
        .attributes
        .get("data-tag")
        .map(|s| s.to_ascii_lowercase())
        .unwrap_or_default();
    tag == "canvas"
        || tag == "img"
        || n.attributes.contains_key("data-clara-blur")
        || n.attributes
            .get("src")
            .map(|s| s.starts_with("blob:") || s.contains("/account/"))
            .unwrap_or(false)
}

fn query_and_path(href: &str) -> String {
    href.split_once('?')
        .map(|(_, q)| q.to_string())
        .unwrap_or_else(|| href.to_string())
}

fn stitch_href(original: &str, masked_query_or_whole: &str) -> String {
    if let Some((base, _)) = original.split_once('?') {
        format!("{base}?{masked_query_or_whole}")
    } else {
        masked_query_or_whole.to_string()
    }
}

fn attr_fingerprint(n: &DomNode) -> String {
    let mut ks: Vec<_> = n
        .attributes
        .iter()
        .map(|(k, v)| format!("{k}={v}"))
        .collect();
    ks.sort();
    ks.join("&")
}

fn sha256(b: &[u8]) -> Vec<u8> {
    Sha256::digest(b).to_vec()
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::detect::rules::RuleSet;
    use std::sync::Arc;

    #[test]
    fn masks_text_and_value_attr() {
        let p = Pipeline::new(
            Arc::new(RuleSet::empty()),
            Some(Arc::new(crate::detect::classifier::TestClassifier)),
        );
        let mut attrs = std::collections::HashMap::new();
        attrs.insert("value".into(), "alice.chen@example.com".into());
        let n = DomNode {
            node_id: 1,
            text: "Hello Alice Chen".into(),
            attributes: attrs,
            content_hash: vec![],
        };
        let keys = KeyMaterial {
            persona_key: b"pk".repeat(16),
            task_key: b"tk".repeat(16),
        };
        let out = mask_nodes(&p, &[n], None, &DetectorOptions::default(), &keys, &[], 0).unwrap();
        assert!(!out.masked[0].text.contains("Alice Chen"));
        assert!(!out.masked[0].attributes["value"].contains("alice.chen"));
        assert!(!out.masked[0].content_hash.is_empty());
    }
}
