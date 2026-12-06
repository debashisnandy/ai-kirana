package contractv4

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	"voice-book-keeper/backend/internal/events"
)

func mustExamples(t *testing.T) []Example {
	t.Helper()
	exs, err := Examples()
	if err != nil {
		t.Fatal(err)
	}
	if len(exs) < 35 {
		t.Fatalf("only %d examples", len(exs))
	}
	return exs
}

func TestExamples_EveryExampleValidatesAgainstItsSchema(t *testing.T) {
	for _, ex := range mustExamples(t) {
		if len(ex.Consumers) == 0 || ex.Description == "" {
			t.Errorf("%s: consumers and description are required", ex.Name)
		}
		switch ex.Kind {
		case "event":
			if errs := Validate(EventSchema(ex.Topic), ex.Message); errs != nil {
				t.Errorf("%s: %v", ex.Name, errs)
			}
		case "rest", "internal":
			if ex.Status == 0 || ex.Method == "" || ex.ResponseSchema == "" {
				t.Errorf("%s: status, method and responseSchema are required", ex.Name)
			}
			if ex.RequestSchema != "" {
				if errs := Validate(ex.RequestSchema, ex.Request); errs != nil {
					t.Errorf("%s request: %v", ex.Name, errs)
				}
			}
			if errs := Validate(ex.ResponseSchema, ex.Response); errs != nil {
				t.Errorf("%s response: %v", ex.Name, errs)
			}
			if ex.Kind == "internal" && (!strings.HasPrefix(ex.Path, "/internal/v1/") || ex.Headers["X-Internal-Token"] == "") {
				t.Errorf("%s: internal calls use /internal/v1 and X-Internal-Token", ex.Name)
			}
			if ex.Kind == "rest" && !strings.HasPrefix(ex.Path, "/v1/uploads") {
				t.Errorf("%s: REST path %s", ex.Name, ex.Path)
			}
		case "graphql":
		default:
			t.Errorf("%s: kind %q", ex.Name, ex.Kind)
		}
	}
}

// The Go validator (internal/events) and the JSON Schemas must agree on every event example.
func TestExamples_EventsDecodeWithTheGoValidator(t *testing.T) {
	seen := map[string]bool{}
	for _, ex := range mustExamples(t) {
		if ex.Kind != "event" {
			continue
		}
		seen[ex.Topic] = true
		if _, err := events.DecodeFor(ex.Topic, ex.Message); err != nil {
			t.Errorf("%s: %v", ex.Name, err)
		}
	}
	for _, tp := range events.Topics() {
		if !seen[tp] {
			t.Errorf("topic %s has no example", tp)
		}
	}
}

func TestSchemas_RefuseWhatTheContractForbids(t *testing.T) {
	cases := []struct {
		schema, doc, why string
	}{
		{EventSchema("transcript.ready"), `{"schema_version":1,"message_id":"m","shop_id":"s","occurred_at":"2026-12-06T10:00:00Z","chunk_id":"c","session_id":"x","raw_object":"transcripts/raw/s/c.json","line_count":1,"language":"hi-IN","text":"गुप्ता जी"}`, "content in an event"},
		{EventSchema("audio.uploaded"), `{"schema_version":2,"message_id":"m","shop_id":"s","occurred_at":"2026-12-06T10:00:00Z","chunk_id":"c","device_id":"d","object":"audio/raw/s/c","codec":"audio/mpeg","started_at":"2026-12-06T10:00:00Z","shop_date":"2026-12-06"}`, "schema version 2"},
		{EventSchema("audio.uploaded"), `{"schema_version":1,"message_id":"m","shop_id":"s","occurred_at":"yesterday","chunk_id":"c","device_id":"d","object":"audio/raw/s/c","codec":"audio/mpeg","started_at":"2026-12-06T10:00:00Z","shop_date":"2026-12-06"}`, "bad date-time"},
		{EventSchema("day.ready"), `{"schema_version":1,"message_id":"m","shop_id":"s","occurred_at":"2026-12-06T10:00:00Z","date":"2026-12-06","run_id":"r","clean_objects":[]}`, "empty day"},
		{EventSchema("transcript.cleaned"), `{"schema_version":1,"message_id":"m","shop_id":"s","occurred_at":"2026-12-06T10:00:00Z","chunk_id":"c","clean_object":"transcripts/clean/s/c","redacted_lines":0,"labeler":"gpt"}`, "unknown labeler"},
		{"rest/create-upload.request.json", `{"shopId":"s","deviceId":"d","chunkSeq":0,"clientChunkId":"x","startedAt":"2026-12-06T10:00:00Z","durationSec":3,"sampleRate":16000,"codec":"audio/mpeg","checksum":"ABC","sizeBytes":10}`, "bad checksum"},
		{"rest/create-upload.request.json", `{"shopId":"s","deviceId":"d","chunkSeq":0.5,"clientChunkId":"x","startedAt":"2026-12-06T10:00:00Z","durationSec":3,"sampleRate":16000,"codec":"audio/mpeg","checksum":"` + strings.Repeat("a", 64) + `","sizeBytes":10}`, "fractional sequence"},
		{"internal/decision.request.json", `{"shopId":"s","actor":{"userId":"u","role":"AGENT"}}`, "agent actor"},
		{"internal/decision.request.json", `{"shopId":"s","actor":{"userId":"u","role":"OWNER"},"amountPaise":-1}`, "negative money"},
		{"internal/mask-terms.response.json", `{"shopId":"s","terms":[{"text":"x","kind":"PHONE"}]}`, "phones are masked by pattern, not listed"},
	}
	for _, c := range cases {
		if errs := Validate(c.schema, json.RawMessage(c.doc)); errs == nil {
			t.Errorf("%s accepted (%s)", c.why, c.schema)
		}
	}
	// And the Go validator refuses the same event content.
	if _, err := events.DecodeFor("transcript.ready", json.RawMessage(cases[0].doc)); err == nil {
		t.Error("events accepted content")
	}
}

