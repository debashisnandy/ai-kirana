// Package mask replaces personal identifiers (customer names, customer labels, phone numbers in
// Latin/Devanagari/Bengali digits, and email addresses) with opaque placeholders before a line is
// sent to a classification model (execution-plan P18, ADR-005).
//
// Responsibility:
//   - Mask customer names and labels from record-service's mask-terms list as [CUSTOMER_n].
//   - Mask 10-digit Indian phone numbers (in Latin, Devanagari, or Bengali digits, with optional
//     +91 / 0 prefix and separators) as [PHONE_n].
//   - Mask email addresses as [EMAIL_n].
//   - Never mask monetary amounts (e.g. 50, 300, 450, 1,20,000, ৫০০, ३००) or item names.
//
// It never logs input or masked text.
package mask

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"voice-book-keeper/backend/internal/evidence"
)

// Term is one shop-specific name or label returned by GET /internal/v1/shops/{id}/mask-terms.
type Term struct {
	Text string `json:"text"`
	Kind string `json:"kind"` // CUSTOMER_NAME or CUSTOMER_LABEL
}

var (
	emailRe = regexp.MustCompile(`(?i)[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,}`)
	// Match candidate phone-like runs (optional +91/91/0 prefix, digits across Latin/Devanagari/
	// Bengali separated by spaces or hyphens). Verified by digit count == 10 (or 12 with 91, 11 with 0).
	phoneCandRe = regexp.MustCompile(`(?:\+?[0-9\x{0966}-\x{096F}\x{09E6}-\x{09EF}][\s\-]?){10,14}`)
)

// Mask replaces emails, 10-digit phone numbers (Latin, Devanagari, Bengali digits), and matching
// customer names/labels in text with [EMAIL_n], [PHONE_n], and [CUSTOMER_n]. Amounts and items stay.
func Mask(text string, terms []Term) string {
	if strings.TrimSpace(text) == "" {
		return text
	}
	out := text

	// 1. Emails first (so local-parts that resemble names don't leave broken email addresses).
	emailIdx := 0
	emailMap := map[string]string{}
	out = emailRe.ReplaceAllStringFunc(out, func(m string) string {
		key := strings.ToLower(m)
		if ph, ok := emailMap[key]; ok {
			return ph
		}
		emailIdx++
		ph := fmt.Sprintf("[EMAIL_%d]", emailIdx)
		emailMap[key] = ph
		return ph
	})

	// 2. Phone numbers (10 digits in Latin/Devanagari/Bengali, optional +91 or leading 0).
	// Amounts (fewer than 10 digits or comma-grouped rupee figures) are untouched.
	phoneIdx := 0
	phoneMap := map[string]string{}
	out = replacePhones(out, &phoneIdx, phoneMap)

	// 3. Customer names & labels, longest first so "Gupta ji" masks before "Gupta".
	sorted := make([]string, 0, len(terms))
	seen := map[string]bool{}
	for _, t := range terms {
		s := strings.TrimSpace(t.Text)
		if s == "" || seen[strings.ToLower(s)] {
			continue
		}
		seen[strings.ToLower(s)] = true
		sorted = append(sorted, s)
	}
	sort.Slice(sorted, func(i, j int) bool {
		ri, rj := len([]rune(sorted[i])), len([]rune(sorted[j]))
		if ri != rj {
			return ri > rj
		}
		return sorted[i] < sorted[j]
	})

	custIdx := 0
	for _, term := range sorted {
		next, replaced := replaceTerm(out, term, custIdx+1)
		if replaced {
			custIdx++
			out = next
		}
	}
	return out
}

func replacePhones(s string, idx *int, seen map[string]string) string {
	locs := phoneCandRe.FindAllStringIndex(s, -1)
	if len(locs) == 0 {
		return s
	}
	var b strings.Builder
	last := 0
	for _, loc := range locs {
		raw := s[loc[0]:loc[1]]
		trimmed := strings.TrimRight(raw, " \t-")
		end := loc[0] + len(trimmed)
		// Do not match if immediately preceded or followed by a digit (e.g. part of a longer ID).
		if loc[0] > 0 && isAnyDigitRune(prevRune(s[:loc[0]])) {
			continue
		}
		if end < len(s) && isAnyDigitRune(firstRune(s[end:])) {
			continue
		}
		digits := extractASCIIDigits(trimmed)
		if !isPhoneDigits(digits, strings.HasPrefix(trimmed, "+")) {
			continue
		}
		ph, ok := seen[digits]
		if !ok {
			*idx++
			ph = fmt.Sprintf("[PHONE_%d]", *idx)
			seen[digits] = ph
		}
		b.WriteString(s[last:loc[0]])
		b.WriteString(ph)
		last = end
	}
	b.WriteString(s[last:])
	return b.String()
}

func extractASCIIDigits(s string) string {
	asc := evidence.ASCIIDigits(s)
	var b strings.Builder
	for i := 0; i < len(asc); i++ {
		if asc[i] >= '0' && asc[i] <= '9' {
			b.WriteByte(asc[i])
		}
	}
	return b.String()
}

func isPhoneDigits(digits string, hasPlus bool) bool {
	switch len(digits) {
	case 10:
		return !hasPlus
	case 11:
		return !hasPlus && strings.HasPrefix(digits, "0")
	case 12:
		return strings.HasPrefix(digits, "91")
	default:
		return false
	}
}

func isAnyDigitRune(r rune) bool { return unicode.IsDigit(r) }

func prevRune(s string) rune {
	var last rune
	for _, r := range s {
		last = r
	}
	return last
}

func firstRune(s string) rune {
	for _, r := range s {
		return r
	}
	return 0
}

// replaceTerm replaces occurrences of term in s with [CUSTOMER_n]. Latin terms require word
// boundaries so "Ram" does not mask inside "grammar"; non-Latin scripts (Devanagari/Bengali)
// allow inflected suffixes like "রমেশের" (Ramesh's) while requiring a left boundary.
func replaceTerm(s, term string, n int) (string, bool) {
	placeholder := fmt.Sprintf("[CUSTOMER_%d]", n)
	latin := isASCIIAlphaNum(term)
	if latin {
		pat := `(?i)\b` + regexp.QuoteMeta(term) + `\b`
		re, err := regexp.Compile(pat)
		if err != nil {
			return s, false
		}
		if !re.MatchString(s) {
			return s, false
		}
		return re.ReplaceAllString(s, placeholder), true
	}

	// Non-Latin (Devanagari, Bengali, mixed): scan rune/byte positions with left boundary check.
	if !strings.Contains(s, term) {
		return s, false
	}
	var b strings.Builder
	replaced := false
	i := 0
	for i < len(s) {
		pos := strings.Index(s[i:], term)
		if pos < 0 {
			b.WriteString(s[i:])
			break
		}
		abs := i + pos
		if abs > 0 && unicode.IsLetter(prevRune(s[:abs])) {
			b.WriteString(s[i : abs+len(term)])
			i = abs + len(term)
			continue
		}
		b.WriteString(s[i:abs])
		b.WriteString(placeholder)
		replaced = true
		i = abs + len(term)
	}
	return b.String(), replaced
}

func isASCIIAlphaNum(s string) bool {
	for _, r := range s {
		if r > 127 {
			return false
		}
	}
	return true
}
