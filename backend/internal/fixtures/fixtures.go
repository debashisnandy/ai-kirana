// Package fixtures holds the golden conversations used by the fake Gemini server, unit tests,
// integration tests and (later) the live accuracy test.
//
// Each fixture is one JSON file in data/: the transcript lines that the audio model should
// return, and the records that analysis should extract from them. The files are embedded, so
// every binary and test sees the same data with no file paths to configure.
//
// Rule: every expected excerpt must be an exact substring of the rendered transcript, because
// the evidence check (ADR-021) drops any record whose excerpt is not in the transcript.
// fixtures_test.go enforces this.
package fixtures

import (
	"embed"
	"encoding/json"
	"fmt"
	"path"
	"sort"

	"voice-book-keeper/backend/internal/llm"
	"voice-book-keeper/backend/internal/stt"
)

//go:embed data/*.json
var files embed.FS

// Fixture is one golden conversation.
type Fixture struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Language    string         `json:"language"`
	Lines       []stt.Line     `json:"lines"`
	Expected    llm.Extraction `json:"expected"`
}

// Transcript renders the lines exactly as stt.Gemini does.
func (f Fixture) Transcript() string { return stt.RenderLines(f.Lines) }

// AudioMarker is the fake "audio" payload that selects this fixture in the fake Gemini server.
// Real audio never starts with this prefix.
func (f Fixture) AudioMarker() []byte { return []byte(MarkerPrefix + f.Name) }

// MarkerPrefix starts every fake audio payload.
const MarkerPrefix = "FIXTURE:"

// All returns every fixture sorted by name. It panics only if an embedded file is invalid,
// which fixtures_test.go catches at build time.
func All() []Fixture {
	entries, err := files.ReadDir("data")
	if err != nil {
		panic(err)
	}
	out := make([]Fixture, 0, len(entries))
	for _, e := range entries {
		f, err := load(path.Join("data", e.Name()))
		if err != nil {
			panic(err)
		}
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// ByName returns the named fixture, or false.
func ByName(name string) (Fixture, bool) {
	for _, f := range All() {
		if f.Name == name {
			return f, true
		}
	}
	return Fixture{}, false
}

func load(p string) (Fixture, error) {
	raw, err := files.ReadFile(p)
	if err != nil {
		return Fixture{}, err
	}
	var f Fixture
	if err := json.Unmarshal(raw, &f); err != nil {
		return Fixture{}, fmt.Errorf("fixture %s: %w", p, err)
	}
	if f.Expected.Khata == nil {
		f.Expected.Khata = []llm.Khata{}
	}
	if f.Expected.Demand == nil {
		f.Expected.Demand = []llm.Demand{}
	}
	if f.Expected.Feedback == nil {
		f.Expected.Feedback = []llm.Feedback{}
	}
	return f, nil
}
