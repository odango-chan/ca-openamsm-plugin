# OpenAMSM Plugin acceptance

**Status:** module implementation IMPLEMENTED; AC-009 module AC tests PASS on the implementation branch; production T0 classifier adapter and exact `ca-client-tools v1.3.0` pin are implemented on the current feature branch, with current-head Linux/Windows CI PASS and independent review/merge pending; AC-017-02 target-repo contract remains a candidate and **NOT PASS**; Next Host integration and real E2E NOT_RUN.
**Normative contract:** ca-agent-next Plugin Package / Plugin IPC v1alpha1, F05 staging, and F06 v0.3.18 §4.1/§4.2. Current Next design authority is `ca-agent-next` `origin/main` `432008ce8ca992ce7246407617a2bcafad9930c1`; SR-017 v0.2.28 §11 and Issue #103. This PR #4 branch is based on PR #3 Head `4232b20da09d54d88711523e02994c185573a963` and has merged target-repo `origin/main` `b09fe12e50b19c5b8235b4d89fd8ed7816aeeb3d` (PR #3 merge plus round-1 P1/P2 fixes).
**Evidence:** [AC-009-verification](evidence/AC-009-verification.md), [AC-017-02-verification](evidence/AC-017-02-verification.md).
**Scope:** Demo-level protocol adapter. No Production Qualification claim, no formal Package Release and no SR-017 READY claim.

## 1. Module gates (required for this repository)

Module gates are satisfied by the test Host / test peer in this repository. They do not require Echo, Next Python Host, Owner, Provider or a real NF.

| ID | Gate | Required evidence | Current state |
|---|---|---|---|
| OAP-01 | Package conformance | `plugin.yaml` validates against `connectionagent.io/plugin-package/v1alpha1`; protocol is `connectionagent.io/plugin-ipc/v1alpha1`; closed schemas and slot declarations | PASS (module) |
| OAP-02 | Lifecycle and IPC | `host.initialize`/`plugin.ready` handshake, envelope, correlation, error object, `ingress.event`/`ingress.ack`, `delivery.dispatch`/`delivery.result`, cancel and shutdown; fail-closed negatives including nested `ingress.ack.error.details` Host identities and a missing `deliveryId` (exit 2, no result) | PASS (module) |
| OAP-03 | Skill-first boundary | Plugin emits normalized Events only; no Skill ID, execution mode, Run identity or Owner call | PASS (module) |
| OAP-04 | Event mapping | Three F06 v0.3.18 §4.1/§4.2 Event types, exact operationIds, OpenAPI request field names/values preserved (JSON re-encoding may compact whitespace and HTML-escape `& < >`), closed wrapper/discriminator projection and Content-ID/slot mapping (including optional `n2.request`/`n2Ext1.request`; no-binary Create valid) | PASS (module, test double) / AC-017-02 contract candidate NOT PASS |
| OAP-05 | External request identity | `externalRequestId` only from the configured trusted header; never synthesized from path/Content-ID/stream/messageId | PASS (module) |
| OAP-06 | Response channel / obligation boundary | Each dispatch maps to one live `responseChannelId` + `eventType`; `responseObligationId` must be non-empty, is received transiently and is never persisted/forwarded/returned; `deliveryId` is echoed exactly. Host authoritative three-way obligation/channel/delivery validation is **NOT_RUN** (SR-010/011) | PASS (module) / Host authority NOT_RUN |
| OAP-07 | Inbound binary handoff | Exact N1/N2 bytes under Host-supplied inbound staging; relative path/slot/mediaType/Content-ID/byteLength; no `artifactRef`; `ingress.ack` allowlist with recursive nested-details rejection | PASS (module) |
| OAP-08 | Outbound binary handoff | Host-staged output descriptors only; multipart/Content-ID serialization; path containment and byteLength verification; no Base64 and no plugin artifact database | PASS (module) |
| OAP-09 | Release continuation boundary | `0xD4` and the three N2 completion responses classify as continuation; same-request N1+N2 dual path publishes one Event with both descriptors; Ext1 continuation has no frozen slot and fails closed (NOT_RUN) | PASS (module) / Ext1 continuation NOT_RUN / AC-017-02 matrix candidate NOT PASS |
| OAP-10 | Tool boundary | No Owner call, no ToolCatalog, no second Codec implementation | PASS (static, module) |
| OAP-13 | Zero Core coupling | Plugin is an independent Go process; no Agent Core/Skill Resolver/Runtime/Plugin Manager change required by this implementation | PASS (static, module) |
| OAP-15 | Schema ownership | Request/response Schemas are local projections of the fixed TS 29.502 V19.5.0 semantics; the original 3GPP YAML is not modified | PASS (module) |
| OAP-16 | T0 minimal classifier | Production adapter delegates to `ca-client-tools/protocol/nas5gsm.ClassifyMessageType` pinned at v1.3.0; tests cover 0xC9/0xD1/0xD4 and malformed/unsupported inputs; test double remains build-tag isolated | READY_FOR_REVIEW / Linux+Windows CI PASS; independent review/merge pending |

### 1.1 Next AC-017-02 target-repo evidence (does not promote SR-017)

| Item | State |
|---|---|
| Fixed payload/Schema paths (`plugin.yaml`, three request/continuation schemas, delivery body schema) | IMPLEMENTED at the fixed F06 §4.2.5 paths |
| Fixed fixture root `testdata/fixtures/event-contract/v1/` with all 27 F06 §4.2.6 cases | IMPLEMENTED; 11 positive + 16 negative |
| 12 unique fail-closed labels and one label per `expected.reject.json` | IMPLEMENTED and tested |
| One-Event dual continuation, N2-only continuation, ack/delivery identity | IMPLEMENTED and tested |
| AC-017-02 verdict | **NOT PASS / NOT_RUN for formal acceptance** — independent review and actual target acceptance are still required; SR-017 remains DRAFT |
| Package version | Candidate `0.1.0`; not a formal Package Release |

