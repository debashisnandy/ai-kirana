// Package v4 holds the frozen v4 contract of the GKE track (execution-plan §3.8, P15): JSON
// Schemas and one example per event, REST upload call, internal HTTP call and new GraphQL
// operation. P16–P21 build against these files; changing them needs the user's agreement.
//
// Validate implements the subset of JSON Schema (draft 2020-12 keywords) the schemas use: type,
// enum, const, required, properties, additionalProperties (bool or schema), items, minItems,
// maxItems, minLength, maxLength, pattern, minimum, maximum, format (date, date-time), $ref to
// another schema file. Any other keyword is an error, so a schema cannot silently promise a
// check that is not made.
package contractv4

import (
	"embed"
	"encoding/json"
	"fmt"
	"math"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
)

//go:embed schemas examples
var files embed.FS

// Schema is a parsed JSON Schema node.
type Schema map[string]any

var knownKeywords = map[string]bool{
	"$schema": true, "$id": true, "title": true, "description": true, "$ref": true,
	"type": true, "enum": true, "const": true, "required": true, "properties": true,
	"additionalProperties": true, "items": true, "minItems": true, "maxItems": true,
	"minLength": true, "maxLength": true, "pattern": true, "minimum": true, "maximum": true, "format": true,
}

// LoadSchema reads schemas/<name>.
func LoadSchema(name string) (Schema, error) {
	raw, err := files.ReadFile(path.Join("schemas", name))
	if err != nil {
		return nil, err
	}
	var s Schema
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return s, nil
}

// Validate checks the JSON document doc against schema file name. It returns every problem
// found, each prefixed with its JSON path; nil means valid.
func Validate(name string, doc json.RawMessage) []string {
	s, err := LoadSchema(name)
	if err != nil {
		return []string{err.Error()}
	}
	var v any
	if err := json.Unmarshal(doc, &v); err != nil {
		return []string{"$: not JSON: " + err.Error()}
	}
	var errs []string
	validate(path.Dir(name), s, v, "$", &errs)
	return errs
}

