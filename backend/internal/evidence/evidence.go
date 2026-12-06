// Package evidence validates LLM-extracted records against transcripts and computes content-based
// record IDs and paise money values (execution-plan P17, ADR-020, ADR-021).
//
// Responsibility:
//   - Verify that cited line IDs exist in the clean transcript and are not redacted.
//   - Verify that evidence words appear verbatim inside a single cited transcript line with at
//     least MinEvidenceRunes base letters or digits.
//   - Verify that khata amounts appear in their evidence text (in any Indian script or grouping),
//     converting rupees to whole paise without floating-point drift.
//   - Verify that khata records cite the shopkeeper's confirming line.
//   - Compute deterministic content-based record IDs (D-23).
//
// It never touches the network, a database, or an LLM, and never logs transcript text or amounts.
package evidence

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Review reasons stored in khata_entries.review_reasons (0001_init.sql).
const (
	ReasonUnclearAmount         = "UNCLEAR_AMOUNT"
	ReasonSameName              = "SAME_NAME"
	ReasonLowConfidence         = "LOW_CONFIDENCE"
	ReasonMissingConfirmingLine = "MISSING_CONFIRMING_LINE"
)

// ConfidenceThreshold: extractions below this need owner review (plan §9).
const ConfidenceThreshold = 0.60

// MinEvidenceRunes is the least number of base letters or digits an excerpt needs (D-5).
const MinEvidenceRunes = 4

// MaxExcerptRunes limits a stored excerpt, cut on a rune boundary (D-3).
const MaxExcerptRunes = 200

// NeedsReview reports whether an extraction confidence is below the gate.
func NeedsReview(confidence float64) bool { return confidence < ConfidenceThreshold }

// ValidConfidence reports whether c is a finite float in [0, 1].
func ValidConfidence(c float64) bool { return !math.IsNaN(c) && !math.IsInf(c, 0) && c >= 0 && c <= 1 }

// RupeesToPaise converts a rupee amount to whole paise using nearest-paisa rounding (ADR-020).
func RupeesToPaise(rupees float64) int64 {
	return int64(math.Round(rupees * 100))
}

// RecordID computes the deterministic content-based ID of an extracted record: prefix-session-hash.
// The same record in a re-run gets the same ID (idempotency); a different record never collides
// with an approved one (D-23).
func RecordID(prefix, sessionID string, parts ...string) string {
	h := sha256.Sum256([]byte(strings.Join(parts, "\x1f")))
	return prefix + "-" + sessionID + "-" + hex.EncodeToString(h[:6])
}

// StripTag removes a leading "[A/shopkeeper] " tag so excerpts compare with raw text.
// Only a speaker tag ("[A/customer]", "[B/shopkeeper/overlap]") is removed; other bracketed
// words such as "[unclear]" stay (D-40).
func StripTag(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "[") {
		if i := strings.Index(s, "] "); i > 0 && strings.Contains(s[:i], "/") {
			return s[i+2:]
		}
	}
	return s
}

// NormSpace collapses internal runs of whitespace to single spaces and trims ends.
func NormSpace(s string) string { return strings.Join(strings.Fields(s), " ") }

// LetterOrDigitCount counts base letters and digits (ignoring Indic combining marks).
func LetterOrDigitCount(s string) int {
	n := 0
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			n++
		}
	}
	return n
}

// indicZeros lists the code point of digit 0 in each script used in India (and Arabic-Indic for
// Urdu). Every script has its ten digits in a row.
var indicZeros = []rune{
	0x0660, 0x06F0, // Arabic-Indic, Extended Arabic-Indic (Urdu)
	0x0966, 0x09E6, 0x0A66, 0x0AE6, 0x0B66, // Devanagari, Bengali, Gurmukhi, Gujarati, Odia
	0x0BE6, 0x0C66, 0x0CE6, 0x0D66, // Tamil, Telugu, Kannada, Malayalam
	0x1946, 0xABF0, 0x1C40, 0x1C50, // Limbu, Meetei Mayek, Lepcha, Ol Chiki
}

// ASCIIDigits converts the digits of every Indian script to 0-9 and leaves other text as is.
func ASCIIDigits(s string) string {
	return strings.Map(func(r rune) rune {
		for _, z := range indicZeros {
			if r >= z && r <= z+9 {
				return '0' + (r - z)
			}
		}
		return r
	}, s)
}

// groupedRe matches numbers with valid digit grouping: international ("1,200,000") or Indian
// ("1,20,000"), with optional decimals.
var groupedRe = regexp.MustCompile(`^(\d{1,3}(,\d{3})+|\d{1,2}(,\d{2})*,\d{3})(\.\d+)?$`)

