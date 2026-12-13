.PHONY: build build-lite install test clean

LDFLAGS := -s -w

build:
	go build -trimpath -ldflags="$(LDFLAGS)" -o ./bin/godori ./cmd/godori

build-lite:
	go build -tags notui -trimpath -ldflags="$(LDFLAGS)" -o ./bin/godori-lite ./cmd/godori

install:
	go install -trimpath -ldflags="$(LDFLAGS)" ./cmd/godori

test:
	go vet ./...
	go test -race ./...

clean:
	rm -rf ./bin
