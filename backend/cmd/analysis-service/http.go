package main

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"voice-book-keeper/backend/internal/llm"
)

var (
	idPattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$`)
	datePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

type chatRequest struct {
	ShopID   string `json:"shopId"`
	UserID   string `json:"userId"`
	Message  string `json:"message"`
	Language string `json:"language,omitempty"`
}

type chatResponse struct {
	Content  string       `json:"content"`
	Language string       `json:"language"`
	Sources  []llm.Source `json:"sources"`
}

type reportTextRequest struct {
	ShopID      string         `json:"shopId"`
	Period      string         `json:"period"`
	PeriodStart string         `json:"periodStart"`
	Language    string         `json:"language"`
	Numbers     map[string]any `json:"numbers"`
}

type reportTextResponse struct {
	Text  string `json:"text"`
	Model string `json:"model"`
}

// Handler serves public /health and /healthz probes plus token-protected /internal/v1/chat
// and /internal/v1/report-text.
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	health := func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
	}
	mux.HandleFunc("/health", health)
	mux.HandleFunc("/healthz", health)
	mux.HandleFunc("/internal/v1/chat", s.handleChat)
	mux.HandleFunc("/internal/v1/report-text", s.handleReportText)
	return mux
}

func (s *Service) checkInternalToken(r *http.Request) bool {
	if s.InternalToken == "" {
		return true
	}
	got := r.Header.Get("X-Internal-Token")
	return len(got) == len(s.InternalToken) && subtle.ConstantTimeCompare([]byte(got), []byte(s.InternalToken)) == 1
}

func (s *Service) handleChat(w http.ResponseWriter, r *http.Request) {
	if !s.checkInternalToken(r) {
		writeErr(w, http.StatusUnauthorized, "UNAUTHENTICATED", "invalid internal token")
		return
	}
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST required")
		return
	}
	var req chatRequest
	if err := decodeStrictJSON(r.Body, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "BAD_REQUEST", "invalid request body")
		return
	}
	if !idPattern.MatchString(req.ShopID) || !idPattern.MatchString(req.UserID) {
		writeErr(w, http.StatusBadRequest, "BAD_REQUEST", "invalid shopId or userId")
		return
	}
	msg := strings.TrimSpace(req.Message)
	if len(msg) == 0 || len(req.Message) > 2000 {
		writeErr(w, http.StatusBadRequest, "BAD_REQUEST", "message must be 1..2000 bytes")
		return
	}

	facts, shopLang, err := s.loadChatFacts(r.Context(), req.ShopID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "INTERNAL", "could not read shop data")
		return
	}

	lang := strings.TrimSpace(req.Language)
	if lang == "" {
		lang = detectQuestionLanguage(msg, shopLang)
	}

	// Refusal when there is no shop data: never guess or invent records (ADR-026).
	if len(facts) == 0 {
		writeJSON(w, http.StatusOK, chatResponse{
			Content:  noDataRefusal(lang),
			Language: lang,
			Sources:  []llm.Source{},
		})
		return
	}

	content, sources, err := s.Analyzer.ChatFacts(r.Context(), facts, msg, lang)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "UPSTREAM_ERROR", "assistant is not available right now")
		return
	}
	if sources == nil {
		sources = []llm.Source{}
	}
	writeJSON(w, http.StatusOK, chatResponse{
		Content:  content,
		Language: lang,
		Sources:  sources,
	})
}

func (s *Service) handleReportText(w http.ResponseWriter, r *http.Request) {
	if !s.checkInternalToken(r) {
		writeErr(w, http.StatusUnauthorized, "UNAUTHENTICATED", "invalid internal token")
		return
	}
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST required")
		return
	}
	var req reportTextRequest
	if err := decodeStrictJSON(r.Body, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "BAD_REQUEST", "invalid request body")
		return
	}
	if !idPattern.MatchString(req.ShopID) {
		writeErr(w, http.StatusBadRequest, "BAD_REQUEST", "invalid shopId")
		return
	}
	switch req.Period {
	case "DAY", "WEEK", "MONTH":
	default:
		writeErr(w, http.StatusBadRequest, "BAD_REQUEST", "period must be DAY, WEEK, or MONTH")
		return
	}
	if !datePattern.MatchString(req.PeriodStart) {
		writeErr(w, http.StatusBadRequest, "BAD_REQUEST", "periodStart must be YYYY-MM-DD")
		return
	}
	if _, err := time.Parse("2006-01-02", req.PeriodStart); err != nil {
		writeErr(w, http.StatusBadRequest, "BAD_REQUEST", "invalid periodStart date")
		return
	}
	if strings.TrimSpace(req.Language) == "" {
		writeErr(w, http.StatusBadRequest, "BAD_REQUEST", "language is required")
		return
	}
	if req.Numbers == nil {
		writeErr(w, http.StatusBadRequest, "BAD_REQUEST", "numbers is required")
		return
	}
	for _, v := range req.Numbers {
		switch v.(type) {
		case json.Number, string, float64, int, int64:
		default:
			writeErr(w, http.StatusBadRequest, "BAD_REQUEST", "numbers values must be number or string")
			return
		}
	}

	text, err := s.Analyzer.ReportText(r.Context(), req.Period, req.PeriodStart, req.Language, llm.Facts(req.Numbers))
	if err != nil {
		if errors.Is(err, llm.ErrUngrounded) {
			writeErr(w, http.StatusBadGateway, "UNGROUNDED_OUTPUT", "model returned ungrounded numbers")
			return
		}
		writeErr(w, http.StatusBadGateway, "UPSTREAM_ERROR", "report text generation failed")
		return
	}
	writeJSON(w, http.StatusOK, reportTextResponse{
		Text:  text,
		Model: s.modelName(),
	})
}

func decodeStrictJSON(body io.Reader, dst any) error {
	dec := json.NewDecoder(io.LimitReader(body, 1<<20))
	dec.DisallowUnknownFields()
	dec.UseNumber()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("trailing data")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"code": code, "message": message})
}

// detectQuestionLanguage chooses the reply language from the script of the owner's question,
// falling back to the shop's preferred language or "en-IN".
func detectQuestionLanguage(msg, fallback string) string {
	var hasLatin bool
	for _, r := range msg {
		switch {
		case r >= 0x0980 && r <= 0x09FF:
			return "bn-IN"
		case r >= 0x0900 && r <= 0x097F:
			return "hi-IN"
		case r >= 0x0B80 && r <= 0x0BFF:
			return "ta-IN"
		case r >= 0x0C00 && r <= 0x0C7F:
			return "te-IN"
		case r >= 0x0A80 && r <= 0x0AFF:
			return "gu-IN"
		case r >= 0x0C80 && r <= 0x0CFF:
			return "kn-IN"
		case r >= 0x0D00 && r <= 0x0D7F:
			return "ml-IN"
		case r >= 0x0A00 && r <= 0x0A7F:
			return "pa-IN"
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z'):
			hasLatin = true
		}
	}
	if hasLatin {
		return "en-IN"
	}
	if strings.TrimSpace(fallback) != "" {
		return strings.TrimSpace(fallback)
	}
	return "en-IN"
}

func noDataRefusal(lang string) string {
	l := strings.ToLower(strings.TrimSpace(lang))
	switch {
	case strings.HasPrefix(l, "bn"):
		return "এই দোকানের জন্য এখনো কোনো রেকর্ড নেই, তাই এখন উত্তর দেওয়া যাচ্ছে না।"
	case strings.HasPrefix(l, "hi"):
		return "इस दुकान के लिए अभी कोई रिकॉर्ड नहीं है, इसलिए इस सवाल का जवाब नहीं दिया जा सकता।"
	case strings.HasPrefix(l, "ta"):
		return "இந்த கடைக்கு இன்னும் எந்த பதிவும் இல்லை, எனவே இப்போது பதில் அளிக்க முடியாது."
	default:
		return "There are no recorded entries for this shop yet, so I cannot answer from shop data."
	}
}
