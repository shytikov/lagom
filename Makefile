.PHONY: all build release test clean

PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64

all: build

build:
	go build -o lagom .

# release builds stripped, path-trimmed binaries for every platform and
# packages each stable-named executable in dist/<os>-<arch>.zip.
release:
	@set -e; for platform in $(PLATFORMS); do \
		os=$${platform%/*}; arch=$${platform#*/}; ext=; \
		if [ "$$os" = windows ]; then ext=.exe; fi; \
		mkdir -p "dist/$$os-$$arch"; \
		GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "-s -w" -o "dist/$$os-$$arch/lagom$$ext" .; \
		rm -f "dist/$$os-$$arch.zip"; \
		(cd "dist/$$os-$$arch" && zip -q "../$$os-$$arch.zip" "lagom$$ext"); \
	done

test:
	go test ./...

clean:
	rm -f lagom
	rm -rf dist
