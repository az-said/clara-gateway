// Package clara wires the colocated Phase 4 demo process (ADR 0024).
package clara

import (
	"net/http"
	"net/http/httptest"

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

const WorkerToken = "clara-worker-token-for-tests-32ch"

// Stack is skyfare + vault + browser worker + router + gateway in one process.
type Stack struct {
	Vault   *vaultmem.Vault
	Policy  *policyeval.Engine
	Browser *browser.Service
	Router  *router.Service
	Gateway *gateway.Server
	Log     *audit.Log
	Fix     *httptest.Server
	Worker  *httptest.Server
	HTTP    *httptest.Server
	Token   string
}

type Options struct {
	FakeBrowser bool
}

func Start(opt Options) (*Stack, error) {
	log := audit.New()
	v := vaultmem.New()
	p := policyeval.New()
	p.AutoResolve = true
	p.SetLog(log)
	set, err := canary.Load(seed.CanariesPath())
	if err != nil {
		return nil, err
	}
	br := browser.New(v, p, canary.NewScanner(set))
	br.Fake = opt.FakeBrowser
	fix := httptest.NewServer(skyfare.NewServer(skyfare.Options{}))
	worker := httptest.NewServer(br.WorkerHTTP(WorkerToken))
	rt := router.New(v, log)
	rt.WorkerURL = worker.URL
	rt.WorkerTok = WorkerToken
	rt.FixtureURL = fix.URL
	gw := gateway.New(rt, v, log)
	gw.Policy = p
	gw.Browser = br
	httpSrv := httptest.NewServer(gw.Handler())
	return &Stack{
		Vault: v, Policy: p, Browser: br, Router: rt, Gateway: gw, Log: log,
		Fix: fix, Worker: worker, HTTP: httpSrv, Token: "clara-demo",
	}, nil
}

func (s *Stack) Close() {
	if s.HTTP != nil {
		s.HTTP.Close()
	}
	if s.Worker != nil {
		s.Worker.Close()
	}
	if s.Fix != nil {
		s.Fix.Close()
	}
}

func (s *Stack) Client() *http.Client { return s.HTTP.Client() }
