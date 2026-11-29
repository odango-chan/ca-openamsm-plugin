# PR #4 Round 2 独立评审 — F06 §4.2 Event contract 候选实现（复审）

- **Review Round:** 2
- **Repository:** odango-chan/ca-openamsm-plugin
- **PR:** #4（OPEN，isDraft=false；base `feature/issue-2-sr-009-openamsm-plugin`；本轮未修改 PR 状态/body）
- **Base SHA:** `4232b20da09d54d88711523e02994c185573a963`（PR #3 Head，已确认是 Head 的祖先）
- **Head SHA:** `7593f5c29c5000c2e2407260cf75959f74e6e115`（与 PR #4 `headRefOid` 一致）
- **Previous review:** Round 1 @ `5f9cbb7e7ce5e0e393d9b49854980cb4b8884f4e` → NEEDS_REVISION（0 P0 / 1 P1 / 6 P2；comment `7257949572`）
- **Worktree:** `/private/tmp/ca-plugin-pr4-r2`，branch `review/pr4-r2`
- **Reviewer:** DeepSeek Harness 子 Agent（deepseek-v4.1-flash-1017，fresh context；未参与代码编写）
- **Design authority（只读）:** `ca-agent-next` `main` `432008ce8ca992ce7246407617a2bcafad9930c1`；SR-017 v0.2.28 §11；F06 v0.3.18 §4.1/§4.2；Issue #103。固定 OpenAPI：`env-openamsm@dc83ccbf…` TS29502 blob `3572be…`、TS29571 blob `e09e9bb4…`。
- **Scope:** Round 1 全部 findings 的独立复核；`5f9cbb7..7593f5c` delta（11 files, +488/−52）；全量 27 fixture、双路、ack/delivery 身份、Schema 开闭、叠加基线与版本边界回归。不把 module 测试当作 AC-017-02 PASS、SR-017 READY 或真实 Next/OpenAMSM E2E。

## 1. 快照与叠加

| 项 | 结果 |
|---|---|
| Head 全 SHA | `7593f5c29c5000c2e2407260cf75959f74e6e115`，与 PR #4 `headRefOid` 一致 |
| Base 祖先 | `git merge-base --is-ancestor 4232b20 HEAD` → exit 0 |
| PR #4 commits | `625430f`、`8313439`、`7ddd3cc`、`04f6aa4`、`136b037`、`7fbbb05`、`5f9cbb7`、`7593f5c`，共 8 个，全部在 Base 之后 |
| 全量 delta | 126 files, +2918/−120；未发现被本轮回退的 PR #3 产品逻辑 |
| Round 2 delta | 11 files, +488/−52：`internal/event/mapping.go`、`internal/plugin/handlers.go`、`internal/sbi/request.go`、`internal/contract/contract.go`、对应测试、证据/实现文档 |
| 固定 fixture 根 | `testdata/fixtures/event-contract/v1/` 仍为 27 个 case 目录（11 正 / 16 负），100 files；每负例恰一个 `expected.reject.json` 标签 |
| 版本/发布边界 | `plugin.yaml` `metadata.version: 0.1.0`；README/docs/evidence 明确 candidate、non-release；未发现正式 Package Release、正式 SemVer 或 AC READY 声明 |
| 文档歧义注记 | PR body 保留“已知设计歧义（请评审确认）”；证据文件同步 Round 1 closure，但设计 authority 的 P2-06 erratum 仍未在 Next 侧闭合 |

## 2. 测试与 CI

| 命令 | 结果 |
|---|---|
| `go test ./... -count=1` | **PASS**：8 个包 `ok`，**109 top-level test functions / 191 cases（含 subtest）**，0 fail / 0 skip，exit 0 |
| `go test ./... -count=1 -race` | **PASS**：8 个包 `ok`，exit 0 |
| `go vet ./...` | pass，exit 0 |
| `gofmt -l .` | 空输出 |
| `git diff --check` | pass，exit 0 |
| `go test ./internal/contract/... ./internal/plugin/... -run AC01702 -count=1` | **PASS**：12 top-level / 46 cases（27 fixture subtest + 4 label-precedence subtest + 3 N2-only-negative subtest + 12 top-level） |
| `go test ./internal/sbi/... -run AC00902 -count=1`、`./internal/event/... -run AC00904`、`./internal/plugin/... -run AC00905`、`./internal/manifest/... -run OAP01` | 均 PASS，无失败包 |
| `gh pr view 4 -R odango-chan/ca-openamsm-plugin --json headRefOid,statusCheckRollup` | `headRefOid=7593f5c…`；4 个 check 全部 `SUCCESS`（ubuntu/windows × 2 个 workflow run），无 FAILURE/CANCELLED/PENDING；无需额外等待 |
| `git status --short`（写 Artifact 前） | 空 |

