# AC-009 module verification — OpenAMSM Event/Delivery Plugin

**Status:** MODULE PASS with a test Host and HTTP/2 test peer. **NOT** Next Python Host acceptance, **NOT** product AC PASS, **NOT** system OM/E2E, **NOT** Production Qualification.
**Tested source tree:** `f9b4227ea8e05ecb9b632b517a7a2cb5b715d9bf` on `feature/issue-2-sr-009-openamsm-plugin` (round-1 P1-01 and related P2 fixes plus tests). This evidence file is added in a later docs-only commit; it changes no tested code. It is the **PR #3 snapshot** and is not rewritten by PR #4: the merged PR #4 branch (`feature/issue-103-sr017-contract`, `origin/main` `b09fe12e50b19c5b8235b4d89fd8ed7816aeeb3d`) re-runs these AC-009 tests unchanged and adds the F06 §4.2 AC-017-02 contract tests, whose merged-tree totals are recorded in [AC-017-02 evidence](AC-017-02-verification.md).
**Design pins:** Next `f8de225054895f53b30f73aa721bd1ca9290813e` is the current comparison snapshot (F05 v0.4.13 / F06 v0.3.9 / IPC v0.2.8). The tested module was originally built against Next `ba5354c575394295cfa7a790922e02422b0c96f4` and plugin design PR #1 `5bb987aec6a643d453e7d2f111c04c4f02dbcd2f`; the stacked PR #1 design revision is `8fc1cd2d2530f2fe792f6fe330d5a23c2fe98106`.
**Round-1 review:** PR #3 comment `7258509547`, artifact `reviews/PR-3/round-1-4232b20.md`.
**Tracking:** this repository Issue #2; review ca-agent-next Issue #116.

## 1. Environment and commands

