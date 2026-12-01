// Package event implements the frozen F06 §4.1 normalized Event contract:
// three Event types, their payload projection, minimal T0 NAS classification and
// Content-ID/slot mapping.
package event

import (
	"errors"
	"fmt"

	"github.com/odango-chan/ca-client-tools/protocol/nas5gsm"
)

// N1Class is the minimal 5GSM discriminator result.
type N1Class string

const (
	N1Modify          N1Class = "0xC9"
	N1Release         N1Class = "0xD1"
	N1ReleaseComplete N1Class = "0xD4"
)

// Classifier is the narrow T0 5GSM discriminator seam.
type Classifier interface {
	ClassifyN1(payload []byte) (N1Class, error)
}

var (
	// ErrBlockedExternalInput is reserved for an explicitly disabled or
	// unconfigured classifier. The production binary does not use this path.
	ErrBlockedExternalInput = errors.New("T0 5GSM classifier explicitly unavailable: BLOCKED_EXTERNAL_INPUT")
	// ErrMalformedN1 covers a truncated header or a wrong EPD.
	ErrMalformedN1 = errors.New("malformed 5GSM header")
	// ErrUnsupportedN1 covers a well-formed header with an unsupported message type.
	ErrUnsupportedN1 = errors.New("unsupported 5GSM message type")
)

// ClientToolsClassifier adapts the shared, version-pinned ca-client-tools T0
// classifier. It deliberately consumes only the discriminator byte and never
// decodes NAS information elements.
type ClientToolsClassifier struct{}

// ClassifyN1 delegates the wire-header check to ca-client-tools v1.3.0 and
// translates its sentinel errors into the Plugin's stable normalization errors.
func (ClientToolsClassifier) ClassifyN1(payload []byte) (N1Class, error) {
	messageType, err := nas5gsm.ClassifyMessageType(payload)
	if err != nil {
		switch {
		case errors.Is(err, nas5gsm.ErrMalformed):
			return "", fmt.Errorf("%w: %w", ErrMalformedN1, err)
		case errors.Is(err, nas5gsm.ErrUnsupported):
			return "", fmt.Errorf("%w: %w", ErrUnsupportedN1, err)
		default:
			return "", fmt.Errorf("ca-client-tools v1.3.0 classifier: %w", err)
		}
	}

	switch messageType {
	case 0xc9:
		return N1Modify, nil
	case 0xd1:
		return N1Release, nil
	case 0xd4:
		return N1ReleaseComplete, nil
	default:
		// The pinned upstream API currently returns only the three values above.
		// Keep the adapter fail-closed if that contract ever changes.
		return "", fmt.Errorf("%w: unexpected T0 discriminator 0x%02x", ErrUnsupportedN1, messageType)
	}
}

// BlockedClassifier is an explicit fail-closed adapter for tests or a
// deliberately disabled configuration. It is not the production default.
type BlockedClassifier struct{}

// ClassifyN1 always reports the explicit external-input block.
func (BlockedClassifier) ClassifyN1([]byte) (N1Class, error) {
	return "", ErrBlockedExternalInput
}

// TestDoubleClassifier implements only the F06 minimum header contract for
// isolated tests. It is not a NAS parser and is never the production adapter.
type TestDoubleClassifier struct{}

// ClassifyN1 applies the minimum header check.
func (TestDoubleClassifier) ClassifyN1(payload []byte) (N1Class, error) {
	if len(payload) < 4 || payload[0] != 0x2e {
		return "", ErrMalformedN1
	}
	switch payload[3] {
	case 0xc9:
		return N1Modify, nil
	case 0xd1:
		return N1Release, nil
	case 0xd4:
		return N1ReleaseComplete, nil
	default:
		return "", ErrUnsupportedN1
	}
}