环境注：本机 `go version go1.26.1 darwin/arm64`，模块 `go 1.26.0`；任务文本写 Go 1.26.2，差异仅 patch 版本，不影响本轮结果。CI 双平台结果与本地一致。

## 3. Round 1 findings 独立闭环

### P1-01 — **CLOSED**

| 输入（经真实 SBI parse 或直接 Input） | 独立观察 | 期望/设计 |
|---|---|---|
| N2-only `PDU_RES_MOD_CFM` / `PDU_RES_NTY` / `PDU_RES_MOD_IND`，无 N1 | `N2_TYPE_UNSUPPORTED` → `REJECT_N2_TYPE_UNSUPPORTED`；HTTP 400 diagnostic `N2_TYPE_UNSUPPORTED`，无 `ingress.event` | 一致（§4.2.3 第 4 条 / §4.2.7 第 4 步） |
| N2-only 三类 completion（`SETUP_RSP`/`MOD_RSP`/`REL_RSP`），nil classifier | continuation Event，单 `n2.confirmation` | 一致（§4.2.4；N2-only 不需 N1 classifier） |
| Update 无 N1、无 N2、无 type | `MISSING_DISCRIMINATOR` | 一致（§4.2.7 第 6 步仅用于无可分类 N1/N2） |
| `0xC9`/`0xD1` + 各已知非 completion | 有效 `nsmf.update-sm-context`（`n2.request` 可选保留） | 一致（§4.1 规则 1/3、§4.2.3、固定正例 `update-modify-0xc9-n1-n2`） |
| `0xD4` + 各已知非 completion | `UNSUPPORTED_CONTINUATION_N2` → `REJECT_UNSUPPORTED_CONTINUATION_N2` | 一致（§4.2.3 / §4.2.7 第 5 步） |
| free/unknown N2、N2 part 缺 type | `REJECT_N2_TYPE_UNSUPPORTED` | 一致 |

实现：`internal/event/mapping.go` 在 `N1 == nil && !continuationN2` 分支，只要存在 N2 part 或 N2 type 即返回新增 `CodeN2TypeUnsupported`；仅二者都不存在时才落入 `CodeMissingDiscriminator`。`internal/contract/contract.go` 将 `CodeN2TypeUnsupported` 映射到 `LabelN2TypeUnsupported`。测试已从“只断言 `err != nil`”改为精确 code/label：

- `TestAC00904N2OnlyKnownNonCompletionIsStep4NotStep6`（3 个已知非 completion，精确 code）；
- `TestAC00904CreateWithoutBinaryIsValidAndUpdateNeedsDiscriminator`（精确 code + 空 Update 精确 `MISSING_DISCRIMINATOR`）；
- `TestAC01702N2OnlyKnownNonCompletionLabelsN2Unsupported`（真实 SBI parse → contract label）；
- `TestAC01702N2OnlyKnownNonCompletionRejectedEndToEnd`（真实子进程 HTTP 400，无 Event）。

固定 27 case 目录未变；新增 P1 负例以非 fixture 合同测试覆盖，符合 Round 1 建议。

### P2-01 — **CLOSED**

- `internal/sbi/request.go` 的 `contentIDReference` 不再调用 `normalizeContentID`；JSON `contentId` 保持原 token，仅 header 在 `parseMultipart` 中做“一对尖括号 + 可选空白”归一化；比较仍为 map 精确查找（大小写、percent、前后空白都不折叠）。
- `TestAC00902RejectNonExactJSONContentID` 覆盖 `<n1SmMsg>`、前/后/双空格、大小写；独立 HTTP 探针确认 JSON `<n1SmMsg>` + header `<n1SmMsg>` → 400 `SBI_CONTENT_ID_UNRESOLVED`，无 Event。
- 合法路径：header ` <n1SmMsg> ` → token `n1SmMsg`，JSON `n1SmMsg` 精确匹配通过。

### P2-02 — **CLOSED**

- `parseMultipart` 对每个 part 使用 `part.Header.Values("Content-ID")`；长度 > 1 → `SBI_MULTIPART_INVALID`（§4.2.7 第 1 步，非法 multipart header），不再静默取首值。
- 单测 `TestAC00902RejectMultipleContentIDHeaders` 与独立 HTTP 探针均确认 400 `SBI_MULTIPART_INVALID`，无 `ingress.event`。
- 选择 `REJECT_MULTIPART_INVALID` 而非 `REJECT_CONTENT_ID_MISMATCH` 与 Round 1 建议一致：重复 header 是 header 畸形，不是可解析的重复 token。

