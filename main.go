// Command ai-consensus-gateway serves a REST API where one LLM drafts an answer and a
// second one reviews it.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Rodrick01/ai-consensus-gateway/internal/ai"
)

const (
	// defaultProvider is used for a role the request leaves empty.
	defaultProvider = "gemini"

	// maxRequestBody caps the size of a consensus request.
	maxRequestBody = 1 << 20

	// consensusTimeout bounds one request, all rounds included.
	consensusTimeout = 120 * time.Second
)

// ConsensusRequest is the body of POST /api/v1/consensus.
type ConsensusRequest struct {
	Context   string `json:"context"`
	Objective string `json:"objective"`
	Thinker   string `json:"thinker,omitempty"`
	Auditor   string `json:"auditor,omitempty"`
}

// ConsensusResponse is the answer of POST /api/v1/consensus.
type ConsensusResponse struct {
	ConsensusResult string `json:"consensus_result,omitempty"`
	Error           string `json:"error,omitempty"`
}

// gateway holds what the HTTP handlers need.
type gateway struct {
	logger    *slog.Logger
	providers map[string]ai.LLMProvider
}

// routes returns the HTTP handler of the gateway.
func (g *gateway) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", g.handleHealth)
	mux.HandleFunc("POST /api/v1/consensus", g.handleConsensus)
	return mux
}

// provider returns the provider registered under name, or the default one when name is
// empty.
func (g *gateway) provider(name string) (ai.LLMProvider, error) {
	if name == "" {
		name = defaultProvider
	}
	provider, ok := g.providers[name]
	if !ok {
		return nil, fmt.Errorf("unknown provider %q", name)
	}
	return provider, nil
}

func (g *gateway) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "UP", "service": "ai-consensus-gateway"})
}

func (g *gateway) handleConsensus(w http.ResponseWriter, r *http.Request) {
	var req ConsensusRequest
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}

	if req.Context == "" || req.Objective == "" {
		writeError(w, http.StatusBadRequest, "context and objective are required")
		return
	}

	thinker, err := g.provider(req.Thinker)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	auditor, err := g.provider(req.Auditor)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), consensusTimeout)
	defer cancel()

	result, err := ai.NewConsensusEngine(g.logger, thinker, auditor).GenerateConsensus(ctx, req.Context, req.Objective)
	switch {
	case errors.Is(err, ai.ErrNoConsensus):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	case err != nil:
		g.logger.ErrorContext(ctx, "consensus failed", slog.String("error", err.Error()))
		writeError(w, http.StatusBadGateway, err.Error())
	default:
		writeJSON(w, http.StatusOK, ConsensusResponse{ConsensusResult: result})
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, ConsensusResponse{Error: message})
}

// providersFromEnv builds the three providers from the environment.
func providersFromEnv() map[string]ai.LLMProvider {
	return map[string]ai.LLMProvider{
		"gemini": ai.NewGeminiProvider(os.Getenv("GEMINI_API_KEY"), os.Getenv("GEMINI_MODEL")),
		"claude": ai.NewClaudeProvider(os.Getenv("ANTHROPIC_MODEL")),
		"gpt":    ai.NewGPTProvider(os.Getenv("OPENAI_API_KEY"), os.Getenv("OPENAI_MODEL")),
	}
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	gw := &gateway{logger: logger, providers: providersFromEnv()}
	server := &http.Server{
		Addr:              ":" + port,
		Handler:           gw.routes(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		// A consensus can take several model calls: leave room for all of them.
		WriteTimeout: consensusTimeout + 10*time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serveErr := make(chan error, 1)
	go func() {
		logger.Info("listening", slog.String("addr", server.Addr))
		serveErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		logger.Error("server failed", slog.String("error", err.Error()))
		os.Exit(1)
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("shutdown failed", slog.String("error", err.Error()))
		os.Exit(1)
	}
	logger.Info("stopped")
}
