package fakegemini

import (
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"strings"

	"voice-book-keeper/backend/internal/decisions"
)

// decide is a stand-in for POST /v1beta/decisions (Gemini Decisions API, execution-plan P15).
//
// It is not a model. Every answer is fixed and labelled:
//   - choice → "BUSINESS" when that option exists (p 0.95), otherwise the first option in sorted
//     order (p 0.90); the remaining probability is split over the other options.
//   - noul   → 0.5.
//
// So, locally, nothing is ever removed as personal talk unless a test injects otherwise. Injected
// failures (model "gemini-decision-1") use the same queue as generateContent; ModeBlocked answers
// prompt_feedback.block_reason "safety". An x-goog-api-key header is required (the real API
// takes the key only in that header).
func (s *Server) decide(w http.ResponseWriter, r *http.Request) {
	const kind = "decide"
	if r.Method != http.MethodPost {
		s.record("", kind, 405)
		apiError(w, 405, "METHOD_NOT_ALLOWED", "POST only")
		return
	}
	if r.Header.Get("x-goog-api-key") == "" {
		s.record("", kind, 401)
		apiError(w, 401, "UNAUTHENTICATED", "missing x-goog-api-key")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if err != nil {
		apiError(w, 400, "INVALID_ARGUMENT", "unreadable body")
		return
	}
	var req decisions.Request
	if err := json.Unmarshal(raw, &req); err != nil {
		s.record("", kind, 400)
		apiError(w, 400, "INVALID_ARGUMENT", "invalid JSON")
		return
	}
	if err := decisions.Validate(req); err != nil {
		s.record(req.Model, kind, 400)
		apiError(w, 400, "INVALID_ARGUMENT", strings.TrimPrefix(err.Error(), decisions.ErrInvalidRequest.Error()+": "))
		return
	}
	if f := s.takeFailure(req.Model); f != nil {
		switch f.Mode {
		case ModeBlocked:
			s.record(req.Model, kind, 200)
			writeJSON(w, 200, map[string]any{"answers": map[string]any{}, "prompt_feedback": map[string]any{"block_reason": "safety"}})
			return
		case Mode429, Mode500, Mode503, Mode400:
			code := map[string]int{Mode429: 429, Mode500: 500, Mode503: 503, Mode400: 400}[f.Mode]
			s.record(req.Model, kind, code)
			apiError(w, code, http.StatusText(code), "injected failure")
			return
		}
	}
	answers := map[string]decisions.Answer{}
	for id, q := range req.Questions {
		answers[id] = fixedAnswer(q)
	}
	s.record(req.Model, kind, 200)
	writeJSON(w, 200, map[string]any{"answers": answers})
}

func fixedAnswer(q decisions.Question) decisions.Answer {
	if q.Type == decisions.TypeNoul {
		half := 0.5
		return decisions.Answer{Type: q.Type, Noul: &half, Confidence: 0.5}
	}
	opts := make([]string, 0, len(q.Criteria))
	for o := range q.Criteria {
		opts = append(opts, o)
	}
	sort.Strings(opts)
	pick, p := opts[0], 0.90
	if _, ok := q.Criteria["BUSINESS"]; ok {
		pick, p = "BUSINESS", 0.95
	}
	probs := map[string]float64{pick: p}
	for _, o := range opts {
		if o != pick {
			probs[o] = (1 - p) / float64(len(opts)-1)
		}
	}
	return decisions.Answer{Type: q.Type, Choice: pick, Confidence: p, Probabilities: probs}
}