func TestValidator_RefusesUnsupportedKeywords(t *testing.T) {
	var errs []string
	validate("", Schema{"oneOf": []any{}}, "x", "$", &errs)
	if len(errs) != 1 || !strings.Contains(errs[0], "unsupported keyword") {
		t.Fatal(errs)
	}
}

var (
	fieldRe = regexp.MustCompile(`(\w+)\s*(?:\([^)]*\))?\s*:\s*\[?\w`)
	typeRe  = regexp.MustCompile(`(?m)^type (\w+) \{(.*?)\}$`)
	blockRe = regexp.MustCompile(`(?s)type (Query|Mutation) \{(.*?)\n\}`)
)

func TestExamples_GraphQLOperationsExistInTheSchema(t *testing.T) {
	raw, err := os.ReadFile("../../graph/schema.graphqls")
	if err != nil {
		t.Fatal(err)
	}
	sdl := string(raw)
	roots := map[string]map[string]bool{}
	for _, m := range blockRe.FindAllStringSubmatch(sdl, -1) {
		roots[m[1]] = map[string]bool{}
		for _, f := range fieldRe.FindAllStringSubmatch(m[2], -1) {
			roots[m[1]][f[1]] = true
		}
	}
	fields := map[string]bool{}
	for _, m := range typeRe.FindAllStringSubmatch(sdl, -1) {
		for _, f := range fieldRe.FindAllStringSubmatch(m[2], -1) {
			fields[f[1]] = true
		}
	}
	covered := map[string]bool{}
	for _, ex := range mustExamples(t) {
		if ex.Kind != "graphql" {
			continue
		}
		var req struct{ Query string }
		json.Unmarshal(ex.Request, &req)
		isMutation := strings.HasPrefix(strings.TrimSpace(req.Query), "mutation")
		root := "Query"
		if isMutation {
			root = "Mutation"
		}
		if !roots[root][ex.Operation] {
			t.Errorf("%s: %s.%s is not in schema.graphqls", ex.Name, root, ex.Operation)
		}
		if ex.ReadOnly == isMutation {
			t.Errorf("%s: readOnly %v but %s", ex.Name, ex.ReadOnly, root)
		}
		if !strings.Contains(req.Query, ex.Operation+"(") {
			t.Errorf("%s: query does not call %s", ex.Name, ex.Operation)
		}
		// Every key in the response is a field the schema declares.
		var resp map[string]any
		json.Unmarshal(ex.Response, &resp)
		var walk func(v any)
		walk = func(v any) {
			switch x := v.(type) {
			case map[string]any:
				for k, e := range x {
					if !fields[k] && !roots["Query"][k] && !roots["Mutation"][k] {
						t.Errorf("%s: response field %q is not in the schema", ex.Name, k)
					}
					walk(e)
				}
			case []any:
				for _, e := range x {
					walk(e)
				}
			}
		}
		walk(resp["data"])
		if errs, ok := resp["errors"]; ok && !strings.Contains(string(ex.Response), `"FORBIDDEN"`) {
			t.Errorf("%s: unexpected errors %v", ex.Name, errs)
		}
		covered[ex.Operation] = true
	}
	for _, op := range []string{"triggerProcessing", "processingStatus", "needsReview", "transcripts", "customers", "heatmap",
		"dailySummaries", "approveAllClear", "selectCustomer", "addCustomer", "addCustomerLabel"} {
		if !covered[op] {
			t.Errorf("v4 operation %s has no example", op)
		}
	}
}

func TestExamples_CoverEveryUploadOutcomeAndDecisionAction(t *testing.T) {
	statuses := map[int]bool{}
	actions := map[string]bool{}
	for _, ex := range mustExamples(t) {
		if ex.Kind == "rest" {
			statuses[ex.Status] = true
		}
		if ex.Kind == "internal" && strings.HasPrefix(ex.Path, "/internal/v1/decisions/") {
			actions[strings.TrimPrefix(ex.Path, "/internal/v1/decisions/")] = true
		}
	}
	for _, s := range []int{200, 201, 403, 409, 410, 413, 415} {
		if !statuses[s] {
			t.Errorf("no REST example answers %d", s)
		}
	}
	for _, a := range []string{"approve", "reject", "approve-all-clear", "select-customer", "update-khata", "mark-paid", "set-demand-status", "add-customer", "add-customer-label"} {
		if !actions[a] {
			t.Errorf("no example for decision %s", a)
		}
	}
}
