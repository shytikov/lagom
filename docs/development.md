# Development

[Back to Lagom](../README.md)

## Project layout

The CLI handles options and input. The internal packages are:

- `internal/epub` reads EPUB archives and extracts text and headings.
- `internal/reader` handles layout, streaming, navigation, and the terminal interface.
- `internal/sessions` manages saved positions, session IDs, and the last opened book.

## Checks

```sh
go test ./...
go vet ./...
```

## Release builds

Run `make release` to build executables for macOS, Linux, and Windows on AMD64 and ARM64. Each executable is packaged in `dist/<os>-<arch>.zip` under its stable app name (`lagom`, or `lagom.exe` on Windows).
