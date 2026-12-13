# ai-consensus-gateway

[![ci](https://github.com/Rodrick01/ai-consensus-gateway/actions/workflows/ci.yml/badge.svg)](https://github.com/Rodrick01/ai-consensus-gateway/actions/workflows/ci.yml)

A small REST gateway in Go. One LLM drafts an answer and a second one reviews it, for up to
three rounds.

Also in [Spanish](README.es.md) and, in a shorter version, in [Latvian](README.lv.md).

## How it works

1. `POST /api/v1/consensus` takes a context and an objective.
2. The "thinker" model writes a proposal.
3. The "auditor" model answers `[APPROVED]`, or `[REJECTED]` with feedback.
4. A rejected proposal goes back to the thinker with that feedback. After three rounds
   without approval the request fails. A reply with neither prefix counts as a rejection.

The providers are chosen per request: `gemini` (the default), `claude` or `gpt`.

## Run

```bash
export GEMINI_API_KEY="your-key"
export ANTHROPIC_API_KEY="your-key"
export OPENAI_API_KEY="your-key"
go run .
```

It listens on port 8080, or on `PORT` if it is set.

## API

- `GET /health`: liveness and readiness probe.
- `POST /api/v1/consensus`:

```json
{
  "context": "Raw data goes here",
  "objective": "What you want to achieve",
  "thinker": "claude",
  "auditor": "gemini"
}
```

The answer is `{"consensus_result": "..."}`, or `{"error": "..."}` with status 500.

## Tests

`go test ./...` covers the consensus loop with scripted providers: approval, rejection and
retry, giving up after three rounds, and provider errors. It also checks request validation
and the health endpoint. No test calls a real provider.

CI runs `gofmt`, `go vet`, `go build` and `go test` on every push.

## Limits

- No authentication and no rate limiting. Do not expose it as it is.
- The HTTP handler builds its providers from the environment, so the full request path is
  not tested end to end.
