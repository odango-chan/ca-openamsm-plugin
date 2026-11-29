// Package identity owns the closed list of Host-owned identity keys that must
// never appear in Plugin-normalized payloads, Artifact descriptors, ingress.ack
// or delivery.result.
package identity

import (
	"encoding/json"
	"sort"
)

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
// and returns the first key found. Object keys are visited in sorted order and
// each object's own keys are checked before its children, so the reported key
// is deterministic. It uses an explicit stack so a deeply nested Host-supplied
// details object cannot exhaust the goroutine stack.
func Find(value any) string {
	stack := []any{value}
	for len(stack) > 0 {
		current := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		switch typed := current.(type) {
		case map[string]any:
			keys := make([]string, 0, len(typed))
			for key := range typed {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			for _, key := range keys {
				if IsForbidden(key) {
					return key
				}
			}
			// Push children in reverse so the first sorted key is visited next.
			for index := len(keys) - 1; index >= 0; index-- {
				stack = append(stack, typed[keys[index]])
			}
		case []any:
			for index := len(typed) - 1; index >= 0; index-- {
				stack = append(stack, typed[index])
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
