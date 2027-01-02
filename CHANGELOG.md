# Changelog

Notable user-facing changes, newest first. Internal refactors and routine maintenance are omitted.

## Unreleased

## [v2.10.0] - 2027-01-02

- Render EPUB blockquotes with an inset vertical rule.
- Add FictionBook 2 (`.fb2`) support.
- Keep semantic inline emphasis across EPUB and FB2; EPUB CSS stylesheets are no longer rendered.
- Show the no-match search hint at narrow terminal widths and simplify saved-session picker rows.

## [v2.9.0] - 2027-01-01

- Add chapter skipping with Shift+arrow keys and Shift+HJKL.
- Jump to the beginning or end of the book with Home/g and End/G.
- Remove Ctrl+H as a reader and search shortcut.

## [v2.8.2] - 2026-12-31

- Refine overlay selection markers and move search guidance to the status bar.
- Rename modal helpers to overlays.

## [v2.8.1] - 2026-12-31

- Refresh the demo animation and clarify reader and development documentation.
- Keep the progress bar's left edge consistent.

## [v2.8.0] - 2026-12-31

- Add an EPUB table of contents and show the full interface while a book loads.
- Restore custom prompt-anchored overlays and transcript muting.
- Remove the quit confirmation dialog; `q` and Ctrl+C quit immediately.

## [v2.7.0] - 2026-12-31

- Resume the most recently modified session and persist session settings on open.
- Track reviewed turns in progress indicators and refine their pointers.
- Improve floating panel behavior and EPUB text handling.

## [v2.6.0] - 2026-12-31

- Add draggable reader dialogs.
- Document non-obvious reader behavior.

## [v2.5.3] - 2026-12-31

- Underline linked text instead of plain anchors.

## [v2.5.2] - 2026-12-31

- Avoid a full HTML render when semantic styles already cover EPUB formatting.

## [v2.5.1] - 2026-12-31

- Ignore repeated session-open requests while a book is loading.

## [v2.5.0] - 2026-12-31

- Render inline text formatting from EPUB content.

## [v2.4.0] - 2026-12-31

- Resume at the reviewed transcript position and preserve sessions for identical moved books.
- Reject unreadable linear EPUB spine items.
- Improve chapter and book reading estimates and panel alignment.

## [v2.3.0] - 2026-12-31

- Show estimated time remaining for the current chapter and whole book.
- Improve rendering performance and clarify reader documentation.

## [v2.2.0] - 2026-12-31

- Add format-neutral publication data and centralize book format dispatch.
- Show publication metadata and refine progress and speed indicators.
- Start chapter headings at the top of a page.

## [v2.1.1] - 2026-12-31

- Improve book headers, restored-session receipts, and progress bars.
- Keep reader stateful helpers attached to their model types.

## [v2.1.0] - 2026-12-31

- Add saved paper mode and simplify stream controls.
- Refine CLI source resolution, rendering, and mouse handling.

## [v2.0.0] - 2026-12-31

- Stream EPUB passages in token-sized bursts with clearer speed controls.
- Remove piped-text input and streamline the CLI.

## [v1.4.0] - 2026-12-27

- Add book search and replay shortcuts.
- Improve shortcut help and shared cursor styling.

## [v1.3.0] - 2026-12-27

- Add search and replay controls and improve shortcut handling.
- Restore legacy session migration and reject sessions for changed books.
- Preserve the active session's speed and resume details.

## [v1.2.0] - 2026-12-26

- Add an interactive saved-session picker and create sessions when books open.
- Add the vertical speed indicator and animate the session label while streaming.
- Save book metadata and restore legacy session data.

## [v1.1.0] - 2026-12-26

- Add saved-session listing and book metadata in the session list.
- Key sessions by EPUB contents and remove entries for missing books.
- Document Homebrew installation.

## [v1.0.0] - 2026-12-26

- Initial release with terminal EPUB reading, adjustable streaming speed, saved sessions, and platform release archives.
