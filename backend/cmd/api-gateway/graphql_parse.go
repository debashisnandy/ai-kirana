package main

import (
	"encoding/json"
	"strconv"
	"strings"
)

type gqlReq struct {
	Query         string         `json:"query"`
	Variables     map[string]any `json:"variables"`
	OperationName string         `json:"operationName"`
}

var publicFields = map[string]bool{
	"login":              true,
	"signInWithGoogle":   true,
	"signInWithPassword": true,
	"registerShop":       true,
}

// mutationFields are every GraphQL mutation in schema.graphqls (v3 + v4).
// The agent role gets FORBIDDEN on every non-public mutation.
var mutationFields = map[string]bool{
	"registerDevice":      true,
	"createUploadSession": true,
	"markKhataPaid":       true,
	"confirmExtraction":   true,
	"dismissExtraction":   true,
	"updateKhataEntry":    true,
	"setDemandStatus":     true,
	"triggerProcessing":   true,
	"sendChatMessage":     true,
	"updateShopSettings":  true,
	"deleteSession":       true,
	"approveAllClear":     true,
	"selectCustomer":      true,
	"addCustomer":         true,
	"addCustomerLabel":    true,
	"signInWithGoogle":    true,
	"signInWithPassword":  true,
	"registerShop":        true,
	"login":               true,
}

var rootFields = []string{
	// Mutations (v3 + v4)
	"triggerProcessing", "markKhataPaid", "confirmExtraction", "dismissExtraction",
	"updateKhataEntry", "setDemandStatus", "registerDevice", "createUploadSession",
	"sendChatMessage", "updateShopSettings", "deleteSession",
	"approveAllClear", "selectCustomer", "addCustomerLabel", "addCustomer",
	"signInWithGoogle", "signInWithPassword", "registerShop", "login",
	// Queries (v3 + v4)
	"processingStatus", "improvementScore", "customerDues", "demandBoard",
	"feedbackBoard", "khataLedger", "needsReview", "chatHistory", "transcripts",
	"dailySummaries", "customers", "heatmap", "dashboard", "sessions", "session",
	"devices", "chunks", "reports", "report", "shop", "me",
}

var demandStatuses = map[string]bool{"OPEN": true, "FULFILLED": true, "DISMISSED": true}

