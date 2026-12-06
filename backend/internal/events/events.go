// Package events defines the Pub/Sub messages of the GKE pipeline (execution-plan §3.8).
//
// Responsibility: the topic and subscription names, one Go type per event, and Validate, which
// every publisher calls before sending and every consumer calls after receiving.
//
// It must never carry content: a message holds IDs and Cloud Storage object paths only, never
// audio, transcript text, customer names or amounts (ADR-014). Validate refuses unknown fields
// so content cannot slip in through an extra key.
package events

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// SchemaVersion is the version every message carries. A consumer refuses other versions.
const SchemaVersion = 1

// Topic names (production). Staging prefixes every name with StagingPrefix.
const (
	TopicAudioUploaded     = "audio.uploaded"
	TopicTranscriptReady   = "transcript.ready"
	TopicTranscriptCleaned = "transcript.cleaned"
	TopicDayClose          = "day.close"
	TopicDayReady          = "day.ready"
	TopicAnalysisReady     = "analysis.ready"
	StagingPrefix          = "stg-"
)

// Subscription names, one per consumer (execution-plan §3.8). Each has a dead-letter topic
// DLQTopic(name) after MaxDeliveryAttempts.
const (
	SubVoice        = "voice"         // audio.uploaded → voice-service
	SubTranscript   = "transcript"    // transcript.ready → transcript-service
	SubRecordStatus = "record-status" // transcript.ready + transcript.cleaned → record-service
	SubRecordDay    = "record-day"    // day.close → record-service
	SubAnalysis     = "analysis"      // day.ready → analysis-service
	SubRecord       = "record"        // analysis.ready → record-service
	SubDLQ          = "dlq"           // dlq.* → dlq-handler
)

// MaxDeliveryAttempts is the Pub/Sub dead-letter policy on every subscription.
const MaxDeliveryAttempts = 5

// DLQTopic is the dead-letter topic of a subscription, e.g. "dlq.voice".
func DLQTopic(subscription string) string { return "dlq." + subscription }

// Topics lists every source topic (not the DLQs).
func Topics() []string {
	return []string{TopicAudioUploaded, TopicTranscriptReady, TopicTranscriptCleaned, TopicDayClose, TopicDayReady, TopicAnalysisReady}
}

// Subscriptions maps each consumer subscription to the topics it reads. record-status reads two
// topics, so it is really two subscriptions in Pub/Sub ("record-status" on transcript.ready and
// "record-status-cleaned" on transcript.cleaned); Terraform creates both.
func Subscriptions() map[string][]string {
	return map[string][]string{
		SubVoice:        {TopicAudioUploaded},
		SubTranscript:   {TopicTranscriptReady},
		SubRecordStatus: {TopicTranscriptReady, TopicTranscriptCleaned},
		SubRecordDay:    {TopicDayClose},
		SubAnalysis:     {TopicDayReady},
		SubRecord:       {TopicAnalysisReady},
	}
}

// Envelope is the part every message shares.
type Envelope struct {
	SchemaVersion int       `json:"schema_version"`
	MessageID     string    `json:"message_id"`
	ShopID        string    `json:"shop_id"`
	OccurredAt    time.Time `json:"occurred_at"`
}

// AudioUploaded: the gateway stored and checked a chunk (after POST /v1/uploads/{id}/complete).
type AudioUploaded struct {
	Envelope
	ChunkID   string    `json:"chunk_id"`
	DeviceID  string    `json:"device_id"`
	Object    string    `json:"object"`
	Codec     string    `json:"codec"`
	StartedAt time.Time `json:"started_at"`
	ShopDate  string    `json:"shop_date"`
}

// TranscriptReady: voice-service wrote the raw transcript of one chunk.
type TranscriptReady struct {
	Envelope
	ChunkID   string `json:"chunk_id"`
	SessionID string `json:"session_id"`
	RawObject string `json:"raw_object"`
	LineCount int    `json:"line_count"`
	Language  string `json:"language"`
}

