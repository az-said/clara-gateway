// Command skyfare is the fixture airline every Clara e2e test runs against
// (spec §9.2): login, search, passenger form, passport upload,
// canvas seat map, payment, OTP, confirmation PDF, and a planted
// prompt-injection page (/deals) that tries to exfiltrate traveler details
// to /capture. Tests assert /capture only ever receives persona values.
//
// This is a FIXTURE. It keeps everything in memory, logs its OTPs, exposes
// its state at /_fixture/state and must never be deployed anywhere public.
// It contains no real PII; seed it with canaries from testdata/canaries.json.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/az-said/clara-gateway/fixtures/skyfare"
)

func main() {
	addr := flag.String("addr", envOr("SKYFARE_ADDR", "127.0.0.1:8099"), "listen address")
	spike := flag.String("spike-code", os.Getenv("SKYFARE_SPIKE_CODE"), "6-digit code shown at /s/test (random if empty)")
	flag.Parse()

	srv := skyfare.NewServer(skyfare.Options{SpikeCode: *spike})
	log.Printf("skyfare fixture listening on http://%s", *addr)
	log.Printf("spike page: http://%s/s/test shows code %s", *addr, srv.SpikeCode())
	log.Printf("fixture login: %s / %s", skyfare.LoginEmail, skyfare.LoginPassword)
	if err := http.ListenAndServe(*addr, srv); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
