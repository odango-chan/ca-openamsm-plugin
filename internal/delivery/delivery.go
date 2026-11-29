// Package delivery owns the Plugin-local response-channel waiters and the
// Delivery identity contract. Host-owned identities (responseObligationId,
// Run, Skill, artifactRef) are never stored on a waiter.
package delivery

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/odango-chan/ca-openamsm-plugin/internal/identity"
)

// Ack dispositions from IPC v1alpha1.
const (
	AckAccepted          = "accepted"
	AckDuplicateAttached = "duplicate_attached"
	AckConflict          = "conflict"
	AckRejected          = "rejected"
)

// Delivery dispositions from IPC v1alpha1.
const (
	DispositionDelivered = "delivered"
	DispositionFailed    = "failed"
	DispositionUnknown   = "unknown"
)

// SafeError is the IPC error object. Details carries only safe diagnostics and
// is recursively scanned before use: a Host identity key at any nesting depth
// (including inside arrays) fails the frame closed.
type SafeError struct {
	Code      string          `json:"code"`
	Message   string          `json:"message"`
	Retryable bool            `json:"retryable"`
	Details   json.RawMessage `json:"details,omitempty"`
}

// HostIdentityError reports the first banned key found in arbitrary JSON.
type HostIdentityError struct{ Key string }

func (e *HostIdentityError) Error() string { return "Host identity key " + e.Key }

// ValidateNoHostIdentity recursively scans arbitrary JSON for a Host identity
// key. Objects and arrays at any depth are inspected; malformed or trailing
// JSON fails closed. A nil/empty or JSON null value has nothing to scan. The
// closed key set and the recursion live in internal/identity so the payload,
// descriptor, ack and result boundaries share one list and one scanner.
func ValidateNoHostIdentity(raw json.RawMessage) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil
	}
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return fmt.Errorf("invalid details JSON: %w", err)
	}
	if _, err := decoder.Token(); err != io.EOF {
		return fmt.Errorf("trailing data after details JSON")
	}
	if key := identity.Find(value); key != "" {
		return &HostIdentityError{Key: key}
	}
	return nil
}

// Ack is the closed ingress.ack payload. The struct defines the allowlist: any
// Host identity (runId, skillId, artifactRef, responseObligationId, deliveryId)
// fails strict decoding.
type Ack struct {
	EventID     string     `json:"eventId"`
	Disposition string     `json:"disposition"`
	Error       *SafeError `json:"error,omitempty"`
}

// Errors reported by the closed ingress.ack and delivery.result allowlists.
var (
	// ErrHostIdentityLeak reports a forbidden Host identity key nested inside a
	// safe-error details object.
	ErrHostIdentityLeak = errors.New("forbidden Host identity key")
	// ErrMissingAckEventID reports an ingress.ack without eventId.
	ErrMissingAckEventID = errors.New("eventId is required")
	// ErrInvalidAckDisposition reports a disposition outside the frozen set.
	ErrInvalidAckDisposition = errors.New("invalid ack disposition")
)

// ValidAckDisposition reports whether the value belongs to the frozen set.
func ValidAckDisposition(value string) bool {
	switch value {
	case AckAccepted, AckDuplicateAttached, AckConflict, AckRejected:
		return true
	}
	return false
}

// Validate enforces the closed ingress.ack allowlist. Top-level Host identity
// keys already fail strict IPC decoding; this method additionally rejects a
// forbidden key nested at any depth inside error.details.
func (a Ack) Validate() error {
	if a.EventID == "" {
		return ErrMissingAckEventID
	}
	if !ValidAckDisposition(a.Disposition) {
		return ErrInvalidAckDisposition
	}
	return a.Error.Validate()
}

// Validate rejects a forbidden Host identity key nested anywhere in the
// free-form details, and fails closed when the details JSON is malformed.
func (e *SafeError) Validate() error {
	if e == nil {
		return nil
	}
	err := ValidateNoHostIdentity(e.Details)
	if err == nil {
		return nil
	}
	var identityError *HostIdentityError
	if errors.As(err, &identityError) {
		return errors.Join(ErrHostIdentityLeak, err)
	}
	return err
}

// OutboundArtifact is one Host-staged delivery output descriptor.
type OutboundArtifact struct {
	Slot        string `json:"slot"`
	MediaType   string `json:"mediaType"`
	ContentID   string `json:"contentId,omitempty"`
	StagingPath string `json:"stagingPath"`
	ByteLength  int64  `json:"byteLength"`
}

// Dispatch is the closed delivery.dispatch payload.
type Dispatch struct {
	DeliveryID           string             `json:"deliveryId"`
	ResponseObligationID string             `json:"responseObligationId"`
	ResponseChannelID    string             `json:"responseChannelId"`
	EventType            string             `json:"eventType"`
	StatusCode           int                `json:"statusCode"`
	Headers              map[string]string  `json:"headers"`
	Body                 json.RawMessage    `json:"body"`
	Artifacts            []OutboundArtifact `json:"artifacts"`
}

// Result is the internal Delivery outcome for one dispatch.
type Result struct {
	Disposition string
	StatusCode  *int
	Error       *SafeError
}

// Delivered builds a delivered result.
func Delivered(statusCode int) Result {
	value := statusCode
	return Result{Disposition: DispositionDelivered, StatusCode: &value}
}

// Failed builds a failed result with safe diagnostics.
func Failed(code, message string) Result {
	return Result{Disposition: DispositionFailed, Error: &SafeError{Code: code, Message: message, Retryable: false}}
}

// ResultPayload is the closed delivery.result payload. It has no field for
// responseObligationId, responseChannelId, runId or artifactRef.
type ResultPayload struct {
	DeliveryID  string     `json:"deliveryId"`
	Disposition string     `json:"disposition"`
	StatusCode  *int       `json:"statusCode,omitempty"`
	Error       *SafeError `json:"error,omitempty"`
}

