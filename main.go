package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"github.com/shytikov/lagom/internal/reader"
)

// maxStandardInputSize bounds piped input so a runaway producer cannot
// exhaust memory before the reader opens. The reader is fully in memory.
const maxStandardInputSize = 32 << 20

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stderr))
}

// run parses flags, loads the book, and runs the Bubble Tea program.
// It returns a process exit code: 0 on success, 1 on load or runtime
// errors, and 2 on usage errors. Flags must precede the source path.
func run(args []string, stdin io.Reader, stderr io.Writer) int {
	flags := flag.NewFlagSet("lagom", flag.ContinueOnError)
	flags.SetOutput(stderr)
	speed := flags.Int("speed", reader.DefaultSpeed,
		fmt.Sprintf("starting speed in tokens per second (%d–%d; other values show pages instantly)", reader.MinSpeed, reader.MaxSpeed))
	instant := flags.Bool("instant", false, "show each page immediately")
	sessionID := flags.String("session", "", "resume the saved session with this ID instead of naming a book")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Lagom EPUB reader\n\nUsage: lagom [options] <book.epub|->\n       lagom [options] -session <id>\n       command | lagom [options] -")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}

	resume := flagSet(flags, "session")
	var source, sessionPath, bookPath string
	var session *reader.Session
	switch {
	case resume && flags.NArg() == 0:
		saved, path, err := resolveSession(*sessionID)
		if err != nil {
			fmt.Fprintf(stderr, "lagom: %v\n", err)
			return 1
		}
		source, bookPath, sessionPath, session = saved.Book, saved.Book, path, &saved
	case !resume && flags.NArg() == 1:
		source = flags.Arg(0)
	case !resume && flags.NArg() == 0:
		source = reader.LastBookPath()
	}
	if source == "" {
		flags.Usage()
		return 2
	}
	if source != "-" && session == nil {
		var err error
		bookPath, err = filepath.Abs(source)
		if err != nil {
			fmt.Fprintf(stderr, "lagom: %v\n", err)
			return 1
		}
		if path, err := reader.SessionPath(bookPath); err == nil {
			sessionPath = path
			if saved, ok := reader.LoadSession(path); ok {
				session = &saved
			}
		}
	}

	book, err := openBook(source, stdin)
	if err != nil {
		fmt.Fprintf(stderr, "lagom: %v\n", err)
		return 1
	}
	if bookPath != "" {
		reader.RememberBook(bookPath)
	}
	// Explicit flags take precedence over the saved playback settings.
	if session != nil && !flagSet(flags, "speed") {
		*speed = session.Speed
	}
	if *instant {
		*speed = reader.InstantSpeed
	}
	model := reader.New(reader.Config{
		Book:        book,
		BookPath:    bookPath,
		Speed:       *speed,
		Restore:     session,
		SessionPath: sessionPath,
	})
	final, err := tea.NewProgram(model).Run()
	finalModel, ok := final.(reader.Model)
	sessionSaved := ok && finalModel.PersistSession()
	if err != nil {
		fmt.Fprintf(stderr, "lagom: %v\n", err)
		return 1
	}
	if sessionSaved {
		fmt.Fprintln(stderr, resumeHint(sessionPath))
	}
	return 0
}
