set dotenv-load := true

version := env_var_or_default("NIMONSTRATE_VERSION", `git describe --tags --always --dirty 2>/dev/null || echo dev`)
ldflags := "-X github.com/nimling/nimonstrate/nimonstrate.build=" + version

default:
    @just --list

overlay:
    pnpm --dir packages/nimonstrate-vite install --frozen-lockfile
    pnpm --dir packages/nimonstrate-vite build
    mkdir -p nimonstrate/overlay/dist
    cp packages/nimonstrate-vite/dist/overlay.iife.js nimonstrate/overlay/dist/overlay.js

build: overlay
    go build -ldflags "{{ldflags}}" -o bin/nimonstrate .

install:
    sh scripts/install-cli.sh

test:
    go test -shuffle=on ./...
    pnpm --dir packages/nimonstrate-vite test

lint:
    pnpm --dir packages/nimonstrate-vite lint

vet:
    go vet ./...

fmt:
    go fmt ./...

tidy:
    go mod tidy

check: overlay fmt vet lint test

skill: build
    ./bin/nimonstrate skill install

plugin: build
    ./bin/nimonstrate plugin install

completion: build
    ./bin/nimonstrate completion --auto --skill

version: build
    ./bin/nimonstrate version
