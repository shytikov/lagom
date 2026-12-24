package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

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
	if dir, err := reader.CacheDir(); err == nil {
		return filepath.Join(dir, "last-book")
	}
	return filepath.Join(os.TempDir(), "lagom-last-book")
}
