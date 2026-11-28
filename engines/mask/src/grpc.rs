//! gRPC adapter: thin, stateless, one Pipeline per process.

use crate::detect::classifier::{SpanClassifier, TestClassifier};
use crate::detect::rules::RuleSet;
use crate::detect::{DetectError, Pipeline};
use crate::document;
use crate::dom;
use crate::generate;
use crate::maskv1::{
    mask_service_server::MaskService, ClassifyRequest, ClassifyResponse,
    ComputeVariantDigestsRequest, ComputeVariantDigestsResponse, DetokenizeRequest,
    DetokenizeResponse, GeneratePersonaRequest, GeneratePersonaResponse,
    GenerateSyntheticDocumentRequest, GenerateSyntheticDocumentResponse, KeyMaterial,
    MaskDomStreamRequest, MaskDomStreamResponse, RedactDocumentRequest, RedactDocumentResponse,
    ScanEgressRequest, ScanEgressResponse, TokenizeRequest, TokenizeResponse,
};
use crate::tokenize;
use crate::types::DetectorMode;
use std::pin::Pin;
use std::sync::Arc;
use tokio_stream::{wrappers::ReceiverStream, Stream, StreamExt};
use tonic::{Request, Response, Status};

pub struct MaskServer {
    pipeline: Arc<Pipeline>,
}

impl MaskServer {
    pub fn new(pipeline: Arc<Pipeline>) -> Self {
        Self { pipeline }
    }

    pub fn from_env() -> Result<Self, String> {
        let rules = match std::env::var("CLARA_MASK_RULES_DIR") {
            Ok(dir) => RuleSet::load_dir(std::path::Path::new(&dir)).map_err(|e| e.to_string())?,
            Err(_) => {
                let mut rs =
                    RuleSet::from_yaml_str(include_str!("../../../rules/sites/skyfare.test.yaml"))
                        .map_err(|e| e.to_string())?;
                let united: crate::detect::rules::SiteRules =
                    serde_yaml::from_str(include_str!("../../../rules/sites/united.com.yaml"))
                        .map_err(|e| e.to_string())?;
                rs.add(united);
                for extra in [
                    include_str!("../../../rules/sites/delta.com.yaml"),
                    include_str!("../../../rules/sites/aa.com.yaml"),
                ] {
                    let site: crate::detect::rules::SiteRules =
                        serde_yaml::from_str(extra).map_err(|e| e.to_string())?;
                    rs.add(site);
                }
                rs
            }
        };
        let classifier: Option<Arc<dyn SpanClassifier>> =
            match std::env::var("CLARA_MASK_CLASSIFIER").as_deref() {
                Ok("test") => {
                    tracing::warn!(
                        "CLARA_MASK_CLASSIFIER=test — TestClassifier is NOT a model (ADR 0007)"
                    );
                    Some(Arc::new(TestClassifier))
                }
                _ => {
                    #[cfg(feature = "ort")]
                    {
                        if let Ok(p) = std::env::var("LAYA_MODEL_PATH") {
                            let c = crate::detect::laya::LayaClassifier::load(&p)
                                .map_err(|e| e.to_string())?;
                            Some(Arc::new(c) as Arc<dyn SpanClassifier>)
                        } else {
                            None
                        }
                    }
                    #[cfg(not(feature = "ort"))]
                    {
                        None
                    }
                }
            };
        let mut pipeline = Pipeline::new(Arc::new(rules), classifier);
        if let Some(jev) = crate::detect::jev::JevClient::from_env() {
            pipeline.second_opinion = Some(Arc::new(jev));
        }
        Ok(Self {
            pipeline: Arc::new(pipeline),
        })
    }
}

fn map_err(e: DetectError) -> Status {
    match e {
        DetectError::ModelUnavailable(s) => Status::failed_precondition(s),
        DetectError::JevUnavailable => {
            Status::failed_precondition("Jev enabled but no client configured")
        }
        DetectError::Classifier(s) => Status::internal(s),
    }
}

#[tonic::async_trait]
impl MaskService for MaskServer {
    async fn classify(
        &self,
        request: Request<ClassifyRequest>,
    ) -> Result<Response<ClassifyResponse>, Status> {
        let r = request.into_inner();
        let opts = r.options.unwrap_or_default();
        let (spans, mode) = self
            .pipeline
            .detect(&r.text, r.site.as_ref(), &opts)
            .map_err(map_err)?;
        Ok(Response::new(ClassifyResponse {
            spans: spans.iter().map(|s| s.to_proto()).collect(),
            detector_mode: mode as i32,
        }))
    }

    async fn tokenize(
        &self,
        request: Request<TokenizeRequest>,
    ) -> Result<Response<TokenizeResponse>, Status> {
        let r = request.into_inner();
        let opts = r.options.unwrap_or_default();
        let keys = r.keys.unwrap_or_default();
        let out = tokenize::tokenize(
            &self.pipeline,
            &r.text,
            r.site.as_ref(),
            &opts,
            &keys,
            &r.existing,
            &r.forbidden_surrogates,
        )
        .map_err(map_err)?;
        Ok(Response::new(TokenizeResponse {
            masked_text: out.masked_text,
            spans: out.spans.iter().map(|s| s.to_proto()).collect(),
            new_entries: out.new_entries,
            detector_mode: out.detector_mode as i32,
        }))
    }

