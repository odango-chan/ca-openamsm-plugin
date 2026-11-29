package plugin

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/odango-chan/ca-openamsm-plugin/internal/delivery"
	"github.com/odango-chan/ca-openamsm-plugin/internal/ipc"
)

// handleAck enforces the closed ingress.ack allowlist. Any top-level Host
// identity field (runId, skillId, artifactRef, responseObligationId, deliveryId,
// responseChannelId, correlationId) fails strict decoding; the same key nested
// at any depth in error.details fails Ack.Validate, as does malformed details
// JSON. Both terminate the process as a protocol violation without delivering
// the ACK.
func (p *Plugin) handleAck(frame ipc.Frame) error {
	ack, err := ipc.DecodePayload[delivery.Ack](frame.Payload)
	if err != nil {
		return err
	}
	if err := ack.Validate(); err != nil {
		var identityError *delivery.HostIdentityError
		switch {
		case errors.As(err, &identityError):
			return p.violation("ACK_ERROR_DETAILS_HOST_IDENTITY", identityError.Key)
		case errors.Is(err, delivery.ErrMissingAckEventID):
			return p.violation("ACK_EVENT_ID_MISSING", frame.Type)
		case errors.Is(err, delivery.ErrInvalidAckDisposition):
			return p.violation("ACK_DISPOSITION_INVALID", ack.Disposition)
		default:
			return p.violation("ACK_ERROR_DETAILS_INVALID", frame.Type)
		}
	}
	if frame.CorrelationID == "" {
		return p.violation("ACK_CORRELATION_MISSING", frame.Type)
	}
	waiter := p.registry.ByIngressMessage(frame.CorrelationID)
	if waiter == nil {
		return p.violation("ACK_UNKNOWN_CORRELATION", frame.CorrelationID)
	}
	if waiter.EventID != ack.EventID {
		return p.violation("ACK_EVENT_MISMATCH", ack.EventID)
	}
	select {
	case waiter.AckCh <- ack:
		return nil
	default:
		return p.violation("ACK_DUPLICATE", ack.EventID)
	}
}

type dispatchFailure struct {
	code    string
	message string
}

// validateDispatch checks the rejected-result rules. A missing deliveryId is
// deliberately not part of this set: it is handled before this call as a
// protocol violation because delivery.result cannot echo an empty id.
func validateDispatch(dispatch delivery.Dispatch) *dispatchFailure {
	if dispatch.ResponseObligationID == "" {
		return &dispatchFailure{code: "RESPONSE_OBLIGATION_MISSING", message: "responseObligationId is required"}
	}
	if dispatch.ResponseChannelID == "" {
		return &dispatchFailure{code: "RESPONSE_CHANNEL_MISSING", message: "responseChannelId is required"}
	}
	if dispatch.EventType == "" {
		return &dispatchFailure{code: "EVENT_TYPE_MISSING", message: "eventType is required"}
	}
	if dispatch.StatusCode < 100 || dispatch.StatusCode > 599 {
		return &dispatchFailure{code: "STATUS_CODE_INVALID", message: "statusCode must be an HTTP status"}
	}
	if body := json.Valid(dispatch.Body); !body && len(dispatch.Body) > 0 {
		return &dispatchFailure{code: "BODY_INVALID", message: "body must be valid JSON"}
	}
	for _, artifact := range dispatch.Artifacts {
		if artifact.Slot == "" || artifact.MediaType == "" || artifact.StagingPath == "" || artifact.ByteLength < 0 {
			return &dispatchFailure{code: "ARTIFACT_DESCRIPTOR_INVALID", message: "incomplete outbound artifact descriptor"}
		}
	}
	return nil
}

// handleDispatch routes one Delivery to the live response waiter. The Host-owned
// responseObligationId is used only transiently inside the dispatch value; it is
// never stored on the waiter and never appears in delivery.result.
func (p *Plugin) handleDispatch(frame ipc.Frame) error {
	dispatch, err := ipc.DecodePayload[delivery.Dispatch](frame.Payload)
	if err != nil {
		return err
	}
	// delivery.result must echo the Host-provided deliveryId. A dispatch without
	// one is a protocol violation: do not emit an empty-ID result.
	if dispatch.DeliveryID == "" {
		return p.violation("DELIVERY_ID_MISSING", frame.Type)
	}
	if failure := validateDispatch(dispatch); failure != nil {
		p.sendResult(frame.MessageID, dispatch.DeliveryID, delivery.Failed(failure.code, failure.message))
		return nil
	}
	waiter, reason := p.registry.Claim(dispatch.ResponseChannelID, dispatch.EventType)
	if waiter == nil {
		p.sendResult(frame.MessageID, dispatch.DeliveryID, delivery.Failed(reason, "no live response channel for this dispatch"))
		return nil
	}
	select {
	case waiter.DispatchCh <- dispatch:
	default:
		p.sendResult(frame.MessageID, dispatch.DeliveryID, delivery.Failed("DISPATCH_DUPLICATE", "dispatch already queued for this channel"))
		return nil
	}
	select {
	case result := <-waiter.ResultCh:
		p.sendResult(frame.MessageID, dispatch.DeliveryID, result)
	case <-time.After(time.Duration(p.config.deliveryTimeout()) * time.Millisecond):
		p.sendResult(frame.MessageID, dispatch.DeliveryID, delivery.Failed("DELIVERY_RESULT_TIMEOUT", "live stream did not complete the response"))
	}
	return nil
}

