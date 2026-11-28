package main

import (
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/az-said/clara-gateway/fixtures/skyfare"
	"github.com/az-said/clara-gateway/internal/audit"
	"github.com/az-said/clara-gateway/internal/canary"
	"github.com/az-said/clara-gateway/internal/policyeval"
	"github.com/az-said/clara-gateway/internal/seed"
	"github.com/az-said/clara-gateway/internal/vaultmem"
	"github.com/az-said/clara-gateway/services/browser"
	"github.com/az-said/clara-gateway/services/gateway"
	"github.com/az-said/clara-gateway/services/router"
)

func main() {
	token := os.Getenv("WORKER_TOKEN")
	if len(token) < 32 {
		token = "clara-gw-dev-token-must-be-32-ch"
	}
	logChain := audit.New()
	v := vaultmem.New()
	p := policyeval.New()
	p.AutoResolve = true
	p.SetLog(logChain)
	var sc *canary.Scanner
	if set, err := canary.Load(seed.CanariesPath()); err == nil {
		sc = canary.NewScanner(set)
	}
	br := browser.New(v, p, sc)
	if br.AgentKeyErr != nil {
		log.Fatalf("agent identity (ADR 0039): %v", br.AgentKeyErr)
	}
	skyAddr := env("CLARA_SKYFARE_LISTEN", "127.0.0.1:8099")
	workerAddr := env("CLARA_BROWSER_LISTEN", "127.0.0.1:8790")
	gwAddr := env("CLARA_GATEWAY_LISTEN", "127.0.0.1:8080")

	go func() {
		log.Printf("skyfare http://%s", skyAddr)
		if err := http.ListenAndServe(skyAddr, skyfare.NewServer(skyfare.Options{})); err != nil {
			log.Fatal(err)
		}
	}()
	go func() {
		log.Printf("clara-browser worker http://%s", workerAddr)
		if err := http.ListenAndServe(workerAddr, br.WorkerHTTP(token)); err != nil {
			log.Fatal(err)
		}
	}()
	rt := router.New(v, logChain)
	rt.WorkerURL = "http://" + workerAddr
	rt.WorkerTok = token
	rt.FixtureURL = "http://" + skyAddr
	gw := gateway.New(rt, v, logChain)
	go func() {
		log.Printf("Clara console http://%s  (OpenMuse: BROWSER_WORKER_URL=http://%s WORKER_TOKEN=%s)", gwAddr, workerAddr, token)
		if err := http.ListenAndServe(gwAddr, gw.Handler()); err != nil {
			log.Fatal(err)
		}
	}()
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	<-ch
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
