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

| Variable | Default | What it sets |
|---|---|---|
| `PORT` | `8080` | The port the gateway listens on |
| `GEMINI_API_KEY` | | The key for `gemini` |
| `GEMINI_MODEL` | `gemini-4-hydrogen` | The Gemini model |
| `ANTHROPIC_API_KEY` | | The key for `claude` |
| `ANTHROPIC_MODEL` | `claude-opus-5-5` | The Claude model |
| `OPENAI_API_KEY` | | The key for `gpt` |
| `OPENAI_MODEL` | `gpt-6-luna` | The OpenAI model |

The default models were current in December 2026. Providers retire models, so check their
model pages before relying on a default.

Claude is called through the official Go SDK, Gemini and OpenAI over REST. When Claude
declines a request for policy reasons, the API may serve it with another model inside the
same call (server-side fallbacks). A refusal that still comes back is an error.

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

| Status | Meaning | Body |
|---|---|---|
| 200 | The auditor approved an answer | `{"consensus_result": "..."}` |
| 400 | Invalid JSON, a missing field or an unknown provider | `{"error": "..."}` |
| 413 | The body is larger than 1 MiB | `{"error": "..."}` |
| 422 | No approval after three rounds | `{"error": "..."}` |
| 502 | A provider failed | `{"error": "..."}` |

## Tests

`go test ./...` covers:

- The consensus loop: approval, rejection and retry, giving up after three rounds, and
  provider errors.
- The HTTP API, from the request to the status code, with scripted providers.
- Each provider against a local HTTP server: the request it sends, the answer it reads
  and the errors it reports.

No test calls a real provider. CI runs `gofmt`, `go vet`, `go build` and `go test` on every
push.

## Limits

- No authentication and no rate limiting. Do not expose it as it is.
- The providers have not been exercised against the real APIs from this repo's CI: the
  tests use local servers.

## License

MIT. See [LICENSE](LICENSE).