// cleanQuery strips #-comments and string literals so dispatch cannot be fooled by them.
func cleanQuery(q string) string {
	var b strings.Builder
	inStr := false
	for i := 0; i < len(q); i++ {
		c := q[i]
		if inStr {
			if c == '\\' && i+1 < len(q) {
				i++
				continue
			}
			if c == '"' {
				inStr = false
			}
			continue
		}
		if c == '"' {
			inStr = true
			b.WriteByte(' ')
			continue
		}
		if c == '#' {
			for i < len(q) && q[i] != '\n' {
				i++
			}
			b.WriteByte(' ')
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// RootField returns the earliest root field name inside the operation selection set, or "".
func RootField(q string) string {
	clean := cleanQuery(q)
	// Skip operation header (e.g., `mutation Foo($shopId: ID!)`) up to the first '{'.
	search := clean
	if brace := strings.IndexByte(clean, '{'); brace >= 0 {
		search = clean[brace+1:]
	}
	best, bestIdx := "", -1
	for _, f := range rootFields {
		idx := strings.Index(search, f)
		for idx >= 0 {
			beforeOK := idx == 0 || !isIdentChar(search[idx-1])
			after := idx + len(f)
			afterOK := after >= len(search) || !isIdentChar(search[after])
			if beforeOK && afterOK {
				if bestIdx == -1 || idx < bestIdx || (idx == bestIdx && len(f) > len(best)) {
					best, bestIdx = f, idx
				}
				break
			}
			next := strings.Index(search[idx+1:], f)
			if next < 0 {
				break
			}
			idx = idx + 1 + next
		}
	}
	return best
}

func isIdentChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_'
}

func parseValue(tok string, vars map[string]any) any {
	tok = strings.TrimSpace(tok)
	if tok == "" || tok == "null" {
		return nil
	}
	if strings.HasPrefix(tok, "$") {
		return vars[strings.TrimPrefix(tok, "$")]
	}
	if strings.HasPrefix(tok, "\"") {
		var s string
		if err := json.Unmarshal([]byte(tok), &s); err == nil {
			return s
		}
		return strings.Trim(tok, "\"")
	}
	if strings.HasPrefix(tok, "{") && strings.HasSuffix(tok, "}") {
		inner := strings.TrimSpace(tok[1 : len(tok)-1])
		m := map[string]any{}
		for _, part := range splitTop(inner) {
			kv := strings.SplitN(part, ":", 2)
			if len(kv) == 2 {
				m[strings.TrimSpace(kv[0])] = parseValue(kv[1], vars)
			}
		}
		return m
	}
	if tok == "true" {
		return true
	}
	if tok == "false" {
		return false
	}
	if n, err := strconv.ParseFloat(tok, 64); err == nil {
		return n
	}
	return tok
}

func splitTop(s string) []string {
	var out []string
	depth := 0
	inStr := false
	start := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inStr {
			if c == '\\' && i+1 < len(s) {
				i++
				continue
			}
			if c == '"' {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '(', '{', '[':
			depth++
		case ')', '}', ']':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	out = append(out, s[start:])
	return out
}

// ParseArgs extracts field(...) arguments from query and resolves variables/literals.
func ParseArgs(q, field string, vars map[string]any) map[string]any {
	out := map[string]any{}
	if field == "" {
		return out
	}
	// Search after the first '{' so operation names don't match.
	search := q
	if brace := strings.IndexByte(q, '{'); brace >= 0 {
		search = q[brace+1:]
	}
	idx := -1
	pos := 0
	for pos < len(search) {
		rel := strings.Index(search[pos:], field)
		if rel < 0 {
			break
		}
		cand := pos + rel
		beforeOK := cand == 0 || !isIdentChar(search[cand-1])
		after := cand + len(field)
		afterOK := after >= len(search) || !isIdentChar(search[after])
		if beforeOK && afterOK {
			idx = cand
			break
		}
		pos = cand + 1
	}
	if idx < 0 {
		return out
	}
	rest := strings.TrimLeft(search[idx+len(field):], " \t\r\n")
	if !strings.HasPrefix(rest, "(") {
		return out
	}
	depth := 0
	inStr := false
	end := -1
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		if inStr {
			if c == '\\' && i+1 < len(rest) {
				i++
				continue
			}
			if c == '"' {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				end = i
			}
		}
		if end >= 0 {
			break
		}
	}
	if end < 0 {
		return out
	}
	inner := rest[1:end]
	for _, part := range splitTop(inner) {
		kv := strings.SplitN(part, ":", 2)
		if len(kv) != 2 {
			continue
		}
		out[strings.TrimSpace(kv[0])] = parseValue(kv[1], vars)
	}
	return out
}

func badDateArg(args, vars map[string]any) bool {
	for _, m := range []map[string]any{args, vars} {
		for _, k := range []string{"date", "from", "to"} {
			if x, ok := m[k]; ok && x != nil {
				if _, isStr := x.(string); !isStr {
					return true
				}
			}
		}
	}
	return false
}

func argStr(args, vars map[string]any, k string) string {
	if s, ok := args[k].(string); ok && s != "" {
		return s
	}
	return str(vars, k)
}

func argBool(args, vars map[string]any, k string) bool {
	if b, ok := args[k].(bool); ok {
		return b
	}
	if b, ok := vars[k].(bool); ok {
		return b
	}
	return false
}

func argInt(args, vars map[string]any, k string) int {
	if f, ok := args[k].(float64); ok {
		return int(f)
	}
	if f, ok := vars[k].(float64); ok {
		return int(f)
	}
	return 0
}

func argF64(args, vars map[string]any, k string) *float64 {
	if args != nil {
		if x, ok := args[k].(float64); ok {
			return &x
		}
		if args[k] == nil {
			if _, present := args[k]; present {
				return nil
			}
		}
	}
	return fnum(vars, k)
}

func str(v map[string]any, k string) string {
	if x, ok := v[k].(string); ok {
		return x
	}
	return ""
}

func fnum(v map[string]any, k string) *float64 {
	if x, ok := v[k].(float64); ok {
		return &x
	}
	return nil
}
