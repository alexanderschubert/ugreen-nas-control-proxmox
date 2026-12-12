VERSION ?= 0.1.0
BIN := build/ugreen-nas-proxmox

.PHONY: build test demo deb clean
build:
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o $(BIN) ./cmd/ugreen-nas-proxmox

test:
	gofmt -l . | (! grep .) && go vet ./... && go test ./...

# Seite mit erfundenen Werten auf http://127.0.0.1:8444, ohne Hardware und ohne Root
demo:
	go run ./cmd/ugreen-nas-proxmox -demo -config /tmp/ugreen-nas-proxmox-demo.json

deb: build
	VERSION=$(VERSION) packaging/build-deb.sh $(BIN)

clean:
	rm -rf build
