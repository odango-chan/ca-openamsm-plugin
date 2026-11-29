// Package identity owns the closed list of Host-owned identity keys that must
// never appear in Plugin-normalized payloads, Artifact descriptors, ingress.ack
// or delivery.result.
package identity

import "encoding/json"

// ForbiddenKeys is the F06 §4.2.7 / §4.2.8 closed set. delivery.result may echo
// the Host-supplied deliveryId at its top level; that single exception is
// enforced by the caller, not by weakening this list.
var ForbiddenKeys = []string{
	"runId",
	"skillId",
	"artifactRef",
	"responseObligationId",
	"deliveryId",
	"responseChannelId",
	"correlationId",
}

// IsForbidden reports whether key belongs to the closed Host identity set.
func IsForbidden(key string) bool {
	for _, candidate := range ForbiddenKeys {
		if key == candidate {
			return true
		}
	}
	return false
}

// Find scans an arbitrary JSON value for a forbidden key at any nesting depth
// and returns the first key found.
func Find(value any) string {
	switch typed := value.(type) {
	case map[string]any:
		for key, child := range typed {
			if IsForbidden(key) {
				return key
			}
			if found := Find(child); found != "" {
				return found
			}
		}
	case []any:
		for _, child := range typed {
			if found := Find(child); found != "" {
				return found
			}
		}
	}
	return ""
}

// FindRaw is the json.RawMessage form. Invalid JSON yields no finding; callers
// that need to reject invalid JSON do so separately.
func FindRaw(raw json.RawMessage) string {
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return ""
	}
	return Find(value)
}
