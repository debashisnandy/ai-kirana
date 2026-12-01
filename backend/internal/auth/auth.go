package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var Secret = []byte("dev-secret-change-me")

type Claims struct {
	Sub    string `json:"sub"`
	Email  string `json:"email"`
	ShopID string `json:"shopId"`
	Exp    int64  `json:"exp"`
}

func HashPassword(p string) string {
	h := sha256.Sum256([]byte("vbk-salt:" + p))
	return fmt.Sprintf("%x", h)
}
func CheckPassword(p, hash string) bool {
	return hmac.Equal([]byte(HashPassword(p)), []byte(hash))
}
func enc(v any) string { b, _ := json.Marshal(v); return base64.RawURLEncoding.EncodeToString(b) }
func Sign(c Claims) (string, time.Time) {
	exp := time.Now().Add(7 * 24 * time.Hour)
	c.Exp = exp.Unix()
	h := enc(map[string]string{"alg": "HS256", "typ": "JWT"})
	p := enc(c)
	mac := hmac.New(sha256.New, Secret)
	mac.Write([]byte(h + "." + p))
	return h + "." + p + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), exp
}
func Parse(tok string) (*Claims, error) {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return nil, errors.New("bad token")
	}
	mac := hmac.New(sha256.New, Secret)
	mac.Write([]byte(parts[0] + "." + parts[1]))
	if !hmac.Equal([]byte(base64.RawURLEncoding.EncodeToString(mac.Sum(nil))), []byte(parts[2])) {
		return nil, errors.New("bad signature")
	}
	b, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, fmt.Errorf("auth: decode payload: %w", err)
	}
	var c Claims
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("auth: unmarshal claims: %w", err)
	}
	if time.Now().Unix() > c.Exp {
		return nil, errors.New("expired")
	}
	return &c, nil
}
