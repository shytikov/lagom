package reader

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// sessionVersion guards against loading state written by an older build.
const sessionVersion = 1

// sessionIDLength is the number of hex digits of a session filename
// shown to the user as the session ID.
const sessionIDLength = 8

// Session is the persisted reading position for one book: a byte offset
// in a section, not a page number, so it restores at any terminal size.
// It deliberately excludes archived history, which is rebuilt from the
// book on each run.
//
// Book is the absolute path of the original book file, recorded so a
// session can be reopened by ID alone (lagom -session <id>) without
// knowing where the book lives. ID is the short, user-facing handle
// for the session file: the first sessionIDLength hex digits of its
// hash filename.
type Session struct {
	Version     int           `json:"version"`
	ID          string        `json:"id,omitempty"`
	Book        string        `json:"book,omitempty"`
	Section     int           `json:"section"`
	Anchor      int           `json:"anchor"`
	Revealed    int           `json:"revealed"`
	Speed       int           `json:"speed"`
	PaceWords   int           `json:"paceWords"`
	PaceElapsed time.Duration `json:"paceElapsed"`
	SavedAt     time.Time     `json:"savedAt"`
	CachePath   string        `json:"-"` // Empty for sessions without a save file.
}

// SessionPath returns the cache file for the book at path, keyed by the
// file's absolute path, size, and modification time. Editing or
// replacing the file yields a different key, so a stale session is
// never applied to a different edition.
func SessionPath(path string) (string, error) {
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

func cacheDir() (string, error) {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cacheDir, "lagom"), nil
}

func sessionsDir() (string, error) {
	dir, err := cacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "sessions"), nil
}

// SessionID returns the short ID for the session file at path: the
// first sessionIDLength hex digits of its hash filename. It returns ""
// for a path that does not look like a session file.
func SessionID(path string) string {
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

// FindSession looks up a saved session by its ID or full hash.
// When several files share a prefix, the most recently saved one wins.
func FindSession(id string) (Session, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "" || len(id) > 64 || !isHex(id) {
		return Session{}, false
	}
	dir, err := sessionsDir()
	if err != nil {
		return Session{}, false
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return Session{}, false
	}
	var best Session
	for _, entry := range entries {
		stem, ok := sessionStem(entry.Name())
		if !ok || !strings.HasPrefix(stem, id) {
			continue
		}
		session, ok := LoadSession(filepath.Join(dir, entry.Name()))
		if ok && (best.CachePath == "" || !session.SavedAt.Before(best.SavedAt)) {
			best = session
		}
	}
	return best, best.CachePath != ""
}

// LoadSession reads the session at path, reporting false for any missing,
// unreadable, malformed, or outdated file.
func LoadSession(path string) (Session, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Session{}, false
	}
	var session Session
	if err := json.Unmarshal(data, &session); err != nil || session.Version != sessionVersion {
		return Session{}, false
	}
	session.CachePath = path
	return session, true
}

// SaveSession writes session to path atomically, via a temporary file
// renamed over the target, so an interrupted write cannot corrupt it.
func SaveSession(path string, session Session) error {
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
	path := string(data)
	if path == "-" {
		return ""
	}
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
