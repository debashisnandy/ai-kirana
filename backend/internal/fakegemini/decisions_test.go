package fakegemini

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"voice-book-keeper/backend/internal/decisions"
)

func decisionsReq() decisions.Request {
	return decisions.Request{Model: decisions.DefaultModel, Input: "[L0001/A/shopkeeper] [CUSTOMER_1] का 500 टाका बाकी",
		Questions: map[string]decisions.Question{
			"L0001": {Type: decisions.TypeChoice, Instructions: "business?", Criteria: map[string]string{"BUSINESS": "", "NOT_BUSINESS": ""}},
			"Q2":    {Type: decisions.TypeNoul, Instructions: "greeting?"},
		}}
}

func TestDecide_FixedLabelledAnswers_ThroughTheRealClient(t *testing.T) {
	srv := httptest.NewServer(New(Options{}))
	defer srv.Close()
	c := &decisions.Client{APIKey: "local", BaseURL: srv.URL, HTTP: srv.Client()}
	out, err := c.Decide(context.Background(), decisionsReq())
	if err != nil {
		t.Fatal(err)
	}
	if a := out.Answers["L0001"]; a.Choice != "BUSINESS" || a.Probabilities["NOT_BUSINESS"] > 0.051 {
		t.Fatalf("%+v", a)
	}
	if *out.Answers["Q2"].Noul != 0.5 {
		t.Fatal("noul")
	}
}

func TestDecide_InjectedFailures_AndKeyRequired(t *testing.T) {
	fs := New(Options{})
	srv := httptest.NewServer(fs)
	defer srv.Close()
	c := &decisions.Client{APIKey: "local", BaseURL: srv.URL, HTTP: srv.Client()}
	fs.Inject(Failure{Mode: Mode429, Count: 1, Model: decisions.DefaultModel})
	var se *decisions.StatusError
	if _, err := c.Decide(context.Background(), decisionsReq()); !errors.As(err, &se) || !se.Temporary() {
		t.Fatalf("429: %v", err)
	}
	fs.Inject(Failure{Mode: ModeBlocked, Count: 1})
	if _, err := c.Decide(context.Background(), decisionsReq()); !errors.Is(err, decisions.ErrBlocked) {
		t.Fatalf("blocked: %v", err)
	}
	resp, err := srv.Client().Post(srv.URL+"/v1beta/decisions", "application/json", nil)
	if err != nil || resp.StatusCode != 401 {
		t.Fatalf("no key: %v %v", resp.StatusCode, err)
	}
	if got := fs.Requests(); got[len(got)-1].Kind != "decide" {
		t.Fatalf("log %+v", got)
	}
}
