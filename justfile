default:
    @just --list

format:
    gofmt -w ./cmd ./internal

lint:
    @files=$(gofmt -l ./cmd ./internal); if [ -n "$files" ]; then echo "$files"; exit 1; fi
    go vet ./...

test:
    go test -race ./...

bench:
    go test -run '^$' -bench . -benchmem ./...

build:
    mkdir -p build
    go build -trimpath -ldflags="-s -w" -o build/sit ./cmd

build-install: build
    install -Dm755 build/sit "${BIN_DIR:-$HOME/.local/bin}/sit"

run *args:
    go run ./cmd {{args}}