func (p *Plugin) sendResult(correlationID, deliveryID string, result delivery.Result) {
	payload, ok := resultPayloadForPublication(deliveryID, result)
	if !ok {
		// Defense in depth: never publish an empty deliveryId or a result whose
		// disposition/identity cannot satisfy the delivery.result allowlist.
		p.logger.Printf("DELIVERY_RESULT_NOT_SENT code=DELIVERY_RESULT_UNPUBLISHABLE")
		return
	}
	messageID := p.nextMessageID("d")
	if err := p.writer.Send(messageID, correlationID, "delivery.result", payload); err != nil {
		p.logger.Printf("DELIVERY_RESULT_NOT_SENT code=%s", err)
	}
}

// resultPayloadForPublication builds the closed delivery.result payload and
// re-validates it. The first attempt is exact. If a nested Host identity in
// error.details is the only violation, the real failure code/message/retryable
// are preserved and only the unsafe free-form details are dropped; the payload
// is validated again before it may be sent. An empty deliveryId is never
// publishable because it cannot echo the Host value.
func resultPayloadForPublication(deliveryID string, result delivery.Result) (delivery.ResultPayload, bool) {
	if deliveryID == "" {
		return delivery.ResultPayload{}, false
	}
	payload := result.Payload(deliveryID)
	if payload.Validate() == nil {
		return payload, true
	}
	payload = result.Payload(deliveryID)
	if payload.Error != nil {
		payload.Error = &delivery.SafeError{
			Code:      payload.Error.Code,
			Message:   payload.Error.Message,
			Retryable: payload.Error.Retryable,
		}
	}
	if payload.Validate() != nil {
		return delivery.ResultPayload{}, false
	}
	return payload, true
}

type cancelPayload struct {
	TargetMessageID   string `json:"targetMessageId"`
	TargetOperationID string `json:"targetOperationId"`
	Reason            string `json:"reason"`
}

type cancelledPayload struct {
	TargetMessageID   string `json:"targetMessageId,omitempty"`
	TargetOperationID string `json:"targetOperationId,omitempty"`
	Disposition       string `json:"disposition"`
}

func (p *Plugin) handleCancel(frame ipc.Frame) error {
	payload, err := ipc.DecodePayload[cancelPayload](frame.Payload)
	if err != nil {
		return err
	}
	hasMessage := payload.TargetMessageID != ""
	hasOperation := payload.TargetOperationID != ""
	if hasMessage == hasOperation {
		return p.violation("CANCEL_TARGET_INVALID", frame.Type)
	}
	if hasOperation {
		if waiter := p.registry.CancelEvent(payload.TargetOperationID); waiter != nil {
			waiter.Cancel("cancelled")
			return p.sendCancelled(frame, cancelledPayload{TargetOperationID: payload.TargetOperationID, Disposition: "cancelled"})
		}
		return p.sendCancelled(frame, cancelledPayload{TargetOperationID: payload.TargetOperationID, Disposition: "too_late"})
	}
	if payload.TargetMessageID == p.initializeMessageID {
		return p.sendCancelled(frame, cancelledPayload{TargetMessageID: payload.TargetMessageID, Disposition: "unsupported"})
	}
	if waiter := p.registry.CancelMessage(payload.TargetMessageID); waiter != nil {
		waiter.Cancel("cancelled")
		return p.sendCancelled(frame, cancelledPayload{TargetMessageID: payload.TargetMessageID, Disposition: "cancelled"})
	}
	return p.sendCancelled(frame, cancelledPayload{TargetMessageID: payload.TargetMessageID, Disposition: "too_late"})
}

func (p *Plugin) sendCancelled(frame ipc.Frame, payload cancelledPayload) error {
	return p.writer.Send(p.nextMessageID("c"), frame.MessageID, "plugin.cancelled", payload)
}

type shutdownPayload struct {
	GracePeriodMs int64 `json:"gracePeriodMs"`
}

type stoppedPayload struct {
	InFlightCount int `json:"inFlightCount"`
}

func (p *Plugin) handleShutdown(frame ipc.Frame) error {
	payload, err := ipc.DecodePayload[shutdownPayload](frame.Payload)
	if err != nil {
		return err
	}
	if payload.GracePeriodMs < 0 {
		return p.violation("SHUTDOWN_GRACE_INVALID", frame.Type)
	}
	p.shuttingDown.Store(true)
	grace := time.Duration(p.config.shutdownGrace()) * time.Millisecond
	if payload.GracePeriodMs > 0 {
		grace = time.Duration(payload.GracePeriodMs) * time.Millisecond
	}
	if p.server != nil {
		ctx, cancel := p.shutdownContext()
		_ = p.server.Shutdown(ctx)
		cancel()
	}
	live := p.registry.All()
	for _, waiter := range live {
		p.registry.Remove(waiter.ChannelID)
		waiter.Cancel("shutdown")
	}
	finished := make(chan struct{})
	go func() {
		p.inFlight.Wait()
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(grace):
	}
	return p.writer.Send(p.nextMessageID("s"), frame.MessageID, "plugin.stopped", stoppedPayload{InFlightCount: len(live)})
}
