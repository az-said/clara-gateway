//! Generated protobuf types for the Clara contracts (ADR 0014). Source of
//! truth is `proto/`; regenerate with `make proto` at the repo root.

#![allow(clippy::all, missing_docs, rustdoc::all)]

pub mod clara {
    pub mod common {
        pub mod v1 {
            include!("../../../gen/rust/clara/common/v1/clara.common.v1.rs");
        }
    }
    pub mod mask {
        pub mod v1 {
            include!("../../../gen/rust/clara/mask/v1/clara.mask.v1.rs");
            #[cfg(feature = "grpc")]
            include!("../../../gen/rust/clara/mask/v1/clara.mask.v1.tonic.rs");
        }
    }
}
