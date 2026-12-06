// Package pubsub is a small Pub/Sub client over the REST API, plus an in-memory fake.
//
// Responsibility: publish, pull, acknowledge and change ack deadlines (nack = deadline 0), and
// Receive, the consumer loop every service uses. The REST client also talks to the Pub/Sub
// emulator (Endpoint = "http://host:port", no token).
//
// It never decodes or logs message data: callers pass bytes from internal/events, which hold IDs
// only. It never retries a publish by itself beyond what the caller asks: Pub/Sub delivery is
// at-least-once, so consumers stay idempotent (processed_messages, ADR-016).
package pubsub

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Doer sends an HTTP request. *http.Client satisfies it.
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// TokenSource returns an OAuth access token. gemini.MetadataTokenSource (through its cache)
// satisfies it. Nil means no Authorization header (the emulator).
type TokenSource interface {
	Token(ctx context.Context) (string, error)
}

// Message is one received message.
type Message struct {
	AckID           string
	ID              string
	Data            []byte
	Attributes      map[string]string
	PublishTime     time.Time
	DeliveryAttempt int
}

// Client is what services depend on. *REST and *Fake implement it.
type Client interface {
	Publish(ctx context.Context, topic string, data []byte, attrs map[string]string) (string, error)
	Pull(ctx context.Context, subscription string, max int) ([]Message, error)
	Ack(ctx context.Context, subscription string, ackIDs ...string) error
	ModifyAckDeadline(ctx context.Context, subscription string, seconds int, ackIDs ...string) error
}

// Nack asks for redelivery now (ack deadline 0). After MaxDeliveryAttempts Pub/Sub moves the
// message to the subscription's dead-letter topic.
func Nack(ctx context.Context, c Client, subscription string, ackIDs ...string) error {
	return c.ModifyAckDeadline(ctx, subscription, 0, ackIDs...)
}

// StatusError is a non-2xx answer from Pub/Sub. Temporary reports whether a retry may help.
type StatusError struct {
	Code int
	Op   string
}

func (e *StatusError) Error() string { return fmt.Sprintf("pubsub: %s: status %d", e.Op, e.Code) }

// Temporary is true for 408, 429 and 5xx.
func (e *StatusError) Temporary() bool {
	return e.Code == 408 || e.Code == 429 || e.Code >= 500
}

// REST is the Pub/Sub REST client.
type REST struct {
	Project  string
	Endpoint string // default https://pubsub.googleapis.com
	HTTP     Doer
	Tokens   TokenSource // nil for the emulator
}

// DefaultEndpoint is the production Pub/Sub API.
const DefaultEndpoint = "https://pubsub.googleapis.com"

func (c *REST) base() string {
	if c.Endpoint == "" {
		return DefaultEndpoint
	}
	return strings.TrimRight(c.Endpoint, "/")
}

func (c *REST) path(kind, name, verb string) string {
	return fmt.Sprintf("%s/v1/projects/%s/%s/%s:%s", c.base(), url.PathEscape(c.Project), kind, url.PathEscape(name), verb)
}

