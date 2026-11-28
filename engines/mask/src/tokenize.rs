//! Text tokenize / detokenize (spec §6.2–§6.4).

use crate::commonv1::{MappingEntry, SurrogateScope};
use crate::detect::{DetectError, Pipeline, Span};
use crate::generate;
use crate::mapping::{self, build_entry, Direction};
use crate::maskv1::{DetectorOptions, DetokenizeTarget, KeyMaterial, SiteContext};
use crate::types::{DetectorMode, PiiType};

pub struct TokenizeOut {
    pub masked_text: String,
    pub spans: Vec<Span>,
    pub new_entries: Vec<MappingEntry>,
    pub detector_mode: DetectorMode,
}

pub struct DetokenizeOut {
    pub real_text: String,
    pub replaced: Vec<Span>,
    pub unmatched_suspicious: Vec<Span>,
}

pub fn tokenize(
    pipeline: &Pipeline,
    text: &str,
    site: Option<&SiteContext>,
    opts: &DetectorOptions,
    keys: &KeyMaterial,
    existing: &[MappingEntry],
    forbidden: &[String],
) -> Result<TokenizeOut, DetectError> {
    let (spans, mode) = pipeline.detect(text, site, opts)?;
    let mut entries = existing.to_vec();
    let mut new_entries = Vec::new();

    for sp in &spans {
        if sp.ty.is_secret() {
            continue;
        }
        let raw = sp.text(text);
        let canon = crate::normalize::canonical(sp.ty, raw);
        let overlaps_existing = entries.iter().any(|e| {
            e.r#type == sp.ty as i32
                && (crate::normalize::canonical(sp.ty, &e.real_canonical) == canon
                    || e.real_variants.iter().any(|v| {
                        let a = raw.to_lowercase();
                        let b = v.to_lowercase();
                        a == b || a.contains(&b) || b.contains(&a)
                    }))
        });
        if overlaps_existing {
            continue;
        }
        let scope = SurrogateScope::Task;
        let key = if keys.task_key.is_empty() {
            &keys.persona_key
        } else {
            &keys.task_key
        };
        let sur = generate::generate_task_surrogate(sp.ty, raw, key, &entries, forbidden)
            .map_err(|e| DetectError::Classifier(e.to_string()))?;
        let entry = build_entry(sp.ty, scope, raw, &sur);
        entries.push(entry.clone());
        new_entries.push(entry);
    }

    // Outbound AC over all real variants, then redact secrets the AC would
    // not have a mapping for.
    let (mut masked, _) = mapping::replace(text, &entries, Direction::Tokenize);
    masked = redact_secrets(&masked, &spans, text);

    Ok(TokenizeOut {
        masked_text: masked,
        spans,
        new_entries,
        detector_mode: mode,
    })
}

fn redact_secrets(masked: &str, spans: &[Span], original: &str) -> String {
    // Re-run secret redaction on the *original* offsets only if those
    // substrings still appear (they were not already swapped).
    let mut out = masked.to_string();
    for sp in spans.iter().filter(|s| s.ty.is_secret()) {
        let raw = sp.text(original);
        let placeholder = format!("[REDACTED:{}]", sp.ty.label());
        out = out.replace(raw, &placeholder);
    }
    out
}

pub fn detokenize(
    text: &str,
    mappings: &[MappingEntry],
    target: DetokenizeTarget,
) -> DetokenizeOut {
    let (real_text, replaced) = mapping::replace(text, mappings, Direction::Detokenize);
    let unmatched = if matches!(
        target,
        DetokenizeTarget::FormField | DetokenizeTarget::AgentFinalMessage
    ) {
        suspicious_unmatched(&real_text, mappings)
    } else {
        vec![]
    };
    DetokenizeOut {
        real_text,
        replaced,
        unmatched_suspicious: unmatched,
    }
}

