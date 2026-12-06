package config

// Execution-plan v3 P6: agent account and Google sign-in settings (§3.7).

import (
	"strings"
	"testing"
)

func load(env map[string]string) (Config, error) {
	return Load(func(k string) string { return env[k] })
}

const goodPassword = "a-long-agent-password-123"

// Protects: no agent account and no Google sign-in unless configured (no default account).
func TestV3_DefaultsHaveNoAccounts(t *testing.T) {
	c, err := load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.Agent.Enabled() || c.Agent != (Agent{}) || c.Identity.ProjectID != "" || c.OnCloudRun {
		t.Fatalf("unexpected defaults: %+v %+v", c.Agent, c.Identity)
	}
}

// Protects: a complete agent account loads; IDENTITY_PROJECT_ID defaults to the GCP project.
func TestV3_AgentAndIdentityLoad(t *testing.T) {
	c, err := load(map[string]string{"AGENT_EMAIL": "agent@galla.app", "AGENT_PASSWORD": goodPassword,
		"AGENT_SHOP_ID": "shop-abc", "GOOGLE_CLOUD_PROJECT": "build-with-gemini-516904", "K_SERVICE": "galla-api"})
	if err != nil {
		t.Fatal(err)
	}
	if !c.Agent.Enabled() || c.Identity.ProjectID != "build-with-gemini-516904" || !c.OnCloudRun {
		t.Fatalf("got %+v %+v %v", c.Agent, c.Identity, c.OnCloudRun)
	}
	c, _ = load(map[string]string{"GOOGLE_CLOUD_PROJECT": "a-project", "IDENTITY_PROJECT_ID": "other-project"})
	if c.Identity.ProjectID != "other-project" {
		t.Fatalf("explicit IDENTITY_PROJECT_ID ignored: %q", c.Identity.ProjectID)
	}
}

// Protects: each bad agent/identity setting is reported, by variable name, never with its value.
func TestV3_InvalidSettingsReportedWithoutValues(t *testing.T) {
	cases := map[string]struct {
		env  map[string]string
		want string
	}{
		"partial agent":   {map[string]string{"AGENT_EMAIL": "agent@galla.app"}, "missing AGENT_PASSWORD, AGENT_SHOP_ID"},
		"short password":  {map[string]string{"AGENT_EMAIL": "agent@galla.app", "AGENT_PASSWORD": "short-secret-xyz", "AGENT_SHOP_ID": "s"}, "AGENT_PASSWORD: at least 20"},
		"bad email":       {map[string]string{"AGENT_EMAIL": "agent", "AGENT_PASSWORD": goodPassword, "AGENT_SHOP_ID": "s"}, "AGENT_EMAIL"},
		"bad shop":        {map[string]string{"AGENT_EMAIL": "a@b.c", "AGENT_PASSWORD": goodPassword, "AGENT_SHOP_ID": "shop/1"}, "AGENT_SHOP_ID"},
		"bad project":     {map[string]string{"IDENTITY_PROJECT_ID": "Bad_Project"}, "IDENTITY_PROJECT_ID"},
		"bad emulator":    {map[string]string{"IDENTITY_PROJECT_ID": "demo-galla", "IDENTITY_EMULATOR_HOST": "http://x"}, "host:port"},
		"emulator no prj": {map[string]string{"IDENTITY_EMULATOR_HOST": "identity-emulator:9099"}, "needs IDENTITY_PROJECT_ID"},
		"emulator on run": {map[string]string{"IDENTITY_PROJECT_ID": "demo-galla", "IDENTITY_EMULATOR_HOST": "identity-emulator:9099", "K_SERVICE": "galla-api"}, "must not be set on Cloud Run"},
	}
	for name, tc := range cases {
		_, err := load(tc.env)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", name, err, tc.want)
			continue
		}
		for k, v := range tc.env {
			if len(v) > 3 && k != "K_SERVICE" && strings.Contains(err.Error(), v) {
				t.Errorf("%s: error echoes %s value", name, k)
			}
		}
	}
}

// Protects: the emulator is accepted locally (not on Cloud Run).
func TestV3_EmulatorLocal(t *testing.T) {
	c, err := load(map[string]string{"IDENTITY_PROJECT_ID": "demo-galla", "IDENTITY_EMULATOR_HOST": "identity-emulator:9099"})
	if err != nil || c.Identity.EmulatorHost != "identity-emulator:9099" {
		t.Fatalf("%+v %v", c.Identity, err)
	}
}
