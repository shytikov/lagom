# User guide

[Back to Lagom](../README.md)

## Usage

Options come before the source path. Run `lagom -h` for the same list from the binary.

### Options

| Option | Default | Meaning |
|---|---:|---|
| `-speed N` | `50` | Starting stream speed, in tokens per second. Values from 1 to 150 stream at the requested speed; values below 1 or above 150 show turns instantly. |
| `-instant` | off | Show each turn immediately. Shorthand for `-speed 0`. |
| `-session ID` | — | Resume the saved session with this ID instead of naming a book. The session file records the book's path, so the ID alone reopens it at the saved position. Sessions are keyed by EPUB contents, so identical copies share a position. On exit, lagom prints `To resume this session:` followed by `lagom -session <id>`. |
| `-list` | off | List saved sessions by ID and book title and author, then exit. Sessions whose book file is missing are removed, and sessions for identical EPUB copies are combined. |
| `-h`, `-help` | — | Show usage. |

When you resume, Lagom replays the saved turn at your saved streaming speed, including instant mode. Set `-speed` or `-instant` to override the saved setting.

Lagom creates a session as soon as an EPUB opens, so it is available in the session picker immediately. It updates that session as your reading position changes and when you exit.

```sh
lagom -speed 50 "path/to/book.epub"
lagom -instant "path/to/book.epub"
lagom -session 12121212
lagom -list
```

### EPUBs

lagom follows the EPUB's declared reading order, formats chapter headings and subheadings, and shows image alt text when available. It supports DRM-free books and fits turns to your terminal.

On first open, Lagom can start after front matter when the EPUB marks a clear start in its navigation. Earlier pages remain reachable by going backward, and saved positions still take precedence.

### Plain text from stdin

Pass `-` as the source to read plain text from standard input. Keyboard controls still come from your terminal:

```sh
cat notes.txt | lagom -
git log --oneline | lagom -
cat notes.txt | lagom -instant -
```

Piped input is read to completion before the reader opens, capped at 32 MiB. It is normalized on the way in: CRLF and lone CR become LF, tabs become spaces, and other control characters are dropped. Its title is shown as "Standard input"; EPUB metadata and heading formatting are not available in this mode. Stdin mode requires an interactive terminal.

## Keyboard shortcuts

The same keys do different things depending on where you are. Press **?** to see the shortcuts in the reader.

For navigation, the Vim-style keys **h**, **j**, **k**, and **l** act like **←**, **↓**, **↑**, and **→**, respectively.

### Reading and streaming

| Key | Action |
|---|---|
| **Space**, **Page Down**, **↓**, **→**, **j**, **l** | Show or review the next turn, using the transcript when available |
| **Backspace**, **Page Up**, **↑**, **←**, **h**, **k** | Review the previous turn, using the transcript when available |
| **Enter** | Finish the current stream, or flip to the next turn |
| **-**, **+**, **=** | Slow down / speed up / reset to default speed, even mid-turn |
| **Home** | Jump to the beginning of the history |
| **g** / **G** | Jump to the first / latest turn |
| **r** | Re-stream the current turn from its start |
| **?** | Open or close the shortcuts panel |
| **t** | Open or close the table of contents |
| **s** | Open or close the saved sessions list |
| **i** | Open or close book information |
| **/**, **Ctrl+F** | Search the book |
| **n** | Jump to the next search match |
| **N** | Jump to the previous search match |
| **q** | Open the quit dialog. Press **Tab** to switch between Stay and Quit and **Enter** to activate the selection. Press **q** again to quit, or **Esc** to stay. |
| **Ctrl+C** | Quit immediately |

The prompt shows the book title and author, with the session ID on the right. During streaming, the ID appears gradually and stays visible while browsing history. Progress bars show your position in the book and chapter; the footer shows the current chapter.

### Scrolled through history

Use the mouse wheel to scroll through the existing transcript. It stops at the beginning or the live turn. While you browse the transcript, the keys work as follows.

| Key | Action |
|---|---|
| **Backspace**, **Page Up**, **↑**, **←**, **h**, **k** | Jump to the preceding turn. At the oldest turn, start a new transcript from the preceding passage. |
| **Space**, **Page Down**, **↓**, **→**, **j**, **l** | Jump to the start of the next turn or return to the live turn |
| **Enter** | Scroll one screen down |
| **Home**, **g** | Jump to the beginning |
| **End**, **Esc**, **G** | Return to the latest turn |

### Shortcuts panel

While the panel is open, these keys navigate the shortcuts.

| Key | Action |
|---|---|
| **↑**, **↓**, **j**, **k** | Move one line |
| **Page Up** / **Page Down**, **Space**, **Enter** | Scroll one screen |
| **Home**, **g** | Jump to the top |
| **End**, **G** | Jump to the bottom |
| **Esc** | Close the panel |

### Table of contents

Click the chapter name in the footer or press **t** to open the chapter list. Use **↑**, **↓**, **j**, or **k** to move the selection, then press **Enter** to open the selected chapter. You can also click a chapter. Press **Esc** or **t** to close the list.

Click the session ID in the prompt or press **s** to open saved sessions. Select a session and press **Enter**, or click it, to resume that book at its saved position. Press **Esc** to close the list.

### Book info

Click the book title in the bottom prompt or press **i** to see its title, author, publisher, date, language, and description, when present. Scroll with the mouse wheel or arrow keys. Press **Esc** or **i** to close the window.

### Search

Press **/**, type a word or phrase, then press **Enter** to jump to a match. Search ignores case, starts from the current turn, and wraps around the book. Press **n** for the next match and **N** for the previous one. Press **Esc** to close the search box.

## How it works

A turn groups complete paragraphs and aims for 155 words. It can end sooner to fit the terminal. Why 155? One study of models answering retina questions found ChatGPT 4.0's median reply was 154.5 words, so we rounded it to a suitably suspiciously precise target. It's a playful baseline from one domain, not a universal LLM average. [Study](https://pmc.ncbi.nlm.nih.gov/articles/PMC12577157/). A single paragraph can go over the target; a paragraph too tall for the pane continues at a sentence break when possible. Your progress is based on book text, so it stays meaningful even when the terminal is resized and turns reflow.

When you move forward, history drops a little receipt after the previous passage: an estimate of how long it will take to finish the book at your average reading pace. The estimate is measured from when each turn was fully revealed. Pauses count toward reading time. Rewinds don't.

Text arrives in uneven bursts at a wobbly pace: usually one or two tokens, sometimes a whole little rush. Simulated token length varies with the writing script. Latin text averages five graphemes per token, Cyrillic and Greek average four, and Han characters and Japanese kana arrive one grapheme at a time. Spaces and punctuation each get their own token.

## Limitations

- DRM-free EPUBs only; encrypted books won't open.
- Bookmarks are unavailable. Resume your saved reading position with `lagom -session <id>` or plain `lagom`.
- Stdin input is capped at 32 MiB and loses EPUB metadata and heading formatting.
