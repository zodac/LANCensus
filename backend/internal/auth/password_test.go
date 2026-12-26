package auth

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zodac/LANCensus/internal/config"
)

var boss = config.Password{Enabled: true, Username: "boss", Password: "twelve chars"}

func TestPasswordSignIn(t *testing.T) {
	sessions := memory{}
	down := config.OIDC{Enabled: true, IssuerURL: "http://127.0.0.1:1", LogoutURL: "https://auth.example/logout"}
	for name, test := range map[string]struct {
		oidc   config.OIDC
		origin string
		secure bool
	}{
		"alone":                  {config.OIDC{LogoutURL: "https://auth.example/logout"}, "http://192.168.1.5:8282", false},
		"with the provider down": {down, "http://192.168.1.5:8282", false},
		"over https":             {down, "https://lan.example", true},
	} {
		t.Run(name, func(t *testing.T) {
			clear(sessions)
			a := New(test.oidc, boss, "https://lan.example", 12*time.Hour, sessions)
			recorder := httptest.NewRecorder()
			request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", http.NoBody)
			request.Header.Set("Origin", test.origin)
			if err := a.WithPassword(recorder, request, "boss", "twelve chars"); err != nil {
				t.Fatal(err)
			}
			cookie := recorder.Result().Cookies()[0]
			if cookie.Secure != test.secure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
				t.Errorf("got %s", cookie)
			}
			request.AddCookie(cookie)
			session, err := a.Session(request)
			if err != nil || session.Role != Admin || session.Name != "boss" ||
				time.Until(session.ExpiresAt).Round(time.Minute) != 12*time.Hour {
				t.Fatalf("got %+v, error %v", session, err)
			}
			// Not to the provider, which knows nothing of it
			if to, err := a.SignOut(httptest.NewRecorder(), request); err != nil || to != "/?sign-in=out" || len(sessions) != 0 {
				t.Errorf("went to %q with %d sessions, error %v", to, len(sessions), err)
			}
		})
	}
}

func TestSessionsEndWithTheirPassword(t *testing.T) {
	first, same := newPassword(boss), newPassword(boss)
	if first.issuer != same.issuer {
		t.Error("a restart ends the sessions")
	}
	for _, other := range []config.Password{
		{Enabled: true, Username: "boss", Password: "other secret"},
		{Enabled: true, Username: "b", Password: "twelve chars"},
	} {
		if newPassword(other).issuer == first.issuer {
			t.Errorf("%s keeps the sessions", other.Username)
		}
	}
}

func TestPasswordGuesses(t *testing.T) {
	var logged strings.Builder
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	defer slog.SetDefault(before)
	p, now := newPassword(boss), time.Now()
	for i, guess := range [][2]string{{"", ""}, {"boss", ""}, {"boss", "Twelve chars"}, {"Boss", "twelve chars"}, {"bosstwelve", " chars"}} {
		if err := p.check(guess[0], guess[1], now); !errors.Is(err, ErrWrong) {
			t.Errorf("%d: got %v", i, err)
		}
	}
	for range guesses - 5 {
		if err := p.check("boss", strings.Repeat("x", 12), now); !errors.Is(err, ErrWrong) {
			t.Error(err)
		}
	}
	for range 3 {
		if err := p.check("boss", "twelve chars", now); !errors.Is(err, ErrTooMany) {
			t.Errorf("got %v", err)
		}
	}
	if got := strings.Count(logged.String(), "Too many wrong passwords"); got != 1 {
		t.Errorf("the log has it %d times", got)
	}
	if err := p.check("boss", "twelve chars", now.Add(guessPeriod)); err != nil {
		t.Errorf("a minute later: %v", err)
	}
}
