package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"github.com/shytikov/lagom/internal/books"
	"github.com/shytikov/lagom/internal/publication"
	"github.com/shytikov/lagom/internal/reader"
	"github.com/shytikov/lagom/internal/sessions"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

type cliOptions struct {
	speed         int
	speedProvided bool
	instant       bool
	sessionID     string
	resume        bool
	listSessions  bool
	source        string
}

type preparedBook struct {
	source  string
	book    publication.Contents
	session sessions.State
	speed   int
}

// run parses the command and runs the requested reader action.
// It returns a process exit code: 0 on success, 1 on load or runtime
// errors, and 2 on usage errors. Flags must precede the source path.
func run(args []string, stdout, stderr io.Writer) int {
	options, code := parseOptions(args, stderr)
	if options == nil {
		return code
	}
	if options.listSessions {
		listSavedSessions(stdout)
		return 0
	}

	return options.run(stderr)
}

// parseOptions validates flags and resolves the source path, including the
// most recently modified saved session when no source is supplied.
func parseOptions(args []string, stderr io.Writer) (*cliOptions, int) {
	flags := flag.NewFlagSet("lagom", flag.ContinueOnError)
	flags.SetOutput(stderr)
	speed := flags.Int("speed", reader.DefaultSpeed,
		fmt.Sprintf("starting speed in tokens per second (%d–%d). Other values show turns instantly", reader.MinSpeed, reader.MaxSpeed))
	instant := flags.Bool("instant", false, "show each turn immediately")
	sessionID := flags.String("session", "", "resume the saved session with this ID instead of naming a book")
	listSessions := flags.Bool("list", false, "list saved sessions and exit")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Lagom ebook reader\n\nUsage: lagom [options] <book.epub|book.fb2>\n       lagom [options] -session <id>\n       lagom -list")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil, 0
		}
		return nil, 2
	}
	if *listSessions {
		if flags.NArg() != 0 || flagProvided(flags, "session") {
			fmt.Fprintln(stderr, "lagom: -list cannot be combined with a book path or -session")
			return nil, 2
		}
		return &cliOptions{listSessions: true}, 0
	}

	resume := flagProvided(flags, "session")
	if resume && *sessionID == "" {
		flags.Usage()
		return nil, 2
	}
	if (resume && flags.NArg() != 0) || (!resume && flags.NArg() > 1) {
		flags.Usage()
		return nil, 2
	}
	source := ""
	if flags.NArg() == 1 {
		source = flags.Arg(0)
	} else if !resume {
		if session, ok := sessions.MostRecentlyModified(); ok {
			source = session.BookPath
		}
		if source == "" {
			flags.Usage()
			return nil, 2
		}
	}
	options := &cliOptions{
		speed:         *speed,
		speedProvided: flagProvided(flags, "speed"),
		instant:       *instant,
		sessionID:     *sessionID,
		resume:        resume,
		source:        source,
	}
	return options, 0
}

// prepareSession reads the session state needed to configure the loading UI.
func (options cliOptions) prepareSession() (preparedBook, error) {
	source, session := options.source, sessions.State{}
	if options.resume {
		saved, err := sessions.Resolve(options.sessionID)
		if err != nil {
			return preparedBook{}, err
		}
		source, session = saved.BookPath, saved
	}
	if !options.resume {
		bookPath, err := filepath.Abs(source)
		if err != nil {
			return preparedBook{}, err
		}
		session = sessions.ForBook(bookPath)
	}

	// Explicit flags take precedence over the saved playback settings.
	speed := options.speed
	if session.Version != 0 && !options.speedProvided {
		speed = session.Speed
	}
	if options.instant {
		speed = reader.InstantSpeed
	}
	if speed < reader.MinSpeed || speed > reader.MaxSpeed {
		speed = reader.InstantSpeed
	}
	return preparedBook{source: source, session: session, speed: speed}, nil
}

func openPreparedBook(prepared preparedBook) (preparedBook, error) {
	book, err := books.Open(prepared.source)
	if err != nil {
		return preparedBook{}, err
	}
	session, err := prepared.session.CreateOnOpen(prepared.speed, book.Label())
	if err != nil {
		return preparedBook{}, fmt.Errorf("could not create session: %w", err)
	}
	prepared.book, prepared.session = book, session
	return prepared, nil
}

// run resolves the session before opening the terminal UI so the loading frame
// uses the saved theme, then loads the book asynchronously.
func (options cliOptions) run(stderr io.Writer) int {
	prepared, err := options.prepareSession()
	if err != nil {
		fmt.Fprintf(stderr, "lagom: %v\n", err)
		return 1
	}
	model := reader.NewLoading(func() (publication.Contents, sessions.State, int, error) {
		prepared, err := openPreparedBook(prepared)
		return prepared.book, prepared.session, prepared.speed, err
	}, prepared.session)
	final, runErr := tea.NewProgram(model).Run()
	exitCode := 0
	if runErr != nil {
		fmt.Fprintf(stderr, "lagom: %v\n", runErr)
		exitCode = 1
	}
	if finalModel, ok := final.(reader.Model); ok {
		if err := finalModel.StartupError(); err != nil {
			fmt.Fprintf(stderr, "lagom: %v\n", err)
			return 1
		}
		saved, err := finalModel.PersistSession()
		if err != nil {
			fmt.Fprintf(stderr, "lagom: could not save reading position: %v\n", err)
			return 1
		}
		if saved && runErr == nil {
			// Use the final model's session: switching sessions via
			// the picker changes which book was saved.
			fmt.Fprintln(stderr, resumeHint(finalModel.Session().SessionID()))
		}
	}
	return exitCode
}

func listSavedSessions(stdout io.Writer) {
	list := sessions.List()
	if len(list) == 0 {
		fmt.Fprintln(stdout, "No saved sessions.")
		return
	}
	fmt.Fprintln(stdout, "ID        BOOK")
	for _, session := range list {
		fmt.Fprintf(stdout, "%-8s  %s\n", session.ID, session.DisplayName())
	}
}

// resumeHint prints the command needed to reopen a session by ID.
func resumeHint(id string) string {
	if id != "" {
		return "To resume this session:\nlagom -session " + id
	}
	return ""
}

// flagProvided reports whether the named flag was given explicitly.
func flagProvided(flags *flag.FlagSet, name string) bool {
	found := false
	flags.Visit(func(f *flag.Flag) {
		if f.Name == name {
			found = true
		}
	})
	return found
}
