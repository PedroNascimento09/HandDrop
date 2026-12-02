package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDropWriteCounterUnwrapsForResponseController(t *testing.T) {
	rec := httptest.NewRecorder()
	counter := &dropWriteCounter{ResponseWriter: rec}

	// The counter wraps the real writer for progress; wrapping must not hide
	// it from http.ResponseController.
	if counter.Unwrap() != http.ResponseWriter(rec) {
		t.Fatal("Unwrap does not return the wrapped writer")
	}
}
