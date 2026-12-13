.PHONY: build build-lite install dev-install sync-skill test verify verify-report clean

LDFLAGS := -s -w

build:
	go build -trimpath -ldflags="$(LDFLAGS)" -o ./bin/godori ./cmd/godori

build-lite:
	go build -tags notui -trimpath -ldflags="$(LDFLAGS)" -o ./bin/godori-lite ./cmd/godori

install:
	go install -trimpath -ldflags="$(LDFLAGS)" ./cmd/godori

dev-install:
	@mkdir -p "$${XDG_CACHE_HOME:-$$HOME/.cache}/godori/dev"
	go build -trimpath -ldflags="$(LDFLAGS)" -o "$${XDG_CACHE_HOME:-$$HOME/.cache}/godori/dev/godori" ./cmd/godori

sync-skill:
	rm -rf .agents/skills/godori-oom-leak-guard
	mkdir -p .agents/skills
	cp -R skills/godori-oom-leak-guard .agents/skills/godori-oom-leak-guard
	chmod +x skills/godori-oom-leak-guard/scripts/run-tool.sh .agents/skills/godori-oom-leak-guard/scripts/run-tool.sh

test:
	go vet ./...
	go test -race ./...

verify:
	go vet ./...
	go test -race ./...
	go test -v ./evals/...

verify-report:
	GODORI_WRITE_SCORECARD=docs/VERIFICATION.md GODORI_WRITE_SVG=docs/assets/reliability-scorecard.svg go test -v -run TestGenerateVerificationReport ./evals/...

clean:
	rm -rf ./bin
