package event

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/odango-chan/ca-openamsm-plugin/internal/slot"
)

// Event types frozen by F06 §4.1.
const (
	TypeCreate       = "nsmf.create-sm-context"
	TypeUpdate       = "nsmf.update-sm-context"
	TypeContinuation = "nsmf.update-sm-context.continuation"

	OperationCreate = "PostSmContexts"
	OperationUpdate = "UpdateSmContext"
)

// Error codes produced by Event normalization.
const (
	CodeRequestInvalid               = "REQUEST_INVALID"
	CodeMissingRequiredSlot          = "MISSING_REQUIRED_SLOT"
	CodeMissingDiscriminator         = "MISSING_DISCRIMINATOR"
	CodeN1Malformed                  = "N1_MALFORMED"
	CodeN1Unsupported                = "N1_UNSUPPORTED"
	CodeT0Blocked                    = "T0_BLOCKED_EXTERNAL_INPUT"
	CodeN2TypeMissing                = "N2_TYPE_MISSING"
	CodeN2TypeUnknown                = "N2_TYPE_UNKNOWN"
	CodeN2TypeUnsupported            = "N2_TYPE_UNSUPPORTED"
	CodeN2TypeWithoutPart            = "N2_TYPE_WITHOUT_PART"
	CodeN2Ext1TypeWithoutPart        = "N2_EXT1_TYPE_WITHOUT_PART"
	CodeConflictingDiscriminator     = "CONFLICTING_DISCRIMINATOR"
	CodeUnsupportedContinuationN2    = "UNSUPPORTED_CONTINUATION_N2"
	CodeN2Ext1ContinuationUnspec     = "N2_EXT1_CONTINUATION_UNSPECIFIED"
	CodeContinuationArtifactMissing  = "CONTINUATION_ARTIFACT_MISSING"
	CodeContinuationArtifactMismatch = "CONTINUATION_ARTIFACT_MISMATCH"
)

// Error is a normalization failure with a stable code.
type Error struct {
	Code   string
	Detail string
	Err    error
}

func (e *Error) Error() string {
	message := e.Code
	if e.Detail != "" {
		message += ": " + e.Detail
	}
	if e.Err != nil {
		message += ": " + e.Err.Error()
	}
	return message
}

func (e *Error) Unwrap() error { return e.Err }

// BinaryPart is one raw SBI binary part resolved from multipart/related.
type BinaryPart struct {
	ContentID string
	MediaType string
	Bytes     []byte
}

// Input is the parsed SBI request before classification.
type Input struct {
	Operation    string
	SmContextRef string
	Request      json.RawMessage
	N1           *BinaryPart
	N2           *BinaryPart
	N2Ext1       *BinaryPart
	N2Type       string
	N2Ext1Type   string
}

// Part is one normalized Event artifact to stage.
type Part struct {
	Slot      string
	MediaType string
	ContentID string
	Bytes     []byte
}

// Event is one normalized Event.
type Event struct {
	Type    string
	Payload json.RawMessage
	Parts   []Part
}

type discriminator struct {
	N1MessageType string `json:"n1MessageType,omitempty"`
	N2SmInfoType  string `json:"n2SmInfoType,omitempty"`
}

type eventPayload struct {
	OperationID   string          `json:"operationId"`
	SmContextRef  string          `json:"smContextRef,omitempty"`
	Request       json.RawMessage `json:"request"`
	Discriminator *discriminator  `json:"discriminator,omitempty"`
}

// Normalize maps one parsed SBI request to the frozen Event contract. It never
// derives business fields, Skill identity, Run identity or artifact references.
func Normalize(input Input, classifier Classifier) (Event, error) {
	request := bytes.TrimSpace(input.Request)
	if len(request) == 0 || request[0] != '{' || !json.Valid(request) {
		return Event{}, &Error{Code: CodeRequestInvalid}
	}
	switch input.Operation {
	case OperationCreate:
		return normalizeCreate(input, request)
	case OperationUpdate:
		return normalizeUpdate(input, request, classifier)
	default:
		return Event{}, &Error{Code: CodeRequestInvalid, Detail: "operation"}
	}
}

