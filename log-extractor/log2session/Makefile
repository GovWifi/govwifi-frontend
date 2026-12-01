BINARY ?= log2session
PREFIX ?= /usr/local
GOFLAGS ?=

.PHONY: build test install clean

build:
	go build $(GOFLAGS) -o $(BINARY) .

test:
	go test $(GOFLAGS) ./...

install: build
	install -m 755 $(BINARY) $(PREFIX)/bin/$(BINARY)

clean:
	rm -f $(BINARY)
