package contract_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/odango-chan/ca-openamsm-plugin/internal/contract"
	"github.com/odango-chan/ca-openamsm-plugin/internal/delivery"
	"github.com/odango-chan/ca-openamsm-plugin/internal/event"
	"github.com/odango-chan/ca-openamsm-plugin/internal/identity"
	"github.com/odango-chan/ca-openamsm-plugin/internal/ipc"
	"github.com/odango-chan/ca-openamsm-plugin/internal/manifest"
	"github.com/odango-chan/ca-openamsm-plugin/internal/sbi"
	"github.com/odango-chan/ca-openamsm-plugin/internal/slot"
	"github.com/odango-chan/ca-openamsm-plugin/internal/testsupport"
)

const (
	fixtureRoot = "../../testdata/fixtures/event-contract/v1"
	fixtureRef  = "ref-fixture-1"
)

var fixedCases = []string{
	"create-n1-n2",
	"create-unknown-request-field",
	"create-no-binary",
	"update-modify-0xc9-n1-n2",
	"update-ue-release-0xd1",
	"update-modify-n2-ext1",
	"continuation-n1-0xd4",
	"continuation-n2-setup-rsp",
	"continuation-n2-mod-rsp",
	"continuation-n2-rel-rsp",
	"continuation-dual-n1-0xd4-n2-rel-rsp",
	"negative-conflict-new-continuation",
	"negative-unsupported-continuation-n2",
	"negative-missing-discriminator",
	"negative-unknown-n1-message-type",
	"negative-unknown-n2-type",
	"negative-content-id-missing",
	"negative-content-id-duplicate",
	"negative-unreferenced-part",
	"negative-slot-media-mismatch",
	"negative-multipart-truncated",
	"negative-multipart-malformed",
	"negative-unknown-envelope-field",
	"negative-n2-ext1-continuation",
	"negative-artifact-missing",
	"negative-artifact-mismatch",
	"negative-host-identity-leak",
}

type caseConfig struct {
	Fault         string            `json:"fault"`
	Target        string            `json:"target"`
	PartMediaType map[string]string `json:"partMediaType"`
}

type expectedArtifact struct {
	Slot        string `json:"slot"`
	MediaType   string `json:"mediaType"`
	ContentID   string `json:"contentId"`
	ByteLength  int64  `json:"byteLength"`
	StagingPath string `json:"stagingPath,omitempty"`
}

type expectedEvent struct {
	EventType string             `json:"eventType"`
	Payload   json.RawMessage    `json:"payload"`
	Artifacts []expectedArtifact `json:"artifacts"`
}

type expectedReject struct {
	EmitsEvent bool   `json:"emitsEvent"`
	Label      string `json:"label"`
}

type fixturePart struct {
	fileName  string
	contentID string
	mediaType string
	bytes     []byte
}

type fixtureCase struct {
	name     string
	request  json.RawMessage
	parts    []fixturePart
	config   caseConfig
	positive *expectedEvent
	negative *expectedReject
}

func TestAC01702FixtureSetIsComplete(t *testing.T) {
	entries, err := os.ReadDir(fixtureRoot)
	if err != nil {
		t.Fatalf("read fixture root: %v", err)
	}
	found := map[string]bool{}
	for _, entry := range entries {
		if entry.IsDir() {
			found[entry.Name()] = true
		}
	}
	for _, name := range fixedCases {
		if !found[name] {
			t.Fatalf("missing fixed F06 §4.2.6 case %q", name)
		}
		directory := filepath.Join(fixtureRoot, name)
		for _, required := range []string{"request.json"} {
			if _, err := os.Stat(filepath.Join(directory, required)); err != nil {
				t.Fatalf("%s: missing %s", name, required)
			}
		}
		positive := fileExists(filepath.Join(directory, "expected.event.json"))
		negative := fileExists(filepath.Join(directory, "expected.reject.json"))
		if positive == negative {
			t.Fatalf("%s: exactly one of expected.event.json / expected.reject.json is required", name)
		}
	}
	if len(found) != len(fixedCases) {
		t.Fatalf("fixture case count = %d, fixed set = %d", len(found), len(fixedCases))
	}
}

