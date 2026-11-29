// Package contract implements the F06 v0.3.18 §4.2 fail-closed rejection
// vocabulary and the four-key normalized-payload/descriptor closure used by the
// Plugin's ingress boundary and its fixture-driven contract tests.
//
// A rejection label is a design acceptance category, not an IPC error.code.
// The Plugin's transport error codes remain the ones frozen by its Package
// contract; LabelOf maps them onto the single design label of §4.2.7.
package contract

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/odango-chan/ca-openamsm-plugin/internal/event"
	"github.com/odango-chan/ca-openamsm-plugin/internal/identity"
	"github.com/odango-chan/ca-openamsm-plugin/internal/sbi"
	"github.com/odango-chan/ca-openamsm-plugin/internal/slot"
)

// Stable rejection labels in §4.2.7 precedence order.
const (
	LabelMultipartInvalid             = "REJECT_MULTIPART_INVALID"
	LabelHostIdentityLeak             = "REJECT_HOST_IDENTITY_LEAK"
	LabelUnknownEnvelopeField         = "REJECT_UNKNOWN_ENVELOPE_FIELD"
	LabelN1TypeUnsupported            = "REJECT_N1_TYPE_UNSUPPORTED"
	LabelN2TypeUnsupported            = "REJECT_N2_TYPE_UNSUPPORTED"
	LabelConflictNewContinuation      = "REJECT_CONFLICT_NEW_CONTINUATION"
	LabelUnsupportedContinuationN2    = "REJECT_UNSUPPORTED_CONTINUATION_N2"
	LabelMissingDiscriminator         = "REJECT_MISSING_DISCRIMINATOR"
	LabelContentIDMismatch            = "REJECT_CONTENT_ID_MISMATCH"
	LabelN2Ext1Unsupported            = "REJECT_N2_EXT1_UNSUPPORTED"
	LabelContinuationArtifactMissing  = "CONTINUATION_ARTIFACT_MISSING"
	LabelContinuationArtifactMismatch = "CONTINUATION_ARTIFACT_MISMATCH"
)

// RejectLabels is the exact ordered label set of F06 §4.2.7.
var RejectLabels = []string{
	LabelMultipartInvalid,
	LabelHostIdentityLeak,
	LabelUnknownEnvelopeField,
	LabelN1TypeUnsupported,
	LabelN2TypeUnsupported,
	LabelConflictNewContinuation,
	LabelUnsupportedContinuationN2,
	LabelMissingDiscriminator,
	LabelContentIDMismatch,
	LabelN2Ext1Unsupported,
	LabelContinuationArtifactMissing,
	LabelContinuationArtifactMismatch,
}

// Error is a contract rejection with one stable label.
type Error struct {
	Label  string
	Detail string
}

func (e *Error) Error() string {
	if e.Detail == "" {
		return e.Label
	}
	return e.Label + ": " + e.Detail
}

func isForbiddenHostIdentityKey(key string) bool {
	return identity.IsForbidden(key)
}

// FindForbiddenHostIdentityRaw scans a raw JSON value for a known Host identity
// key. It is the fixture-boundary form of identity.FindRaw.
func FindForbiddenHostIdentityRaw(raw json.RawMessage) string {
	return identity.FindRaw(raw)
}

// LabelOf maps a transport/parse/normalization error to the single F06 §4.2.7
// label it belongs to. It returns "" for errors outside the acceptance matrix
// (for example a bad SBI target that is not one of the 12 labels).
func LabelOf(err error) string {
	if err == nil {
		return ""
	}
	var contractError *Error
	if errors.As(err, &contractError) {
		return contractError.Label
	}
	var sbiError *sbi.Error
	if errors.As(err, &sbiError) {
		return labelForSBI(sbiError.Code)
	}
	var eventError *event.Error
	if errors.As(err, &eventError) {
		return labelForEvent(eventError.Code)
	}
	return ""
}

