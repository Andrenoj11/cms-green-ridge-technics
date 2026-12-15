package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gr-tech/grt-cms/internal/schema"
)

type apiError struct {
	Error  string        `json:"error"`
	Fields schema.Errors `json:"fields,omitempty"`
	Extra  any           `json:"usedBy,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, apiError{Error: msg})
}

func failFields(w http.ResponseWriter, fields schema.Errors) {
	writeJSON(w, http.StatusUnprocessableEntity, apiError{Error: "Ada isian yang perlu diperbaiki.", Fields: fields})
}

func internal(w http.ResponseWriter, r *http.Request, err error) {
	slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	fail(w, http.StatusInternalServerError, "Terjadi kesalahan di server. Coba lagi.")
}

const maxJSONBody = 4 << 20

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBody)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		var tooBig *http.MaxBytesError
		switch {
		case errors.As(err, &tooBig):
			fail(w, http.StatusRequestEntityTooLarge, "Data terlalu besar.")
		case errors.Is(err, io.EOF):
			fail(w, http.StatusBadRequest, "Body request kosong.")
		default:
			fail(w, http.StatusBadRequest, "Format JSON tidak valid.")
		}
		return false
	}
	return true
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(w, http.StatusNotFound, "Data tidak ditemukan.")
		return 0, false
	}
	return id, true
}
