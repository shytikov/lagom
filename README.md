# 📟 `lagom` — agentic-looking, book-loving

A terminal EPUB reader dressed like an agent chat. The book does the talking; the stream just gives it a suspiciously model-like pace. Everything runs offline.

## Demo

![Lagom streaming an EPUB in the terminal](docs/assets/demo.gif)

## Why

- **EPUB over SLOP.** AI got us reading again, mostly with slop. The habit is back; now it’s time to swap that slop for an EPUB. As a bonus, you can read a real book while everyone thinks you're talking to Claude.

- If you have ADHD, a static page can be hard to stick with. `lagom` reveals the text in short bursts, adding a little motion as you read.

- `lagom` is Swedish for “just the right amount,” a gentle nod to the Unix [`less`](https://greenwoodsoftware.com/less/) and [`more`](https://pubs.opengroup.org/onlinepubs/9799919799/utilities/more.html) pagers.

## Install

Download the executable for your platform from [GitHub Releases](https://github.com/shytikov/lagom/releases). On macOS or Linux, run `chmod +x` on the downloaded file before running it.

To install the latest release with Go 1.26 or later, run this from any directory:

```sh
go install github.com/shytikov/lagom@latest
```

On macOS, you can also install with Homebrew:

```sh
brew install shytikov/tap/lagom
```

With the Go binary directory on your PATH, open a DRM-free EPUB:

```sh
lagom "path/to/book.epub"
```

From a checkout, use `go install .` to install your local copy or `go run . "path/to/book.epub"` to run it directly.

## Quick start

The first passage (a *turn*) streams as soon as the book opens. Press **Enter** to finish the current stream, **Space** to advance, or **↑** to revisit the previous turn. Press **?** for shortcuts, **q** to open the quit dialog, or **Ctrl+C** to quit immediately.

Run `lagom` with no arguments to reopen your last opened book, if it is still available. Opening the same EPUB by path also resumes its saved position.

## Documentation

- [User guide](docs/usage.md) covers command options, saved sessions, shortcuts, chapter navigation, and search.
- [Development guide](docs/development.md) covers package layout, checks, and release builds.

## FAQ

### Was AI used to write this tool?

**Of course, silly.** We're fighting slop with slop. AI helped build the reader; the book itself stays untouched and comes straight from your EPUB. No summaries, rewrites, or robot book reports.

*I’m a little embarrassed to admit this started as a vibe-coded project. I came up with the idea last Sunday and worried I’d lose interest before finishing it.*

*In my defense, I use it myself. I’m reading a book with it right now, and I love it. Since it’s written in Go, a language I already know, I can follow the code and gradually clean up the parts I don’t like.*

### Does the reader have AI features?

**Fortunately, no.** The reader runs locally and streams your EPUB with a little theatrical timing. No model is hiding under the desk.

This is `BYOB`: Bring Your Own Book. Bring the book; we'll bring the suspiciously AI-looking terminal vibes.

*I have no plans to add AI features. If I ever cross that line, you’re legally obligated to smack me.*
