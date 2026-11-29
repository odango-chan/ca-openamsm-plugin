# AC-017-02 target-repo contract evidence — SR-017 Issue #103

**Status:** target-repository implementation **CANDIDATE — NOT PASS**. Local schema/fixture/Go tests pass in this worktree. Independent review of this Head and actual Next target acceptance are still required; SR-017 remains **DRAFT**. Nothing here is a formal Package Release or a real Next/OpenAMSM E2E result.
**Branch:** `feature/issue-103-sr017-contract`, based on target-repo PR #3 Head `4232b20da09d54d88711523e02994c185573a963`.
**Next design authority (read-only):** `ca-agent-next` `origin/main` `432008ce8ca992ce7246407617a2bcafad9930c1`; F06 v0.3.18 §4.1/§4.2; SR-017 v0.2.28 §11; Issue #103.
**Fixed OpenAPI source:** `env-openamsm@dc83ccbf5be54dcc7112dd43ba95ea6fa5975550`, `upstream/openamsm/lib/sbi/support/r19-20260402-openapitools-7.20.0/standard/TS29502_Nsmf_PDUSession.yaml`, blob `3572be0315a782691ce8b5546b7bc1d5b22fcd64`; `TS29571_CommonData.yaml` blob `e09e9bb4aef0cf24aee008da06b1ef0023475efb`. The original YAML is not vendored or modified; the Plugin preserves the original `request` object and invents no 3GPP field.

## 1. What changed

