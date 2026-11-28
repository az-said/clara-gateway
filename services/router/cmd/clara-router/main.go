package main

import (
	"log"
	"net"
	"os"

	routerv1 "github.com/az-said/clara-gateway/gen/go/clara/router/v1"
	"github.com/az-said/clara-gateway/internal/audit"
	"github.com/az-said/clara-gateway/internal/vaultmem"
	"github.com/az-said/clara-gateway/services/router"
	"google.golang.org/grpc"
)

func main() {
	addr := env("CLARA_ROUTER_GRPC", "127.0.0.1:50053")
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatal(err)
	}
	svc := router.New(vaultmem.New(), audit.New())
	svc.WorkerURL = env("BROWSER_WORKER_URL", "http://127.0.0.1:8790")
	svc.WorkerTok = env("WORKER_TOKEN", "")
	svc.FixtureURL = env("CLARA_SKYFARE_URL", "http://127.0.0.1:8099")
	gs := grpc.NewServer()
	routerv1.RegisterRouterServiceServer(gs, svc)
	log.Printf("RouterService gRPC on %s", addr)
	if err := gs.Serve(lis); err != nil {
		log.Fatal(err)
	}
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
