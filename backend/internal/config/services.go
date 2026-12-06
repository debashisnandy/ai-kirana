package config

// Configuration of the GKE services (execution-plan §3.8, P15). Load (config.go) stays the
// Cloud Run monolith's configuration until P22 retires it.
//
// LoadService reads only the variables its service needs and refuses the ones it must not have:
// for example, only transcript-service may hold the Decisions API key, and no deployed service
// may use a database password or an emulator.

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"voice-book-keeper/backend/internal/events"
)

// Service names (also the Kubernetes Deployment names).
type Service string

const (
	APIGateway        Service = "api-gateway"
	VoiceService      Service = "voice-service"
	TranscriptService Service = "transcript-service"
	AnalysisService   Service = "analysis-service"
	RecordService     Service = "record-service"
	DLQHandler        Service = "dlq-handler"
)

// Environments.
const (
	EnvLocal   = "local"
	EnvStaging = "staging"
	EnvProd    = "prod"
)

// Defaults for the GKE services.
const (
	DefaultDecisionsModel     = "gemini-decision-1"
	DefaultDecisionsThreshold = 0.80
	DefaultUploadURLTTL       = 15 * time.Minute
	DefaultAudioURLTTL        = 10 * time.Minute
	MinInternalTokenLen       = 32
)

// DB is how a service reaches Cloud SQL (through the Auth Proxy sidecar on GKE).
type DB struct {
	Host, Name, IAMUser string
	Port                int
	Password            string // local stack only
}

// PubSub names the project, the optional emulator and the topic prefix ("stg-" in staging).
type PubSub struct {
	Project, EmulatorHost, TopicPrefix string
}

// Topic returns the environment's name for a topic, e.g. "stg-audio.uploaded".
func (p PubSub) Topic(name string) string { return p.TopicPrefix + name }

// Storage is the data bucket and the optional fake-gcs-server endpoint.
type Storage struct {
	Bucket, Endpoint string
}

// Decisions configures the Gemini Decisions API (transcript-service only).
type Decisions struct {
	APIKey, Model, Endpoint string
	Threshold               float64 // NOT_BUSINESS only at or above this probability
}

// Signing configures signed URLs (api-gateway only).
type Signing struct {
	ServiceAccount            string
	UploadURLTTL, AudioURLTTL time.Duration
}

// GatewayAuth configures authentication, identity verification, and internal service URLs for
// api-gateway (execution-plan P20).
type GatewayAuth struct {
	JWTSecret          string
	DevSecret          bool
	Identity           Identity
	Judge              Judge
	Agent              Agent
	RecordServiceURL   string
	AnalysisServiceURL string
	OnKubernetes       bool
}

// ServiceConfig is one service's full configuration.
type ServiceConfig struct {
	Service       Service
	Env           string
	Port          string
	Project       string
	DB            *DB // nil for services without a database
	PubSub        PubSub
	Storage       Storage
	Gemini        Gemini
	Decisions     *Decisions // transcript-service only
	Signing       *Signing   // api-gateway only
	InternalToken string     // "" for services that neither call nor serve internal HTTP
}

var (
	needsDB = map[Service]bool{APIGateway: true, RecordService: true, AnalysisService: true, DLQHandler: true}
	// Callers and servers of /internal/v1 (execution-plan §3.8).
	needsInternal = map[Service]bool{APIGateway: true, RecordService: true, AnalysisService: true, TranscriptService: true}
	needsGemini   = map[Service]bool{VoiceService: true, TranscriptService: true, AnalysisService: true}
	known         = map[Service]bool{APIGateway: true, VoiceService: true, TranscriptService: true, AnalysisService: true, RecordService: true, DLQHandler: true}
)

