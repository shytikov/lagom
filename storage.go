package main

import (
	"flag"
	"fmt"

	"github.com/shytikov/lagom/internal/reader"
)

// resumeHint is the way back in, printed on exit: a label line, then
// just the command. It returns "" when the session file has no usable
// ID, in which case nothing is printed.
func resumeHint(sessionPath string) string {
	if id := reader.SessionID(sessionPath); id != "" {
		return "To resume this session:\nlagom -session " + id
	}
	return ""
}

// resolveSession opens the requested save and checks that its book still
// matches the edition used when the save was created.
func resolveSession(id string) (reader.Session, string, error) {
	session, path, ok := reader.FindSession(id)
	if !ok {
		return reader.Session{}, "", fmt.Errorf("no saved session with ID %q", id)
	}
	if session.Book == "" {
		return reader.Session{}, "", fmt.Errorf("session %q does not record a book (saved by an older version)", id)
	}
	currentPath, err := reader.SessionPath(session.Book)
	if err != nil {
		return reader.Session{}, "", fmt.Errorf("session %q book %q is no longer available: %w", id, session.Book, err)
	}
	if currentPath != path {
		return reader.Session{}, "", fmt.Errorf("session %q book %q has changed since this session was saved", id, session.Book)
	}
	return session, path, nil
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
