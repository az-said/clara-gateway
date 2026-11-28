use clara_mask::grpc::MaskServer;
use clara_mask::maskv1::mask_service_server::MaskServiceServer;
use std::net::SocketAddr;

#[tokio::main]
async fn main() -> Result<(), Box<dyn std::error::Error>> {
    tracing_subscriber::fmt()
        .with_env_filter(tracing_subscriber::EnvFilter::from_default_env())
        .init();
    let addr: SocketAddr = std::env::var("CLARA_MASK_LISTEN")
        .unwrap_or_else(|_| "127.0.0.1:50051".into())
        .parse()?;
    let server = MaskServer::from_env().map_err(|e| {
        eprintln!("clara-mask-server: {e}");
        e
    })?;
    tracing::info!("clara-mask listening on {addr}");
    tonic::transport::Server::builder()
        .add_service(MaskServiceServer::new(server))
        .serve(addr)
        .await?;
    Ok(())
}
