# Changelog

Notable user-facing changes, newest first. Internal refactors and routine maintenance are omitted.

## Unreleased

## [v2.2.0] - 2027-01-02

- Render EPUB blockquotes with an inset vertical rule.
- Add FictionBook 2 (`.fb2`) support.
- Keep semantic inline emphasis across EPUB and FB2; EPUB CSS stylesheets are no longer rendered.
- Show the no-match search hint at narrow terminal widths and simplify saved-session picker rows.

## [v2.1.0] - 2027-01-01

- Add chapter skipping with Shift+arrow keys and Shift+HJKL.
- Jump to the beginning or end of the book with Home/g and End/G.
- Remove Ctrl+H as a reader and search shortcut.

## [v2.0.0] - 2026-12-31

- Stream EPUB passages in token-sized bursts with adjustable speed; remove piped-text input.
- Add saved sessions, paper mode, metadata, session picking, and migration; preserve positions across moved books.
- Add search, replay, and chapter and book reading-time estimates; resume at reviewed transcript positions.
- Add format-neutral publication data, semantic EPUB formatting, and underlined links.
- Add the EPUB table of contents, chapter navigation, and a full interface during book loading; reject unreadable spine items.
- Improve progress markers, session receipts, and reader panels; restore prompt-anchored overlays and simplify quitting.
- Refresh the demo and clarify reader and development documentation.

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
