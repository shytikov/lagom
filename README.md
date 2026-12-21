# lagom

A terminal EPUB reader with an agent-chat layout. Book text is revealed in a simulated stream, and reading works offline.

Between `less` and `more` is `lagom`: a Swedish word for just the right amount. That's the reading pace we're after, and it makes a rather nice command name.

## Run

With Go 1.24 or later, from this checkout:

```sh
go run . "path/to/book.epub"
```

To install the `lagom` command from the checkout:

```sh
go install .
lagom "path/to/book.epub"
```

The first page starts streaming when the session opens. **Space**, **↓**, or **j** starts streaming the next page immediately; **↑** or **k** streams the previous page. While scrolled through history, **j / k** move one line. **g / G** jump to the first or latest history, and **Ctrl+u / Ctrl+d** scroll half a screen. Press **Enter** to finish the current stream or to show the next page instantly. **Backspace** shows the previous page instantly. Press **q** or **Ctrl+C** to quit.

The composer shows the book title and author. Scroll up with the mouse or **Page Up** to read earlier passages and summaries in place. Use **↑ / ↓** while scrolled to move one line at a time. **Home** jumps to the start, and **End** or **Esc** returns to the latest response. Press **?** for the shortcuts panel.

When you move forward, history appends a separate summary after the previous passage with book percentage and the estimated time remaining at your average pace. The footer shows the selected stream speed in tokens per second. Reading pace includes streaming and pauses and skips backward turns.

Pages fit as many complete paragraphs as the pane allows. A paragraph too tall for one page continues at a sentence break when possible. The status line shows your position as a percentage of the book text, so it tracks the text even as pages reflow.

Press **-** to slow down the stream and **+** or **=** to speed it up, even mid-response. Text arrives in uneven bursts around the selected rate: usually one or two tokens, with occasional larger bursts. The starting rate defaults to 50 tok/s. Use `-speed` to start at any whole number from 1 to 150 tok/s.

A simulated text token targets five Unicode code points on average, with varied lengths. Spaces and punctuation each form their own token. Set a different target size with `-token-runes`. Pass both options before the EPUB path.

```sh
lagom -speed 50 -token-runes 3 "path/to/book.epub"
```

`lagom` shows the main text of DRM-free EPUBs in their declared reading order and sizes pages to the terminal. It formats chapter headings and subheadings, and shows image alt text when available.
