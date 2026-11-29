# PR #4 Round 3 独立评审 — 同步增量（APPROVE_FOR_READY，0 P0 / 0 P1 / 2 P2）

**固定快照：** Base `main@b09fe12e50b19c5b8235b4d89fd8ed7816aeeb3d`（PR #3 已合并，已确认是 Head 祖先）；Head `66280bf960ac4cbf6b641b9d8ed580809157265e`（与 PR #4 `headRefOid` 一致）。Worktree `/private/tmp/ca-plugin-pr4-r3`，branch `review/pr4-r3`，fresh context，未参与代码编写，未修改产品代码/测试。PR 的 `baseRefName` 是 stacked 分支 `feature/issue-2-sr-009-openamsm-plugin`（tip `36972e8`）；`git diff 36972e8..b09fe12` 为空，故有效 Base 内容即 `b09fe12`。

**设计依据（沿用 Round 2，未变）：** Next `main` `432008ce8ca992ce7246407617a2bcafad9930c1`；SR-017 v0.2.28 §11；F06 v0.3.18 §4.1/§4.2；Issue #103；固定 OpenAPI `env-openamsm@dc83ccbf…` / TS29502 `3572be…` / TS29571 `e09e9bb4…`。

**环境：** macOS darwin/arm64，Go `go1.26.1`（模块 `go 1.26.0`）；任务文本写 1.26.2，patch 差异，不影响结论。

## 1. 同步增量范围

- 增量提交：`af98cfa`（Merge `origin/main`，父提交恰为 `7593f5c` + `b09fe12`，无全局 `-X ours/theirs`）与 `66280bf`（docs-only）。
- `7593f5c..66280bf`：18 files，+464/−148；`b09fe12..66280bf`（PR #4 全量）：127 files，+2971/−189。
- `testdata/fixtures/event-contract/v1/`、`schemas/`、`plugin.yaml`、`internal/contract/` 相对 `7593f5c` 全部未变（fixture 27 目录 / 100 files 原样）。
- 全树无冲突标记；`git diff --check` 干净；`git status --short` 在写 artifact 前为空。

## 2. 测试 / CI（本机实测）

- `go test ./... -count=1 -v` → **PASS**：**114** top-level，**206** cases（含 subtest），0 fail / 0 skip；8 个包有测试（contract/delivery/event/ipc/manifest/plugin/sbi/staging），4 个无测试文件（cmd/identity/slot/testsupport）。与 evidence 的 114/206 完全一致。
- `go test ./... -count=1 -race` → **PASS**。
- `go vet ./...` → PASS；`gofmt -l .` → 空；`git diff --check` → 干净。
- AC-017-02 定向 `go test ./internal/contract/... ./internal/plugin/... -run AC01702 -count=1` → **12 top-level / 46 cases PASS**（contract 8 + plugin 4）。
- PR #3 P1 定向实测 PASS：`TestAC00905AckNestedDetailsFailClosed`（accepted-object / rejected-array / duplicate-attached-deep）、`TestAC00905MissingDeliveryIDFailsClosed`、`TestAC00905AckNestedErrorDetailsRejected`（含 malformed JSON fail-closed）、`TestAC00905MissingDeliveryIDFailsBeforeAnyResult`、`TestAC00905SecondDispatchAfterDeliveryFails`。
- 快照计数复测（用于核对 evidence）：`7593f5c` = **109 / 191**；`f9b4227` = **93 / 139**；合并树 = **114 / 206**。全部 0 fail/0 skip。
- 构建：生产 `go build -trimpath ./cmd/openamsm-plugin` OK；生产二进制 `--test-only-classifier-double` → exit 2 且提示需 `-tags testonlyclassifier`；`-tags testonlyclassifier` 构建 OK 且启用 test double。
- CI：`gh pr view 4` Head = `66280bf…`；4 个 check 全 **SUCCESS**（run `46283631385` PR / `46283636713` push，ubuntu-latest × windows-latest × 2 runs），无 FAILURE/CANCELLED/PENDING。

## 3. 同步完整性（重点：两侧无丢失）

### 3.1 单一 Host 身份扫描器

