package plugin_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"
)

// mockAmfBinary returns the real env-5gc-sim Mock AMF peer used by the
// cross-repo composite. The module suite stays self-contained without it; CI
// builds the peer at the pinned SHA and exports ENV5GC_MOCKAMF_BIN.
func mockAmfBinary(t *testing.T) string {
	t.Helper()
	binary := strings.TrimSpace(os.Getenv("ENV5GC_MOCKAMF_BIN"))
	if binary == "" {
		t.Skip("ENV5GC_MOCKAMF_BIN is not set; build env-5gc-sim cmd/mock-amf to run the peer composite")
	}
	info, err := os.Stat(binary)
	if err != nil || info.IsDir() {
		t.Fatalf("ENV5GC_MOCKAMF_BIN=%q is not an executable file: %v", binary, err)
	}
	return binary
}

// compositeScenario drives only the Create path. Update classification is
// BLOCKED_EXTERNAL_INPUT in the production binary (ca-client-tools#44), so a
// positive Update/continuation composite is deliberately out of scope here.
const compositeScenario = `version: mock-amf/v1alpha1
name: composite-create
scenarioLabel: composite-create-1
ues:
  - supi: imsi-999700000000001
    pduSessionId: 1
    dnn: internet
    sNssai: {sst: 1, sd: "000001"}
    nas: {pti: 1, pduSessionType: IPV4, sscMode: 1}
    ran: {n3Address: 10.10.0.8, n3Teid: 1001, qosFlowIds: [1]}
steps:
  - {action: create, ue: 0}
`

// startSbiGateway maps the 3GPP path the Mock AMF peer sends onto the
// normalized path F06 §4.1 freezes for the Plugin ingress (POST /sm-contexts).
// A deployment terminates /nsmf-pdusession/v1 in front of the Plugin; the
// composite supplies exactly that one rewrite and nothing else, so neither
// product has to grow a compatibility alias.
func startSbiGateway(t *testing.T, pluginAddr string) (string, func()) {
	t.Helper()
	transport := &http2.Transport{
		AllowHTTP: true,
		DialTLSContext: func(_ context.Context, network, addr string, _ *tls.Config) (net.Conn, error) {
			return net.Dial(network, addr)
		},
	}
	client := &http.Client{Transport: transport}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestPath := r.URL.Path
		const prefix = "/nsmf-pdusession/v1/sm-contexts"
		switch {
		case requestPath == prefix:
			requestPath = "/sm-contexts"
		case strings.HasPrefix(requestPath, prefix+"/"):
			requestPath = "/sm-contexts/" + strings.TrimPrefix(requestPath, prefix+"/")
		default:
			http.Error(w, "unmapped SBI path "+r.URL.Path, http.StatusNotFound)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "read SBI body", http.StatusBadRequest)
			return
		}
		outbound, err := http.NewRequestWithContext(r.Context(), r.Method, "http://"+pluginAddr+requestPath, bytes.NewReader(body))
		if err != nil {
			http.Error(w, "build SBI request", http.StatusInternalServerError)
			return
		}
		outbound.Header = r.Header.Clone()
		response, err := client.Do(outbound)
		if err != nil {
			http.Error(w, "plugin transport: "+err.Error(), http.StatusBadGateway)
			return
		}
		defer response.Body.Close()
		for key, values := range response.Header {
			for _, value := range values {
				w.Header().Add(key, value)
			}
		}
		w.WriteHeader(response.StatusCode)
		_, _ = io.Copy(w, response.Body)
	})
	server := &http.Server{Handler: h2c.NewHandler(handler, &http2.Server{})}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("gateway listen: %v", err)
	}
	go func() { _ = server.Serve(listener) }()
	return "http://" + listener.Addr().String(), func() { _ = server.Close() }
}

type compositeRunResult struct {
	Status string `json:"status"`
	Steps  []struct {
		Index  int    `json:"index"`
		Action string `json:"action"`
		Status string `json:"status"`
		Detail string `json:"detail"`
	} `json:"steps"`
	Sessions []struct {
		SUPI         string `json:"supi"`
		PSI          uint8  `json:"pduSessionId"`
		State        string `json:"state"`
		LogicalURI   string `json:"logicalSmContextUri"`
		CreateStatus int    `json:"createStatus"`
	} `json:"sessions"`
}

