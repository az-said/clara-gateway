package main

import (
	"log"
	"net/http"
	"os"

	"github.com/az-said/clara-gateway/internal/audit"
	"github.com/az-said/clara-gateway/internal/vaultmem"
	"github.com/az-said/clara-gateway/services/gateway"
	"github.com/az-said/clara-gateway/services/router"
)

func main() {
	addr := env("CLARA_GATEWAY_LISTEN", "127.0.0.1:8080")
	v := vaultmem.New()
	logChain := audit.New()
	rt := router.New(v, logChain)
	rt.WorkerURL = env("BROWSER_WORKER_URL", "http://127.0.0.1:8790")
	rt.WorkerTok = os.Getenv("WORKER_TOKEN")
	rt.FixtureURL = env("CLARA_SKYFARE_URL", "http://127.0.0.1:8099")
	gw := gateway.New(rt, v, logChain)
	log.Printf("clara-gateway on http://%s", addr)
	if err := http.ListenAndServe(addr, gw.Handler()); err != nil {
		log.Fatal(err)
	}
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
