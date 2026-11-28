//! Detection pipeline (spec §6.1, ADR 0007). Ordered, auditable,
//! fail-closed.
//!
//! 1. per-site field whitelists decide for declared fields;
//! 2. deterministic validators (probability 1);
//! 3. high-recall candidate proposer;
//! 4. Laya (ONNX) classifies candidates in context;
//! 5. Jev second opinion for low-confidence candidates (tenant opt-in);
//! 6. per-tenant / per-employee overrides.
//!
//! If the neural stage is required and unavailable, [`Pipeline::detect`]
//! returns [`DetectError::ModelUnavailable`]. It never degrades to
//! regex-only on its own; `DetectorMode` on every result says what ran.

pub mod candidates;
pub mod classifier;
pub mod deterministic;
#[cfg(feature = "grpc")]
pub mod jev;
#[cfg(feature = "ort")]
pub mod laya;
pub mod rules;

use crate::maskv1::{DetectorOptions, SiteContext};
use crate::types::{DetectionStage, DetectorMode, PiiType};
use classifier::{Candidate, SpanClassifier};
use rules::RuleSet;
use std::sync::Arc;

/// A detected span: half-open UTF-8 byte range into the input text.
#[derive(Debug, Clone, PartialEq)]
pub struct Span {
    pub start: usize,
    pub end: usize,
    pub ty: PiiType,
    pub confidence: f32,
    pub stage: DetectionStage,
    pub rule_field: String,
}

impl Span {
    pub fn text<'a>(&self, s: &'a str) -> &'a str {
        &s[self.start..self.end]
    }
    pub fn overlaps(&self, o: &Span) -> bool {
        self.start < o.end && o.start < self.end
    }
    fn priority(&self) -> u8 {
        match self.stage {
            DetectionStage::Override => 5,
            DetectionStage::SiteWhitelist => 4,
            DetectionStage::Deterministic => 3,
            DetectionStage::Jev => 2,
            DetectionStage::Laya => 1,
            _ => 0,
        }
    }
    pub fn to_proto(&self) -> crate::commonv1::Span {
        crate::commonv1::Span {
            start: self.start as u32,
            end: self.end as u32,
            r#type: self.ty as i32,
            confidence: self.confidence,
            stage: self.stage as i32,
            rule_field: self.rule_field.clone(),
        }
    }
}

#[derive(Debug, thiserror::Error)]
pub enum DetectError {
    #[error("neural detector unavailable: {0}. Refusing to fall back to deterministic-only (ADR 0007); request deterministic_only explicitly if that is intended")]
    ModelUnavailable(String),
    #[error("Jev second opinion enabled for this tenant but no Jev client is configured")]
    JevUnavailable,
    #[error("classifier failed: {0}")]
    Classifier(String),
}

/// Second-opinion client (TypeSafe Jev). Confirms or denies a candidate's
/// proposed type; never finds spans. Phase 7 wires the HTTP client.
pub trait SecondOpinion: Send + Sync {
    fn confirm(
        &self,
        text: &str,
        cand: &Candidate,
        proposed: PiiType,
    ) -> Result<Option<f32>, DetectError>;
}

/// Per-type acceptance thresholds for neural classifications.
#[derive(Debug, Clone)]
pub struct Thresholds {
    pub default: f32,
    /// Below `low` a neural label is discarded; between `low` and `high`
    /// it is "low confidence" and eligible for Jev.
    pub low: f32,
    pub high: f32,
    pub per_type: Vec<(PiiType, f32)>,
}

impl Default for Thresholds {
    fn default() -> Self {
        Self {
            default: 0.5,
            low: 0.35,
            high: 0.75,
            per_type: vec![(PiiType::PersonName, 0.55), (PiiType::StreetAddress, 0.5)],
        }
    }
}

impl Thresholds {
    fn accept(&self, t: PiiType) -> f32 {
        self.per_type
            .iter()
            .find(|(x, _)| *x == t)
            .map(|(_, v)| *v)
            .unwrap_or(self.default)
    }
}

/// The configured pipeline. Stateless per call; holds only configuration.
pub struct Pipeline {
    pub rules: Arc<RuleSet>,
    pub classifier: Option<Arc<dyn SpanClassifier>>,
    pub second_opinion: Option<Arc<dyn SecondOpinion>>,
    pub thresholds: Thresholds,
}

impl Pipeline {
    pub fn new(rules: Arc<RuleSet>, classifier: Option<Arc<dyn SpanClassifier>>) -> Self {
        Self {
            rules,
            classifier,
            second_opinion: None,
            thresholds: Thresholds::default(),
        }
    }

