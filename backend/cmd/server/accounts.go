package main

// Accounts (execution-plan v3 P6, §3.2–§3.3): Google sign-in and shop registration for owners,
// the read-only agent service account, and removal of the pre-v3 default account.
//
// Rules: there is no default or seeded account; owners are found by Identity Platform uid; the
// agent account can read one shop and never mutate; registration creates exactly one shop per
// uid. Must never: echo tokens, passwords or hashes in errors or logs.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"voice-book-keeper/backend/internal/auth"
	"voice-book-keeper/backend/internal/config"
	"voice-book-keeper/backend/internal/identity"
	"voice-book-keeper/backend/internal/store"
)

// publicFields are the operations that need no session token.
var publicFields = map[string]bool{"login": true, "signInWithGoogle": true, "signInWithPassword": true, "registerShop": true}

// mutationFields are the root fields that change data. The agent role may call none of them
// (login is its auth bootstrap and is public anyway).
var mutationFields = map[string]bool{
	"registerDevice": true, "createUploadSession": true, "markKhataPaid": true, "confirmExtraction": true,
	"dismissExtraction": true, "updateKhataEntry": true, "setDemandStatus": true, "triggerProcessing": true,
	"sendChatMessage": true, "updateShopSettings": true, "deleteSession": true,
	"signInWithGoogle": true, "signInWithPassword": true, "registerShop": true, "login": true,
}

// legacyDefaultHash is the pre-v3 hash of the default owner password that every empty store
// used to get. Users with it are removed at start-up (RemoveLegacyDefaultAccounts).
const legacyDefaultHash = "5047633acd03d2bf78dd15064061bc577aabe0690f951bbc86055dc99aa90be3"

// RemoveLegacyDefaultAccounts deletes users that still have the pre-v3 default password, so a
// store persisted before v3 cannot be opened with the published login. Returns how many were
// removed. Caller holds s.Mu (or owns s exclusively).
func RemoveLegacyDefaultAccounts(s *store.MemStore) int {
	n := 0
	for k, u := range s.Users {
		if u.PassHash == legacyDefaultHash {
			delete(s.Users, k)
			n++
		}
	}
	return n
}

// agentUserKey is the store key of the agent account (one per backend).
const agentUserKey = "agent"

// EnsureAgent creates or updates the agent service account from configuration.
//
// Output: "disabled" (not configured; any stored agent account is removed so a revoked
// password stops working), "no-shop" (AGENT_SHOP_ID names no shop yet; nothing created),
// "created" or "updated". The password is re-hashed only when it changed. Caller owns s.
func EnsureAgent(s *store.MemStore, a config.Agent) string {
	if !a.Enabled() {
		delete(s.Users, agentUserKey)
		return "disabled"
	}
	if s.Shops[a.ShopID] == nil {
		delete(s.Users, agentUserKey)
		return "no-shop"
	}
	u := s.Users[agentUserKey]
	status := "updated"
	if u == nil {
		u = &store.User{ID: "user-agent"}
		s.Users[agentUserKey] = u
		status = "created"
	}
	// An owner must not be shadowed: the agent email must be unique among users.
	if other := s.UserByEmail(a.Email); other != nil && other != u {
		delete(s.Users, agentUserKey)
		return "email-taken"
	}
	u.Email, u.ShopID, u.Role, u.GoogleUID = a.Email, a.ShopID, auth.RoleAgent, ""
	if !auth.CheckPassword(a.Password, u.PassHash) || auth.NeedsRehash(u.PassHash) {
		u.PassHash = auth.HashPassword(a.Password)
	}
	return status
}

// randomID returns prefix + 12 random hex characters.
func randomID(prefix string) string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	return prefix + hex.EncodeToString(b)
}

// languages a shop may choose (RegisterShopInput.preferredLanguage).
var languages = map[string]bool{"hi-IN": true, "bn-IN": true, "en-IN": true}

// RegisterInput is the validated RegisterShopInput.
type RegisterInput struct {
	ShopName, OwnerName, Language, Timezone string
}

// ParseRegisterInput trims and validates RegisterShopInput (§3.3). Errors are BAD_USER_INPUT
// messages that name the field, never echo the value.
func ParseRegisterInput(in map[string]any) (RegisterInput, error) {
	if in == nil {
		return RegisterInput{}, errors.New("input is required")
	}
	r := RegisterInput{
		ShopName:  strings.TrimSpace(str(in, "shopName")),
		OwnerName: strings.TrimSpace(str(in, "ownerName")),
		Language:  strings.TrimSpace(str(in, "preferredLanguage")),
		Timezone:  strings.TrimSpace(str(in, "timezone")),
	}
	if r.Timezone == "" {
		r.Timezone = DefaultTimezone
	}
	var bad []string
	for name, v := range map[string]string{"shopName": r.ShopName, "ownerName": r.OwnerName} {
		if n := utf8.RuneCountInString(v); n < 1 || n > 80 || strings.ContainsAny(v, "\x00\r\n\t") {
			bad = append(bad, name+" must be 1-80 characters on one line")
		}
	}
	if !languages[r.Language] {
		bad = append(bad, "preferredLanguage must be hi-IN, bn-IN or en-IN")
	}
	if !ValidTimezone(r.Timezone) {
		bad = append(bad, "timezone must be an IANA name such as Asia/Kolkata")
	}
	if len(bad) > 0 {
		sort.Strings(bad)
		return RegisterInput{}, errors.New(strings.Join(bad, "; "))
	}
	return r, nil
}

