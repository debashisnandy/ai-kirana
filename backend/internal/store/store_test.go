package store

import (
	"testing"
)

func TestNewStoreEmptyAndLookups(t *testing.T) {
	s := New()
	if s.ShopByID("nope") != nil || s.UserByEmail("nope@x") != nil {
		t.Fatal("empty store lookups must be nil")
	}
	s.Shops["s1"] = &Shop{ID: "s1"}
	s.Users["u1"] = &User{ID: "u1", Email: "a@b.c"}
	if s.ShopByID("s1") == nil || s.UserByEmail("a@b.c") == nil {
		t.Fatal("seeded lookups must hit")
	}
}

func TestNextIDUniqueAndPrefixed(t *testing.T) {
	s := New()
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		id := s.NextID("chunk")
		if seen[id] {
			t.Fatalf("duplicate id %s", id)
		}
		seen[id] = true
		if id[:6] != "chunk-" {
			t.Fatalf("id %s missing prefix", id)
		}
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	s := New()
	s.Shops["shop-1"] = &Shop{ID: "shop-1", Name: "Mondal Store"}
	s.Khata["k1"] = &Khata{ID: "k1", ShopID: "shop-1", CustomerName: "Ramesh-da"}
	s.Seq = 42
	path := t.TempDir() + "/store.json"
	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}
	m, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if m.Shops["shop-1"].Name != "Mondal Store" || m.Khata["k1"].CustomerName != "Ramesh-da" || m.Seq != 42 {
		t.Fatalf("round-trip mismatch: %+v seq=%d", m.Shops["shop-1"], m.Seq)
	}
	if _, err := Load(t.TempDir() + "/missing.json"); err == nil {
		t.Error("missing file must error")
	}
}
