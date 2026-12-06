package contract_test

// QA gate P2 (qa/p2/test-plan.md v2, cases P2-CT-D01, N01, N02).

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"testing"

	"voice-book-keeper/backend/internal/contract"
)

// P2-CT-D01: only known placeholders, each available before it is used.
func TestQA_P2_CT_D01_Placeholders(t *testing.T) {
	all, err := contract.All()
	if err != nil {
		t.Fatal(err)
	}
	// v3 P6: owners have no password, so the owner session {{token}} comes from the Google
	// sign-in example, which the runners execute first (cmd/server prepareContractRun). The ID
	// tokens are minted by the runner ("runner": no example produces them).
	producedBy := map[string]string{"token": "14-sign-in-with-google", "pendingKhataId": "05-needs-review", "feedbackId": "11-feedback-board", "checksum": "03-upload-chunk",
		"ownerIdToken": "runner", "newUserIdToken": "runner", "judgeIdToken": "runner"}
	re := regexp.MustCompile(`\{\{([A-Za-z]+)\}\}`)
	pos := map[string]int{"runner": -2}
	for i, ex := range all {
		pos[ex.Name] = i
	}
	pos["14-sign-in-with-google"] = -1 // run before every other example
	for i, ex := range all {
		b, _ := json.Marshal(ex.Request)
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			p, ok := producedBy[m[1]]
			if !ok {
				t.Errorf("%s: unknown placeholder %s", ex.Name, m[1])
				continue
			}
			if m[1] != "checksum" && pos[p] >= i {
				t.Errorf("%s uses %s before %s produces it", ex.Name, m[1], p)
			}
		}
	}
}

// P2-CT-N01: ShapeDiff reports nested mismatches with their paths.
func TestQA_P2_CT_N01_ShapeDiffPaths(t *testing.T) {
	rows := []struct{ want, got, path string }{
		{`{}`, `[]`, "$"},
		{`[1]`, `["a"]`, "$[0]"},
		{`[[{"a":1}]]`, `[[{}]]`, "$[0][0].a"},
		{`{"a":1}`, `null`, "$"},
		{`{"a":{"b":1}}`, `{"a":{"b":null}}`, "$.a.b"},
	}
	for _, r := range rows {
		var w, g any
		_ = json.Unmarshal([]byte(r.want), &w)
		_ = json.Unmarshal([]byte(r.got), &g)
		d := contract.ShapeDiff(w, g, "$")
		if len(d) == 0 || !strings.HasPrefix(d[0], r.path+":") {
			t.Errorf("want %s got %s: diffs %v, want path %s", r.want, r.got, d, r.path)
		}
	}
}

// P2-CT-N02: list response paths whose example value is [] or null (for the report).
func TestQA_P2_CT_N02_EmptyExampleValues(t *testing.T) {
	all, _ := contract.All()
	var out []string
	var walk func(v any, at string)
	walk = func(v any, at string) {
		switch x := v.(type) {
		case nil:
			out = append(out, at+" = null")
		case []any:
			if len(x) == 0 {
				out = append(out, at+" = []")
			}
			for i, e := range x {
				walk(e, fmt.Sprintf("%s[%d]", at, i))
			}
		case map[string]any:
			for k, e := range x {
				walk(e, at+"."+k)
			}
		}
	}
	for _, ex := range all {
		var v any
		_ = json.Unmarshal(ex.Response, &v)
		walk(v, ex.Name)
	}
	sort.Strings(out)
	for _, p := range out {
		t.Logf("record: %s", p)
	}
}
