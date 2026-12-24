.PHONY: all build release test clean

PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64

all: build

build:
	go build -o lagom .

# release builds stripped, path-trimmed binaries for every platform in
# dist/<os>-<arch>/, suitable for distribution.
release:
	@set -e; for platform in $(PLATFORMS); do \
		os=$${platform%/*}; arch=$${platform#*/}; ext=; \
		if [ "$$os" = windows ]; then ext=.exe; fi; \
		mkdir -p "dist/$$os-$$arch"; \
		GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "-s -w" -o "dist/$$os-$$arch/lagom$$ext" .; \
	done

test:
	go test ./...

clean:
	rm -f lagom
	rm -rf dist
