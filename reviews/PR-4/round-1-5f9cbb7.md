# PR #4 Round 1 独立评审 — F06 §4.2 Event contract 候选实现

- **Review Round:** 1
- **Repository:** odango-chan/ca-openamsm-plugin
- **PR:** #4（OPEN，Draft=false，base `feature/issue-2-sr-009-openamsm-plugin`）
- **Base SHA:** `4232b20da09d54d88711523e02994c185573a963`（PR #3 Head，已确认是 Head 的祖先）
- **Head SHA:** `5f9cbb7e7ce5e0e393d9b49854980cb4b8884f4e`
- **Worktree:** `/private/tmp/ca-plugin-pr4`，branch `review/pr4-r1`
- **Reviewer:** DeepSeek Harness 子 Agent（deepseek-v4.1-flash-1017，fresh context；未参与代码编写）
- **Design authority（只读）:** `ca-agent-next` `main` `432008ce8ca992ce7246407617a2bcafad9930c1`；SR-017 v0.2.28 §11；F06 v0.3.18 §4.1/§4.2；Issue #103。固定 OpenAPI：`env-openamsm@dc83ccbf…` TS29502 blob `3572be…`、TS29571 blob `e09e9bb4…`。
- **Scope:** PR #4 全量 delta（124 files, +2459/−97）与 F06 §4.2 逐项对照；三个 Event type 的 payload/Schema/fixture、12 个 fail-closed 标签与优先级、双路 continuation、artifact missing/mismatch、Host 身份边界、ack/delivery 回显；叠加/Base 正确性；不评审产品 Release 或真实 Next/OpenAMSM E2E。

## 1. 快照与叠加

| 项 | 结果 |
|---|---|
| Head 全 SHA | `5f9cbb7e7ce5e0e393d9b49854980cb4b8884f4e`，与 PR #4 `headRefOid` 一致 |
| Base 祖先 | `git merge-base --is-ancestor 4232b20 HEAD` → 通过 |
| PR #4 commits | `625430f`、`8313439`、`7ddd3cc`、`04f6aa4`、`136b037`、`7fbbb05`、`5f9cbb7`，全部在 Base 之后 |
| 文件范围 | 新增/修改均在 PR #4 的 Schema/fixture/contract/evidence 范围；未发现被 PR #4 回退的 PR #3 产品逻辑 |
| PR #3 测试期望 | 仅 `manifest_test.go` 的 Create `n1.request` requiredness 由 `true` 改为 `false`（F06 §4.2.5 明确要求 Create 空二进制正例）；`mapping_test.go` 的 `0xD4`+非 completion 由 conflict 改到 unsupported 分支；均属 F06 v0.3.18 的预期变更，不是无关覆盖 |
| 文档 | `docs/architecture.md`/`acceptance.md`/`implementation.md`/`README.md` 的 Stale 2026-11-28 snapshot 被更新为当前 AC-017-02 证据；未发现与 PR #4 无关的大段删除 |
| 版本边界 | `plugin.yaml` `metadata.version: 0.1.0`；README/docs/evidence 明确写「candidate manifest value, not a formal Package Release」；未发现正式 Release/SemVer/READY 声明 |
| Fixture 根 | `testdata/fixtures/event-contract/v1/`，恰好 27 个 case 目录（11 正 / 16 负），100 个文件；`TestAC01702FixtureSetIsComplete` 强制固定集合与数量 |
| 固定 OpenAPI | 代码/文档引用同一 commit/blob；未 vendored 或改写原 YAML |

## 2. 测试与 CI

| 命令 | 结果 |
|---|---|
| `go test ./... -count=1` | **PASS**：8 个包 `ok`，98 个 top-level test，164 个 case（含 subtest），0 fail / 0 skip，exit 0 |
| `go test ./... -count=1 -race` | **PASS**：8 个包 `ok`，exit 0 |
| `go vet ./...` | pass，exit 0 |
| `gofmt -l .` | 空输出 |
| `git diff --check` | pass，exit 0 |
| `go test ./internal/contract/... ./internal/plugin/... -run AC01702 -count=1` | **PASS**：9 top-level / 40 cases（27 fixture subtest + 4 label-precedence subtest + 9 top-level） |
| `gh pr view 4 -R odango-chan/ca-openamsm-plugin --json headRefOid,statusCheckRollup` | `headRefOid=5f9cbb7…`；4 个 check 全部 `SUCCESS`（ubuntu/windows × 2 个 workflow run），无 FAILURE/CANCELLED |
| `git status --short`（写 Artifact 前） | 空 |

