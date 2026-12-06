package config

import (
	"strings"
	"testing"
	"time"
)

const token32 = "0123456789abcdef0123456789abcdef"

// prodEnv is a valid production environment for service s.
func prodEnv(s Service) map[string]string {
	m := map[string]string{"GALLA_ENV": "prod", "GOOGLE_CLOUD_PROJECT": "build-with-gemini-516904", "DATA_BUCKET": "galla-data"}
	if needsDB[s] {
		m["DB_NAME"], m["DB_IAM_USER"] = "galla", "galla-x@build-with-gemini-516904.iam"
	}
	if needsInternal[s] {
		m["INTERNAL_TOKEN"] = token32
	}
	if s == TranscriptService {
		m["DECISIONS_API_KEY"] = "test-key-not-real"
	}
	if s == APIGateway {
		m["SIGNER_SERVICE_ACCOUNT"] = "galla-gw@build-with-gemini-516904.iam.gserviceaccount.com"
	}
	return m
}

func loadSvc(s Service, m map[string]string) (ServiceConfig, error) {
	return LoadService(s, func(k string) string { return m[k] })
}

func TestLoadService_ValidProductionConfigForEveryService(t *testing.T) {
	for s := range known {
		c, err := loadSvc(s, prodEnv(s))
		if err != nil {
			t.Fatalf("%s: %v", s, err)
		}
		if (c.DB != nil) != needsDB[s] || (c.Decisions != nil) != (s == TranscriptService) || (c.Signing != nil) != (s == APIGateway) {
			t.Errorf("%s: wrong optional parts %+v", s, c)
		}
		if c.PubSub.Topic("audio.uploaded") != "audio.uploaded" {
			t.Errorf("%s: prod topic prefix", s)
		}
	}
}

func TestLoadService_Defaults(t *testing.T) {
	c, _ := loadSvc(TranscriptService, prodEnv(TranscriptService))
	if c.Decisions.Model != "gemini-decision-1" || c.Decisions.Threshold != 0.80 || c.Gemini.Location != "asia-south1" {
		t.Fatalf("%+v %+v", c.Decisions, c.Gemini)
	}
	g, _ := loadSvc(APIGateway, prodEnv(APIGateway))
	if g.Signing.UploadURLTTL != 15*time.Minute || g.Signing.AudioURLTTL != 10*time.Minute || g.DB.Host != "127.0.0.1" || g.DB.Port != 5432 {
		t.Fatalf("%+v %+v", g.Signing, g.DB)
	}
	st := prodEnv(VoiceService)
	st["GALLA_ENV"] = "staging"
	v, _ := loadSvc(VoiceService, st)
	if v.PubSub.Topic("audio.uploaded") != "stg-audio.uploaded" {
		t.Fatal("staging prefix")
	}
}

func TestLoadService_RefusesWhatAServiceMustNotHave(t *testing.T) {
	cases := []struct {
		name string
		s    Service
		set  map[string]string
		want string
	}{
		{"decisions key outside transcript", AnalysisService, map[string]string{"DECISIONS_API_KEY": "k"}, "DECISIONS_API_KEY"},
		{"database for voice", VoiceService, map[string]string{"DB_NAME": "galla"}, "DB_NAME"},
		{"db password in prod", RecordService, map[string]string{"DB_PASSWORD": "pw"}, "DB_PASSWORD"},
		{"pubsub emulator in prod", RecordService, map[string]string{"PUBSUB_EMULATOR_HOST": "x:8085"}, "PUBSUB_EMULATOR_HOST"},
		{"gcs emulator in prod", APIGateway, map[string]string{"STORAGE_ENDPOINT": "http://x"}, "STORAGE_ENDPOINT"},
		{"fake gemini in prod", VoiceService, map[string]string{"GEMINI_ENDPOINT": "http://fake"}, "GEMINI_ENDPOINT"},
		{"gemini outside Mumbai", AnalysisService, map[string]string{"GEMINI_LOCATION": "us-central1"}, "GEMINI_LOCATION"},
		{"fake decisions in prod", TranscriptService, map[string]string{"DECISIONS_ENDPOINT": "http://fake"}, "DECISIONS_ENDPOINT"},
		{"no decisions key in prod", TranscriptService, map[string]string{"DECISIONS_API_KEY": ""}, "DECISIONS_API_KEY"},
		{"threshold too low", TranscriptService, map[string]string{"DECISIONS_THRESHOLD": "0.3"}, "DECISIONS_THRESHOLD"},
		{"short internal token", RecordService, map[string]string{"INTERNAL_TOKEN": "short"}, "INTERNAL_TOKEN"},
		{"no internal token in prod", APIGateway, map[string]string{"INTERNAL_TOKEN": ""}, "INTERNAL_TOKEN"},
		{"signer not a service account", APIGateway, map[string]string{"SIGNER_SERVICE_ACCOUNT": "me@gmail.com"}, "SIGNER_SERVICE_ACCOUNT"},
		{"upload ttl 2h", APIGateway, map[string]string{"UPLOAD_URL_TTL": "2h"}, "UPLOAD_URL_TTL"},
		{"no db name", RecordService, map[string]string{"DB_NAME": ""}, "DB_NAME"},
		{"no bucket", VoiceService, map[string]string{"DATA_BUCKET": ""}, "DATA_BUCKET"},
		{"bad env", DLQHandler, map[string]string{"GALLA_ENV": "production"}, "GALLA_ENV"},
		{"no project in prod", DLQHandler, map[string]string{"GOOGLE_CLOUD_PROJECT": ""}, "GOOGLE_CLOUD_PROJECT"},
	}
	for _, tc := range cases {
		m := prodEnv(tc.s)
		for k, v := range tc.set {
			m[k] = v
		}
		_, err := loadSvc(tc.s, m)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: want error naming %s, got %v", tc.name, tc.want, err)
		}
	}
	if _, err := LoadService("billing-service", func(string) string { return "" }); err == nil {
		t.Error("unknown service accepted")
	}
}

