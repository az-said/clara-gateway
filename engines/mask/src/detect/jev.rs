//! TypeSafe Jev HTTP client (ADR 0007, Phase 7). Confirm/deny only; no offsets.
//! Gated on the `grpc` feature so wasm32 builds stay dependency-light.

use super::classifier::Candidate;
use super::{DetectError, SecondOpinion};
use crate::types::PiiType;
use std::time::Duration;

/// POST `{text, span, proposed_type}` → `{p?: number}`. Missing/zero `p` denies.
pub struct JevClient {
    pub endpoint: String,
    pub token: String,
    pub timeout: Duration,
}

impl JevClient {
    pub fn from_env() -> Option<Self> {
        let endpoint = std::env::var("CLARA_JEV_URL").ok()?;
        Some(Self {
            endpoint,
            token: std::env::var("CLARA_JEV_TOKEN").unwrap_or_default(),
            timeout: Duration::from_secs(5),
        })
    }
}

impl SecondOpinion for JevClient {
    fn confirm(
        &self,
        text: &str,
        cand: &Candidate,
        proposed: PiiType,
    ) -> Result<Option<f32>, DetectError> {
        let body = serde_json::json!({
            "text": text,
            "span": cand.text,
            "proposed_type": proposed.label(),
        });
        let mut req = ureq::post(&self.endpoint);
        req = req.timeout(self.timeout);
        if !self.token.is_empty() {
            req = req.set("Authorization", &format!("Bearer {}", self.token));
        }
        let resp = req
            .set("Content-Type", "application/json")
            .send_json(body)
            .map_err(|e| DetectError::Classifier(format!("jev: {e}")))?;
        let v: serde_json::Value = resp
            .into_json()
            .map_err(|e| DetectError::Classifier(format!("jev json: {e}")))?;
        Ok(parse_p(&v))
    }
}

fn parse_p(v: &serde_json::Value) -> Option<f32> {
    let p = v.get("p").and_then(|x| x.as_f64()).unwrap_or(0.0) as f32;
    if p <= 0.0 {
        None
    } else {
        Some(p)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parse_p_confirms_and_denies() {
        assert!((parse_p(&serde_json::json!({"p": 0.81})).unwrap() - 0.81).abs() < 0.001);
        assert_eq!(parse_p(&serde_json::json!({})), None);
        assert_eq!(parse_p(&serde_json::json!({"p": 0})), None);
    }
}
