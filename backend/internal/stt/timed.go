package stt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"voice-book-keeper/backend/internal/gemini"
)

// TimedLine is one v4 transcript utterance with a sequential line ID (L0001...) and audio
// timestamps in seconds (execution-plan P18, ADR-006, ADR-017).
type TimedLine struct {
	ID       string  `json:"id"`
	Speaker  string  `json:"speaker"`
	Role     string  `json:"role"`
	Text     string  `json:"text"`
	StartSec float64 `json:"start_sec"`
	EndSec   float64 `json:"end_sec"`
	Overlap  bool    `json:"overlap,omitempty"`
}

// TimedResult is the structured v4 transcription output for one cleaned audio chunk.
type TimedResult struct {
	Language string          `json:"language"`
	Lines    []TimedLine     `json:"lines"`
	Raw      json.RawMessage `json:"-"`
}

// TimedProvider transcribes audio bytes into timed, ID-bearing native-script lines.
type TimedProvider interface {
	TranscribeTimed(ctx context.Context, audioData []byte, mimeType, hint string) (TimedResult, error)
}

// transcribeTimedSystem keeps every P11 native-script and digit rule intact while adding
// start_sec and end_sec timestamps per utterance for v4 evidence playback and span redaction.
const transcribeTimedSystem = transcribeSystem + `
- For every line, also report start_sec and end_sec in seconds from the start of the audio (0.0 based, end_sec >= start_sec).`

var transcribeTimedSchema = map[string]any{
	"type": "OBJECT",
	"properties": map[string]any{
		"language": map[string]any{"type": "STRING", "description": "BCP-47 code of the main language, e.g. hi-IN, bn-IN"},
		"lines": map[string]any{"type": "ARRAY", "items": map[string]any{
			"type": "OBJECT",
			"properties": map[string]any{
				"speaker":   map[string]any{"type": "STRING"},
				"role":      map[string]any{"type": "STRING", "enum": []string{"SHOPKEEPER", "CUSTOMER", "UNKNOWN"}},
				"text":      map[string]any{"type": "STRING"},
				"start_sec": map[string]any{"type": "NUMBER"},
				"end_sec":   map[string]any{"type": "NUMBER"},
				"overlap":   map[string]any{"type": "BOOLEAN"},
			},
			"required": []string{"speaker", "role", "text", "start_sec", "end_sec", "overlap"},
		}},
	},
	"required": []string{"language", "lines"},
}

// TranscribeTimed sends audioData to Gemini in asia-south1 (ADR-002) using the P11 native-script
// prompt plus per-line timestamps, assigning sequential line IDs L0001, L0002, ... to every
// non-empty utterance. Invalid JSON is retried once, then returned as ErrInvalidJSON.
func (g Gemini) TranscribeTimed(ctx context.Context, audioData []byte, mimeType, hint string) (TimedResult, error) {
	if len(audioData) == 0 {
		return TimedResult{Language: "unknown", Lines: []TimedLine{}}, nil
	}
	if mimeType == "" {
		mimeType = "audio/wav"
	}
	prompt := "Transcribe this audio with start_sec and end_sec for each utterance."
	if hint != "" && hint != "unknown" {
		prompt += " The shop owner's preferred language is " + hint + ", but write what is actually spoken."
	}
	req := gemini.Request{
		System: transcribeTimedSystem,
		Contents: []gemini.Content{{Role: "user", Parts: []gemini.Part{
			{InlineData: &gemini.InlineData{MimeType: mimeType, Data: audioData}},
			{Text: prompt},
		}}},
		Schema: transcribeTimedSchema,
		Temp:   0,
	}
	type answer struct {
		Language string       `json:"language"`
		Lines    *[]TimedLine `json:"lines"`
	}
	var (
		out  answer
		text string
		err  error
	)
	for attempt := 0; attempt < 2; attempt++ {
		text, err = g.C.Generate(ctx, g.C.Cfg.AudioModel, req)
		if err != nil {
			return TimedResult{}, err
		}
		out = answer{}
		var keys map[string]json.RawMessage
		if err = json.Unmarshal([]byte(text), &keys); err == nil {
			_, hasLines := keys["lines"]
			_, hasLang := keys["language"]
			if !hasLines && !hasLang {
				err = errors.New("answer has neither lines nor language")
			} else {
				err = json.Unmarshal([]byte(text), &out)
			}
		}
		if err == nil {
			break
		}
	}
	if err != nil {
		return TimedResult{}, fmt.Errorf("%w: %v", ErrInvalidJSON, err)
	}
	lang := strings.TrimSpace(out.Language)
	if lang == "" {
		lang = "unknown"
	}
	lines := make([]TimedLine, 0)
	if out.Lines != nil {
		seq := 0
		for _, l := range *out.Lines {
			clean := strings.TrimSpace(oneLine(l.Text))
			if clean == "" {
				continue
			}
			seq++
			st := l.StartSec
			en := l.EndSec
			if st < 0 {
				st = 0
			}
			if en < st {
				en = st
			}
			lines = append(lines, TimedLine{
				ID:       fmt.Sprintf("L%04d", seq),
				Speaker:  tagPart(l.Speaker),
				Role:     strings.ToLower(tagPart(l.Role)),
				Text:     clean,
				StartSec: st,
				EndSec:   en,
				Overlap:  l.Overlap,
			})
		}
	}
	return TimedResult{Language: lang, Lines: lines, Raw: json.RawMessage(text)}, nil
}
