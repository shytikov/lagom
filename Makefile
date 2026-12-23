.PHONY: all build test clean

all: build

build:
	go build -o lagom .

test:
	go test ./...

clean:
	rm -f lagom