func TestLoadService_LocalStackMayUseEmulatorsAndPasswords(t *testing.T) {
	m := map[string]string{"GALLA_ENV": "local", "PUBSUB_PROJECT": "local-demo", "PUBSUB_EMULATOR_HOST": "pubsub:8085",
		"DATA_BUCKET": "galla-local", "STORAGE_ENDPOINT": "http://gcs:4443", "DB_HOST": "postgres", "DB_NAME": "galla",
		"DB_IAM_USER": "galla_record_local", "DB_PASSWORD": "local-only", "DB_PORT": "5432"}
	c, err := loadSvc(RecordService, m)
	if err != nil || c.DB.Password != "local-only" || c.PubSub.EmulatorHost != "pubsub:8085" || c.InternalToken != "" {
		t.Fatalf("%+v %v", c, err)
	}
	t2 := map[string]string{"GALLA_ENV": "local", "PUBSUB_PROJECT": "local-demo", "DATA_BUCKET": "b", "DECISIONS_ENDPOINT": "http://fake-gemini:8090"}
	tc, err := loadSvc(TranscriptService, t2)
	if err != nil || tc.Decisions.Endpoint != "http://fake-gemini:8090" || tc.Decisions.APIKey != "" {
		t.Fatalf("%+v %v", tc.Decisions, err)
	}
}

func TestLoadService_AndGatewayAuth_RefusesEmulatorOnGKE(t *testing.T) {
	// Even in GALLA_ENV=local, KUBERNETES_SERVICE_HOST refuses IDENTITY_EMULATOR_HOST.
	m := map[string]string{
		"GALLA_ENV":               "local",
		"PUBSUB_PROJECT":          "demo",
		"DATA_BUCKET":             "b",
		"DB_NAME":                 "galla",
		"DB_IAM_USER":             "galla_gw",
		"KUBERNETES_SERVICE_HOST": "10.0.0.1",
		"IDENTITY_EMULATOR_HOST":  "identity-emulator:9099",
		"IDENTITY_PROJECT_ID":     "demo",
	}
	if _, err := loadSvc(APIGateway, m); err == nil || !strings.Contains(err.Error(), "IDENTITY_EMULATOR_HOST") {
		t.Fatalf("expected IDENTITY_EMULATOR_HOST refusal on GKE, got %v", err)
	}

	// Prod refuses emulator AND weak JWT secret.
	pm := prodEnv(APIGateway)
	pm["IDENTITY_EMULATOR_HOST"] = "localhost:9099"
	if _, err := loadSvc(APIGateway, pm); err == nil || !strings.Contains(err.Error(), "IDENTITY_EMULATOR_HOST") {
		t.Fatalf("expected prod IDENTITY_EMULATOR_HOST refusal, got %v", err)
	}
	delete(pm, "IDENTITY_EMULATOR_HOST")
	sc, err := loadSvc(APIGateway, pm)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LoadGatewayAuth(sc, func(k string) string { return pm[k] }); err == nil || !strings.Contains(err.Error(), "JWT_SECRET") {
		t.Fatalf("expected weak JWT_SECRET refusal in prod, got %v", err)
	}
	pm["JWT_SECRET"] = "0123456789abcdef0123456789abcdef"
	ga, err := LoadGatewayAuth(sc, func(k string) string { return pm[k] })
	if err != nil || ga.DevSecret || ga.RecordServiceURL != "http://record-service:8080" || ga.AnalysisServiceURL != "http://analysis-service:8080" {
		t.Fatalf("unexpected GatewayAuth: %+v err=%v", ga, err)
	}
}
