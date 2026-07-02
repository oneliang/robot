.PHONY: all build test clean run install deps fmt lint dev tidy help test-coverage vet

# Variables
GO := go
BINARY := robot
MAIN_PATH := ./cmd/robot
VERSION_PKG := github.com/oneliang/AgentProjects/robot/internal/version

# Build flags
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
BUILD_TIME := $(shell TZ=Asia/Shanghai date '+%Y.%m.%d(%H:%M:%S)')
LDFLAGS := -ldflags "-X $(VERSION_PKG).Version=$(VERSION) -X $(VERSION_PKG).BuildTime=$(BUILD_TIME)"

# Default target
all: deps build

# Download dependencies
deps:
	@echo "Downloading dependencies..."
	$(GO) mod download

# Build the binary
build:
	@echo "Building $(BINARY) (version=$(VERSION), built=$(BUILD_TIME))..."
	$(GO) build $(LDFLAGS) -o bin/$(BINARY) $(MAIN_PATH)

# Run the application
run: build
	@echo "Running $(BINARY)..."
	./bin/$(BINARY)

# Run tests
test:
	@echo "Running tests..."
	$(GO) test ./...

# Run tests with verbose output
test-v:
	@echo "Running tests (verbose)..."
	$(GO) test -v ./...

# Run tests with coverage
test-coverage:
	@echo "Running tests with coverage..."
	$(GO) test -coverprofile=coverage.out ./...
	$(GO) tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report: coverage.html"

# Run go vet
vet:
	@echo "Running go vet..."
	$(GO) vet ./...

# Clean build artifacts
clean:
	@echo "Cleaning..."
	rm -rf bin/
	rm -f coverage.out coverage.html

# Install to GOPATH/bin
install: build
	@echo "Installing $(BINARY)..."
	cp bin/$(BINARY) $(GOPATH)/bin/

# Format code
fmt:
	@echo "Formatting code..."
	$(GO) fmt ./...

# Lint code
lint:
	@echo "Linting code..."
	@which golangci-lint > /dev/null || (echo "Installing golangci-lint..." && go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest)
	golangci-lint run ./...

# Development mode with hot reload
dev:
	@which air > /dev/null || (echo "Installing air..." && go install github.com/cosmtrek/air@latest)
	air

# Tidy modules
tidy:
	$(GO) mod tidy

# Help
help:
	@echo "Available targets:"
	@echo "  all             - Download deps and build (default)"
	@echo "  deps            - Download dependencies"
	@echo "  build           - Build the binary"
	@echo "  run             - Build and run"
	@echo "  test            - Run tests"
	@echo "  test-v          - Run tests (verbose)"
	@echo "  test-coverage   - Run tests with coverage report"
	@echo "  vet             - Run go vet"
	@echo "  clean           - Remove build artifacts"
	@echo "  install         - Install to GOPATH/bin"
	@echo "  fmt             - Format code"
	@echo "  lint            - Lint code"
	@echo "  dev             - Development mode with hot reload"
	@echo "  tidy            - Tidy modules"
