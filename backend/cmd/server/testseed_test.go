package main

// Test-only seed (execution-plan v3 P6). Production has no default account: this file is the
// only place that creates the demo shop, and it exists only in the test binary.

import (
	"os"
	"testing"

	"voice-book-keeper/backend/internal/auth"
	"voice-book-keeper/backend/internal/identity"
	"voice-book-keeper/backend/internal/identity/identitytest"
	"voice-book-keeper/backend/internal/store"
)

// Test accounts of the seeded shop. The owner signs in with Google (uid below); the agent
// service account is the only one with a password.
const (
	testIdentityProject = "demo-galla"
	testOwnerUID        = "google-uid-owner-1"
	testOwnerEmail      = "owner@mondal.store"
	testAgentEmail      = "agent@example.test"
	testAgentPassword   = "test-agent-password-0001"
)

// testSigner mints Identity Platform-style ID tokens accepted by testVerifier.
var testSigner = identitytest.New(testIdentityProject)

// testVerifier is the Google sign-in verifier of test apps (real code, test key).
func testVerifier() *identity.Verifier {
	return &identity.Verifier{ProjectID: testIdentityProject, Keys: testSigner}
}

func TestMain(m *testing.M) {
	// Hashes store their own work factor; a low one keeps -race runs fast.
	auth.Iterations = 1000
	os.Exit(m.Run())
}

// SeedDemo writes the test shop, its Google owner (no password), the agent service account
// and one device into an empty store. Same ids as the pre-v3 seed, so older tests keep their
// fixtures (user-1, device-1).
func SeedDemo(s *store.MemStore, shop *store.Shop) {
	s.Shops[shop.ID] = shop
	s.Users["u1"] = &store.User{ID: "user-1", Email: testOwnerEmail, ShopID: shop.ID, GoogleUID: testOwnerUID, Role: auth.RoleOwner}
	s.Users[agentUserKey] = &store.User{ID: "user-agent", Email: testAgentEmail, ShopID: shop.ID, Role: auth.RoleAgent, PassHash: auth.HashPassword(testAgentPassword)}
	s.Devices["device-1"] = &store.Device{ID: "device-1", ShopID: shop.ID, Label: "Counter"}
}
