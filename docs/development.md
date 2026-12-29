# Development

[Back to Lagom](../README.md)

## Project layout

The CLI handles options and input. The internal packages are:

- `internal/formats/epub` reads EPUB archives and extracts text, headings, and metadata.
- `internal/books` selects a supported file format and returns the shared publication model.
- `internal/publication` defines that format-neutral book model.
- `internal/reader` handles pagination, layout, streaming, navigation, and the terminal interface.
- `internal/sessions` manages saved positions, session IDs, and the last opened book.

The reader is a Bubble Tea v2 model. EPUB loading is separate from the reader so other formats can provide `publication.Contents` without changing the UI.

## Color and contrast

The reader strives for WCAG AAA text contrast against the active background. Check colors in both the default and paper palettes, and use shape or weight as an additional cue when an accent needs to stand out.

## Checks

```sh
go test ./...
go vet ./...
```

## Release builds

Run `make release` to build executables for macOS, Linux, and Windows on AMD64 and ARM64. Each executable is packaged in `dist/<os>-<arch>.zip` under its stable app name (`lagom`, or `lagom.exe` on Windows). The target requires the Go toolchain and the `zip` command. It overwrites matching archives in `dist/`; it does not create a GitHub release or publish artifacts.