func labelForSBI(code string) string {
	switch code {
	case sbi.CodeBoundaryMissing, sbi.CodeMultipartInvalid,
		sbi.CodeJSONPartMissing, sbi.CodeJSONPartDuplicate,
		sbi.CodeJSONInvalid, sbi.CodeMediaTypeUnsupported,
		sbi.CodeCreateRequiresMultipart, sbi.CodeBodyTooLarge:
		return LabelMultipartInvalid
	case sbi.CodePartContentIDMissing, sbi.CodeContentIDDuplicate,
		sbi.CodeContentIDUnresolved, sbi.CodeContentIDUnreferenced,
		sbi.CodeContentIDDuplicateRef, sbi.CodeReferenceContentIDMissing,
		sbi.CodeMediaTypeMismatch, sbi.CodePartMediaTypeUnsupported,
		sbi.CodePartEmpty, sbi.CodeN2TypeWithoutPart,
		sbi.CodeN2Ext1TypeWithoutPart:
		return LabelContentIDMismatch
	case sbi.CodeMethodNotAllowed, sbi.CodePathUnsupported, sbi.CodeSmContextRefInvalid:
		return ""
	}
	return ""
}

func labelForEvent(code string) string {
	switch code {
	case event.CodeRequestInvalid:
		return LabelMultipartInvalid
	case event.CodeMissingRequiredSlot, event.CodeMissingDiscriminator:
		return LabelMissingDiscriminator
	case event.CodeN1Malformed, event.CodeN1Unsupported:
		return LabelN1TypeUnsupported
	case event.CodeN2TypeMissing, event.CodeN2TypeUnknown, event.CodeN2TypeUnsupported:
		return LabelN2TypeUnsupported
	case event.CodeN2TypeWithoutPart:
		return LabelContentIDMismatch
	case event.CodeN2Ext1TypeWithoutPart, event.CodeN2Ext1ContinuationUnspec:
		return LabelN2Ext1Unsupported
	case event.CodeConflictingDiscriminator:
		return LabelConflictNewContinuation
	case event.CodeUnsupportedContinuationN2:
		return LabelUnsupportedContinuationN2
	case event.CodeContinuationArtifactMissing:
		return LabelContinuationArtifactMissing
	case event.CodeContinuationArtifactMismatch:
		return LabelContinuationArtifactMismatch
	case event.CodeT0Blocked:
		return ""
	}
	return ""
}

// ValidatePayload enforces the closed four-key normalized payload. The OAS3
// `request` object stays open and is never scanned for Host identity: legitimate
// future 3GPP fields must be preserved verbatim. Wrapper and discriminator keys
// are closed; known Host identity keys take precedence over generic unknown
// keys per §4.2.7.
func ValidatePayload(eventType string, payload json.RawMessage) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(payload, &fields); err != nil || fields == nil {
		return &Error{Label: LabelMultipartInvalid, Detail: "normalized payload is not an object"}
	}

	allowed := map[string]struct{}{}
	switch eventType {
	case event.TypeCreate:
		allowed["operationId"] = struct{}{}
		allowed["request"] = struct{}{}
	case event.TypeUpdate, event.TypeContinuation:
		allowed["operationId"] = struct{}{}
		allowed["smContextRef"] = struct{}{}
		allowed["request"] = struct{}{}
		allowed["discriminator"] = struct{}{}
	default:
		return &Error{Label: LabelUnknownEnvelopeField, Detail: "unknown eventType " + eventType}
	}

	// §4.2.7 precedence: scan every wrapper value for a known Host identity
	// key before reporting any generic unknown key.
	for key, raw := range fields {
		if key == "request" {
			continue
		}
		if isForbiddenHostIdentityKey(key) {
			return &Error{Label: LabelHostIdentityLeak, Detail: key}
		}
		if found := FindForbiddenHostIdentityRaw(raw); found != "" {
			return &Error{Label: LabelHostIdentityLeak, Detail: found}
		}
	}
	for key := range fields {
		if _, ok := allowed[key]; !ok {
			return &Error{Label: LabelUnknownEnvelopeField, Detail: key}
		}
	}

	if err := requireStringConst(fields, "operationId", expectedOperation(eventType)); err != nil {
		return err
	}
	if _, present := fields["request"]; !present {
		return &Error{Label: LabelMultipartInvalid, Detail: "request missing"}
	}
	var requestObject map[string]json.RawMessage
	if err := json.Unmarshal(fields["request"], &requestObject); err != nil || requestObject == nil {
		return &Error{Label: LabelMultipartInvalid, Detail: "request is not an object"}
	}

	switch eventType {
	case event.TypeCreate:
		if _, present := fields["smContextRef"]; present {
			return &Error{Label: LabelUnknownEnvelopeField, Detail: "smContextRef on Create"}
		}
		if _, present := fields["discriminator"]; present {
			return &Error{Label: LabelUnknownEnvelopeField, Detail: "discriminator on Create"}
		}
		return nil
	case event.TypeUpdate:
		if err := requireSmContextRef(fields); err != nil {
			return err
		}
		return validateUpdateDiscriminator(fields)
	case event.TypeContinuation:
		if err := requireSmContextRef(fields); err != nil {
			return err
		}
		return validateContinuationDiscriminator(fields)
	}
	return nil
}

