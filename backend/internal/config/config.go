// Package config is the only place where the backend reads environment variables.
//
// Rule (execution-plan §2.1): business logic never calls os.Getenv. main() calls Load once and
// passes the resulting structs down. Load takes a lookup function so tests can supply any
// environment without touching the real process environment.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Defaults used when a variable is missing or empty.
const (
	DefaultPort       = "8080"
	DefaultDataDir    = "data"
	DefaultLocation   = "asia-south1" // ADR-002: Mumbai regional endpoint
	DefaultAudioModel = "gemini-3.5-flash-lite"
	DefaultTextModel  = "gemini-3.5-flash"
	devJWTSecret      = "change-me-dev-only"
)

// Gemini holds the model settings. Model names are configuration, not code (ADR-004).
type Gemini struct {
	// Project is the Google Cloud project ID. With Project set, calls use OAuth tokens.
	Project string
	// Location is the regional endpoint location, e.g. asia-south1. "global" is allowed but
	// gives no data-residency guarantee (ADR-002), so it is never the default.
	Location string
	// Endpoint overrides the base URL (scheme + host), e.g. http://fake-gemini:8090 for the
	// local stack and tests. Empty means the real regional Google endpoint.
	Endpoint string
	// AudioModel transcribes audio; TextModel extracts records and answers questions (ADR-003).
	AudioModel, TextModel string
	// APIKey selects express mode (no project path). Optional.
	APIKey string
	// StaticToken, when set, is sent as the bearer token instead of fetching one. Used only for
	// the fake server and tests; never set it in Cloud Run.
	StaticToken string
}

// Enabled reports whether Gemini is configured. When false the backend runs the labelled Mock
// providers (offline tests only, ADR-036).
func (g Gemini) Enabled() bool { return g.Project != "" || g.APIKey != "" }

// Config is the full backend configuration.
type Config struct {
	Port    string
	DataDir string
	// JWTSecret signs session tokens. DevSecret is true when the built-in dev value is used, so
	// main can log a warning.
	JWTSecret string
	DevSecret bool
	Gemini    Gemini
}

// Lookup returns the value of an environment variable ("" when unset). os.Getenv fits.
type Lookup func(key string) string

// Load builds a Config from lookup, applies defaults, and validates it.
//
// Errors are returned (not logged) so the caller decides to exit. Every error names the
// variable at fault. Load has no side effects.
func Load(lookup Lookup) (Config, error) {
	get := func(k, def string) string {
		if v := strings.TrimSpace(lookup(k)); v != "" {
			return v
		}
		return def
	}
	c := Config{
		Port:      get("PORT", DefaultPort),
		DataDir:   get("DATA_DIR", DefaultDataDir),
		JWTSecret: get("JWT_SECRET", ""),
		Gemini: Gemini{
			Project:     get("GOOGLE_CLOUD_PROJECT", ""),
			Location:    get("GEMINI_LOCATION", DefaultLocation),
			Endpoint:    strings.TrimRight(get("GEMINI_ENDPOINT", ""), "/"),
			AudioModel:  get("GEMINI_AUDIO_MODEL", DefaultAudioModel),
			TextModel:   get("GEMINI_TEXT_MODEL", DefaultTextModel),
			APIKey:      get("GEMINI_API_KEY", ""),
			StaticToken: get("GEMINI_STATIC_TOKEN", ""),
		},
	}
	if c.JWTSecret == "" {
		c.JWTSecret, c.DevSecret = devJWTSecret, true
	}
	return c, c.validate()
}

// validate collects every problem so the operator can fix them in one pass.
func (c Config) validate() error {
	var errs []error
	if !isPort(c.Port) {
		errs = append(errs, fmt.Errorf("PORT: %q is not a port number 1-65535", c.Port))
	}
	if e := c.Gemini.Endpoint; e != "" {
		u, err := url.Parse(e)
		// Only scheme://host[:port]: a path would break URL building, a query or user:password
		// would leak into logs.
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			errs = append(errs, errors.New("GEMINI_ENDPOINT: must be an http(s) URL with a host"))
		} else if u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
			errs = append(errs, errors.New("GEMINI_ENDPOINT: must be scheme://host[:port] only (no path, query or credentials)"))
		}
	}
	if strings.ContainsAny(c.Gemini.Location, "/ ") {
		errs = append(errs, fmt.Errorf("GEMINI_LOCATION: %q is not a location id", c.Gemini.Location))
	}
	for k, m := range map[string]string{"GEMINI_AUDIO_MODEL": c.Gemini.AudioModel, "GEMINI_TEXT_MODEL": c.Gemini.TextModel} {
		if strings.ContainsAny(m, "/ :?") {
			errs = append(errs, fmt.Errorf("%s: %q is not a model id", k, m))
		}
	}
	// A static token or a custom endpoint without a project would silently fall back to Mock;
	// that hides a misconfiguration, so it is an error.
	if !c.Gemini.Enabled() && (c.Gemini.Endpoint != "" || c.Gemini.StaticToken != "") {
		errs = append(errs, errors.New("GEMINI_ENDPOINT/GEMINI_STATIC_TOKEN set but neither GOOGLE_CLOUD_PROJECT nor GEMINI_API_KEY is set"))
	}
	return errors.Join(errs...)
}

func isPort(p string) bool {
	n := 0
	if p == "" || len(p) > 5 {
		return false
	}
	for _, r := range p {
		if r < '0' || r > '9' {
			return false
		}
		n = n*10 + int(r-'0')
	}
	return n >= 1 && n <= 65535
}
