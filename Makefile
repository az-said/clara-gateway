.PHONY: all proto proto-lint proto-breaking build test fmt vet canary-verify canary-scan ci skyfare browser mask mask-test vault router gateway policy clara projection console-typecheck projection-typecheck clean

all: build test

## Protobuf (ADR 0014)
proto: proto-lint
	buf format -w
	buf generate

proto-lint:
	buf lint

proto-breaking:
	buf breaking --against ".git#branch=main"

## Go
build:
	go build ./...

test:
	go test -race -count=1 ./...

fmt:
	gofmt -w internal tools fixtures services

vet:
	go vet ./...

## Canary gate (ADR 0017). Scans agent-bound traffic captured by tests and the repo.
canary-verify:
	go run ./tools/canary verify -canaries testdata/canaries.json

canary-scan: canary-verify
	@mkdir -p artifacts/agent-egress
	go run ./tools/canary scan -canaries testdata/canaries.json -exclude gen -exclude internal/canary/wordlists.go \
		artifacts/agent-egress docs fixtures services proto tools internal engines apps deploy README.md

## Rust mask engine
mask:
	cargo build --manifest-path engines/mask/Cargo.toml

mask-test:
	cargo test --manifest-path engines/mask/Cargo.toml
	cargo check --manifest-path engines/mask/Cargo.toml --no-default-features --target wasm32-unknown-unknown

## Everything CI runs
console-typecheck:
	cd apps/console && npm run typecheck

projection-typecheck:
	cd apps/projection && npm run typecheck

ci: proto-lint vet build test mask-test canary-scan
	@test -z "$$(gofmt -l .)" || { gofmt -l .; echo "gofmt: files need formatting"; exit 1; }
	@buf generate && git diff --quiet -- gen/ || { echo "gen/ is stale: run make proto"; exit 1; }
	@echo "ci: OK"

## Fixture
skyfare:
	go run ./fixtures/skyfare/cmd/skyfare

browser:
	go run ./services/browser/cmd/clara-browser

vault:
	go run ./services/vault/cmd/clara-vault

router:
	go run ./services/router/cmd/clara-router

gateway:
	go run ./services/gateway/cmd/clara-gateway

policy:
	go run ./services/policy/cmd/clara-policy

clara:
	go run ./services/clara/cmd/clara-demo

projection:
	cd apps/projection && npm install && CLARA_BROWSER_URL=http://127.0.0.1:8790 npm run dev

clean:
	rm -rf artifacts/agent-egress/*
	@touch artifacts/agent-egress/.gitkeep