## 2. System / phase-only gates (not module prerequisites)

These gates belong to Host/system composition or later SR phases. They MUST NOT be used to block or promote this module's acceptance.

| ID | Gate | Owner phase | Why it is not a module gate |
|---|---|---|---|
| OAP-11 | Codec qualification | SR-026 / T2 Codec Tool publication | The Event Plugin never invokes Codec Tools; NAS/N2 qualification is a separate Tool contract |
| OAP-12 | Real Create/Modify/Release | SR-011 system E2E | Requires Next Python Host, real isolated OpenAMSM Owner, Provider and Skill artifacts |
| OAP-14 | On-demand Codec | Skill/Runtime phase | A selected Skill invokes the Codec Tool after Skill/Run binding; the Event Plugin only hands off raw artifacts |
| OAP-16 production binding | `ca-client-tools v1.3.0` exact module/API pin | Plugin implementation | Upstream release PASS; consumer adapter/pin and current-head Linux/Windows CI PASS; independent review/merge pending |

## 3. Protocol and artifact fixtures

The fixed AC-017-02 matrix lives under `testdata/fixtures/event-contract/v1/` (F06 §4.2.6): 11 positive cases include create-n1-n2, create-unknown-request-field, create-no-binary, update-modify-0xc9-n1-n2, update-ue-release-0xd1, update-modify-n2-ext1, four continuation positives and the dual continuation; 16 negative cases cover all 12 rejection labels including conflict, unsupported continuation N2, missing/unknown discriminator, Content-ID/part mismatch, malformed/truncated multipart, unknown envelope key, Ext1 continuation, artifact missing/mismatch and Host identity leak.

- CreateSMContext request (JSON part + N1/N2 parts) and a 201/Location response with an outbound N1 response.
- UpdateSMContext carrying PDU Session Modification Request (`0xC9`) and UE-requested Release Request (`0xD1`).
- Release continuation with Release Complete (`0xD4`) and N2 Resource Release Response, separately and together.
- N2-only continuation for the three completion responses.
- `n2SmInfoExt1` with `n2SmInfoTypeExt1` on Create and Update (optional slot).
- Multipart Content-ID present/absent, duplicate, unresolved, unreferenced, wrong media type, duplicate reference.
- Nested ACK `error.details` identities (object/array/deep) and a dispatch without `deliveryId`: process exit 2, no ACK delivered, no `delivery.result`.
- Per-stream `responseChannelId` under concurrent HTTP/2 requests; unknown channel, wrong obligation, wrong event type, second dispatch, one correlated result per dispatch.
- Inbound/outbound staging path traversal, absolute path, symlink escape, missing file, empty part and byte-length mismatch.
- Update routing fixtures for `0xC9`/`0xD1`/`0xD4` plus malformed/unknown/unsupported discriminator.
- Production adapter blocked; test-only double mapping.
- Demo retry fixtures with the configured `X-CA-Request-Id`: the Plugin creates independent channels; Host-owned deduplication is out of module scope.
- Delivery failed/unknown without changing Owner business outcome.

## 4. Module vs system boundary

- Plugin module scope: OAP-01/02/03/04/05/06/07/08/09/10/13/15 and the OAP-16 test seam.
- Host-owned scope: stable request deduplication, `responseObligationId` creation/expiry, original Run association, continuation index, generation/transaction validation, ArtifactStore import and opaque `artifactRef` authorization.
- System scope: real Create → Modify → UE-requested Release, Owner Receipt/Commit Proof, UNKNOWN/Reconcile and zero duplicate mutation remain SR-011 / system E2E gates.
- Do not promote any Host/system gate to Plugin module PASS. Test Host success does not prove Next Python Host, Provider or real NF integration.

## 5. Non-goals

Do not add:

- a Plugin-local IPC or compatibility protocol;
- Generic Agent default without a selected Skill;
- a separate Provider Manager, Tool registry, Event Registry or business Contract Package;
- direct Owner calls or duplicated MAS Tool implementation;
- Plugin-owned Artifact database, Base64 binary transport or remote Artifact service;
- extra SHA-256, content digest, package signature or Trust Registry;
- legacy compatibility, Marketplace, automatic downloads, hot reload or production-grade DFX.

Keep basic manifest/Schema/version/reference validation, path containment, explicit process configuration, useful logs and the minimum correlation required by the actual SBI operation.

**2026-11-28 stacked source reconciliation:** PR #1 design head `8fc1cd2d` is included as an ancestry parent; this note does **not** revise the historical module test source/pins in the evidence report. OAP-11/12/14 and the Host `responseObligationId` authority remain system/phase-only, not assertions of module PASS. The central `f8de225` snapshot is a comparison point, not an already-merged main baseline.

**2026-11-30 round-1 review fix:** tested source `f9b4227` closes P1-01 (nested ACK identities), P2-02 (empty `deliveryId`), P2-03 (evidence counts/pins), P2-04 (identity claims), P2-05 (request byte-claim), P2-07 (`tools` loader) and P2-08 (test-only build gate). P2-01 (Create requiredness) is resolved by the PR #4 F06 §4.2 contract layer (no-binary Create valid); P2-06 (serial dispatch) remains a documented follow-up. Module PASS still does not promote Host/system gates.