func TestAC01702RejectionLabelsAreExactAndOrdered(t *testing.T) {
	want := []string{
		"REJECT_MULTIPART_INVALID",
		"REJECT_HOST_IDENTITY_LEAK",
		"REJECT_UNKNOWN_ENVELOPE_FIELD",
		"REJECT_N1_TYPE_UNSUPPORTED",
		"REJECT_N2_TYPE_UNSUPPORTED",
		"REJECT_CONFLICT_NEW_CONTINUATION",
		"REJECT_UNSUPPORTED_CONTINUATION_N2",
		"REJECT_MISSING_DISCRIMINATOR",
		"REJECT_CONTENT_ID_MISMATCH",
		"REJECT_N2_EXT1_UNSUPPORTED",
		"CONTINUATION_ARTIFACT_MISSING",
		"CONTINUATION_ARTIFACT_MISMATCH",
	}
	if !reflect.DeepEqual(contract.RejectLabels, want) {
		t.Fatalf("labels = %v", contract.RejectLabels)
	}
}

func TestAC01702FixtureMatrix(t *testing.T) {
	schemas := loadSchemas(t)
	for _, name := range fixedCases {
		t.Run(name, func(t *testing.T) {
			testCase := loadFixtureCase(t, name)
			if testCase.positive != nil {
				runPositive(t, testCase, schemas[testCase.positive.EventType])
				return
			}
			runNegative(t, testCase)
		})
	}
}

func runPositive(t *testing.T, testCase fixtureCase, schema *jsonschema.Schema) {
	t.Helper()
	normalized, emitted, err := normalizeFixture(t, testCase)
	if err != nil {
		t.Fatalf("positive fixture rejected: %v", err)
	}
	if !emitted {
		t.Fatalf("positive fixture did not emit an Event")
	}
	if normalized.Type != testCase.positive.EventType {
		t.Fatalf("eventType = %q, want %q", normalized.Type, testCase.positive.EventType)
	}
	var actualPayload any
	if err := json.Unmarshal(normalized.Payload, &actualPayload); err != nil {
		t.Fatalf("actual payload: %v", err)
	}
	var expectedPayload any
	if err := json.Unmarshal(testCase.positive.Payload, &expectedPayload); err != nil {
		t.Fatalf("expected payload: %v", err)
	}
	if !reflect.DeepEqual(actualPayload, expectedPayload) {
		t.Fatalf("payload mismatch\nactual: %s\nexpected: %s", normalized.Payload, testCase.positive.Payload)
	}
	if err := contract.ValidatePayload(normalized.Type, normalized.Payload); err != nil {
		t.Fatalf("payload closure: %v", err)
	}
	if schema == nil {
		t.Fatalf("no requestSchema compiled for %s", normalized.Type)
	}
	if err := schema.Validate(actualPayload); err != nil {
		t.Fatalf("payload does not conform to requestSchema: %v", err)
	}
	if found := contract.FindForbiddenHostIdentityRaw(normalized.Payload); found != "" {
		t.Fatalf("payload leaked Host identity key %q", found)
	}
	assertRequestPreserved(t, testCase.request, normalized.Payload)
	assertArtifacts(t, testCase, normalized)
}

func assertRequestPreserved(t *testing.T, requestJSON, payloadJSON json.RawMessage) {
	t.Helper()
	var payload struct {
		Request json.RawMessage `json:"request"`
	}
	if err := json.Unmarshal(payloadJSON, &payload); err != nil {
		t.Fatalf("payload request: %v", err)
	}
	var want, got any
	if err := json.Unmarshal(requestJSON, &want); err != nil {
		t.Fatalf("fixture request: %v", err)
	}
	if err := json.Unmarshal(payload.Request, &got); err != nil {
		t.Fatalf("normalized request: %v", err)
	}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("request object was rewritten: %s", payload.Request)
	}
}

