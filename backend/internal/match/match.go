// Package match normalizes customer and item names and matches spoken customer names to a shop's
// existing customers in code (execution-plan P17, ADR-019).
//
// Responsibility:
//   - Trim honorifics in Latin, Devanagari, and Bengali scripts, and fold case and spacing.
//   - Match a spoken name against existing customers' names and alternative_names (labels).
//   - Return MatchNone (create new customer), MatchOne (unique match), or MatchAmbiguous
//     (SAME_NAME with candidates ranked by spoken label, open balance equality, usual items, and
//     time of day).
//
// It never calls any LLM, never touches a database, and never logs customer names or amounts.
package match

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
)

// Outcome describes how many customers matched a spoken name.
type Outcome string

const (
	MatchNone      Outcome = "NONE"
	MatchOne       Outcome = "ONE"
	MatchAmbiguous Outcome = "AMBIGUOUS"
)

// Customer is the minimal shop-scoped customer profile used for matching and candidate ranking.
type Customer struct {
	ID               string
	Name             string
	AlternativeNames []string
	BalancePaise     int64
	UsualItems       []string
	UsualHours       []int // 0–23 in the shop's time zone
}

// Hints carry contextual clues from the extracted record to rank same-name candidates (ADR-019).
type Hints struct {
	SpokenLabel string
	AmountPaise *int64
	Type        string   // CREDIT or PAYMENT
	Items       []string // normalized or raw item names
	Hour        int      // 0–23 in shop timezone, or -1 if unknown
}

// Candidate is one ranked customer option when a spoken name is ambiguous (SAME_NAME).
type Candidate struct {
	CustomerID   string `json:"customer_id"`
	CustomerName string `json:"customer_name"`
	BalancePaise int64  `json:"balance_paise"`
	Reason       string `json:"reason"`
	Score        int    `json:"-"`
}

// Result is the deterministic outcome of Match.
type Result struct {
	Outcome    Outcome
	Customer   *Customer   // set when Outcome == MatchOne
	Candidates []Candidate // set when Outcome == MatchAmbiguous, ranked highest score first
}

// honorifics lists suffixes trimmed from spoken customer names across Latin, Devanagari, and
// Bengali scripts (execution-plan P17). Longer forms appear before shorter prefixes.
var honorifics = map[string]bool{
	// Latin (lowercased)
	"ji": true, "jee": true, "babu": true, "bhai": true, "bhaiya": true,
	"da": true, "dada": true, "kaku": true, "kaka": true, "didi": true, "di": true,
	// Devanagari
	"जी": true, "बाबू": true, "भाई": true, "भैया": true,
	"दा": true, "दादा": true, "काकू": true, "काका": true, "दीदी": true,
	// Bengali
	"জি": true, "জী": true, "বাবু": true, "ভাই": true, "দাদা": true,
	"দা": true, "কাকু": true, "কাকা": true, "দিদি": true, "দি": true,
}

// NormalizeItem trims whitespace, collapses runs of spaces, and folds case for item keys.
func NormalizeItem(item string) string {
	return strings.ToLower(strings.Join(strings.Fields(item), " "))
}

// Normalize folds case and spacing and strips trailing honorifics (space- or hyphen-separated)
// in Latin, Devanagari, and Bengali scripts.
func Normalize(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		return ""
	}
	// Replace hyphens/underscores/punctuation separators between words with spaces so
	// "Ramesh-da" and "Gupta-ji" split cleanly.
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '-' || r == '_' || r == ',' || r == '.':
			b.WriteRune(' ')
		case unicode.IsSpace(r):
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	tokens := strings.Fields(b.String())
	// Strip trailing honorific tokens (keep at least one token if the whole string were one).
	for len(tokens) > 1 && honorifics[tokens[len(tokens)-1]] {
		tokens = tokens[:len(tokens)-1]
	}
	return strings.Join(tokens, " ")
}