// LoadService builds the configuration of service s from lookup. Errors name the variable.
func LoadService(s Service, lookup Lookup) (ServiceConfig, error) {
	get := func(k, def string) string {
		if v := strings.TrimSpace(lookup(k)); v != "" {
			return v
		}
		return def
	}
	if !known[s] {
		return ServiceConfig{}, fmt.Errorf("config: unknown service %q", s)
	}
	c := ServiceConfig{Service: s, Env: get("GALLA_ENV", ""), Port: get("PORT", DefaultPort), Project: get("GOOGLE_CLOUD_PROJECT", "")}
	deployed := c.Env == EnvStaging || c.Env == EnvProd
	if c.Env != EnvLocal && !deployed {
		return c, fmt.Errorf("config: GALLA_ENV must be local, staging or prod, got %q", c.Env)
	}
	if deployed && c.Project == "" {
		return c, fmt.Errorf("config: GOOGLE_CLOUD_PROJECT is required in %s", c.Env)
	}

	// Pub/Sub: every service publishes or consumes.
	c.PubSub = PubSub{Project: get("PUBSUB_PROJECT", c.Project), EmulatorHost: get("PUBSUB_EMULATOR_HOST", "")}
	if c.Env == EnvStaging {
		c.PubSub.TopicPrefix = events.StagingPrefix
	}
	if c.PubSub.Project == "" {
		return c, fmt.Errorf("config: PUBSUB_PROJECT (or GOOGLE_CLOUD_PROJECT) is required")
	}
	if deployed && c.PubSub.EmulatorHost != "" {
		return c, fmt.Errorf("config: PUBSUB_EMULATOR_HOST is refused in %s", c.Env)
	}

	c.Storage = Storage{Bucket: get("DATA_BUCKET", ""), Endpoint: strings.TrimRight(get("STORAGE_ENDPOINT", ""), "/")}
	if s != DLQHandler && c.Storage.Bucket == "" {
		return c, fmt.Errorf("config: DATA_BUCKET is required for %s", s)
	}
	if deployed && c.Storage.Endpoint != "" {
		return c, fmt.Errorf("config: STORAGE_ENDPOINT is refused in %s", c.Env)
	}

	// Database.
	dbVars := []string{"DB_NAME", "DB_IAM_USER", "DB_HOST", "DB_PORT", "DB_PASSWORD"}
	if needsDB[s] {
		port, err := strconv.Atoi(get("DB_PORT", "5432"))
		if err != nil || port < 1 || port > 65535 {
			return c, fmt.Errorf("config: DB_PORT %q", lookup("DB_PORT"))
		}
		c.DB = &DB{Host: get("DB_HOST", "127.0.0.1"), Port: port, Name: get("DB_NAME", ""), IAMUser: get("DB_IAM_USER", ""), Password: lookup("DB_PASSWORD")}
		if c.DB.Name == "" || c.DB.IAMUser == "" {
			return c, fmt.Errorf("config: DB_NAME and DB_IAM_USER are required for %s", s)
		}
		if deployed && c.DB.Password != "" {
			return c, fmt.Errorf("config: DB_PASSWORD is refused in %s (Cloud SQL IAM authentication only)", c.Env)
		}
	} else {
		for _, k := range dbVars {
			if lookup(k) != "" {
				return c, fmt.Errorf("config: %s is set but %s has no database access", k, s)
			}
		}
	}

	// Decisions API: transcript-service only (U9; Secret Manager gemini-decisions-api-key).
	if s == TranscriptService {
		d := &Decisions{APIKey: lookup("DECISIONS_API_KEY"), Model: get("DECISIONS_MODEL", DefaultDecisionsModel),
			Endpoint: strings.TrimRight(get("DECISIONS_ENDPOINT", ""), "/"), Threshold: DefaultDecisionsThreshold}
		if v := get("DECISIONS_THRESHOLD", ""); v != "" {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil || f < 0.5 || f > 0.99 {
				return c, fmt.Errorf("config: DECISIONS_THRESHOLD must be 0.50–0.99, got %q", v)
			}
			d.Threshold = f
		}
		if deployed && d.APIKey == "" {
			return c, fmt.Errorf("config: DECISIONS_API_KEY is required in %s", c.Env)
		}
		if deployed && d.Endpoint != "" {
			return c, fmt.Errorf("config: DECISIONS_ENDPOINT is refused in %s", c.Env)
		}
		c.Decisions = d
	} else if lookup("DECISIONS_API_KEY") != "" {
		return c, fmt.Errorf("config: DECISIONS_API_KEY is set but only transcript-service may read it")
	}

	// Signed URLs: api-gateway only.
	if s == APIGateway {
		sg := &Signing{ServiceAccount: get("SIGNER_SERVICE_ACCOUNT", ""), UploadURLTTL: DefaultUploadURLTTL, AudioURLTTL: DefaultAudioURLTTL}
		for k, dst := range map[string]*time.Duration{"UPLOAD_URL_TTL": &sg.UploadURLTTL, "AUDIO_URL_TTL": &sg.AudioURLTTL} {
			if v := get(k, ""); v != "" {
				d, err := time.ParseDuration(v)
				if err != nil || d < time.Minute || d > time.Hour {
					return c, fmt.Errorf("config: %s must be 1m–1h, got %q", k, v)
				}
				*dst = d
			}
		}
		if deployed && !strings.HasSuffix(sg.ServiceAccount, ".iam.gserviceaccount.com") {
			return c, fmt.Errorf("config: SIGNER_SERVICE_ACCOUNT must be a service account email in %s", c.Env)
		}
		if (deployed || get("KUBERNETES_SERVICE_HOST", "") != "") && get("IDENTITY_EMULATOR_HOST", "") != "" {
			return c, fmt.Errorf("config: IDENTITY_EMULATOR_HOST is refused on GKE / %s", c.Env)
		}
		c.Signing = sg
	}

	// Internal HTTP token.
	if needsInternal[s] {
		c.InternalToken = lookup("INTERNAL_TOKEN")
		if len(c.InternalToken) < MinInternalTokenLen && (deployed || c.InternalToken != "") {
			return c, fmt.Errorf("config: INTERNAL_TOKEN must be at least %d characters", MinInternalTokenLen)
		}
	}

	// Gemini (Vertex AI in Mumbai) for the services that call it.
	if needsGemini[s] {
		c.Gemini = Gemini{Project: c.Project, Location: get("GEMINI_LOCATION", DefaultLocation),
			Endpoint: strings.TrimRight(get("GEMINI_ENDPOINT", ""), "/"), AudioModel: get("GEMINI_AUDIO_MODEL", DefaultAudioModel),
			TextModel: get("GEMINI_TEXT_MODEL", DefaultTextModel), StaticToken: get("GEMINI_STATIC_TOKEN", "")}
		if deployed && (c.Gemini.Endpoint != "" || c.Gemini.StaticToken != "") {
			return c, fmt.Errorf("config: GEMINI_ENDPOINT and GEMINI_STATIC_TOKEN are refused in %s", c.Env)
		}
		if deployed && c.Gemini.Location != DefaultLocation {
			return c, fmt.Errorf("config: GEMINI_LOCATION must be %s in %s (ADR-002)", DefaultLocation, c.Env)
		}
	}
	return c, nil
}

