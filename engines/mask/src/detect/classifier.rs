//! Stage 4 interface: classify candidate spans in context.
//!
//! The production implementation is Laya over ONNX Runtime
//! (`detect::laya`, feature `ort`). [`TestClassifier`] is a test double
//! with hand-written rules; it exists so the rest of the pipeline can be
//! tested without a model and is never a production fallback (ADR 0007).

use crate::types::PiiType;

#[derive(Debug, Clone, PartialEq)]
pub struct Candidate {
    pub start: usize,
    pub end: usize,
    pub text: String,
    /// ±80 chars of surrounding text.
    pub context: String,
    /// Proposer's guess, if any. Classifiers may ignore it.
    pub hint: Option<PiiType>,
}

#[derive(Debug, Clone, Copy, PartialEq)]
pub struct Classification {
    pub ty: PiiType,
    pub confidence: f32,
}

#[derive(Debug, thiserror::Error)]
pub enum ClassifyError {
    #[error("model unavailable: {0}")]
    Unavailable(String),
    #[error("inference failed: {0}")]
    Inference(String),
}

pub trait SpanClassifier: Send + Sync {
    fn name(&self) -> &str;
    /// One result per candidate, in order. `None` = not PII.
    fn classify(
        &self,
        text: &str,
        cands: &[Candidate],
    ) -> Result<Vec<Option<Classification>>, ClassifyError>;
}

/// Rule-based test double. Only for tests and explicitly-configured dev
/// runs (`CLARA_MASK_CLASSIFIER=test`); the server logs loudly when used.
pub struct TestClassifier;

impl SpanClassifier for TestClassifier {
    fn name(&self) -> &str {
        "test-classifier (NOT A MODEL)"
    }

    fn classify(
        &self,
        _text: &str,
        cands: &[Candidate],
    ) -> Result<Vec<Option<Classification>>, ClassifyError> {
        Ok(cands.iter().map(classify_one).collect())
    }
}

fn classify_one(c: &Candidate) -> Option<Classification> {
    let ctx = c.context.to_lowercase();
    match c.hint {
        Some(PiiType::StreetAddress) => Some(Classification {
            ty: PiiType::StreetAddress,
            confidence: 0.92,
        }),
        Some(PiiType::PersonName) => {
            let words: Vec<&str> = c
                .text
                .split_whitespace()
                .filter(|w| {
                    !matches!(
                        *w,
                        "Traveler" | "Traveller" | "Passenger" | "Customer" | "Cardholder"
                    )
                })
                .collect();
            let has_cjk = c
                .text
                .chars()
                .any(|ch| ('\u{4e00}'..='\u{9fff}').contains(&ch));
            let name_cue = [
                "name is",
                "traveler",
                "traveller",
                "passenger",
                "for ",
                "mr ",
                "ms ",
                "mrs ",
                "dr ",
                "dear ",
                "hi ",
                "cardholder",
                "name:",
            ]
            .iter()
            .any(|cue| ctx.contains(cue));
            let place_cue = [
                "from ", "to ", "in ", "at ", "flight", "airport", "hotel in", "via ",
            ]
            .iter()
            .any(|cue| {
                ctx[..ctx.find(&c.text.to_lowercase()).unwrap_or(0)]
                    .trim_end()
                    .ends_with(cue.trim_end())
            });
            if has_cjk {
                return Some(Classification {
                    ty: PiiType::PersonName,
                    confidence: 0.8,
                });
            }
            if words.len() >= 2
                && words.len() <= 3
                && !place_cue
                && !KNOWN_PLACES.iter().any(|p| c.text.contains(p))
            {
                let conf = if name_cue { 0.95 } else { 0.7 };
                return Some(Classification {
                    ty: PiiType::PersonName,
                    confidence: conf,
                });
            }
            if words.len() == 1
                && name_cue
                && c.text.len() > 2
                && !KNOWN_PLACES.contains(&c.text.as_str())
            {
                return Some(Classification {
                    ty: PiiType::PersonName,
                    confidence: 0.6,
                });
            }
            None
        }
        Some(PiiType::DateOfBirth) => {
            let birth = ["born", "birth", "dob", "age"]
                .iter()
                .any(|cue| ctx.contains(cue));
            birth.then_some(Classification {
                ty: PiiType::DateOfBirth,
                confidence: 0.9,
            })
        }
        None => {
            if ctx.contains("passport") {
                Some(Classification {
                    ty: PiiType::PassportNumber,
                    confidence: 0.85,
                })
            } else if ctx.contains("loyalty") || ctx.contains("frequent") || ctx.contains("member")
            {
                Some(Classification {
                    ty: PiiType::LoyaltyNumber,
                    confidence: 0.8,
                })
            } else if ctx.contains("pnr") || ctx.contains("booking") || ctx.contains("confirmation")
            {
                Some(Classification {
                    ty: PiiType::BookingReference,
                    confidence: 0.8,
                })
            } else {
                None
            }
        }
        Some(other) => Some(Classification {
            ty: other,
            confidence: 0.6,
        }),
    }
}

const KNOWN_PLACES: &[&str] = &[
    "New York",
    "London",
    "Paris",
    "Berlin",
    "Tokyo",
    "San Francisco",
    "Los Angeles",
    "Tel Aviv",
    "Heathrow",
    "Gatwick",
    "JFK",
    "Newark",
    "United States",
    "United Kingdom",
    "Example Corp",
    "Sky Fare",
    "SkyFare",
];