// numberRe finds digit runs with commas and at most one decimal part.
var numberRe = regexp.MustCompile(`\d[\d,]*(\.\d+)?`)

// AmountInText reports whether amount is written as a number in text, in any Indian script,
// with valid digit grouping ("1,200", "1,20,000") and optional decimals ("450", "৪৫০",
// "99.50"). Commas that are not valid grouping separate numbers: "1,2,3" is 1, 2 and 3 (D-42).
func AmountInText(amount float64, text string) bool {
	t := ASCIIDigits(text)
	for _, loc := range numberRe.FindAllStringIndex(t, -1) {
		if p := loc[0]; p > 0 && (isDigit(t[p-1]) || (t[p-1] == '.' && p > 1 && isDigit(t[p-2]))) {
			continue
		}
		tok := strings.TrimRight(t[loc[0]:loc[1]], ",")
		var nums []string
		if !strings.Contains(tok, ",") || groupedRe.MatchString(tok) {
			nums = []string{strings.ReplaceAll(tok, ",", "")}
		} else {
			nums = strings.Split(tok, ",")
		}
		for _, n := range nums {
			if v, err := strconv.ParseFloat(n, 64); err == nil && math.Abs(v-amount) < 0.005 {
				return true
			}
		}
	}
	return false
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

// TruncateRunes cuts s to at most n characters, never inside a UTF-8 character (D-3).
func TruncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// TranscriptLines splits a plain-text transcript into normalized lines with speaker tags stripped.
func TranscriptLines(transcript string) []string {
	var lines []string
	for _, l := range strings.Split(transcript, "\n") {
		if l = NormSpace(StripTag(l)); l != "" {
			lines = append(lines, l)
		}
	}
	return lines
}

// ExcerptInLines reports whether excerpt (after stripping tags and normalizing spaces) has at
// least MinEvidenceRunes base letters/digits and appears verbatim inside one line of lines.
func ExcerptInLines(lines []string, excerpt string) bool {
	e := NormSpace(StripTag(excerpt))
	if LetterOrDigitCount(e) < MinEvidenceRunes {
		return false
	}
	for _, l := range lines {
		if strings.Contains(l, e) {
			return true
		}
	}
	return false
}

// CleanLine is one line of a v4 clean transcript object written by transcript-service (P18).
type CleanLine struct {
	ID       string  `json:"id"`
	Speaker  string  `json:"speaker,omitempty"`
	Role     string  `json:"role,omitempty"`
	Text     string  `json:"text"`
	StartSec float64 `json:"start_sec"`
	EndSec   float64 `json:"end_sec"`
	Label    string  `json:"label,omitempty"`
	Redacted bool    `json:"redacted,omitempty"`
	Labeler  string  `json:"labeler,omitempty"`
}

// CleanTranscript is the Cloud Storage object written by transcript-service for one chunk.
type CleanTranscript struct {
	SessionID string      `json:"session_id"`
	ChunkID   string      `json:"chunk_id"`
	ShopID    string      `json:"shop_id,omitempty"`
	ShopDate  string      `json:"shop_date,omitempty"`
	Language  string      `json:"language,omitempty"`
	StartedAt time.Time   `json:"started_at,omitempty"`
	Lines     []CleanLine `json:"lines"`
}

// IndexedLine pairs a CleanLine with the chunk/session metadata needed for evidence and heatmaps.
type IndexedLine struct {
	Line           CleanLine
	SessionID      string
	ChunkID        string
	ChunkStartedAt time.Time
}

// LineIndex maps line ID -> IndexedLine across all clean transcripts of a shop day.
type LineIndex map[string]IndexedLine

// QualifiedLineID names a line uniquely within a shop day: voice-service numbers lines L0001…
// again in every chunk, so a day with several chunks repeats plain IDs (P19).
func QualifiedLineID(chunkID, lineID string) string {
	if chunkID == "" {
		return lineID
	}
	return chunkID + ":" + lineID
}

// BuildLineIndex indexes every line of the given clean transcripts by its qualified ID
// ("<chunk>:<line>") and, when the plain line ID is unique across the day, by the plain ID too.
// A plain ID that appears in more than one chunk is ambiguous and is not indexed, so a proposal
// citing it is rejected rather than matched to the wrong chunk.
func BuildLineIndex(ts []CleanTranscript) (LineIndex, error) {
	idx := make(LineIndex)
	ambiguous := map[string]bool{}
	for _, t := range ts {
		for _, l := range t.Lines {
			if strings.TrimSpace(l.ID) == "" {
				return nil, fmt.Errorf("evidence: empty line id in session %s", t.SessionID)
			}
			il := IndexedLine{
				Line:           l,
				SessionID:      t.SessionID,
				ChunkID:        t.ChunkID,
				ChunkStartedAt: t.StartedAt,
			}
			if q := QualifiedLineID(t.ChunkID, l.ID); q != l.ID {
				idx[q] = il
			}
			if prev, seen := idx[l.ID]; seen && prev.ChunkID != t.ChunkID {
				ambiguous[l.ID] = true
			}
			if !ambiguous[l.ID] {
				idx[l.ID] = il
			}
		}
	}
	for id := range ambiguous {
		delete(idx, id)
	}
	return idx, nil
}

// CheckedEvidence is the validated evidence payload stored on a v4 record.
type CheckedEvidence struct {
	SessionID      string    `json:"session_id"`
	LineIDs        []string  `json:"line_ids"`
	Words          string    `json:"words"`
	StartSec       float64   `json:"start_sec"`
	EndSec         float64   `json:"end_sec"`
	ChunkStartedAt time.Time `json:"-"`
}

// IsRedacted reports whether a line was redacted as personal talk.
func (l CleanLine) IsRedacted() bool {
	return l.Redacted || strings.EqualFold(l.Label, "NOT_BUSINESS")
}

// CheckLines enforces ADR-021 for v4 line-cited records:
//   - lineIDs must be non-empty, and every ID must exist in idx and not be redacted;
//   - words (normalized, tag stripped) must have at least MinEvidenceRunes base letters/digits
//     and appear verbatim inside at least one cited line.
//
// Returns CheckedEvidence with min StartSec / max EndSec across the cited lines, or an error.
func CheckLines(idx LineIndex, lineIDs []string, words string) (CheckedEvidence, error) {
	if len(lineIDs) == 0 {
		return CheckedEvidence{}, fmt.Errorf("evidence: missing line_ids")
	}
	cleanWords := NormSpace(StripTag(words))
	if LetterOrDigitCount(cleanWords) < MinEvidenceRunes {
		return CheckedEvidence{}, fmt.Errorf("evidence: words too short")
	}
	var (
		foundText      bool
		sessionID      string
		chunkStartedAt time.Time
		startSec       float64
		endSec         float64
		seen           = make(map[string]bool, len(lineIDs))
		dedupIDs       = make([]string, 0, len(lineIDs))
	)
	for i, id := range lineIDs {
		il, ok := idx[id]
		if !ok {
			return CheckedEvidence{}, fmt.Errorf("evidence: unknown line id %q", id)
		}
		if il.Line.IsRedacted() {
			return CheckedEvidence{}, fmt.Errorf("evidence: redacted line %q", id)
		}
		if !seen[id] {
			seen[id] = true
			dedupIDs = append(dedupIDs, id)
		}
		if i == 0 {
			sessionID = il.SessionID
			chunkStartedAt = il.ChunkStartedAt
			startSec = il.Line.StartSec
			endSec = il.Line.EndSec
		} else {
			if il.Line.StartSec < startSec {
				startSec = il.Line.StartSec
			}
			if il.Line.EndSec > endSec {
				endSec = il.Line.EndSec
			}
		}
		lineNorm := NormSpace(StripTag(il.Line.Text))
		if strings.Contains(lineNorm, cleanWords) {
			foundText = true
		}
	}
	if !foundText {
		return CheckedEvidence{}, fmt.Errorf("evidence: words not found in cited line(s)")
	}
	return CheckedEvidence{
		SessionID:      sessionID,
		LineIDs:        dedupIDs,
		Words:          TruncateRunes(cleanWords, MaxExcerptRunes),
		StartSec:       startSec,
		EndSec:         endSec,
		ChunkStartedAt: chunkStartedAt,
	}, nil
}

// HasConfirmingLine reports whether confirmingLineID cites a real, non-redacted shopkeeper/owner
// line in idx (ADR-017, ADR-021).
func HasConfirmingLine(idx LineIndex, confirmingLineID string) bool {
	if strings.TrimSpace(confirmingLineID) == "" {
		return false
	}
	il, ok := idx[confirmingLineID]
	if !ok || il.Line.IsRedacted() {
		return false
	}
	role := strings.ToLower(strings.TrimSpace(il.Line.Role))
	return role == "shopkeeper" || role == "owner"
}
