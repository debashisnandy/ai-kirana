package auth

import "testing"

func TestSignParseRoundTrip(t *testing.T) {
	tok, _ := Sign(Claims{Sub: "user-1", Email: "owner@mondal.store", ShopID: "shop-1"})
	c, err := Parse(tok)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if c.ShopID != "shop-1" || c.Email != "owner@mondal.store" {
		t.Fatalf("claims mismatch: %+v", c)
	}
}

func TestParseRejectsTamperedAndGarbage(t *testing.T) {
	tok, _ := Sign(Claims{Sub: "u", ShopID: "shop-1"})
	if _, err := Parse(tok + "x"); err == nil {
		t.Error("tampered token must fail")
	}
	if _, err := Parse("not-a-token"); err == nil {
		t.Error("garbage token must fail")
	}
	if _, err := Parse(""); err == nil {
		t.Error("empty token must fail")
	}
}

func TestPasswordCheck(t *testing.T) {
	h := HashPassword("demo1234")
	if !CheckPassword("demo1234", h) {
		t.Error("correct password must pass")
	}
	if CheckPassword("wrong", h) {
		t.Error("wrong password must fail")
	}
	if HashPassword("demo1234") == HashPassword("demo1235") {
		t.Error("different passwords must hash differently")
	}
}
