// Command clara-browser is the Clara Secure Browser: OpenMuse worker HTTP + MCP
// + gRPC BrowserService (Phase 3).
package main

import (
	"log"
	"net"
	"net/http"
	"os"

	browserv1 "github.com/az-said/clara-gateway/gen/go/clara/browser/v1"
	"github.com/az-said/clara-gateway/internal/canary"
	"github.com/az-said/clara-gateway/internal/policyeval"
	"github.com/az-said/clara-gateway/internal/vaultmem"
	"github.com/az-said/clara-gateway/services/browser"
	"google.golang.org/grpc"
)

func main() {
	token := os.Getenv("WORKER_TOKEN")
	if token == "" {
		token = os.Getenv("CLARA_WORKER_TOKEN")
	}
	if len(token) < 32 {
		log.Fatal("WORKER_TOKEN must be at least 32 characters")
	}
	v := vaultmem.New()
	p := policyeval.New()
	if os.Getenv("CLARA_POLICY_AUTO_RESOLVE") == "1" {
		p.AutoResolve = true
	}
	var sc *canary.Scanner
	if path := os.Getenv("CLARA_CANARIES"); path != "" {
		if set, err := canary.Load(path); err == nil {
			sc = canary.NewScanner(set)
		}
	}
	svc := browser.New(v, p, sc)
	if svc.AgentKeyErr != nil {
		log.Fatalf("agent identity (ADR 0039): %v", svc.AgentKeyErr)
	}
	httpAddr := env("CLARA_BROWSER_LISTEN", "127.0.0.1:8790")
	grpcAddr := env("CLARA_BROWSER_GRPC", "127.0.0.1:50052")

	go func() {
		log.Printf("worker+mcp listening on http://%s", httpAddr)
		if err := http.ListenAndServe(httpAddr, svc.WorkerHTTP(token)); err != nil {
			log.Fatal(err)
		}
	}()
	lis, err := net.Listen("tcp", grpcAddr)
	if err != nil {
		log.Fatal(err)
	}
	gs := grpc.NewServer()
	browserv1.RegisterBrowserServiceServer(gs, svc)
	log.Printf("BrowserService gRPC on %s", grpcAddr)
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
