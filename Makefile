.PHONY: all build test lint coverage

all: build lint test

VERSION ?= dev

build:
	go build -ldflags "-X main.version=$(VERSION)" ./...

test:
	go test ./...

lint:
	@command -v golangci-lint >/dev/null 2>&1 && golangci-lint run || echo "golangci-lint not installed, skipping lint"

coverage:
	go test -coverprofile=coverage.out ./... && go tool cover -func=coverage.out
