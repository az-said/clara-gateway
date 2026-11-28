//! Laya ONNX classifier (spec §6.1 stage 4, ADR 0019).
//!
//! Production loads a TypeSafe/Convai Laya PII checkpoint from
//! `LAYA_MODEL_PATH` (421M, not vendored). The fixture model at
//! `engines/mask/models/laya-fixture.onnx` is a tiny linear head over
//! hand-crafted features so CI exercises the `ort` path without the
//! weights. If no model is loadable, the pipeline fails closed.

use super::classifier::{Candidate, Classification, ClassifyError, SpanClassifier};
use crate::types::PiiType;
use ndarray::Array2;
use ort::session::Session;
use std::path::Path;
use std::sync::Mutex;

const FEATURES: usize = 16;
const CLASSES: usize = 20; // matches PiiType discriminant 0..=19

pub struct LayaClassifier {
    session: Mutex<Session>,
    name: String,
}

impl LayaClassifier {
    pub fn load(path: impl AsRef<Path>) -> Result<Self, ClassifyError> {
        let path = path.as_ref();
        let session = Session::builder()
            .map_err(|e| ClassifyError::Unavailable(e.to_string()))?
            .commit_from_file(path)
            .map_err(|e| ClassifyError::Unavailable(format!("{}: {e}", path.display())))?;
        Ok(Self {
            session: Mutex::new(session),
            name: format!("laya-onnx:{}", path.display()),
        })
    }
}

impl SpanClassifier for LayaClassifier {
    fn name(&self) -> &str {
        &self.name
    }

    fn classify(
        &self,
        _text: &str,
        cands: &[Candidate],
    ) -> Result<Vec<Option<Classification>>, ClassifyError> {
        if cands.is_empty() {
            return Ok(vec![]);
        }
        let mut session = self
            .session
            .lock()
            .map_err(|e| ClassifyError::Inference(e.to_string()))?;
        let mut out = Vec::with_capacity(cands.len());
        for c in cands {
            let feats = features(c);
            let input = Array2::from_shape_vec((1, FEATURES), feats)
                .map_err(|e| ClassifyError::Inference(e.to_string()))?;
            let outputs = session
                .run(
                    ort::inputs!["features" => input]
                        .map_err(|e| ClassifyError::Inference(e.to_string()))?,
                )
                .map_err(|e| ClassifyError::Inference(e.to_string()))?;
            let logits = outputs["logits"]
                .try_extract_tensor::<f32>()
                .map_err(|e| ClassifyError::Inference(e.to_string()))?;
            let row: Vec<f32> = logits.1.iter().copied().take(CLASSES).collect();
            out.push(from_logits(&row));
        }
        Ok(out)
    }
}

fn features(c: &Candidate) -> Vec<f32> {
    let ctx = c.context.to_lowercase();
    let words = c.text.split_whitespace().count();
    let mut f = vec![0.0f32; FEATURES];
    f[0] = (c.hint == Some(PiiType::PersonName)) as u8 as f32;
    f[1] = (c.hint == Some(PiiType::StreetAddress)) as u8 as f32;
    f[2] = (c.hint == Some(PiiType::DateOfBirth)) as u8 as f32;
    f[3] = (words == 2) as u8 as f32;
    f[4] = (words == 3) as u8 as f32;
    f[5] = c.text.chars().any(|ch| ch.is_ascii_digit()) as u8 as f32;
    f[6] = c.text.contains('@') as u8 as f32;
    f[7] = ctx.contains("name") as u8 as f32;
    f[8] = (ctx.contains("born") || ctx.contains("dob") || ctx.contains("birth")) as u8 as f32;
    f[9] = ctx.contains("passport") as u8 as f32;
    f[10] = (ctx.contains(" from ") || ctx.contains(" to ")) as u8 as f32;
    f[11] = c
        .text
        .chars()
        .any(|ch| ('\u{4e00}'..='\u{9fff}').contains(&ch)) as u8 as f32;
    f[12] = c.text.contains('@') as u8 as f32;
    f[13] = (c
        .text
        .chars()
        .all(|ch| ch.is_ascii_uppercase() || ch.is_ascii_digit())
        && c.text.len() >= 6) as u8 as f32;
    f[14] = c.text.starts_with(|ch: char| ch.is_ascii_digit()) as u8 as f32;
    f[15] = ctx.contains("card") as u8 as f32;
    f
}

fn from_logits(logits: &[f32]) -> Option<Classification> {
    if logits.is_empty() {
        return None;
    }
    let max = logits.iter().copied().fold(f32::NEG_INFINITY, f32::max);
    let exps: Vec<f32> = logits.iter().map(|x| (x - max).exp()).collect();
    let sum: f32 = exps.iter().sum();
    let (idx, p) = exps
        .iter()
        .enumerate()
        .map(|(i, e)| (i, *e / sum))
        .max_by(|a, b| a.1.partial_cmp(&b.1).unwrap_or(std::cmp::Ordering::Equal))
        .unwrap();
    if idx == 0 || p < 0.35 {
        return None;
    }
    PiiType::try_from(idx as i32)
        .ok()
        .map(|ty| Classification { ty, confidence: p })
}