| Gap (#103) | Target-repo implementation | Evidence |
|---|---|---|
| 1. Payload four-key shape and ownership | `plugin.yaml` + `schemas/create-sm-context.request.schema.json`, `schemas/update-sm-context.request.schema.json`, `schemas/update-sm-context.continuation.schema.json`; closed wrapper/discriminator, open `request` | `TestAC01702SchemaClosure`, fixture matrix |
| 2. Optional Update N2 | `n2.request` declared `required:false`; JSON reference selects the descriptor; `n2SmInfoType` stays in `request`; Update discriminator carries only `n1MessageType` | `update-modify-0xc9-n1-n2`, `TestAC00904UpdateWithOptionalN2AndExt1` |
| 3. Continuation | N1 `0xD4`, N2 `PDU_RES_SETUP_RSP`/`PDU_RES_MOD_RSP`/`PDU_RES_REL_RSP`; N2-only continuation needs no N1 classifier | four continuation positives, `TestAC01702N2OnlyContinuationNeedsNoN1Classifier` |
| 4. Same-request dual path | exactly one continuation Event with both discriminator keys and both Content-ID/slot descriptors | `continuation-dual-n1-0xd4-n2-rel-rsp`, `TestAC01702DualContinuationPublishesOneEvent` |
| 5. Fail-closed matrix | 12 ordered labels in `internal/contract`, one label per `expected.reject.json`; 16 fixed negatives | `TestAC01702RejectionLabelsAreExactAndOrdered`, `TestAC01702FixtureMatrix`, `TestAC01702LabelPrecedence` |
| 6. Old ack sentence removal | `ingress.ack` only `eventId`/`disposition`/safe `error`, including nested `error.details` rejection; `delivery.result` echoes `deliveryId` only | `TestAC01702AckAndDeliveryIdentity`, `TestAC01702NestedAckIdentityFailsClosed`, AC-009 e2e ack tests |
| 7. Fixed paths/version boundary | fixed Schema and `testdata/fixtures/event-contract/v1/` paths; `metadata.version: 0.1.0` documented as candidate, never a Release | this file, README/docs, manifest tests |

## 2. Fixed fixture matrix

Root: `testdata/fixtures/event-contract/v1/` — 27 cases (11 positive, 16 negative), 100 files.

| Positive case | Assertion |
|---|---|
| `create-n1-n2` | `PostSmContexts`, N1/N2 references, exact Content-ID/slot/bytes, `request` preserved |
| `create-unknown-request-field` | unknown/future OAS3 field inside `request` preserved |
| `create-no-binary` | no N1/N2/Ext1 reference; empty descriptors; manifest does not force a binary |
| `update-modify-0xc9-n1-n2` | `0xC9` with optional `n2.request`; `n2SmInfoType` stays in `request` |
| `update-ue-release-0xd1` | `0xD1` UE-requested Release, no N2 |
| `update-modify-n2-ext1` | optional `n2Ext1.request`, type/part pairing |
| `continuation-n1-0xd4` | N1-only `0xD4`, `n1.confirmation` |
| `continuation-n2-setup-rsp` | N2-only `PDU_RES_SETUP_RSP` |
| `continuation-n2-mod-rsp` | N2-only `PDU_RES_MOD_RSP` |
| `continuation-n2-rel-rsp` | N2-only `PDU_RES_REL_RSP` |
| `continuation-dual-n1-0xd4-n2-rel-rsp` | one Event, both discriminator keys, both confirmation descriptors |

| Negative case | Single label |
|---|---|
| `negative-conflict-new-continuation` | `REJECT_CONFLICT_NEW_CONTINUATION` |
| `negative-unsupported-continuation-n2` | `REJECT_UNSUPPORTED_CONTINUATION_N2` |
| `negative-missing-discriminator` | `REJECT_MISSING_DISCRIMINATOR` |
| `negative-unknown-n1-message-type` | `REJECT_N1_TYPE_UNSUPPORTED` |
| `negative-unknown-n2-type` | `REJECT_N2_TYPE_UNSUPPORTED` |
| `negative-content-id-missing` | `REJECT_CONTENT_ID_MISMATCH` |
| `negative-content-id-duplicate` | `REJECT_CONTENT_ID_MISMATCH` |
| `negative-unreferenced-part` | `REJECT_CONTENT_ID_MISMATCH` |
| `negative-slot-media-mismatch` | `REJECT_CONTENT_ID_MISMATCH` |
| `negative-multipart-truncated` | `REJECT_MULTIPART_INVALID` |
| `negative-multipart-malformed` | `REJECT_MULTIPART_INVALID` |
| `negative-unknown-envelope-field` | `REJECT_UNKNOWN_ENVELOPE_FIELD` |
| `negative-n2-ext1-continuation` | `REJECT_N2_EXT1_UNSUPPORTED` |
| `negative-artifact-missing` | `CONTINUATION_ARTIFACT_MISSING` |
| `negative-artifact-mismatch` | `CONTINUATION_ARTIFACT_MISMATCH` |
| `negative-host-identity-leak` | `REJECT_HOST_IDENTITY_LEAK` |

`case.json` is test metadata for faults not expressible by a valid `request.json` + `parts/` pair alone (truncated multipart, duplicate Content-ID, injected wrapper identity/unknown key, dropped descriptor). It adds no 3GPP field. `expected.event.json` omits dynamic `eventId`/`ingressId`/`responseChannelId`/`stagingPath`; tests assert their format and relative staging root separately.

## 3. Test evidence

Environment: macOS arm64, Go `go1.26.1` (module `go 1.26.0`; task requested 1.26.2, patch difference only).

```text
$ go test ./... -count=1
ok  github.com/odango-chan/ca-openamsm-plugin/internal/contract
ok  github.com/odango-chan/ca-openamsm-plugin/internal/delivery
ok  github.com/odango-chan/ca-openamsm-plugin/internal/event
ok  github.com/odango-chan/ca-openamsm-plugin/internal/ipc
ok  github.com/odango-chan/ca-openamsm-plugin/internal/manifest
ok  github.com/odango-chan/ca-openamsm-plugin/internal/plugin
ok  github.com/odango-chan/ca-openamsm-plugin/internal/sbi
ok  github.com/odango-chan/ca-openamsm-plugin/internal/staging
EXIT=0
```

- Full suite: **98 top-level test functions, 164 passing test cases (including subtests), 0 failures, 0 skips**.
- AC-017-02 targeted: `go test ./internal/contract/... ./internal/plugin/... -run AC01702 -count=1` → **9 top-level tests, 40 passing cases** (27 fixture subtests + 4 label-precedence subtests + 9 top-level).
- Schema validation uses `github.com/santhosh-tekuri/jsonschema/v6 v6.0.3` against the repository's Draft 2020-12 schemas; no Python `jsonschema` suite exists in this repository, so no pre-existing Python failures are claimed or hidden.
- `go test ./... -count=1 -race` → PASS.
- `go vet ./...` → PASS.
- `git diff --check` → PASS (no whitespace errors).

Additional targeted commands:

```text
go test ./internal/event/... -run AC00904 -count=1
go test ./internal/manifest/... -run OAP01 -count=1
go test ./internal/plugin/... -run AC01702 -count=1
```

## 4. Non-claims and remaining gates

| Item | State |
|---|---|
| AC-017-02 formal acceptance | **NOT PASS / NOT_RUN** — local candidate evidence only |
| SR-017 | **DRAFT** |
| Formal Package Release / Semantic Version | not claimed; `metadata.version: 0.1.0` is a candidate manifest value |
| Next Python Host acceptance of `plugin.yaml`/schemas | NOT_RUN; the Host is not exercised by this repository's tests |
| Real OpenAMSM Create → Modify → UE-requested Release E2E | NOT_RUN (SR-011) |
| Production T0 5GSM classifier binding | **BLOCKED_EXTERNAL_INPUT** (`ca-client-tools#44` unpublished) |
| Continuation Ext1 slot | NOT_RUN; fails closed |
| Real Next E2E / product AC / OM-EX / Production Qualification | not claimed |

The remaining AC-017-02 work is independent review of this exact Head and execution of the target/Next acceptance outside this repository. No status promotion is implied by the local green test run.