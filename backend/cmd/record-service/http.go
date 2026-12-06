package main

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"voice-book-keeper/backend/internal/db"
)

var idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$`)

type decisionActor struct {
	UserID string `json:"userId"`
	Role   string `json:"role"`
}

type decisionRequest struct {
	ShopID      string        `json:"shopId"`
	Actor       decisionActor `json:"actor"`
	RecordID    string        `json:"recordId,omitempty"`
	Kind        string        `json:"kind,omitempty"`
	CustomerID  string        `json:"customerId,omitempty"`
	AmountPaise *int64        `json:"amountPaise,omitempty"`
	DueHint     *string       `json:"dueHint,omitempty"`
	Status      string        `json:"status,omitempty"`
	Name        string        `json:"name,omitempty"`
	Label       string        `json:"label,omitempty"`
	hasDueHint  bool
}

type decisionResponse struct {
	OK       bool  `json:"ok"`
	Affected int64 `json:"affected"`
	AuditID  int64 `json:"auditId,omitempty"`
}

type maskTerm struct {
	Text string `json:"text"`
	Kind string `json:"kind"`
}

type maskTermsResponse struct {
	ShopID string     `json:"shopId"`
	Terms  []maskTerm `json:"terms"`
}

type httpError struct {
	status  int
	code    string
	message string
}

func (e *httpError) Error() string { return e.message }

// Handler returns the HTTP mux for record-service: public /health and /healthz probes plus
// token-protected /internal/v1/decisions/* and /internal/v1/shops/{id}/mask-terms endpoints.
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	health := func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
	}
	mux.HandleFunc("/health", health)
	mux.HandleFunc("/healthz", health)
	mux.HandleFunc("/internal/v1/decisions/", s.handleDecision)
	mux.HandleFunc("/internal/v1/shops/", s.handleShopInternal)
	return mux
}

func (s *Service) checkInternalToken(r *http.Request) bool {
	if s.InternalToken == "" {
		return true
	}
	got := r.Header.Get("X-Internal-Token")
	return len(got) == len(s.InternalToken) && subtle.ConstantTimeCompare([]byte(got), []byte(s.InternalToken)) == 1
}

func (s *Service) handleShopInternal(w http.ResponseWriter, r *http.Request) {
	if !s.checkInternalToken(r) {
		writeErr(w, http.StatusUnauthorized, "UNAUTHENTICATED", "invalid internal token")
		return
	}
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "GET required")
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/internal/v1/shops/")
	parts := strings.Split(rest, "/")
	if len(parts) != 2 || parts[1] != "mask-terms" || !idPattern.MatchString(parts[0]) {
		writeErr(w, http.StatusNotFound, "NOT_FOUND", "unknown route")
		return
	}
	shopID := parts[0]

	terms := []maskTerm{}
	seen := map[string]bool{}
	err := db.WithScope(r.Context(), s.DB, db.Scope{ShopID: shopID, Role: s.Role}, func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), `SELECT name, alternative_names FROM customers ORDER BY id`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var name string
			var alts []string
			if err := rows.Scan(&name, &alts); err != nil {
				return err
			}
			add := func(text, kind string) {
				text = strings.TrimSpace(text)
				if text == "" || len(terms) >= 5000 {
					return
				}
				key := kind + "\x00" + text
				if !seen[key] {
					seen[key] = true
					terms = append(terms, maskTerm{Text: text, Kind: kind})
				}
			}
			add(name, "CUSTOMER_NAME")
			for _, a := range alts {
				add(a, "CUSTOMER_LABEL")
			}
		}
		return rows.Err()
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "INTERNAL", "failed to load mask terms")
		return
	}
	sort.Slice(terms, func(i, j int) bool {
		if terms[i].Kind != terms[j].Kind {
			return terms[i].Kind < terms[j].Kind
		}
		return terms[i].Text < terms[j].Text
	})
	writeJSON(w, http.StatusOK, maskTermsResponse{ShopID: shopID, Terms: terms})
}

func (s *Service) handleDecision(w http.ResponseWriter, r *http.Request) {
	if !s.checkInternalToken(r) {
		writeErr(w, http.StatusUnauthorized, "UNAUTHENTICATED", "invalid internal token")
		return
	}
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "POST required")
		return
	}
	action := strings.TrimPrefix(r.URL.Path, "/internal/v1/decisions/")
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "BAD_REQUEST", "failed to read body")
		return
	}
	req, err := decodeDecisionRequest(raw)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	if !idPattern.MatchString(req.ShopID) || !idPattern.MatchString(req.Actor.UserID) {
		writeErr(w, http.StatusBadRequest, "BAD_REQUEST", "invalid shopId or actor.userId")
		return
	}
	if req.Actor.Role != "OWNER" && req.Actor.Role != "STAFF" {
		writeErr(w, http.StatusForbidden, "FORBIDDEN", "role must be OWNER or STAFF")
		return
	}

	var resp decisionResponse
	err = db.WithScope(r.Context(), s.DB, db.Scope{ShopID: req.ShopID, Role: s.Role}, func(tx pgx.Tx) error {
		var (
			affected int64
			recordID *string
			oldVal   any
			newVal   any
			derr     error
		)
		switch action {
		case "approve":
			affected, recordID, oldVal, newVal, derr = s.actApprove(r, tx, req)
		case "reject":
			affected, recordID, oldVal, newVal, derr = s.actReject(r, tx, req)
		case "approve-all-clear":
			affected, oldVal, newVal, derr = s.actApproveAllClear(r, tx, req)
		case "select-customer":
			affected, recordID, oldVal, newVal, derr = s.actSelectCustomer(r, tx, req)
		case "update-khata":
			affected, recordID, oldVal, newVal, derr = s.actUpdateKhata(r, tx, req)
		case "mark-paid":
			affected, recordID, oldVal, newVal, derr = s.actMarkPaid(r, tx, req)
		case "set-demand-status":
			affected, recordID, oldVal, newVal, derr = s.actSetDemandStatus(r, tx, req)
		case "add-customer":
			affected, recordID, oldVal, newVal, derr = s.actAddCustomer(r, tx, req)
		case "add-customer-label":
			affected, recordID, oldVal, newVal, derr = s.actAddCustomerLabel(r, tx, req)
		default:
			return &httpError{status: http.StatusNotFound, code: "NOT_FOUND", message: "unknown action"}
		}
		if derr != nil {
			return derr
		}
		auditID, aerr := writeAudit(r, tx, req.ShopID, req.Actor.UserID, action, recordID, oldVal, newVal)
		if aerr != nil {
			return aerr
		}
		resp = decisionResponse{OK: true, Affected: affected, AuditID: auditID}
		return nil
	})
	if err != nil {
		var he *httpError
		if errors.As(err, &he) {
			writeErr(w, he.status, he.code, he.message)
			return
		}
		writeErr(w, http.StatusInternalServerError, "INTERNAL", "decision failed")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func decodeDecisionRequest(raw []byte) (decisionRequest, error) {
	var req decisionRequest
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		return req, fmt.Errorf("invalid JSON: %v", err)
	}
	if dec.More() {
		return req, errors.New("trailing JSON data")
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err == nil {
		_, req.hasDueHint = keys["dueHint"]
	}
	return req, nil
}

func writeAudit(r *http.Request, tx pgx.Tx, shopID, actor, action string, recordID *string, oldVal, newVal any) (int64, error) {
	var oldJSON, newJSON []byte
	var err error
	if oldVal != nil {
		if oldJSON, err = json.Marshal(oldVal); err != nil {
			return 0, err
		}
	}
	if newVal != nil {
		if newJSON, err = json.Marshal(newVal); err != nil {
			return 0, err
		}
	}
	var id int64
	err = tx.QueryRow(r.Context(), `
		INSERT INTO audit_log (shop_id, actor, action, record_id, old_value, new_value)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id`,
		shopID, actor, action, recordID, oldJSON, newJSON).Scan(&id)
	return id, err
}

func (s *Service) actApprove(r *http.Request, tx pgx.Tx, req decisionRequest) (int64, *string, any, any, error) {
	if !idPattern.MatchString(req.RecordID) {
		return 0, nil, nil, nil, &httpError{http.StatusBadRequest, "BAD_REQUEST", "recordId required"}
	}
	rid := req.RecordID
	switch req.Kind {
	case "KHATA":
		var status string
		var customerID *string
		var amountPaise *int64
		var reasons []string
		err := tx.QueryRow(r.Context(), `
			SELECT status, customer_id, amount_paise, review_reasons
			FROM khata_entries WHERE id = $1`, rid).Scan(&status, &customerID, &amountPaise, &reasons)
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, nil, nil, nil, &httpError{http.StatusNotFound, "NOT_FOUND", "khata entry not found"}
		}
		if err != nil {
			return 0, nil, nil, nil, err
		}
		if len(reasons) > 0 || customerID == nil || amountPaise == nil {
			return 0, nil, nil, nil, &httpError{http.StatusConflict, "REVIEW_REQUIRED", "resolve open review reasons before approving"}
		}
		tag, err := tx.Exec(r.Context(), `
			UPDATE khata_entries
			SET status = 'APPROVED', decided_by = $1, decided_at = $2
			WHERE id = $3`, req.Actor.UserID, s.now(), rid)
		if err != nil {
			return 0, nil, nil, nil, err
		}
		return tag.RowsAffected(), &rid, map[string]any{"status": status}, map[string]any{"status": "APPROVED"}, nil

	case "DEMAND":
		tag, err := tx.Exec(r.Context(), `UPDATE demand_signals SET needs_review = false WHERE id = $1`, rid)
		if err != nil {
			return 0, nil, nil, nil, err
		}
		if tag.RowsAffected() == 0 {
			return 0, nil, nil, nil, &httpError{http.StatusNotFound, "NOT_FOUND", "demand signal not found"}
		}
		return tag.RowsAffected(), &rid, nil, map[string]any{"needs_review": false}, nil

	case "FEEDBACK":
		tag, err := tx.Exec(r.Context(), `UPDATE feedback_entries SET status = 'APPROVED', needs_review = false WHERE id = $1`, rid)
		if err != nil {
			return 0, nil, nil, nil, err
		}
		if tag.RowsAffected() == 0 {
			return 0, nil, nil, nil, &httpError{http.StatusNotFound, "NOT_FOUND", "feedback entry not found"}
		}
		return tag.RowsAffected(), &rid, nil, map[string]any{"status": "APPROVED"}, nil

	default:
		return 0, nil, nil, nil, &httpError{http.StatusBadRequest, "BAD_REQUEST", "kind must be KHATA, DEMAND, or FEEDBACK"}
	}
}

func (s *Service) actReject(r *http.Request, tx pgx.Tx, req decisionRequest) (int64, *string, any, any, error) {
	if !idPattern.MatchString(req.RecordID) {
		return 0, nil, nil, nil, &httpError{http.StatusBadRequest, "BAD_REQUEST", "recordId required"}
	}
	rid := req.RecordID
	switch req.Kind {
	case "KHATA":
		tag, err := tx.Exec(r.Context(), `
			UPDATE khata_entries SET status = 'REJECTED', decided_by = $1, decided_at = $2 WHERE id = $3`,
			req.Actor.UserID, s.now(), rid)
		if err != nil {
			return 0, nil, nil, nil, err
		}
		if tag.RowsAffected() == 0 {
			return 0, nil, nil, nil, &httpError{http.StatusNotFound, "NOT_FOUND", "khata entry not found"}
		}
		return tag.RowsAffected(), &rid, nil, map[string]any{"status": "REJECTED"}, nil

	case "DEMAND":
		tag, err := tx.Exec(r.Context(), `UPDATE demand_signals SET status = 'DISMISSED', needs_review = false WHERE id = $1`, rid)
		if err != nil {
			return 0, nil, nil, nil, err
		}
		if tag.RowsAffected() == 0 {
			return 0, nil, nil, nil, &httpError{http.StatusNotFound, "NOT_FOUND", "demand signal not found"}
		}
		return tag.RowsAffected(), &rid, nil, map[string]any{"status": "DISMISSED"}, nil

	case "FEEDBACK":
		tag, err := tx.Exec(r.Context(), `UPDATE feedback_entries SET status = 'REJECTED', needs_review = false WHERE id = $1`, rid)
		if err != nil {
			return 0, nil, nil, nil, err
		}
		if tag.RowsAffected() == 0 {
			return 0, nil, nil, nil, &httpError{http.StatusNotFound, "NOT_FOUND", "feedback entry not found"}
		}
		return tag.RowsAffected(), &rid, nil, map[string]any{"status": "REJECTED"}, nil

	default:
		return 0, nil, nil, nil, &httpError{http.StatusBadRequest, "BAD_REQUEST", "kind must be KHATA, DEMAND, or FEEDBACK"}
	}
}

func (s *Service) actApproveAllClear(r *http.Request, tx pgx.Tx, req decisionRequest) (int64, any, any, error) {
	tag, err := tx.Exec(r.Context(), `
		UPDATE khata_entries
		SET status = 'APPROVED', decided_by = $1, decided_at = $2
		WHERE status = 'PENDING'
		  AND cardinality(review_reasons) = 0
		  AND customer_id IS NOT NULL
		  AND amount_paise IS NOT NULL`,
		req.Actor.UserID, s.now())
	if err != nil {
		return 0, nil, nil, err
	}
	return tag.RowsAffected(), nil, map[string]any{"approved": tag.RowsAffected()}, nil
}

func (s *Service) actSelectCustomer(r *http.Request, tx pgx.Tx, req decisionRequest) (int64, *string, any, any, error) {
	if !idPattern.MatchString(req.RecordID) || !idPattern.MatchString(req.CustomerID) {
		return 0, nil, nil, nil, &httpError{http.StatusBadRequest, "BAD_REQUEST", "recordId and customerId required"}
	}
	var exists bool
	if err := tx.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM customers WHERE id = $1)`, req.CustomerID).Scan(&exists); err != nil {
		return 0, nil, nil, nil, err
	}
	if !exists {
		return 0, nil, nil, nil, &httpError{http.StatusNotFound, "NOT_FOUND", "customer not found"}
	}
	tag, err := tx.Exec(r.Context(), `
		UPDATE khata_entries
		SET customer_id = $1,
		    review_reasons = array_remove(review_reasons, 'SAME_NAME'),
		    candidates = '[]'::jsonb
		WHERE id = $2`,
		req.CustomerID, req.RecordID)
	if err != nil {
		return 0, nil, nil, nil, err
	}
	if tag.RowsAffected() == 0 {
		return 0, nil, nil, nil, &httpError{http.StatusNotFound, "NOT_FOUND", "khata entry not found"}
	}
	rid := req.RecordID
	return tag.RowsAffected(), &rid, nil, map[string]any{"customer_id": req.CustomerID}, nil
}

