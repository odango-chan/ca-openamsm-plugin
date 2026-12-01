# CA OpenAMSM Plugin

Independent Go Event/Delivery Plugin for OpenAMSM SBI protocol ingress and response delivery.

**Normative Host contract:** ca-agent-next Plugin Package / Plugin IPC v1alpha1 (already merged), the F05 staging contract, and F06 v0.3.18 §4.1/§4.2 for the three normalized Events.
**Current Next design authority:** `ca-agent-next` `origin/main` `432008ce8ca992ce7246407617a2bcafad9930c1`; SR-017 v0.2.28 §11 and Issue #103. This PR #4 branch is based on PR #3 Head `4232b20da09d54d88711523e02994c185573a963` and has merged target-repo `origin/main` `b09fe12e50b19c5b8235b4d89fd8ed7816aeeb3d` (PR #3 merge, including the round-1 P1/P2 fixes).
**Implementation tracking:** this repository [Issue #2](https://github.com/odango-chan/ca-openamsm-plugin/issues/2) and ca-agent-next Issue #103 (`AC-017-02`), branch `feature/issue-103-sr017-contract`.

## Status (2026-11-30)

| Item | State |
|---|---|
| Go module implementation | IMPLEMENTED on the implementation branch |
| AC-009-01/02/03/05/06 module tests | PASS — see [AC evidence](docs/evidence/AC-009-verification.md) |
| AC-009-04 Event mapping / Schema / shared classifier | IMPLEMENTED (shared API pinned to v1.3.0; consumer CI/review pending) |
| AC-009-04 production T0 classifier API binding | **READY_FOR_REVIEW** — official `ca-client-tools v1.3.0` is published; production binding and current-head Linux/Windows CI pass |
| AC-017-02 target-repo Event/Schema/fixture contract | **IMPLEMENTED (candidate), NOT PASS** — local fixture/schema tests pass; independent review and actual target acceptance remain pending. See [AC-017-02 evidence](docs/evidence/AC-017-02-verification.md) |
| Package version `0.1.0` | **Candidate manifest version only — not a formal Package Release** |
| Next Python Host / ArtifactStore / Channel | NOT_IMPLEMENTED in Next (SR-010) — module tests use a test Host only |
| Real Create → Modify → UE-requested Release E2E | **NOT_RUN** — SR-011 |

Test Host success is **not** Next Python Host acceptance. Module success is **not** real OpenAMSM E2E or Production Qualification. No product AC, system OM/EX or Production Qualification is claimed.

## What this Plugin does

The Plugin handles external SBI HTTP/2 ingress and response delivery:

- JSON (`application/json`) and `multipart/related` parsing;
- Content-ID association for N1/N2/N2 Ext1 binary parts;
- raw N1/N2 staging under the Host-supplied inbound directory;
- normalized Event publication for the three frozen F06 §4.1 types;
- minimal T0 5GSM discriminator on the shared `UpdateSmContext` path;
- one in-memory `responseChannelId` waiter per live HTTP/2 stream;
- SBI response serialization, including multipart/Content-ID and Host-staged outbound N1/N2 responses;
- concurrency isolation, fail-closed errors and shutdown cleanup.

It does **not** own ArtifactStore or `artifactRef`, Run identity, deduplication, continuation, `responseObligationId` lifecycle, Skill selection, Owner calls, Tool dispatch, Codec implementation or a second IPC protocol.

For shared `UpdateSmContext`, the production `event.ClientToolsClassifier` delegates to the narrow T0 API in `github.com/odango-chan/ca-client-tools/protocol/nas5gsm`, pinned to `v1.3.0` (`ClassifyMessageType`). It maps only Modify `0xC9`, UE-requested Release `0xD1`, and Release completion `0xD4`; malformed/unsupported inputs fail closed. It does not copy a NAS parser or call full `DecodeNAS`. The consumer implementation is on PR #7; current-head Linux/Windows CI passes and independent review is the remaining gate before merge. This module result does not claim real OpenAMSM/5GC E2E.

CA-SL 1.6.0 is the only target; `when` is declared only in `assurance/contract.yaml`. Host Resolver owns Skill selection and continuation. T2 full Decode/Encode is an independent Agent-callable Codec Tool invoked by a selected Skill through the unified Runtime Action Boundary after Skill/Run binding; this Plugin never executes T2.

## Build and test

Requirements: Go 1.26 (see `go.mod`).

```bash
go build -trimpath -o bin/ca-openamsm-plugin ./cmd/openamsm-plugin
go vet ./...
go test ./... -count=1
go test ./... -count=1 -race        # concurrency isolation evidence
```

Per-AC commands:

```bash
go test ./internal/ipc/... ./internal/plugin/... -run AC00901 -count=1
go test ./internal/sbi/... ./internal/staging/... ./internal/plugin/... -run AC00902 -count=1
go test ./internal/staging/... -run AC00903 -count=1
go test ./internal/event/... -run AC00904 -count=1
go test ./internal/delivery/... ./internal/sbi/... ./internal/plugin/... -run AC00905 -count=1
go test ./internal/plugin/... -run AC00906 -count=1
go test ./internal/manifest/... -run OAP01 -count=1
go test ./internal/contract/... ./internal/plugin/... -run AC01702 -count=1
```

The module tests use a real test Host (spawns the built binary and speaks IPC v1alpha1) plus an HTTP/2 test peer (h2c, prior knowledge). Test counts, commands and evidence are recorded in [docs/evidence/AC-009-verification.md](docs/evidence/AC-009-verification.md) (PR #3 snapshot) and [docs/evidence/AC-017-02-verification.md](docs/evidence/AC-017-02-verification.md) (merged-tree totals and contract tests).

## Deployment configuration

`host.initialize.payload.config` is a closed object:

```json
{
  "peerId": "configured-sbi-peer",
  "externalRequestHeader": "X-CA-Request-Id",
  "sbi": {
    "listenAddress": "0.0.0.0:9042",
    "maxRequestBytes": 16777216,
    "tlsCertFile": "",
    "tlsKeyFile": ""
  },
  "timeouts": { "ackTimeoutMs": 5000, "deliveryTimeoutMs": 30000, "shutdownGraceMs": 5000 },
  "limits": { "maxResponseBytes": 33554432 }
}
```

- `peerId` is a deployment-recognised trusted peer identity; it is never derived from an HTTP header.
- `externalRequestId` is populated only from the configured private header when the trusted peer supplies it; it is not a 3GPP field and is never synthesized.
- `tlsCertFile`/`tlsKeyFile` enable HTTP/2 over TLS. Without them the listener is plaintext h2c (prior knowledge), with no HTTP/1.1 fallback.
- `host.initialize.payload.artifactStaging.inboundDirectory` / `outboundDirectory` are created and owned by the Host. The Plugin writes inbound files only and reads the exact outbound files named by the current dispatch.

`--test-only-classifier-double` exists only so module tests can exercise the isolated test double. It is compiled only into an explicit `-tags testonlyclassifier` test build; the production binary rejects the flag with exit 2 and defaults to the shared `ClientToolsClassifier`. The test double is not evidence for production binding.

## Artifact slots

| Slot | Direction | Media type |
|---|---|---|
| `n1.request` | Inbound | `application/vnd.3gpp.5gnas` |
| `n2.request` | Inbound | `application/vnd.3gpp.ngap` |
| `n2Ext1.request` | Inbound | `application/vnd.3gpp.ngap` |
| `n1.confirmation` | Inbound | `application/vnd.3gpp.5gnas` |
| `n2.confirmation` | Inbound | `application/vnd.3gpp.ngap` |
| `n1.response` | Outbound | `application/vnd.3gpp.5gnas` |
| `n2.response` | Outbound | `application/vnd.3gpp.ngap` |

`n2Ext1.request` completes the F06 §4.1 `n2SmInfoExt1.contentId` mapping. Create and Update declare it optional; Update also declares the optional `n2.request`. A continuation Ext1 slot has no frozen contract and is **NOT_RUN** — the ingress fails closed with `N2_EXT1_CONTINUATION_UNSPECIFIED` rather than guessing a slot or silently dropping bytes.

Documents: [architecture](docs/architecture.md) · [implementation notes](docs/implementation.md) · [acceptance](docs/acceptance.md) · [module AC evidence](docs/evidence/AC-009-verification.md) · [AC-017-02 contract evidence](docs/evidence/AC-017-02-verification.md)
**Snapshot distinction (2026-11-30):** the original AC-009 module evidence remains pinned to its tested source tree (`f9b4227`, PR #3) and is not rewritten. The AC-017-02 contract work adds F06 v0.3.18 §4.1/§4.2 payload/Schema/fixture tests and does **not** promote AC-017-02, SR-017, Next Host integration, the production classifier or real 5GC E2E. `metadata.version: 0.1.0` is a candidate manifest value, never evidence of a formal Package Release.

**Round-1 review fix (2026-11-30):** PR #3 review `7258509547` P1-01 (nested ACK `error.details` Host identities) and related P2-02/03/04/05/07/08 are fixed at tested source `f9b4227`; P2-01 (Create requiredness) is resolved by the PR #4 contract layer and P2-06 (serial dispatch) remains a documented follow-up. The Host three-way obligation identity, production T0 classifier and real Next/OpenAMSM E2E remain NOT_RUN/BLOCKED. See [AC-009 evidence](docs/evidence/AC-009-verification.md) and [AC-017-02 evidence](docs/evidence/AC-017-02-verification.md).
