VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build test lint run-local run-http image fake load clean

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/scopus-mcp ./cmd/scopus-mcp

test:
	go test -race -count=1 ./...

lint:
	gofmt -l . && go vet ./... && golangci-lint run ./...

# Local single-user mode (stdio), like the original Python server.
run-local: build
	SCOPUS_API_KEY=$${SCOPUS_API_KEY:?set SCOPUS_API_KEY} ./bin/scopus-mcp

# Remote mode on localhost (each client brings its own key).
run-http: build
	SCOPUS_MCP_SECRET=$${SCOPUS_MCP_SECRET:-$$(./bin/scopus-mcp keygen)} \
	SCOPUS_MCP_PUBLIC_URL=$${SCOPUS_MCP_PUBLIC_URL:-http://localhost:8080} \
	./bin/scopus-mcp serve

image:
	docker build --build-arg VERSION=$(VERSION) -t scopus-mcp-server:$(VERSION) .

# Load testing against a fake upstream (never the real Elsevier API).
fake:
	go run ./scripts/fakeelsevier -addr 127.0.0.1:9090

load:
	go run ./scripts/loadtest -url http://127.0.0.1:8080/mcp -users 1000 -tenants 200 -duration 30s

clean:
	rm -rf bin dist