func (s *Service) actUpdateKhata(r *http.Request, tx pgx.Tx, req decisionRequest) (int64, *string, any, any, error) {
	if !idPattern.MatchString(req.RecordID) {
		return 0, nil, nil, nil, &httpError{http.StatusBadRequest, "BAD_REQUEST", "recordId required"}
	}
	if req.AmountPaise != nil && *req.AmountPaise < 0 {
		return 0, nil, nil, nil, &httpError{http.StatusBadRequest, "BAD_REQUEST", "amountPaise must be >= 0"}
	}
	var oldAmt *int64
	var oldHint *string
	err := tx.QueryRow(r.Context(), `SELECT amount_paise, due_hint FROM khata_entries WHERE id = $1`, req.RecordID).Scan(&oldAmt, &oldHint)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil, nil, nil, &httpError{http.StatusNotFound, "NOT_FOUND", "khata entry not found"}
	}
	if err != nil {
		return 0, nil, nil, nil, err
	}
	newAmt := oldAmt
	if req.AmountPaise != nil {
		newAmt = req.AmountPaise
	}
	newHint := oldHint
	if req.hasDueHint {
		newHint = req.DueHint
	}
	var tagRows int64
	if req.AmountPaise != nil {
		tag, err := tx.Exec(r.Context(), `
			UPDATE khata_entries
			SET amount_paise = $1,
			    due_hint = $2,
			    review_reasons = array_remove(review_reasons, 'UNCLEAR_AMOUNT')
			WHERE id = $3`, newAmt, newHint, req.RecordID)
		if err != nil {
			return 0, nil, nil, nil, err
		}
		tagRows = tag.RowsAffected()
	} else {
		tag, err := tx.Exec(r.Context(), `UPDATE khata_entries SET due_hint = $1 WHERE id = $2`, newHint, req.RecordID)
		if err != nil {
			return 0, nil, nil, nil, err
		}
		tagRows = tag.RowsAffected()
	}
	rid := req.RecordID
	return tagRows, &rid, map[string]any{"amount_paise": oldAmt, "due_hint": oldHint}, map[string]any{"amount_paise": newAmt, "due_hint": newHint}, nil
}