func assertArtifacts(t *testing.T, testCase fixtureCase, normalized event.Event) {
	t.Helper()
	if len(normalized.Parts) != len(testCase.positive.Artifacts) {
		t.Fatalf("artifact count = %d, want %d", len(normalized.Parts), len(testCase.positive.Artifacts))
	}
	bySlot := map[string]event.Part{}
	for _, part := range normalized.Parts {
		if _, duplicate := bySlot[part.Slot]; duplicate {
			t.Fatalf("duplicate slot %q", part.Slot)
		}
		bySlot[part.Slot] = part
	}
	seenSlots := map[string]bool{}
	for _, want := range testCase.positive.Artifacts {
		part, ok := bySlot[want.Slot]
		if !ok {
			t.Fatalf("missing slot %q", want.Slot)
		}
		seenSlots[want.Slot] = true
		if part.MediaType != want.MediaType {
			t.Fatalf("%s mediaType = %q", want.Slot, part.MediaType)
		}
		if part.ContentID != want.ContentID {
			t.Fatalf("%s contentId = %q", want.Slot, part.ContentID)
		}
		if int64(len(part.Bytes)) != want.ByteLength {
			t.Fatalf("%s byteLength = %d, want %d", want.Slot, len(part.Bytes), want.ByteLength)
		}
		assertPartBytes(t, testCase, want.Slot, part.Bytes)
	}
	for _, part := range normalized.Parts {
		if !seenSlots[part.Slot] {
			t.Fatalf("unexpected slot %q", part.Slot)
		}
	}
	if normalized.Type == event.TypeContinuation {
		if err := event.ValidateContinuationArtifacts(normalized.Payload, normalized.Parts); err != nil {
			t.Fatalf("continuation artifact invariant: %v", err)
		}
		if strings.Contains(testCase.name, "dual") && len(normalized.Parts) != 2 {
			t.Fatalf("dual continuation must publish one Event with two descriptors, got %+v", normalized.Parts)
		}
	}
}

func assertPartBytes(t *testing.T, testCase fixtureCase, slotName string, got []byte) {
	t.Helper()
	for _, part := range testCase.parts {
		if part.contentID == "" {
			continue
		}
		var payload struct {
			N1 *struct {
				ContentID string `json:"contentId"`
			} `json:"n1SmMsg"`
			N2 *struct {
				ContentID string `json:"contentId"`
			} `json:"n2SmInfo"`
			N2Ext1 *struct {
				ContentID string `json:"contentId"`
			} `json:"n2SmInfoExt1"`
		}
		_ = json.Unmarshal(testCase.request, &payload)
		expectedContentID := ""
		switch slotName {
		case slot.N1Request, slot.N1Confirmation:
			if payload.N1 != nil {
				expectedContentID = payload.N1.ContentID
			}
		case slot.N2Request, slot.N2Confirmation:
			if payload.N2 != nil {
				expectedContentID = payload.N2.ContentID
			}
		case slot.N2Ext1Request:
			if payload.N2Ext1 != nil {
				expectedContentID = payload.N2Ext1.ContentID
			}
		}
		if expectedContentID != part.contentID {
			continue
		}
		if !bytes.Equal(got, part.bytes) {
			t.Fatalf("%s bytes were not preserved", slotName)
		}
		return
	}
	t.Fatalf("%s has no matching fixture bytes", slotName)
}

func runNegative(t *testing.T, testCase fixtureCase) {
	t.Helper()
	if testCase.negative == nil {
		t.Fatalf("negative fixture has no expected.reject.json")
	}
	if testCase.negative.EmitsEvent {
		t.Fatalf("negative fixture must declare emitsEvent=false")
	}
	if err := contract.ValidateSingleRejectJSON(testCase.negative.Label); err != nil {
		t.Fatalf("expected.reject.json: %v", err)
	}
	_, emitted, err := normalizeFixture(t, testCase)
	if err == nil {
		t.Fatalf("negative fixture unexpectedly emitted=%v", emitted)
	}
	if emitted {
		t.Fatalf("negative fixture published an Event before rejection")
	}
	label := contract.LabelOf(err)
	if label == "" {
		t.Fatalf("rejection %q has no F06 §4.2.7 label", err)
	}
	if label != testCase.negative.Label {
		t.Fatalf("label = %q, want %q (err=%v)", label, testCase.negative.Label, err)
	}
}

