# 📟 `lagom` — an EPUB reader that looks like an AI chat

Lagom is an offline EPUB reader for your terminal. It looks like a chat with an AI agent, but the book does all the talking. The text streams onto the screen at a pace you control.

![Lagom streaming an EPUB in the terminal](docs/assets/demo.gif)

## Why Lagom?

**EPUB over SLOP.** AI got us reading again. Now we can put that habit to use and read a book while everyone thinks we’re talking to Claude.

If you have ADHD or find it hard to stay focused on a static page, a little motion might help. Lagom reveals a passage in short bursts. You can speed it up, slow it down, or show the whole passage at once.

*Lagom* is Swedish for “just the right amount,” a nod to the Unix pagers [`less`](https://greenwoodsoftware.com/less/) and [`more`](https://pubs.opengroup.org/onlinepubs/9799919799/utilities/more.html).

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

Open a DRM-free EPUB with the following command.

```sh
lagom "path/to/book.epub"
```

The first passage, called a *turn*, starts streaming immediately. Press **Enter** to reveal the rest, **Space** to advance, or **↑** to revisit the previous turn.

Press **p** to toggle paper mode or **?** to see all shortcuts. Press **q** twice to quit, or **Ctrl+C** to exit immediately.

Lagom saves your place automatically. Run `lagom` on its own to reopen the most recently modified saved session, or open any book by path to pick up where you left off.

## Documentation

- [User guide](docs/usage.md) — Adjust the reading speed, resume a session, navigate chapters, and search a book.
- [Development guide](docs/development.md) — Run Lagom from source, explore the code, and build release archives.

## About the project

I built much of Lagom with AI assistance while learning [Bubble Tea](https://github.com/charmbracelet/bubbletea). I’m still learning the library and refining the code as I read books in Lagom.
