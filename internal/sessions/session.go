// Package sessions stores reading positions and tracks the last opened book.
package sessions

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/shytikov/lagom/internal/publication"
)

// Version is the version of the saved session format.
const Version = 2

// sessionIDLength is the number of hex digits of a session filename
// shown to the user as the session ID.
const sessionIDLength = 8

// State records the reading position, playback settings, and appearance for one book.
// Section-relative byte offsets survive changes in terminal size. A fresh
// session has Version 0, and archived turns exist only during the current run.
//
// BookPath is the absolute path of the original book file, recorded so a
// session can be reopened by ID alone (lagom -session <id>) without
// knowing where the book lives. ID is the short, user-facing handle
// for the session file: the first sessionIDLength hex digits of its
// hash filename.
type State struct {
	Version     int           `json:"version"`
	ID          string        `json:"id"`
	BookPath    string        `json:"bookPath"`
	BookLabel   string        `json:"bookLabel"`
	Section     int           `json:"section"`
	Anchor      int           `json:"anchor"`
	Revealed    int           `json:"revealed"`
	Speed       int           `json:"speed"`
	PaperMode   bool          `json:"paperMode"`
	PaceWords   int           `json:"paceWords"`
	PaceElapsed time.Duration `json:"paceElapsed"`
	SavedAt     time.Time     `json:"savedAt"`
	CachePath   string        `json:"-"` // Derived locally; omit it so saves don't pin a machine-specific cache path.
}

// SessionID returns the stored short ID or derives it from the cache path.
func (s State) SessionID() string {
	if s.ID != "" {
		return s.ID
	}
	return ID(s.CachePath)
}

// DisplayName returns the saved book label, falling back to the source filename.
func (s State) DisplayName() string {
	if s.BookLabel != "" {
		return s.BookLabel
	}
	name := filepath.Base(s.BookPath)
	if name == "." || name == "" {
		name = "Unknown book"
	}
	return (publication.Contents{Title: name}).Label()
}

// Path returns the cache file for the book at path, keyed by its contents.
func Path(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	dir, err := sessionsDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, hex.EncodeToString(hash.Sum(nil))+".json"), nil
}

func cacheDir() (string, error) {
	userCache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(userCache, "lagom"), nil
}

func sessionsDir() (string, error) {
	dir, err := cacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "sessions"), nil
}

// ID returns the short ID for the session file at path: the
// first sessionIDLength hex digits of its hash filename. It returns ""
// for a path that does not look like a session file.
func ID(path string) string {
	stem := strings.TrimSuffix(filepath.Base(path), ".json")
	if len(stem) < sessionIDLength || !isHex(stem) {
		return ""
	}
	return stem[:sessionIDLength]
}

func isHex(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') && (r < 'A' || r > 'F') {
			return false
		}
	}
	return true
}

// sessionStem returns the hash stem of a session filename, reporting
// false unless it is a 64-digit hex .json name.
func sessionStem(name string) (string, bool) {
	if !strings.HasSuffix(name, ".json") {
		return "", false
	}
	stem := strings.TrimSuffix(name, ".json")
	return stem, len(stem) == 64 && isHex(stem)
}

// Find looks up a saved session by its ID or full hash.
// When several files share a prefix, the most recently saved one wins.
func Find(id string) (State, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "" || len(id) > 64 || !isHex(id) {
		return State{}, false
	}
	dir, err := sessionsDir()
	if err != nil {
		return State{}, false
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return State{}, false
	}
	var best State
	for _, entry := range entries {
		stem, ok := sessionStem(entry.Name())
		if !ok || !strings.HasPrefix(stem, id) {
			continue
		}
		session, ok := Load(filepath.Join(dir, entry.Name()))
		if ok && (best.CachePath == "" || !session.SavedAt.Before(best.SavedAt)) {
			best = session
		}
	}
	return best, best.CachePath != ""
}