// normalizeFixture drives one fixture through the real SBI parse and Event
// normalization boundary, then applies a documented boundary fault when the
// case requires one. emitted is true only after an Event was successfully
// normalized and passed the contract boundary.
func normalizeFixture(t *testing.T, testCase fixtureCase) (event.Event, bool, error) {
	t.Helper()
	eventType := event.TypeUpdate
	smContextRef := fixtureRef
	if testCase.positive != nil {
		eventType = testCase.positive.EventType
		var payload struct {
			SmContextRef string `json:"smContextRef"`
		}
		_ = json.Unmarshal(testCase.positive.Payload, &payload)
		if payload.SmContextRef != "" {
			smContextRef = payload.SmContextRef
		}
	}

	parts := append([]fixturePart(nil), testCase.parts...)
	switch testCase.config.Fault {
	case "duplicate-part":
		for _, part := range parts {
			if part.contentID == testCase.config.Target {
				parts = append(parts, part)
				break
			}
		}
	}

	contentType, body := buildMultipart(t,
		testCase.request,
		testCase.config.Fault != "missing-json-part",
		parts)
	if testCase.config.Fault == "truncate-multipart" {
		if len(body) < 24 {
			t.Fatalf("multipart body too short to truncate")
		}
		body = body[:len(body)-12]
	}

	path := "/sm-contexts"
	if eventType != event.TypeCreate {
		path = "/sm-contexts/" + smContextRef + "/modify"
	}
	httpRequest, err := http.NewRequest(http.MethodPost, "http://sbi.test"+path, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	httpRequest.Header.Set("Content-Type", contentType)
	parsed, err := sbi.ParseRequest(httpRequest, 1<<20)
	if err != nil {
		return event.Event{}, false, err
	}
	normalized, err := event.Normalize(parsed, event.TestDoubleClassifier{})
	if err != nil {
		return event.Event{}, false, err
	}
	contractErr := contract.ValidateParts(normalized.Type, normalized.Payload, normalized.Parts)
	if testCase.config.Fault == "" {
		if contractErr != nil {
			return event.Event{}, false, contractErr
		}
		return normalized, true, nil
	}

	switch testCase.config.Fault {
	case "", "duplicate-part", "truncate-multipart", "missing-json-part":
		// No separate boundary fault after normalization.
		return normalized, true, nil
	case "inject-unknown-wrapper-field":
		return event.Event{}, false, injectPayloadField(t, normalized, "futureEnvelopeField", "value")
	case "inject-host-identity":
		return event.Event{}, false, injectPayloadField(t, normalized, "runId", "run-1")
	case "drop-artifacts":
		if err := contract.ValidateParts(normalized.Type, normalized.Payload, nil); err != nil {
			return event.Event{}, false, err
		}
		t.Fatalf("zero-descriptor continuation passed validation")
	case "artifact-slot-mismatch":
		if len(normalized.Parts) < 2 {
			t.Fatalf("artifact mismatch fixture needs two descriptors")
		}
		mutated := append([]event.Part(nil), normalized.Parts[1:]...)
		if err := contract.ValidateParts(normalized.Type, normalized.Payload, mutated); err != nil {
			return event.Event{}, false, err
		}
		t.Fatalf("dropped-descriptor continuation passed validation")
	default:
		t.Fatalf("unknown fixture fault %q", testCase.config.Fault)
	}
	return event.Event{}, false, nil
}

func injectPayloadField(t *testing.T, normalized event.Event, key, value string) error {
	t.Helper()
	var fields map[string]any
	if err := json.Unmarshal(normalized.Payload, &fields); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	fields[key] = value
	injected, err := json.Marshal(fields)
	if err != nil {
		t.Fatalf("encode payload: %v", err)
	}
	if err := contract.ValidateParts(normalized.Type, injected, normalized.Parts); err != nil {
		return err
	}
	t.Fatalf("injected wrapper key %q passed validation", key)
	return nil
}

func loadFixtureCase(t *testing.T, name string) fixtureCase {
	t.Helper()
	directory := filepath.Join(fixtureRoot, name)
	testCase := fixtureCase{name: name}
	testCase.request = readFile(t, filepath.Join(directory, "request.json"))
	if fileExists(filepath.Join(directory, "case.json")) {
		decoder := json.NewDecoder(bytes.NewReader(readFile(t, filepath.Join(directory, "case.json"))))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&testCase.config); err != nil {
			t.Fatalf("%s: case.json: %v", name, err)
		}
	}
	if fileExists(filepath.Join(directory, "expected.event.json")) {
		var expected expectedEvent
		decoder := json.NewDecoder(bytes.NewReader(readFile(t, filepath.Join(directory, "expected.event.json"))))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&expected); err != nil {
			t.Fatalf("%s: expected.event.json: %v", name, err)
		}
		testCase.positive = &expected
	}
	if fileExists(filepath.Join(directory, "expected.reject.json")) {
		var expected expectedReject
		decoder := json.NewDecoder(bytes.NewReader(readFile(t, filepath.Join(directory, "expected.reject.json"))))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&expected); err != nil {
			t.Fatalf("%s: expected.reject.json: %v", name, err)
		}
		testCase.negative = &expected
	}
	testCase.parts = loadParts(t, directory, testCase.request, testCase.config)
	return testCase
}