// LoadGatewayAuth reads api-gateway's auth, Identity Platform, judge, agent, and downstream
// internal service URLs once from lookup. Refuses unsigned emulator tokens on GKE or in prod/staging.
func LoadGatewayAuth(sc ServiceConfig, lookup Lookup) (GatewayAuth, error) {
	get := func(k, def string) string {
		if v := strings.TrimSpace(lookup(k)); v != "" {
			return v
		}
		return def
	}
	ga := GatewayAuth{
		JWTSecret: get("JWT_SECRET", ""),
		Identity: Identity{
			ProjectID:    get("IDENTITY_PROJECT_ID", sc.Project),
			EmulatorHost: get("IDENTITY_EMULATOR_HOST", ""),
		},
		Judge: Judge{
			UID:   get("JUDGE_IDENTITY_UID", ""),
			Email: strings.ToLower(get("JUDGE_IDENTITY_EMAIL", "")),
		},
		Agent: Agent{
			Email:    get("AGENT_EMAIL", ""),
			Password: get("AGENT_PASSWORD", ""),
			ShopID:   get("AGENT_SHOP_ID", ""),
		},
		RecordServiceURL:   strings.TrimRight(get("RECORD_SERVICE_URL", "http://record-service:8080"), "/"),
		AnalysisServiceURL: strings.TrimRight(get("ANALYSIS_SERVICE_URL", "http://analysis-service:8080"), "/"),
		OnKubernetes:       get("KUBERNETES_SERVICE_HOST", "") != "",
	}
	if ga.JWTSecret == "" {
		ga.JWTSecret = devJWTSecret
	}
	ga.DevSecret = WeakSecret(ga.JWTSecret)
	deployed := sc.Env == EnvStaging || sc.Env == EnvProd
	if deployed && ga.DevSecret {
		return ga, fmt.Errorf("config: JWT_SECRET must be a strong secret (>= %d chars) in %s", MinSecretLen, sc.Env)
	}
	if (deployed || ga.OnKubernetes) && ga.Identity.EmulatorHost != "" {
		return ga, fmt.Errorf("config: IDENTITY_EMULATOR_HOST is refused on GKE / %s", sc.Env)
	}
	tmp := Config{Identity: ga.Identity, Judge: ga.Judge, Agent: ga.Agent, OnCloudRun: ga.OnKubernetes || deployed}
	if errs := tmp.validateAccounts(); len(errs) > 0 {
		return ga, fmt.Errorf("config: %v", errs[0])
	}
	return ga, nil
}
