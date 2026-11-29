package plugin

import (
	"encoding/json"
	"testing"

	"github.com/odango-chan/ca-openamsm-plugin/internal/delivery"
)

func TestDeliveryResultPublicationRequiresEchoID(t *testing.T) {
	// F06 §4.2.2 requires delivery.result to echo the Host-provided
	// deliveryId. No payload exists for an empty id, so it must never be
	// published even as a rejected-result fallback.
	if _, ok := resultPayloadForPublication("", delivery.Failed("X", "safe")); ok {
		t.Fatalf("empty deliveryId must not be publishable")
	}
}

func TestDeliveryResultFallbackPreservesFailureCode(t *testing.T) {
	result := delivery.Failed("DELIVERY_ARTIFACT_STAGING_PATH_ESCAPE", "artifact staging path rejected")
	result.Error.Details = json.RawMessage(`{"artifactRef":"host-artifact-1"}`)

	payload, ok := resultPayloadForPublication("del-1", result)
	if !ok {
		t.Fatalf("a sanitizable result must still be publishable")
	}
	if payload.DeliveryID != "del-1" {
		t.Fatalf("deliveryId echo = %q", payload.DeliveryID)
	}
	if payload.Disposition != delivery.DispositionFailed {
		t.Fatalf("disposition = %q", payload.Disposition)
	}
	if payload.Error == nil {
		t.Fatalf("safe error missing")
	}
	if payload.Error.Code != "DELIVERY_ARTIFACT_STAGING_PATH_ESCAPE" {
		t.Fatalf("failure code was replaced: %q", payload.Error.Code)
	}
	if payload.Error.Message != "artifact staging path rejected" {
		t.Fatalf("failure message was replaced: %q", payload.Error.Message)
	}
	if len(payload.Error.Details) != 0 {
		t.Fatalf("unsafe nested details survived: %s", payload.Error.Details)
	}
	if err := payload.Validate(); err != nil {
		t.Fatalf("sanitized payload must validate: %v", err)
	}
}

func TestDeliveryResultNormalPathIsUnchanged(t *testing.T) {
	payload, ok := resultPayloadForPublication("del-2", delivery.Delivered(201))
	if !ok {
		t.Fatalf("delivered result must be publishable")
	}
	if payload.DeliveryID != "del-2" || payload.Disposition != delivery.DispositionDelivered {
		t.Fatalf("payload = %+v", payload)
	}
	if payload.StatusCode == nil || *payload.StatusCode != 201 {
		t.Fatalf("statusCode = %v", payload.StatusCode)
	}
}
