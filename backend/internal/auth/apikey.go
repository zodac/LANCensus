package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"net/http"
	"strings"
	"time"
)

// Access is what an API key may do. There is at most one key with each.
type Access string

// The access of the keys. A read-only one may do what a viewer may, and read a few things more. People see the names of the roles instead.
const (
	ReadOnly  Access = "read-only"
	ReadWrite Access = "read-write"
)

// Name returns what people know a key with this access by.
func (a Access) Name() string {
	if a == ReadWrite {
		return "administrator"
	}
	return "viewer"
}

// keyIssuer marks the session of a request with an API key, which exists only for that request.
const keyIssuer = "api-key"

// NewAPIKey returns a key that can't be guessed.
func NewAPIKey() string { return rand.Text() }

// WithAPIKey tells whether a script sent the request, and not a person who signed in.
func (s Session) WithAPIKey() bool { return s.Issuer == keyIssuer }

// keySession accepts "Authorization: Bearer <an API key>". Anything else there is ignored, as a reverse proxy may use that
// header for its own sign-in.
func (a *Auth) keySession(r *http.Request) (Session, error) {
	scheme, sent, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") || sent == "" {
		return Session{}, ErrNoSession
	}
	keys, err := a.sessions.APIKeys(r.Context())
	if err != nil {
		return Session{}, err
	}
	for access, key := range keys {
		if key == "" || subtle.ConstantTimeCompare(hash(sent), hash(key)) != 1 {
			continue
		}
		role := Viewer
		if access == ReadWrite {
			role = Admin
		}
		return Session{
			Issuer: keyIssuer, Subject: string(access), Name: access.Name() + " API key", Role: role, ExpiresAt: time.Now().Add(a.length),
		}, nil
	}
	return Session{}, ErrNoSession
}
