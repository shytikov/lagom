package main

import (
	"fmt"
	"time"

	"github.com/shytikov/lagom/internal/sessions"
)

// resumeHint is the way back in, printed on exit: a label line, then
// just the command. It returns "" when the session file has no usable
// ID, in which case nothing is printed.
func resumeHint(sessionPath string) string {
	if id := sessions.ID(sessionPath); id != "" {
		return "To resume this session:\nlagom -session " + id
	}
	return ""
}

// resolveSession loads a saved session by ID and checks that the book's
// current cache key still matches the saved session file.
func resolveSession(id string) (sessions.State, error) {
	session, ok := sessions.Find(id)
	if !ok {
		return sessions.State{}, fmt.Errorf("no saved session with ID %q", id)
	}
	if session.Book == "" {
		return sessions.State{}, fmt.Errorf("session %q does not record a book (saved by an older version)", id)
	}
	currentPath, err := sessions.Path(session.Book)
	if err != nil {
		return sessions.State{}, fmt.Errorf("session %q book %q is no longer available: %w", id, session.Book, err)
	}
	if currentPath != session.CachePath {
		return sessions.State{}, fmt.Errorf("session %q book %q has changed since this session was saved", id, session.Book)
	}
	return session, nil
}

// sessionForBook loads an existing position for the selected book or
// prepares a fresh session with its source and cache paths.
func sessionForBook(bookPath string) sessions.State {
	session := sessions.State{Book: bookPath}
	path, err := sessions.Path(bookPath)
	if err != nil {
		return session
	}
	// Migrate sessions written by older versions, which used path and file
	// metadata as part of the cache key, before looking up by content.
	sessions.List()
	if saved, ok := sessions.Load(path); ok {
		saved.Book = bookPath
		return saved
	}
	session.CachePath = path
	return session
}

// createSessionOnOpen makes a fresh book available in the session list
// immediately. Section -1 marks it as an unopened position; normal reader
// saves replace that with the current section and anchor.
func createSessionOnOpen(session sessions.State, speed int) (sessions.State, error) {
	if session.Version != 0 || session.CachePath == "" {
		return session, nil
	}
	session.Version = sessions.Version
	session.ID = sessions.ID(session.CachePath)
	session.Section = -1
	session.Speed = speed
	session.SavedAt = time.Now()
	if err := sessions.Save(session.CachePath, session); err != nil {
		return session, err
	}
	return session, nil
}