- 唯一封闭键表在 `internal/identity.ForbiddenKeys`（7 键）；`identity.Find` 为显式栈递归，对象键**排序后**先查本层再下钻，数组逐项下钻，仍不会因深嵌套耗尽 goroutine 栈。
- `delivery.ValidateNoHostIdentity` 统一委托 `identity.Find`，保留 PR #3 的严格 JSON 解码、`UseNumber`、尾随数据 fail-closed；`Ack.Validate` / `SafeError.Validate` / `ResultPayload.Validate` / contract 的 fixture 边界共用该路径。
- PR #3 的重复实现 `HostIdentityKeys` / `findHostIdentity` / `isHostIdentityKey` 已删除（全仓 grep 仅剩 identity 一处键表与扫描实现）；未发现被放宽的键、被跳过的深度或新白名单。
- `delivery.result` 的唯一例外仍只在顶层 `deliveryId`：`ResultPayload` 只含 `deliveryId`/`disposition`/`statusCode`/`error`，空 `deliveryId` 永不发布，`error.details` 仍递归扫描。排序化让 PR #3 单测期望的确定性键（`responseObligationId`）稳定成立。

### 3.2 单一 ACK 校验路径

- `handleAck` → `Ack.Validate`（eventId → disposition → `SafeError.Validate` 的递归 details）→ 由 `handleAck` 映射回 PR #3 传输码：`ACK_ERROR_DETAILS_HOST_IDENTITY` / `ACK_EVENT_ID_MISSING` / `ACK_DISPOSITION_INVALID` / `ACK_ERROR_DETAILS_INVALID`；顶层身份仍由严格解码拒绝。P1 的 fail-closed（exit 2、不投递 ACK、无 `delivery.result`）保持。
- 缺 `deliveryId` 的 dispatch 在 `handleDispatch` 最前作为 `DELIVERY_ID_MISSING` 协议违规 exit 2，绝不发出空 ID result；`validateDispatch` 不再重复该分支，但仍覆盖 obligation/channel/eventType/status/body/artifact。
- PR #4 的 `resultPayloadForPublication` 防御链保留：首轮 exact，仅剥离不安全的 `error.details` 并保留真实 code/message/retryable，二次 validate；正常回显路径不变。
- PR #3 带入 main 的 `tools` 扩展拒绝（`MANIFEST_EXTENSION_UNKNOWN`）与 test-only 构建门保留；PR #4 从未修改 `internal/manifest/manifest.go` 或 `cmd/`，故不存在“合并覆盖 PR #4 改动”的情况。

### 3.3 AC01702 契约层与 PR #3 测试

- `internal/contract/` 整包相对 `7593f5c` 未变；12 个 AC01702 top-level 全在；27 固定 fixture（11 正/16 负、100 files）与每例单标签矩阵原样通过。
- 函数集合对比：Head 相对 `b09fe12` 未删除任何 PR #3 P1/P2 回归测试；唯一消失的 PR #3 测试是 `TestAC00904RejectMissingN1`，它先于本次合并被 PR #4 commit `625430f` 以新语义取代（Create 无二进制合法），见 P2-07。
- main 侧三个改名（`TestAC00904RequestPreservedByteIdentical` → `…ForCompactFixture`、`TestAC00905ClaimTripleBinding` → `…ClaimChannelAndEventTypeBinding`、`TestAC00905WrongObligationSecondDispatchFails` → `…SecondDispatchAfterDeliveryFails`）均保留在合并树；对应行为断言（语义保真/HTML 转义、channel+eventType、consumed channel）通过。

### 3.4 Evidence / docs 计数与 pin

- `AC-017-02-verification.md`：114/206、8+4 包、7593f5c 109/191 均与实测一致；27 fixture / 100 files 准确；AC01702 12/46 准确。
- `AC-009-verification.md`：93/139/0（f9b4227）复测逐项吻合（AC-009-01 11/24、02 26/26、03 6/6、04 18/37 + OAP-01 9/9、05 21/35、06 2/2）；7+3 包正确；pin 指向 `f9b4227`，并明确“PR #3 快照不被改写”；未发现正式 Release/READY/E2E 声明。
- README/acceptance/architecture/implementation 均以 `b09fe12` 为 merged main pin，candidate `0.1.0`、AC-017-02 NOT PASS、SR-017 DRAFT 表述一致。