func validate(dir string, s Schema, v any, at string, errs *[]string) {
	fail := func(f string, a ...any) { *errs = append(*errs, at+": "+fmt.Sprintf(f, a...)) }
	keys := make([]string, 0, len(s))
	for k := range s {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !knownKeywords[k] {
			fail("schema uses unsupported keyword %q", k)
			return
		}
	}
	if ref, ok := s["$ref"].(string); ok {
		sub, err := LoadSchema(path.Join(dir, ref))
		if err != nil {
			fail("$ref %s: %v", ref, err)
			return
		}
		validate(path.Dir(path.Join(dir, ref)), sub, v, at, errs)
		return
	}
	if t, ok := s["type"]; ok && !typeMatches(t, v) {
		fail("type %v, got %s", t, jsonType(v))
		return
	}
	if c, ok := s["const"]; ok && !equal(c, v) {
		fail("must be %v", c)
	}
	if e, ok := s["enum"].([]any); ok {
		found := false
		for _, x := range e {
			if equal(x, v) {
				found = true
			}
		}
		if !found {
			fail("%v is not one of %v", v, e)
		}
	}
	switch x := v.(type) {
	case string:
		n := float64(len([]rune(x)))
		if m, ok := s["minLength"].(float64); ok && n < m {
			fail("shorter than %v", m)
		}
		if m, ok := s["maxLength"].(float64); ok && n > m {
			fail("longer than %v", m)
		}
		if p, ok := s["pattern"].(string); ok && !regexp.MustCompile(p).MatchString(x) {
			fail("does not match %s", p)
		}
		switch s["format"] {
		case "date-time":
			if _, err := time.Parse(time.RFC3339, x); err != nil {
				fail("not an RFC 3339 date-time")
			}
		case "date":
			if _, err := time.Parse("2006-01-02", x); err != nil {
				fail("not a date")
			}
		case nil:
		default:
			fail("unsupported format %v", s["format"])
		}
	case float64:
		if m, ok := s["minimum"].(float64); ok && x < m {
			fail("below minimum %v", m)
		}
		if m, ok := s["maximum"].(float64); ok && x > m {
			fail("above maximum %v", m)
		}
	case []any:
		if m, ok := s["minItems"].(float64); ok && float64(len(x)) < m {
			fail("fewer than %v items", m)
		}
		if m, ok := s["maxItems"].(float64); ok && float64(len(x)) > m {
			fail("more than %v items", m)
		}
		if it, ok := s["items"].(map[string]any); ok {
			for i, e := range x {
				validate(dir, it, e, fmt.Sprintf("%s[%d]", at, i), errs)
			}
		}
	case map[string]any:
		if req, ok := s["required"].([]any); ok {
			for _, r := range req {
				if _, present := x[r.(string)]; !present {
					fail("missing required %q", r)
				}
			}
		}
		props, _ := s["properties"].(map[string]any)
		names := make([]string, 0, len(x))
		for k := range x {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, k := range names {
			if p, ok := props[k].(map[string]any); ok {
				validate(dir, p, x[k], at+"."+k, errs)
				continue
			}
			switch ap := s["additionalProperties"].(type) {
			case bool:
				if !ap {
					fail("unknown field %q", k)
				}
			case map[string]any:
				validate(dir, ap, x[k], at+"."+k, errs)
			}
		}
	}
}

func typeMatches(t any, v any) bool {
	switch tt := t.(type) {
	case string:
		return oneType(tt, v)
	case []any:
		for _, x := range tt {
			if oneType(x.(string), v) {
				return true
			}
		}
	}
	return false
}

func oneType(t string, v any) bool {
	switch t {
	case "integer":
		f, ok := v.(float64)
		return ok && f == math.Trunc(f)
	case "number":
		_, ok := v.(float64)
		return ok
	default:
		return jsonType(v) == t
	}
}

func jsonType(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case float64:
		return "number"
	case string:
		return "string"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	}
	return "unknown"
}

func equal(a, b any) bool {
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}

// Example is one contract example file (examples/<name>.json).
type Example struct {
	Name string `json:"name"`
	// Kind: event, rest, internal or graphql.
	Kind        string `json:"kind"`
	Description string `json:"description"`
	// Event examples.
	Topic   string          `json:"topic,omitempty"`
	Message json.RawMessage `json:"message,omitempty"`
	// REST and internal examples.
	Method         string            `json:"method,omitempty"`
	Path           string            `json:"path,omitempty"`
	Headers        map[string]string `json:"headers,omitempty"`
	Status         int               `json:"status,omitempty"`
	RequestSchema  string            `json:"requestSchema,omitempty"`
	ResponseSchema string            `json:"responseSchema,omitempty"`
	Request        json.RawMessage   `json:"request,omitempty"`
	Response       json.RawMessage   `json:"response,omitempty"`
	// GraphQL examples: the root field, whether the agent may call it, and the operation.
	Operation string `json:"operation,omitempty"`
	ReadOnly  bool   `json:"readOnly,omitempty"`
	// Consumers that build against this example.
	Consumers []string `json:"consumers"`
}

// Examples returns every example in file-name order.
func Examples() ([]Example, error) {
	entries, err := files.ReadDir("examples")
	if err != nil {
		return nil, err
	}
	var out []Example
	for _, e := range entries {
		raw, err := files.ReadFile("examples/" + e.Name())
		if err != nil {
			return nil, err
		}
		var ex Example
		dec := json.NewDecoder(strings.NewReader(string(raw)))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&ex); err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		if ex.Name+".json" != e.Name() {
			return nil, fmt.Errorf("%s: name %q must match the file name", e.Name(), ex.Name)
		}
		out = append(out, ex)
	}
	return out, nil
}

// EventSchema is the schema file of a topic.
func EventSchema(topic string) string { return "events/" + topic + ".json" }
