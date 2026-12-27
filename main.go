package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"github.com/shytikov/lagom/internal/reader"
	"github.com/shytikov/lagom/internal/sessions"
)

// maxStandardInputSize caps the bytes read from stdin before the reader opens.
const maxStandardInputSize = 32 << 20

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stderr))
}

// run parses flags, loads the book, and runs the Bubble Tea program.
// It returns a process exit code: 0 on success, 1 on load or runtime
// errors, and 2 on usage errors. Flags must precede the source path.
func run(args []string, stdin io.Reader, stderr io.Writer) int {
	return runWithOutput(args, stdin, os.Stdout, stderr)
}

func runWithOutput(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("lagom", flag.ContinueOnError)
	flags.SetOutput(stderr)
	speed := flags.Int("speed", reader.DefaultSpeed,
		fmt.Sprintf("starting speed in tokens per second (%d–%d). Other values show turns instantly", reader.MinSpeed, reader.MaxSpeed))
	instant := flags.Bool("instant", false, "show each turn immediately")
	sessionID := flags.String("session", "", "resume the saved session with this ID instead of naming a book")
	listSessions := flags.Bool("list", false, "list saved sessions and exit")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Lagom EPUB reader\n\nUsage: lagom [options] <book.epub|->\n       lagom [options] -session <id>\n       lagom -list\n       command | lagom [options] -")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *listSessions {
		if flags.NArg() != 0 || flagProvided(flags, "session") {
			fmt.Fprintln(stderr, "lagom: -list cannot be combined with a book path or -session")
			return 2
		}
		listSavedSessions(stdout)
		return 0
	}

	resume := flagProvided(flags, "session")
	var source string
	var session sessions.State
	switch {
	case resume && flags.NArg() == 0:
		saved, err := sessions.Resolve(*sessionID)
		if err != nil {
			fmt.Fprintf(stderr, "lagom: %v\n", err)
			return 1
		}
		source, session = saved.BookPath, saved
	case !resume && flags.NArg() == 1:
		source = flags.Arg(0)
	case !resume && flags.NArg() == 0:
		source = sessions.LastBookPath()
	}
	if source == "" {
		flags.Usage()
		return 2
	}
	if source != "-" && !resume {
		bookPath, err := filepath.Abs(source)
		if err != nil {
			fmt.Fprintf(stderr, "lagom: %v\n", err)
			return 1
		}
		session = sessions.ForBook(bookPath)
	}

	book, err := openBook(source, stdin)
	if err != nil {
		fmt.Fprintf(stderr, "lagom: %v\n", err)
		return 1
	}
	if session.BookPath != "" {
		sessions.RememberBook(session.BookPath)
	}
	// Explicit flags take precedence over the saved playback settings.
	if session.Version != 0 && !flagProvided(flags, "speed") {
		*speed = session.Speed
	}
	if *instant {
		*speed = reader.InstantSpeed
	}
	if *speed < reader.MinSpeed || *speed > reader.MaxSpeed {
		*speed = reader.InstantSpeed
	}
	if source != "-" {
		session, err = sessions.CreateOnOpen(session, *speed, book.Title, book.Author)
		if err != nil {
			fmt.Fprintf(stderr, "lagom: could not create session: %v\n", err)
			return 1
		}
	}
	model := reader.New(book, session, *speed)
	final, runErr := tea.NewProgram(model).Run()
	exitCode := 0
	if runErr != nil {
		fmt.Fprintf(stderr, "lagom: %v\n", runErr)
		exitCode = 1
	}
	if finalModel, ok := final.(reader.Model); ok {
		saved, err := finalModel.PersistSession()
		if err != nil {
			fmt.Fprintf(stderr, "lagom: could not save reading position: %v\n", err)
			return 1
		}
		if saved && runErr == nil {
			// Use the final model's session: switching sessions via
			// the picker changes which book was saved.
			fmt.Fprintln(stderr, resumeHint(finalModel.Session().CachePath))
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

// resumeHint prints the command needed to reopen the current session.
func resumeHint(sessionPath string) string {
	if id := sessions.ID(sessionPath); id != "" {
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
