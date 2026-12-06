package decisions

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func labelRequest() Request {
	return Request{
		Model: DefaultModel,
		Input: "[L0001/A/shopkeeper] [CUSTOMER_1] का 500 टाका बाकी\n[L0002/B/customer] अच्छा, घर पे सब ठीक?",
		Questions: map[string]Question{
			"L0001": {Type: TypeChoice, Instructions: "Is line L0001 about the shop's business?",
				Criteria: map[string]string{"BUSINESS": "sale, credit, payment, stock or price", "NOT_BUSINESS": "personal talk"}},
			"L0002": {Type: TypeChoice, Instructions: "Is line L0002 about the shop's business?",
				Criteria: map[string]string{"BUSINESS": "sale, credit, payment, stock or price", "NOT_BUSINESS": "personal talk"}},
		},
	}
}

func TestClient_SendsDocumentedShape_AndReturnsAnswers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1beta/decisions" || r.Header.Get("x-goog-api-key") != "k" {
			t.Errorf("%s %s key %q", r.Method, r.URL.Path, r.Header.Get("x-goog-api-key"))
		}
		if r.URL.RawQuery != "" {
			t.Error("the key must not travel in the URL")
		}
		raw, _ := io.ReadAll(r.Body)
		var in map[string]any
		json.Unmarshal(raw, &in)
		q := in["questions"].(map[string]any)["L0001"].(map[string]any)
		if in["model"] != "gemini-decision-1" || q["type"] != "choice" || q["criteria"].(map[string]any)["BUSINESS"] == nil {
			t.Errorf("body %s", raw)
		}
		io.WriteString(w, `{"answers":{
		  "L0001":{"type":"choice","choice":"BUSINESS","confidence":0.97,"probabilities":{"BUSINESS":0.97,"NOT_BUSINESS":0.03}},
		  "L0002":{"type":"choice","choice":"NOT_BUSINESS","confidence":0.88,"probabilities":{"BUSINESS":0.12,"NOT_BUSINESS":0.88}}},
		  "usage":{"total_input_tokens":40}}`)
	}))
	defer srv.Close()
	c := &Client{APIKey: "k", BaseURL: srv.URL, HTTP: srv.Client()}
	out, err := c.Decide(context.Background(), labelRequest())
	if err != nil {
		t.Fatal(err)
	}
	if out.Answers["L0002"].Choice != "NOT_BUSINESS" || out.Answers["L0002"].Probabilities["NOT_BUSINESS"] != 0.88 {
		t.Fatalf("%+v", out.Answers)
	}
}

func TestClient_ErrorClasses(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
		check  func(error) bool
	}{
		"blocked":         {200, `{"answers":{},"prompt_feedback":{"block_reason":"safety"}}`, func(e error) bool { return errors.Is(e, ErrBlocked) }},
		"missing answer":  {200, `{"answers":{"L0001":{"type":"choice","choice":"BUSINESS","confidence":0.9}}}`, func(e error) bool { return errors.Is(e, ErrIncomplete) }},
		"unknown option":  {200, `{"answers":{"L0001":{"type":"choice","choice":"MAYBE","confidence":0.9},"L0002":{"type":"choice","choice":"BUSINESS","confidence":0.9}}}`, func(e error) bool { return errors.Is(e, ErrIncomplete) }},
		"bad probability": {200, `{"answers":{"L0001":{"type":"choice","choice":"BUSINESS","confidence":0.9,"probabilities":{"BUSINESS":1.4}},"L0002":{"type":"choice","choice":"BUSINESS","confidence":0.9}}}`, func(e error) bool { return errors.Is(e, ErrIncomplete) }},
		"rate limited":    {429, `{}`, func(e error) bool { var s *StatusError; return errors.As(e, &s) && s.Temporary() }},
		"bad key":         {403, `{}`, func(e error) bool { var s *StatusError; return errors.As(e, &s) && !s.Temporary() }},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tc.status)
			io.WriteString(w, tc.body)
		}))
		_, err := (&Client{APIKey: "k", BaseURL: srv.URL, HTTP: srv.Client()}).Decide(context.Background(), labelRequest())
		if !tc.check(err) {
			t.Errorf("%s: got %v", name, err)
		}
		srv.Close()
	}
}

func TestValidate_DocumentedLimits(t *testing.T) {
	one := func(mut func(*Request)) error {
		r := labelRequest()
		mut(&r)
		return Validate(r)
	}
	cases := map[string]func(*Request){
		"no model":    func(r *Request) { r.Model = "" },
		"empty input": func(r *Request) { r.Input = "  " },
		"no question": func(r *Request) { r.Questions = nil },
		"one option": func(r *Request) {
			r.Questions["L0001"] = Question{Type: TypeChoice, Instructions: "x", Criteria: map[string]string{"A": ""}}
		},
		"spaced option": func(r *Request) {
			r.Questions["L0001"] = Question{Type: TypeChoice, Instructions: "x", Criteria: map[string]string{"A ": "", "B": ""}}
		},
		"control id": func(r *Request) { r.Questions["L\x00"] = r.Questions["L0001"] },
		"no instructions": func(r *Request) {
			q := r.Questions["L0001"]
			q.Instructions = ""
			r.Questions["L0001"] = q
		},
		"score type unsupported": func(r *Request) { r.Questions["L0001"] = Question{Type: "score", Instructions: "x"} },
		"too many": func(r *Request) {
			for i := 0; i <= MaxQuestions; i++ {
				r.Questions[strings.Repeat("q", 1)+string(rune('a'+i%26))+strings.Repeat("x", i/26)] = r.Questions["L0001"]
			}
		},
	}
	for name, mut := range cases {
		if err := one(mut); !errors.Is(err, ErrInvalidRequest) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	if err := Validate(labelRequest()); err != nil {
		t.Fatal(err)
	}
	if _, err := (&Client{HTTP: http.DefaultClient}).Decide(context.Background(), labelRequest()); err == nil {
		t.Error("call without API key accepted")
	}
}

func TestFake_AnswersEveryQuestion(t *testing.T) {
	f := &Fake{Answer: func(_, id string, q Question) Answer {
		return Answer{Type: q.Type, Choice: "BUSINESS", Confidence: 0.9, Probabilities: map[string]float64{"BUSINESS": 0.9, "NOT_BUSINESS": 0.1}}
	}}
	out, err := f.Decide(context.Background(), labelRequest())
	if err != nil || len(out.Answers) != 2 || len(f.Calls) != 1 {
		t.Fatal(out, err)
	}
}