环境注：本机 `go version go1.26.1 darwin/arm64`，模块 `go 1.26.0`；任务文本写 Go 1.26.2，差异仅 patch 版本，不影响本轮结果。证据文件已如实记录该差异。

## 3. PR #4 范围逐项核验

| 设计要求（F06 v0.3.18 §4.2 / SR-017 §11） | 结论 | 证据 |
|---|---|---|
| 四键 normalized payload：`operationId`、可选 `smContextRef`、开放 `request`、封闭 `discriminator` | **PASS** | 三份 Schema；`ValidatePayload`；8 个正例 fixture |
| Create 无 discriminator/smContextRef；`request` 为原样 `SmContextCreateData` | **PASS** | `schemas/create-sm-context.request.schema.json`；`TestAC01702SchemaClosure`；`create-no-binary` |
| Update 新操作 discriminator 仅 `n1MessageType`；`n2SmInfoType` 不复制进 discriminator | **PASS** | `internal/event/mapping.go`；`update-modify-0xc9-n1-n2`/`update-ue-release-0xd1` expected payload |
| Update 可选 `n2.request`/`n2Ext1.request`，不被 manifest 升格为必需 | **PASS** | `plugin.yaml` `required:false`；`manifest_test.go`；`update-modify-n2-ext1` |
| Continuation：N1 `0xD4`、三类 N2 completion | **PASS** | 4 个 continuation 正例；`ValidateContinuationArtifacts` |
| 同请求 N1+N2 双路 = 一个 Event，保留双 Content-ID/slot/discriminator | **PASS** | `continuation-dual-n1-0xd4-n2-rel-rsp`；`TestAC01702DualContinuationPublishesOneEvent`（含 `expectNone` 第二个 Event） |
| 12 个唯一 fail-closed 标签 + 优先级 | **PASS（存在 P1-01 的边缘映射错误）** | `contract.RejectLabels` 精确顺序；`TestAC01702RejectionLabelsAreExactAndOrdered`；16 负例各 1 标签，覆盖全部 12 标签 |
| 27 个固定 fixture，每例一个 `expected.reject.json` 标签 | **PASS（数量/唯一性）；覆盖完整性见 P1-01** | `TestAC01702FixtureSetIsComplete`、`TestAC01702FixtureMatrix` |
| Artifact missing / mismatch（零 descriptor vs ≥1 不对应，互斥） | **PASS** | `contract.ValidateParts`/`event.ValidateContinuationArtifacts`；`negative-artifact-missing`/`negative-artifact-mismatch`；独立探针 9 例 |
| Host identity leak vs generic unknown；`request` 内合法 OAS3 字段保留 | **PASS** | `identity.Find`（显式栈、嵌套/数组）；`negative-host-identity-leak`/`negative-unknown-envelope-field`；`create-unknown-request-field`；独立探针 |
| unsupported N2 vs N2 type（`0xD4`+known non-completion vs free/unknown） | **PASS（主路径）；N2-only known non-completion 见 P1-01** | `negative-unsupported-continuation-n2`（`PDU_RES_MOD_CFM`+`0xD4`）；`negative-unknown-n2-type`（free string） |
| ack allowlist：仅 `eventId`/`disposition`/安全 `error`；嵌套身份拒绝 | **PASS** | `delivery.Ack`/`SafeError.Validate`；`ipc.DecodePayload` strict；`TestAC01702AckAndDeliveryIdentity`；`TestAC01702NestedAckIdentityFailsClosed` |
| `delivery.result` 仅回显 `deliveryId`，拒绝其他/嵌套身份 | **PASS（正常路径）；空 `deliveryId` 边缘见 P2-04** | `delivery.ResultPayload` 结构；`sendResult`；exactly-fields 断言 |
| 固定 Schema/fixture 路径；`0.1.0` 非 Release | **PASS** | 固定路径；README/docs/evidence 明确 non-release；`TestProbeManifest` 独立复核 |

## 4. 独立探针（/tmp 克隆，不进入产品仓）