/// Name-like or ID-shaped strings that did not match any mapping variant
/// (§6.4). The caller must raise policy.ask rather than pass them through.
fn suspicious_unmatched(text: &str, mappings: &[MappingEntry]) -> Vec<Span> {
    let cands = crate::detect::candidates::propose(text);
    let mut out = Vec::new();
    for c in cands {
        let already = mappings.iter().any(|e| {
            e.real_variants
                .iter()
                .any(|v| v.eq_ignore_ascii_case(&c.text))
                || e.surrogate_variants
                    .iter()
                    .any(|v| v.eq_ignore_ascii_case(&c.text))
        });
        if already {
            continue;
        }
        let ty = match c.hint {
            Some(PiiType::PersonName) if c.text.split_whitespace().count() >= 2 => {
                PiiType::PersonName
            }
            Some(PiiType::StreetAddress) => PiiType::StreetAddress,
            _ if c.text.chars().any(|ch| ch.is_ascii_digit())
                && c.text.chars().any(|ch| ch.is_ascii_alphabetic())
                && c.text.len() >= 6 =>
            {
                PiiType::PassportNumber
            }
            _ => continue,
        };
        out.push(Span {
            start: c.start,
            end: c.end,
            ty,
            confidence: 0.4,
            stage: crate::types::DetectionStage::Candidate,
            rule_field: String::new(),
        });
    }
    out
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::detect::rules::RuleSet;
    use std::sync::Arc;

    fn pipe() -> Pipeline {
        Pipeline::new(
            Arc::new(RuleSet::empty()),
            Some(Arc::new(crate::detect::classifier::TestClassifier)),
        )
    }

    fn keys() -> KeyMaterial {
        KeyMaterial {
            persona_key: b"pk".repeat(16),
            task_key: b"tk".repeat(16),
        }
    }

    #[test]
    fn tokenize_then_detokenize_name_and_email() {
        let p = pipe();
        let opts = DetectorOptions {
            deterministic_only: false,
            ..Default::default()
        };
        let text = "Book for Alice Chen, email alice.chen@example.com";
        let out = tokenize(&p, text, None, &opts, &keys(), &[], &[]).unwrap();
        assert!(
            !out.masked_text.contains("Alice Chen"),
            "{}",
            out.masked_text
        );
        assert!(
            !out.masked_text.contains("alice.chen@example.com"),
            "{}",
            out.masked_text
        );
        assert!(out.new_entries.len() >= 2);

        let back = detokenize(
            &out.masked_text,
            &out.new_entries,
            DetokenizeTarget::AgentFinalMessage,
        );
        assert!(back.real_text.contains("Alice Chen"), "{}", back.real_text);
        assert!(
            back.real_text.contains("alice.chen@example.com"),
            "{}",
            back.real_text
        );
    }

    #[test]
    fn secrets_are_redacted_not_surrogated() {
        let p = pipe();
        let opts = DetectorOptions {
            deterministic_only: true,
            ..Default::default()
        };
        let out = tokenize(&p, "password: hunter22!", None, &opts, &keys(), &[], &[]).unwrap();
        assert!(
            out.masked_text.contains("[REDACTED:CREDENTIAL_PASSWORD]"),
            "{}",
            out.masked_text
        );
        assert!(out.new_entries.is_empty());
    }

    #[test]
    fn existing_persona_is_reused() {
        let p = pipe();
        let e = build_entry(
            PiiType::PersonName,
            SurrogateScope::Persona,
            "Alice Chen",
            "Dana Cohen",
        );
        let opts = DetectorOptions {
            deterministic_only: false,
            ..Default::default()
        };
        let out = tokenize(&p, "Traveler Alice Chen", None, &opts, &keys(), &[e], &[]).unwrap();
        assert!(
            out.masked_text.contains("Dana Cohen"),
            "{}",
            out.masked_text
        );
        assert!(!out
            .new_entries
            .iter()
            .any(|n| n.r#type == PiiType::PersonName as i32));
    }
}
