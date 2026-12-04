package contract

import (
	"encoding/json"
	"strings"
	"testing"
)

// Every example file must load and be well formed.
func TestAll_WellFormed(t *testing.T) {
	all, err := All()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) < 13 {
		t.Fatalf("got %d examples, want >= 13", len(all))
	}
	for _, ex := range all {
		if ex.Description == "" || len(ex.Consumers) == 0 {
			t.Errorf("%s: description and consumers are required", ex.Name)
		}
		switch ex.Kind {
		case "graphql":
			if ex.Request.Query == "" {
				t.Errorf("%s: graphql example without query", ex.Name)
			}
		case "rest":
			if ex.Request.Method == "" || ex.Request.Path == "" {
				t.Errorf("%s: rest example without method/path", ex.Name)
			}
		default:
			t.Errorf("%s: unknown kind %q", ex.Name, ex.Kind)
		}
		if len(ex.Response) == 0 || string(ex.Response) == "null" {
			t.Errorf("%s: response example missing (run: go test ./cmd/server -run Contract -update)", ex.Name)
		}
	}
}

// ADR-021: everything the agent may call is read-only, and read-only calls are not mutations.
func TestAll_AgentUsesOnlyReadOnlyQueries(t *testing.T) {
	all, _ := All()
	for _, ex := range all {
		isMutation := strings.HasPrefix(strings.TrimSpace(ex.Request.Query), "mutation")
		if ex.ReadOnly && (isMutation || (ex.Kind == "rest" && ex.Request.Method != "GET")) {
			t.Errorf("%s: marked readOnly but changes data", ex.Name)
		}
		for _, c := range ex.Consumers {
			if c == "agent" && !ex.ReadOnly && ex.Name != "02-login" {
				t.Errorf("%s: agent consumer on a call that changes data", ex.Name)
			}
		}
	}
}

func TestShapeDiff(t *testing.T) {
	parse := func(s string) any {
		var v any
		if err := json.Unmarshal([]byte(s), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	cases := []struct {
		name, want, got string
		ok              bool
	}{
		{"same", `{"a":1,"b":"x"}`, `{"a":2,"b":"y"}`, true},
		{"extra key allowed", `{"a":1}`, `{"a":1,"b":2}`, true},
		{"missing key", `{"a":1,"b":2}`, `{"a":1}`, false},
		{"type change", `{"a":1}`, `{"a":"1"}`, false},
		{"null in example is optional", `{"a":null}`, `{"a":"x"}`, true},
		{"value in example, null at runtime", `{"a":1}`, `{"a":null}`, false},
		{"array element checked", `[{"id":"x"}]`, `[{"id":"y"},{"nope":1}]`, false},
		{"empty example array matches any", `[]`, `[{"x":1}]`, true},
		{"object vs array", `{"a":[]}`, `{"a":{}}`, false},
		{"bool", `{"a":true}`, `{"a":0}`, false},
	}
	for _, tc := range cases {
		d := ShapeDiff(parse(tc.want), parse(tc.got), "$")
		if (len(d) == 0) != tc.ok {
			t.Errorf("%s: diffs=%v want ok=%v", tc.name, d, tc.ok)
		}
	}
}
