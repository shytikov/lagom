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

// resolveSession loads a saved session by ID and checks that the book's
// current cache key still matches the saved session file.
func resolveSession(id string) (reader.Session, error) {
	session, ok := reader.FindSession(id)
	if !ok {
		return reader.Session{}, fmt.Errorf("no saved session with ID %q", id)
	}
	if session.Book == "" {
		return reader.Session{}, fmt.Errorf("session %q does not record a book (saved by an older version)", id)
	}
	currentPath, err := reader.SessionPath(session.Book)
	if err != nil {
		return reader.Session{}, fmt.Errorf("session %q book %q is no longer available: %w", id, session.Book, err)
	}
	if currentPath != session.CachePath {
		return reader.Session{}, fmt.Errorf("session %q book %q has changed since this session was saved", id, session.Book)
	}
	return session, nil
}

// sessionForBook loads an existing position for the selected book or
// prepares a fresh session with its source and cache paths.
func sessionForBook(bookPath string) reader.Session {
	session := reader.Session{Book: bookPath}
	path, err := reader.SessionPath(bookPath)
	if err != nil {
		return session
	}
	if saved, ok := reader.LoadSession(path); ok && (saved.Book == "" || saved.Book == bookPath) {
		saved.Book = bookPath
		return saved
	}
	session.CachePath = path
	return session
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