func normalizeCreate(input Input, request json.RawMessage) (Event, error) {
	// PostSmContexts has no NAS operation discriminator. Its OAS3 optional
	// n1SmMsg/n2SmInfo/n2SmInfoExt1 references are selected by the actual JSON;
	// a Create without any binary reference is valid and produces no descriptor.
	if input.N2 != nil && input.N2Type != "" && !IsKnownN2Type(input.N2Type) {
		return Event{}, &Error{Code: CodeN2TypeUnknown, Detail: input.N2Type}
	}
	if input.N2 == nil && input.N2Type != "" {
		return Event{}, &Error{Code: CodeN2TypeWithoutPart, Detail: input.N2Type}
	}
	if input.N2Ext1 == nil && input.N2Ext1Type != "" {
		return Event{}, &Error{Code: CodeN2Ext1TypeWithoutPart, Detail: input.N2Ext1Type}
	}
	if input.N2Ext1Type != "" && !IsKnownN2Type(input.N2Ext1Type) {
		return Event{}, &Error{Code: CodeN2TypeUnknown, Detail: input.N2Ext1Type}
	}

	parts := make([]Part, 0, 3)
	if input.N1 != nil {
		parts = append(parts, partFor(slot.N1Request, input.N1))
	}
	if input.N2 != nil {
		parts = append(parts, partFor(slot.N2Request, input.N2))
	}
	if input.N2Ext1 != nil {
		parts = append(parts, partFor(slot.N2Ext1Request, input.N2Ext1))
	}
	payload, err := marshalPayload(eventPayload{
		OperationID: OperationCreate,
		Request:     request,
	})
	if err != nil {
		return Event{}, err
	}
	return Event{Type: TypeCreate, Payload: payload, Parts: parts}, nil
}

