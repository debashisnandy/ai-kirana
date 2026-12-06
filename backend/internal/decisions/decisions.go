// Package decisions is a client for the Gemini Decisions API (model gemini-decision-1).
//
// Responsibility: send one shared input with up to MaxQuestions closed questions and return the
// calibrated answers. Wire shape from the official reference, checked on 6 Dec 2026
// (aistudio.google.com/api-reference/decisions/create-decision):
//
//	POST https://generativelanguage.googleapis.com/v1beta/decisions, header x-goog-api-key
//	{"model", "input": string, "questions": {<id>: {"type": "choice"|"noul", "instructions", "criteria"}}}
//	→ {"answers": {<id>: {"type", "choice", "noul", "confidence", "probabilities"}}, "prompt_feedback": {"block_reason"}}
//
// It must never receive unmasked text: transcript-service masks names, phone numbers and e-mails
// before calling Decide (ADR-005 exception; the API runs outside Mumbai). This package cannot
// check that, so it never logs the input or the answers either. The labelling policy (threshold,
// fallback) lives in transcript-service (P18), not here.
package decisions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode"
)

// Doer sends an HTTP request. *http.Client satisfies it.
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// Limits from the API reference.
const (
	MaxQuestions   = 1000
	MinChoices     = 2
	MaxChoices     = 255
	DefaultModel   = "gemini-decision-1"
	DefaultBaseURL = "https://generativelanguage.googleapis.com"
)

// Question types.
const (
	TypeChoice = "choice"
	TypeNoul   = "noul" // yes/no; the answer's Noul is the calibrated P(true)
)

// Question is one closed question about the shared input.
type Question struct {
	Type         string `json:"type"`
	Instructions string `json:"instructions"`
	// Criteria: for "choice", option ID → description (2–255 options). For "noul", optional
	// {"true_description": …, "false_description": …}.
	Criteria map[string]string `json:"criteria,omitempty"`
}

// Request is one call.
type Request struct {
	Model     string              `json:"model"`
	Input     string              `json:"input"`
	Questions map[string]Question `json:"questions"`
}

// Answer is the API's answer to one question.
type Answer struct {
	Type          string             `json:"type"`
	Choice        string             `json:"choice,omitempty"`
	Noul          *float64           `json:"noul,omitempty"`
	Confidence    float64            `json:"confidence"`
	Probabilities map[string]float64 `json:"probabilities,omitempty"`
}

// Response holds the answers keyed by question ID.
type Response struct {
	Answers        map[string]Answer `json:"answers"`
	PromptFeedback *struct {
		BlockReason string `json:"block_reason"`
	} `json:"prompt_feedback,omitempty"`
}

// Decider is what transcript-service depends on. *Client and Fake implement it.
type Decider interface {
	Decide(ctx context.Context, r Request) (Response, error)
}

// Errors.
var (
	ErrInvalidRequest = errors.New("decisions: invalid request")
	// ErrBlocked: the input policy blocked the prompt and nothing was evaluated. Not temporary.
	ErrBlocked = errors.New("decisions: prompt blocked")
	// ErrIncomplete: the answer set does not match the questions.
	ErrIncomplete = errors.New("decisions: answers do not match questions")
)

// StatusError is a non-200 answer. Temporary is true for 408, 429 and 5xx.
type StatusError struct{ Code int }

func (e *StatusError) Error() string   { return fmt.Sprintf("decisions: status %d", e.Code) }
func (e *StatusError) Temporary() bool { return e.Code == 408 || e.Code == 429 || e.Code >= 500 }

// Client calls the Decisions API with an API key (Secret Manager gemini-decisions-api-key, read
// only by transcript-service).
type Client struct {
	APIKey  string
	BaseURL string // default DefaultBaseURL; the fake-gemini URL locally
	HTTP    Doer
}