func (s *Service) actMarkPaid(r *http.Request, tx pgx.Tx, req decisionRequest) (int64, *string, any, any, error) {
	if !idPattern.MatchString(req.RecordID) {
		return 0, nil, nil, nil, &httpError{http.StatusBadRequest, "BAD_REQUEST", "recordId required"}
	}
	if req.AmountPaise != nil && *req.AmountPaise < 0 {
		return 0, nil, nil, nil, &httpError{http.StatusBadRequest, "BAD_REQUEST", "amountPaise must be >= 0"}
	}
	var status string
	var amt, oldPaid *int64
	err := tx.QueryRow(r.Context(), `SELECT status, amount_paise, paid_paise FROM khata_entries WHERE id = $1`, req.RecordID).Scan(&status, &amt, &oldPaid)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil, nil, nil, &httpError{http.StatusNotFound, "NOT_FOUND", "khata entry not found"}
	}
	if err != nil {
		return 0, nil, nil, nil, err
	}
	if status != "APPROVED" {
		return 0, nil, nil, nil, &httpError{http.StatusConflict, "NOT_APPROVED", "approve the entry before marking it paid"}
	}
	paid := req.AmountPaise
	if paid == nil {
		paid = amt
	}
	tag, err := tx.Exec(r.Context(), `UPDATE khata_entries SET paid_paise = $1 WHERE id = $2`, paid, req.RecordID)
	if err != nil {
		return 0, nil, nil, nil, err
	}
	rid := req.RecordID
	return tag.RowsAffected(), &rid, map[string]any{"paid_paise": oldPaid}, map[string]any{"paid_paise": paid}, nil
}