在 `git archive HEAD` 的 `/tmp/ca-plugin-probe` 中追加外部 probe test（未修改产品代码/测试），直接调用 `sbi.ParseRequest`/`event.Normalize`/`contract.*`/`delivery.*`/Schema 编译器，并跑真实子进程 e2e 两条。

| 探针 | 观察 |
|---|---|
| malformed/truncated multipart（无 boundary、无 JSON part、双 JSON part、非法 JSON、part 无 Content-Type、Create 用 JSON、截断 body、空 part、无 Content-ID、错 mediaType） | 前 8 类 → `REJECT_MULTIPART_INVALID`；空 part/无 Content-ID/错 mediaType → `REJECT_CONTENT_ID_MISMATCH`（与 §4.2.7 第 1/7 步一致） |
| Content-ID：大小写、percent 编码、跨 part 重复、同一 part 双引用、未引用 part、引用缺失、空 reference | 均 → `REJECT_CONTENT_ID_MISMATCH`；header `< token >` 空格被接受（合理归一化） |
| Content-ID：JSON reference 自带尖括号 / 前后空白 | **被接受**（P2-01，F06 §4.2.6 要求逐字符相等、仅归一化 header） |
| Content-ID：同一 part 两个 `Content-ID` header | **被接受**（P2-02，只取 `Header.Get` 首值） |
| `0xC9`/`0xD1` + 已知非 completion（`PDU_RES_MOD_CFM`/`PDU_RES_NTY`） | 接受为 `nsmf.update-sm-context`（与 §4.1 规则 1/3 及固定正例一致；见 §6） |
| `0xD4` + 已知非 completion | `REJECT_UNSUPPORTED_CONTINUATION_N2`（正确） |
| N2-only 已知非 completion（无 N1、`PDU_RES_MOD_CFM`） | **`REJECT_MISSING_DISCRIMINATOR`**；e2e HTTP 400 `MISSING_DISCRIMINATOR`（P1-01；设计要求 `REJECT_N2_TYPE_UNSUPPORTED`） |
| free/unknown N2（`PDU_RES_FUTURE_RSP`）、N2 part 缺 type、`0xC9`+free string | 均 → `REJECT_N2_TYPE_UNSUPPORTED`（正确） |
| `0xC9`/`0xD1` + 三类 completion；`0xD4` + 三类 completion | 前者 `REJECT_CONFLICT_NEW_CONTINUATION`；后者一个 continuation Event + 两 descriptor（正确） |
| N2-only completion + nil classifier | continuation 发布（正确；N2-only 不需要 N1 classifier） |
| `n1MessageType=0xCC` + free N2 | `REJECT_N2_TYPE_UNSUPPORTED`（P2-05：§4.2.7 第 4 步同时命中 N1/N2，文本先列 N1） |
| continuation 零/单/多/错 slot descriptor | 零 → `CONTINUATION_ARTIFACT_MISSING`；数量/类型不对应 → `CONTINUATION_ARTIFACT_MISMATCH`；continuation 的 `n1.response` slot → `CONTINUATION_ARTIFACT_MISMATCH`（与 §4.2.5「slot 错配」一致） |
| `request.n2SmInfoType` 与 `discriminator.n2SmInfoType` 不等（直接调用 `ValidateParts`） | **被接受**（P2-03；§4.2.4 要求「不等即拒绝」；normalize 构造路径不会产生该形态） |
| 身份嵌套：wrapper/discriminator/descriptor 的 map/array 深层 `runId`/`skillId`/`artifactRef`/`correlationId` | 均 → `REJECT_HOST_IDENTITY_LEAK`；`request` 内 peer 字段保留、不按身份拒绝（正确） |
| ack：顶层身份 → strict decode 拒绝；`error.details` 嵌套身份 → `Ack.Validate` 拒绝 | 全部 7 个 forbidden key 通过 |
| delivery.result：正常回显 `deliveryId`；嵌套 `artifactRef` → 拒绝；空 `deliveryId` | 前两者正确；空 `deliveryId` 时仍发送 `{"deliveryId":""}`（P2-04） |
| Schema open/closed：Create 禁 disc/smContextRef、Update 禁 disc.n2SmInfoType/缺 ref、Continuation 空/0xC9/非 completion/未知 disc key/ wrapper extra、`request` 开放、response array 拒绝 | 全部符合（PASS） |
| JSON request 非 object（`[]`/`"x"`/`1`/`null`） | 数组/字符串/数字 → `REJECT_MULTIPART_INVALID`；`null`+未引用 part → `REJECT_CONTENT_ID_MISMATCH`（观察项，不单独计 P） |
| 缺/错 `operationId`、缺 `smContextRef`、`discriminator:null` | `REJECT_UNKNOWN_ENVELOPE_FIELD`（无更细标签；仅防御性边界，peer 不可达，观察项） |

