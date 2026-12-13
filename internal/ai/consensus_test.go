package ai

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
)

// scriptedProvider answers with a fixed list of replies and records every prompt it gets.
// No test in this file calls a real provider.
type scriptedProvider struct {
	name    string
	replies []string
	err     error
	prompts []string
}

func (p *scriptedProvider) Ask(_ context.Context, prompt string) (string, error) {
	p.prompts = append(p.prompts, prompt)
	if p.err != nil {
		return "", p.err
	}
	if len(p.replies) == 0 {
		return "", errors.New("no scripted reply left")
	}
	reply := p.replies[0]
	p.replies = p.replies[1:]
	return reply, nil
}

func (p *scriptedProvider) Name() string { return p.name }

func newTestEngine(thinker, auditor LLMProvider) *ConsensusEngine {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewConsensusEngine(logger, thinker, auditor)
}

func TestApprovedOnTheFirstRound(t *testing.T) {
	thinker := &scriptedProvider{name: "thinker", replies: []string{"draft"}}
	auditor := &scriptedProvider{name: "auditor", replies: []string{"[APPROVED] final answer"}}

	got, err := newTestEngine(thinker, auditor).GenerateConsensus(context.Background(), "ctx", "goal")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "final answer" {
		t.Errorf("got %q, want %q", got, "final answer")
	}
	if len(thinker.prompts) != 1 || len(auditor.prompts) != 1 {
		t.Errorf("want one call each, got thinker=%d auditor=%d", len(thinker.prompts), len(auditor.prompts))
	}
}

func TestApprovalWithoutTextReturnsTheProposal(t *testing.T) {
	thinker := &scriptedProvider{name: "thinker", replies: []string{"draft"}}
	auditor := &scriptedProvider{name: "auditor", replies: []string{"[APPROVED]"}}

	got, err := newTestEngine(thinker, auditor).GenerateConsensus(context.Background(), "ctx", "goal")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "draft" {
		t.Errorf("got %q, want the thinker's proposal", got)
	}
}

func TestApprovalPrefixIgnoresCase(t *testing.T) {
	thinker := &scriptedProvider{name: "thinker", replies: []string{"draft"}}
	auditor := &scriptedProvider{name: "auditor", replies: []string{"  [approved] ok  "}}

	got, err := newTestEngine(thinker, auditor).GenerateConsensus(context.Background(), "ctx", "goal")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "ok" {
		t.Errorf("got %q, want %q", got, "ok")
	}
}

func TestRejectionFeedsTheNextRound(t *testing.T) {
	thinker := &scriptedProvider{name: "thinker", replies: []string{"first", "second"}}
	auditor := &scriptedProvider{name: "auditor", replies: []string{"[REJECTED] too vague", "[APPROVED] second"}}

	got, err := newTestEngine(thinker, auditor).GenerateConsensus(context.Background(), "ctx", "goal")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "second" {
		t.Errorf("got %q, want %q", got, "second")
	}
	if len(thinker.prompts) != 2 {
		t.Fatalf("want two thinker calls, got %d", len(thinker.prompts))
	}
	retry := thinker.prompts[1]
	if !strings.Contains(retry, "too vague") || !strings.Contains(retry, "first") {
		t.Error("the retry prompt should carry the previous proposal and the auditor's feedback")
	}
}

func TestReplyWithoutPrefixCountsAsRejection(t *testing.T) {
	thinker := &scriptedProvider{name: "thinker", replies: []string{"first", "second"}}
	auditor := &scriptedProvider{name: "auditor", replies: []string{"looks fine to me", "[APPROVED] done"}}

	got, err := newTestEngine(thinker, auditor).GenerateConsensus(context.Background(), "ctx", "goal")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "done" {
		t.Errorf("got %q, want %q", got, "done")
	}
	if len(thinker.prompts) != 2 || !strings.Contains(thinker.prompts[1], "looks fine to me") {
		t.Error("a reply without a prefix should be passed back to the thinker as feedback")
	}
}

func TestGivesUpAfterMaxIterations(t *testing.T) {
	thinker := &scriptedProvider{name: "thinker", replies: []string{"a", "b", "c", "d"}}
	auditor := &scriptedProvider{name: "auditor", replies: []string{"[REJECTED] too vague", "[REJECTED] too vague", "[REJECTED] too vague", "[APPROVED] late"}}

	got, err := newTestEngine(thinker, auditor).GenerateConsensus(context.Background(), "ctx", "goal")
	if !errors.Is(err, ErrNoConsensus) {
		t.Fatalf("got %q and %v, want ErrNoConsensus", got, err)
	}
	if !strings.Contains(err.Error(), "too vague") {
		t.Errorf("got %v, want it to carry the last feedback", err)
	}
	if len(thinker.prompts) != MaxIterations || len(auditor.prompts) != MaxIterations {
		t.Errorf("want %d rounds, got thinker=%d auditor=%d", MaxIterations, len(thinker.prompts), len(auditor.prompts))
	}
}

func TestThinkerErrorIsReturned(t *testing.T) {
	boom := errors.New("provider down")
	thinker := &scriptedProvider{name: "thinker", err: boom}
	auditor := &scriptedProvider{name: "auditor", replies: []string{"[APPROVED] x"}}

	_, err := newTestEngine(thinker, auditor).GenerateConsensus(context.Background(), "ctx", "goal")
	if !errors.Is(err, boom) {
		t.Errorf("got %v, want it to wrap %v", err, boom)
	}
	if len(auditor.prompts) != 0 {
		t.Error("the auditor should not be called when the thinker fails")
	}
}

func TestAuditorErrorIsReturned(t *testing.T) {
	boom := errors.New("provider down")
	thinker := &scriptedProvider{name: "thinker", replies: []string{"draft"}}
	auditor := &scriptedProvider{name: "auditor", err: boom}

	_, err := newTestEngine(thinker, auditor).GenerateConsensus(context.Background(), "ctx", "goal")
	if !errors.Is(err, boom) {
		t.Errorf("got %v, want it to wrap %v", err, boom)
	}
}
