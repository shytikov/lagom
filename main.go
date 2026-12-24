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
	tokenRunes := flags.Int("token-runes", reader.DefaultTokenRunes, "average target runes per text token")
	speed := flags.Int("speed", reader.DefaultSpeed, "starting speed in tokens per second")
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
	if *tokenRunes < 1 {
		fmt.Fprintln(stderr, "lagom: -token-runes must be at least 1")
		return 2
	}
	if *speed < reader.MinSpeed || *speed > reader.MaxSpeed {
		fmt.Fprintf(stderr, "lagom: -speed must be between %d and %d tokens per second\n", reader.MinSpeed, reader.MaxSpeed)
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
	if session != nil {
		if !flagSet(flags, "speed") && session.Speed >= reader.MinSpeed && session.Speed <= reader.MaxSpeed {
			*speed = session.Speed
		}
		if !flagSet(flags, "token-runes") && session.TokenRunes >= 1 {
			*tokenRunes = session.TokenRunes
		}
	}
	model := reader.New(reader.Config{
		Book:        book,
		BookPath:    bookPath,
		TokenRunes:  *tokenRunes,
		Speed:       *speed,
		Instant:     *instant,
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