func (c *REST) call(ctx context.Context, op, u string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Tokens != nil {
		tok, err := c.Tokens.Token(ctx)
		if err != nil {
			return fmt.Errorf("pubsub: token: %w", err)
		}
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("pubsub: %s: %w", op, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return fmt.Errorf("pubsub: %s: read: %w", op, err)
	}
	if resp.StatusCode/100 != 2 {
		return &StatusError{Code: resp.StatusCode, Op: op}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("pubsub: %s: decode: %w", op, err)
	}
	return nil
}

// Publish sends one message and returns its server ID.
func (c *REST) Publish(ctx context.Context, topic string, data []byte, attrs map[string]string) (string, error) {
	type msg struct {
		Data       string            `json:"data"`
		Attributes map[string]string `json:"attributes,omitempty"`
	}
	in := map[string]any{"messages": []msg{{Data: base64.StdEncoding.EncodeToString(data), Attributes: attrs}}}
	var out struct {
		MessageIDs []string `json:"messageIds"`
	}
	if err := c.call(ctx, "publish", c.path("topics", topic, "publish"), in, &out); err != nil {
		return "", err
	}
	if len(out.MessageIDs) != 1 {
		return "", fmt.Errorf("pubsub: publish: got %d message ids", len(out.MessageIDs))
	}
	return out.MessageIDs[0], nil
}

// Pull returns up to max messages (fewer, or none, when the subscription is empty).
func (c *REST) Pull(ctx context.Context, subscription string, max int) ([]Message, error) {
	if max <= 0 {
		max = 1
	}
	var out struct {
		ReceivedMessages []struct {
			AckID   string `json:"ackId"`
			Message struct {
				Data        string            `json:"data"`
				Attributes  map[string]string `json:"attributes"`
				MessageID   string            `json:"messageId"`
				PublishTime time.Time         `json:"publishTime"`
			} `json:"message"`
			DeliveryAttempt int `json:"deliveryAttempt"`
		} `json:"receivedMessages"`
	}
	if err := c.call(ctx, "pull", c.path("subscriptions", subscription, "pull"), map[string]any{"maxMessages": max}, &out); err != nil {
		return nil, err
	}
	msgs := make([]Message, 0, len(out.ReceivedMessages))
	for _, r := range out.ReceivedMessages {
		data, err := base64.StdEncoding.DecodeString(r.Message.Data)
		if err != nil {
			return nil, fmt.Errorf("pubsub: pull: bad data in message %s", r.Message.MessageID)
		}
		attempt := r.DeliveryAttempt
		if attempt == 0 {
			attempt = 1 // only set by Pub/Sub when a dead-letter policy exists
		}
		msgs = append(msgs, Message{AckID: r.AckID, ID: r.Message.MessageID, Data: data,
			Attributes: r.Message.Attributes, PublishTime: r.Message.PublishTime, DeliveryAttempt: attempt})
	}
	return msgs, nil
}

// Ack confirms messages so they are not delivered again.
func (c *REST) Ack(ctx context.Context, subscription string, ackIDs ...string) error {
	if len(ackIDs) == 0 {
		return nil
	}
	return c.call(ctx, "acknowledge", c.path("subscriptions", subscription, "acknowledge"), map[string]any{"ackIds": ackIDs}, nil)
}

// ModifyAckDeadline extends (or with 0 seconds, ends) the lease on messages.
func (c *REST) ModifyAckDeadline(ctx context.Context, subscription string, seconds int, ackIDs ...string) error {
	if len(ackIDs) == 0 {
		return nil
	}
	if seconds < 0 || seconds > 600 {
		return fmt.Errorf("pubsub: ack deadline %d s out of range 0–600", seconds)
	}
	return c.call(ctx, "modifyAckDeadline", c.path("subscriptions", subscription, "modifyAckDeadline"),
		map[string]any{"ackIds": ackIDs, "ackDeadlineSeconds": seconds}, nil)
}

// Handler processes one message. nil means done (ack); an error means retry (nack), and after
// MaxDeliveryAttempts Pub/Sub dead-letters the message.
type Handler func(ctx context.Context, m Message) error

// ReceiveOptions tune Receive.
type ReceiveOptions struct {
	MaxMessages int           // per pull, default 10
	IdleWait    time.Duration // wait after an empty pull, default 2 s
	Sleep       func(ctx context.Context, d time.Duration) error
}

// Receive pulls from subscription and runs h on each message until ctx ends. It returns
// ctx.Err() on a normal stop, or the first pull error that is not temporary.
func Receive(ctx context.Context, c Client, subscription string, h Handler, o ReceiveOptions) error {
	if o.MaxMessages <= 0 {
		o.MaxMessages = 10
	}
	if o.IdleWait <= 0 {
		o.IdleWait = 2 * time.Second
	}
	if o.Sleep == nil {
		o.Sleep = func(ctx context.Context, d time.Duration) error {
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-t.C:
				return nil
			}
		}
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		msgs, err := c.Pull(ctx, subscription, o.MaxMessages)
		if err != nil {
			var se *StatusError
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if errors.As(err, &se) && !se.Temporary() {
				return err
			}
			if err := o.Sleep(ctx, o.IdleWait); err != nil {
				return err
			}
			continue
		}
		if len(msgs) == 0 {
			if err := o.Sleep(ctx, o.IdleWait); err != nil {
				return err
			}
			continue
		}
		for _, m := range msgs {
			if herr := h(ctx, m); herr != nil {
				_ = Nack(ctx, c, subscription, m.AckID)
				continue
			}
			_ = c.Ack(ctx, subscription, m.AckID)
		}
	}
}
