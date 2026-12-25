# 🔖 `lagom` — agentic-looking, book-loving

A terminal EPUB reader dressed like an agent chat. The book does the talking; the stream just gives it a suspiciously model-like pace. Everything runs offline.

Between `less` and `more` is `lagom`: a Swedish word for just the right amount. That's the reading pace we're after, and it makes a rather nice command name.

## Demo

[![Watch Lagom stream an EPUB in the terminal](https://asciinema.org/a/5zntXu0qLEbcEV20.svg)](https://asciinema.org/a/5zntXu0qLEbcEV20)

## Why

AI forced us back to reading, then made everything feel like another prompt. We missed the old-fashioned magic: a book, a page, and nobody asking what we want next. lagom brings that reading experience into the terminal we already use, then lets the book take over. That's the bit we're fixing.

## Install

From a checkout, install with Go 1.26 or later:

```sh
go install .
```

With the Go binary directory on your PATH, open a DRM-free EPUB:

```sh
lagom "path/to/book.epub"
```

To run directly from the checkout, use `go run . "path/to/book.epub"`.

## Quick start

The first passage (a *turn*) streams as soon as the book opens. Press **Enter** to finish the current stream, **Space** to advance, or **↑** to revisit the previous turn. Press **?** for shortcuts. Press **q** twice to quit.

Run `lagom` with no arguments to reopen your last opened book, if it is still available. Opening the same EPUB by path also resumes its saved position. Piped text is read for the current run only.

## Usage

Options come before the source path. Run `lagom -h` for the same list from the binary.

### Options

| Option | Default | Meaning |
|---|---:|---|
| `-speed N` | `50` | Starting stream speed, in tokens per second (1–150). Values outside this range show turns instantly. |
| `-instant` | off | Show each turn immediately. Shorthand for `-speed 0`. |
| `-session ID` | — | Resume the saved session with this ID instead of naming a book. The session file records the book's path, so the ID alone reopens it at the saved position. On exit, lagom prints `To resume this session:` followed by `lagom -session <id>`. |
| `-h`, `-help` | — | Show usage. |

When you resume, Lagom replays the saved turn at your saved streaming speed, including instant mode. Set `-speed` or `-instant` to override the saved setting.

```sh
lagom -speed 50 "path/to/book.epub"
lagom -instant "path/to/book.epub"
lagom -session 12121212
```

### EPUBs

lagom follows the EPUB's declared reading order, formats chapter headings and subheadings, and shows image alt text when available. It handles DRM-free books and fits turns to your terminal. Bring a book; the terminal will bring the drama.

### Plain text from stdin

Pass `-` as the source to read plain text from standard input. Keyboard controls still come from your terminal:

```sh
cat notes.txt | lagom -
git log --oneline | lagom -
cat notes.txt | lagom -instant -
```

Piped input is read to completion before the reader opens, capped at 32 MiB. It is normalized on the way in: CRLF and lone CR become LF, tabs become spaces, and other control characters are dropped. Its title is shown as "Standard input"; EPUB metadata and heading formatting are not available in this mode. Stdin mode requires an interactive terminal.

## Keyboard shortcuts

The same keys do different things depending on where you are. The panel itself is opened with **?** and lists these same shortcuts in the reader.

### Reading and streaming

| Key | Action |
|---|---|
| **Space**, **Page Down**, **j** | Show the next turn |
| **↓**, **→** | Review the next turn, using the transcript when available |
| **↑**, **←**, **k** | Review the previous turn, using the transcript when available |
| **Enter** | Finish the current stream, or flip to the next turn |
| **Backspace** | Flip back to the previous turn |
| **-**, **+**, **=** | Slow down / speed up the stream, even mid-turn |
| **Page Up** | Scroll through the transcript |
| **Ctrl+u** / **Ctrl+d** | Scroll history half a screen |
| **Home** | Jump to the beginning of the history |
| **h**, **g** / **G** | Jump to the first / latest turn |
| **?** | Open or close the shortcuts panel |
| **t** | Open or close the table of contents |
| **/** | Search the book |
| **n** | Jump to the next search match |
| **N** | Jump to the previous search match |
| **q**, **Ctrl+C** | Open the quit dialog. Press either key again to quit, or **Esc** to continue reading. |

The prompt shows the book title and author on the left. The status on the right shows the streaming rate while text arrives and the book completion percentage when the turn is ready. It also indicates instant mode and history browsing. The rules above and below it are progress bars, each a heavy line for the elapsed portion, a light line for what remains, and a `·` marking the current position: the top one tracks the whole book, the bottom one the current chapter. The footer shows the current chapter (its heading, or `Chapter N of M`) on the left.

### Scrolled through history

Use the mouse wheel to scroll through the existing transcript. It stops at the beginning or the live turn. **Page Up** also revisits earlier passages. While you browse the transcript, the keys work as follows.

| Key | Action |
|---|---|
| **↑**, **←** | Jump to the preceding turn. At the oldest turn, start a new transcript from the preceding passage. |
| **↓**, **→** | Jump to the start of the next turn or return to the live turn |
| **j**, **k** | Move one line |
| **Space** | Move one line down |
| **Page Up** / **Page Down** | Scroll one screen |
| **Enter** | Scroll one screen down |
| **Ctrl+u** / **Ctrl+d** | Scroll half a screen |
| **Home**, **h**, **g** | Jump to the beginning |
| **End**, **Esc**, **G** | Return to the latest turn |

### Shortcuts panel

While the panel is open, these keys navigate the shortcuts.

| Key | Action |
|---|---|
| **↑**, **↓**, **j**, **k** | Move one line |
| **Page Up** / **Page Down**, **Space**, **Enter** | Scroll one screen |
| **Ctrl+u** / **Ctrl+d** | Scroll half a screen |
| **Home**, **g** | Jump to the top |
| **End**, **G** | Jump to the bottom |
| **Esc**, **?** | Close the panel |

### Table of contents

Click the chapter name in the footer or press **t** to open the chapter list. Use **↑**, **↓**, **j**, or **k** to move the selection, then press **Enter** to open the selected chapter. You can also click a chapter. Press **Esc** or **t** to close the list.

### Search

Press **/**, type a word or phrase, then press **Enter** to jump to a match. Search ignores case, starts from the current turn, and wraps around the book. Press **n** for the next match and **N** for the previous one. Press **Esc** to close the search box.

## How it works

A turn groups complete paragraphs and ends at the first paragraph boundary that reaches the target of 155 words. Why 155? One study of models answering retina questions found ChatGPT 4.0's median reply was 154.5 words, so we rounded it to a suitably suspiciously precise target. It's a playful baseline from one domain, not a universal LLM average. [Study](https://pmc.ncbi.nlm.nih.gov/articles/PMC12577157/). A single paragraph can go over the target; a paragraph too tall for the pane continues at a sentence break when possible. Your progress is based on book text, so it stays meaningful even when the terminal is resized and turns reflow.

When you move forward, history drops a little receipt after the previous passage: an estimate of how long it will take to finish the book at your average reading pace. The estimate is measured from when each turn was fully revealed. Pauses count toward reading time. Rewinds don't.

Text arrives in uneven bursts at a wobbly pace: usually one or two tokens, sometimes a whole little rush. Simulated token length varies with the writing script. Latin text averages five graphemes per token, Cyrillic and Greek average four, and Han characters and Japanese kana arrive one grapheme at a time. Spaces and punctuation each get their own token.

## Limitations

- DRM-free EPUBs only; encrypted books won't open.
- Bookmarks are unavailable. Resume your saved reading position with `lagom -session <id>` or plain `lagom`.
- Stdin input is capped at 32 MiB and loses EPUB metadata and heading formatting.

## Development

The CLI handles options and input. The internal packages are:

- `internal/epub` reads EPUB archives and extracts text and headings.
- `internal/reader` handles layout, streaming, navigation, and the terminal interface.
- `internal/sessions` manages saved positions, session IDs, and the last opened book.

```sh
go test ./...
go vet ./...
```

## FAQ

### Was AI used to write this tool?

Of course, silly. We're fighting slop with slop. AI helped build the reader; the book itself stays untouched and comes straight from your EPUB. No summaries, rewrites, or robot book reports.

### Does the reader have AI features?

Unfortunately, no. The reader runs locally and streams your EPUB with a little theatrical timing. No model is hiding under the desk.

So there's no BYOK (Bring Your Own Key). This is BYOB: Bring Your Own Book. Bring the book; we'll bring the suspiciously AI-looking terminal vibes.