    /// Run the pipeline. Returns spans sorted by start, non-overlapping.
    pub fn detect(
        &self,
        text: &str,
        site: Option<&SiteContext>,
        opts: &DetectorOptions,
    ) -> Result<(Vec<Span>, DetectorMode), DetectError> {
        let mut spans: Vec<Span> = Vec::new();

        // 6 (applied first so they can veto): overrides.
        let never: Vec<(usize, usize)> = find_all_ci(text, &opts.never_mask);
        for (s, e, ty) in find_always(text, &opts.always_mask) {
            spans.push(Span {
                start: s,
                end: e,
                ty,
                confidence: 1.0,
                stage: DetectionStage::Override,
                rule_field: String::new(),
            });
        }

        // 1: site whitelist decides for declared fields.
        let mut field_decided = false;
        if let Some(site) = site {
            if let Some(rule) = self.rules.field_for(site) {
                field_decided = true;
                if rule.sensitive {
                    if let Some(ty) = rule.pii_type() {
                        if let Some((s, e)) = trimmed_range(text) {
                            spans.push(Span {
                                start: s,
                                end: e,
                                ty,
                                confidence: 1.0,
                                stage: DetectionStage::SiteWhitelist,
                                rule_field: rule.name.clone(),
                            });
                        }
                    }
                }
            }
        }

        let mode;
        if field_decided {
            // Rules decide; the classifier only runs on text outside
            // declared fields. Deterministic secrets are still caught so a
            // password pasted into a "name" field never reaches an agent.
            for d in deterministic::detect(text)
                .into_iter()
                .filter(|d| d.ty.is_secret())
            {
                spans.push(d);
            }
            mode = self.full_mode(opts);
        } else {
            // 2: deterministic.
            spans.extend(deterministic::detect(text));

            if opts.deterministic_only {
                mode = DetectorMode::DeterministicOnlyRequested;
            } else {
                // 3: candidates not already covered.
                let cands: Vec<Candidate> = candidates::propose(text)
                    .into_iter()
                    .filter(|c| !spans.iter().any(|s| s.start < c.end && c.start < s.end))
                    .collect();

                // 4: neural classification (fail closed).
                let classifier = self.classifier.as_ref().ok_or_else(|| {
                    DetectError::ModelUnavailable("no classifier configured".into())
                })?;
                let results = classifier
                    .classify(text, &cands)
                    .map_err(|e| DetectError::Classifier(e.to_string()))?;

                let jev = if opts.jev_enabled {
                    Some(
                        self.second_opinion
                            .as_ref()
                            .ok_or(DetectError::JevUnavailable)?,
                    )
                } else {
                    None
                };

                for (c, r) in cands.iter().zip(results.into_iter()) {
                    let Some(r) = r else { continue };
                    if r.ty == PiiType::Unspecified || r.confidence < self.thresholds.low {
                        continue;
                    }
                    let mut conf = r.confidence;
                    let mut stage = DetectionStage::Laya;
                    // 5: second opinion on low-confidence labels.
                    if let Some(j) = jev {
                        if conf < self.thresholds.high {
                            if let Some(p) = j.confirm(text, c, r.ty)? {
                                conf = p;
                                stage = DetectionStage::Jev;
                            }
                        }
                    }
                    if conf >= self.thresholds.accept(r.ty) {
                        spans.push(Span {
                            start: c.start,
                            end: c.end,
                            ty: r.ty,
                            confidence: conf,
                            stage,
                            rule_field: String::new(),
                        });
                    }
                }
                mode = self.full_mode(opts);
            }
        }

        // Apply never-mask vetoes, then resolve overlaps.
        spans.retain(|s| !never.iter().any(|(ns, ne)| s.start < *ne && *ns < s.end));
        Ok((resolve_overlaps(spans), mode))
    }

    fn full_mode(&self, opts: &DetectorOptions) -> DetectorMode {
        if opts.jev_enabled {
            DetectorMode::WhitelistDeterministicLayaJev
        } else {
            DetectorMode::WhitelistDeterministicLaya
        }
    }
}

/// Keep the highest-priority span on overlap; ties go to the longer span,
/// then the earlier one.
pub fn resolve_overlaps(mut spans: Vec<Span>) -> Vec<Span> {
    spans.sort_by(|a, b| {
        b.priority()
            .cmp(&a.priority())
            .then((b.end - b.start).cmp(&(a.end - a.start)))
            .then(a.start.cmp(&b.start))
    });
    let mut kept: Vec<Span> = Vec::new();
    for s in spans {
        if !kept.iter().any(|k| k.overlaps(&s)) {
            kept.push(s);
        }
    }
    kept.sort_by_key(|s| s.start);
    kept
}

fn trimmed_range(text: &str) -> Option<(usize, usize)> {
    let start = text.len() - text.trim_start().len();
    let end = text.trim_end().len();
    (end > start).then_some((start, end))
}