## 5. Findings

### P0

无。

### P1

**P1-01 N2-only 已知非 completion 被标成 `REJECT_MISSING_DISCRIMINATOR`，设计要求 `REJECT_N2_TYPE_UNSUPPORTED`；固定 fixture 覆盖不完整。**

- 位置：`internal/event/mapping.go:181-209`（`input.N1 == nil` 且 `!continuationN2` 时直接返回 `CodeMissingDiscriminator`）；`internal/contract/contract.go:120-132`（`CodeMissingDiscriminator` → MISSING）。
- 设计依据：F06 v0.3.18 §4.2.3 第 4 条——“固定 enum 内其余已知值……**没有 `0xC9`/`0xD1` 新操作分类**或与其他 N1 组合时使用 `REJECT_N2_TYPE_UNSUPPORTED`”；§4.2.7 第 4 步（已知非 completion 不满足 `0xD4` continuation 条件 → `REJECT_N2_TYPE_UNSUPPORTED`）明确先于第 6 步（Update 无任何可分类 N1/N2 → MISSING）。N2-only `PDU_RES_MOD_CFM` 正是「没有 `0xC9`/`0xD1`」且无 `0xD4`。
- 复现（独立 probe，合同层 + 真实 ingress 都验证）：

```text
request.json = {"n2SmInfo":{"contentId":"n2SmInfo"},"n2SmInfoType":"PDU_RES_MOD_CFM"}
parts       = n2SmInfo.bin (application/vnd.3gpp.ngap)
→ contract label = REJECT_MISSING_DISCRIMINATOR   (期望 REJECT_N2_TYPE_UNSUPPORTED)
→ e2e HTTP 400 body {"code":"MISSING_DISCRIMINATOR", ...}
```

- 影响：仍然 fail-closed、不会误发 Event；但冻结的 12 标签契约对可达输入给出了错误类别，`expected.reject.json` 语义不稳定。
- 测试缺口：`internal/event/mapping_test.go:298-311` 的 `TestAC00904CreateWithoutBinaryIsValidAndUpdateNeedsDiscriminator` 使用完全相同的 N2-only `PDU_RES_MOD_REQ` 输入，却只断言 `err != nil`，未断言 `Code`/label；`negative-unknown-n2-type/request.json` 只用了 free string `PDU_RES_FUTURE_RSP`，因此 F06 §4.2.6 该行要求的「已知非 completion 且无 `0xD4`」组合没有被固定矩阵断言。
- 建议：在 `input.N1 == nil && input.N2Type != "" && !continuationN2` 分支返回映射到 `REJECT_N2_TYPE_UNSUPPORTED` 的稳定 code（新增 `CodeN2TypeUnsupported`，或复用 `CodeN2TypeUnknown` 并写清 detail）；在 `TestAC01702LabelPrecedence` 或新的非 fixture 测试中加该组合的 label 断言（保持固定 27 case 目录不变）。

### P2

1. **P2-01 JSON `contentId` 被与 header 同规则归一化，接受 `"<n1SmMsg>"`/`" n1SmMsg "`。**
   - 位置：`internal/sbi/request.go:296`（`contentIDReference` 调用 `normalizeContentID(reference.ContentID)`）与 `:315-325`。
   - 设计依据：F06 §4.2.6 只允许 **multipart `Content-ID` header** 去掉恰好一对尖括号/可选空白；「归一化后的 token 与 JSON `contentId` 必须**逐字符相等**，大小写不折叠、不做 percent/URL 解码、不补/删字符」。
   - 复现：header `<n1SmMsg>` + JSON `{"n1SmMsg":{"contentId":"<n1SmMsg>"}}` → 接受（label 空）；JSON `" n1SmMsg "` 亦接受。
   - 影响：无跨 part 误绑定（仍解析到同一 token），但违反 fail-closed 的逐字符规则；建议 JSON 侧保持原 token，仅比较「归一化 header token == 原 JSON token」，并补负例。