### P2-03 — **CLOSED**

- `ValidateContinuationArtifacts` 新增读取 `request.n2SmInfoType`；当 `discriminator.n2SmInfoType` 为三类 completion 且 request 字段存在时，必须逐字符相等；不等返回 `CodeConflictingDiscriminator` → `REJECT_CONFLICT_NEW_CONTINUATION`（§4.2.4 + §4.2.7 标签表）。
- `TestAC01702RequestAndDiscriminatorN2TypeMustMatch` 覆盖：不等 → conflict；request 缺字段不强行要求；双路相等 → 通过。
- 生产发布边界 `internal/plugin/ingress.go` 在 staging 前调用 `contract.ValidateParts`，因此该检查在真实 ingress 边界生效；正常 `Normalize` 形态一致性未被破坏。

### P2-04 — **CLOSED**

- `validateDispatch` 的 `DELIVERY_ID_MISSING` 现在在 `handleDispatch` 中直接 `p.violation(...)`，在发出任何 `delivery.result` 前终止进程（exit 2），不再构造 `deliveryId:""` 的结果。
- `resultPayloadForPublication` 明确拒绝空 `deliveryId`；fallback 只剥离不安全的 `error.details`，保留真实 `code`/`message`/`retryable`，并二次 `Validate` 后才发送。
- 测试：`TestAC00905MissingDeliveryIDFailsBeforeAnyResult`（exit 2 + `expectNone("delivery.result")`）、`TestDeliveryResultPublicationRequiresEchoID`、`TestDeliveryResultFallbackPreservesFailureCode`、`TestDeliveryResultNormalPathIsUnchanged`，全部 PASS。

### P2-05 — **CLOSED（实现/测试）；设计文本仍可更明确**

- `normalizeUpdate` 先完成 N1 分类（含其错误），再做 N2 type/part 检查；第 4 步内优先级为 N1 unsupported > N2 unsupported > step 6 missing。
- `TestAC00904Step4N1PrecedesN2` 覆盖 5 种组合（unsupported N1 + free/known N2、malformed N1 + free/missing N2、supported N1 + free N2），均断言精确 code。
- 设计侧 F06 §4.2.7 第 4 步仍以“N1 先列、N2 后列”表达，未新增“步内先 N1”一句；实现与该列示顺序一致，属可接受闭合；建议 Next 后续把该优先级写成显式句子（非阻断）。

### P2-06 — **OPEN（设计 authority erratum，非本 PR 代码缺陷）**

- F06 v0.3.18 §4.2.3 第 4 条与 §4.2.4 支持“`0xC9`/`0xD1` + 已知非 completion = 有效新 Update”；但 §4.2.6 `negative-unknown-n2-type` 行仍写“已知非 completion 但与 `0xC9`/`0xD1` 组合/无 `0xD4` → `REJECT_N2_TYPE_UNSUPPORTED`”，§4.2.7 第 4 步措辞也仍可读成覆盖该组合。SR-017 v0.2.28 §11 的标签表同样保留“与 `0xC9`/`0xD1` 组合 → `REJECT_N2_TYPE_UNSUPPORTED`”文字。
- 本轮实现与 Round 1 裁决一致（采用 §4.1/§4.2.3/§4.2.4/固定正例的读法），因此不构成本 PR 的代码阻断；但该文本矛盾必须在 AC-017-02 转 PASS 前由 Next 修订（建议删除 §4.2.6 negative 行的“与 `0xC9`/`0xD1` 组合”，同步 SR-017 §11.4）。

## 4. 独立探针（/tmp 克隆，不进入产品仓）

在 `/tmp/pr4r2-probe`（worktree 副本）追加临时 `_test.go` probe 后运行，未修改固定 worktree 的产品代码/测试；探针完成后固定 worktree `git status --short` 为空。