// Payload projects a Result for the IPC frame.
func (r Result) Payload(deliveryID string) ResultPayload {
	return ResultPayload{DeliveryID: deliveryID, Disposition: r.Disposition, StatusCode: r.StatusCode, Error: r.Error}
}

// Validate enforces the delivery.result allowlist. deliveryId must be echoed;
// every other Host identity key, including a nested details key, is forbidden.
func (p ResultPayload) Validate() error {
	if p.DeliveryID == "" {
		return errors.New("deliveryId is required")
	}
	switch p.Disposition {
	case DispositionDelivered, DispositionFailed, DispositionUnknown:
	default:
		return errors.New("invalid delivery disposition")
	}
	if p.Error != nil {
		return p.Error.Validate()
	}
	return nil
}

// Waiter is the in-memory response waiter for one live HTTP/2 stream.
type Waiter struct {
	ChannelID        string
	EventID          string
	EventType        string
	IngressMessageID string
	AckCh            chan Ack
	DispatchCh       chan Dispatch
	ResultCh         chan Result
	CancelCh         chan string
	Created          time.Time
	consumed         bool
}

// Cancel signals that the live request must be abandoned.
func (w *Waiter) Cancel(reason string) {
	select {
	case w.CancelCh <- reason:
	default:
	}
}

// Registry routes ACKs, dispatches and cancels to Plugin-local waiters. It
// never holds Host-owned obligation or Run identity.
type Registry struct {
	mu        sync.Mutex
	byChannel map[string]*Waiter
	byIngress map[string]*Waiter
	byEvent   map[string]*Waiter
}

// NewRegistry builds an empty Registry.
func NewRegistry() *Registry {
	return &Registry{
		byChannel: map[string]*Waiter{},
		byIngress: map[string]*Waiter{},
		byEvent:   map[string]*Waiter{},
	}
}

// Register creates a waiter with fresh Plugin-local identifiers.
func (r *Registry) Register(eventID, eventType string) (*Waiter, error) {
	channelID, err := randomID("ch-")
	if err != nil {
		return nil, err
	}
	waiter := &Waiter{
		ChannelID:  channelID,
		EventID:    eventID,
		EventType:  eventType,
		AckCh:      make(chan Ack, 1),
		DispatchCh: make(chan Dispatch, 1),
		ResultCh:   make(chan Result, 1),
		CancelCh:   make(chan string, 1),
		Created:    time.Now(),
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byChannel[channelID] = waiter
	r.byEvent[eventID] = waiter
	return waiter, nil
}

// BindIngressMessage records the outbound ingress.event messageId so the ACK
// correlation can be resolved.
func (r *Registry) BindIngressMessage(channelID, messageID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	waiter, ok := r.byChannel[channelID]
	if !ok {
		return errUnknownChannel
	}
	waiter.IngressMessageID = messageID
	r.byIngress[messageID] = waiter
	return nil
}

// ByIngressMessage resolves an ingress.ack correlationId.
func (r *Registry) ByIngressMessage(messageID string) *Waiter {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.byIngress[messageID]
}

// Claim atomically consumes the waiter for a dispatch when the event type
// matches. A nil waiter means the channel is unknown or already consumed.
func (r *Registry) Claim(channelID, eventType string) (*Waiter, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	waiter, ok := r.byChannel[channelID]
	if !ok || waiter.consumed {
		return nil, "UNKNOWN_RESPONSE_CHANNEL"
	}
	if waiter.EventType != eventType {
		return nil, "EVENT_TYPE_MISMATCH"
	}
	waiter.consumed = true
	r.removeLocked(waiter)
	return waiter, ""
}

// CancelEvent consumes a waiter by Event ID for host.cancel.
func (r *Registry) CancelEvent(eventID string) *Waiter {
	r.mu.Lock()
	defer r.mu.Unlock()
	waiter, ok := r.byEvent[eventID]
	if !ok {
		return nil
	}
	waiter.consumed = true
	r.removeLocked(waiter)
	return waiter
}

// CancelMessage consumes a waiter by its ingress.event messageId.
func (r *Registry) CancelMessage(messageID string) *Waiter {
	r.mu.Lock()
	defer r.mu.Unlock()
	waiter, ok := r.byIngress[messageID]
	if !ok {
		return nil
	}
	waiter.consumed = true
	r.removeLocked(waiter)
	return waiter
}

// Remove drops a waiter from all indexes.
func (r *Registry) Remove(channelID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if waiter, ok := r.byChannel[channelID]; ok {
		r.removeLocked(waiter)
	}
}

// All returns a snapshot for shutdown cancellation.
func (r *Registry) All() []*Waiter {
	r.mu.Lock()
	defer r.mu.Unlock()
	waiters := make([]*Waiter, 0, len(r.byChannel))
	for _, waiter := range r.byChannel {
		waiters = append(waiters, waiter)
	}
	return waiters
}

// Count returns live waiters.
func (r *Registry) Count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.byChannel)
}

func (r *Registry) removeLocked(waiter *Waiter) {
	delete(r.byChannel, waiter.ChannelID)
	delete(r.byEvent, waiter.EventID)
	if waiter.IngressMessageID != "" {
		delete(r.byIngress, waiter.IngressMessageID)
	}
}

var errUnknownChannel = &RegistryError{Code: "REGISTRY_UNKNOWN_CHANNEL"}

// RegistryError is a stable registry diagnostic.
type RegistryError struct{ Code string }

func (e *RegistryError) Error() string { return e.Code }

func randomID(prefix string) (string, error) {
	buffer := make([]byte, 8)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(buffer), nil
}