// TestCompositeMockAmfPeerCreate runs the real env-5gc-sim Mock AMF process
// against the real OpenAMSM Plugin process over the SBI listener, with this
// test acting as the Host on the IPC side.
//
// It proves the cross-process path the module tests cannot: the peer's
// CreateSMContext wire request reaches the Plugin's HTTP/2 listener, the raw N1
// bytes are staged for the Host, the accepted Event is answered through
// delivery.dispatch, and the peer binds the Location the Host returned.
func TestCompositeMockAmfPeerCreate(t *testing.T) {
	peerBinary := mockAmfBinary(t)
	host := startTestHost(t)
	defer host.shutdown()
	gatewayURL, closeGateway := startSbiGateway(t, host.address)
	defer closeGateway()

	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.yaml")
	config := fmt.Sprintf(`version: mock-amf/v1alpha1
listen: 127.0.0.1:0
amfApiRoot: http://127.0.0.1:0
nsmfApiRoot: %s
routing: location_follow
requestTimeout: 5s
scenarioTimeout: 20s
maxBodyBytes: 1048576
maxEvents: 500
`, gatewayURL)
	if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
		t.Fatalf("write peer config: %v", err)
	}
	scenarioPath := filepath.Join(dir, "scenario.yaml")
	if err := os.WriteFile(scenarioPath, []byte(compositeScenario), 0o600); err != nil {
		t.Fatalf("write peer scenario: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, peerBinary, "run", "--config", configPath, "--scenario", scenarioPath, "--json")
	stdout := &lockedBuffer{}
	stderr := &lockedBuffer{}
	command.Stdout = stdout
	command.Stderr = stderr
	if err := command.Start(); err != nil {
		t.Fatalf("start mock-amf: %v", err)
	}
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("mock-amf stdout:\n%s", stdout.String())
			t.Logf("mock-amf stderr:\n%s", stderr.String())
		}
	})

	frame := host.expect("ingress.event", 25*time.Second)
	ingress := decodeIngress(t, frame)
	if ingress.EventType != "nsmf.create-sm-context" {
		t.Fatalf("eventType = %q", ingress.EventType)
	}
	if ingress.ExternalRequestID != "" {
		t.Fatalf("externalRequestId = %q; the peer sends X-CA-Request-Id only on Update and the Plugin must not synthesize one", ingress.ExternalRequestID)
	}
	if ingress.EventID == "" || ingress.ResponseChannelID == "" {
		t.Fatalf("event identity incomplete: eventId=%q responseChannelId=%q", ingress.EventID, ingress.ResponseChannelID)
	}
	if ingress.Source.Protocol == "" || ingress.Source.PeerID == "" {
		t.Fatalf("source = %+v", ingress.Source)
	}

	var payload map[string]json.RawMessage
	if err := json.Unmarshal(ingress.Payload, &payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	allowed := map[string]bool{"operationId": true, "smContextRef": true, "request": true, "discriminator": true}
	for key := range payload {
		if !allowed[key] {
			t.Fatalf("ingress payload leaked key %q", key)
		}
	}
	var operationID string
	if err := json.Unmarshal(payload["operationId"], &operationID); err != nil || operationID != "PostSmContexts" {
		t.Fatalf("operationId = %q err=%v", operationID, err)
	}
	var request struct {
		SUPI         string  `json:"supi"`
		PDUSessionID float64 `json:"pduSessionId"`
		N1           struct {
			ContentID string `json:"contentId"`
		} `json:"n1SmMsg"`
	}
	if err := json.Unmarshal(payload["request"], &request); err != nil {
		t.Fatalf("decode request: %v", err)
	}
	if request.SUPI != "imsi-999700000000001" || request.PDUSessionID != 1 {
		t.Fatalf("request identity = %s/%v", request.SUPI, request.PDUSessionID)
	}

	if len(ingress.Artifacts) != 1 {
		t.Fatalf("artifacts = %+v; want exactly the Create n1.request", ingress.Artifacts)
	}
	n1 := ingress.Artifacts[0]
	if n1.Slot != "n1.request" || n1.MediaType != "application/vnd.3gpp.5gnas" {
		t.Fatalf("n1 artifact = %+v", n1)
	}
	if n1.ContentID == "" || n1.ContentID != request.N1.ContentID {
		t.Fatalf("n1 ContentID %q does not match the request root %q", n1.ContentID, request.N1.ContentID)
	}
	staged := host.readStaged(t, n1.StagingPath)
	if int64(len(staged)) != n1.ByteLength {
		t.Fatalf("staged bytes = %d, descriptor byteLength = %d", len(staged), n1.ByteLength)
	}
	// The peer's generated N1 is a 5GSM PDU Session Establishment Request:
	// EPD 0x2e, PSI 1, PTI, message type 0xc1.
	if len(staged) < 4 || staged[0] != 0x2e || staged[1] != 1 || staged[3] != 0xc1 {
		t.Fatalf("staged N1 header = %x", staged[:min(len(staged), 4)])
	}

	host.ack(frame, "accepted")
	location := gatewayURL + "/nsmf-pdusession/v1/sm-contexts/composite-1"
	dispatchID := host.dispatch("delivery-composite-create", "obligation-composite-create", ingress, http.StatusCreated,
		map[string]string{"Location": location, "Content-Type": "application/json"},
		[]byte(`{"pduSessionId":1}`), nil)
	host.expectDelivered(dispatchID, "delivery-composite-create")

	if err := command.Wait(); err != nil {
		t.Fatalf("mock-amf run failed: %v\nstdout:\n%s\nstderr:\n%s\nplugin stderr:\n%s",
			err, stdout.String(), stderr.String(), host.stderr.String())
	}

	raw := stdout.String()
	start := strings.Index(raw, "{")
	if start < 0 {
		t.Fatalf("peer printed no JSON result:\n%s", raw)
	}
	var result compositeRunResult
	if err := json.Unmarshal([]byte(raw[start:]), &result); err != nil {
		t.Fatalf("decode peer result: %v\n%s", err, raw)
	}
	if result.Status != "PASS" {
		t.Fatalf("peer status = %q\nstdout:\n%s\nstderr:\n%s", result.Status, raw, stderr.String())
	}
	if len(result.Steps) != 1 || result.Steps[0].Action != "create" || result.Steps[0].Status != "PASS" {
		t.Fatalf("steps = %+v", result.Steps)
	}
	if len(result.Sessions) != 1 {
		t.Fatalf("sessions = %+v", result.Sessions)
	}
	session := result.Sessions[0]
	if session.SUPI != "imsi-999700000000001" || session.PSI != 1 {
		t.Fatalf("session identity = %+v", session)
	}
	if session.CreateStatus != http.StatusCreated || session.LogicalURI != location {
		t.Fatalf("session createStatus/location = %d/%q", session.CreateStatus, session.LogicalURI)
	}
	if session.State != "SM_CONTEXT_BOUND" {
		t.Fatalf("session state = %q", session.State)
	}
}