func normalizeUpdate(input Input, request json.RawMessage, classifier Classifier) (Event, error) {
	// F06 §4.2.7 precedence, steps 4→6. N1 classification precedes the N2
	// classification/type checks so an unsupported N1 keeps the N1 label even
	// when N2 is also unsupported in the same request. Part/type integrity is
	// still decided before the Event-producing branches, and step 6 (no
	// classifiable N1/N2) is only reported after both sides were inspected.
	// The T0 seam is a pure classifier, so invoking it first changes no state.
	var class N1Class
	if input.N1 != nil {
		if classifier == nil {
			return Event{}, &Error{Code: CodeT0Blocked, Detail: "classifier not configured"}
		}
		classified, err := classifier.ClassifyN1(input.N1.Bytes)
		if err != nil {
			switch {
			case errors.Is(err, ErrBlockedExternalInput):
				return Event{}, &Error{Code: CodeT0Blocked, Detail: err.Error(), Err: err}
			case errors.Is(err, ErrMalformedN1):
				return Event{}, &Error{Code: CodeN1Malformed, Detail: err.Error(), Err: err}
			case errors.Is(err, ErrUnsupportedN1):
				return Event{}, &Error{Code: CodeN1Unsupported, Detail: err.Error(), Err: err}
			default:
				return Event{}, &Error{Code: CodeT0Blocked, Detail: err.Error(), Err: err}
			}
		}
		class = classified
	}

	if input.N2 != nil && input.N2Type == "" {
		return Event{}, &Error{Code: CodeN2TypeMissing}
	}
	if input.N2 == nil && input.N2Type != "" {
		return Event{}, &Error{Code: CodeN2TypeWithoutPart, Detail: input.N2Type}
	}
	if input.N2Type != "" && !IsKnownN2Type(input.N2Type) {
		return Event{}, &Error{Code: CodeN2TypeUnknown, Detail: input.N2Type}
	}
	if input.N2Ext1 == nil && input.N2Ext1Type != "" {
		return Event{}, &Error{Code: CodeN2Ext1TypeWithoutPart, Detail: input.N2Ext1Type}
	}
	if input.N2Ext1Type != "" && !IsKnownN2Type(input.N2Ext1Type) {
		return Event{}, &Error{Code: CodeN2TypeUnknown, Detail: input.N2Ext1Type}
	}
	continuationN2 := IsContinuationN2Type(input.N2Type)

	if input.N1 == nil {
		// N2-only continuation is a frozen F06 §4.2.4 case and needs no NAS
		// classifier. A new Modify or Release always carries N1.
		if continuationN2 {
			if input.N2Ext1 != nil {
				return Event{}, &Error{Code: CodeN2Ext1ContinuationUnspec, Detail: "no frozen continuation Ext1 slot"}
			}
			payload, err := marshalPayload(eventPayload{
				OperationID:   OperationUpdate,
				SmContextRef:  input.SmContextRef,
				Request:       request,
				Discriminator: &discriminator{N2SmInfoType: input.N2Type},
			})
			if err != nil {
				return Event{}, err
			}
			normalized := Event{
				Type:    TypeContinuation,
				Payload: payload,
				Parts:   []Part{partFor(slot.N2Confirmation, input.N2)},
			}
			if err := ValidateContinuationArtifacts(payload, normalized.Parts); err != nil {
				return Event{}, err
			}
			return normalized, nil
		}
		// Step 4 covers any known non-completion N2 without a 0xC9/0xD1 new
		// operation: it is not a completion, not a continuation and not a new
		// operation, so it must be N2_TYPE_UNSUPPORTED, never step 6
		// (MISSING_DISCRIMINATOR). Step 6 is reserved for Update requests with
		// no classifiable N1/N2 at all.
		if input.N2 != nil || input.N2Type != "" {
			return Event{}, &Error{Code: CodeN2TypeUnsupported, Detail: input.N2Type}
		}
		return Event{}, &Error{Code: CodeMissingDiscriminator, Detail: "no classifiable N1/N2 discriminator"}
	}

	switch class {
	case N1ReleaseComplete:
		// 0xD4 may only pair with one of the three N2 completion responses.
		// Any other known N2 type is a distinct unsupported-continuation branch,
		// not a new-operation conflict.
		if input.N2 != nil && !continuationN2 {
			return Event{}, &Error{Code: CodeUnsupportedContinuationN2, Detail: "0xD4+" + input.N2Type}
		}
		if input.N2Ext1 != nil {
			return Event{}, &Error{Code: CodeN2Ext1ContinuationUnspec, Detail: "no frozen continuation Ext1 slot"}
		}
		parts := []Part{partFor(slot.N1Confirmation, input.N1)}
		value := &discriminator{N1MessageType: string(N1ReleaseComplete)}
		if input.N2 != nil {
			parts = append(parts, partFor(slot.N2Confirmation, input.N2))
			value.N2SmInfoType = input.N2Type
		}
		payload, err := marshalPayload(eventPayload{
			OperationID:   OperationUpdate,
			SmContextRef:  input.SmContextRef,
			Request:       request,
			Discriminator: value,
		})
		if err != nil {
			return Event{}, err
		}
		normalized := Event{Type: TypeContinuation, Payload: payload, Parts: parts}
		if err := ValidateContinuationArtifacts(payload, parts); err != nil {
			return Event{}, err
		}
		return normalized, nil
	case N1Modify, N1Release:
		if input.N2 != nil && continuationN2 {
			return Event{}, &Error{Code: CodeConflictingDiscriminator, Detail: string(class) + "+" + input.N2Type}
		}
		parts := []Part{partFor(slot.N1Request, input.N1)}
		if input.N2 != nil {
			parts = append(parts, partFor(slot.N2Request, input.N2))
		}
		if input.N2Ext1 != nil {
			parts = append(parts, partFor(slot.N2Ext1Request, input.N2Ext1))
		}
		payload, err := marshalPayload(eventPayload{
			OperationID:   OperationUpdate,
			SmContextRef:  input.SmContextRef,
			Request:       request,
			Discriminator: &discriminator{N1MessageType: string(class)},
		})
		if err != nil {
			return Event{}, err
		}
		return Event{Type: TypeUpdate, Payload: payload, Parts: parts}, nil
	default:
		return Event{}, &Error{Code: CodeN1Unsupported, Detail: string(class)}
	}
}