| Item | Value |
|---|---|
| Local OS | macOS, darwin/arm64 |
| Local Go | `go1.26.1 darwin/arm64` (`go.mod` `go 1.26.0`; the workspace brief said 1.26.2, one patch newer) |
| CI (tested source `f9b4227`) | [push run 46281817516](https://github.com/odango-chan/ca-openamsm-plugin/actions/runs/46281817516) and [PR run 46281822800](https://github.com/odango-chan/ca-openamsm-plugin/actions/runs/46281822800) — ubuntu-latest + windows-latest, both **SUCCESS** at `f9b4227` |
| Formatting | `gofmt -l .` → empty |
| Vet | `go vet ./...` → PASS |
| Full suite | `go test ./... -count=1` → PASS (7 packages with tests; 3 packages without test files: `cmd/openamsm-plugin`, `internal/slot`, `internal/testsupport`; 10 packages total) |
| Race | `go test ./... -count=1 -race` → PASS (local macOS; CI ubuntu race step PASS) |
| Build | `go build -trimpath ./cmd/openamsm-plugin` → PASS |
| Diff hygiene | `git diff --check` → clean |

**Totals on this macOS run:** **93** top-level test functions, **139** test cases (including subtests), **0** skipped. The Windows CI job can skip the symlink-privilege case when the runner cannot create symlinks; Linux/macOS run it. The round-1 review measured **88** top-level / **124** cases / **0** skips at source `4a2edd3`; the earlier `87` / `123` / `1 skip` line in this file was stale and is superseded by the measured values above. The AC-009 per-AC rows below remain the `f9b4227` measurement and are not restated as merged-tree counts; on the merged PR #4 tree the full suite measures **114** top-level / **206** cases including the added F06 §4.2 contract cases ([AC-017-02 evidence](AC-017-02-verification.md) §3).

Per-AC commands:

```bash
go test ./internal/ipc/... ./internal/plugin/... -run AC00901 -count=1
go test ./internal/sbi/... ./internal/staging/... ./internal/plugin/... -run AC00902 -count=1
go test ./internal/staging/... ./internal/plugin/... -run AC00903 -count=1
go test ./internal/event/... -run AC00904 -count=1
go test ./internal/delivery/... ./internal/sbi/... ./internal/plugin/... -run AC00905 -count=1
go test ./internal/plugin/... -run AC00906 -count=1
go test ./internal/manifest/... -run OAP01 -count=1
```

## 2. Per-AC results

| AC | Top-level tests | Cases | Result |
|---|---|---|---|
| AC-009-01 | 11 | 24 | PASS (module) |
| AC-009-02 | 26 | 26 | PASS (module) |
| AC-009-03 | 6 | 6 (0 skipped on macOS; Windows symlink case conditional) | PASS (module) |
| AC-009-04 Event mapping/Schema/test-double | 18 (+9 OAP-01) | 37 (+9) | PASS (module, test-double mapping only) |
| AC-009-04 production T0 classifier binding | 0 | 0 | **BLOCKED_EXTERNAL_INPUT** |
| AC-009-05 | 21 | 35 | PASS (module) |
| AC-009-06 | 2 | 2 | PASS (module) |
| **Total** | **93** | **139** | PASS (module) |

### AC-009-01 — IPC lifecycle, handshake, version/extension match

Positive: real binary handshake (`host.initialize` → `plugin.ready` with pluginId/version/IPC version and the exact two-extension set), shutdown with `plugin.stopped.inFlightCount` and exit 0; shutdown with a live ingress reports a non-zero in-flight count and terminates the stream.
Negative: wrong envelope `apiVersion`, initialize identity/version mismatch, missing `artifactStaging`, unknown message type, duplicate `messageId`, unsupported argv, oversized frame, duplicate JSON key, non-object payload, unknown envelope field, duplicate/oversized frames, ACK payload injection (`runId`, `skillId`, `artifactRef`, `responseObligationId`, `deliveryId`) → process exits 2 with no success frame. The production binary rejects `--test-only-classifier-double` with exit 2; the flag exists only in a `-tags testonlyclassifier` test build. 256 concurrent frame writes parse as 256 intact frames.

P1-01: nested `ingress.ack.error.details` identities are rejected recursively. Objects, arrays and deeply nested keys (`runId`, `skillId`, `artifactRef`, `responseObligationId`, `deliveryId`, `responseChannelId`, `correlationId`) cause exit 2 before the ACK is delivered and before any `delivery.result`; the e2e negative covers `accepted`, `rejected` and `duplicate_attached`.

### AC-009-02 — Create/Update JSON + multipart Content-ID + raw staging

Positive: Create with N1+N2; Create without N2; Create/Update with `n2SmInfoExt1` → `n2Ext1.request`; Update `0xC9` and continuation N2-only (test-only double).
Byte fidelity: staged inbound bytes equal fixtures exactly; multipart response N1 bytes equal the Host-staged outbound bytes exactly. JSON `request` field **names and values** are preserved, including unknown/future fields and original order; the emitted Event wrapper re-encodes the object, so insignificant JSON whitespace is compacted and HTML-sensitive characters (`&`, `<`, `>`) may be escaped. It is **not** a byte-for-byte copy of the peer's request body. A compact ASCII fixture remains byte-identical; a whitespace/HTML fixture is asserted semantically equal after normalization.
Negative: missing referenced part, duplicate Content-ID, unreferenced extra part, wrong media type, duplicate reference of one part by two fields, missing/duplicate JSON part, part without Content-ID, type without part, Create with `application/json` only, unsupported method/path, invalid JSON, malformed multipart, oversized body, empty binary part, invalid event id, outbound slot used as inbound, missing staging roots.
Production classifier: Update ingress returns HTTP 503 `T0_CLASSIFIER_BLOCKED_EXTERNAL_INPUT`, emits no `ingress.event` and leaves no inbound staging residue.

### AC-009-03 — staging containment

Negative: absolute path, drive/volume path, `../` traversal (both separators), alternate-data-stream `:` path, empty path; symlink escape (skipped only where the OS cannot create symlinks); missing file; empty file; declared/actual byteLength mismatch; unknown slot; inbound slot used as outbound; outbound slot/media-type mismatch; incomplete outbound descriptor in a real dispatch → `failed` result + HTTP 502 (no 2xx).
Structural: descriptor JSON exposes exactly `slot`, `mediaType`, `contentId`, `stagingPath`, `byteLength`; no `artifactRef`, no Host identity, no extra digest.

### AC-009-04 — mapping, Schema, test-double; production binding blocked

Positive: three frozen Event types; `operationId` `PostSmContexts`/`UpdateSmContext`; request field names/values preserved (JSON re-encoding may compact whitespace and HTML-escape); discriminators `0xC9`/`0xD1`/`0xD4`; the three N2 completions; dual-path `0xD4` + `PDU_RES_REL_RSP`; N1/N2 separately; optional `n2.request`/`n2Ext1.request`; message type read at offset 3 (bytes 1/2 are PSI/PTI).
Negative: conflicting new+continuation discriminators, `0xD4` + request type, truncated N1, wrong EPD, unsupported message type, missing N1, N2 type/part mismatches, unknown N2 type (outside the frozen 26-value TS 29.502 enumeration), continuation Ext1 → `N2_EXT1_CONTINUATION_UNSPECIFIED` (sub-item NOT_RUN).
Schema: `plugin.yaml` validates against Plugin Package v1alpha1 with closed objects, exact `const` operationIds, required fields and slot/media declarations; emitted payloads satisfy the declared schemas (closed objects, const/enum/anyOf/required). `manifest.Load` rejects the unsupported `tools` extension (`MANIFEST_EXTENSION_UNKNOWN`) so the loader cannot advertise an extension the binary does not implement.
Boundary: payload keys are only `operationId`, optional `smContextRef`, `request`, optional `discriminator`; no `runId`, `skillId`, `correlationId`, `responseObligationId`, `deliveryId`, `artifactRef` or capability grant.
**Production binding blocked:** `ca-client-tools#44` is OPEN, the latest release is v1.2.0 (2026-11-24), and the narrow `0xC9`/`0xD1`/`0xD4` classifier API is not published. The production adapter returns `ErrBlockedExternalInput` for every Update classification. No NAS parser was written and full `DecodeNAS` is not called.

### AC-009-05 — responseChannel / delivery / obligation boundary

Positive: one live `responseChannelId` + `eventType` claim per dispatch; non-empty `responseObligationId` is required; `deliveryId` is echoed exactly; one result per dispatch; delivered statusCode; multipart response Content-ID + byte fidelity; JSON-only and empty-body responses; Host `Location` preserved; forbidden/hop-by-hop headers replaced or dropped.
Negative: unknown channel, missing obligation, missing `deliveryId` (protocol violation: exit 2, no `delivery.result` and no empty-ID echo), wrong event type (does not consume the channel), second dispatch after delivery (fails because the live channel is consumed, not because the Plugin validates the replacement obligation), ACK identity leakage at the top level and in nested `error.details` (process exit 2), cancel live ingress (`cancelled`, HTTP 503), late cancel (`too_late`), unsupported cancel of initialize, invalid status/body/artifact, multipart without JSON data part.
Identity: `delivery.result` payload keys are only `deliveryId`/`disposition`/optional `statusCode`/safe `error`; the `Waiter` struct has no obligation/Run/Skill/artifactRef/deliveryId field (reflection assertion); concurrency-safe claim succeeds exactly once across 32 attempts.
**Host three-way authority is NOT_RUN:** the Plugin can check only a non-empty obligation, a live channel/eventType pair and the `deliveryId` echo. Whether `responseObligationId` is the Host's authoritative obligation, and whether the obligation/channel/delivery tuple is consistent, is SR-010/011 Host/Runtime scope. No module PASS claims that authority.

### AC-009-06 — concurrency isolation

Eight concurrent HTTP/2 streams multiplexed over one h2c connection with distinct `externalRequestId`, JSON content and N1 bytes: every stream receives its own response body and its own N1 response bytes, and every event maps to its own Event/Channel/Delivery identities. Two identical retry requests with the same `X-CA-Request-Id` and identical bytes create two independent Event IDs, channels and responses (Host-owned deduplication is explicitly out of module scope). Race detector PASS.

## 3. Round-1 review closure

| Finding | State | Evidence in this fix |
|---|---|---|
| P1-01 nested `ingress.ack.error.details` Host identity accepted | **FIXED** | `delivery.ValidateNoHostIdentity` recursively scans objects/arrays at any depth; `handleAck` exits 2 before delivering the ACK. Unit test covers all seven keys; e2e covers `accepted`/`rejected`/`duplicate_attached`, object/array/deep forms, exit 2 and no success/`delivery.result`. `docs/implementation.md` documents `details` as allowed only when free of Host identities. |
| P2-02 empty `deliveryId` in `delivery.result` | **FIXED** | Missing `deliveryId` is a protocol violation (`DELIVERY_ID_MISSING`, exit 2); e2e asserts no `delivery.result` is emitted. |
| P2-03 stale counts / pins / CI | **FIXED** | This file records 93/139/0, 7+3 packages, AC-009-03 = 6, tested source `f9b4227`, CI `46281817516`/`46281822800`; architecture and README pins use PR #1 `8fc1cd2`. |
| P2-04 "triple identity" overclaim | **FIXED (docs/tests)** | Claims now state channel+eventType binding, non-empty obligation and deliveryId echo; Host three-way obligation authority remains NOT_RUN. Misleading test names were corrected. |
| P2-05 "byte-for-byte" request claim | **FIXED (docs/tests)** | Claims now distinguish semantic field/value preservation from JSON normalization (whitespace compaction, HTML escaping). A normalization test covers non-compact/HTML input; a compact fixture remains byte-identical. |
| P2-06 dispatch head-of-line blocking | **DOCUMENTED FOLLOW-UP** | The single-threaded reader still waits for the live stream result inside `handleDispatch`. `docs/implementation.md` §7 states the serial-dispatch constraint; a per-dispatch goroutine remains follow-up work. |
| P2-07 `tools` extension accepted by loader | **FIXED** | `manifest.Load` rejects it with `MANIFEST_EXTENSION_UNKNOWN`; `TestOAP01RejectUnsupportedToolsExtension` covers it. |
| P2-08 test-double flag in production binary | **FIXED** | The flag is compiled only with `-tags testonlyclassifier`; the normal binary exits 2. Module e2e builds a separate test-only binary, and an e2e negative asserts the production rejection. |
| P2-01 Create requiredness (no-N1 Create) | **RESOLVED BY PR #4** (was documented follow-up at `f9b4227`) | The module required N1 on Create at `f9b4227`. The PR #4 contract layer aligns with F06 v0.3.18 §4.2: `plugin.yaml` marks `n1.request` optional and `create-no-binary` plus `TestAC00904CreateWithoutBinaryIsValidAndUpdateNeedsDiscriminator` cover it. This historical snapshot is not rewritten |

## 4. NOT_RUN / explicit exclusions

| Item | State | Why |
|---|---|---|
| AC-009-04 production classifier binding | BLOCKED_EXTERNAL_INPUT | `ca-client-tools#44` unpublished |
| Continuation Ext1 | NOT_RUN | no frozen slot contract; fail closed |
| Next Python Host accepting this manifest | NOT_RUN | merged SR-003 Plugin Manager slice rejects `artifacts` and does not pass `artifactStaging`; SR-010 Host scope |
| Real OpenAMSM Create → Modify → UE Release | NOT_RUN | SR-011 system E2E |
| Host authoritative obligation/channel/delivery identity | NOT_RUN | Host/Runtime scope; the module checks only non-empty obligation, live channel/eventType and deliveryId echo |
| Owner Receipt/Commit Proof/Reconcile, UNKNOWN | NOT_RUN | Host/Runtime scope |
| Production Qualification | NOT_RUN | out of scope |

## 5. Non-claims

Test Host PASS ≠ Next Python Host PASS. Module PASS ≠ product AC PASS. Module PASS ≠ OpenAMSM/AMF/UPF E2E PASS. The test-only classifier double is not a production classifier PASS. No Base64, no extra SHA-256, no Plugin-owned ArtifactStore or `artifactRef`, no second Codec or IPC protocol was introduced.

## 6. Cross-repo composite with the real Mock AMF peer (2026-11-30)

`TestCompositeMockAmfPeerCreate` (`internal/plugin/composite_mockamf_test.go`) runs the **real** env-5gc-sim Mock AMF process against the **real** Plugin process; the Go test acts as the Host on the IPC side. It is skipped unless `ENV5GC_MOCKAMF_BIN` points at a built peer binary; CI builds env-5gc-sim `e3d1542224273f10894d7bc54a4b26fcac87d59c` (`cmd/mock-amf`) and exports it.

What the composite proves in one run:

- the peer's `CreateSMContext` HTTP/2 request reaches the Plugin's SBI listener and becomes one `nsmf.create-sm-context` Event;
- `externalRequestId` is absent, because the peer sends its private `X-CA-Request-Id` only on Update and the Plugin must not synthesize identity; `eventId` and `responseChannelId` are present;
- the payload is the closed four-key shape with `operationId=PostSmContexts`, and the raw N1 part is staged for the Host with matching Content-ID, media type and `byteLength`; the staged bytes keep the 5GSM header (`0x2e`, PSI 1, message type `0xc1`);
- the Host `ingress.ack` + `delivery.dispatch` 201 with a `Location` header is what makes the peer bind its SM Context: the peer's own JSON report shows `createStatus=201`, `logicalSmContextUri` equal to the Host-supplied Location, `state=SM_CONTEXT_BOUND` and scenario `PASS`;
- both processes shut down through their normal paths after the run.

Boundary of this composite:

- **Path rewrite:** the peer sends the 3GPP path `/nsmf-pdusession/v1/sm-contexts`; F06 §4.1 freezes the Plugin ingress at `/sm-contexts`. The composite therefore runs through an explicit test-side gateway that performs exactly that prefix rewrite, emulating the deployment ingress. Neither product gained a compatibility alias.
- **Update / continuation positive path: NOT_RUN.** The production T0 classifier adapter remains `BLOCKED_EXTERNAL_INPUT` until `ca-client-tools#44` publishes the API, so the Plugin answers `503 T0_CLASSIFIER_BLOCKED_EXTERNAL_INPUT` and emits no Event for Update. A positive Modify / `0xD4` + `PDU_RES_REL_RSP` composite waits on that external input.
- **No real OpenAMSM / Next Host:** this is peer ↔ Plugin ↔ test Host only. Owner receipts, response obligations in the Next Host, and real NF E2E stay `NOT_RUN` (SR-011).

## 6. Evidence history and pin preservation

This file now records the round-2 fix at tested source `f9b4227ea8e05ecb9b632b517a7a2cb5b715d9bf`. The round-1 review measured 88 top-level tests / 124 cases / 0 skips at the earlier code head `4232b20da09d54d88711523e02994c185573a963`; the original file's 87/123/1-skip line was stale. Historical module pins (`4a2edd3` tested source, Next `ba5354c`, PR #1 `5bb987a`) remain the original contract baseline and are not rewritten as if the newer design was tested. The current comparison design is Next `f8de225`; the stacked design revision is PR #1 `8fc1cd2`. Do not treat the module PASS as real E2E, Production Qualification or `ca-client-tools#44` publication.

## 14. Post-release production T0 classifier binding (2026-12-01)

This addendum records the new v1.3.0 consumer snapshot. Sections 1–13 above remain the historical pre-publication evidence and are not rewritten.

### Upstream publication

| Item | Verified value |
|---|---|
| Repository / Release | `odango-chan/ca-client-tools` / [v1.3.0](https://github.com/odango-chan/ca-client-tools/releases/tag/v1.3.0) |
| Annotated tag object | `3758ea9be07d2adb472add210f1cfb20d990d99b` |
| Tagged commit | `30b01a4bb442c1714edf06e8da3fa3d1945a7ee3` |
| Official Release workflow | [#46570350424](https://github.com/odango-chan/ca-client-tools/actions/runs/46570350424) — SUCCESS |
| Publication gates | Go tests, fixture tests, vet, race, build, Compiler v2.1.0 link gate, package generation, four release archives/Interface ZIP, SHA256SUMS upload and download verification — all PASS |

### Consumer implementation snapshot

| Item | Value |
|---|---|
| Consumer repository / PR | `odango-chan/ca-openamsm-plugin` / [PR #7](https://github.com/odango-chan/ca-openamsm-plugin/pull/7) |
| Base | `main@821e6fa0347f0b749ef0d063cc3ae85386d09d9f` |
| Tested code head | `941600a2107a538c1dd9420987a89b067fa5ae71` |
| Module pin | `github.com/odango-chan/ca-client-tools v1.3.0` |
| API | `protocol/nas5gsm.ClassifyMessageType(n1 []byte) (uint8, error)` |
| Production wiring | `main` defaults to `event.ClientToolsClassifier`; the test double remains isolated behind `-tags testonlyclassifier` |

The adapter maps upstream `ErrMalformed` and `ErrUnsupported` to the Plugin's stable normalization errors, maps only `0xC9` / `0xD1` / `0xD4`, and fails closed for any unexpected result. It does not implement a local NAS parser or call full `DecodeNAS`.

### Tests and CI

- `go mod tidy` lock generation under Go 1.26.2: [workflow #46571170241](https://github.com/odango-chan/ca-openamsm-plugin/actions/runs/46571170241) — SUCCESS.
- Current-head Push CI: [#46572079868](https://github.com/odango-chan/ca-openamsm-plugin/actions/runs/46572079868) — Linux and Windows SUCCESS.
- Current-head PR CI: [#46572086091](https://github.com/odango-chan/ca-openamsm-plugin/actions/runs/46572086091) — Linux and Windows SUCCESS.
- Both platforms passed vet, `go test ./... -count=1`, cross-repo Mock AMF composite Create test, and build; Linux formatting and `go test ./... -count=1 -race` also passed.
- `TestAC00904ProductionClassifierUsesCaClientToolsV130` covers Modify / Release / Release completion and malformed / wrong-EPD / unsupported inputs.
- `TestAC00902UpdateProductionClassifierEndToEnd` covers the production binary's Update ingress, normalized Event, raw N1/N2 staging, Host ACK and response delivery.

### Scope boundary and status

**Production T0 classifier module binding: READY_FOR_REVIEW.** The current-head Linux/Windows CI is green; independent review and merge of PR #7 remain the delivery gate at the time this addendum was written.

This is module/test-Host evidence only. It does not claim Next Python Host integration, real OpenAMSM/AMF/UPF Create → Modify → Release E2E, SR-017 READY, or Production Qualification.