    async fn detokenize(
        &self,
        request: Request<DetokenizeRequest>,
    ) -> Result<Response<DetokenizeResponse>, Status> {
        let r = request.into_inner();
        let target = crate::maskv1::DetokenizeTarget::try_from(r.target).unwrap_or_default();
        let out = tokenize::detokenize(&r.text, &r.mappings, target);
        Ok(Response::new(DetokenizeResponse {
            real_text: out.real_text,
            replaced: out.replaced.iter().map(|s| s.to_proto()).collect(),
            unmatched_suspicious: out
                .unmatched_suspicious
                .iter()
                .map(|s| s.to_proto())
                .collect(),
        }))
    }

    type MaskDomStreamStream =
        Pin<Box<dyn Stream<Item = Result<MaskDomStreamResponse, Status>> + Send>>;

    async fn mask_dom_stream(
        &self,
        request: Request<tonic::Streaming<MaskDomStreamRequest>>,
    ) -> Result<Response<Self::MaskDomStreamStream>, Status> {
        let mut inbound = request.into_inner();
        let pipeline = Arc::clone(&self.pipeline);
        let (tx, rx) = tokio::sync::mpsc::channel(8);
        tokio::spawn(async move {
            let mut accumulated: Vec<crate::commonv1::MappingEntry> = Vec::new();
            while let Some(item) = inbound.next().await {
                let Ok(req) = item else { break };
                accumulated.extend(req.existing.iter().cloned());
                let keys = req.keys.clone().unwrap_or_default();
                let opts = req.options.clone().unwrap_or_default();
                match dom::mask_nodes(
                    &pipeline,
                    &req.added_or_changed,
                    req.site.as_ref(),
                    &opts,
                    &keys,
                    &accumulated,
                    req.classify_budget,
                ) {
                    Ok(out) => {
                        accumulated.extend(out.new_entries.iter().cloned());
                        let _ = tx
                            .send(Ok(MaskDomStreamResponse {
                                frame_seq: req.frame_seq,
                                masked: out.masked,
                                new_entries: out.new_entries,
                                detector_mode: out.detector_mode as i32,
                                degraded: out.degraded,
                                degraded_reasons: out.degraded_reasons,
                            }))
                            .await;
                    }
                    Err(e) => {
                        let _ = tx.send(Err(map_err(e))).await;
                        break;
                    }
                }
            }
        });
        Ok(Response::new(Box::pin(ReceiverStream::new(rx))))
    }

    async fn generate_persona(
        &self,
        request: Request<GeneratePersonaRequest>,
    ) -> Result<Response<GeneratePersonaResponse>, Status> {
        let r = request.into_inner();
        let real = r.real.unwrap_or_default();
        let keys = r.keys.unwrap_or_default();
        let persona =
            generate::generate_persona(&real, &keys, &r.forbidden_surrogates, &r.decoy_domain)
                .map_err(|e| Status::invalid_argument(e.to_string()))?;
        Ok(Response::new(GeneratePersonaResponse {
            persona: Some(persona),
        }))
    }

    async fn generate_synthetic_document(
        &self,
        request: Request<GenerateSyntheticDocumentRequest>,
    ) -> Result<Response<GenerateSyntheticDocumentResponse>, Status> {
        let r = request.into_inner();
        let kind = crate::maskv1::DocumentKind::try_from(r.kind).unwrap_or_default();
        let persona = r
            .persona
            .ok_or_else(|| Status::invalid_argument("persona required"))?;
        let doc = document::generate_synthetic(kind, &persona, &r.real_document, &r.real_mime_type);
        Ok(Response::new(GenerateSyntheticDocumentResponse {
            document: doc.bytes,
            mime_type: doc.mime_type,
            suggested_filename: doc.filename,
        }))
    }

    async fn redact_document(
        &self,
        request: Request<RedactDocumentRequest>,
    ) -> Result<Response<RedactDocumentResponse>, Status> {
        let r = request.into_inner();
        let keys = r.keys.unwrap_or_default();
        let opts = r.options.unwrap_or_default();
        let out = document::redact(
            &self.pipeline,
            &r.document,
            &r.mime_type,
            &r.mappings,
            &keys,
            &opts,
        )
        .map_err(map_err)?;
        Ok(Response::new(RedactDocumentResponse {
            document: out.bytes,
            mime_type: out.mime_type,
            new_entries: out.new_entries,
            detector_mode: out.detector_mode as i32,
            degraded: out.degraded,
        }))
    }

    async fn scan_egress(
        &self,
        request: Request<ScanEgressRequest>,
    ) -> Result<Response<ScanEgressResponse>, Status> {
        let r = request.into_inner();
        let keys = r.keys.unwrap_or_default();
        let digests = r.digests.unwrap_or_default();
        let out = crate::dlp::scan(&r.payload, &digests, &keys);
        Ok(Response::new(ScanEgressResponse {
            hits: out.hits,
            blocked: out.blocked,
        }))
    }

    async fn compute_variant_digests(
        &self,
        request: Request<ComputeVariantDigestsRequest>,
    ) -> Result<Response<ComputeVariantDigestsResponse>, Status> {
        let r = request.into_inner();
        let keys = r.keys.unwrap_or_default();
        let digests = crate::dlp::compute_digests(&r.mappings, &keys);
        Ok(Response::new(ComputeVariantDigestsResponse {
            digests: Some(digests),
        }))
    }
}

/// Unused import guard for DetectorMode in docs.
#[allow(dead_code)]
fn _mode() -> DetectorMode {
    DetectorMode::Unspecified
}

// Re-export KeyMaterial so callers constructing tests compile against the proto.
#[allow(dead_code)]
fn _keys() -> KeyMaterial {
    KeyMaterial::default()
}