fn find_all_ci(text: &str, needles: &[String]) -> Vec<(usize, usize)> {
    let needles: Vec<&str> = needles
        .iter()
        .map(|s| s.as_str())
        .filter(|s| !s.is_empty())
        .collect();
    if needles.is_empty() {
        return vec![];
    }
    let ac = aho_corasick::AhoCorasick::builder()
        .ascii_case_insensitive(true)
        .match_kind(aho_corasick::MatchKind::LeftmostLongest)
        .build(&needles)
        .expect("valid patterns");
    ac.find_iter(text).map(|m| (m.start(), m.end())).collect()
}

/// `always_mask` entries are `value` or `TYPE:value`.
fn find_always(text: &str, entries: &[String]) -> Vec<(usize, usize, PiiType)> {
    let mut out = vec![];
    for e in entries {
        let (ty, val) = match e.split_once(':') {
            Some((t, v)) if PiiType::from_label(t).is_some() => {
                (PiiType::from_label(t).unwrap(), v)
            }
            _ => (PiiType::PersonName, e.as_str()),
        };
        for (s, e2) in find_all_ci(text, &[val.to_string()]) {
            out.push((s, e2, ty));
        }
    }
    out
}

#[cfg(test)]
mod tests {
    use super::*;
    use classifier::TestClassifier;

    fn pipeline(with_classifier: bool) -> Pipeline {
        let c: Option<Arc<dyn SpanClassifier>> =
            with_classifier.then(|| Arc::new(TestClassifier) as Arc<dyn SpanClassifier>);
        Pipeline::new(Arc::new(RuleSet::empty()), c)
    }

    #[test]
    fn fails_closed_without_classifier() {
        let p = pipeline(false);
        let err = p
            .detect("My name is Alice Chen", None, &DetectorOptions::default())
            .unwrap_err();
        assert!(matches!(err, DetectError::ModelUnavailable(_)));
    }

    #[test]
    fn deterministic_only_when_requested() {
        let p = pipeline(false);
        let (spans, mode) = p
            .detect(
                "mail alice@example.com",
                None,
                &DetectorOptions {
                    deterministic_only: true,
                    ..Default::default()
                },
            )
            .unwrap();
        assert_eq!(mode, DetectorMode::DeterministicOnlyRequested);
        assert_eq!(spans.len(), 1);
        assert_eq!(spans[0].ty, PiiType::Email);
    }

    #[test]
    fn jev_enabled_without_client_fails_closed() {
        let p = pipeline(true);
        let err = p
            .detect(
                "x",
                None,
                &DetectorOptions {
                    jev_enabled: true,
                    ..Default::default()
                },
            )
            .unwrap_err();
        assert!(matches!(err, DetectError::JevUnavailable));
    }

    #[test]
    fn never_mask_vetoes_and_always_mask_adds() {
        let p = pipeline(true);
        let opts = DetectorOptions {
            never_mask: vec!["Example Corp".into()],
            always_mask: vec!["BOOKING_REFERENCE:XK9P2Q".into(), "Project Nightjar".into()],
            ..Default::default()
        };
        let text = "Alice Chen from Example Corp, ref XK9P2Q, Project Nightjar";
        let (spans, _) = p.detect(text, None, &opts).unwrap();
        let types: Vec<(String, PiiType)> = spans
            .iter()
            .map(|s| (s.text(text).to_string(), s.ty))
            .collect();
        assert!(types.contains(&("Alice Chen".into(), PiiType::PersonName)));
        assert!(types.contains(&("XK9P2Q".into(), PiiType::BookingReference)));
        assert!(types.contains(&("Project Nightjar".into(), PiiType::PersonName)));
        assert!(!types.iter().any(|(t, _)| t.contains("Example")));
    }

    #[test]
    fn site_rule_decides_field() {
        let rules =
            RuleSet::from_yaml_str(include_str!("../../../../rules/sites/skyfare.test.yaml"))
                .unwrap();
        let p = Pipeline::new(Arc::new(rules), None); // no classifier: must not be needed
        let site = SiteContext {
            domain: "skyfare.test".into(),
            field_selector: "#full_name".into(),
            ..Default::default()
        };
        let (spans, mode) = p
            .detect("  Alice Chen ", Some(&site), &DetectorOptions::default())
            .unwrap();
        assert_eq!(spans.len(), 1);
        assert_eq!(spans[0].ty, PiiType::PersonName);
        assert_eq!(spans[0].stage, DetectionStage::SiteWhitelist);
        assert_eq!(spans[0].rule_field, "full_name");
        assert_eq!(spans[0].text("  Alice Chen "), "Alice Chen");
        assert_eq!(mode, DetectorMode::WhitelistDeterministicLaya);

        // Declared non-sensitive field: nothing, even though it looks like a name.
        let site = SiteContext {
            domain: "skyfare.test".into(),
            field_selector: "#employer".into(),
            ..Default::default()
        };
        let (spans, _) = p
            .detect("Alice Chen", Some(&site), &DetectorOptions::default())
            .unwrap();
        assert!(spans.is_empty());
    }
}