2. **P2-02 同一 part 多个 `Content-ID` header 被静默接受。**
   - 位置：`internal/sbi/request.go:179`（`part.Header.Get("Content-ID")` 只取首值）。
   - 复现：`Content-Id: <n1SmMsg>` + `Content-Id: <other>` → 接受（label 空）。
   - 设计依据：F06 §4.2.6「重复 Content-ID 均按 §4.2.7 fail-closed」；§4.2.7 第 1 步「非法 multipart header」→ `REJECT_MULTIPART_INVALID`（若按重复 token 语义则 `REJECT_CONTENT_ID_MISMATCH`，需设计选定一个；建议 header 畸形走 MULTIPART_INVALID）。
   - 建议：`Header.Values("Content-ID")` 长度 > 1 时拒绝，并加探针/单测。
3. **P2-03 `request.n2SmInfoType` 与 `discriminator.n2SmInfoType` 的相等性未在合同边界强制。**
   - 位置：`internal/event/mapping.go:284-330`（`ValidateContinuationArtifacts` 只看 discriminator 与 parts，不读 `request.n2SmInfoType`）。
   - 设计依据：F06 §4.2.4「`request.n2SmInfoType` 与 `discriminator.n2SmInfoType` 同时存在时必须相等；不等即拒绝」。
   - 复现：`contract.ValidateParts(continuation, payload{request.n2SmInfoType=PDU_RES_SETUP_RSP, discriminator.n2SmInfoType=PDU_RES_REL_RSP}, [n2.confirmation])` → `err=nil`。
   - 可达性：当前 `Normalize` 用同一个 `input.N2Type` 构造两侧，正常 ingress 不会产生不一致；这是防御性边界缺口（Host/未来调用方）。建议在 `ValidateContinuationArtifacts`/`ValidateParts` 补相等检查，冲突映射 `REJECT_CONFLICT_NEW_CONTINUATION`（§4.2.7 标签表明确此项），并加单测。
4. **P2-04 `delivery.dispatch` 缺 `deliveryId` 时仍发布 `delivery.result` 且 `deliveryId` 为空。**
   - 位置：`internal/plugin/handlers.go:46-48,104-121`。`validateDispatch` 返回 `DELIVERY_ID_MISSING` 后 `sendResult(..., "", ...)`；`ResultPayload.Validate()` 因空 `deliveryId` 失败，但 fallback 仍用同一个空 `deliveryId` 构造 payload，且未再 validate，最终发送。
   - 复现（e2e probe）：dispatch `deliveryId:""` → `delivery.result` `{"deliveryId":"","disposition":"failed","error":{"code":"DELIVERY_RESULT_IDENTITY_REJECTED",...}}`。
   - 设计依据：F06 §4.2.2「`delivery.result` 必须回显 Host 提供的 `deliveryId`」；空值无法构成回显，且 fallback code 描述的是身份泄漏而非缺 ID，具有误导性。
   - 建议：把空 `deliveryId` 视为 dispatch 协议违规（不发布 `delivery.result`，或发明确的协议错误）；fallback 构造后重新 `Validate`，并保留真实失败 code。
5. **P2-05 第 4 步内 N1/N2 优先级未明确，实现先查 N2 类型再调 N1 classifier。**
   - 位置：`internal/event/mapping.go:159-177`（N2 类型/part 检查在 classifier 之前）。
   - 复现：N1 `0xCC`（unsupported）+ N2 `PDU_RES_FUTURE_RSP` → `REJECT_N2_TYPE_UNSUPPORTED`，而 F06 §4.2.7 第 4 步句子先列 N1。
   - 影响：两个标签同属第 4 步，设计未规定步内次序；属设计文本歧义/测试缺口，不是明显违规。建议 Next 明确「第 4 步内先 N1 后 N2」或明确「part/type 完整性先于分类」，并补对应负例。
6. **P2-06（设计 authority erratum，不是本 PR 代码缺陷）`0xC9`/`0xD1` + 已知非 completion N2 的 F06 文本自相矛盾。**
   - 详见 §6；建议 Next 修订 §4.2.6 `negative-unknown-n2-type` 行或 §4.2.7 第 4 步措辞，使「接受为新 Update」成为唯一读法（或反向修订 §4.1/固定正例）。本 PR 采用前者，代码与 §4.1/§4.2.4/固定正例一致。