func loadParts(t *testing.T, directory string, request json.RawMessage, config caseConfig) []fixturePart {
	t.Helper()
	var references struct {
		N1 *struct {
			ContentID string `json:"contentId"`
		} `json:"n1SmMsg"`
		N2 *struct {
			ContentID string `json:"contentId"`
		} `json:"n2SmInfo"`
		N2Ext1 *struct {
			ContentID string `json:"contentId"`
		} `json:"n2SmInfoExt1"`
	}
	if err := json.Unmarshal(request, &references); err != nil {
		t.Fatalf("request.json: %v", err)
	}
	partsDirectory := filepath.Join(directory, "parts")
	entries, err := os.ReadDir(partsDirectory)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatalf("read parts: %v", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".bin") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	parts := make([]fixturePart, 0, len(names))
	for _, fileName := range names {
		stem := strings.TrimSuffix(fileName, ".bin")
		contentID := stem
		mediaType := "application/vnd.3gpp.ngap"
		switch {
		case references.N1 != nil && references.N1.ContentID == contentID:
			mediaType = "application/vnd.3gpp.5gnas"
		case references.N2 != nil && references.N2.ContentID == contentID:
			mediaType = "application/vnd.3gpp.ngap"
		case references.N2Ext1 != nil && references.N2Ext1.ContentID == contentID:
			mediaType = "application/vnd.3gpp.ngap"
		}
		if override, ok := config.PartMediaType[stem]; ok {
			mediaType = override
		}
		parts = append(parts, fixturePart{
			fileName:  fileName,
			contentID: contentID,
			mediaType: mediaType,
			bytes:     readFile(t, filepath.Join(partsDirectory, fileName)),
		})
	}
	return parts
}

