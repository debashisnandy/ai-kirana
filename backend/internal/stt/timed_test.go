package stt

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"voice-book-keeper/backend/internal/config"
	"voice-book-keeper/backend/internal/gemini"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) Do(r *http.Request) (*http.Response, error) { return f(r) }

func TestTranscribeTimed_AssignsIDsAndKeepsP11Rules(t *testing.T) {
	if !strings.Contains(transcribeTimedSystem, "Devanagari") || !strings.Contains(transcribeTimedSystem, "start_sec") {
		t.Fatal("transcribeTimedSystem must retain P11 native-script rules and request start_sec")
	}

	reply, _ := json.Marshal(map[string]any{
		"candidates": []map[string]any{{
			"content": map[string]any{
				"parts": []map[string]any{{
					"text": `{"language":"hi-IN","lines":[
						{"speaker":"A","role":"SHOPKEEPER","text":"गुप्ता जी का 50 रुपये बाकी","start_sec":0.5,"end_sec":3.2,"overlap":false},
						{"speaker":"B","role":"CUSTOMER","text":"   ","start_sec":3.5,"end_sec":4.0,"overlap":false},
						{"speaker":"A","role":"SHOPKEEPER","text":"मिश्रा जी ने 100 रुपये दिए","start_sec":4.1,"end_sec":6.8,"overlap":false}
					]}`,
				}},
			},
		}},
	})

	cli := gemini.New(
		config.Gemini{Project: "local", Location: "asia-south1", Endpoint: "http://fake.local", AudioModel: "gemini-3.5-flash", StaticToken: "tok"},
		gemini.WithTokenSource(gemini.StaticToken("tok")),
		gemini.WithHTTP(roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewReader(reply)),
				Header:     http.Header{"Content-Type": []string{"application/json"}},
			}, nil
		})),
	)

	res, err := (Gemini{C: cli}).TranscribeTimed(context.Background(), []byte("wav-bytes"), "audio/wav", "hi-IN")
	if err != nil {
		t.Fatal(err)
	}
	if res.Language != "hi-IN" || len(res.Lines) != 2 {
		t.Fatalf("got lang=%q lines=%+v", res.Language, res.Lines)
	}
	if res.Lines[0].ID != "L0001" || res.Lines[0].StartSec != 0.5 || res.Lines[0].EndSec != 3.2 || res.Lines[0].Role != "shopkeeper" {
		t.Fatalf("line[0] = %+v", res.Lines[0])
	}
	if res.Lines[1].ID != "L0002" || res.Lines[1].StartSec != 4.1 {
		t.Fatalf("line[1] = %+v", res.Lines[1])
	}
}
