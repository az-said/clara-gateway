package main

import (
	"log"
	"net"
	"os"

	vaultv1 "github.com/az-said/clara-gateway/gen/go/clara/vault/v1"
	"github.com/az-said/clara-gateway/internal/audit"
	"github.com/az-said/clara-gateway/internal/vaultmem"
	"github.com/az-said/clara-gateway/services/vault"
	"google.golang.org/grpc"
)

func main() {
	addr := os.Getenv("CLARA_VAULT_GRPC")
	if addr == "" {
		addr = "127.0.0.1:50051"
	}
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatal(err)
	}
	gs := grpc.NewServer()
	vaultv1.RegisterVaultServiceServer(gs, vault.New(vaultmem.New(), audit.New()))
	log.Printf("VaultService gRPC on %s", addr)
	if err := gs.Serve(lis); err != nil {
		log.Fatal(err)
	}
}