// authPayload signs a session for u and returns the AuthPayload map, or nil if u's shop is gone.
// Caller holds a.S.Mu.
func (a *App) authPayload(u *store.User) map[string]any {
	shop := a.S.Shops[u.ShopID]
	if shop == nil {
		return nil
	}
	role := u.Role
	if role == "" {
		role = auth.RoleOwner
	}
	tok, exp := auth.Sign(auth.Claims{Sub: u.ID, Email: u.Email, ShopID: u.ShopID, Role: role})
	return map[string]any{"token": tok, "expiresAt": exp.Format(time.RFC3339), "shop": shopJSON(shop)}
}

// verifyGoogle checks an ID token. Returns a GraphQL error code and message on failure.
func (a *App) verifyGoogle(ctx context.Context, tok string) (identity.Claims, string, string) {
	if a.Identity == nil {
		return identity.Claims{}, "UNAVAILABLE", "Google sign-in is not configured"
	}
	c, err := a.Identity.Verify(ctx, tok)
	switch {
	case errors.Is(err, identity.ErrKeysUnavailable):
		log.Printf("google sign-in: %v", err)
		return identity.Claims{}, "UNAVAILABLE", "sign-in temporarily unavailable, retry"
	case err != nil:
		log.Printf("google sign-in refused: %v", err) // reason only, never the token
		return identity.Claims{}, "UNAUTHENTICATED", "invalid Google sign-in"
	}
	return c, "", ""
}

// googleOp serves signInWithGoogle and registerShop. The token is verified before the store
// lock is taken (key fetches must not block other requests).
func (a *App) googleOp(w http.ResponseWriter, r *http.Request, field string, args, vars map[string]any) {
	c, code, msg := a.verifyGoogle(r.Context(), argStr(args, vars, "idToken"))
	if code != "" {
		gqlErr(w, msg, code)
		return
	}
	var in RegisterInput
	if field == "registerShop" {
		raw, _ := args["input"].(map[string]any)
		if raw == nil {
			raw, _ = vars["input"].(map[string]any)
		}
		var err error
		if in, err = ParseRegisterInput(raw); err != nil {
			gqlErr(w, err.Error(), "BAD_USER_INPUT")
			return
		}
	}
	a.S.Mu.Lock()
	defer a.S.Mu.Unlock()
	u := a.S.UserByGoogleUID(c.UID)
	if field == "signInWithGoogle" {
		res := map[string]any{"status": "NEEDS_REGISTRATION", "auth": nil, "email": c.Email, "displayName": nilIfEmpty(c.Name)}
		if u != nil {
			if p := a.authPayload(u); p != nil {
				res["status"], res["auth"] = "SIGNED_IN", p
			}
		}
		jw(w, 200, map[string]any{"data": map[string]any{"signInWithGoogle": res}})
		return
	}
	if u == nil || a.S.Shops[u.ShopID] == nil { // idempotent: one shop per uid
		if u == nil && (a.S.UserByEmail(c.Email) != nil || a.S.UserByPasswordUID(c.UID) != nil) {
			// The agent account or an older owner already uses this email: refuse rather than
			// create a second identity for it.
			gqlErr(w, "this email already has an account", "BAD_USER_INPUT")
			return
		}
		u = a.createShop(&store.User{Email: c.Email, GoogleUID: c.UID}, in)
		defer a.persist()
		log.Printf("registered shop %s", u.ShopID)
	}
	jw(w, 200, map[string]any{"data": map[string]any{"registerShop": a.authPayload(u)}})
}

// createShop adds a shop, its owner and the default device "Counter". Caller holds a.S.Mu.
func (a *App) createShop(u *store.User, in RegisterInput) *store.User {
	shopID := randomID("shop-")
	for a.S.Shops[shopID] != nil {
		shopID = randomID("shop-")
	}
	a.S.Shops[shopID] = &store.Shop{ID: shopID, Name: in.ShopName, OwnerName: in.OwnerName,
		PreferredLanguage: in.Language, Timezone: in.Timezone, CreatedAt: time.Now()}
	u.ID, u.ShopID, u.Role = randomID("user-"), shopID, auth.RoleOwner
	a.S.Users[u.ID] = u
	dev := randomID("device-")
	a.S.Devices[dev] = &store.Device{ID: dev, ShopID: shopID, Label: "Counter"}
	return u
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// NightlyJob is one shop-day for the nightly processing run.
type NightlyJob struct{ ShopID, Date string }

// NightlyDue returns the shops whose nightly run is due at now: the shop-local time is past
// that day's run time (00:05, NightlyRun) and the day that ended has not run yet. done maps
// shop id → last date run; a shop missing from done is set to the day that just ended without
// running it (no catch-up for a day the service did not see end). Pure apart from updating done.
func NightlyDue(now time.Time, shops []*store.Shop, done map[string]string) []NightlyJob {
	var out []NightlyJob
	for _, sh := range shops {
		loc := ShopLocation(sh)
		// The run for the day that ended is the one NightlyRun would schedule from a day ago.
		// The first run after now-24h is the latest one at or before now: at 10:00 on day D it
		// is D 00:05 (for D-1); at 00:03 on D it is D-1 00:05 (for D-2).
		at, date := NightlyRun(now.Add(-24*time.Hour), loc)
		if at.After(now) { // only across a DST gap longer than a day: wait
			continue
		}
		last, seen := done[sh.ID]
		if !seen {
			done[sh.ID] = date
			continue
		}
		if last < date {
			done[sh.ID] = date
			out = append(out, NightlyJob{ShopID: sh.ID, Date: date})
		}
	}
	return out
}