## 4. 独立探针（在 `git archive HEAD` 的 /tmp 副本中新增临时测试，未触碰产品 worktree）

| 探针 | 结果 |
|---|---|
| 7 个 Host 键逐一嵌入 `ingress.ack.error.details` 的 object→array→object 深层 | 全部 exit 2、stderr `ACK_ERROR_DETAILS_HOST_IDENTITY`、无 `delivery.result`、HTTP 流中止 |
| 安全嵌套 details（无身份键） | ACK 被接受，后续 dispatch 正常 200 delivered（未过度拒绝） |
| dispatch 完全省略 `deliveryId` 字段 | exit 2、`DELIVERY_ID_MISSING`、无 `delivery.result` |
| N2-only 的 3 个已知非 completion（`PDU_RES_MOD_CFM` / `PDU_RES_NTY` / `PDU_RES_MOD_IND`） | 全部 `REJECT_N2_TYPE_UNSUPPORTED`；空 Update 仍 `REJECT_MISSING_DISCRIMINATOR` |
| `0xC9` + 3 个已知非 completion | 均成功生成 `nsmf.update-sm-context`；discriminator 仅 `n1MessageType=0xC9`；`request.n2SmInfoType` 保留；slot `n1.request`/`n2.request`；`ValidateParts` PASS |
| `0xD4` + 3 个已知非 completion | 全部 `REJECT_UNSUPPORTED_CONTINUATION_N2` |
| 双路 `0xD4` + `PDU_RES_REL_RSP` | 仅 1 个 continuation Event、2 个 descriptor、300ms 内无第二个 Event；payload 无 7 个身份键；dispatch 后 204 |

## 5. Findings

### P0
无。

### P1
无。

### P2-07（非阻断，docs 表述过宽）：`AC-017-02-verification.md` §3.2 声称 “No PR #3 or PR #4 test was removed”

该句与树事实不符：PR #3 的 `TestAC00904RejectMissingN1` 存在于 `b09fe12`/`f9b4227`，在 Head 不存在（由 PR #4 `625430f` 以 `TestAC00904CreateWithoutBinaryIsValidAndUpdateNeedsDiscriminator` 取代）。另外该句只列了一个 main 侧改名，实际合并树相对 `7593f5c` 有三个改名（见 §3.3）。不阻断：这是 F06 §4.2.5 “Create 无二进制合法”的已批准语义变更，`AC-009-verification.md` 的 P2-01 行与 `docs/implementation.md` §8 已明确记录该取代；无覆盖损失。建议改为“无测试被删除且无记录；main 侧改名全部保留”并列出三个改名。

### P2-08（非阻断，观察）：统一 ACK 路径改变了多重违规时的传输码优先级

PR #3 先查 `error.details`，因此“缺 eventId + 嵌套身份”或“非法 disposition + 嵌套身份”会报 `ACK_ERROR_DETAILS_HOST_IDENTITY`；合并后 `Ack.Validate` 先报 `ACK_EVENT_ID_MISSING` / `ACK_DISPOSITION_INVALID`。两者都 exit 2、不投递 ACK、不产生 result，且现有冻结契约未规定优先级，故不阻断；建议补一个 combined-violation 测试或在 implementation 记录该优先级。

## 6. 边界 / 状态（未变化）

- AC-017-02 仍 **NOT PASS**（独立评审 + 实际 Next/目标验收未完成）。
- SR-017 仍 **DRAFT**；`metadata.version: 0.1.0` 仅 candidate，非正式 Package Release。
- 生产 T0 classifier **BLOCKED_EXTERNAL_INPUT**；continuation Ext1 **NOT_RUN**（fail-closed）；真实 Next/OpenAMSM E2E **NOT_RUN**；Host 三向 obligation/channel/delivery 权威 **NOT_RUN**。
- 未修改产品代码/测试，未合并，未标 ready，未编辑既有评论或 PR body。

**Verdict：APPROVE_FOR_READY**（Round 3 同步增量：0 P0 / 0 P1；2 个非阻断 P2）。

**Artifact：** `reviews/PR-4/round-3-66280bf.md`（commit `70283c5…`；本评论 databaseId `7258943705`，URL <https://github.com/odango-chan/ca-openamsm-plugin/pull/4#issuecomment-7258943705>，回读后追加）。
