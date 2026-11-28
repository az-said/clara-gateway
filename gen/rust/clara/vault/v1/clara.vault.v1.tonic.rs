// @generated
/// Generated client implementations.
pub mod vault_service_client {
    #![allow(
        unused_variables,
        dead_code,
        missing_docs,
        clippy::wildcard_imports,
        clippy::let_unit_value,
    )]
    use tonic::codegen::*;
    use tonic::codegen::http::Uri;
    #[derive(Debug, Clone)]
    pub struct VaultServiceClient<T> {
        inner: tonic::client::Grpc<T>,
    }
    impl VaultServiceClient<tonic::transport::Channel> {
        /// Attempt to create a new client by connecting to a given endpoint.
        pub async fn connect<D>(dst: D) -> Result<Self, tonic::transport::Error>
        where
            D: TryInto<tonic::transport::Endpoint>,
            D::Error: Into<StdError>,
        {
            let conn = tonic::transport::Endpoint::new(dst)?.connect().await?;
            Ok(Self::new(conn))
        }
    }
    impl<T> VaultServiceClient<T>
    where
        T: tonic::client::GrpcService<tonic::body::Body>,
        T::Error: Into<StdError>,
        T::ResponseBody: Body<Data = Bytes> + std::marker::Send + 'static,
        <T::ResponseBody as Body>::Error: Into<StdError> + std::marker::Send,
    {
        pub fn new(inner: T) -> Self {
            let inner = tonic::client::Grpc::new(inner);
            Self { inner }
        }
        pub fn with_origin(inner: T, origin: Uri) -> Self {
            let inner = tonic::client::Grpc::with_origin(inner, origin);
            Self { inner }
        }
        pub fn with_interceptor<F>(
            inner: T,
            interceptor: F,
        ) -> VaultServiceClient<InterceptedService<T, F>>
        where
            F: tonic::service::Interceptor,
            T::ResponseBody: Default,
            T: tonic::codegen::Service<
                http::Request<tonic::body::Body>,
                Response = http::Response<
                    <T as tonic::client::GrpcService<tonic::body::Body>>::ResponseBody,
                >,
            >,
            <T as tonic::codegen::Service<
                http::Request<tonic::body::Body>,
            >>::Error: Into<StdError> + std::marker::Send + std::marker::Sync,
        {
            VaultServiceClient::new(InterceptedService::new(inner, interceptor))
        }
        /// Compress requests with the given encoding.
        ///
        /// This requires the server to support it otherwise it might respond with an
        /// error.
        #[must_use]
        pub fn send_compressed(mut self, encoding: CompressionEncoding) -> Self {
            self.inner = self.inner.send_compressed(encoding);
            self
        }
        /// Enable decompressing responses.
        #[must_use]
        pub fn accept_compressed(mut self, encoding: CompressionEncoding) -> Self {
            self.inner = self.inner.accept_compressed(encoding);
            self
        }
        /// Limits the maximum size of a decoded message.
        ///
        /// Default: `4MB`
        #[must_use]
        pub fn max_decoding_message_size(mut self, limit: usize) -> Self {
            self.inner = self.inner.max_decoding_message_size(limit);
            self
        }
        /// Limits the maximum size of an encoded message.
        ///
        /// Default: `usize::MAX`
        #[must_use]
        pub fn max_encoding_message_size(mut self, limit: usize) -> Self {
            self.inner = self.inner.max_encoding_message_size(limit);
            self
        }
        pub async fn get_or_create_persona(
            &mut self,
            request: impl tonic::IntoRequest<super::GetOrCreatePersonaRequest>,
        ) -> std::result::Result<
            tonic::Response<super::GetOrCreatePersonaResponse>,
            tonic::Status,
        > {
            self.inner
                .ready()
                .await
                .map_err(|e| {
                    tonic::Status::unknown(
                        format!("Service was not ready: {}", e.into()),
                    )
                })?;
            let codec = tonic_prost::ProstCodec::default();
            let path = http::uri::PathAndQuery::from_static(
                "/clara.vault.v1.VaultService/GetOrCreatePersona",
            );
            let mut req = request.into_request();
            req.extensions_mut()
                .insert(
                    GrpcMethod::new("clara.vault.v1.VaultService", "GetOrCreatePersona"),
                );
            self.inner.unary(req, path, codec).await
        }
        pub async fn append_persona_mappings(
            &mut self,
            request: impl tonic::IntoRequest<super::AppendPersonaMappingsRequest>,
        ) -> std::result::Result<
            tonic::Response<super::AppendPersonaMappingsResponse>,
            tonic::Status,
        > {
            self.inner
                .ready()
                .await
                .map_err(|e| {
                    tonic::Status::unknown(
                        format!("Service was not ready: {}", e.into()),
                    )
                })?;
            let codec = tonic_prost::ProstCodec::default();
            let path = http::uri::PathAndQuery::from_static(
                "/clara.vault.v1.VaultService/AppendPersonaMappings",
            );
            let mut req = request.into_request();
            req.extensions_mut()
                .insert(
                    GrpcMethod::new(
                        "clara.vault.v1.VaultService",
                        "AppendPersonaMappings",
                    ),
                );
            self.inner.unary(req, path, codec).await
        }
        pub async fn create_task_keys(
            &mut self,
            request: impl tonic::IntoRequest<super::CreateTaskKeysRequest>,
        ) -> std::result::Result<
            tonic::Response<super::CreateTaskKeysResponse>,
            tonic::Status,
        > {
            self.inner
                .ready()
                .await
                .map_err(|e| {
                    tonic::Status::unknown(
                        format!("Service was not ready: {}", e.into()),
                    )
                })?;
            let codec = tonic_prost::ProstCodec::default();
            let path = http::uri::PathAndQuery::from_static(
                "/clara.vault.v1.VaultService/CreateTaskKeys",
            );
            let mut req = request.into_request();
            req.extensions_mut()
                .insert(
                    GrpcMethod::new("clara.vault.v1.VaultService", "CreateTaskKeys"),
                );
            self.inner.unary(req, path, codec).await
        }
        pub async fn get_task_mappings(
            &mut self,
            request: impl tonic::IntoRequest<super::GetTaskMappingsRequest>,
        ) -> std::result::Result<
            tonic::Response<super::GetTaskMappingsResponse>,
            tonic::Status,
        > {
            self.inner
                .ready()
                .await
                .map_err(|e| {
                    tonic::Status::unknown(
                        format!("Service was not ready: {}", e.into()),
                    )
                })?;
            let codec = tonic_prost::ProstCodec::default();
            let path = http::uri::PathAndQuery::from_static(
                "/clara.vault.v1.VaultService/GetTaskMappings",
            );
            let mut req = request.into_request();
            req.extensions_mut()
                .insert(
                    GrpcMethod::new("clara.vault.v1.VaultService", "GetTaskMappings"),
                );
            self.inner.unary(req, path, codec).await
        }
        pub async fn append_task_mappings(
            &mut self,
            request: impl tonic::IntoRequest<super::AppendTaskMappingsRequest>,
        ) -> std::result::Result<
            tonic::Response<super::AppendTaskMappingsResponse>,
            tonic::Status,
        > {
            self.inner
                .ready()
                .await
                .map_err(|e| {
                    tonic::Status::unknown(
                        format!("Service was not ready: {}", e.into()),
                    )
                })?;
            let codec = tonic_prost::ProstCodec::default();
            let path = http::uri::PathAndQuery::from_static(
                "/clara.vault.v1.VaultService/AppendTaskMappings",
            );
            let mut req = request.into_request();
            req.extensions_mut()
                .insert(
                    GrpcMethod::new("clara.vault.v1.VaultService", "AppendTaskMappings"),
                );
            self.inner.unary(req, path, codec).await
        }
        pub async fn get_variant_digests(
            &mut self,
            request: impl tonic::IntoRequest<super::GetVariantDigestsRequest>,
        ) -> std::result::Result<
            tonic::Response<super::GetVariantDigestsResponse>,
            tonic::Status,
        > {
            self.inner
                .ready()
                .await
                .map_err(|e| {
                    tonic::Status::unknown(
                        format!("Service was not ready: {}", e.into()),
                    )
                })?;
            let codec = tonic_prost::ProstCodec::default();
            let path = http::uri::PathAndQuery::from_static(
                "/clara.vault.v1.VaultService/GetVariantDigests",
            );
            let mut req = request.into_request();
            req.extensions_mut()
                .insert(
                    GrpcMethod::new("clara.vault.v1.VaultService", "GetVariantDigests"),
                );
            self.inner.unary(req, path, codec).await
        }
        pub async fn shred_task(
            &mut self,
            request: impl tonic::IntoRequest<super::ShredTaskRequest>,
        ) -> std::result::Result<
            tonic::Response<super::ShredTaskResponse>,
            tonic::Status,
        > {
            self.inner
                .ready()
                .await
                .map_err(|e| {
                    tonic::Status::unknown(
                        format!("Service was not ready: {}", e.into()),
                    )
                })?;
            let codec = tonic_prost::ProstCodec::default();
            let path = http::uri::PathAndQuery::from_static(
                "/clara.vault.v1.VaultService/ShredTask",
            );
            let mut req = request.into_request();
            req.extensions_mut()
                .insert(GrpcMethod::new("clara.vault.v1.VaultService", "ShredTask"));
            self.inner.unary(req, path, codec).await
        }
        pub async fn shred_employee(
            &mut self,
            request: impl tonic::IntoRequest<super::ShredEmployeeRequest>,
        ) -> std::result::Result<
            tonic::Response<super::ShredEmployeeResponse>,
            tonic::Status,
        > {
            self.inner
                .ready()
                .await
                .map_err(|e| {
                    tonic::Status::unknown(
                        format!("Service was not ready: {}", e.into()),
                    )
                })?;
            let codec = tonic_prost::ProstCodec::default();
            let path = http::uri::PathAndQuery::from_static(
                "/clara.vault.v1.VaultService/ShredEmployee",
            );
            let mut req = request.into_request();
            req.extensions_mut()
                .insert(GrpcMethod::new("clara.vault.v1.VaultService", "ShredEmployee"));
            self.inner.unary(req, path, codec).await
        }
        pub async fn store_file(
            &mut self,
            request: impl tonic::IntoRequest<super::StoreFileRequest>,
        ) -> std::result::Result<
            tonic::Response<super::StoreFileResponse>,
            tonic::Status,
        > {
            self.inner
                .ready()
                .await
                .map_err(|e| {
                    tonic::Status::unknown(
                        format!("Service was not ready: {}", e.into()),
                    )
                })?;
            let codec = tonic_prost::ProstCodec::default();
            let path = http::uri::PathAndQuery::from_static(
                "/clara.vault.v1.VaultService/StoreFile",
            );
            let mut req = request.into_request();
            req.extensions_mut()
                .insert(GrpcMethod::new("clara.vault.v1.VaultService", "StoreFile"));
            self.inner.unary(req, path, codec).await
        }
        pub async fn get_file(
            &mut self,
            request: impl tonic::IntoRequest<super::GetFileRequest>,
        ) -> std::result::Result<
            tonic::Response<super::GetFileResponse>,
            tonic::Status,
        > {
            self.inner
                .ready()
                .await
                .map_err(|e| {
                    tonic::Status::unknown(
                        format!("Service was not ready: {}", e.into()),
                    )
                })?;
            let codec = tonic_prost::ProstCodec::default();
            let path = http::uri::PathAndQuery::from_static(
                "/clara.vault.v1.VaultService/GetFile",
            );
            let mut req = request.into_request();
            req.extensions_mut()
                .insert(GrpcMethod::new("clara.vault.v1.VaultService", "GetFile"));
            self.inner.unary(req, path, codec).await
        }
        pub async fn store_credential(
            &mut self,
            request: impl tonic::IntoRequest<super::StoreCredentialRequest>,
        ) -> std::result::Result<
            tonic::Response<super::StoreCredentialResponse>,
            tonic::Status,
        > {
            self.inner
                .ready()
                .await
                .map_err(|e| {
                    tonic::Status::unknown(
                        format!("Service was not ready: {}", e.into()),
                    )
                })?;
            let codec = tonic_prost::ProstCodec::default();
            let path = http::uri::PathAndQuery::from_static(
                "/clara.vault.v1.VaultService/StoreCredential",
            );
            let mut req = request.into_request();
            req.extensions_mut()
                .insert(
                    GrpcMethod::new("clara.vault.v1.VaultService", "StoreCredential"),
                );
            self.inner.unary(req, path, codec).await
        }
        pub async fn get_credential(
            &mut self,
            request: impl tonic::IntoRequest<super::GetCredentialRequest>,
        ) -> std::result::Result<
            tonic::Response<super::GetCredentialResponse>,
            tonic::Status,
        > {
            self.inner
                .ready()
                .await
                .map_err(|e| {
                    tonic::Status::unknown(
                        format!("Service was not ready: {}", e.into()),
                    )
                })?;
            let codec = tonic_prost::ProstCodec::default();
            let path = http::uri::PathAndQuery::from_static(
                "/clara.vault.v1.VaultService/GetCredential",
            );
            let mut req = request.into_request();
            req.extensions_mut()
                .insert(GrpcMethod::new("clara.vault.v1.VaultService", "GetCredential"));
            self.inner.unary(req, path, codec).await
        }
        pub async fn store_card(
            &mut self,
            request: impl tonic::IntoRequest<super::StoreCardRequest>,
        ) -> std::result::Result<
            tonic::Response<super::StoreCardResponse>,
            tonic::Status,
        > {
            self.inner
                .ready()
                .await
                .map_err(|e| {
                    tonic::Status::unknown(
                        format!("Service was not ready: {}", e.into()),
                    )
                })?;
            let codec = tonic_prost::ProstCodec::default();
            let path = http::uri::PathAndQuery::from_static(
                "/clara.vault.v1.VaultService/StoreCard",
            );
            let mut req = request.into_request();
            req.extensions_mut()
                .insert(GrpcMethod::new("clara.vault.v1.VaultService", "StoreCard"));
            self.inner.unary(req, path, codec).await
        }
        pub async fn get_card(
            &mut self,
            request: impl tonic::IntoRequest<super::GetCardRequest>,
        ) -> std::result::Result<
            tonic::Response<super::GetCardResponse>,
            tonic::Status,
        > {
            self.inner
                .ready()
                .await
                .map_err(|e| {
                    tonic::Status::unknown(
                        format!("Service was not ready: {}", e.into()),
                    )
                })?;
            let codec = tonic_prost::ProstCodec::default();
            let path = http::uri::PathAndQuery::from_static(
                "/clara.vault.v1.VaultService/GetCard",
            );
            let mut req = request.into_request();
            req.extensions_mut()
                .insert(GrpcMethod::new("clara.vault.v1.VaultService", "GetCard"));
            self.inner.unary(req, path, codec).await
        }
        pub async fn list_decoy_messages(
            &mut self,
            request: impl tonic::IntoRequest<super::ListDecoyMessagesRequest>,
        ) -> std::result::Result<
            tonic::Response<super::ListDecoyMessagesResponse>,
            tonic::Status,
        > {
            self.inner
                .ready()
                .await
                .map_err(|e| {
                    tonic::Status::unknown(
                        format!("Service was not ready: {}", e.into()),
                    )
                })?;
            let codec = tonic_prost::ProstCodec::default();
            let path = http::uri::PathAndQuery::from_static(
                "/clara.vault.v1.VaultService/ListDecoyMessages",
            );
            let mut req = request.into_request();
            req.extensions_mut()
                .insert(
                    GrpcMethod::new("clara.vault.v1.VaultService", "ListDecoyMessages"),
                );
            self.inner.unary(req, path, codec).await
        }
    }
}
/// Generated server implementations.
pub mod vault_service_server {
    #![allow(
        unused_variables,
        dead_code,
        missing_docs,
        clippy::wildcard_imports,
        clippy::let_unit_value,
    )]
    use tonic::codegen::*;
    /// Generated trait containing gRPC methods that should be implemented for use with VaultServiceServer.
    #[async_trait]
    pub trait VaultService: std::marker::Send + std::marker::Sync + 'static {
        async fn get_or_create_persona(
            &self,
            request: tonic::Request<super::GetOrCreatePersonaRequest>,
        ) -> std::result::Result<
            tonic::Response<super::GetOrCreatePersonaResponse>,
            tonic::Status,
        >;
        async fn append_persona_mappings(
            &self,
            request: tonic::Request<super::AppendPersonaMappingsRequest>,
        ) -> std::result::Result<
            tonic::Response<super::AppendPersonaMappingsResponse>,
            tonic::Status,
        >;
        async fn create_task_keys(
            &self,
            request: tonic::Request<super::CreateTaskKeysRequest>,
        ) -> std::result::Result<
            tonic::Response<super::CreateTaskKeysResponse>,
            tonic::Status,
        >;
        async fn get_task_mappings(
            &self,
            request: tonic::Request<super::GetTaskMappingsRequest>,
        ) -> std::result::Result<
            tonic::Response<super::GetTaskMappingsResponse>,
            tonic::Status,
        >;
        async fn append_task_mappings(
            &self,
            request: tonic::Request<super::AppendTaskMappingsRequest>,
        ) -> std::result::Result<
            tonic::Response<super::AppendTaskMappingsResponse>,
            tonic::Status,
        >;
        async fn get_variant_digests(
            &self,
            request: tonic::Request<super::GetVariantDigestsRequest>,
        ) -> std::result::Result<
            tonic::Response<super::GetVariantDigestsResponse>,
            tonic::Status,
        >;
        async fn shred_task(
            &self,
            request: tonic::Request<super::ShredTaskRequest>,
        ) -> std::result::Result<
            tonic::Response<super::ShredTaskResponse>,
            tonic::Status,
        >;
        async fn shred_employee(
            &self,
            request: tonic::Request<super::ShredEmployeeRequest>,
        ) -> std::result::Result<
            tonic::Response<super::ShredEmployeeResponse>,
            tonic::Status,
        >;
        async fn store_file(
            &self,
            request: tonic::Request<super::StoreFileRequest>,
        ) -> std::result::Result<
            tonic::Response<super::StoreFileResponse>,
            tonic::Status,
        >;
        async fn get_file(
            &self,
            request: tonic::Request<super::GetFileRequest>,
        ) -> std::result::Result<tonic::Response<super::GetFileResponse>, tonic::Status>;
        async fn store_credential(
            &self,
            request: tonic::Request<super::StoreCredentialRequest>,
        ) -> std::result::Result<
            tonic::Response<super::StoreCredentialResponse>,
            tonic::Status,
        >;
        async fn get_credential(
            &self,
            request: tonic::Request<super::GetCredentialRequest>,
        ) -> std::result::Result<
            tonic::Response<super::GetCredentialResponse>,
            tonic::Status,
        >;
        async fn store_card(
            &self,
            request: tonic::Request<super::StoreCardRequest>,
        ) -> std::result::Result<
            tonic::Response<super::StoreCardResponse>,
            tonic::Status,
        >;
        async fn get_card(
            &self,
            request: tonic::Request<super::GetCardRequest>,
        ) -> std::result::Result<tonic::Response<super::GetCardResponse>, tonic::Status>;
        async fn list_decoy_messages(
            &self,
            request: tonic::Request<super::ListDecoyMessagesRequest>,
        ) -> std::result::Result<
            tonic::Response<super::ListDecoyMessagesResponse>,
            tonic::Status,
        >;
    }
    #[derive(Debug)]
    pub struct VaultServiceServer<T> {
        inner: Arc<T>,
        accept_compression_encodings: EnabledCompressionEncodings,
        send_compression_encodings: EnabledCompressionEncodings,
        max_decoding_message_size: Option<usize>,
        max_encoding_message_size: Option<usize>,
    }
    impl<T> VaultServiceServer<T> {
        pub fn new(inner: T) -> Self {
            Self::from_arc(Arc::new(inner))
        }
        pub fn from_arc(inner: Arc<T>) -> Self {
            Self {
                inner,
                accept_compression_encodings: Default::default(),
                send_compression_encodings: Default::default(),
                max_decoding_message_size: None,
                max_encoding_message_size: None,
            }
        }
        pub fn with_interceptor<F>(
            inner: T,
            interceptor: F,
        ) -> InterceptedService<Self, F>
        where
            F: tonic::service::Interceptor,
        {
            InterceptedService::new(Self::new(inner), interceptor)
        }
        /// Enable decompressing requests with the given encoding.
        #[must_use]
        pub fn accept_compressed(mut self, encoding: CompressionEncoding) -> Self {
            self.accept_compression_encodings.enable(encoding);
            self
        }
        /// Compress responses with the given encoding, if the client supports it.
        #[must_use]
        pub fn send_compressed(mut self, encoding: CompressionEncoding) -> Self {
            self.send_compression_encodings.enable(encoding);
            self
        }
        /// Limits the maximum size of a decoded message.
        ///
        /// Default: `4MB`
        #[must_use]
        pub fn max_decoding_message_size(mut self, limit: usize) -> Self {
            self.max_decoding_message_size = Some(limit);
            self
        }
        /// Limits the maximum size of an encoded message.
        ///
        /// Default: `usize::MAX`
        #[must_use]
        pub fn max_encoding_message_size(mut self, limit: usize) -> Self {
            self.max_encoding_message_size = Some(limit);
            self
        }
    }
    impl<T, B> tonic::codegen::Service<http::Request<B>> for VaultServiceServer<T>
    where
        T: VaultService,
        B: Body + std::marker::Send + 'static,
        B::Error: Into<StdError> + std::marker::Send + 'static,
    {
        type Response = http::Response<tonic::body::Body>;
        type Error = std::convert::Infallible;
        type Future = BoxFuture<Self::Response, Self::Error>;
        fn poll_ready(
            &mut self,
            _cx: &mut Context<'_>,
        ) -> Poll<std::result::Result<(), Self::Error>> {
            Poll::Ready(Ok(()))
        }
        fn call(&mut self, req: http::Request<B>) -> Self::Future {
            match req.uri().path() {
                "/clara.vault.v1.VaultService/GetOrCreatePersona" => {
                    #[allow(non_camel_case_types)]
                    struct GetOrCreatePersonaSvc<T: VaultService>(pub Arc<T>);
                    impl<
                        T: VaultService,
                    > tonic::server::UnaryService<super::GetOrCreatePersonaRequest>
                    for GetOrCreatePersonaSvc<T> {
                        type Response = super::GetOrCreatePersonaResponse;
                        type Future = BoxFuture<
                            tonic::Response<Self::Response>,
                            tonic::Status,
                        >;
                        fn call(
                            &mut self,
                            request: tonic::Request<super::GetOrCreatePersonaRequest>,
                        ) -> Self::Future {
                            let inner = Arc::clone(&self.0);
                            let fut = async move {
                                <T as VaultService>::get_or_create_persona(&inner, request)
                                    .await
                            };
                            Box::pin(fut)
                        }
                    }
                    let accept_compression_encodings = self.accept_compression_encodings;
                    let send_compression_encodings = self.send_compression_encodings;
                    let max_decoding_message_size = self.max_decoding_message_size;
                    let max_encoding_message_size = self.max_encoding_message_size;
                    let inner = self.inner.clone();
                    let fut = async move {
                        let method = GetOrCreatePersonaSvc(inner);
                        let codec = tonic_prost::ProstCodec::default();
                        let mut grpc = tonic::server::Grpc::new(codec)
                            .apply_compression_config(
                                accept_compression_encodings,
                                send_compression_encodings,
                            )
                            .apply_max_message_size_config(
                                max_decoding_message_size,
                                max_encoding_message_size,
                            );
                        let res = grpc.unary(method, req).await;
                        Ok(res)
                    };
                    Box::pin(fut)
                }
                "/clara.vault.v1.VaultService/AppendPersonaMappings" => {
                    #[allow(non_camel_case_types)]
                    struct AppendPersonaMappingsSvc<T: VaultService>(pub Arc<T>);
                    impl<
                        T: VaultService,
                    > tonic::server::UnaryService<super::AppendPersonaMappingsRequest>
                    for AppendPersonaMappingsSvc<T> {
                        type Response = super::AppendPersonaMappingsResponse;
                        type Future = BoxFuture<
                            tonic::Response<Self::Response>,
                            tonic::Status,
                        >;
                        fn call(
                            &mut self,
                            request: tonic::Request<super::AppendPersonaMappingsRequest>,
                        ) -> Self::Future {
                            let inner = Arc::clone(&self.0);
                            let fut = async move {
                                <T as VaultService>::append_persona_mappings(
                                        &inner,
                                        request,
                                    )
                                    .await
                            };
                            Box::pin(fut)
                        }
                    }
                    let accept_compression_encodings = self.accept_compression_encodings;
                    let send_compression_encodings = self.send_compression_encodings;
                    let max_decoding_message_size = self.max_decoding_message_size;
                    let max_encoding_message_size = self.max_encoding_message_size;
                    let inner = self.inner.clone();
                    let fut = async move {
                        let method = AppendPersonaMappingsSvc(inner);
                        let codec = tonic_prost::ProstCodec::default();
                        let mut grpc = tonic::server::Grpc::new(codec)
                            .apply_compression_config(
                                accept_compression_encodings,
                                send_compression_encodings,
                            )
                            .apply_max_message_size_config(
                                max_decoding_message_size,
                                max_encoding_message_size,
                            );
                        let res = grpc.unary(method, req).await;
                        Ok(res)
                    };
                    Box::pin(fut)
                }
                "/clara.vault.v1.VaultService/CreateTaskKeys" => {
                    #[allow(non_camel_case_types)]
                    struct CreateTaskKeysSvc<T: VaultService>(pub Arc<T>);
                    impl<
                        T: VaultService,
                    > tonic::server::UnaryService<super::CreateTaskKeysRequest>
                    for CreateTaskKeysSvc<T> {
                        type Response = super::CreateTaskKeysResponse;
                        type Future = BoxFuture<
                            tonic::Response<Self::Response>,
                            tonic::Status,
                        >;
                        fn call(
                            &mut self,
                            request: tonic::Request<super::CreateTaskKeysRequest>,
                        ) -> Self::Future {
                            let inner = Arc::clone(&self.0);
                            let fut = async move {
                                <T as VaultService>::create_task_keys(&inner, request).await
                            };
                            Box::pin(fut)
                        }
                    }
                    let accept_compression_encodings = self.accept_compression_encodings;
                    let send_compression_encodings = self.send_compression_encodings;
                    let max_decoding_message_size = self.max_decoding_message_size;
                    let max_encoding_message_size = self.max_encoding_message_size;
                    let inner = self.inner.clone();
                    let fut = async move {
                        let method = CreateTaskKeysSvc(inner);
                        let codec = tonic_prost::ProstCodec::default();
                        let mut grpc = tonic::server::Grpc::new(codec)
                            .apply_compression_config(
                                accept_compression_encodings,
                                send_compression_encodings,
                            )
                            .apply_max_message_size_config(
                                max_decoding_message_size,
                                max_encoding_message_size,
                            );
                        let res = grpc.unary(method, req).await;
                        Ok(res)
                    };
                    Box::pin(fut)
                }
                "/clara.vault.v1.VaultService/GetTaskMappings" => {
                    #[allow(non_camel_case_types)]
                    struct GetTaskMappingsSvc<T: VaultService>(pub Arc<T>);
                    impl<
                        T: VaultService,
                    > tonic::server::UnaryService<super::GetTaskMappingsRequest>
                    for GetTaskMappingsSvc<T> {
                        type Response = super::GetTaskMappingsResponse;
                        type Future = BoxFuture<
                            tonic::Response<Self::Response>,
                            tonic::Status,
                        >;
                        fn call(
                            &mut self,
                            request: tonic::Request<super::GetTaskMappingsRequest>,
                        ) -> Self::Future {
                            let inner = Arc::clone(&self.0);
                            let fut = async move {
                                <T as VaultService>::get_task_mappings(&inner, request)
                                    .await
                            };
                            Box::pin(fut)
                        }
                    }
                    let accept_compression_encodings = self.accept_compression_encodings;
                    let send_compression_encodings = self.send_compression_encodings;
                    let max_decoding_message_size = self.max_decoding_message_size;
                    let max_encoding_message_size = self.max_encoding_message_size;
                    let inner = self.inner.clone();
                    let fut = async move {
                        let method = GetTaskMappingsSvc(inner);
                        let codec = tonic_prost::ProstCodec::default();
                        let mut grpc = tonic::server::Grpc::new(codec)
                            .apply_compression_config(
                                accept_compression_encodings,
                                send_compression_encodings,
                            )
                            .apply_max_message_size_config(
                                max_decoding_message_size,
                                max_encoding_message_size,
                            );
                        let res = grpc.unary(method, req).await;
                        Ok(res)
                    };
                    Box::pin(fut)
                }
                "/clara.vault.v1.VaultService/AppendTaskMappings" => {
                    #[allow(non_camel_case_types)]
                    struct AppendTaskMappingsSvc<T: VaultService>(pub Arc<T>);
                    impl<
                        T: VaultService,
                    > tonic::server::UnaryService<super::AppendTaskMappingsRequest>
                    for AppendTaskMappingsSvc<T> {
                        type Response = super::AppendTaskMappingsResponse;
                        type Future = BoxFuture<
                            tonic::Response<Self::Response>,
                            tonic::Status,
                        >;
                        fn call(
                            &mut self,
                            request: tonic::Request<super::AppendTaskMappingsRequest>,
                        ) -> Self::Future {
                            let inner = Arc::clone(&self.0);
                            let fut = async move {
                                <T as VaultService>::append_task_mappings(&inner, request)
                                    .await
                            };
                            Box::pin(fut)
                        }
                    }
                    let accept_compression_encodings = self.accept_compression_encodings;
                    let send_compression_encodings = self.send_compression_encodings;
                    let max_decoding_message_size = self.max_decoding_message_size;
                    let max_encoding_message_size = self.max_encoding_message_size;
                    let inner = self.inner.clone();
                    let fut = async move {
                        let method = AppendTaskMappingsSvc(inner);
                        let codec = tonic_prost::ProstCodec::default();
                        let mut grpc = tonic::server::Grpc::new(codec)
                            .apply_compression_config(
                                accept_compression_encodings,
                                send_compression_encodings,
                            )
                            .apply_max_message_size_config(
                                max_decoding_message_size,
                                max_encoding_message_size,
                            );
                        let res = grpc.unary(method, req).await;
                        Ok(res)
                    };
                    Box::pin(fut)
                }
                "/clara.vault.v1.VaultService/GetVariantDigests" => {
                    #[allow(non_camel_case_types)]
                    struct GetVariantDigestsSvc<T: VaultService>(pub Arc<T>);
                    impl<
                        T: VaultService,
                    > tonic::server::UnaryService<super::GetVariantDigestsRequest>
                    for GetVariantDigestsSvc<T> {
                        type Response = super::GetVariantDigestsResponse;
                        type Future = BoxFuture<
                            tonic::Response<Self::Response>,
                            tonic::Status,
                        >;
                        fn call(
                            &mut self,
                            request: tonic::Request<super::GetVariantDigestsRequest>,
                        ) -> Self::Future {
                            let inner = Arc::clone(&self.0);
                            let fut = async move {
                                <T as VaultService>::get_variant_digests(&inner, request)
                                    .await
                            };
                            Box::pin(fut)
                        }
                    }
                    let accept_compression_encodings = self.accept_compression_encodings;
                    let send_compression_encodings = self.send_compression_encodings;
                    let max_decoding_message_size = self.max_decoding_message_size;
                    let max_encoding_message_size = self.max_encoding_message_size;
                    let inner = self.inner.clone();
                    let fut = async move {
                        let method = GetVariantDigestsSvc(inner);
                        let codec = tonic_prost::ProstCodec::default();
                        let mut grpc = tonic::server::Grpc::new(codec)
                            .apply_compression_config(
                                accept_compression_encodings,
                                send_compression_encodings,
                            )
                            .apply_max_message_size_config(
                                max_decoding_message_size,
                                max_encoding_message_size,
                            );
                        let res = grpc.unary(method, req).await;
                        Ok(res)
                    };
                    Box::pin(fut)
                }
                "/clara.vault.v1.VaultService/ShredTask" => {
                    #[allow(non_camel_case_types)]
                    struct ShredTaskSvc<T: VaultService>(pub Arc<T>);
                    impl<
                        T: VaultService,
                    > tonic::server::UnaryService<super::ShredTaskRequest>
                    for ShredTaskSvc<T> {
                        type Response = super::ShredTaskResponse;
                        type Future = BoxFuture<
                            tonic::Response<Self::Response>,
                            tonic::Status,
                        >;
                        fn call(
                            &mut self,
                            request: tonic::Request<super::ShredTaskRequest>,
                        ) -> Self::Future {
                            let inner = Arc::clone(&self.0);
                            let fut = async move {
                                <T as VaultService>::shred_task(&inner, request).await
                            };
                            Box::pin(fut)
                        }
                    }
                    let accept_compression_encodings = self.accept_compression_encodings;
                    let send_compression_encodings = self.send_compression_encodings;
                    let max_decoding_message_size = self.max_decoding_message_size;
                    let max_encoding_message_size = self.max_encoding_message_size;
                    let inner = self.inner.clone();
                    let fut = async move {
                        let method = ShredTaskSvc(inner);
                        let codec = tonic_prost::ProstCodec::default();
                        let mut grpc = tonic::server::Grpc::new(codec)
                            .apply_compression_config(
                                accept_compression_encodings,
                                send_compression_encodings,
                            )
                            .apply_max_message_size_config(
                                max_decoding_message_size,
                                max_encoding_message_size,
                            );
                        let res = grpc.unary(method, req).await;
                        Ok(res)
                    };
                    Box::pin(fut)
                }
                "/clara.vault.v1.VaultService/ShredEmployee" => {
                    #[allow(non_camel_case_types)]
                    struct ShredEmployeeSvc<T: VaultService>(pub Arc<T>);
                    impl<
                        T: VaultService,
                    > tonic::server::UnaryService<super::ShredEmployeeRequest>
                    for ShredEmployeeSvc<T> {
                        type Response = super::ShredEmployeeResponse;
                        type Future = BoxFuture<
                            tonic::Response<Self::Response>,
                            tonic::Status,
                        >;
                        fn call(
                            &mut self,
                            request: tonic::Request<super::ShredEmployeeRequest>,
                        ) -> Self::Future {
                            let inner = Arc::clone(&self.0);
                            let fut = async move {
                                <T as VaultService>::shred_employee(&inner, request).await
                            };
                            Box::pin(fut)
                        }
                    }
                    let accept_compression_encodings = self.accept_compression_encodings;
                    let send_compression_encodings = self.send_compression_encodings;
                    let max_decoding_message_size = self.max_decoding_message_size;
                    let max_encoding_message_size = self.max_encoding_message_size;
                    let inner = self.inner.clone();
                    let fut = async move {
                        let method = ShredEmployeeSvc(inner);
                        let codec = tonic_prost::ProstCodec::default();
                        let mut grpc = tonic::server::Grpc::new(codec)
                            .apply_compression_config(
                                accept_compression_encodings,
                                send_compression_encodings,
                            )
                            .apply_max_message_size_config(
                                max_decoding_message_size,
                                max_encoding_message_size,
                            );
                        let res = grpc.unary(method, req).await;
                        Ok(res)
                    };
                    Box::pin(fut)
                }
                "/clara.vault.v1.VaultService/StoreFile" => {
                    #[allow(non_camel_case_types)]
                    struct StoreFileSvc<T: VaultService>(pub Arc<T>);
                    impl<
                        T: VaultService,
                    > tonic::server::UnaryService<super::StoreFileRequest>
                    for StoreFileSvc<T> {
                        type Response = super::StoreFileResponse;
                        type Future = BoxFuture<
                            tonic::Response<Self::Response>,
                            tonic::Status,
                        >;
                        fn call(
                            &mut self,
                            request: tonic::Request<super::StoreFileRequest>,
                        ) -> Self::Future {
                            let inner = Arc::clone(&self.0);
                            let fut = async move {
                                <T as VaultService>::store_file(&inner, request).await
                            };
                            Box::pin(fut)
                        }
                    }
                    let accept_compression_encodings = self.accept_compression_encodings;
                    let send_compression_encodings = self.send_compression_encodings;
                    let max_decoding_message_size = self.max_decoding_message_size;
                    let max_encoding_message_size = self.max_encoding_message_size;
                    let inner = self.inner.clone();
                    let fut = async move {
                        let method = StoreFileSvc(inner);
                        let codec = tonic_prost::ProstCodec::default();
                        let mut grpc = tonic::server::Grpc::new(codec)
                            .apply_compression_config(
                                accept_compression_encodings,
                                send_compression_encodings,
                            )
                            .apply_max_message_size_config(
                                max_decoding_message_size,
                                max_encoding_message_size,
                            );
                        let res = grpc.unary(method, req).await;
                        Ok(res)
                    };
                    Box::pin(fut)
                }
                "/clara.vault.v1.VaultService/GetFile" => {
                    #[allow(non_camel_case_types)]
                    struct GetFileSvc<T: VaultService>(pub Arc<T>);
                    impl<
                        T: VaultService,
                    > tonic::server::UnaryService<super::GetFileRequest>
                    for GetFileSvc<T> {
                        type Response = super::GetFileResponse;
                        type Future = BoxFuture<
                            tonic::Response<Self::Response>,
                            tonic::Status,
                        >;
                        fn call(
                            &mut self,
                            request: tonic::Request<super::GetFileRequest>,
                        ) -> Self::Future {
                            let inner = Arc::clone(&self.0);
                            let fut = async move {
                                <T as VaultService>::get_file(&inner, request).await
                            };
                            Box::pin(fut)
                        }
                    }
                    let accept_compression_encodings = self.accept_compression_encodings;
                    let send_compression_encodings = self.send_compression_encodings;
                    let max_decoding_message_size = self.max_decoding_message_size;
                    let max_encoding_message_size = self.max_encoding_message_size;
                    let inner = self.inner.clone();
                    let fut = async move {
                        let method = GetFileSvc(inner);
                        let codec = tonic_prost::ProstCodec::default();
                        let mut grpc = tonic::server::Grpc::new(codec)
                            .apply_compression_config(
                                accept_compression_encodings,
                                send_compression_encodings,
                            )
                            .apply_max_message_size_config(
                                max_decoding_message_size,
                                max_encoding_message_size,
                            );
                        let res = grpc.unary(method, req).await;
                        Ok(res)
                    };
                    Box::pin(fut)
                }
                "/clara.vault.v1.VaultService/StoreCredential" => {
                    #[allow(non_camel_case_types)]
                    struct StoreCredentialSvc<T: VaultService>(pub Arc<T>);
                    impl<
                        T: VaultService,
                    > tonic::server::UnaryService<super::StoreCredentialRequest>
                    for StoreCredentialSvc<T> {
                        type Response = super::StoreCredentialResponse;
                        type Future = BoxFuture<
                            tonic::Response<Self::Response>,
                            tonic::Status,
                        >;
                        fn call(
                            &mut self,
                            request: tonic::Request<super::StoreCredentialRequest>,
                        ) -> Self::Future {
                            let inner = Arc::clone(&self.0);
                            let fut = async move {
                                <T as VaultService>::store_credential(&inner, request).await
                            };
                            Box::pin(fut)
                        }
                    }
                    let accept_compression_encodings = self.accept_compression_encodings;
                    let send_compression_encodings = self.send_compression_encodings;
                    let max_decoding_message_size = self.max_decoding_message_size;
                    let max_encoding_message_size = self.max_encoding_message_size;
                    let inner = self.inner.clone();
                    let fut = async move {
                        let method = StoreCredentialSvc(inner);
                        let codec = tonic_prost::ProstCodec::default();
                        let mut grpc = tonic::server::Grpc::new(codec)
                            .apply_compression_config(
                                accept_compression_encodings,
                                send_compression_encodings,
                            )
                            .apply_max_message_size_config(
                                max_decoding_message_size,
                                max_encoding_message_size,
                            );
                        let res = grpc.unary(method, req).await;
                        Ok(res)
                    };
                    Box::pin(fut)
                }
                "/clara.vault.v1.VaultService/GetCredential" => {
                    #[allow(non_camel_case_types)]
                    struct GetCredentialSvc<T: VaultService>(pub Arc<T>);
                    impl<
                        T: VaultService,
                    > tonic::server::UnaryService<super::GetCredentialRequest>
                    for GetCredentialSvc<T> {
                        type Response = super::GetCredentialResponse;
                        type Future = BoxFuture<
                            tonic::Response<Self::Response>,
                            tonic::Status,
                        >;
                        fn call(
                            &mut self,
                            request: tonic::Request<super::GetCredentialRequest>,
                        ) -> Self::Future {
                            let inner = Arc::clone(&self.0);
                            let fut = async move {
                                <T as VaultService>::get_credential(&inner, request).await
                            };
                            Box::pin(fut)
                        }
                    }
                    let accept_compression_encodings = self.accept_compression_encodings;
                    let send_compression_encodings = self.send_compression_encodings;
                    let max_decoding_message_size = self.max_decoding_message_size;
                    let max_encoding_message_size = self.max_encoding_message_size;
                    let inner = self.inner.clone();
                    let fut = async move {
                        let method = GetCredentialSvc(inner);
                        let codec = tonic_prost::ProstCodec::default();
                        let mut grpc = tonic::server::Grpc::new(codec)
                            .apply_compression_config(
                                accept_compression_encodings,
                                send_compression_encodings,
                            )
                            .apply_max_message_size_config(
                                max_decoding_message_size,
                                max_encoding_message_size,
                            );
                        let res = grpc.unary(method, req).await;
                        Ok(res)
                    };
                    Box::pin(fut)
                }
                "/clara.vault.v1.VaultService/StoreCard" => {
                    #[allow(non_camel_case_types)]
                    struct StoreCardSvc<T: VaultService>(pub Arc<T>);
                    impl<
                        T: VaultService,
                    > tonic::server::UnaryService<super::StoreCardRequest>
                    for StoreCardSvc<T> {
                        type Response = super::StoreCardResponse;
                        type Future = BoxFuture<
                            tonic::Response<Self::Response>,
                            tonic::Status,
                        >;
                        fn call(
                            &mut self,
                            request: tonic::Request<super::StoreCardRequest>,
                        ) -> Self::Future {
                            let inner = Arc::clone(&self.0);
                            let fut = async move {
                                <T as VaultService>::store_card(&inner, request).await
                            };
                            Box::pin(fut)
                        }
                    }
                    let accept_compression_encodings = self.accept_compression_encodings;
                    let send_compression_encodings = self.send_compression_encodings;
                    let max_decoding_message_size = self.max_decoding_message_size;
                    let max_encoding_message_size = self.max_encoding_message_size;
                    let inner = self.inner.clone();
                    let fut = async move {
                        let method = StoreCardSvc(inner);
                        let codec = tonic_prost::ProstCodec::default();
                        let mut grpc = tonic::server::Grpc::new(codec)
                            .apply_compression_config(
                                accept_compression_encodings,
                                send_compression_encodings,
                            )
                            .apply_max_message_size_config(
                                max_decoding_message_size,
                                max_encoding_message_size,
                            );
                        let res = grpc.unary(method, req).await;
                        Ok(res)
                    };
                    Box::pin(fut)
                }
                "/clara.vault.v1.VaultService/GetCard" => {
                    #[allow(non_camel_case_types)]
                    struct GetCardSvc<T: VaultService>(pub Arc<T>);
                    impl<
                        T: VaultService,
                    > tonic::server::UnaryService<super::GetCardRequest>
                    for GetCardSvc<T> {
                        type Response = super::GetCardResponse;
                        type Future = BoxFuture<
                            tonic::Response<Self::Response>,
                            tonic::Status,
                        >;
                        fn call(
                            &mut self,
                            request: tonic::Request<super::GetCardRequest>,
                        ) -> Self::Future {
                            let inner = Arc::clone(&self.0);
                            let fut = async move {
                                <T as VaultService>::get_card(&inner, request).await
                            };
                            Box::pin(fut)
                        }
                    }
                    let accept_compression_encodings = self.accept_compression_encodings;
                    let send_compression_encodings = self.send_compression_encodings;
                    let max_decoding_message_size = self.max_decoding_message_size;
                    let max_encoding_message_size = self.max_encoding_message_size;
                    let inner = self.inner.clone();
                    let fut = async move {
                        let method = GetCardSvc(inner);
                        let codec = tonic_prost::ProstCodec::default();
                        let mut grpc = tonic::server::Grpc::new(codec)
                            .apply_compression_config(
                                accept_compression_encodings,
                                send_compression_encodings,
                            )
                            .apply_max_message_size_config(
                                max_decoding_message_size,
                                max_encoding_message_size,
                            );
                        let res = grpc.unary(method, req).await;
                        Ok(res)
                    };
                    Box::pin(fut)
                }
                "/clara.vault.v1.VaultService/ListDecoyMessages" => {
                    #[allow(non_camel_case_types)]
                    struct ListDecoyMessagesSvc<T: VaultService>(pub Arc<T>);
                    impl<
                        T: VaultService,
                    > tonic::server::UnaryService<super::ListDecoyMessagesRequest>
                    for ListDecoyMessagesSvc<T> {
                        type Response = super::ListDecoyMessagesResponse;
                        type Future = BoxFuture<
                            tonic::Response<Self::Response>,
                            tonic::Status,
                        >;
                        fn call(
                            &mut self,
                            request: tonic::Request<super::ListDecoyMessagesRequest>,
                        ) -> Self::Future {
                            let inner = Arc::clone(&self.0);
                            let fut = async move {
                                <T as VaultService>::list_decoy_messages(&inner, request)
                                    .await
                            };
                            Box::pin(fut)
                        }
                    }
                    let accept_compression_encodings = self.accept_compression_encodings;
                    let send_compression_encodings = self.send_compression_encodings;
                    let max_decoding_message_size = self.max_decoding_message_size;
                    let max_encoding_message_size = self.max_encoding_message_size;
                    let inner = self.inner.clone();
                    let fut = async move {
                        let method = ListDecoyMessagesSvc(inner);
                        let codec = tonic_prost::ProstCodec::default();
                        let mut grpc = tonic::server::Grpc::new(codec)
                            .apply_compression_config(
                                accept_compression_encodings,
                                send_compression_encodings,
                            )
                            .apply_max_message_size_config(
                                max_decoding_message_size,
                                max_encoding_message_size,
                            );
                        let res = grpc.unary(method, req).await;
                        Ok(res)
                    };
                    Box::pin(fut)
                }
                _ => {
                    Box::pin(async move {
                        let mut response = http::Response::new(
                            tonic::body::Body::default(),
                        );
                        let headers = response.headers_mut();
                        headers
                            .insert(
                                tonic::Status::GRPC_STATUS,
                                (tonic::Code::Unimplemented as i32).into(),
                            );
                        headers
                            .insert(
                                http::header::CONTENT_TYPE,
                                tonic::metadata::GRPC_CONTENT_TYPE,
                            );
                        Ok(response)
                    })
                }
            }
        }
    }
    impl<T> Clone for VaultServiceServer<T> {
        fn clone(&self) -> Self {
            let inner = self.inner.clone();
            Self {
                inner,
                accept_compression_encodings: self.accept_compression_encodings,
                send_compression_encodings: self.send_compression_encodings,
                max_decoding_message_size: self.max_decoding_message_size,
                max_encoding_message_size: self.max_encoding_message_size,
            }
        }
    }
    /// Generated gRPC service name
    pub const SERVICE_NAME: &str = "clara.vault.v1.VaultService";
    impl<T> tonic::server::NamedService for VaultServiceServer<T> {
        const NAME: &'static str = SERVICE_NAME;
    }
}
