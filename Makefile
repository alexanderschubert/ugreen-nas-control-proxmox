VERSION ?= 1.2.2
BIN := build/ugreen-nas-proxmox

.PHONY: build test demo site deb clean
build:
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o $(BIN) ./cmd/ugreen-nas-proxmox

test:
	gofmt -l . | (! grep .) && go vet ./... && go test ./...

# Seite mit erfundenen Werten auf http://127.0.0.1:8444, ohne Hardware und ohne Root
demo:
	go run ./cmd/ugreen-nas-proxmox -demo -config /tmp/ugreen-nas-proxmox-demo.json

# The page as a static demo without a service, in build/site/demo (scripts/build-site.sh)
site:
	scripts/build-site.sh

# One package per product: build/ugreen-nas-control-pbs_<version>_amd64.deb and ..._pve_...
deb: build
	VERSION=$(VERSION) packaging/build-deb.sh $(BIN) pbs
	VERSION=$(VERSION) packaging/build-deb.sh $(BIN) pve

clean:
	rm -rf build