### 观察项（不单独计 P）

- JSON data part 为 `null` 且存在未引用 binary part 时，`resolveReferences` 先报 `SBI_CONTENT_ID_UNREFERENCED`，得 `REJECT_CONTENT_ID_MISMATCH`；无 binary part 时才落到 `REQUEST_INVALID`→`REJECT_MULTIPART_INVALID`。`null` 不是 `SmContextUpdateData` object，标签不一致，建议统一为第 1 步。
- 缺/错 `operationId`、缺 `smContextRef`、`discriminator:null` 被映射到 `REJECT_UNKNOWN_ENVELOPE_FIELD`（「未知 key」并非严格语义）；这些只能由内部注入触发，peer 不可达，属防御性边界，不阻断。
- fixture 矩阵的 `expected.event.json` 不含 `stagingPath`（设计允许动态字段不写死）；fixture 层未直接断言 staging 路径，e2e `TestAC00901` 有相对路径/读取断言；证据文件「tests assert their format and relative staging root separately」略强于 fixture 层实际覆盖，建议措辞收窄或补 fixture 级路径断言。

## 6. 设计歧义裁决：F06 §4.2.3 vs §4.2.7 的 known non-completion N2

**结论：作者采用的读法（`0xC9`/`0xD1` + 已知非 completion N2 = 有效新 `nsmf.update-sm-context`；`0xD4` + 已知非 completion = `REJECT_UNSUPPORTED_CONTINUATION_N2`；N2-only/无新操作分类 = `REJECT_N2_TYPE_UNSUPPORTED`）是与 F06 整体语义一致的那一种；§4.2.6 的 negative fixture 行与 §4.2.7 第 4 步措辞过宽，应作为 Next 设计 erratum 修订。**

理由（按权威层级）：

1. **§4.1 是语义权威，§4.2 明确「不改变本节语义」**（F06 §4.1 末尾：「§4.2 不改变本节语义，只使 AC-017-02 可据此实现和验收」）。§4.1 规则 1：N1 `0xC9`/`0xD1` 且**无 continuation-only discriminator** 时 Event type 为 `nsmf.update-sm-context`；规则 3 的拒绝集合是「新操作 + continuation discriminator 同现」「必需的分类信息缺失、未知、与 Content-ID/part 不匹配」。已知非 completion 既不是 continuation-only discriminator，也不是 unknown；因此 `0xC9`+`PDU_RES_MOD_CFM` 不落入 §4.1 的任何拒绝条件。
2. **§4.2.4 的冲突表只列三类 completion**：`0xC9`/`0xD1` + N2 completion → 拒绝；已知非 completion 明确「不是 completion」（§4.2.3），不在该表内。
3. **§4.2.3 第 4 条是组合规则的具体枚举**：它只给出两个拒绝分支（`0xD4` 组合；「没有 `0xC9`/`0xD1` 新操作分类」或与其他 N1 组合）；`0xC9`/`0xD1` 新操作组合被留作有效，正好覆盖固定正例。
4. **固定正例 `update-modify-0xc9-n1-n2` 反证严格读法不可实现**：§4.2.6 要求该正例「新 Modify，`n1MessageType=0xC9`，可选 `n2.request` 同时存在」；§4.2.3 又要求「Update 携带 N2 part 必须同时携带 `n2SmInfoType`」。N2 类型只能是：三类 completion（与 `0xC9` 冲突，§4.2.4 拒绝）、已知非 completion、或 unknown（拒绝）。若严格读法拒绝「已知非 completion + `0xC9`」，则固定正例无任何合法 N2 类型可选，§4.2.6 自相矛盾。接受读法是唯一同时满足 §4.1、§4.2.3、§4.2.4、§4.2.6 正例的读法。
5. **冲突文本来自 §4.2.6 的 negative 行**（「已知非 completion 但与 `0xC9`/`0xD1` 组合/无 `0xD4` → `REJECT_N2_TYPE_UNSUPPORTED`」）**与 §4.2.7 第 4 步**（「已知非 completion 但不满足 `0xD4` continuation 条件」）。这两处若按字面覆盖 `0xC9`/`0xD1` 组合，就会与 §4.1 规则 1/3、§4.2.4 冲突表、§4.2.6 正例同时冲突。按「§4.2 不改变 §4.1 语义」的明文，应把第 4 步理解为只承载 §4.2.3 的两个拒绝分支，而不是新增第三类拒绝。
6. **标签表也不支持严格读法**：§4.2.7 的 `REJECT_N2_TYPE_UNSUPPORTED` 行写「N2 类型未知、缺失、自由字符串或**不在三类 completion/本 profile 已知分类集合**」；已知非 completion 在「本 profile 已知分类集合」中，按该行不触发 N2_TYPE_UNSUPPORTED（与第 4 步的宽措辞又不一致）。这进一步说明该行/该步是 taxonomy 文本而非分类语义。

