package main

import (
	"log"
	"net"
	"os"

	policyv1 "github.com/az-said/clara-gateway/gen/go/clara/policy/v1"
	"github.com/az-said/clara-gateway/internal/policyeval"
	"github.com/az-said/clara-gateway/services/policy"
	"google.golang.org/grpc"
)

func main() {
	addr := os.Getenv("CLARA_POLICY_GRPC")
	if addr == "" {
		addr = "127.0.0.1:50054"
	}
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatal(err)
	}
	gs := grpc.NewServer()
	policyv1.RegisterPolicyServiceServer(gs, policy.New(policyeval.New()))
	log.Printf("PolicyService gRPC on %s", addr)
	if err := gs.Serve(lis); err != nil {
		log.Fatal(err)
	}
}
