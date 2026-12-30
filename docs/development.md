# Development guide

[Back to Lagom](../README.md)

## Run from source

Use Go 1.26 or later. From the repository root, open a DRM-free EPUB with the following command.

```sh
go run . "path/to/book.epub"
```

Run `go install .` to install your local copy.

## How a book reaches the reader

The CLI parses the options and identifies the book or saved session to open.

- `internal/books` chooses a loader based on the file format.
- `internal/formats/epub` reads the EPUB archive and extracts text, headings, and metadata.
- `internal/publication` defines `publication.Contents`, the shared representation of a book.
- `internal/reader` uses Bubble Tea v2 to paginate the text, stream turns, and handle navigation. Floating dialogs (shortcuts, book info, table of contents, sessions, search, quit) are rendered as draggable overlay windows in `dialog_window.go`, on top of the panel logic in the other reader files.
- `internal/sessions` stores reading positions, preferences, and session IDs. No-argument startup chooses the session file with the newest modification time.

The reader works directly with `publication.Contents`. To support another format, add a loader that returns this type and register it in `internal/books`.

## Color and contrast

Lagom aims for WCAG AAA text contrast. When changing colors, check the default palette on both light and dark terminal backgrounds, then check paper mode against its cream background. Use shape or weight alongside color to help readers identify controls and selections.

## Checks

Run both commands from the repository root. `make test` runs the test suite; add `go test -race ./...` when touching the reader's update loop or session persistence, and `gofmt -l .` should print nothing.

```sh
go test ./...
go vet ./...
```

## Build release archives

With Go, Make, and `zip` installed, run `make release` to build Lagom for Linux, macOS, and Windows on AMD64 and ARM64.

Each archive in `dist/<os>-<arch>.zip` contains a single executable named `lagom` or `lagom.exe` on Windows. The command replaces existing archives with matching names. Publishing the archives to GitHub is a separate step.