// Validate checks r against the API's documented limits.
func Validate(r Request) error {
	bad := func(f string, a ...any) error { return fmt.Errorf("%w: %s", ErrInvalidRequest, fmt.Sprintf(f, a...)) }
	if r.Model == "" {
		return bad("model is empty")
	}
	if strings.TrimSpace(r.Input) == "" {
		return bad("input is empty")
	}
	if len(r.Questions) == 0 || len(r.Questions) > MaxQuestions {
		return bad("%d questions, want 1–%d", len(r.Questions), MaxQuestions)
	}
	for id, q := range r.Questions {
		if !cleanID(id) {
			return bad("question id %q", id)
		}
		if strings.TrimSpace(q.Instructions) == "" {
			return bad("question %s has no instructions", id)
		}
		switch q.Type {
		case TypeChoice:
			if len(q.Criteria) < MinChoices || len(q.Criteria) > MaxChoices {
				return bad("question %s has %d options, want %d–%d", id, len(q.Criteria), MinChoices, MaxChoices)
			}
			for opt := range q.Criteria {
				if !cleanID(opt) {
					return bad("question %s option %q", id, opt)
				}
			}
		case TypeNoul:
			for k := range q.Criteria {
				if k != "true_description" && k != "false_description" {
					return bad("question %s: noul criteria key %q", id, k)
				}
			}
		default:
			return bad("question %s type %q", id, q.Type)
		}
	}
	return nil
}

// cleanID: non-empty, no control characters, no leading or trailing space (API rule).
func cleanID(s string) bool {
	if s == "" || strings.TrimSpace(s) != s {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// Decide sends r and returns answers for exactly the questions asked.
func (c *Client) Decide(ctx context.Context, r Request) (Response, error) {
	if err := Validate(r); err != nil {
		return Response{}, err
	}
	if c.APIKey == "" {
		return Response{}, errors.New("decisions: no API key")
	}
	body, err := json.Marshal(r)
	if err != nil {
		return Response{}, err
	}
	base := c.BaseURL
	if base == "" {
		base = DefaultBaseURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+"/v1beta/decisions", bytes.NewReader(body))
	if err != nil {
		return Response{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", c.APIKey)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return Response{}, fmt.Errorf("decisions: transport: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return Response{}, fmt.Errorf("decisions: read: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return Response{}, &StatusError{Code: resp.StatusCode}
	}
	var out Response
	if err := json.Unmarshal(raw, &out); err != nil {
		return Response{}, fmt.Errorf("decisions: decode: %w", err)
	}
	if out.PromptFeedback != nil && out.PromptFeedback.BlockReason != "" {
		return Response{}, fmt.Errorf("%w: %s", ErrBlocked, out.PromptFeedback.BlockReason)
	}
	if err := checkAnswers(r, out); err != nil {
		return Response{}, err
	}
	return out, nil
}

// checkAnswers requires one answer per question, of the asked type, with a known option and
// probabilities in [0, 1].
func checkAnswers(r Request, out Response) error {
	if len(out.Answers) != len(r.Questions) {
		return fmt.Errorf("%w: %d answers for %d questions", ErrIncomplete, len(out.Answers), len(r.Questions))
	}
	for id, q := range r.Questions {
		a, ok := out.Answers[id]
		if !ok {
			return fmt.Errorf("%w: no answer for %s", ErrIncomplete, id)
		}
		if a.Type != q.Type || a.Confidence < 0 || a.Confidence > 1 {
			return fmt.Errorf("%w: answer %s", ErrIncomplete, id)
		}
		if q.Type == TypeChoice {
			if _, known := q.Criteria[a.Choice]; !known {
				return fmt.Errorf("%w: answer %s chose an unknown option", ErrIncomplete, id)
			}
			for opt, p := range a.Probabilities {
				if _, known := q.Criteria[opt]; !known || p < 0 || p > 1 {
					return fmt.Errorf("%w: answer %s probabilities", ErrIncomplete, id)
				}
			}
		}
		if q.Type == TypeNoul && (a.Noul == nil || *a.Noul < 0 || *a.Noul > 1) {
			return fmt.Errorf("%w: answer %s noul", ErrIncomplete, id)
		}
	}
	return nil
}

// Fake answers in-process for unit tests: Answer decides each question.
type Fake struct {
	Answer func(input, id string, q Question) Answer
	Err    error
	Calls  []Request
}

// Decide records the call and answers every question with f.Answer.
func (f *Fake) Decide(_ context.Context, r Request) (Response, error) {
	if err := Validate(r); err != nil {
		return Response{}, err
	}
	f.Calls = append(f.Calls, r)
	if f.Err != nil {
		return Response{}, f.Err
	}
	out := Response{Answers: map[string]Answer{}}
	for id, q := range r.Questions {
		out.Answers[id] = f.Answer(r.Input, id, q)
	}
	return out, checkAnswers(r, out)
}