**必须同时承认的残余矛盾**：§4.2.6 `negative-unknown-n2-type` 行与 §4.2.7 第 4 步的字面文本仍与上述结论冲突。本 PR 无法通过改代码同时满足两处；必须由 Next 修订一处（建议改 §4.2.6 negative 行去掉「与 `0xC9`/`0xD1` 组合」，并把第 4 步限定为「无 `0xC9`/`0xD1` 新操作分类或与其他 N1 组合」），否则 AC-017-02 的「唯一标签」在文档层不成立。该 erratum 不是本 PR 的代码缺陷（P2-06），但在 AC-017-02 转 PASS 前必须闭合。

## 7. 状态与边界

| 项 | 状态 |
|---|---|
| AC-017-02 | **NOT PASS / NOT_RUN**（本 PR 为 candidate implementation；本轮独立评审仍不构成目标/Next 验收） |
| SR-017 | **DRAFT**；不因本 PR 或本评论转 READY |
| Package Release / SemVer | 未声明；`0.1.0` 仅为 candidate manifest value |
| 生产 T0 5GSM classifier | **BLOCKED_EXTERNAL_INPUT**（ca-client-tools#44 未发布） |
| Continuation Ext1 | NOT_RUN；当前 profile fail-closed（`REJECT_N2_EXT1_UNSUPPORTED`） |
| 真实 OpenAMSM/Next Host E2E | NOT_RUN（SR-011 / SR-010）；本 PR 的 module tests 不等价 |
| 合并/ready | 未合并、未标 ready；本评论不修改既有评论/PR body |

## 8. Verdict

**NEEDS_REVISION**（0 P0 / **1 P1** / 6 P2）

- P1-01 是可达输入的稳定拒绝标签错误，且固定 `negative-unknown-n2-type` 行要求的「已知非 completion 且无 `0xD4`」组合未被断言；在本 PR 的核心交付物（F06 §4.2 fail-closed 标签矩阵）上属于阻断项。修复很小（一个分支 + 一个测试断言），但需在 ready 前完成。
- 其余结构/契约项（四键 payload、Create/Update/Continuation 形状、双路单 Event、27 fixture、身份边界、ack/delivery 回显、Schema 开闭、固定路径、candidate 版本）均 PASS；P2 项不单独阻断，但建议同批处理或登记。
- 设计歧义按 §6 裁定为作者读法一致；Next 需一处 erratum（P2-06），不构成本 PR 的代码阻断。

## 9. Follow-ups

1. 修 P1-01，并补 N2-only known non-completion 的 label 断言（避免只断言 `err != nil`）。
2. P2-01～P2-04 同批修复/补测；P2-05/P2-06 回 Next 设计修订并留痕。
3. AC-017-02 转 PASS 前，Next 必须解决 §4.2.6/§4.2.7 与 §4.1/§4.2.4/固定正例的 known non-completion 文本矛盾。
4. 合并后按 SR-009 回填 module 证据；生产 classifier、Ext1 continuation、Next Host 与真实 E2E 仍 BLOCKED/NOT_RUN。
5. 本轮结论只覆盖 Head `5f9cbb7e7ce5e0e393d9b49854980cb4b8884f4e`；不表示 AC-017-02 PASS、SR-017 READY、目标仓实施/测试 PASS 或正式 Release。

## Comment

- databaseId: `7257949572`
- URL: https://github.com/odango-chan/ca-openamsm-plugin/pull/4#issuecomment-7257949572
- Author: `odango-chan`；createdAt `2026-11-29T15:15:47Z`；GraphQL 回读时 PR #4 仅此 1 条 comment，未编辑既有评论或 PR body。