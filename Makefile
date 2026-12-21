VERSION ?= 0.1.0
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: all test web build build-arm64 ipk dev clean

all: web build-arm64 ipk

test:
	go test -v -race ./...

web:
	cd web && pnpm install --frozen-lockfile && pnpm run build

build:
	CGO_ENABLED=0 go build -trimpath -ldflags="$(LDFLAGS)" -o dist/simdeck ./cmd/simdeck

build-arm64:
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags="$(LDFLAGS)" -o dist/simdeck-linux-arm64 ./cmd/simdeck

ipk: build-arm64
	bash packaging/openwrt/build-ipk.sh "$(VERSION)"

dev:
	go run ./cmd/simdeck -demo -listen :8090

clean:
	rm -rf dist
