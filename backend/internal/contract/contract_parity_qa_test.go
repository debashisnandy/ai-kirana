package contract

// QA gate P1, group G3 (repo-mounted): docs/api-contract.md §11 ↔ examples parity. Skipped when
// QA_REPO_ROOT is unset (the backend-test image does not contain docs/).

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func qaContractDoc(t *testing.T) string {
	t.Helper()
	root := os.Getenv("QA_REPO_ROOT")
	if root == "" {
		t.Skip("QA_REPO_ROOT not set (G3 parity test, run with the repo mounted)")
	}
	b, err := os.ReadFile(filepath.Join(root, "docs", "api-contract.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// qaSection returns the text between two headings.
func qaSection(doc, from, to string) string {
	i := strings.Index(doc, from)
	if i < 0 {
		return ""
	}
	rest := doc[i:]
	if j := strings.Index(rest[len(from):], to); j >= 0 {
		return rest[:len(from)+j]
	}
	return rest
}

type qaRow struct{ num, call, kind, auth, ro, consumers string }

func qaTable(sec string) []qaRow {
	var rows []qaRow
	for _, l := range strings.Split(sec, "\n") {
		if !strings.HasPrefix(l, "| ") {
			continue
		}
		c := strings.Split(strings.Trim(l, "|"), "|")
		if len(c) != 6 {
			continue
		}
		for i := range c {
			c[i] = strings.TrimSpace(c[i])
		}
		if len(c[0]) != 2 || c[0][0] < '0' || c[0][0] > '9' {
			continue
		}
		rows = append(rows, qaRow{c[0], c[1], c[2], c[3], c[4], c[5]})
	}
	return rows
}

func qaSet(s []string) string {
	out := append([]string(nil), s...)
	for i := range out {
		out[i] = strings.TrimSpace(out[i])
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

// P1-CT-D01: the §11.1 table and the example files agree row by row (order, kind, auth,
// readOnly, consumers).
func TestQA_Contract_DocTableParity(t *testing.T) {
	rows := qaTable(qaSection(qaContractDoc(t), "### 11.1", "### 11.2"))
	all, err := All()
	if err != nil {
		t.Fatal(err)
	}
	// v3 P6 added 14 (signInWithGoogle) and 15 (registerShop).
	if len(rows) != 15 || len(all) != 15 {
		t.Fatalf("doc rows %d, examples %d, want 15/15", len(rows), len(all))
	}
	for i, r := range rows {
		ex := all[i]
		if !strings.HasPrefix(ex.Name, r.num+"-") {
			t.Errorf("row %s ↔ example %s out of order", r.num, ex.Name)
		}
		kind := "graphql"
		if r.kind == "REST" {
			kind = "rest"
		}
		if ex.Kind != kind {
			t.Errorf("%s: kind %s, doc %s", ex.Name, ex.Kind, r.kind)
		}
		if (r.auth == "yes") != ex.Auth {
			t.Errorf("%s: auth %v, doc %s", ex.Name, ex.Auth, r.auth)
		}
		if (r.ro == "yes") != ex.ReadOnly {
			t.Errorf("%s: readOnly %v, doc %s", ex.Name, ex.ReadOnly, r.ro)
		}
		if qaSet(strings.Split(r.consumers, ",")) != qaSet(ex.Consumers) {
			t.Errorf("%s: consumers %v, doc %s", ex.Name, ex.Consumers, r.consumers)
		}
	}
}

// P1-CT-D07: call 01 documents {status, mock, gemini}, rule 3 explains gemini:"fake", and the
// example response has exactly those keys.
func TestQA_Contract_HealthzDocParity(t *testing.T) {
	doc := qaContractDoc(t)
	rows := qaTable(qaSection(doc, "### 11.1", "### 11.2"))
	if len(rows) == 0 || !strings.Contains(rows[0].call, "gemini") || !strings.Contains(rows[0].call, "mock") || !strings.Contains(rows[0].call, "status") {
		t.Errorf("§11.1 row 01 does not list {status, mock, gemini}: %+v", rows)
	}
	rules := qaSection(doc, "### 11.2", "### 11.3")
	r3 := ""
	for _, l := range strings.Split(rules, "\n") {
		if strings.HasPrefix(l, "3. ") {
			r3 = l
		}
	}
	if !strings.Contains(r3, "gemini") || !strings.Contains(r3, `"fake"`) {
		t.Errorf("§11.2 rule 3 does not explain gemini:\"fake\": %q", r3)
	}
	all, _ := All()
	var resp map[string]any
	if err := json.Unmarshal(all[0].Response, &resp); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for k := range resp {
		keys = append(keys, k)
	}
	if qaSet(keys) != "gemini,mock,status" {
		t.Errorf("01-healthz example keys %v, want gemini,mock,status", keys)
	}
}