func (s *Service) actSetDemandStatus(r *http.Request, tx pgx.Tx, req decisionRequest) (int64, *string, any, any, error) {
	if !idPattern.MatchString(req.RecordID) {
		return 0, nil, nil, nil, &httpError{http.StatusBadRequest, "BAD_REQUEST", "recordId required"}
	}
	if req.Status != "OPEN" && req.Status != "FULFILLED" && req.Status != "DISMISSED" {
		return 0, nil, nil, nil, &httpError{http.StatusBadRequest, "BAD_REQUEST", "invalid demand status"}
	}
	var oldStatus string
	err := tx.QueryRow(r.Context(), `SELECT status FROM demand_signals WHERE id = $1`, req.RecordID).Scan(&oldStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil, nil, nil, &httpError{http.StatusNotFound, "NOT_FOUND", "demand signal not found"}
	}
	if err != nil {
		return 0, nil, nil, nil, err
	}
	tag, err := tx.Exec(r.Context(), `UPDATE demand_signals SET status = $1, needs_review = false WHERE id = $2`, req.Status, req.RecordID)
	if err != nil {
		return 0, nil, nil, nil, err
	}
	rid := req.RecordID
	return tag.RowsAffected(), &rid, map[string]any{"status": oldStatus}, map[string]any{"status": req.Status}, nil
}

