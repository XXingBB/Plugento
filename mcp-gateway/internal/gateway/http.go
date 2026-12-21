package gateway

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
)

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"error": message})
}

func decodeBody(r *http.Request, out any) error {
	var err error
	if err2 := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(out); err2 != nil {
		err = err2
	}
	if err != nil {
		return err
	}
	return nil
}

func newID() string {
	buf := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return strconv.FormatInt(int64(len(buf)), 10)
	}
	return hex.EncodeToString(buf)
}
