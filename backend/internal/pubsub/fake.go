package pubsub

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"
)

// Fake is an in-memory Pub/Sub for unit tests. It keeps the behaviour services rely on:
// at-least-once delivery, redelivery after a nack or an expired lease, delivery attempts, and a
// dead-letter topic after MaxAttempts (like the subscription's dead-letter policy).
//
// Leases do not expire on a clock: call Expire to simulate an ack deadline passing.
type Fake struct {
	mu     sync.Mutex
	seq    int
	subs   map[string]*fakeSub // by subscription name
	topics map[string][]string // topic → subscriptions
	now    func() time.Time
}

type fakeSub struct {
	topic       string
	dlq         string // dead-letter topic, "" for none
	maxAttempts int
	queue       []*fakeMsg
	inflight    map[string]*fakeMsg // ackID → message
}

type fakeMsg struct {
	id       string
	data     []byte
	attrs    map[string]string
	pubTime  time.Time
	attempts int
}

// NewFake returns an empty fake.
func NewFake() *Fake {
	return &Fake{subs: map[string]*fakeSub{}, topics: map[string][]string{}, now: time.Now}
}

// Subscribe creates subscription on topic. dlqTopic "" means no dead-letter policy; otherwise a
// message is moved there after maxAttempts failed deliveries (the Pub/Sub minimum is 5).
func (f *Fake) Subscribe(subscription, topic, dlqTopic string, maxAttempts int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.subs[subscription] = &fakeSub{topic: topic, dlq: dlqTopic, maxAttempts: maxAttempts, inflight: map[string]*fakeMsg{}}
	f.topics[topic] = append(f.topics[topic], subscription)
}

// Publish copies the message to every subscription of topic. A topic without subscriptions
// drops it, as Pub/Sub does.
func (f *Fake) Publish(_ context.Context, topic string, data []byte, attrs map[string]string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.publishLocked(topic, data, attrs), nil
}

func (f *Fake) publishLocked(topic string, data []byte, attrs map[string]string) string {
	f.seq++
	id := strconv.Itoa(f.seq)
	for _, s := range f.topics[topic] {
		cp := append([]byte(nil), data...)
		a := map[string]string{}
		for k, v := range attrs {
			a[k] = v
		}
		f.subs[s].queue = append(f.subs[s].queue, &fakeMsg{id: id, data: cp, attrs: a, pubTime: f.now()})
	}
	return id
}

// Pull leases up to max queued messages.
func (f *Fake) Pull(_ context.Context, subscription string, max int) ([]Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.subs[subscription]
	if !ok {
		return nil, &StatusError{Code: 404, Op: "pull"}
	}
	if max <= 0 {
		max = 1
	}
	var out []Message
	for len(s.queue) > 0 && len(out) < max {
		m := s.queue[0]
		s.queue = s.queue[1:]
		m.attempts++
		f.seq++
		ack := fmt.Sprintf("ack-%d", f.seq)
		s.inflight[ack] = m
		out = append(out, Message{AckID: ack, ID: m.id, Data: append([]byte(nil), m.data...),
			Attributes: m.attrs, PublishTime: m.pubTime, DeliveryAttempt: m.attempts})
	}
	return out, nil
}

// Ack removes leased messages. Unknown ack IDs are ignored (as Pub/Sub does for expired ones).
func (f *Fake) Ack(_ context.Context, subscription string, ackIDs ...string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.subs[subscription]
	if !ok {
		return &StatusError{Code: 404, Op: "acknowledge"}
	}
	for _, a := range ackIDs {
		delete(s.inflight, a)
	}
	return nil
}

// ModifyAckDeadline with 0 seconds returns the messages for redelivery (or dead-letters them);
// any other value keeps the lease.
func (f *Fake) ModifyAckDeadline(_ context.Context, subscription string, seconds int, ackIDs ...string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.subs[subscription]
	if !ok {
		return &StatusError{Code: 404, Op: "modifyAckDeadline"}
	}
	if seconds > 0 {
		return nil
	}
	for _, a := range ackIDs {
		if m, ok := s.inflight[a]; ok {
			delete(s.inflight, a)
			f.returnLocked(s, m)
		}
	}
	return nil
}

// Expire simulates the ack deadline of every leased message on subscription passing.
func (f *Fake) Expire(subscription string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s := f.subs[subscription]
	for a, m := range s.inflight {
		delete(s.inflight, a)
		f.returnLocked(s, m)
	}
}

func (f *Fake) returnLocked(s *fakeSub, m *fakeMsg) {
	if s.dlq != "" && m.attempts >= s.maxAttempts {
		attrs := map[string]string{}
		for k, v := range m.attrs {
			attrs[k] = v
		}
		attrs["CloudPubSubDeadLetterSourceDeliveryCount"] = strconv.Itoa(m.attempts)
		attrs["CloudPubSubDeadLetterSourceSubscription"] = subscriptionName(f, s)
		f.publishLocked(s.dlq, m.data, attrs)
		return
	}
	s.queue = append(s.queue, m)
}

func subscriptionName(f *Fake, s *fakeSub) string {
	for n, v := range f.subs {
		if v == s {
			return n
		}
	}
	return ""
}

// Pending reports queued plus leased messages on subscription (for test assertions).
func (f *Fake) Pending(subscription string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	s := f.subs[subscription]
	return len(s.queue) + len(s.inflight)
}
