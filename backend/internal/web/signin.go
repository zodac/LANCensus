package web

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/zodac/LANCensus/internal/auth"
)

// routes remembers every pattern, so that a test can try each one.
type routes struct {
	*http.ServeMux

	patterns []string
}

func (m *routes) HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request)) {
	m.patterns = append(m.patterns, pattern)
	m.ServeMux.HandleFunc(pattern, handler)
}

// open are the only routes that need no session: the health check, signing in and out, and the interface's own files, which
// hold nothing about the network. A route that is missing here is protected.
var open = map[string]bool{
	"GET /healthz":              true,
	"GET /auth/login":           true,
	"GET /auth/callback":        true,
	"POST /auth/logout":         true,
	"POST /auth/password":       true, // checks a password
	"GET /api/me":               true, // says only whether the visitor is signed in
	"GET /{$}":                  true,
	"GET /devices/{id}":         true,
	"GET /labels":               true,
	"GET /settings":             true,
	"GET /api-docs":             true,
	"GET /logo":                 true,
	"GET /favicon":              true,
	"GET /favicon.ico":          true,
	"GET " + touchIcon:          true,
	"GET /manifest.webmanifest": true,
	"GET /assets/{name}":        true,
	"GET /icons/{name}":         true,
}

// adminOnly are the routes that a viewer can't even read: what the Settings and API pages show. The notification address can hold a password.
var adminOnly = map[string]bool{
	"GET /api/notifications":    true,
	"GET /api/backup":           true,
	"GET /api/api-keys":         true,
	"GET /api/inventory/fields": true,
	"GET /api/inventory/items":  true,
	"GET /api/openapi.json":     true,
	"GET /swagger-ui":           true,
}

// keyReads are those of them that any API key can read, as scripts need them, and they hold no secrets.
var keyReads = map[string]bool{
	"GET /api/backup":       true,
	"GET /api/openapi.json": true,
}

// readingPosts are the routes that viewers can use too, although their method is another one. They only read, or check who asks for anything else.
var readingPosts = map[string]bool{
	"POST " + mcpPath: true,
}

// personOnly are the routes that no API key can use. Whoever has found one could otherwise replace it, and go on with one of their own.
var personOnly = map[string]bool{
	"GET /api/api-keys":             true,
	"POST /api/api-keys/{access}":   true,
	"DELETE /api/api-keys/{access}": true,
}

// sessionKey is where a request's context has the session of who sent it.
type sessionKey struct{}

// logAction logs what somebody did, and who if they are signed in.
func logAction(r *http.Request, message string, details ...any) {
	slog.Info(message, withActor(r, details)...)
}

// logFailure logs what somebody tried to do and failed for a reason outside the app, and who if they are signed in.
func logFailure(r *http.Request, message string, details ...any) {
	slog.Error(message, withActor(r, details)...)
}

func withActor(r *http.Request, details []any) []any {
	if name := actor(r); name != "" {
		details = append(details, "by", name)
	}
	return details
}

// actor returns the name of who sent a request, or nothing if there is no sign-in.
func actor(r *http.Request) string {
	session, _ := r.Context().Value(sessionKey{}).(auth.Session)
	return session.Name
}

// isAdmin tells whether an administrator sent a request, where there is a sign-in.
func isAdmin(r *http.Request) bool {
	session, _ := r.Context().Value(sessionKey{}).(auth.Session)
	return session.Role == auth.Admin
}

// seesDocuments tells whether the names of an item's documents are for who sent a request. Viewers don't see them, but API keys do, as an
// administrator made those.
func seesDocuments(r *http.Request) bool {
	session, _ := r.Context().Value(sessionKey{}).(auth.Session)
	return session.Role == auth.Admin || session.WithAPIKey()
}

// allowed tells whether a request may go on, and otherwise answers it. Viewers may only read, and not everything. The request
// that it returns knows who sent it.
func allowed(w http.ResponseWriter, r *http.Request, a *auth.Auth, mux *routes) (*http.Request, bool) {
	_, pattern := mux.Handler(r)
	if open[pattern] {
		return r, true
	}
	session, err := a.Session(r)
	switch {
	case errors.Is(err, auth.ErrNoSession):
		writeError(w, r, problem{http.StatusUnauthorized, "you aren't signed in, or your sign-in has ended"})
	case err != nil:
		writeError(w, r, err)
	case session.Role != auth.Admin && r.Method != http.MethodGet && r.Method != http.MethodHead && !readingPosts[pattern]:
		writeError(w, r, problem{http.StatusForbidden, "you may look, but not change anything"})
	case session.Role != auth.Admin && adminOnly[pattern] && (!session.WithAPIKey() || !keyReads[pattern]):
		writeError(w, r, problem{http.StatusForbidden, "only an administrator may see this"})
	case session.WithAPIKey() && personOnly[pattern]:
		writeError(w, r, problem{http.StatusForbidden, "an API key can't be used for this: sign in instead"})
	default:
		return r.WithContext(context.WithValue(r.Context(), sessionKey{}, session)), true
	}
	return r, false
}

type user struct {
	Name string    `json:"name"`
	Role auth.Role `json:"role"`
}

func (a *API) registerSignIn(mux *routes) {
	mux.HandleFunc("GET /api/me", func(w http.ResponseWriter, r *http.Request) {
		answer := struct {
			SignIn   bool   `json:"signIn"`   // people have to sign in
			OIDC     bool   `json:"oidc"`     // with a provider
			Provider string `json:"provider"` // its name
			Password bool   `json:"password"` // with a password
			User     *user  `json:"user"`     // null: not signed in
		}{}
		if a.Auth != nil {
			answer.SignIn, answer.OIDC, answer.Provider, answer.Password = true, a.Auth.HasProvider(), a.Auth.ProviderName(), a.Auth.HasPassword()
			session, err := a.Auth.Session(r)
			if err == nil {
				answer.User = &user{session.Name, session.Role}
			} else if !errors.Is(err, auth.ErrNoSession) {
				writeError(w, r, err)
				return
			}
		}
		writeJSON(w, r, http.StatusOK, answer)
	})
	if a.Auth == nil {
		return
	}
	// Without a sign-in everybody could read the keys, and still use them once there is one
	mux.HandleFunc("GET /api/api-keys", endpoint(a.getAPIKeys).answer)
	mux.HandleFunc("POST /api/api-keys/{access}", endpoint(a.newAPIKey).answer)
	mux.HandleFunc("DELETE /api/api-keys/{access}", endpoint(a.deleteAPIKey).answer)
	if a.Auth.HasProvider() {
		mux.HandleFunc("GET /auth/login", a.Auth.Begin)
		mux.HandleFunc("GET /auth/callback", a.Auth.Finish)
	}
	if a.Auth.HasPassword() {
		mux.HandleFunc("POST /auth/password", a.withPassword)
	}
	mux.HandleFunc("POST /auth/logout", func(w http.ResponseWriter, r *http.Request) {
		to, err := a.Auth.SignOut(w, r)
		if err != nil {
			writeError(w, r, err)
			return
		}
		writeJSON(w, r, http.StatusOK, map[string]string{"to": to})
	})
}

func (a *API) withPassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	err := readJSON(r, &body)
	if err == nil {
		err = a.Auth.WithPassword(w, r, body.Username, body.Password)
	}
	switch {
	case errors.Is(err, auth.ErrWrong):
		err = problem{http.StatusForbidden, "that username or password is wrong"}
	case errors.Is(err, auth.ErrTooMany):
		err = problem{http.StatusTooManyRequests, "too many wrong attempts: wait a minute"}
	}
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusNoContent, nil)
}