func (s *Service) actAddCustomer(r *http.Request, tx pgx.Tx, req decisionRequest) (int64, *string, any, any, error) {
	name := strings.TrimSpace(req.Name)
	if len(name) == 0 || len(name) > 200 {
		return 0, nil, nil, nil, &httpError{http.StatusBadRequest, "BAD_REQUEST", "name must be 1–200 chars"}
	}
	label := strings.TrimSpace(req.Label)
	alts := []string{}
	if label != "" {
		if len(label) > 100 {
			return 0, nil, nil, nil, &httpError{http.StatusBadRequest, "BAD_REQUEST", "label too long"}
		}
		alts = append(alts, label)
	}
	cid := newRandID("cus")
	tag, err := tx.Exec(r.Context(), `
		INSERT INTO customers (id, shop_id, name, alternative_names)
		VALUES ($1, $2, $3, $4)`, cid, req.ShopID, name, alts)
	if err != nil {
		return 0, nil, nil, nil, err
	}
	return tag.RowsAffected(), &cid, nil, map[string]any{"customer_id": cid}, nil
}

func (s *Service) actAddCustomerLabel(r *http.Request, tx pgx.Tx, req decisionRequest) (int64, *string, any, any, error) {
	if !idPattern.MatchString(req.CustomerID) {
		return 0, nil, nil, nil, &httpError{http.StatusBadRequest, "BAD_REQUEST", "customerId required"}
	}
	label := strings.TrimSpace(req.Label)
	if len(label) == 0 || len(label) > 100 {
		return 0, nil, nil, nil, &httpError{http.StatusBadRequest, "BAD_REQUEST", "label must be 1–100 chars"}
	}
	var alts []string
	err := tx.QueryRow(r.Context(), `SELECT alternative_names FROM customers WHERE id = $1`, req.CustomerID).Scan(&alts)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil, nil, nil, &httpError{http.StatusNotFound, "NOT_FOUND", "customer not found"}
	}
	if err != nil {
		return 0, nil, nil, nil, err
	}
	for _, a := range alts {
		if strings.EqualFold(a, label) {
			cid := req.CustomerID
			return 1, &cid, nil, map[string]any{"customer_id": cid}, nil
		}
	}
	updated := append(append([]string(nil), alts...), label)
	tag, err := tx.Exec(r.Context(), `UPDATE customers SET alternative_names = $1 WHERE id = $2`, updated, req.CustomerID)
	if err != nil {
		return 0, nil, nil, nil, err
	}
	cid := req.CustomerID
	return tag.RowsAffected(), &cid, nil, map[string]any{"customer_id": cid}, nil
}

func newRandID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return prefix + "-" + hex.EncodeToString(b)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, errCode, msg string) {
	writeJSON(w, code, map[string]any{"error": map[string]any{"code": errCode, "message": msg}})
}