// ValidateContinuationArtifacts enforces the F06 §4.2.5 continuation artifact
// invariant outside the four-key payload schema: at least one confirmation
// descriptor must exist, and the N1/N2 descriptor count/slot must correspond
// one-to-one with the discriminator paths. A zero-descriptor continuation is
// CONTINUATION_ARTIFACT_MISSING; any present-but-mismatched set is
// CONTINUATION_ARTIFACT_MISMATCH.
func ValidateContinuationArtifacts(payload json.RawMessage, parts []Part) error {
	var value struct {
		Request       json.RawMessage `json:"request"`
		Discriminator *discriminator  `json:"discriminator"`
	}
	if err := json.Unmarshal(payload, &value); err != nil {
		return &Error{Code: CodeRequestInvalid, Detail: "continuation payload", Err: err}
	}
	if value.Discriminator == nil {
		return &Error{Code: CodeMissingDiscriminator, Detail: "continuation without discriminator"}
	}
	wantN1 := value.Discriminator.N1MessageType == string(N1ReleaseComplete)
	wantN2 := IsContinuationN2Type(value.Discriminator.N2SmInfoType)
	if !wantN1 && !wantN2 {
		return &Error{Code: CodeMissingDiscriminator, Detail: "continuation without frozen discriminator"}
	}
	// F06 §4.2.4: when request.n2SmInfoType and discriminator.n2SmInfoType are
	// both present they must be equal; a mismatch is a step-5 conflict, not an
	// artifact fault. Normalize always derives both from one input, so this is
	// the defensive contract boundary for future/Host-side payload builders.
	if wantN2 {
		requestN2, present, err := requestN2SmInfoType(value.Request)
		if err != nil {
			return err
		}
		if present && requestN2 != value.Discriminator.N2SmInfoType {
			return &Error{
				Code:   CodeConflictingDiscriminator,
				Detail: "request.n2SmInfoType=" + requestN2 + " discriminator.n2SmInfoType=" + value.Discriminator.N2SmInfoType,
			}
		}
	}
	if len(parts) == 0 {
		return &Error{Code: CodeContinuationArtifactMissing}
	}
	n1Count, n2Count := 0, 0
	for _, part := range parts {
		switch part.Slot {
		case slot.N1Confirmation:
			n1Count++
		case slot.N2Confirmation:
			n2Count++
		default:
			return &Error{Code: CodeContinuationArtifactMismatch, Detail: "unexpected slot " + part.Slot}
		}
	}
	wantN1Count, wantN2Count := 0, 0
	if wantN1 {
		wantN1Count = 1
	}
	if wantN2 {
		wantN2Count = 1
	}
	if n1Count != wantN1Count || n2Count != wantN2Count {
		return &Error{Code: CodeContinuationArtifactMismatch, Detail: fmt.Sprintf("n1=%d n2=%d", n1Count, n2Count)}
	}
	return nil
}

// requestN2SmInfoType reads request.n2SmInfoType from the verbatim OAS3 request
// object without rewriting it. present is false when the field is absent; an
// empty string is reported as present because it still contradicts a
// non-empty discriminator value.
func requestN2SmInfoType(request json.RawMessage) (value string, present bool, err error) {
	if len(request) == 0 {
		return "", false, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(request, &fields); err != nil || fields == nil {
		return "", false, &Error{Code: CodeRequestInvalid, Detail: "continuation request is not an object"}
	}
	raw, ok := fields["n2SmInfoType"]
	if !ok {
		return "", false, nil
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", true, &Error{Code: CodeRequestInvalid, Detail: "request.n2SmInfoType is not a string", Err: err}
	}
	return value, true, nil
}

func partFor(slotName string, part *BinaryPart) Part {
	mediaType, _ := slot.MediaType(slotName)
	return Part{Slot: slotName, MediaType: mediaType, ContentID: part.ContentID, Bytes: part.Bytes}
}

func marshalPayload(value eventPayload) (json.RawMessage, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, &Error{Code: CodeRequestInvalid, Detail: fmt.Sprintf("encode payload: %v", err)}
	}
	return encoded, nil
}
