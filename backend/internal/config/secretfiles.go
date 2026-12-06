package config

import (
	"fmt"
	"strings"
)

// SecretFileKeys are the variables that may instead be read from a file named by <KEY>_FILE. On
// GKE the Secret Manager add-on mounts each secret as a file (deploy/k8s), so secret values never
// sit in a Kubernetes Secret or in the pod spec.
var SecretFileKeys = []string{"INTERNAL_TOKEN", "DECISIONS_API_KEY", "JWT_SECRET", "AGENT_PASSWORD"}

// WithSecretFiles wraps lookup: for a key in SecretFileKeys whose own value is empty, it returns
// the content of the file named by <KEY>_FILE, with surrounding white space removed. A file that
// cannot be read yields "" here and an error from Check, so LoadService reports the variable as
// missing and the caller can say why.
func WithSecretFiles(lookup Lookup, read func(string) ([]byte, error)) Lookup {
	secret := map[string]bool{}
	for _, k := range SecretFileKeys {
		secret[k] = true
	}
	return func(key string) string {
		v := lookup(key)
		if !secret[key] || strings.TrimSpace(v) != "" {
			return v
		}
		path := strings.TrimSpace(lookup(key + "_FILE"))
		if path == "" {
			return v
		}
		b, err := read(path)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(b))
	}
}

// CheckSecretFiles reports the first <KEY>_FILE that is set but cannot be read, or is set
// together with <KEY> (one source per secret). Error messages name the variable, never the value.
func CheckSecretFiles(lookup Lookup, read func(string) ([]byte, error)) error {
	for _, k := range SecretFileKeys {
		path := strings.TrimSpace(lookup(k + "_FILE"))
		if path == "" {
			continue
		}
		if strings.TrimSpace(lookup(k)) != "" {
			return fmt.Errorf("config: set %s or %s_FILE, not both", k, k)
		}
		if _, err := read(path); err != nil {
			return fmt.Errorf("config: %s_FILE: cannot read the file", k)
		}
	}
	return nil
}
