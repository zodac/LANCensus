package web

import (
	"bytes"
	_ "embed" // for the description
	"encoding/json"
	"net/http"
)

// description is the API in OpenAPI's format, written by hand. The tests compare it with the routes, and with what they ask and get.
//
//go:embed openapi.json
var description []byte

// noVersion is how the description has the version.
const noVersion = `"version": "0.0.0"`

// needsSession and needsNothing are how the description says whether requests need a login, unless one says otherwise itself.
const (
	needsSession = `"security": [{"session": []}]`
	needsNothing = `"security": []`
)

// describe answers with the description, for Swagger UI.
func (a *API) describe(*http.Request) (int, any, error) {
	version, err := json.Marshal(a.Version)
	if err != nil {
		return 0, nil, err
	}
	answer := bytes.Replace(description, []byte(noVersion), append([]byte(`"version": `), version...), 1)
	if a.Auth == nil {
		answer = bytes.Replace(answer, []byte(needsSession), []byte(needsNothing), 1)
	}
	return http.StatusOK, json.RawMessage(answer), nil
}