func buildMultipart(t *testing.T, request json.RawMessage, includeJSON bool, parts []fixturePart) (string, []byte) {
	t.Helper()
	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)
	if includeJSON {
		header := textproto.MIMEHeader{}
		header.Set("Content-Type", "application/json")
		part, err := writer.CreatePart(header)
		if err != nil {
			t.Fatalf("json part: %v", err)
		}
		if _, err := part.Write(request); err != nil {
			t.Fatalf("write json part: %v", err)
		}
	}
	for _, fixturePart := range parts {
		header := textproto.MIMEHeader{}
		header.Set("Content-Type", fixturePart.mediaType)
		header.Set("Content-ID", "<"+fixturePart.contentID+">")
		part, err := writer.CreatePart(header)
		if err != nil {
			t.Fatalf("create part: %v", err)
		}
		if _, err := part.Write(fixturePart.bytes); err != nil {
			t.Fatalf("write part: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	return "multipart/related; boundary=" + writer.Boundary(), buffer.Bytes()
}

func loadSchemas(t *testing.T) map[string]*jsonschema.Schema {
	t.Helper()
	pkg, err := manifest.Load("../..")
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	compiler := jsonschema.NewCompiler()
	schemas := map[string]*jsonschema.Schema{}
	for _, binding := range pkg.Events {
		raw := readFile(t, filepath.Join("../..", binding.RequestSchema))
		document, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("parse %s: %v", binding.RequestSchema, err)
		}
		resource := "https://fixture.invalid/" + binding.Type + ".json"
		if err := compiler.AddResource(resource, document); err != nil {
			t.Fatalf("register %s: %v", binding.RequestSchema, err)
		}
		schema, err := compiler.Compile(resource)
		if err != nil {
			t.Fatalf("compile %s: %v", binding.RequestSchema, err)
		}
		schemas[binding.Type] = schema
	}
	return schemas
}

func TestAC01702SchemaClosure(t *testing.T) {
	schemas := loadSchemas(t)
	validate := func(t *testing.T, eventType string, payload string) error {
		t.Helper()
		var value any
		if err := json.Unmarshal([]byte(payload), &value); err != nil {
			t.Fatalf("payload: %v", err)
		}
		return schemas[eventType].Validate(value)
	}
	if err := validate(t, event.TypeCreate, `{"operationId":"PostSmContexts","request":{"futureField":1}}`); err != nil {
		t.Fatalf("open request must be accepted: %v", err)
	}
	if err := validate(t, event.TypeCreate, `{"operationId":"PostSmContexts","request":{},"discriminator":{"n1MessageType":"0xC9"}}`); err == nil {
		t.Fatalf("Create discriminator must fail schema")
	}
	if err := validate(t, event.TypeCreate, `{"operationId":"PostSmContexts","request":{},"smContextRef":"x"}`); err == nil {
		t.Fatalf("Create smContextRef must fail schema")
	}
	if err := validate(t, event.TypeUpdate, `{"operationId":"UpdateSmContext","smContextRef":"x","request":{},"discriminator":{"n1MessageType":"0xC9","n2SmInfoType":"PDU_RES_MOD_REQ"}}`); err == nil {
		t.Fatalf("new Update discriminator.n2SmInfoType must fail schema")
	}
	if err := validate(t, event.TypeUpdate, `{"operationId":"UpdateSmContext","smContextRef":"x","request":{},"discriminator":{"n1MessageType":"0xD4"}}`); err == nil {
		t.Fatalf("0xD4 must not be a new-Update discriminator")
	}
	if err := validate(t, event.TypeContinuation, `{"operationId":"UpdateSmContext","smContextRef":"x","request":{},"discriminator":{"n1MessageType":"0xC9"}}`); err == nil {
		t.Fatalf("0xC9 must not be a continuation discriminator")
	}
	if err := validate(t, event.TypeContinuation, `{"operationId":"UpdateSmContext","smContextRef":"x","request":{},"discriminator":{"n2SmInfoType":"PDU_RES_MOD_CFG"}}`); err == nil {
		t.Fatalf("free N2 string must not be a continuation discriminator")
	}
	if err := validate(t, event.TypeContinuation, `{"operationId":"UpdateSmContext","smContextRef":"x","request":{},"discriminator":{"n1MessageType":"0xD4","n2SmInfoType":"PDU_RES_REL_RSP"}}`); err != nil {
		t.Fatalf("dual continuation discriminator must pass: %v", err)
	}
	descriptor := []byte(`{"slot":"n1.request","mediaType":"application/vnd.3gpp.5gnas","contentId":"n1SmMsg","stagingPath":"event-evt-1/n1.bin","byteLength":8}`)
	if err := contract.ValidateDescriptor(descriptor); err != nil {
		t.Fatalf("valid descriptor: %v", err)
	}
	if err := contract.ValidateDescriptor([]byte(`{"slot":"n1.request","mediaType":"application/vnd.3gpp.5gnas","stagingPath":"x","byteLength":8,"futureField":1}`)); err == nil {
		t.Fatalf("unknown descriptor key must fail")
	}
	if err := contract.ValidateDescriptor([]byte(`{"slot":"n1.request","mediaType":"application/vnd.3gpp.5gnas","stagingPath":"x","byteLength":8,"runId":"r"}`)); err == nil {
		t.Fatalf("descriptor Host identity must fail")
	}
	if err := contract.ValidateDescriptor([]byte(`{"slot":"n1.request","mediaType":"application/vnd.3gpp.ngap","stagingPath":"x","byteLength":8}`)); err == nil {
		t.Fatalf("descriptor slot/mediaType mismatch must fail")
	}
}

func TestAC01702N2OnlyKnownNonCompletionLabelsN2Unsupported(t *testing.T) {
	// F06 §4.2.7 step 4 versus step 6: an N2-only known non-completion has a
	// classifiable N2 (so it is not step 6) but no 0xC9/0xD1 new operation and
	// no 0xD4 continuation, so it must be REJECT_N2_TYPE_UNSUPPORTED. This is
	// the negative case for PR #4 review P1-01, driven through the real SBI
	// parse + Event contract boundary. It is a non-fixture negative case so the
	// frozen 27-directory §4.2.6 fixture set stays unchanged.
	for _, n2Type := range []string{"PDU_RES_MOD_CFM", "PDU_RES_NTY", "PDU_RES_MOD_IND"} {
		t.Run(n2Type, func(t *testing.T) {
			request := []byte(`{"n2SmInfo":{"contentId":"n2SmInfo"},"n2SmInfoType":"` + n2Type + `"}`)
			contentType, body := testsupport.Multipart(request,
				testsupport.BinaryPart{ContentID: "n2SmInfo", MediaType: testsupport.MediaNGAP, Bytes: testsupport.N2ModResponse},
			)
			httpRequest, err := http.NewRequest(http.MethodPost, "http://sbi.test/sm-contexts/ref-1/modify", bytes.NewReader(body))
			if err != nil {
				t.Fatalf("new request: %v", err)
			}
			httpRequest.Header.Set("Content-Type", contentType)
			parsed, err := sbi.ParseRequest(httpRequest, 1<<20)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			_, err = event.Normalize(parsed, event.TestDoubleClassifier{})
			if err == nil {
				t.Fatalf("N2-only known non-completion must be rejected")
			}
			if got := contract.LabelOf(err); got != contract.LabelN2TypeUnsupported {
				t.Fatalf("label = %q, want %q (err=%v)", got, contract.LabelN2TypeUnsupported, err)
			}
		})
	}
	// Step 6 is still the label when there is no classifiable N1 and no N2.
	contentType, body := testsupport.Multipart([]byte(`{}`))
	httpRequest, err := http.NewRequest(http.MethodPost, "http://sbi.test/sm-contexts/ref-1/modify", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	httpRequest.Header.Set("Content-Type", contentType)
	parsed, err := sbi.ParseRequest(httpRequest, 1<<20)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	_, err = event.Normalize(parsed, event.TestDoubleClassifier{})
	if got := contract.LabelOf(err); got != contract.LabelMissingDiscriminator {
		t.Fatalf("empty Update label = %q, want %q (err=%v)", got, contract.LabelMissingDiscriminator, err)
	}
}

func TestAC01702RequestAndDiscriminatorN2TypeMustMatch(t *testing.T) {
	// F06 §4.2.4: request.n2SmInfoType and discriminator.n2SmInfoType must be
	// equal when both exist. The contract boundary rejects a divergent pair as
	// a step-5 conflict, not as an artifact mismatch.
	parts := []event.Part{{Slot: slot.N2Confirmation, MediaType: slot.MediaTypeNGAP, ContentID: "n2"}}
	mismatch := json.RawMessage(`{"operationId":"UpdateSmContext","smContextRef":"x","request":{"n2SmInfoType":"PDU_RES_SETUP_RSP"},"discriminator":{"n2SmInfoType":"PDU_RES_REL_RSP"}}`)
	err := contract.ValidateParts(event.TypeContinuation, mismatch, parts)
	if got := contract.LabelOf(err); got != contract.LabelConflictNewContinuation {
		t.Fatalf("mismatch label = %q, want %q (err=%v)", got, contract.LabelConflictNewContinuation, err)
	}
	missingInRequest := json.RawMessage(`{"operationId":"UpdateSmContext","smContextRef":"x","request":{},"discriminator":{"n2SmInfoType":"PDU_RES_REL_RSP"}}`)
	if err := contract.ValidateParts(event.TypeContinuation, missingInRequest, parts); err != nil {
		t.Fatalf("absent request.n2SmInfoType must not be forced: %v", err)
	}
	matching := json.RawMessage(`{"operationId":"UpdateSmContext","smContextRef":"x","request":{"n2SmInfoType":"PDU_RES_REL_RSP"},"discriminator":{"n1MessageType":"0xD4","n2SmInfoType":"PDU_RES_REL_RSP"}}`)
	dualParts := []event.Part{
		{Slot: slot.N1Confirmation, MediaType: slot.MediaTypeNAS, ContentID: "n1"},
		{Slot: slot.N2Confirmation, MediaType: slot.MediaTypeNGAP, ContentID: "n2"},
	}
	if err := contract.ValidateParts(event.TypeContinuation, matching, dualParts); err != nil {
		t.Fatalf("matching request/discriminator pair must pass: %v", err)
	}
}

func TestAC01702LabelPrecedence(t *testing.T) {
	cases := []struct {
		name      string
		eventType string
		payload   string
		label     string
	}{
		{
			name:      "host-identity-before-unknown",
			eventType: event.TypeCreate,
			payload:   `{"operationId":"PostSmContexts","request":{},"futureEnvelopeField":{"runId":"r"}}`,
			label:     contract.LabelHostIdentityLeak,
		},
		{
			name:      "unknown-without-identity",
			eventType: event.TypeCreate,
			payload:   `{"operationId":"PostSmContexts","request":{},"futureEnvelopeField":1}`,
			label:     contract.LabelUnknownEnvelopeField,
		},
		{
			name:      "discriminator-identity-before-unknown",
			eventType: event.TypeUpdate,
			payload:   `{"operationId":"UpdateSmContext","smContextRef":"x","request":{},"discriminator":{"n1MessageType":"0xC9","futureDiscriminatorField":{"skillId":"s"}}}`,
			label:     contract.LabelHostIdentityLeak,
		},
		{
			name:      "n1-before-n2-in-continuation",
			eventType: event.TypeContinuation,
			payload:   `{"operationId":"UpdateSmContext","smContextRef":"x","request":{},"discriminator":{"n1MessageType":"0xC9","n2SmInfoType":"PDU_RES_MOD_CFG"}}`,
			label:     contract.LabelN1TypeUnsupported,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := contract.ValidatePayload(testCase.eventType, json.RawMessage(testCase.payload))
			if err == nil {
				t.Fatalf("payload unexpectedly accepted")
			}
			if got := contract.LabelOf(err); got != testCase.label {
				t.Fatalf("label = %q, want %q (%v)", got, testCase.label, err)
			}
		})
	}
	continuation := json.RawMessage(`{"operationId":"UpdateSmContext","smContextRef":"x","request":{},"discriminator":{"n1MessageType":"0xD4","n2SmInfoType":"PDU_RES_REL_RSP"}}`)
	if err := contract.ValidateParts(event.TypeContinuation, continuation, nil); contract.LabelOf(err) != contract.LabelContinuationArtifactMissing {
		t.Fatalf("zero descriptor label = %q (%v)", contract.LabelOf(err), err)
	}
	mismatch := []event.Part{
		{Slot: slot.N1Confirmation, MediaType: slot.MediaTypeNAS, ContentID: "n1"},
		{Slot: slot.N1Confirmation, MediaType: slot.MediaTypeNAS, ContentID: "n1-dup"},
	}
	if err := contract.ValidateParts(event.TypeContinuation, continuation, mismatch); contract.LabelOf(err) != contract.LabelContinuationArtifactMismatch {
		t.Fatalf("mismatched descriptor label = %q (%v)", contract.LabelOf(err), err)
	}
}

func TestAC01702AckAndDeliveryIdentity(t *testing.T) {
	good := []byte(`{"eventId":"evt-1","disposition":"accepted","error":{"code":"OK","message":"safe","retryable":false}}`)
	ack, err := ipc.DecodePayload[delivery.Ack](good)
	if err != nil {
		t.Fatalf("good ack: %v", err)
	}
	if err := ack.Validate(); err != nil {
		t.Fatalf("good ack validate: %v", err)
	}
	for _, forbidden := range identity.ForbiddenKeys {
		raw := []byte(`{"eventId":"evt-1","disposition":"accepted","` + forbidden + `":"leak"}`)
		if _, err := ipc.DecodePayload[delivery.Ack](raw); err == nil {
			t.Fatalf("top-level ack key %s must fail strict decode", forbidden)
		}
		raw = []byte(`{"eventId":"evt-1","disposition":"accepted","error":{"code":"X","message":"x","retryable":false,"details":{"` + forbidden + `":"leak"}}}`)
		nested, err := ipc.DecodePayload[delivery.Ack](raw)
		if err != nil {
			t.Fatalf("nested ack payload should decode before validate: %v", err)
		}
		if err := nested.Validate(); !errors.Is(err, delivery.ErrHostIdentityLeak) {
			t.Fatalf("nested ack key %s must fail identity validation, got %v", forbidden, err)
		}
	}

	payload := delivery.Delivered(201).Payload("del-1")
	if err := payload.Validate(); err != nil {
		t.Fatalf("delivered result: %v", err)
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatalf("result fields: %v", err)
	}
	allowed := map[string]bool{"deliveryId": true, "disposition": true, "statusCode": true, "error": true}
	for key := range fields {
		if !allowed[key] {
			t.Fatalf("delivery.result leaked field %q", key)
		}
	}
	var deliveryID string
	if err := json.Unmarshal(fields["deliveryId"], &deliveryID); err != nil || deliveryID != "del-1" {
		t.Fatalf("deliveryId echo = %q err=%v", deliveryID, err)
	}
	failed := delivery.Failed("X", "safe").Payload("del-2")
	failed.Error = &delivery.SafeError{Code: "X", Message: "safe", Retryable: false, Details: json.RawMessage(`{"runId":"r"}`)}
	if err := failed.Validate(); !errors.Is(err, delivery.ErrHostIdentityLeak) {
		t.Fatalf("nested delivery result identity must fail: %v", err)
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return data
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
