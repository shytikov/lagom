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
	source := ""
	if *sessionID != "" {
		// The session file names the original book, so the ID alone
		// is enough to reopen it at the saved position.
		if flags.NArg() != 0 {
			flags.Usage()
			return 2
		}
		var err error
		if source, err = sessionBookPath(*sessionID); err != nil {
			fmt.Fprintf(stderr, "lagom: %v\n", err)
			return 1
		}
	} else if flags.NArg() == 1 {
		source = flags.Arg(0)
	} else if last, ok := lastBookPath(); ok {
		source = last
	} else {
		flags.Usage()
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

	book, err := openBook(source, stdin)
	if err == nil {
		if source == "-" {
			// stdin carries the book; Bubble Tea reads keyboard input from the TTY.
			tty, ttyErr := os.OpenFile("/dev/tty", os.O_RDWR, 0)
			if ttyErr != nil {
				fmt.Fprintln(stderr, "lagom: standard input mode requires an interactive terminal")
				return 1
			}
			_ = tty.Close()
		}
		// Explicit flags win over the saved session; otherwise resume
		// the speed and token size the reader was last used with.
		var session *reader.Session
		var sessionPath string
		if source != "-" {
			if path, pathErr := reader.SessionPath(source); pathErr == nil {
				sessionPath = path
				if saved, ok := reader.LoadSession(path); ok {
					s := saved
					if !flagSet(flags, "speed") && s.Speed >= reader.MinSpeed && s.Speed <= reader.MaxSpeed {
						*speed = s.Speed
					}
					if !flagSet(flags, "token-runes") && s.TokenRunes >= 1 {
						*tokenRunes = s.TokenRunes
					}
					session = &s
				}
			}
			rememberBook(source)
		}
		var bookPath string
		if source != "-" {
			if abs, absErr := filepath.Abs(source); absErr == nil {
				bookPath = abs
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
		final, runErr := tea.NewProgram(model).Run()
		sessionSaved := false
		if finalModel, ok := final.(reader.Model); ok && sessionPath != "" {
			sessionSaved = reader.SaveSession(sessionPath, finalModel.Session()) == nil
		}
		err = runErr
		if err == nil && sessionSaved {
			if hint := resumeHint(sessionPath); hint != "" {
				fmt.Fprintln(stderr, hint)
			}
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "lagom: %v\n", err)
		return 1
	}
	return 0
}
