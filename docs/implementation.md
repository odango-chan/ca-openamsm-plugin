# Implementation notes — SR-009 module

**Branch:** `feature/issue-103-sr017-contract` (PR #4), merged with target-repo `origin/main` `b09fe12e50b19c5b8235b4d89fd8ed7816aeeb3d` (PR #3 merge plus round-1 P1/P2 fixes).
**Design pins:** Next `origin/main` `432008ce8ca992ce7246407617a2bcafad9930c1`; F06 v0.3.18 §4.1/§4.2; SR-017 v0.2.28 §11; Issue #103. Historical AC-009 baseline: original tested module Next `ba5354c575394295cfa7a790922e02422b0c96f4` and plugin design `5bb987aec6a643d453e7d2f111c04c4f02dbcd2f`; paired Next comparison `f8de225054895f53b30f73aa721bd1ca9290813e`; stacked PR #1 design revision `8fc1cd2d2530f2fe792f6fe330d5a23c2fe98106`. AC-017-02 is a candidate implementation, not PASS; SR-017 remains DRAFT.
**Tracking:** this repository Issue #2 and ca-agent-next Issue #103.

This document records *how* the frozen contract is implemented, including the ingress-profile decisions the review asked to make explicit. It does not add a new architectural requirement and it does not claim system acceptance.

## 1. Module map

| Area | Package / file |
|---|---|
| IPC framing, strict envelope, payload allowlists, NDJSON reader/writer | `internal/ipc` |
| Slot vocabulary and media types | `internal/slot` |
| Local staging containment, byteLength and symlink checks | `internal/staging` |
| Event normalization, T0 classifier seam, frozen N2 enumeration | `internal/event` |
| Closed payload/descriptor validation, label mapping, label precedence | `internal/contract` |
| Host-identity key scanner shared by payload/ack/result checks | `internal/identity` |
| SBI target parsing, JSON/multipart parsing, Content-ID resolution, response serialization, HTTP/2 listener | `internal/sbi` |
| Response-channel waiters, closed dispatch/ack/result payloads | `internal/delivery` |
| Lifecycle, ingress orchestration, dispatch/cancel/shutdown | `internal/plugin` |
| Manifest conformance loader (OAP-01) | `internal/manifest` |
| Binary entry point | `cmd/openamsm-plugin` |
| Manifest + closed JSON Schemas | `plugin.yaml`, `schemas/` |

## 2. Request → Event mapping

Create (`POST /sm-contexts`, `PostSmContexts`):

| JSON reference | Slot | Required |
|---|---|---|
| `n1SmMsg.contentId` | `n1.request` | no (selected only when the JSON references it) |
| `n2SmInfo.contentId` | `n2.request` | no |
| `n2SmInfoExt1.contentId` | `n2Ext1.request` | no |

A Create with no binary reference is valid and emits an empty `artifacts` array; the manifest does not promote an optional OAS3 reference into a required input.

Payload: `{"operationId":"PostSmContexts","request":<SmContextCreateData>}` with no discriminator. The Plugin preserves the request object's field names, values, order and unknown/future fields and never defaults them. Because the request is embedded in the Plugin's Event JSON, `encoding/json` compacts insignificant whitespace and may HTML-escape `&`, `<` and `>`; this is semantic preservation, not a byte-for-byte copy of the peer body.

Update (`POST /sm-contexts/{smContextRef}/modify`, `UpdateSmContext`):

| N1 classification | N2 classification | Event type | Input slots |
|---|---|---|---|
| `0xC9` | absent or non-completion | `nsmf.update-sm-context` | `n1.request`, optional `n2.request`, `n2Ext1.request` |
| `0xD1` | absent or non-completion | `nsmf.update-sm-context` | same |
| `0xD4` | absent or completion response | `nsmf.update-sm-context.continuation` | `n1.confirmation`, optional `n2.confirmation` |
| absent | completion response | `nsmf.update-sm-context.continuation` | `n2.confirmation` |
| `0xC9`/`0xD1` | completion response | rejected | `CONFLICTING_DISCRIMINATOR` |
| `0xD4` | known non-completion type | rejected | `UNSUPPORTED_CONTINUATION_N2` |
| absent | known non-completion type | rejected | `N2_TYPE_UNSUPPORTED` |
| absent | no N1 and no N2 at all | rejected | `MISSING_DISCRIMINATOR` |
| `0xD4` | any Ext1 | rejected | `N2_EXT1_CONTINUATION_UNSPECIFIED` |

Discriminator payload projection:

- Update: `{"n1MessageType":"0xC9"|"0xD1"}` only. `n2SmInfoType` stays in the embedded `request` object (field names/values preserved; JSON normalization may compact whitespace and escape HTML characters) and is not duplicated into the discriminator.
- Continuation: `n1MessageType:"0xD4"` and/or `n2SmInfoType` from the three frozen completions.

## 3. Ingress profile decisions (explicit, fail-closed)

The review required the Ext1 / optional-N2 handling contract to be explicit rather than guessed. These decisions are implemented and tested:

1. `n2Ext1.request` is accepted on Create and Update when `n2SmInfoExt1.contentId` references a part. No continuation Ext1 slot exists in the frozen contract, so a continuation carrying Ext1 is rejected (`N2_EXT1_CONTINUATION_UNSPECIFIED`, sub-item NOT_RUN).
2. `n2SmInfoTypeExt1` is optional when an Ext1 part exists (TS 29.502 declares it independently optional). When present it must belong to the frozen `N2SmInfoType` enumeration.
3. An Update N2 part must carry `n2SmInfoType`; otherwise the completion/new-operation classification cannot be decided (`N2_TYPE_MISSING`). Create does not need the type for classification, but the type must still be known if present.
4. A type without a part, or a part referenced by more than one JSON field, is rejected.
5. The accepted `N2SmInfoType` set is the 26-value enumeration from the fixed source `env-openamsm@dc83ccb` / TS 29.502 V19.5.0. Forward-compatible extension strings are outside this ingress profile and fail closed (F06 §4.1 rule 3). This is source data, not an inferred mapping. Known non-completion values such as `PDU_RES_MOD_CFM`/`PDU_RES_NTY`/`PDU_RES_MOD_IND` are neither continuations nor new-operation classifications: with `0xD4` they are `UNSUPPORTED_CONTINUATION_N2`; with `0xC9`/`0xD1` the Update is a valid new operation; with no `0xC9`/`0xD1` (N2-only) they are `N2_TYPE_UNSUPPORTED` — never `MISSING_DISCRIMINATOR`.
6. N1 classification is the F06 minimum header: at least 4 bytes, byte 0 `0x2e`, message type at byte 3. Bytes 1/2 (PSI/PTI) are never treated as the message type.
7. Every multipart binary part must be referenced exactly once by the JSON object; extra parts are rejected rather than ignored. Duplicate Content-IDs, unresolved references and slot/media-type mismatches are rejected. Only the multipart `Content-ID` header is normalized (one angle-bracket pair plus optional whitespace); the JSON `contentId` must match that normalized token character-for-character, so JSON angle brackets, case changes or surrounding spaces are mismatches. A part with more than one `Content-ID` header is a malformed header and is rejected.
8. A `multipart/related` request must contain exactly one `application/json` data part. Create is multipart-only per the fixed OpenAPI. Update also accepts `application/json` (no binary), which then fails normalization with `MISSING_DISCRIMINATOR`; this is tested.
9. N2-only continuation (`PDU_RES_SETUP_RSP`/`PDU_RES_MOD_RSP`/`PDU_RES_REL_RSP`) needs no N1 classifier. N1-bearing Update delegates to the shared `ClientToolsClassifier` pinned to `ca-client-tools v1.3.0`; malformed/unsupported N1 is mapped to stable fail-closed errors.
10. Same-request N1 `0xD4` + N2 completion produces exactly one continuation Event with both `n1.confirmation`/`n2.confirmation` descriptors and both discriminator keys. Continuation with zero descriptors is `CONTINUATION_ARTIFACT_MISSING`; a present but non-corresponding set is `CONTINUATION_ARTIFACT_MISMATCH`.
11. The twelve F06 §4.2.7 labels are the acceptance categories for fixture negatives and are not reused as IPC `error.code`. `internal/contract` maps transport/normalization errors to exactly one label and enforces closed wrapper/discriminator/descriptor plus Host-identity exclusion before publication. Within step 4, N1 is decided before N2, so an unsupported N1 keeps `N1_TYPE_UNSUPPORTED` even when the same request also carries an unsupported N2. `request.n2SmInfoType` must equal `discriminator.n2SmInfoType` whenever both exist; a mismatch is `CONFLICTING_DISCRIMINATOR`.

## 4. IPC semantics

- **Lifecycle:** `host.initialize` → `plugin.ready` → frames; `host.shutdown` → `plugin.stopped`. Any other first frame, a second initialize, wrong identity/version, missing `artifactStaging`, unknown type, duplicate `messageId`, malformed frame or oversized frame exits with code 2.
- **ingress.event:** contains `eventId`, `ingressId`, `eventType`, optional `externalRequestId`, `responseChannelId`, `source{protocol,peerId}`, normalized `payload` and `artifacts[]`. It never contains `correlationId`, `runId`, `skillId`, `artifactRef` or a capability grant.
- **ingress.ack:** strict allowlist `eventId`, `disposition` ∈ {accepted, duplicate_attached, conflict, rejected}, optional `error{code,message,retryable,details?}`. Top-level injection of any undeclared Host identity field (`runId`, `skillId`, `artifactRef`, `responseObligationId`, `deliveryId`, `responseChannelId`, `correlationId`) fails strict decoding (round-1 P1-01). `error.details` is allowed only when it carries no Host identity: the Plugin recursively scans objects and arrays at any depth for the same seven keys, and a match (or malformed details) fails `Ack.Validate` and terminates the process with exit 2 before the ACK is delivered.
- **delivery.dispatch:** closed payload; every dispatch must bind `deliveryId`, `responseObligationId`, `responseChannelId` and `eventType`. A missing/blank `deliveryId` is a protocol violation: the Plugin terminates (exit 2) before emitting any `delivery.result`, because an empty echo cannot satisfy F06 §4.2.2. Missing/blank obligation, channel or event type, invalid status, invalid JSON body or incomplete artifact descriptors produce a `failed` `delivery.result` with the supplied `deliveryId` instead of a false success.
- **delivery.result:** echoes the Host `deliveryId` and otherwise only `disposition`, optional `statusCode` and safe `error`. The obligation, channel and all other Host identity keys are never echoed, including nested in error details. The defense-in-depth fallback strips unsafe free-form `error.details` while preserving the real failure `code`/`message`/`retryable`, re-validates, and never publishes an empty `deliveryId`.
- **host.cancel:** exactly one of `targetMessageId`/`targetOperationId`; cancels a live ingress, replies `cancelled`, `too_late` or `unsupported`, and the live HTTP stream receives 503 `INGRESS_CANCELLED`.
- **host.shutdown:** stops accepting, cancels live waiters, waits within the grace period and reports the number of live operations at stop.

The production classifier is `event.ClientToolsClassifier`, which delegates to `github.com/odango-chan/ca-client-tools/protocol/nas5gsm.ClassifyMessageType` at the exact `v1.3.0` module pin. It maps the upstream `ErrMalformed` and `ErrUnsupported` sentinels without parsing NAS locally. The `--test-only-classifier-double` path remains an isolated test seam compiled only with `-tags testonlyclassifier`; the normal production binary rejects the flag and uses the shared classifier by default.

## 5. Staging

- The Host creates both roots; `staging.New` fails if either is missing or not a directory.
- Inbound files are written as `event-<eventId>/<slot file>` with `O_EXCL`; file names come from the slot vocabulary, never from peer input. A failed emit removes only that Event's directory; after a successful emit the Host imports and cleans.
- Outbound reads resolve the relative path under the outbound root, reject absolute paths, volume names, `..` traversal, Windows alternate data streams and symlinks, require a regular file, reject empty files and require the real length to equal `byteLength`.
- No Base64 and no additional digest/SHA-256 anywhere in the plugin.

## 6. Response serialization

- Status, headers, body and outbound artifacts are Host-supplied. The Plugin drops hop-by-hop and framing headers (`Content-Type`, `Content-Length`, `Transfer-Encoding`, `Connection`, `TE`, …), then sets its own.
- With outbound parts, the response is `multipart/related` with the JSON data part first, followed by parts carrying `Content-Type` and `Content-ID: <id>`; bytes are copied unchanged.
- Without outbound parts, a non-null JSON body is written as `application/json`; JSON `null` means no body.
- An artifact slot/media-type mismatch, traversal, missing file, empty file or byteLength mismatch rejects the delivery with a safe diagnostic and a 502 to the peer; it never writes a 2xx.

## 7. Concurrency and lifecycle

- Each HTTP/2 stream has an independent waiter holding only Plugin-local `channelId`, `eventId` and `eventType` channels. Host-owned obligation and Run identities are not fields of the waiter (asserted by reflection in tests).
- One dispatch atomically claims the channel; a second dispatch, a wrong event type, an unknown channel or a late dispatch yields a `failed` result and never a second HTTP response.
- Frame writes are mutex-serialized; frame reads are single-threaded. `delivery.dispatch` waits for the live stream result inside the reader loop, so a slow/blocked live response can delay subsequent frames until the delivery timeout. The Host must not interleave a blocked dispatch with frames it expects the Plugin to process immediately; decoupling dispatch completion from the reader is a documented follow-up (round-1 P2-06).
- Shutdown cancels waiters, waits for handlers within the grace period and then reports the in-flight count.

## 8. Known gaps and NOT_RUN items

| Item | State | Reason |
|---|---|---|
| AC-009-04 production T0 classifier binding | READY_FOR_REVIEW | `ca-client-tools v1.3.0` published; exact module pin, production adapter and current-head Linux/Windows CI pass; independent review/merge pending |
| AC-017-02 target-repo contract | **NOT PASS** | Local fixture/schema matrix passes, but independent review and actual target acceptance are still required; SR-017 remains DRAFT |
| Continuation Ext1 slot | NOT_RUN | No frozen continuation Ext1 slot contract; fails closed |
| Next Python Host accepting this manifest | NOT_RUN | The merged SR-003 Plugin Manager slice rejects `artifacts` declarations and does not pass `artifactStaging`; that Host-side gap belongs to SR-010. Module acceptance uses a test Host that implements F05 staging |
| Real OpenAMSM Create → Modify → UE Release | NOT_RUN | SR-011 system E2E |
| TLS-mode listener test | NOT_RUN | Implemented (HTTP/2 over TLS) but module evidence exercises the h2c path; TLS runs only with deployment certificates |
| Create without N1 (round-1 P2-01) | FIXED (PR #4) | F06 v0.3.18 §4.2 Create declares no required binary slot: `plugin.yaml` marks `n1.request` optional and `create-no-binary` plus `TestAC00904CreateWithoutBinaryIsValidAndUpdateNeedsDiscriminator` cover it. The PR #3 evidence stays pinned at tested source `f9b4227` |
| Dispatch/read-loop decoupling (round-1 P2-06) | FOLLOW-UP | Serial dispatch is documented in §7; a per-dispatch goroutine is not implemented |
| Symlink-escape test on Windows without symlink privilege | SKIP | The test skips when the host cannot create a symlink; Linux CI covers it |

No result in this repository may be reported as Next Python Host PASS, product AC PASS, OM/EX PASS or Production Qualification.

## 9. AC-017-02 contract increment (2026-11-29)

The fixed F06 v0.3.18 §4.2.6 matrix is under `testdata/fixtures/event-contract/v1/` (11 positive, 16 negative). Schema paths are fixed at `schemas/create-sm-context.request.schema.json`, `schemas/update-sm-context.request.schema.json`, `schemas/update-sm-context.continuation.schema.json` and `schemas/sbi-response.schema.json`. Fixture positives are checked against both the emitted payload and the compiled Draft 2020-12 schema; negatives assert one of the twelve §4.2.7 labels and no Event publication. The real-binary e2e tests add the dual-continuation one-Event assertion, N2-only continuation without N1 classification, and nested ack identity rejection.

This increment does not change the historical AC-009 pins and does not promote AC-017-02, the production classifier, Next Host integration or real 5GC E2E. `metadata.version: 0.1.0` remains a candidate value, not a Package Release.

## 10. Later design-base reconciliation (2026-11-28)

The **original implementation/tested source** remains `4a2edd386d4ed9bdcacedd122b47285af13c49e1`, based on the earlier Next design `ba5354c` and Plugin design `5bb987a`; do not rewrite historical pins as if the test run exercised a later contract. The updated source design PR #1 at `8fc1cd2d2530f2fe792f6fe330d5a23c2fe98106` was merged into the existing PR #3 branch without touching Go, Schema or test files. The current central comparison design is Next PR #115 at `f8de225054895f53b30f73aa721bd1ca9290813e` (F05 v0.4.13/F06 v0.3.9/IPC v0.2.8/SR-009 v0.2.15). Only the original module CI was PASS; changed/new contract subcases still require separate tests or remain NOT_RUN, and the Host three-way obligation identity is not visible to this Plugin.

## 11. Round-1 review fix (2026-11-30)

PR #3 round-1 review comment `7258509547` found P1-01 (nested `ingress.ack.error.details` Host identities) plus eight P2 findings. Tested source `f9b4227` fixes P1-01, P2-02, P2-03 (evidence), P2-04 (claims/test names), P2-05 (claims/test), P2-07 and P2-08. P2-06 (serial dispatch) remains a documented follow-up above; P2-01 (Create requiredness) is resolved by the PR #4 contract layer. The merged branch keeps both the PR #3 P1/P2 regressions and the PR #4 AC-017-02 contract tests. The Host authoritative obligation/channel/delivery tuple, production T0 classifier and real Next/OpenAMSM E2E remain NOT_RUN/BLOCKED as recorded in [AC-009 evidence](evidence/AC-009-verification.md) and [AC-017-02 evidence](evidence/AC-017-02-verification.md).
