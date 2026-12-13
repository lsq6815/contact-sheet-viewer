package session

import (
	"crypto/rand"
	"encoding/base64"
	"sync"
	"time"
)

// CookieName is the browser session cookie used by the local API.
const CookieName = "csviewer_session"

// Session holds the server-side state for one browser session.
type Session struct {
	ID        string
	CSRF      string
	ExpiresAt time.Time
}

// Store is an in-memory session registry. Sessions are intentionally lost on
// restart; the browser obtains a new one through GET /v1/session.
type Store struct {
	mu       sync.Mutex
	sessions map[string]Session
	ttl      time.Duration
	now      func() time.Time
}

// NewStore creates a store whose sessions live for ttl.
func NewStore(ttl time.Duration) *Store {
	return &Store{
		sessions: make(map[string]Session),
		ttl:      ttl,
		now:      time.Now,
	}
}

// Create adds and returns a new session.
func (s *Store) Create() Session {
	now := s.now()
	sess := Session{
		ID:        randomToken(),
		CSRF:      randomToken(),
		ExpiresAt: now.Add(s.ttl),
	}

	s.mu.Lock()
	s.sessions[sess.ID] = sess
	s.mu.Unlock()

	return sess
}

// Get returns a live session, deleting it when expired.
func (s *Store) Get(id string) (Session, bool) {
	if id == "" {
		return Session{}, false
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	sess, ok := s.sessions[id]
	if !ok {
		return Session{}, false
	}
	if !s.now().Before(sess.ExpiresAt) {
		delete(s.sessions, id)
		return Session{}, false
	}

	return sess, true
}

// Delete removes a session.
func (s *Store) Delete(id string) {
	s.mu.Lock()
	delete(s.sessions, id)
	s.mu.Unlock()
}

func randomToken() string {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}
