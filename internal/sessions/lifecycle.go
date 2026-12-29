package sessions

import (
	"fmt"
	"time"
)

// Resolve loads a saved session by ID and checks that its book still matches
// the content used to create the session.
func Resolve(id string) (State, error) {
	session, ok := Find(id)
	if !ok {
		return State{}, fmt.Errorf("no saved session with ID %q", id)
	}
	if session.BookPath == "" {
		return State{}, fmt.Errorf("session %q does not record a book (saved by an older version)", id)
	}
	currentPath, err := Path(session.BookPath)
	if err != nil {
		return State{}, fmt.Errorf("session %q book %q is no longer available: %w", id, session.BookPath, err)
	}
	if currentPath != session.CachePath {
		return State{}, fmt.Errorf("session %q book %q has changed since this session was saved", id, session.BookPath)
	}
	return session, nil
}

// ForBook loads the saved position for bookPath or prepares a fresh session.
// Sessions are keyed by book contents, so identical copies share a position.
func ForBook(bookPath string) State {
	session := State{BookPath: bookPath}
	path, err := Path(bookPath)
	if err != nil {
		return session
	}
	// Check the content key before List removes sessions whose old source
	// path is missing. An identical copy at this path can still recover it.
	if saved, ok := Load(path); ok {
		saved.BookPath = bookPath
		return saved
	}
	// Migrate sessions written by older versions, which used path and file
	// metadata as part of the cache key, before looking up by content.
	List()
	if saved, ok := Load(path); ok {
		saved.BookPath = bookPath
		return saved
	}
	session.CachePath = path
	return session
}

// CreateOnOpen creates a fresh session or fills missing book metadata on an
// existing one without changing its saved reading position.
func (session State) CreateOnOpen(speed int, bookLabel string) (State, error) {
	if session.CachePath == "" {
		return session, nil
	}
	fresh := session.Version == 0
	if fresh {
		session.Version = Version
		session.ID = ID(session.CachePath)
		session.Section = -1
		session.Speed = speed
		session.SavedAt = time.Now()
	}
	if !fresh && session.BookLabel == bookLabel {
		return session, nil
	}
	session.BookLabel = bookLabel
	if err := Save(session.CachePath, session); err != nil {
		return session, err
	}
	return session, nil
}
