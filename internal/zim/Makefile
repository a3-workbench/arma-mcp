.PHONY: check test cover fuzz bench interop

check:
	test -z "$$(gofmt -l .)"
	go vet ./...
	go fix ./...
	staticcheck ./...
	golangci-lint run ./...
	gosec -quiet ./...
	go test -race ./...

test:
	go test ./...

cover:
	go test -coverprofile=cover.out ./...
	go tool cover -func=cover.out

fuzz:
	go test -run '^$$' -fuzz '^FuzzOpen$$' -fuzztime=30s .
	go test -run '^$$' -fuzz '^FuzzClusterOffsets$$' -fuzztime=30s .
	go test -run '^$$' -fuzz '^FuzzParseDirent$$' -fuzztime=30s .
	go test -run '^$$' -fuzz '^FuzzZstdDecompress$$' -fuzztime=30s ./internal/codec

bench:
	go test -run '^$$' -bench=. -benchtime=1s .

interop:
	./scripts/check-libzim-interop.sh
