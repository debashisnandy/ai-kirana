// Package contract holds the frozen "Prototype v1" API examples (docs/api-contract.md §11).
//
// Each file in examples/ is one call: the request a client sends and an example response.
// Three consumers rely on them: the web dashboard, the mobile app (Lane D) and the Gemini
// Enterprise agent (Lane C). The backend test cmd/server/contract_test.go runs every example, in
// file order, against the real HTTP handler and fails if the response shape no longer matches,
// so the examples cannot drift from the server.
//
// Placeholders in requests are filled by the runner: {{token}}, {{checksum}},
// {{pendingKhataId}}, {{feedbackId}}.
package contract

import (
	"embed"
	"encoding/json"
	"fmt"
	"path"
	"sort"
)

//go:embed examples/*.json
var files embed.FS

// Example is one contract call.
type Example struct {
	Name string `json:"name"`
	// Kind is "graphql" (POST /graphql) or "rest".
	Kind string `json:"kind"`
	// Auth: the call needs "Authorization: Bearer <token>".
	Auth bool `json:"auth"`
	// ReadOnly: the call changes no data. The agent may use only ReadOnly calls (ADR-021).
	ReadOnly    bool            `json:"readOnly"`
	Consumers   []string        `json:"consumers"`
	Description string          `json:"description"`
	Request     Request         `json:"request"`
	Response    json.RawMessage `json:"response"`
}

// Request is a GraphQL operation or a REST call.
type Request struct {
	Query     string            `json:"query,omitempty"`
	Variables map[string]any    `json:"variables,omitempty"`
	Method    string            `json:"method,omitempty"`
	Path      string            `json:"path,omitempty"`
	Multipart map[string]string `json:"multipart,omitempty"`
	// File is the upload body. "FIXTURE:<name>" selects a golden fixture in the fake Gemini.
	File string `json:"file,omitempty"`
}

// All returns every example in file-name order (the order the runner executes them).
func All() ([]Example, error) {
	entries, err := files.ReadDir("examples")
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	out := make([]Example, 0, len(names))
	for _, n := range names {
		raw, err := files.ReadFile(path.Join("examples", n))
		if err != nil {
			return nil, err
		}
		var ex Example
		if err := json.Unmarshal(raw, &ex); err != nil {
			return nil, fmt.Errorf("%s: %w", n, err)
		}
		if ex.Name+".json" != n {
			return nil, fmt.Errorf("%s: name field %q must match the file name", n, ex.Name)
		}
		out = append(out, ex)
	}
	return out, nil
}

// ShapeDiff reports every place where got does not have the shape of want.
//
// Rules: every key of a want object must exist in got with the same JSON type; null in want
// matches anything (optional field); for arrays, the first element of want is compared with
// every element of got. Extra keys in got are allowed (adding fields is not a breaking change).
func ShapeDiff(want, got any, at string) []string {
	if want == nil {
		return nil
	}
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok {
			return []string{fmt.Sprintf("%s: want object, got %T", at, got)}
		}
		var diffs []string
		keys := make([]string, 0, len(w))
		for k := range w {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			gv, present := g[k]
			if !present {
				diffs = append(diffs, fmt.Sprintf("%s.%s: missing", at, k))
				continue
			}
			if w[k] != nil && gv == nil {
				// A field that the example shows with a value may be null at runtime only if the
				// example marks it null; otherwise clients that read it would break.
				diffs = append(diffs, fmt.Sprintf("%s.%s: null, example has a value", at, k))
				continue
			}
			diffs = append(diffs, ShapeDiff(w[k], gv, at+"."+k)...)
		}
		return diffs
	case []any:
		g, ok := got.([]any)
		if !ok {
			return []string{fmt.Sprintf("%s: want array, got %T", at, got)}
		}
		if len(w) == 0 {
			return nil
		}
		var diffs []string
		for i, gv := range g {
			diffs = append(diffs, ShapeDiff(w[0], gv, fmt.Sprintf("%s[%d]", at, i))...)
		}
		return diffs
	case string:
		if _, ok := got.(string); !ok {
			return []string{fmt.Sprintf("%s: want string, got %T", at, got)}
		}
	case float64:
		if _, ok := got.(float64); !ok {
			return []string{fmt.Sprintf("%s: want number, got %T", at, got)}
		}
	case bool:
		if _, ok := got.(bool); !ok {
			return []string{fmt.Sprintf("%s: want bool, got %T", at, got)}
		}
	}
	return nil
}
