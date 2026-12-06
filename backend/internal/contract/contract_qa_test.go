package contract

// QA gate P1 (qa/p1/test-plan.md v2): contract example consistency.

import (
	"regexp"
	"strings"
	"testing"
)

// qaOp returns the operation type and the first root field of a GraphQL document.
func qaOp(q string) (op, root string) {
	q = strings.TrimSpace(q)
	op = "query"
	if strings.HasPrefix(q, "mutation") {
		op = "mutation"
	}
	i := strings.Index(q, "{")
	if i < 0 {
		return op, ""
	}
	m := regexp.MustCompile(`^\s*([A-Za-z_][A-Za-z0-9_]*)`).FindStringSubmatch(q[i+1:])
	if m == nil {
		return op, ""
	}
	return op, m[1]
}

// P1-CT-D02: each GraphQL example calls the root field named in §11.1, and its operation type
// agrees with readOnly (queries are read-only; mutations are not).
func TestQA_Contract_RootFieldAndOperationType(t *testing.T) {
	want := map[string]string{
		"02-login": "login", "04-trigger-processing": "triggerProcessing", "05-needs-review": "needsReview",
		"06-transcripts": "transcripts", "07-confirm-extraction": "confirmExtraction", "08-customer-dues": "customerDues",
		"09-khata-ledger": "khataLedger", "10-demand-board": "demandBoard", "11-feedback-board": "feedbackBoard",
		"12-dashboard": "dashboard", "13-dismiss-extraction": "dismissExtraction",
		// v3 P6: Google sign-in and shop registration (public mutations).
		"14-sign-in-with-google": "signInWithGoogle", "15-register-shop": "registerShop",
		"16-sign-in-with-password": "signInWithPassword",
	}
	all, err := All()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, ex := range all {
		if ex.Kind != "graphql" {
			continue
		}
		n++
		op, root := qaOp(ex.Request.Query)
		if root != want[ex.Name] {
			t.Errorf("%s: root field %q, want %q", ex.Name, root, want[ex.Name])
		}
		if (op == "query") != ex.ReadOnly {
			t.Errorf("%s: operation %s but readOnly=%v", ex.Name, op, ex.ReadOnly)
		}
	}
	if n != len(want) {
		t.Errorf("graphql examples = %d, want %d", n, len(want))
	}
}