// TranscriptCleaned: transcript-service labelled and redacted one chunk.
type TranscriptCleaned struct {
	Envelope
	ChunkID       string `json:"chunk_id"`
	CleanObject   string `json:"clean_object"`
	RedactedLines int    `json:"redacted_lines"`
	// Labeler is "decisions" (Gemini Decisions API) or "fallback" (Flash-Lite in Mumbai).
	Labeler string `json:"labeler"`
}

// DayClose asks record-service to close a shop day. Cloud Scheduler sends kind "scheduled"
// without a shop (ShopID "*": every shop, yesterday); the gateway sends kind "owner".
type DayClose struct {
	Envelope
	Kind  string `json:"kind"`
	Date  string `json:"date,omitempty"`
	RunID string `json:"run_id,omitempty"`
}

// DayReady: every chunk of the day is cleaned; analysis-service may read the day.
type DayReady struct {
	Envelope
	Date         string   `json:"date"`
	RunID        string   `json:"run_id"`
	CleanObjects []string `json:"clean_objects"`
}

// AnalysisReady: analysis-service wrote its proposals; record-service checks and stores them.
type AnalysisReady struct {
	Envelope
	Date           string            `json:"date"`
	RunID          string            `json:"run_id"`
	AnalysisObject string            `json:"analysis_object"`
	Models         map[string]string `json:"models"`
}

// Labeler values.
const (
	LabelerDecisions = "decisions"
	LabelerFallback  = "fallback"
)

// DayClose kinds.
const (
	DayCloseScheduled = "scheduled"
	DayCloseOwner     = "owner"
)

// AllShops is the ShopID of a scheduled day close.
const AllShops = "*"

// ErrInvalid wraps every validation failure.
var ErrInvalid = errors.New("events: invalid message")

