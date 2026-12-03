package http

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
)

func decodePatch(
	w http.ResponseWriter,
	r *http.Request,
	maxBytes int64,
	allowedFields map[string]struct{},
	nullableFields map[string]struct{},
) (map[string]json.RawMessage, bool) {
	var patch map[string]json.RawMessage
	if err := decodeJSONLimit(w, r, &patch, maxBytes); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return nil, false
	}
	if len(patch) == 0 {
		writeError(w, http.StatusBadRequest, "patch must contain at least one field")
		return nil, false
	}

	for field, value := range patch {
		if _, ok := allowedFields[field]; !ok {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("unknown field: %s", field))
			return nil, false
		}
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			if _, ok := nullableFields[field]; !ok {
				writeError(w, http.StatusBadRequest, fmt.Sprintf("%s cannot be null", field))
				return nil, false
			}
		}
	}
	return patch, true
}

func mergePatch(current any, patch map[string]json.RawMessage) ([]byte, error) {
	currentJSON, err := json.Marshal(current)
	if err != nil {
		return nil, err
	}
	var merged map[string]json.RawMessage
	if err := json.Unmarshal(currentJSON, &merged); err != nil {
		return nil, err
	}
	for field, value := range patch {
		merged[field] = value
	}
	return json.Marshal(merged)
}
