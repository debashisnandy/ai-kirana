//go:build integration

package pubsub

// Runs the REST client against the Pub/Sub emulator (PUBSUB_EMULATOR_HOST, e.g. pubsub:8085).
// The emulator has no dead-letter policy, so dead-lettering is covered by the fake's unit test.

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"
)

func TestIntegration_Emulator_PublishPullNackAck(t *testing.T) {
	host := os.Getenv("PUBSUB_EMULATOR_HOST")
	if host == "" {
		t.Skip("PUBSUB_EMULATOR_HOST not set")
	}
	base := "http://" + host
	topic, sub := fmt.Sprintf("it-%d", time.Now().UnixNano()), fmt.Sprintf("it-sub-%d", time.Now().UnixNano())
	put := func(path, body string) {
		req, _ := http.NewRequest(http.MethodPut, base+path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil || resp.StatusCode != 200 {
			t.Fatalf("PUT %s: %v %v", path, resp, err)
		}
		resp.Body.Close()
	}
	put("/v1/projects/local-demo/topics/"+topic, `{}`)
	put("/v1/projects/local-demo/subscriptions/"+sub, `{"topic":"projects/local-demo/topics/`+topic+`","ackDeadlineSeconds":10}`)

	ctx := context.Background()
	c := &REST{Project: "local-demo", Endpoint: base, HTTP: http.DefaultClient}
	if _, err := c.Publish(ctx, topic, []byte(`{"chunk_id":"c1"}`), map[string]string{"k": "v"}); err != nil {
		t.Fatal(err)
	}
	pull := func() []Message {
		for i := 0; i < 20; i++ {
			m, err := c.Pull(ctx, sub, 5)
			if err != nil {
				t.Fatal(err)
			}
			if len(m) > 0 {
				return m
			}
			time.Sleep(200 * time.Millisecond)
		}
		return nil
	}
	first := pull()
	if len(first) != 1 || string(first[0].Data) != `{"chunk_id":"c1"}` || first[0].Attributes["k"] != "v" {
		t.Fatalf("first pull %+v", first)
	}
	if err := Nack(ctx, c, sub, first[0].AckID); err != nil {
		t.Fatal(err)
	}
	again := pull()
	if len(again) != 1 || again[0].ID != first[0].ID {
		t.Fatalf("redelivery %+v", again)
	}
	if err := c.Ack(ctx, sub, again[0].AckID); err != nil {
		t.Fatal(err)
	}
	// An empty pull long-polls on the emulator; a short deadline ending it means "nothing came".
	short, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if m, err := c.Pull(short, sub, 5); len(m) != 0 {
		t.Fatalf("acked message came back: %+v %v", m, err)
	}
}
