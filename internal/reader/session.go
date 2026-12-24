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
	TokenRunes  int           `json:"tokenRunes"`
	PaceWords   int           `json:"paceWords"`
	PaceElapsed time.Duration `json:"paceElapsed"`
	SavedAt     time.Time     `json:"savedAt"`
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

// CacheDir returns the lagom directory under the user's cache dir.
func CacheDir() (string, error) {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cacheDir, "lagom"), nil
}

func sessionsDir() (string, error) {
	dir, err := CacheDir()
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

// FindSession looks up a session by its user-facing ID, returning the
// session and the file it was read from. A full 64-digit hash filename
// is accepted as well. When several files share an ID prefix, the most
// recently saved one wins. It reports false for an unknown, malformed,
// or unreadable ID.
func FindSession(id string) (Session, string, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "" || len(id) > 64 || !isHex(id) {
		return Session{}, "", false
	}
	dir, err := sessionsDir()
	if err != nil {
		return Session{}, "", false
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return Session{}, "", false
	}
	var best Session
	var bestPath string
	for _, entry := range entries {
		stem, ok := sessionStem(entry.Name())
		if !ok || !strings.HasPrefix(stem, id) {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		session, ok := LoadSession(path)
		if !ok || (bestPath != "" && session.SavedAt.Before(best.SavedAt)) {
			continue
		}
		best, bestPath = session, path
	}
	if bestPath == "" {
		return Session{}, "", false
	}
	return best, bestPath, true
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
	return session, true
}

// SaveSession writes session to path atomically, via a temporary file
// renamed over the target, so an interrupted write cannot corrupt it.
func SaveSession(path string, session Session) error {
	data, err := json.MarshalIndent(session, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".session-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Session snapshots the current reading position for persistence. With
// no pages yet it returns a versioned empty session. It stamps the
// book path and session ID so the saved file can reopen the book by ID.
func (r Model) Session() Session {
	session := Session{
		Version: sessionVersion, ID: SessionID(r.sessionPath), Book: r.bookPath,
		Speed: r.speed, TokenRunes: r.tokenRunes,
		PaceWords: r.pace.words, PaceElapsed: r.pace.elapsed, SavedAt: time.Now(),
	}
	if _, ok := r.currentSection(); !ok {
		return session
	}
	current := r.pages[r.current]
	session.Section = current.section
	session.Anchor = current.start()
	session.Revealed = min(max(r.revealed, current.start()), current.end())
	return session
}

// saveSession persists the current position when the model was created
// with a session path. Write failures are ignored: the session is a
// convenience, never a reason to disturb reading.
func (r *Model) saveSession() {
	if r.sessionPath != "" {
		_ = SaveSession(r.sessionPath, r.Session())
	}
}

// restoreSession positions the model at the saved offset, revealing the
// saved text without streaming. It reports false for a session that does
// not fit this book, leaving the caller to start at the first page.
func (r *Model) restoreSession(session *Session) bool {
	if session == nil || session.Version != sessionVersion ||
		session.Section < 0 || session.Section >= len(r.book.Sections) {
		return false
	}
	// A session stamped for a different book must not restore into this one.
	if session.Book != "" && r.bookPath != "" && session.Book != r.bookPath {
		return false
	}
	r.current = r.pageContaining(session.Section, session.Anchor)
	current := r.pages[r.current]
	r.pageAnchor = current.start()
	r.revealed = min(max(session.Revealed, current.start()), current.end())
	r.resetSeen()
	r.streaming = false
	r.pace = readingPace{words: max(0, session.PaceWords), elapsed: max(0, session.PaceElapsed)}
	r.streamTopValid = false
	return true
}
