package pubsub

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFake_DeliversAtLeastOnce_RedeliversOnNack_DeadLettersAfterFiveAttempts(t *testing.T) {
	ctx := context.Background()
	f := NewFake()
	f.Subscribe("voice", "audio.uploaded", "dlq.voice", 5)
	f.Subscribe("dlq", "dlq.voice", "", 0)

	if _, err := f.Publish(ctx, "audio.uploaded", []byte(`{"chunk_id":"c1"}`), map[string]string{"k": "v"}); err != nil {
		t.Fatal(err)
	}
	for attempt := 1; attempt <= 5; attempt++ {
		msgs, _ := f.Pull(ctx, "voice", 10)
		if len(msgs) != 1 {
			t.Fatalf("attempt %d: got %d messages", attempt, len(msgs))
		}
		if msgs[0].DeliveryAttempt != attempt {
			t.Fatalf("delivery attempt %d, want %d", msgs[0].DeliveryAttempt, attempt)
		}
		if err := Nack(ctx, f, "voice", msgs[0].AckID); err != nil {
			t.Fatal(err)
		}
	}
	if n := f.Pending("voice"); n != 0 {
		t.Fatalf("source still holds %d messages after 5 attempts", n)
	}
	dl, _ := f.Pull(ctx, "dlq", 10)
	if len(dl) != 1 || string(dl[0].Data) != `{"chunk_id":"c1"}` {
		t.Fatalf("dead letter: %+v", dl)
	}
	if dl[0].Attributes["CloudPubSubDeadLetterSourceDeliveryCount"] != "5" || dl[0].Attributes["k"] != "v" {
		t.Fatalf("dead-letter attributes: %v", dl[0].Attributes)
	}
}

func TestFake_ExpiredLeaseIsRedelivered_AckStopsIt(t *testing.T) {
	ctx := context.Background()
	f := NewFake()
	f.Subscribe("s", "t", "", 0)
	f.Subscribe("s2", "t", "", 0) // fan-out: both get a copy
	f.Publish(ctx, "t", []byte("x"), nil)
	m, _ := f.Pull(ctx, "s", 1)
	if got, _ := f.Pull(ctx, "s", 1); len(got) != 0 {
		t.Fatal("leased message delivered twice before expiry")
	}
	f.Expire("s")
	again, _ := f.Pull(ctx, "s", 1)
	if len(again) != 1 || again[0].ID != m[0].ID || again[0].DeliveryAttempt != 2 {
		t.Fatalf("redelivery: %+v", again)
	}
	f.Ack(ctx, "s", again[0].AckID)
	f.Expire("s")
	if f.Pending("s") != 0 {
		t.Fatal("acked message came back")
	}
	if f.Pending("s2") != 1 {
		t.Fatal("fan-out copy missing")
	}
}

func TestReceive_AcksOnSuccess_NacksOnError_StopsWithContext(t *testing.T) {
	f := NewFake()
	f.Subscribe("s", "t", "dlq.s", 5)
	f.Subscribe("d", "dlq.s", "", 0)
	ctx, cancel := context.WithCancel(context.Background())
	f.Publish(ctx, "t", []byte("ok"), nil)
	f.Publish(ctx, "t", []byte("poison"), nil)
	calls := map[string]int{}
	err := Receive(ctx, f, "s", func(_ context.Context, m Message) error {
		calls[string(m.Data)]++
		if string(m.Data) == "poison" {
			return errors.New("bad")
		}
		return nil
	}, ReceiveOptions{Sleep: func(context.Context, time.Duration) error { cancel(); return context.Canceled }})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
	if calls["ok"] != 1 || calls["poison"] != 5 {
		t.Fatalf("calls %v", calls)
	}
	if f.Pending("d") != 1 || f.Pending("s") != 0 {
		t.Fatal("poison message not dead-lettered")
	}
}

func TestREST_PublishPullAckNack_WireFormat(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		seen = append(seen, r.URL.Path+" "+r.Header.Get("Authorization"))
		switch {
		case strings.HasSuffix(r.URL.Path, "/topics/audio.uploaded:publish"):
			var in struct {
				Messages []struct {
					Data       string            `json:"data"`
					Attributes map[string]string `json:"attributes"`
				} `json:"messages"`
			}
			json.Unmarshal(body, &in)
			d, _ := base64.StdEncoding.DecodeString(in.Messages[0].Data)
			if string(d) != "hello" || in.Messages[0].Attributes["a"] != "b" {
				t.Errorf("publish body %s", body)
			}
			io.WriteString(w, `{"messageIds":["42"]}`)
		case strings.HasSuffix(r.URL.Path, "/subscriptions/voice:pull"):
			if !strings.Contains(string(body), `"maxMessages":3`) {
				t.Errorf("pull body %s", body)
			}
			io.WriteString(w, `{"receivedMessages":[{"ackId":"A1","message":{"data":"`+base64.StdEncoding.EncodeToString([]byte("m"))+`","messageId":"7","publishTime":"2026-12-06T10:00:00Z"},"deliveryAttempt":2}]}`)
		case strings.HasSuffix(r.URL.Path, "/subscriptions/voice:acknowledge"):
			if string(body) != `{"ackIds":["A1"]}` {
				t.Errorf("ack body %s", body)
			}
			io.WriteString(w, `{}`)
		case strings.HasSuffix(r.URL.Path, "/subscriptions/voice:modifyAckDeadline"):
			if !strings.Contains(string(body), `"ackDeadlineSeconds":0`) {
				t.Errorf("nack body %s", body)
			}
			io.WriteString(w, `{}`)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	c := &REST{Project: "p", Endpoint: srv.URL, HTTP: srv.Client(), Tokens: staticTok("tok")}
	id, err := c.Publish(ctx, "audio.uploaded", []byte("hello"), map[string]string{"a": "b"})
	if err != nil || id != "42" {
		t.Fatalf("publish %q %v", id, err)
	}
	msgs, err := c.Pull(ctx, "voice", 3)
	if err != nil || len(msgs) != 1 || string(msgs[0].Data) != "m" || msgs[0].DeliveryAttempt != 2 || msgs[0].ID != "7" {
		t.Fatalf("pull %+v %v", msgs, err)
	}
	if err := c.Ack(ctx, "voice", "A1"); err != nil {
		t.Fatal(err)
	}
	if err := Nack(ctx, c, "voice", "A1"); err != nil {
		t.Fatal(err)
	}
	if seen[0] != "/v1/projects/p/topics/audio.uploaded:publish Bearer tok" {
		t.Fatalf("path/auth %q", seen[0])
	}
	if _, err := c.Pull(ctx, "missing", 1); err == nil {
		t.Fatal("404 accepted")
	} else {
		var se *StatusError
		if !errors.As(err, &se) || se.Temporary() {
			t.Fatalf("404 should be a permanent StatusError, got %v", err)
		}
	}
	if err := c.ModifyAckDeadline(ctx, "voice", 601, "A1"); err == nil {
		t.Fatal("deadline 601 accepted")
	}
}

func TestREST_EmulatorSendsNoToken_AndTemporaryErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("emulator call carried a token")
		}
		w.WriteHeader(503)
	}))
	defer srv.Close()
	c := &REST{Project: "p", Endpoint: srv.URL, HTTP: srv.Client()}
	_, err := c.Publish(context.Background(), "t", []byte("x"), nil)
	var se *StatusError
	if !errors.As(err, &se) || !se.Temporary() {
		t.Fatalf("want temporary StatusError, got %v", err)
	}
}

type staticTok string

func (s staticTok) Token(context.Context) (string, error) { return string(s), nil }