func expectedOperation(eventType string) string {
	if eventType == event.TypeCreate {
		return event.OperationCreate
	}
	return event.OperationUpdate
}

func requireSmContextRef(fields map[string]json.RawMessage) error {
	raw, present := fields["smContextRef"]
	if !present {
		return &Error{Label: LabelUnknownEnvelopeField, Detail: "smContextRef missing"}
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil || strings.TrimSpace(value) == "" {
		return &Error{Label: LabelUnknownEnvelopeField, Detail: "smContextRef"}
	}
	return nil
}

func requireStringConst(fields map[string]json.RawMessage, name, want string) error {
	raw, present := fields[name]
	if !present {
		return &Error{Label: LabelUnknownEnvelopeField, Detail: name + " missing"}
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil || value != want {
		return &Error{Label: LabelUnknownEnvelopeField, Detail: name}
	}
	return nil
}

func discriminatorFields(fields map[string]json.RawMessage) (map[string]json.RawMessage, error) {
	raw, present := fields["discriminator"]
	if !present {
		return nil, &Error{Label: LabelMissingDiscriminator, Detail: "discriminator missing"}
	}
	var discriminator map[string]json.RawMessage
	if err := json.Unmarshal(raw, &discriminator); err != nil || discriminator == nil {
		return nil, &Error{Label: LabelUnknownEnvelopeField, Detail: "discriminator is not an object"}
	}
	for key, value := range discriminator {
		if isForbiddenHostIdentityKey(key) {
			return nil, &Error{Label: LabelHostIdentityLeak, Detail: key}
		}
		if found := FindForbiddenHostIdentityRaw(value); found != "" {
			return nil, &Error{Label: LabelHostIdentityLeak, Detail: found}
		}
	}
	for key := range discriminator {
		switch key {
		case "n1MessageType", "n2SmInfoType":
		default:
			return nil, &Error{Label: LabelUnknownEnvelopeField, Detail: "discriminator." + key}
		}
	}
	return discriminator, nil
}

func discriminatorString(discriminator map[string]json.RawMessage, name string) (string, bool) {
	raw, present := discriminator[name]
	if !present {
		return "", false
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", true
	}
	return value, true
}

func validateUpdateDiscriminator(fields map[string]json.RawMessage) error {
	discriminator, err := discriminatorFields(fields)
	if err != nil {
		return err
	}
	n1, present := discriminatorString(discriminator, "n1MessageType")
	if !present {
		return &Error{Label: LabelMissingDiscriminator, Detail: "n1MessageType missing"}
	}
	if n1 != string(event.N1Modify) && n1 != string(event.N1Release) {
		return &Error{Label: LabelN1TypeUnsupported, Detail: n1}
	}
	if _, present := discriminator["n2SmInfoType"]; present {
		return &Error{Label: LabelUnknownEnvelopeField, Detail: "discriminator.n2SmInfoType on new Update"}
	}
	return nil
}

func validateContinuationDiscriminator(fields map[string]json.RawMessage) error {
	discriminator, err := discriminatorFields(fields)
	if err != nil {
		return err
	}
	n1, hasN1 := discriminatorString(discriminator, "n1MessageType")
	n2, hasN2 := discriminatorString(discriminator, "n2SmInfoType")
	if hasN1 && n1 != string(event.N1ReleaseComplete) {
		return &Error{Label: LabelN1TypeUnsupported, Detail: n1}
	}
	if hasN2 && !event.IsContinuationN2Type(n2) {
		if event.IsKnownN2Type(n2) {
			return &Error{Label: LabelUnsupportedContinuationN2, Detail: n2}
		}
		return &Error{Label: LabelN2TypeUnsupported, Detail: n2}
	}
	if !hasN1 && !hasN2 {
		return &Error{Label: LabelMissingDiscriminator, Detail: "continuation discriminator empty"}
	}
	return nil
}

// ValidateParts enforces the Event artifact invariant that the payload schema
// intentionally cannot express: continuation needs at least one matching
// confirmation descriptor, new Update needs n1.request, and descriptor slots
// are drawn only from the Event's frozen vocabulary.
func ValidateParts(eventType string, payload json.RawMessage, parts []event.Part) error {
	if err := ValidatePayload(eventType, payload); err != nil {
		return err
	}
	if err := validatePartMetadata(parts); err != nil {
		return err
	}
	switch eventType {
	case event.TypeCreate:
		return validateNewOperationParts(parts, false)
	case event.TypeUpdate:
		return validateNewOperationParts(parts, true)
	case event.TypeContinuation:
		if err := event.ValidateContinuationArtifacts(payload, parts); err != nil {
			return &Error{Label: LabelOf(err), Detail: err.Error()}
		}
		return nil
	}
	return &Error{Label: LabelUnknownEnvelopeField, Detail: "unknown eventType " + eventType}
}

func validatePartMetadata(parts []event.Part) error {
	for _, part := range parts {
		expected, ok := slot.MediaType(part.Slot)
		if !ok {
			return &Error{Label: LabelContentIDMismatch, Detail: "unknown slot " + part.Slot}
		}
		if part.MediaType != expected {
			return &Error{Label: LabelContentIDMismatch, Detail: part.Slot + "/" + part.MediaType}
		}
	}
	return nil
}

func validateNewOperationParts(parts []event.Part, requireN1 bool) error {
	seen := map[string]struct{}{}
	for _, part := range parts {
		switch part.Slot {
		case slot.N1Request, slot.N2Request, slot.N2Ext1Request:
		default:
			return &Error{Label: LabelContentIDMismatch, Detail: "unexpected slot " + part.Slot}
		}
		if _, duplicate := seen[part.Slot]; duplicate {
			return &Error{Label: LabelContentIDMismatch, Detail: "duplicate slot " + part.Slot}
		}
		seen[part.Slot] = struct{}{}
	}
	if requireN1 {
		if _, present := seen[slot.N1Request]; !present {
			return &Error{Label: LabelMissingDiscriminator, Detail: "n1.request missing"}
		}
	}
	return nil
}

// ValidateDescriptor enforces the closed Artifact descriptor shape and Host
// identity exclusion from a raw descriptor object.
func ValidateDescriptor(raw json.RawMessage) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return &Error{Label: LabelContentIDMismatch, Detail: "descriptor is not an object"}
	}
	allowed := map[string]struct{}{
		"slot": {}, "mediaType": {}, "contentId": {}, "stagingPath": {}, "byteLength": {},
	}
	for key, value := range fields {
		if isForbiddenHostIdentityKey(key) {
			return &Error{Label: LabelHostIdentityLeak, Detail: key}
		}
		if found := FindForbiddenHostIdentityRaw(value); found != "" {
			return &Error{Label: LabelHostIdentityLeak, Detail: found}
		}
	}
	for key := range fields {
		if _, ok := allowed[key]; !ok {
			return &Error{Label: LabelUnknownEnvelopeField, Detail: "descriptor." + key}
		}
	}
	var descriptor struct {
		Slot        string `json:"slot"`
		MediaType   string `json:"mediaType"`
		ContentID   string `json:"contentId"`
		StagingPath string `json:"stagingPath"`
		ByteLength  int64  `json:"byteLength"`
	}
	if err := json.Unmarshal(raw, &descriptor); err != nil {
		return &Error{Label: LabelContentIDMismatch, Detail: "descriptor fields"}
	}
	if descriptor.Slot == "" || descriptor.MediaType == "" || descriptor.StagingPath == "" || descriptor.ByteLength <= 0 {
		return &Error{Label: LabelContentIDMismatch, Detail: "descriptor incomplete"}
	}
	expectedMedia, ok := slot.MediaType(descriptor.Slot)
	if !ok || descriptor.MediaType != expectedMedia {
		return &Error{Label: LabelContentIDMismatch, Detail: "descriptor slot/mediaType"}
	}
	return nil
}

// ValidateSingleRejectJSON guards fixture hygiene: expected.reject.json carries
// exactly one label from the frozen set.
func ValidateSingleRejectJSON(label string) error {
	if label == "" {
		return fmt.Errorf("empty reject label")
	}
	for _, candidate := range RejectLabels {
		if label == candidate {
			return nil
		}
	}
	return fmt.Errorf("unknown reject label %q", label)
}