| 探针 | 观察 |
|---|---|
| **26 个固定 N2 enum 值 × 4 种 N1 状态（N2-only / `0xC9` / `0xD1` / `0xD4`）**，共 104 组合 | `0xD4` + 已知非 completion 全部 → `UNSUPPORTED_CONTINUATION_N2`；`0xC9`/`0xD1` + 已知非 completion 全部有效；N2-only 非 completion 全部 → `N2_TYPE_UNSUPPORTED`；三类 completion 各自正确走 continuation/冲突分支。无遗漏值。 |
| N2-only free string；空 Update；N1 `0xCC` + free/known N2；N2 part 缺 type | 分别为 `N2_TYPE_UNSUPPORTED`、`MISSING_DISCRIMINATOR`、`N1_TYPE_UNSUPPORTED`、`N2_TYPE_UNSUPPORTED`，与第 4/6 步优先级一致。 |
| JSON contentId：`<n1SmMsg>`、前/后空白、大小写、内部空格（header 精确同 token） | 前者全部 `SBI_CONTENT_ID_UNRESOLVED`；内部空格且 header token 完全相等时按逐字符规则接受（合理）。 |
| 同一 part 两个 `Content-ID` header（含不同值） | `SBI_MULTIPART_INVALID`，HTTP 400，无 Event。 |
| header `<<n1SmMsg>>` + JSON `contentId:"<n1SmMsg>"` | **被接受**：实现只剥离一对括号，剩余 `<n1SmMsg>` 与 JSON 逐字符相等。见观察项 O-1。 |
| `ValidateParts` continuation 的 request/discriminator `n2SmInfoType` 不等 | `REJECT_CONFLICT_NEW_CONTINUATION`；相等双路通过；request 缺字段不强制。 |
| `delivery.dispatch` 缺 `deliveryId` | 进程 exit 2；无 `delivery.result`；无空 `deliveryId` 帧。 |
| AC-017-02 fixture 27 目录 + 11 正/16 负 + 单标签 | 与 §4.2.6 固定集合一致；`TestAC01702FixtureSetIsComplete`/`FixtureMatrix` PASS。 |

## 5. 回归检查

| 项 | 结果 |
|---|---|
| 27 fixture 矩阵 | 仍 27 目录（11 正 / 16 负），每负例恰 1 个 12 标签之一；矩阵测试 PASS |
| 双路 continuation | `continuation-dual-n1-0xd4-n2-rel-rsp` + `TestAC01702DualContinuationPublishesOneEvent`：单请求单 Event、双 descriptor、双 discriminator；第二 Event 被 `expectNone` 排除 |
| ack/delivery 身份 | `TestAC01702AckAndDeliveryIdentity`、`TestAC01702NestedAckIdentityFailsClosed`、`TestAC00905AckLeakFailsClosed`、`delivery.ResultPayload` allowlist 全部 PASS；无 runId/skillId/artifactRef/responseObligationId/responseChannelId 回传 |
| Schema 开/闭 | `TestAC01702SchemaClosure` PASS：wrapper/discriminator/descriptor 封闭、`request` 开放；Create 禁 `discriminator`/`smContextRef`；Update/Continuation discriminator enum 正确 |
| 叠加基线 | Base `4232b20` 是 Head 祖先；8 个 PR #4 commit 全在 Base 之后；未覆盖 PR #3 产品逻辑 |
| 正式发布声明 | 未发现；`0.1.0` 仅 candidate manifest value |
| 文档/证据 | `docs/evidence/AC-017-02-verification.md` 的 109/191 与 12/46 计数经本轮本地复核一致；PR body 的验证段仍标注 Head `5f9cbb7`（未随新 Head 更新，见观察项 O-2） |

## 6. Findings

### P0

无。

### P1

无。Round 1 P1-01 已闭合。

### P2

- **P2-06（OPEN，设计 authority erratum，非本 PR 代码缺陷）**：见 §3/§7。F06 v0.3.18 §4.2.6 `negative-unknown-n2-type` 行与 §4.2.7 第 4 步措辞仍与 §4.2.3/§4.2.4/固定正例冲突；SR-017 v0.2.28 §11 保留同样文字。必须在 AC-017-02 转 PASS 前由 Next 修订，但不阻断本 PR 的候选实现。

（Round 1 P2-01～P2-05 均已闭合；本轮未发现新的 P0/P1/P2 代码缺陷。）

### 观察项（不单独计 P）