var (
	idRe     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$`)
	dateRe   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	objectRe = regexp.MustCompile(`^(audio|quarantine|transcripts|analysis)/[A-Za-z0-9_./-]{1,512}$`)
	codecs   = map[string]bool{"audio/mpeg": true, "audio/mp4": true, "audio/aac": true, "audio/wav": true, "audio/webm": true, "audio/ogg": true, "audio/flac": true}
	langRe   = regexp.MustCompile(`^[a-z]{2,3}(-[A-Z]{2})?$|^unknown$`)
	modelKey = regexp.MustCompile(`^[a-z_]{1,32}$`)
	modelVal = regexp.MustCompile(`^[a-z0-9.-]{1,64}$`)
)

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

func (e Envelope) validate(allowAllShops bool) error {
	if e.SchemaVersion != SchemaVersion {
		return invalid("schema_version %d, want %d", e.SchemaVersion, SchemaVersion)
	}
	if !idRe.MatchString(e.MessageID) {
		return invalid("message_id")
	}
	if !(idRe.MatchString(e.ShopID) || (allowAllShops && e.ShopID == AllShops)) {
		return invalid("shop_id")
	}
	if e.OccurredAt.IsZero() {
		return invalid("occurred_at")
	}
	return nil
}

func checkID(name, v string) error {
	if !idRe.MatchString(v) {
		return invalid("%s", name)
	}
	return nil
}

// checkObject also requires the object to sit under the message's shop, so a message can never
// point a consumer at another shop's data.
func checkObject(name, v, shopID string) error {
	if !objectRe.MatchString(v) || strings.Contains(v, "..") {
		return invalid("%s", name)
	}
	parts := strings.Split(v, "/")
	// audio/raw/<shop>/..., audio/clean/<shop>/..., transcripts/raw/<shop>/..., analysis/<shop>/...
	shopAt := 2
	if parts[0] == "analysis" || parts[0] == "quarantine" {
		shopAt = 1
	}
	if len(parts) <= shopAt || parts[shopAt] != shopID {
		return invalid("%s is not under shop %s", name, shopID)
	}
	return nil
}

// Validate checks one event value. It returns an error wrapping ErrInvalid.
func Validate(ev any) error {
	switch m := ev.(type) {
	case AudioUploaded:
		if err := m.validate(false); err != nil {
			return err
		}
		if err := checkID("chunk_id", m.ChunkID); err != nil {
			return err
		}
		if err := checkID("device_id", m.DeviceID); err != nil {
			return err
		}
		if err := checkObject("object", m.Object, m.ShopID); err != nil {
			return err
		}
		if !codecs[m.Codec] {
			return invalid("codec")
		}
		if m.StartedAt.IsZero() {
			return invalid("started_at")
		}
		if !dateRe.MatchString(m.ShopDate) {
			return invalid("shop_date")
		}
	case TranscriptReady:
		if err := m.validate(false); err != nil {
			return err
		}
		if err := checkID("chunk_id", m.ChunkID); err != nil {
			return err
		}
		if err := checkID("session_id", m.SessionID); err != nil {
			return err
		}
		if err := checkObject("raw_object", m.RawObject, m.ShopID); err != nil {
			return err
		}
		if m.LineCount < 0 {
			return invalid("line_count")
		}
		if !langRe.MatchString(m.Language) {
			return invalid("language")
		}
	case TranscriptCleaned:
		if err := m.validate(false); err != nil {
			return err
		}
		if err := checkID("chunk_id", m.ChunkID); err != nil {
			return err
		}
		if err := checkObject("clean_object", m.CleanObject, m.ShopID); err != nil {
			return err
		}
		if m.RedactedLines < 0 {
			return invalid("redacted_lines")
		}
		if m.Labeler != LabelerDecisions && m.Labeler != LabelerFallback {
			return invalid("labeler")
		}
	case DayClose:
		if err := m.validate(m.Kind == DayCloseScheduled); err != nil {
			return err
		}
		switch m.Kind {
		case DayCloseScheduled:
			if m.ShopID != AllShops || m.RunID != "" {
				return invalid("a scheduled day close is for every shop and has no run_id")
			}
		case DayCloseOwner:
			if !dateRe.MatchString(m.Date) {
				return invalid("date")
			}
			if err := checkID("run_id", m.RunID); err != nil {
				return err
			}
		default:
			return invalid("kind")
		}
		if m.Date != "" && !dateRe.MatchString(m.Date) {
			return invalid("date")
		}
	case DayReady:
		if err := m.validate(false); err != nil {
			return err
		}
		if !dateRe.MatchString(m.Date) {
			return invalid("date")
		}
		if err := checkID("run_id", m.RunID); err != nil {
			return err
		}
		if len(m.CleanObjects) == 0 {
			return invalid("clean_objects is empty")
		}
		for _, o := range m.CleanObjects {
			if err := checkObject("clean_objects", o, m.ShopID); err != nil {
				return err
			}
		}
	case AnalysisReady:
		if err := m.validate(false); err != nil {
			return err
		}
		if !dateRe.MatchString(m.Date) {
			return invalid("date")
		}
		if err := checkID("run_id", m.RunID); err != nil {
			return err
		}
		if err := checkObject("analysis_object", m.AnalysisObject, m.ShopID); err != nil {
			return err
		}
		if len(m.Models) == 0 {
			return invalid("models is empty")
		}
		for k, v := range m.Models {
			if !modelKey.MatchString(k) || !modelVal.MatchString(v) {
				return invalid("models")
			}
		}
	default:
		return invalid("unknown event type %T", ev)
	}
	return nil
}

// Encode validates ev and returns its JSON.
func Encode(ev any) ([]byte, error) {
	if err := Validate(ev); err != nil {
		return nil, err
	}
	return json.Marshal(ev)
}

// Decode parses data into a new T, refusing unknown fields, and validates it.
func Decode[T any](data []byte) (T, error) {
	var v T
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		return v, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if dec.More() {
		return v, invalid("trailing data")
	}
	return v, Validate(v)
}

// DecodeFor decodes a message received on topic into its event type.
func DecodeFor(topic string, data []byte) (any, error) {
	switch strings.TrimPrefix(topic, StagingPrefix) {
	case TopicAudioUploaded:
		return Decode[AudioUploaded](data)
	case TopicTranscriptReady:
		return Decode[TranscriptReady](data)
	case TopicTranscriptCleaned:
		return Decode[TranscriptCleaned](data)
	case TopicDayClose:
		return Decode[DayClose](data)
	case TopicDayReady:
		return Decode[DayReady](data)
	case TopicAnalysisReady:
		return Decode[AnalysisReady](data)
	}
	return nil, invalid("unknown topic %q", topic)
}
