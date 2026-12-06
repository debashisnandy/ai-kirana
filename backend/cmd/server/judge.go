package main

import (
	"errors"
	"log"
	"net/http"
	"strings"

	"voice-book-keeper/backend/internal/auth"
	"voice-book-keeper/backend/internal/identity"
	"voice-book-keeper/backend/internal/store"
)

// ensureJudge provisions an owner and shop once per configured Identity Platform UID.
// Startup calls this before the server starts accepting requests.
func (a *App) ensureJudge() (string, error) {
	if !a.Judge.Enabled() {
		return "", nil
	}
	if u := a.S.UserByPasswordUID(a.Judge.UID); u != nil {
		if !a.isConfiguredJudge(u) || u.Role != auth.RoleOwner || a.S.Shops[u.ShopID] == nil {
			return "", errors.New("configured judge does not match the persisted owner and shop")
		}
		return u.ShopID, nil
	}
	if a.S.UserByGoogleUID(a.Judge.UID) != nil {
		return "", errors.New("judge Identity Platform UID already belongs to a Google owner")
	}
	for _, u := range a.S.Users {
		if strings.EqualFold(u.Email, a.Judge.Email) {
			return "", errors.New("judge email already belongs to an account")
		}
	}
	owner := &store.User{Email: a.Judge.Email, PasswordUID: a.Judge.UID}
	shop := RegisterInput{ShopName: "Galla Demo Shop", OwnerName: "Demo Owner", Language: "en-IN", Timezone: DefaultTimezone}
	return a.createShop(owner, shop).ShopID, nil
}

func (a *App) isConfiguredJudge(u *store.User) bool {
	return a.Judge.Enabled() && u.PasswordUID == a.Judge.UID && strings.EqualFold(u.Email, a.Judge.Email)
}

func (a *App) passwordSignIn(w http.ResponseWriter, r *http.Request, tok string) {
	if a.Identity == nil {
		gqlErr(w, "email sign-in is unavailable", "UNAVAILABLE")
		return
	}
	if !a.Judge.Enabled() {
		gqlErr(w, "invalid email sign-in", "UNAUTHENTICATED")
		return
	}
	c, err := a.Identity.VerifyPassword(r.Context(), tok)
	if errors.Is(err, identity.ErrKeysUnavailable) {
		log.Printf("email sign-in: %v", err)
		gqlErr(w, "sign-in temporarily unavailable, retry", "UNAVAILABLE")
		return
	}
	if err != nil || c.UID != a.Judge.UID || !strings.EqualFold(c.Email, a.Judge.Email) {
		gqlErr(w, "invalid email sign-in", "UNAUTHENTICATED")
		return
	}
	a.S.Mu.RLock()
	defer a.S.Mu.RUnlock()
	if u := a.S.UserByPasswordUID(c.UID); u != nil && a.isConfiguredJudge(u) && u.Role == auth.RoleOwner {
		if payload := a.authPayload(u); payload != nil {
			jw(w, 200, map[string]any{"data": map[string]any{"signInWithPassword": payload}})
			return
		}
	}
	gqlErr(w, "invalid email sign-in", "UNAUTHENTICATED")
}
