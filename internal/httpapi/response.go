package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
)

func decode(r *http.Request, v any) error {
	defer r.Body.Close()
	return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(v)
}
func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, e error) {
	log.Printf("api error: %v", e)
	write(w, status, map[string]string{"error": e.Error()})
}
func method(w http.ResponseWriter) {
	w.Header().Set("Allow", "GET, POST, DELETE")
	fail(w, 405, errors.New("method not allowed"))
}
