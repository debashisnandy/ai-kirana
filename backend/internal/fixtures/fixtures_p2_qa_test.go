package fixtures_test

// QA gate P2 (qa/p2/test-plan.md v2, cases P2-FX-*): golden fixtures obey the P2 rules.

import (
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"voice-book-keeper/backend/internal/fixtures"
	"voice-book-keeper/backend/internal/llm"
)

// P2-FX-D01: at least one speaking bn-IN and one hi-IN fixture with khata.
func TestQA_P2_FX_D01_Languages(t *testing.T) {
	n := map[string]int{}
	for _, f := range fixtures.All() {
		if len(f.Lines) > 0 && len(f.Expected.Khata) > 0 {
			n[f.Language]++
		}
	}
	if n["bn-IN"] < 1 || n["hi-IN"] < 1 {
		t.Errorf("speaking fixtures with khata per language: %v", n)
	}
}

// P2-FX-N01: lines are clean: roles, speaker order, UTF-8, trimmed, no breaks or zero-width chars.
func TestQA_P2_FX_N01_LinesClean(t *testing.T) {
	roles := map[string]bool{"SHOPKEEPER": true, "CUSTOMER": true, "UNKNOWN": true}
	for _, f := range fixtures.All() {
		var order []string
		for i, l := range f.Lines {
			if !roles[l.Role] {
				t.Errorf("%s line %d role %q", f.Name, i, l.Role)
			}
			if !utf8.ValidString(l.Text) || l.Text != strings.TrimSpace(l.Text) || strings.ContainsAny(l.Text, "\n\r\u200b\u200c\u200d\ufeff") {
				t.Errorf("%s line %d text %q", f.Name, i, l.Text)
			}
			seen := false
			for _, s := range order {
				seen = seen || s == l.Speaker
			}
			if !seen {
				order = append(order, l.Speaker)
			}
		}
		if want := "ABC"[:min(len(order), 3)]; strings.Join(order, "") != want {
			t.Errorf("%s speakers in order %v", f.Name, order)
		}
	}
}

// P2-FX-N02: every fixture passes the evidence check unchanged.
func TestQA_P2_FX_N02_EvidenceCheckUnchanged(t *testing.T) {
	for _, f := range fixtures.All() {
		got := llm.EvidenceCheck(f.Transcript(), f.Expected)
		if !reflect.DeepEqual(got, f.Expected) {
			t.Errorf("%s: evidence check changed the expected records:\n got  %+v\n want %+v", f.Name, got, f.Expected)
		}
	}
}

// P2-FX-N03: every khata excerpt comes from a shopkeeper line.
func TestQA_P2_FX_N03_KhataFromShopkeeper(t *testing.T) {
	for _, f := range fixtures.All() {
		for _, k := range f.Expected.Khata {
			role := ""
			for _, l := range f.Lines {
				if strings.Contains(l.Text, strings.TrimSpace(strings.ReplaceAll(k.Excerpt, "[unclear]", ""))) || strings.Contains(l.Text, k.Excerpt) {
					role = l.Role
				}
			}
			if role != "SHOPKEEPER" {
				t.Errorf("%s: khata excerpt %q on a %q line", f.Name, k.Excerpt, role)
			}
		}
	}
}

// P2-FX-N04: All() returns copies.
func TestQA_P2_FX_N04_AllReturnsCopies(t *testing.T) {
	a := fixtures.All()
	for i := range a {
		if len(a[i].Lines) > 0 {
			orig := a[i].Lines[0].Text
			a[i].Lines[0].Text = "MUTATED"
			if fixtures.All()[i].Lines[0].Text != orig {
				t.Error("All() shares line slices with callers")
			}
			return
		}
	}
}

// P2-FX-N05: the amount in the description equals the expected amount.
func TestQA_P2_FX_N05_DescriptionAmount(t *testing.T) {
	num := regexp.MustCompile(`\d+`)
	for _, f := range fixtures.All() {
		m := num.FindString(f.Description)
		var want *float64
		if len(f.Expected.Khata) > 0 {
			want = f.Expected.Khata[0].Amount
		}
		switch {
		case m == "" && want == nil:
		case m != "" && want != nil:
			if v, _ := strconv.ParseFloat(m, 64); v != *want {
				t.Errorf("%s: description %s, expected %v", f.Name, m, *want)
			}
		default:
			t.Errorf("%s: description amount %q vs expected %v", f.Name, m, want)
		}
	}
}
