package ai

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
)

// MaxIterations is how many rounds the thinker and the auditor get to agree.
const MaxIterations = 3

// ErrNoConsensus is returned when the auditor has not approved a proposal after
// MaxIterations rounds.
var ErrNoConsensus = errors.New("no consensus")

const (
	approvedPrefix = "[APPROVED]"
	rejectedPrefix = "[REJECTED]"
)

// The prompts are written in Spanish on purpose: it is the language the gateway is used in.
const (
	thinkerPrompt = `Analiza el siguiente contexto y resuelve el objetivo solicitado. Devuelve ÚNICAMENTE la respuesta o el código final, sin explicaciones ni formato markdown a menos que se solicite en el objetivo.
Contexto:
%s

Objetivo:
%s`

	thinkerRetryPrompt = `Eres la IA principal (Thinker). Has propuesto una solución, pero la IA auditora la ha rechazado con el siguiente feedback.
Corrige tu propuesta según el feedback del auditor. Devuelve ÚNICAMENTE la respuesta o el código final corregido.

Contexto original:
%s

Objetivo original:
%s

Tu propuesta anterior:
%s

Feedback del auditor:
%s`

	auditorPrompt = `Actúa como un auditor experto y estricto. Revisa la siguiente propuesta para cumplir el objetivo dado en base al contexto.
Si la propuesta es correcta, cumple el objetivo y no tiene errores, responde ÚNICAMENTE comenzando con "[APPROVED]" seguido de la propuesta final.
Si la propuesta tiene errores, alucinaciones o rompe buenas prácticas, responde ÚNICAMENTE comenzando con "[REJECTED]" seguido de una breve explicación de qué está mal y cómo la IA principal debe corregirlo.

Contexto original:
%s

Objetivo original:
%s

Propuesta a auditar:
%s`
)

// ConsensusEngine runs the loop between a model that drafts and a model that reviews.
type ConsensusEngine struct {
	logger  *slog.Logger
	thinker LLMProvider
	auditor LLMProvider
}

// NewConsensusEngine returns an engine that drafts with thinker and reviews with auditor.
func NewConsensusEngine(logger *slog.Logger, thinker, auditor LLMProvider) *ConsensusEngine {
	return &ConsensusEngine{logger: logger, thinker: thinker, auditor: auditor}
}

// GenerateConsensus asks the thinker for a proposal and the auditor for a verdict. A
// rejected proposal goes back to the thinker with the auditor's feedback. It returns the
// approved answer, or an error that wraps ErrNoConsensus after MaxIterations rounds.
func (ce *ConsensusEngine) GenerateConsensus(ctx context.Context, contextData, objective string) (string, error) {
	logger := ce.logger.With(
		slog.String("thinker", ce.thinker.Name()),
		slog.String("auditor", ce.auditor.Name()),
	)

	var proposal, feedback string

	for round := 1; round <= MaxIterations; round++ {
		prompt := fmt.Sprintf(thinkerPrompt, contextData, objective)
		if round > 1 {
			prompt = fmt.Sprintf(thinkerRetryPrompt, contextData, objective, proposal, feedback)
		}

		var err error
		proposal, err = ce.thinker.Ask(ctx, prompt)
		if err != nil {
			return "", fmt.Errorf("thinker %s failed in round %d: %w", ce.thinker.Name(), round, err)
		}

		verdict, err := ce.auditor.Ask(ctx, fmt.Sprintf(auditorPrompt, contextData, objective, proposal))
		if err != nil {
			return "", fmt.Errorf("auditor %s failed in round %d: %w", ce.auditor.Name(), round, err)
		}
		verdict = strings.TrimSpace(verdict)

		if rest, ok := cutPrefixFold(verdict, approvedPrefix); ok {
			logger.InfoContext(ctx, "proposal approved", slog.Int("round", round))
			// The auditor may answer with the prefix alone: the proposal is then the answer.
			if rest == "" {
				return proposal, nil
			}
			return rest, nil
		}

		if rest, ok := cutPrefixFold(verdict, rejectedPrefix); ok {
			feedback = rest
		} else {
			// A verdict with neither prefix is treated as a rejection and passed back whole.
			feedback = verdict
		}
		logger.WarnContext(ctx, "proposal rejected", slog.Int("round", round))
	}

	return "", fmt.Errorf("%w between %s and %s after %d rounds; last feedback: %s",
		ErrNoConsensus, ce.thinker.Name(), ce.auditor.Name(), MaxIterations, feedback)
}

// cutPrefixFold reports whether s starts with prefix, ignoring case, and returns the
// trimmed rest.
func cutPrefixFold(s, prefix string) (string, bool) {
	if len(s) < len(prefix) || !strings.EqualFold(s[:len(prefix)], prefix) {
		return "", false
	}
	return strings.TrimSpace(s[len(prefix):]), true
}
