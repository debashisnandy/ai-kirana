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
	"regexp"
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
		c.JWTSecret = devJWTSecret
	}
	c.DevSecret = WeakSecret(c.JWTSecret)
	return c, c.validate()
}

// MinSecretLen is the shortest JWT secret that is not reported as a dev secret.
const MinSecretLen = 16

// knownWeakSecrets are placeholder values shipped in compose files and examples (D-15).
var knownWeakSecrets = map[string]bool{
	devJWTSecret: true, "change-me": true, "changeme": true, "secret": true, "jwt-secret": true, "dev": true, "test": true,
}

// WeakSecret reports whether a JWT secret is a known placeholder or shorter than MinSecretLen.
// main logs a warning for it; the Terraform deployment always sets a generated secret.
func WeakSecret(s string) bool {
	return knownWeakSecrets[strings.ToLower(s)] || len(s) < MinSecretLen
}

var (
	// projectRe: Google Cloud project ids are lower-case letters, digits and hyphens.
	projectRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)
	// locationRe: region ids such as asia-south1, us-central1, or "global".
	locationRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)
	// modelRe: model ids such as gemini-3.5-flash-lite or gemini-2.0-flash-001.
	modelRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,127}$`)
)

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
		} else if u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(e, "?#") || (u.Path != "" && u.Path != "/") {
			// A bare "?" or "#" parses as empty query/fragment, but still breaks the joined URL (D-32).
			errs = append(errs, errors.New("GEMINI_ENDPOINT: must be scheme://host[:port] only (no path, query or credentials)"))
		}
	}
	// Ids go into the request URL: anything outside the allowed characters could change the path
	// or the query (D-14). Values are not echoed, they may be pasted secrets.
	if !locationRe.MatchString(c.Gemini.Location) {
		errs = append(errs, errors.New("GEMINI_LOCATION: not a location id (lower-case letters, digits, hyphens)"))
	}
	if p := c.Gemini.Project; p != "" && !projectRe.MatchString(p) {
		errs = append(errs, errors.New("GOOGLE_CLOUD_PROJECT: not a project id (lower-case letters, digits, hyphens)"))
	}
	for _, k := range []string{"GEMINI_AUDIO_MODEL", "GEMINI_TEXT_MODEL"} {
		m := c.Gemini.AudioModel
		if k == "GEMINI_TEXT_MODEL" {
			m = c.Gemini.TextModel
		}
		if !modelRe.MatchString(m) {
			errs = append(errs, fmt.Errorf("%s: not a model id (lower-case letters, digits, '.', '_', '-')", k))
		}
	}
	// Exactly one credential mode (D-16): project (OAuth) or API key (express).
	if c.Gemini.Project != "" && c.Gemini.APIKey != "" {
		errs = append(errs, errors.New("GOOGLE_CLOUD_PROJECT and GEMINI_API_KEY are both set; set only one (the key would be ignored)"))
	}
	if c.Gemini.StaticToken != "" && c.Gemini.Project == "" && c.Gemini.APIKey != "" {
		errs = append(errs, errors.New("GEMINI_STATIC_TOKEN is only used with GOOGLE_CLOUD_PROJECT; it is never sent in API-key mode"))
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
