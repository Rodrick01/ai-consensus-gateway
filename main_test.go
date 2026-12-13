package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Rodrick01/ai-consensus-gateway/internal/ai"
)

// fakeProvider answers every prompt with the same reply or the same error.
type fakeProvider struct {
	name  string
	reply string
	err   error
	calls int
}

func (f *fakeProvider) Ask(context.Context, string) (string, error) {
	f.calls++
	return f.reply, f.err
}

func (f *fakeProvider) Name() string { return f.name }

func newTestHandler(providers map[string]ai.LLMProvider) http.Handler {
	gw := &gateway{
		logger:    slog.New(slog.NewTextHandler(io.Discard, nil)),
		providers: providers,
	}
	return gw.routes()
}

func postConsensus(t *testing.T, handler http.Handler, body string) (*httptest.ResponseRecorder, ConsensusResponse) {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/consensus", strings.NewReader(body))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	var decoded ConsensusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("the response is not JSON: %v (%q)", err, rec.Body.String())
	}
	return rec, decoded
}

func TestConsensusReturnsTheApprovedAnswer(t *testing.T) {
	handler := newTestHandler(map[string]ai.LLMProvider{
		"gemini": &fakeProvider{name: "gemini", reply: "42"},
		"claude": &fakeProvider{name: "claude", reply: "[APPROVED] 42"},
	})

	rec, got := postConsensus(t, handler, `{"context":"c","objective":"o","thinker":"gemini","auditor":"claude"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("got status %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	if got.ConsensusResult != "42" || got.Error != "" {
		t.Errorf("got %+v, want the approved answer and no error", got)
	}
	if contentType := rec.Header().Get("Content-Type"); contentType != "application/json" {
		t.Errorf("got Content-Type %q, want application/json", contentType)
	}
}

func TestEmptyRolesUseTheDefaultProvider(t *testing.T) {
	gemini := &fakeProvider{name: "gemini", reply: "[APPROVED] ok"}
	handler := newTestHandler(map[string]ai.LLMProvider{"gemini": gemini})

	rec, got := postConsensus(t, handler, `{"context":"c","objective":"o"}`)

	if rec.Code != http.StatusOK || got.ConsensusResult != "ok" {
		t.Fatalf("got status %d and %+v, want 200 and \"ok\"", rec.Code, got)
	}
	if gemini.calls != 2 {
		t.Errorf("the default provider was called %d times, want 2 (thinker and auditor)", gemini.calls)
	}
}

func TestBadRequests(t *testing.T) {
	handler := newTestHandler(map[string]ai.LLMProvider{
		"gemini": &fakeProvider{name: "gemini", reply: "[APPROVED] ok"},
	})

	tests := []struct {
		name      string
		body      string
		wantError string
	}{
		{"invalid JSON", `{"context":`, "invalid JSON"},
		{"missing objective", `{"context":"c"}`, "context and objective are required"},
		{"missing context", `{"objective":"o"}`, "context and objective are required"},
		{"unknown thinker", `{"context":"c","objective":"o","thinker":"nope"}`, `unknown provider "nope"`},
		{"unknown auditor", `{"context":"c","objective":"o","auditor":"nope"}`, `unknown provider "nope"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec, got := postConsensus(t, handler, tt.body)
			if rec.Code != http.StatusBadRequest {
				t.Errorf("got status %d, want 400", rec.Code)
			}
			if got.Error != tt.wantError {
				t.Errorf("got error %q, want %q", got.Error, tt.wantError)
			}
		})
	}
}

func TestNoConsensusIsUnprocessable(t *testing.T) {
	handler := newTestHandler(map[string]ai.LLMProvider{
		"gemini": &fakeProvider{name: "gemini", reply: "draft"},
		"claude": &fakeProvider{name: "claude", reply: "[REJECTED] not good enough"},
	})

	rec, got := postConsensus(t, handler, `{"context":"c","objective":"o","thinker":"gemini","auditor":"claude"}`)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("got status %d, want 422", rec.Code)
	}
	if !strings.Contains(got.Error, "no consensus") {
		t.Errorf("got error %q, want it to say there was no consensus", got.Error)
	}
}

func TestProviderFailureIsBadGateway(t *testing.T) {
	handler := newTestHandler(map[string]ai.LLMProvider{
		"gemini": &fakeProvider{name: "gemini", err: errors.New("provider down")},
	})

	rec, got := postConsensus(t, handler, `{"context":"c","objective":"o"}`)

	if rec.Code != http.StatusBadGateway {
		t.Errorf("got status %d, want 502", rec.Code)
	}
	if !strings.Contains(got.Error, "provider down") {
		t.Errorf("got error %q, want it to carry the provider's error", got.Error)
	}
}

func TestBodyTooLarge(t *testing.T) {
	handler := newTestHandler(map[string]ai.LLMProvider{
		"gemini": &fakeProvider{name: "gemini", reply: "[APPROVED] ok"},
	})
	body := `{"context":"` + strings.Repeat("a", maxRequestBody) + `","objective":"o"}`

	rec, _ := postConsensus(t, handler, body)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("got status %d, want 413", rec.Code)
	}
}

func TestConsensusRejectsOtherMethods(t *testing.T) {
	handler := newTestHandler(nil)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/consensus", nil))

	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("got status %d, want 405", rec.Code)
	}
}

func TestHealth(t *testing.T) {
	handler := newTestHandler(nil)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("got status %d, want 200", rec.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("the response is not JSON: %v", err)
	}
	if body["status"] != "UP" {
		t.Errorf("got status field %q, want UP", body["status"])
	}
}