// Match matches spokenName against customers using Normalize on both primary names and
// alternative_names (labels).
//
// Rules (ADR-019):
//  1. If a spoken phrase directly matches a customer's alternative_name (label), or contains both
//     a customer's normalized name and one of its labels, those label-matched customers take
//     precedence when unique.
//  2. Otherwise, every customer whose normalized Name or AlternativeNames equals Normalize(spokenName)
//     matches.
//  3. 0 matches → MatchNone; 1 match → MatchOne; >1 matches → MatchAmbiguous with ranked candidates.
func Match(spokenName string, customers []Customer, hints Hints) Result {
	normSpoken := Normalize(spokenName)
	if normSpoken == "" {
		return Result{Outcome: MatchNone}
	}
	normHintLabel := Normalize(hints.SpokenLabel)

	var labelMatches []Customer
	var nameMatches []Customer

	for _, c := range customers {
		normName := Normalize(c.Name)
		matchedLabel := false
		for _, alt := range c.AlternativeNames {
			normAlt := Normalize(alt)
			if normAlt == "" {
				continue
			}
			// Direct alternative_name match ("Doodhwala Ramesh" == alt "Doodhwala Ramesh"),
			// or spoken phrase combines both name and label ("Building 4 Ramesh").
			if normSpoken == normAlt ||
				(normName != "" && containsPhrase(normSpoken, normName) && containsPhrase(normSpoken, normAlt)) ||
				(normHintLabel != "" && normSpoken == normName && (normHintLabel == normAlt || containsPhrase(normHintLabel, normAlt))) {
				matchedLabel = true
				break
			}
		}
		if matchedLabel {
			labelMatches = append(labelMatches, c)
			continue
		}
		if normName != "" && normSpoken == normName {
			nameMatches = append(nameMatches, c)
		}
	}

	// Prefer explicit label matches if any matched; otherwise use name matches.
	matched := nameMatches
	if len(labelMatches) == 1 {
		c := labelMatches[0]
		return Result{Outcome: MatchOne, Customer: &c}
	}
	if len(labelMatches) > 1 {
		matched = labelMatches
	} else if len(labelMatches) == 0 && len(nameMatches) == 1 {
		c := nameMatches[0]
		return Result{Outcome: MatchOne, Customer: &c}
	}

	if len(matched) == 0 {
		return Result{Outcome: MatchNone}
	}

	// Multiple matches: rank candidates deterministically using ADR-019 clues.
	cands := make([]Candidate, 0, len(matched))
	for _, c := range matched {
		score, reason := scoreCandidate(c, normSpoken, normHintLabel, hints)
		cands = append(cands, Candidate{
			CustomerID:   c.ID,
			CustomerName: c.Name,
			BalancePaise: c.BalancePaise,
			Reason:       reason,
			Score:        score,
		})
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].Score != cands[j].Score {
			return cands[i].Score > cands[j].Score
		}
		if cands[i].BalancePaise != cands[j].BalancePaise {
			return cands[i].BalancePaise > cands[j].BalancePaise
		}
		return cands[i].CustomerID < cands[j].CustomerID
	})
	return Result{Outcome: MatchAmbiguous, Candidates: cands}
}

func scoreCandidate(c Customer, normSpoken, normHintLabel string, h Hints) (int, string) {
	score := 0
	var reasons []string

	// Clue 1: spoken label matches an alternative name.
	for _, alt := range c.AlternativeNames {
		na := Normalize(alt)
		if na == "" {
			continue
		}
		if (normHintLabel != "" && (normHintLabel == na || containsPhrase(normHintLabel, na))) ||
			(normSpoken != "" && containsPhrase(normSpoken, na)) {
			score += 100
			reasons = append(reasons, fmt.Sprintf("label matches %q", alt))
			break
		}
	}

	// Clue 2: amount equals the customer's open balance.
	if h.AmountPaise != nil && *h.AmountPaise > 0 && c.BalancePaise == *h.AmountPaise {
		score += 50
		reasons = append(reasons, "amount matches open balance")
	}

	// Clue 3: usual items overlap.
	if len(h.Items) > 0 && len(c.UsualItems) > 0 {
		usual := make(map[string]bool, len(c.UsualItems))
		for _, it := range c.UsualItems {
			if k := NormalizeItem(it); k != "" {
				usual[k] = true
			}
		}
		hits := 0
		for _, it := range h.Items {
			if usual[NormalizeItem(it)] {
				hits++
			}
		}
		if hits > 0 {
			score += hits * 20
			reasons = append(reasons, "usual items match")
		}
	}

	// Clue 4: usual hour of day (within ±1 hour, wrap around midnight).
	if h.Hour >= 0 && h.Hour <= 23 && len(c.UsualHours) > 0 {
		for _, uh := range c.UsualHours {
			diff := h.Hour - uh
			if diff < 0 {
				diff = -diff
			}
			if diff <= 1 || diff == 23 {
				score += 10
				reasons = append(reasons, "usual time of day")
				break
			}
		}
	}

	if len(reasons) == 0 {
		if len(c.AlternativeNames) > 0 {
			return score, fmt.Sprintf("same name (%s)", c.AlternativeNames[0])
		}
		return score, "same name"
	}
	return score, strings.Join(reasons, "; ")
}

func containsPhrase(haystack, needle string) bool {
	if haystack == "" || needle == "" {
		return false
	}
	if haystack == needle {
		return true
	}
	return strings.Contains(" "+haystack+" ", " "+needle+" ")
}
