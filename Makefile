.DEFAULT_GOAL := help
.PHONY: help build verify test lint podman check index
help:
	@echo "make podman  Build and test in rootless Podman"
	@echo "make verify  Format check, vet, race tests and local build"
	@echo "make check   Check the archive selected by ARMA_WIKI_ZIM"

build:
	go build -mod=vendor -trimpath -buildvcs=false -o dist/arma-wiki-mcp .

lint:
	@test -z "$$(gofmt -l *.go)" || { gofmt -l *.go; exit 1; }
	@awk 'FNR == 1 {lines = 0} /[^[:space:]]/ && !/^[[:space:]]*\/\// {lines++} lines > 400 {print FILENAME ": split file over 400 code lines"; exit 1}' *.go
	go vet -mod=vendor ./...

test:
	go test -mod=vendor -timeout=120s -race -coverpkg=./... -coverprofile=coverage.out ./...
	@go tool cover -func=coverage.out | tail -1

verify: lint test build

podman:
	podman build --layers -t localhost/arma-mcp containers
	mkdir -p dist
	bash -o pipefail -c 'tar cf - *.go internal vendor go.mod go.sum Makefile | podman run --rm --network=none -i --cap-drop=all --security-opt=no-new-privileges localhost/arma-mcp bash -ec "tar --no-same-owner -xf -; make verify >&2; tar cf - dist" | tar xf -'

check: build
	dist/arma-wiki-mcp -check

index: build
	dist/arma-wiki-mcp -rebuild-index
