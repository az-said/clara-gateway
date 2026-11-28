//! clara-mask: the stateless PII engine behind `clara.mask.v1.MaskService`.
//!
//! Everything here takes its key material and mapping entries per call and
//! holds no state between calls (spec §4.1). The crate compiles to
//! wasm32 with `--no-default-features`; the gRPC server and the ONNX
//! classifier are cargo features.

pub mod proto;

pub use proto::clara::common::v1 as commonv1;
pub use proto::clara::mask::v1 as maskv1;

pub mod detect;
pub mod dlp;
pub mod document;
pub mod dom;
pub mod generate;
pub mod mapping;
pub mod normalize;
pub mod rng;
pub mod tokenize;
pub mod types;
pub mod variants;

#[cfg(feature = "grpc")]
pub mod grpc;

#[cfg(test)]
mod golden;
