package web

import (
	"net/http"

	"github.com/zodac/LANCensus/internal/auth"
)

// apiKeys has an empty text for a key that wasn't made.
type apiKeys struct {
	ReadOnly  string `json:"readOnly"`
	ReadWrite string `json:"readWrite"`
}

type apiKey struct {
	Key string `json:"key"`
}

func (a *API) getAPIKeys(r *http.Request) (int, any, error) {
	keys, err := a.Store.APIKeys(r.Context())
	return http.StatusOK, apiKeys{ReadOnly: keys[auth.ReadOnly], ReadWrite: keys[auth.ReadWrite]}, err
}

// newAPIKey makes the key with an access, or replaces it. There is only one of each, so this is also how to end one that others have seen.
func (a *API) newAPIKey(r *http.Request) (int, any, error) {
	access, err := accessIn(r)
	if err != nil {
		return 0, nil, err
	}
	key := auth.NewAPIKey()
	if err = a.Store.SetAPIKey(r.Context(), access, key); err != nil {
		return 0, nil, err
	}
	logAction(r, "Made a new API key", "access", access.Name())
	return http.StatusOK, apiKey{key}, nil
}

func (a *API) deleteAPIKey(r *http.Request) (int, any, error) {
	access, err := accessIn(r)
	if err != nil {
		return 0, nil, err
	}
	if err = a.Store.DeleteAPIKey(r.Context(), access); err != nil {
		return 0, nil, err
	}
	logAction(r, "Deleted an API key", "access", access.Name())
	return http.StatusNoContent, nil, nil
}

func accessIn(r *http.Request) (auth.Access, error) {
	access := auth.Access(r.PathValue("access"))
	if access != auth.ReadOnly && access != auth.ReadWrite {
		return "", problem{http.StatusNotFound, "an API key is either read-only (the viewer key) or read-write (the administrator key)"}
	}
	return access, nil
}
