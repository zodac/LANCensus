package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"golang.org/x/sync/singleflight"

	"github.com/zodac/LANCensus/internal/config"
)

const (
	providerTimeout = 10 * time.Second
	longestName     = 200
	exchanges       = 4 // at once, as anybody can make the app ask the provider about a code
)

// provider is one OpenID Connect provider. A second one would be a second value of this.
type provider struct {
	settings config.OIDC
	callback string
	client   *http.Client

	slots    chan struct{} // for the exchanges
	attempts singleflight.Group
	found    atomic.Pointer[oidc.Provider] // nil until it was reached once
}

func newProvider(settings config.OIDC, callback string) *provider {
	return &provider{
		settings: settings, callback: callback, client: &http.Client{Timeout: providerTimeout}, slots: make(chan struct{}, exchanges),
	}
}

// discover asks the provider for its addresses, the first time that it can be reached. Sign-ins at the same time share one attempt.
func (p *provider) discover(ctx context.Context) (*oidc.Provider, error) {
	if found := p.found.Load(); found != nil {
		return found, nil
	}
	_, err, _ := p.attempts.Do("", func() (any, error) {
		// What is found outlives the request, and other requests may wait for it. The client has a timeout
		found, err := oidc.NewProvider(oidc.ClientContext(context.WithoutCancel(ctx), p.client), p.settings.IssuerURL)
		if err != nil {
			return nil, fmt.Errorf("read the configuration of %s: %w", p.settings.IssuerURL, err)
		}
		p.found.Store(found)
		return found, nil
	})
	return p.found.Load(), err
}

func (p *provider) oauth(found *oidc.Provider) *oauth2.Config {
	return &oauth2.Config{
		ClientID: p.settings.ClientID, ClientSecret: p.settings.ClientSecret,
		Endpoint: found.Endpoint(), RedirectURL: p.callback, Scopes: p.settings.Scopes,
	}
}

func (p *provider) signInURL(ctx context.Context, begun attempt) (string, error) {
	found, err := p.discover(ctx)
	if err != nil {
		return "", err
	}
	return p.oauth(found).AuthCodeURL(begun.State, oidc.Nonce(begun.Nonce), oauth2.S256ChallengeOption(begun.Verifier)), nil
}

// finish exchanges the code for who signed in. With errDenied it returns them too, for the log.
func (p *provider) finish(ctx context.Context, code string, begun attempt) (Session, error) {
	waiting, cancel := context.WithTimeout(ctx, providerTimeout)
	defer cancel()
	select {
	case p.slots <- struct{}{}:
		defer func() { <-p.slots }()
	case <-waiting.Done():
		return Session{}, errors.New("too many sign-ins at once")
	}
	found, err := p.discover(ctx)
	if err != nil {
		return Session{}, err
	}
	ctx = oidc.ClientContext(ctx, p.client)
	token, err := p.oauth(found).Exchange(ctx, code, oauth2.VerifierOption(begun.Verifier))
	if err != nil {
		return Session{}, fmt.Errorf("exchange the code: %w", err)
	}
	raw, ok := token.Extra("id_token").(string)
	if !ok {
		return Session{}, errors.New("the provider sent no ID token")
	}
	verified, err := found.Verifier(&oidc.Config{ClientID: p.settings.ClientID}).Verify(ctx, raw)
	if err != nil {
		return Session{}, fmt.Errorf("check the ID token: %w", err)
	}
	if verified.Nonce != begun.Nonce {
		return Session{}, errors.New("the ID token belongs to another sign-in")
	}
	claims := map[string]any{}
	if err = verified.Claims(&claims); err != nil {
		return Session{}, fmt.Errorf("read the ID token: %w", err)
	}

	// Many providers, Authelia among them, keep the ID token small and have the groups and the name only here
	if found.UserInfoEndpoint() != "" {
		if err = addUserInfo(ctx, found, token, verified.Subject, claims); err != nil {
			return Session{}, err
		}
	}
	session := Session{Issuer: p.settings.IssuerURL, Subject: verified.Subject, Name: nameIn(claims, verified.Subject)}
	groups := groupsIn(claims, p.settings.GroupsClaim)
	switch {
	case slices.Contains(groups, p.settings.AdminGroup):
		session.Role = Admin
	case p.settings.UserGroup != "" && slices.Contains(groups, p.settings.UserGroup):
		session.Role = Viewer
	default:
		// The usual mistakes when setting this up: another claim, or a group that is spelt differently
		slog.Debug("None of a user's groups is a configured one", "subject", session.Subject, "claim", p.settings.GroupsClaim,
			"groups", shorten(strings.Join(groups, ", ")), "claims", shorten(strings.Join(slices.Sorted(maps.Keys(claims)), ", ")))
		return session, errDenied
	}
	return session, nil
}

// addUserInfo adds what the ID token doesn't have.
func addUserInfo(ctx context.Context, found *oidc.Provider, token *oauth2.Token, subject string, claims map[string]any) error {
	info, err := found.UserInfo(ctx, oauth2.StaticTokenSource(token))
	if err != nil {
		return fmt.Errorf("read the user's details: %w", err)
	}
	if info.Subject != subject {
		return errors.New("the user's details belong to somebody else")
	}
	more := map[string]any{}
	if err = info.Claims(&more); err != nil {
		return fmt.Errorf("read the user's details: %w", err)
	}
	for name, value := range more {
		if _, exists := claims[name]; !exists {
			claims[name] = value
		}
	}
	return nil
}

func nameIn(claims map[string]any, subject string) string {
	for _, claim := range []string{"name", "preferred_username", "email"} {
		if name, ok := claims[claim].(string); ok && strings.TrimSpace(name) != "" {
			subject = strings.TrimSpace(name)
			break
		}
	}
	// PostgreSQL can't store the character zero
	runes := []rune(strings.ReplaceAll(strings.ToValidUTF8(subject, ""), "\x00", ""))
	return string(runes[:min(len(runes), longestName)])
}

// groupsIn returns the groups in a claim: a list, or a single one. The claim can be inside others, as Keycloak's
// realm_access.roles is, but a claim that has the whole name comes first, as Auth0's are web addresses.
func groupsIn(claims map[string]any, name string) []string {
	value, exists := claims[name]
	if outer, rest, nested := strings.Cut(name, "."); !exists && nested {
		if inner, ok := claims[outer].(map[string]any); ok {
			return groupsIn(inner, rest)
		}
	}
	switch value := value.(type) {
	case string:
		return []string{value}
	case []any:
		groups := []string{}
		for _, one := range value {
			if group, ok := one.(string); ok {
				groups = append(groups, group)
			}
		}
		return groups
	default:
		return nil
	}
}