// List returns readable saved sessions, newest first, and migrates older
// sessions from path and file metadata keys to content keys. It removes
// entries whose recorded book no longer exists.
func List() []State {
	dir, err := sessionsDir()
	if err != nil {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	type candidate struct {
		state       State
		stateSource string
		sources     []string
		migrated    bool
	}
	byPath := make(map[string]*candidate, len(entries))
	for _, entry := range entries {
		if _, ok := sessionStem(entry.Name()); !ok {
			continue
		}
		session, ok := Load(filepath.Join(dir, entry.Name()))
		if !ok {
			continue
		}
		if session.BookPath != "" {
			if _, err := os.Stat(session.BookPath); os.IsNotExist(err) {
				_ = os.Remove(session.CachePath)
				continue
			}
		}
		key := session.CachePath
		migrated := false
		if session.BookPath != "" {
			// Check the cheap legacy key before hashing the EPUB. Current
			// sessions are already keyed by contents and need no file read.
			if legacyKey, err := legacyCachePath(session.BookPath); err == nil && legacyKey == session.CachePath {
				if contentPath, err := Path(session.BookPath); err == nil {
					key = contentPath
					migrated = key != session.CachePath
					session.CachePath = key
				}
			}
		}
		session.ID = ID(session.CachePath)
		item := byPath[key]
		source := filepath.Join(dir, entry.Name())
		if item == nil {
			byPath[key] = &candidate{state: session, stateSource: source, sources: []string{source}, migrated: migrated}
			continue
		}
		item.sources = append(item.sources, source)
		if session.SavedAt.After(item.state.SavedAt) {
			item.state = session
			item.stateSource = source
		}
		item.migrated = item.migrated || migrated
	}
	list := make([]State, 0, len(byPath))
	for key, item := range byPath {
		if item.migrated {
			if err := Save(key, item.state); err != nil {
				// Keep the newest readable source if migration cannot be written.
				item.state.CachePath = item.stateSource
				item.state.ID = ID(item.state.CachePath)
				list = append(list, item.state)
				continue
			}
			for _, source := range item.sources {
				if source != key {
					_ = os.Remove(source)
				}
			}
		}
		list = append(list, item.state)
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].SavedAt.After(list[j].SavedAt)
	})
	return list
}

// legacyCachePath returns the pre-content cache path used by older versions.
func legacyCachePath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s\n%d\n%d", abs, info.Size(), info.ModTime().UnixNano())))
	dir, err := sessionsDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, hex.EncodeToString(sum[:])+".json"), nil
}

// Load reads the session at path and records its cache location.
// It reports false for missing, unreadable, or malformed files and for
// unsupported session versions.
func Load(path string) (State, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return State{}, false
	}
	var stored struct {
		State
		BookTitle  string `json:"bookTitle"`
		BookAuthor string `json:"bookAuthor"`
	}
	if err := json.Unmarshal(data, &stored); err != nil || stored.Version != Version {
		return State{}, false
	}
	session := stored.State
	// Older session files stored these metadata fields separately from BookLabel.
	if session.BookLabel == "" && (stored.BookTitle != "" || stored.BookAuthor != "") {
		session.BookLabel = (publication.Contents{
			Title: stored.BookTitle, Author: stored.BookAuthor,
		}).Label()
	}
	session.CachePath = path
	return session, true
}

// Save writes a temporary file beside the target and renames it over the
// target after the write succeeds. A failed or interrupted write therefore
// cannot leave a truncated session at the path readers expect.
func Save(path string, session State) error {
	data, err := json.MarshalIndent(session, "", "  ")
	if err != nil {
		return err
	}
	return writeCacheFile(path, data)
}

// LastBookPath returns the most recently opened book if it is still available.
func LastBookPath() string {
	dir, err := cacheDir()
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(dir, "last-book"))
	if err != nil {
		return ""
	}
	path := strings.TrimSpace(string(data))
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return path
}

// RememberBook records an absolute book path for the next launch.
func RememberBook(path string) {
	if dir, err := cacheDir(); err == nil {
		_ = writeCacheFile(filepath.Join(dir, "last-book"), []byte(path))
	}
}

func writeCacheFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".lagom-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
