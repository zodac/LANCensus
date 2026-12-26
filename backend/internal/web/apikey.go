package web

import (
	"net/http"

	"github.com/zodac/LANCensus/internal/auth"
)

type apiKey struct {
	Key string `json:"key"` // empty: none was made yet
}

func (a *API) getAPIKey(r *http.Request) (int, any, error) {
	key, err := a.Store.APIKey(r.Context())
	return http.StatusOK, apiKey{key}, err
}

// newAPIKey replaces the key. There is only one, so this is also how to end one that others have seen.
func (a *API) newAPIKey(r *http.Request) (int, any, error) {
	key := auth.NewAPIKey()
	if err := a.Store.SetAPIKey(r.Context(), key); err != nil {
		return 0, nil, err
	}
	logAction(r, "Made a new API key")
	return http.StatusOK, apiKey{key}, nil
}
