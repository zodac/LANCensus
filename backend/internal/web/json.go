package web

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"strings"

	"github.com/zodac/LANCensus/internal/store"
	"github.com/zodac/LANCensus/internal/untrusted"
)

const (
	largestBody = 64 << 10
	shortAnswer = 1 << 10 // too little to be worth compressing
)

// writeJSON is the way out of all text that the API answers with, so it makes that readable. A backup leaves by itself, exactly as it is stored.
// It compresses all but short answers, as the list of devices is long and repeats itself.
func writeJSON(w http.ResponseWriter, r *http.Request, status int, content any) {
	w.Header().Set("Cache-Control", "no-store")
	if content == nil {
		w.WriteHeader(status)
		return
	}
	var body bytes.Buffer
	if err := json.NewEncoder(&body).Encode(content); err != nil {
		slog.Error("An answer couldn't be written", "path", r.URL.Path, "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	body = *bytes.NewBuffer(readableJSON(body.Bytes()))
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Vary", "Accept-Encoding")
	var err error
	if body.Len() < shortAnswer || !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.WriteHeader(status)
		_, err = body.WriteTo(w)
	} else {
		w.Header().Set("Content-Encoding", "gzip")
		w.WriteHeader(status)
		packed, _ := gzip.NewWriterLevel(w, gzip.BestSpeed) // an error only for a level that doesn't exist
		_, err = body.WriteTo(packed)
		err = errors.Join(err, packed.Close())
	}
	if err != nil {
		slog.Debug("An answer wasn't fully sent", "error", err)
	}
}

// readableJSON makes every text in a JSON document readable, whatever field it is in.
func readableJSON(document []byte) []byte {
	readable := make([]byte, 0, len(document))
	for {
		start := bytes.IndexByte(document, '"')
		if start < 0 {
			return append(readable, document...)
		}
		readable = append(readable, document[:start]...)
		end := start + 1
		for document[end] != '"' { // the encoder ends every text
			if document[end] == '\\' {
				end++
			}
			end++
		}
		readable = append(readable, readableLiteral(document[start:end+1])...)
		document = document[end+1:]
	}
}

func readableLiteral(literal []byte) []byte {
	if isPlainLiteral(literal) {
		return literal
	}
	var before string
	if json.Unmarshal(literal, &before) != nil {
		return literal
	}
	after := untrusted.Readable(before)
	if after == before {
		return literal
	}
	changed, err := json.Marshal(after)
	if err != nil {
		return literal
	}
	return changed
}

// isPlainLiteral tells whether a text is ordinary ASCII without any escapes, which is readable already. Nearly every text is, and decoding each
// would take most of the time of a long answer.
func isPlainLiteral(literal []byte) bool {
	return !bytes.ContainsFunc(literal, func(r rune) bool { return r < ' ' || r > '~' || r == '\\' })
}

// writeError answers with what went wrong.
func writeError(w http.ResponseWriter, r *http.Request, err error) {
	status, text := explain(r, err)
	writeJSON(w, r, status, map[string]string{"error": text})
}

// explain returns a status and what a user can act on, and logs the rest.
func explain(r *http.Request, err error) (int, string) {
	status, text := http.StatusInternalServerError, "something went wrong: see the app's log"
	if p, ok := errors.AsType[problem](err); ok {
		status, text = p.status, p.text
	} else if invalid, ok := errors.AsType[store.InvalidError](err); ok {
		status, text = http.StatusBadRequest, invalid.Error()
	} else if conflict, ok := errors.AsType[store.ConflictError](err); ok {
		status, text = http.StatusConflict, conflict.Error()
	} else if errors.Is(err, store.ErrNotFound) {
		status, text = http.StatusNotFound, "not found"
	} else if r.Context().Err() == nil {
		slog.Error("A request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	}
	if status == http.StatusForbidden { // not higher, as anybody can cause these
		slog.Debug("A request was refused", "method", r.Method, "path", r.URL.Path, "host", r.Host, "from", r.RemoteAddr, "reason", text)
	}
	return status, text
}

// readJSON reads a request's body strictly: a misspelt field is an error, not silently nothing.
func readJSON(r *http.Request, into any) error {
	content, err := readBody(r, largestBody)
	if err != nil {
		return err
	}
	return parseJSON(content, into)
}

func readBody(r *http.Request, largest int64) ([]byte, error) {
	if kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || kind != "application/json" {
		return nil, problem{http.StatusUnsupportedMediaType, "send the request as application/json"}
	}
	content, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, largest))
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		return nil, problem{http.StatusRequestEntityTooLarge, "the request is too large"}
	}
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return nil, problem{http.StatusRequestTimeout, "the request took too long to arrive"}
	}
	if err != nil {
		return nil, problem{http.StatusBadRequest, "the request can't be read: " + err.Error()}
	}
	return content, nil
}

func parseJSON(content []byte, into any) error {
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		return problem{http.StatusBadRequest, "the request can't be read: " + err.Error()}
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return problem{http.StatusBadRequest, "the request holds more than one value"}
	}
	return nil
}
