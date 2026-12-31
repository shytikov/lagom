# User guide

[Back to Lagom](../README.md)

## Open a book

Lagom reads DRM-free EPUBs. Put any options before the file path.

```sh
lagom "path/to/book.epub"
lagom -speed 75 "path/to/book.epub"
lagom -instant "path/to/book.epub"
```

Lagom follows the book’s reading order, formats headings, and displays image descriptions when the EPUB includes alt text. If the book marks where the main text begins, Lagom can skip the front matter on first open. You can always go back to read it.

Each passage is called a *turn*. The bars above and below the title show your progress through the book and the current chapter, respectively. The footer names the chapter. Your session ID appears gradually to the right of the title as the text streams.

### Command options

| Option | What it does |
|---|---|
| `-speed N` | Stream at 1–150 tokens per second. New sessions default to 50. Values outside this range show each turn instantly. |
| `-instant` | Show each turn immediately, just like `-speed 0`. |
| `-session ID` | Resume a saved session by ID. |
| `-list` | List saved sessions by ID, title, and author, then exit. |
| `-h`, `-help` | Show command help. |

## Saved sessions

Lagom saves your place as soon as you open a book, as you read, and when you quit. Run `lagom` without arguments to reopen the most recently modified saved session.

To switch books while reading, press **s** or click the session ID. Select a book and press **Enter**, or click it. Press **Esc** or **s** to close the list.

From the terminal, use `lagom -list` to find a session ID. Lagom also prints the resume command when you quit.

```sh
lagom -list
lagom -session 12121212
```

When you resume, Lagom replays the saved turn at your previous speed, including instant mode. Use `-speed` or `-instant` to override it. Paper mode is saved per book.

If you quit while reviewing earlier turns, Lagom resumes from the passage at the top of the transcript.

Identical copies of an EPUB share a reading position. Listing sessions merges duplicates and removes entries for missing files. Each book has one saved position. Separate bookmarks aren’t available.

## Keyboard shortcuts

Press **?** in the reader to see the shortcuts. The Vim keys **h**, **j**, **k**, and **l** work like **←**, **↓**, **↑**, and **→** during reading.

Panels such as shortcuts, book information, the table of contents, saved sessions, search, and the quit dialog are floating windows. Drag a window by its title bar to move it, click **×** or outside the window to close it, or press **Esc**.

### Reading and streaming

| Key | Action |
|---|---|
| **Space**, **Page Down**, **↓**, **→**, **j**, **l** | Go to the next turn |
| **Backspace**, **Page Up**, **↑**, **←**, **h**, **k** | Go back one turn |
| **Enter** | Reveal the rest of the turn, or advance if it’s already visible |
| **-**, **+**, **=** | Slow down / speed up / reset to default speed, even mid-turn |
| **Home** | Jump to the beginning of the history |
| **g** / **G** | Jump to the first / latest turn |
| **r** | Re-stream the current turn from its start |
| **?** | Open or close the shortcuts panel |
| **t** | Open or close the table of contents |
| **s** | Open or close the saved sessions list |
| **i** | Open or close book information |
| **p** | Toggle paper mode |
| **/**, **Ctrl+F** | Search the book |
| **n** | Jump to the next search match |
| **N** | Jump to the previous search match |
| **q** | Open the quit dialog. Press **Tab** to switch between Stay and Quit and **Enter** to activate the selection. Press **q** again to quit, or **Esc** to stay. |
| **Ctrl+C** | Quit immediately |

### Review earlier turns

The mouse wheel scrolls through the transcript without changing the live turn. It stops at either end. While you’re reviewing earlier turns, **Enter** scrolls instead of advancing the book.

| Key | Action |
|---|---|
| **Backspace**, **Page Up**, **↑**, **←**, **h**, **k** | Jump to the preceding turn. At the oldest turn, start a new transcript from the preceding passage. |
| **Space**, **Page Down**, **↓**, **→**, **j**, **l** | Jump to the start of the next turn or return to the live turn |
| **Enter** | Scroll one screen down |
| **Home**, **g** | Jump to the beginning |
| **End**, **Esc**, **G** | Return to the latest turn |

### Shortcuts panel and book info

Press **?** for shortcuts or **i** for book information. You can also click the book title to see the author, publisher, date, language, and description when available. Both panels support the mouse wheel and these keys.

| Key | Action |
|---|---|
| **↑**, **↓**, **j**, **k** | Move one line |
| **Page Up** | Scroll up one screen |
| **Page Down**, **Space**, **Enter** | Scroll down one screen |
| **Home**, **g** | Jump to the top |
| **End**, **G** | Jump to the bottom |
| **Esc**, **x** | Close the panel |

### Table of contents

Click the chapter name in the footer or press **t** to open the table of contents. Lagom uses the book's EPUB navigation entries, including nested sections, when available; otherwise it builds a list from readable sections. Use **↑**, **↓**, **j**, or **k** to move the selection, then press **Enter** to open the selected entry. You can also click an entry. Press **Esc** or **t** to close the list.

### Search

Press **/** or **Ctrl+F**, type a word or phrase, then press **Enter** to jump to a match. Search ignores case, starts from the current turn, and wraps around the book. Press **n** for the next match and **N** for the previous one. Press **Esc** to close the search box.

## How reading works

### Turn length

Lagom aims for 155 words per turn and keeps paragraphs together when possible. A long paragraph can take a turn over that target. If it won’t fit on screen, Lagom tries to split it at a sentence break. Resizing the terminal changes where turns break, but your progress follows your position in the text.

Why 155? In [one study of retina questions](https://pmc.ncbi.nlm.nih.gov/articles/PMC12577157/), the median ChatGPT 4.0 reply was 154.5 words. We rounded up for a suitably suspicious level of precision.

### Time remaining

When you advance, Lagom adds a short note below the previous turn estimating how long it will take you to finish the current chapter and the book. It measures your reading time from the moment each turn is fully visible. Pauses count toward your average reading time. Rewinds don’t.

### Streaming speed

Text arrives in uneven bursts, usually one or two tokens at a time. Lagom estimates token lengths from the writing system to give different languages a similar rhythm.

A token averages five graphemes in Latin text, four in Cyrillic or Greek, two in Hangul, and three in other scripts. Han characters, Japanese kana, spaces, punctuation, and symbols each count as one token. Token lengths vary within each group, and a token never crosses from one group into another.
