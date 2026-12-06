package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
)

const maxJSONBytes = 1 << 20
const maxImageBytes = 64 << 20

func decodeJSON(w http.ResponseWriter, request *http.Request, destination any) bool {
	request.Body = http.MaxBytesReader(w, request.Body, maxJSONBytes)
	decoder := json.NewDecoder(request.Body)
	if err := decoder.Decode(destination); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": map[string]string{"message": "invalid JSON request body: " + err.Error()},
		})
		return false
	}
	return true
}

func readLimited(request *http.Request, limit int64) ([]byte, error) {
	return io.ReadAll(io.LimitReader(request.Body, limit+1))
}
