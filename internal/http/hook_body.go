package http

import (
	"errors"
	"io"
	"net/http"

	"github.com/Notifuse/notifuse/pkg/logger"
)

// Reject a declared excess before allocating. Limit the stream as well
// because chunked requests have no declared length.
func receiveHook(w http.ResponseWriter, r *http.Request, budget int64) ([]byte, error) {
	if r.ContentLength > budget {
		return nil, &http.MaxBytesError{Limit: budget}
	}
	return io.ReadAll(http.MaxBytesReader(w, r.Body, budget))
}

func acceptHook(w http.ResponseWriter, r *http.Request, budget int64, log logger.Logger) ([]byte, bool) {
	body, err := receiveHook(w, r, budget)
	if err == nil {
		return body, true
	}
	var excess *http.MaxBytesError
	if errors.As(err, &excess) {
		WriteJSONError(w, "Webhook body exceeds size limit", http.StatusRequestEntityTooLarge)
	} else {
		log.WithField("error", err.Error()).Error("Failed to read webhook request body")
		WriteJSONError(w, "Failed to read request body", http.StatusBadRequest)
	}
	return nil, false
}
