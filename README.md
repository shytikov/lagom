# 📟 `lagom` — an ebook reader that looks like an AI chat

`lagom` is an offline EPUB and FB2 reader for your terminal. It looks like a chat with an AI agent, but the book does all the talking. The text streams onto the screen at a pace you control.

![lagom streaming an EPUB in the terminal](docs/assets/demo.gif)

## Install

Download the ZIP for your operating system and processor from [GitHub Releases](https://github.com/shytikov/lagom/releases). Extract the executable. On macOS and Linux, run `chmod +x lagom` in the extracted folder. Then move the executable to a directory on your `PATH`.

### Homebrew on macOS

```sh
brew install shytikov/tap/lagom
```

### Go 1.26 or later

```sh
go install github.com/shytikov/lagom@latest
```

Make sure your Go binary directory is on your `PATH`.

## Start reading

Open an EPUB or FictionBook 2 file with the following command.

```sh
lagom "path/to/book.epub"
lagom "path/to/book.fb2"
```

The first passage, called a *turn*, starts streaming immediately. Press **Enter** to reveal the rest, **Space** to advance, or **↑** to revisit the previous turn.

Press **p** to toggle paper mode or **?** to see all shortcuts. Press **q** or **Ctrl+C** to quit immediately.

`lagom` saves your place automatically. Run `lagom` on its own to reopen the most recently modified saved session, or open any book by path to pick up where you left off.

## Documentation

- [User guide](docs/usage.md) — Adjust the reading speed, resume a session, navigate chapters, and search a book.
- [Development guide](docs/development.md) — Run `lagom` from source, explore the code, and build release archives.

## About the project

I built `lagom` with AI assistance while learning [Bubble Tea](https://github.com/charmbracelet/bubbletea). Reading books in `lagom` helps me decide what to improve next.

### Why

**EPUB over SLOP.** AI got us reading again. Now we can put that habit to use and read a book while everyone thinks we’re talking to Claude.

If you have ADHD or find it hard to stay focused on a static page, a little motion might help. `lagom` reveals a passage in short bursts. You can speed it up, slow it down, or show the whole passage at once.

*lagom* is Swedish for “just the right amount,” a nod to the Unix pagers [`less`](https://greenwoodsoftware.com/less/) and [`more`](https://pubs.opengroup.org/onlinepubs/9799919799/utilities/more.html).

### Inspirations

- [Claude Code](https://claude.com/product/claude-code), a terminal coding agent.
- [Crush](https://github.com/charmbracelet/crush), a terminal coding agent.
- [epr](https://github.com/wustho/epr), a terminal ebook reader.
- [epy](https://github.com/wustho/epy), a terminal ebook reader.
- [bk](https://github.com/aeosynth/bk), a terminal ebook reader.
- [goreader](https://github.com/taylorskalyo/goreader), a terminal ebook reader.
