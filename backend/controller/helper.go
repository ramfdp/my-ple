package controller

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
)

func parseIfMatch(r *http.Request, bitSize int) (int64, int) {
	tags := r.Header.Values("If-Match")
	if len(tags) == 0 {
		return 0, http.StatusPreconditionRequired
	}
	tag := tags[0]
	if len(tags) != 1 || len(tag) < 3 || tag[0] != '"' || tag[len(tag)-1] != '"' {
		return 0, http.StatusBadRequest
	}
	rev, err := strconv.ParseInt(tag[1:len(tag)-1], 10, bitSize)
	if err != nil || rev <= 0 || tag != strconv.Quote(strconv.FormatInt(rev, 10)) {
		return 0, http.StatusBadRequest
	}
	return rev, 0
}

func parsePageParams(r *http.Request) (limit, offset int, ok bool) {
	q := r.URL.Query()
	if raw := q.Get("limit"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 1000 {
			return 0, 0, false
		}
		limit = v
	}
	if raw := q.Get("offset"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 || v > 1_000_000 {
			return 0, 0, false
		}
		offset = v
	}
	return limit, offset, true
}

func DecodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 16_384)
	if err := json.NewDecoder(r.Body).Decode(target); err != nil {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON tidak valid."})
		return false
	}
	return true
}

func DecodeStrictJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	return decodeStrictJSONLimit(w, r, target, 16_384)
}
func decodeStrictJSONLimit(w http.ResponseWriter, r *http.Request, target any, limit int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON berisi field yang tidak diizinkan."})
		return false
	}
	return true
}

func WriteJSON(w http.ResponseWriter, status int, body any) {
	// Keep existing errors/codes for clients, with an additive catalog identifier.
	switch value := body.(type) {
	case map[string]string:
		if message := value["error"]; message != "" {
			value["messageCode"] = fmt.Sprintf("ui_%x", sha256.Sum256([]byte(message)))
		}
	case map[string]any:
		if message, ok := value["error"].(string); ok {
			value["messageCode"] = fmt.Sprintf("ui_%x", sha256.Sum256([]byte(message)))
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