- **O-1**：`normalizeContentID` 对 header 只剥离“至多一对”尖括号，未拒绝 `<<token>>`。当 JSON `contentId` 恰为 `<token>` 时，`<<token>>` header 会被接受。F06 §4.2.6 写“允许恰好一对”，严格读法下这是非法 header；但当前实现仍保持 token 精确匹配，不产生跨 part 误绑定，也不改变 Event 分类。建议后续在 header 归一化前拒绝剩余尖括号，或由 Next 明确“只剥离一对”的语义；本轮不阻断。
- **O-2**：PR body“验证（Head `5f9cbb7`）”仍为 Round 1 的 98/164 计数，未同步 `7593f5c` 的 109/191；仓库内 `docs/evidence/AC-017-02-verification.md` 已更新为当前计数。属文档同步问题，不影响代码/测试结论。
- **O-3**：`internal/sbi/request_test.go` 的 `TestAC00902UpdateJSONWithoutBinaryFailsNormalization` 仍只断言 `err != nil`；其精确 `MISSING_DISCRIMINATOR` 已在 `TestAC00904...` 中断言，非关键路径，建议后续顺手收紧。
- Round 1 的既有观察项（JSON data part 为 `null` 且存在未引用 part 时标签落到 `CONTENT_ID_MISMATCH`；缺/错 `operationId`/`smContextRef` 落到 `UNKNOWN_ENVELOPE_FIELD`；fixture 层未直接断言 staging 路径）本轮未变化，仍为防御性/文档精度观察，不计 P。

## 7. 设计歧义裁决（沿用 Round 1，仍待 Next 闭合）

**裁决：** `0xC9`/`0xD1` + 已知非 completion N2 = 有效新 `nsmf.update-sm-context`；`0xD4` + 已知非 completion = `REJECT_UNSUPPORTED_CONTINUATION_N2`；N2-only/无新操作分类 = `REJECT_N2_TYPE_UNSUPPORTED`。理由仍为：

1. F06 §4.1 是语义权威，§4.2 明文“不改变本节语义”；规则 1 只在“无 continuation-only discriminator”时定 Event type，规则 3 的拒绝集合不含已知非 completion。
2. §4.2.4 冲突表只列三类 completion；已知非 completion 明确不是 completion。
3. §4.2.3 第 4 条只给两个拒绝分支；`0xC9`/`0xD1` 组合留作有效。
4. 固定正例 `update-modify-0xc9-n1-n2` 要求 `0xC9` + `n2.request`，而 N2 类型不能是 completion（冲突）或 unknown（拒绝）；严格读法会使该正例无合法类型。
5. 残余矛盾来自 §4.2.6 negative 行与 §4.2.7 第 4 步宽措辞；按“§4.2 不改变 §4.1”应修订该两处（并同步 SR-017 §11.4），不是改代码去满足矛盾文本。

该 erratum 是 P2-06；AC-017-02 转 PASS 前必须闭合。

## 8. 状态与边界

| 项 | 状态 |
|---|---|
| AC-017-02 | **NOT PASS / NOT_RUN**（本轮独立复审仍不构成目标/Next 验收） |
| SR-017 | **DRAFT**；不因本 PR 或本评论转 READY |
| Package Release / SemVer | 未声明；`0.1.0` 仅为 candidate manifest value |
| 生产 T0 5GSM classifier | **BLOCKED_EXTERNAL_INPUT**（ca-client-tools#44 未发布） |
| Continuation Ext1 | NOT_RUN；当前 profile fail-closed（`REJECT_N2_EXT1_UNSUPPORTED`） |
| 真实 OpenAMSM/Next Host E2E | NOT_RUN（SR-011 / SR-010）；module/Test Host 结果不等价 |
| 合并/ready | 本轮未合并、未修改 PR 状态/body、未编辑既有评论 |

## 9. Verdict

**APPROVE_FOR_READY**（0 P0 / 0 P1；Round 1 P1-01、P2-01～P2-05 全部 CLOSED）

- Round 1 的唯一阻断项 P1-01 已由独立合同测试、真实 SBI parse 与真实子进程 HTTP 三条路径确认修复；104 组合 enum 探针未发现残留错误映射。
- P2-01～P2-04 的修复均在真实入口边界生效；P2-05 的实现/测试顺序与 §4.2.7 列示一致。
- 剩余 **P2-06** 是 Next 设计 authority erratum（F06 §4.2.6/§4.2.7 与 SR-017 §11 文本仍矛盾），不是本 PR 代码缺陷；P2-only 且不阻断候选实现合并。AC-017-02 仍 **NOT PASS**，SR-017 仍 **DRAFT**。
- 观察项 O-1～O-3 均不阻断；建议后续 hardening/文档同步。

## 10. Comment

- databaseId: `7258179902`
- URL: https://github.com/odango-chan/ca-openamsm-plugin/pull/4#issuecomment-7258179902
- Author: `odango-chan`；createdAt `2026-11-29T15:33:10Z`；GraphQL/REST 回读时 PR #4 共 2 条 top-level comment（Round 1 `7257949572` 未编辑；本条为 Round 2 新评论）。
- Artifact commit（本评论链接指向）：`e2a6837b4f75244d72e8d5095ad555955e62a5ae`；本条回填 commit 为后续 artifact-only commit。
