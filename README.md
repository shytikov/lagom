# lagom

A terminal EPUB reader dressed like an agent chat. The book does the talking; the stream just gives it a suspiciously model-like pace. Everything runs offline.

Between `less` and `more` is `lagom`: a Swedish word for just the right amount. That's the reading pace we're after, and it makes a rather nice command name.

## Why

AI forced us back to reading, then made everything feel like another prompt. We missed the old-fashioned magic: a book, a page, and nobody asking what we want next. lagom brings page-turning into the terminal we already use, then lets the book take over. That's the bit we're fixing.

## Run

With Go 1.24 or later, from this checkout:

```sh
go run . "path/to/book.epub"
```

`lagom` can also page plain text from standard input. Pass `-` as the source so keyboard controls still come from your terminal:

```sh
cat notes.txt | lagom -
git log --oneline | lagom -
```

Piped input is read to completion before the reader opens. Its title is shown as “Standard input”; EPUB metadata and heading formatting are not available in this mode.

Use `-instant` to show each page immediately, without the simulated streaming delay. This keeps the reader's navigation and history while making it work like a plain pager:

```sh
lagom -instant "path/to/book.epub"
cat notes.txt | lagom -instant -
```

To build the `lagom` command from the checkout:

```sh
go build -o lagom .
./lagom "path/to/book.epub"
```

The first page starts streaming as soon as the session opens. **Space**, **↓**, or **j** streams the next page; **↑** or **k** streams the previous one. While scrolled through history, **j / k** move one line. **g / G** jump to the first or latest history, and **Ctrl+u / Ctrl+d** scroll half a screen. **Enter** finishes the current stream or flips instantly to the next page. **Backspace** flips back. **q** or **Ctrl+C** closes the book.

The composer shows the title and author, because even a fake agent needs to know what it's reading. Scroll up with the mouse or **Page Up** to revisit earlier passages and summaries. **↑ / ↓** move one line at a time while you're back there. **Home** jumps to the beginning; **End** or **Esc** brings you back to the latest page. Press **?** for the shortcuts panel.

When you move forward, history drops a little receipt after the previous passage: how far through the book you are and an estimated time left at your average pace. Streaming and pauses count toward the estimate; rewinds don't. The footer shows the selected stream speed in tokens per second.

Pages group complete paragraphs into replies of about 155 words, ending at the first paragraph boundary that reaches that target. Why 155? One study of models answering retina questions found ChatGPT 4.0's median reply was 154.5 words, so we rounded it to a suitably suspiciously precise target. It's a playful baseline from one domain, not a universal LLM average. [Study](https://pmc.ncbi.nlm.nih.gov/articles/PMC12577157/). A single paragraph can go over the target; a paragraph too tall for the pane continues at a sentence break when possible. Your progress is based on book text, so it stays meaningful even when the terminal is resized and pages reshuffle.

Press **-** to slow the stream and **+** or **=** to speed it up, even mid-page. Text arrives in uneven bursts at a wobbly pace: usually one or two tokens, sometimes a whole little rush. The starting rate is 50 tok/s. Use `-speed` to start anywhere from 1 to 150 tok/s.

A simulated token aims for five Unicode code points on average, with varied lengths. Spaces and punctuation each get their own token. To change the token size (yes, we know), use `-token-runes`. Put options before the source path.

```sh
lagom -speed 50 -token-runes 3 "path/to/book.epub"
```

The reader follows the EPUB's declared reading order, formats chapter headings and subheadings, and shows image alt text when available. It handles DRM-free books and fits pages to your terminal. Bring a book; the terminal will bring the drama.

## FAQ

### Was AI used to write this tool?

Of course, silly. We're fighting slop with slop. AI helped build the reader; the book itself stays untouched and comes straight from your EPUB. No summaries, rewrites, or robot book reports.

### Does the reader have AI features?

Unfortunately, no. The reader runs locally and streams your EPUB with a little theatrical timing. No model is hiding under the desk.

So there's no BYOK (Bring Your Own Key). This is BYOB: Bring Your Own Book. Bring the book; we'll bring the suspiciously AI-looking terminal vibes.
