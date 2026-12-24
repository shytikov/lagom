package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/shytikov/lagom/internal/epub"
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
		var model reader.Model
		if *instant {
			model = reader.NewInstantWithSession(book, *tokenRunes, *speed, session, sessionPath)
		} else {
			model = reader.NewWithSession(book, *tokenRunes, *speed, session, sessionPath)
		}
		if source != "-" {
			if abs, absErr := filepath.Abs(source); absErr == nil {
				model = model.WithBookPath(abs)
			}
		}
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

// resumeHint is the way back in, printed on exit: a label line, then
// just the command. It returns "" when the session file has no usable
// ID, in which case nothing is printed.
func resumeHint(sessionPath string) string {
	if id := reader.SessionID(sessionPath); id != "" {
		return "To resume this session:\nlagom -session " + id
	}
	return ""
}

// sessionBookPath resolves a session ID to the absolute path of the
// book recorded in its session file.
func sessionBookPath(id string) (string, error) {
	session, _, ok := reader.FindSession(id)
	if !ok {
		return "", fmt.Errorf("no saved session with ID %q", id)
	}
	if session.Book == "" {
		return "", fmt.Errorf("session %q does not record a book (saved by an older version)", id)
	}
	if _, err := os.Stat(session.Book); err != nil {
		return "", fmt.Errorf("session %q book %q is no longer available: %w", id, session.Book, err)
	}
	return session.Book, nil
}

// flagSet reports whether the named flag was given explicitly.
func flagSet(flags *flag.FlagSet, name string) bool {
	found := false
	flags.Visit(func(flag *flag.Flag) {
		if flag.Name == name {
			found = true
		}
	})
	return found
}

// lastBookPath returns the most recently opened file, recorded by
// rememberBook, so lagom with no arguments resumes it.
func lastBookPath() (string, bool) {
	data, err := os.ReadFile(lastBookFile())
	if err != nil {
		return "", false
	}
	path := strings.TrimSpace(string(data))
	if path == "" || path == "-" {
		return "", false
	}
	if _, err := os.Stat(path); err != nil {
		return "", false
	}
	return path, true
}

// rememberBook records path as the most recent book. Best effort.
func rememberBook(path string) {
	file := lastBookFile()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return
	}
	_ = os.WriteFile(file, []byte(path), 0o644)
}

func lastBookFile() string {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		return filepath.Join(os.TempDir(), "lagom-last-book")
	}
	return filepath.Join(cacheDir, "lagom", "last-book")
}

// openBook loads an EPUB file, or reads all of stdin when source is "-".
// Piped input is normalized to one section: CRLF and lone CR become LF,
// tabs become spaces, and other control characters are dropped. Metadata
// and heading formatting are unavailable in this mode.
func openBook(source string, stdin io.Reader) (epub.Book, error) {
	if source != "-" {
		return epub.Open(source)
	}
	data, err := io.ReadAll(io.LimitReader(stdin, maxStandardInputSize+1))
	if err != nil {
		return epub.Book{}, fmt.Errorf("read standard input: %w", err)
	}
	if len(data) > maxStandardInputSize {
		return epub.Book{}, fmt.Errorf("standard input exceeds %d MiB", maxStandardInputSize>>20)
	}
	input := strings.ReplaceAll(string(data), "\r\n", "\n")
	input = strings.ReplaceAll(input, "\r", "\n")
	text := strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r == '\t':
			return ' '
		case unicode.IsControl(r):
			return -1
		default:
			return r
		}
	}, input)
	text = strings.TrimSpace(text)
	if text == "" {
		return epub.Book{}, fmt.Errorf("standard input has no readable text")
	}
	return epub.Book{
		Title:    "Standard input",
		Sections: []epub.Section{{Text: text}},
	}, nil
}
