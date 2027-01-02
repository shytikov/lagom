# Development guide

[Back to `lagom`](../README.md)

## Run from source

Use Go 1.26 or later. From the repository root, open an EPUB or FB2 file with the following command.

```sh
go run . "path/to/book.epub"
```

Run `go install .` to install your local copy.

## How a book reaches the reader

The CLI parses the options and identifies the book or saved session to open.

The supported formats are EPUB (`.epub`) and FictionBook 2 (`.fb2`). Both loaders return the shared `publication.Contents` model.

- `internal/books` chooses a loader based on the file format.
- `internal/formats/epub` reads the EPUB archive and extracts text, headings, and metadata.
- `internal/formats/fb2` reads FictionBook 2 XML and extracts text, headings, and metadata.
- `internal/publication` defines `publication.Contents`, the shared representation of a book.
- `internal/reader` uses Bubble Tea v2 to paginate the text, stream turns, and handle navigation. Floating panels (shortcuts, book info, table of contents, sessions, and search) are rendered in place by the reader's modal helpers.
- `internal/sessions` stores reading positions, preferences, and session IDs. No-argument startup chooses the session file with the newest modification time.

The reader works directly with `publication.Contents`. To support another format, add a loader that returns this type and register it in `internal/books`.

## Color and contrast

`lagom` aims for WCAG AAA text contrast. When changing colors, check the default palette on both light and dark terminal backgrounds, then check paper mode against its cream background. Use shape or weight alongside color to help readers identify controls and selections.

## Checks

Run the test suite and vet from the repository root. `make test` is equivalent to `go test ./...`. When touching the reader's update loop or session persistence, also run the race-enabled suite. `gofmt -l .` should print nothing.

```sh
make test
go vet ./...
go test -race ./...
gofmt -l .
```

## Build release archives

With Go, Make, and `zip` installed, run `make release` to build `lagom` for Linux, macOS, and Windows on AMD64 and ARM64.

Each archive in `dist/<os>-<arch>.zip` contains a single executable named `lagom` or `lagom.exe` on Windows. The command replaces existing archives with matching names. Publishing the archives to GitHub is a separate step.
