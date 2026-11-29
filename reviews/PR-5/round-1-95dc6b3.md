# PR #5 Round 1 独立评审 — stacked 追平（APPROVE_FOR_READY，0 P0 / 0 P1 / 2 P2）

**固定快照：** Base `main@b09fe12e50b19c5b8235b4d89fd8ed7816aeeb3d`（PR #3 merge，已确认是 Head 祖先）；Head `95dc6b311cf6997341ab255d215e0f766beeacec`（`gh pr view 5` 的 `headRefOid` 一致，完整 40 位）。Worktree `/private/tmp/ca-plugin-pr5`，branch `review/pr5-r1`（起点 = `95dc6b3`），fresh context；未参与 PR #4/#5 代码编写，未修改产品代码、测试、Schema、fixture 或 PR body。

**PR 语义：** stacked catch-up——把已在 PR #4 批准的 SR-017 F06 §4.2 contract layer（approved tree `66280bf`）搬到 `main`。因此本轮唯一实质问题是**等价性**：`main..head` 是否恰好等于已批准内容，且没有夹带未评审代码。

**环境：** macOS darwin/arm64，Go `go1.26.1`（模块 `go 1.26.0`；任务文本写 1.26.2，patch 差异，不影响结论）；CI `go-version-file: go.mod`。

## 1. 核心结论：Head 树与已批准树逐字节相同

这是本轮最强、也最直接的证据——不是“内容等价”，而是**同一棵树**：

```text
$ git rev-parse 66280bf^{tree} 95dc6b3^{tree}
2414191394bbca65b427d6dbb07701de558b79a0
2414191394bbca65b427d6dbb07701de558b79a0

$ git diff --stat 66280bf 95dc6b3
（空输出，exit 0）                      # merge 未引入任何内容

$ git diff b09fe12 95dc6b3 | git patch-id --stable
7512469f28f2358408036c7effce541b63183402
$ git diff b09fe12 66280bf | git patch-id --stable
7512469f28f2358408036c7effce541b63183402

$ diff <(git diff b09fe12 95dc6b3) <(git diff b09fe12 66280bf)
IDENTICAL                              # 两条 patch 流逐字节相同
```

即 `main..95dc6b3` 的 patch 与 `main..66280bf`（PR #4 Round 3 批准树）**完全相同**。任何“新增未评审代码”都会改变 Head tree hash 或 patch-id，二者均未改变。

**提交拓扑：** `95dc6b3` 是 merge，父提交为 `36972e8`（PR #3 分支 tip，早已由 `b09fe12` 合入 main）+ `66280bf`（PR #4 批准树）。`b09fe12..95dc6b3` 共 9 个提交，全部属于已评审的 PR #4 链：`7593f5c`、`5f9cbb7`、`7fbbb05`、`136b037`、`04f6aa4`、`7ddd3cc`、`8313439`、`625430f`、`af98cfa`（merge main）+ `66280bf`（docs-only）+ 本 merge。无新作者提交、无额外 fixup。全树无冲突标记（`git grep '^(<<<<<<<|=======|>>>>>>>)'` 为空）。

## 2. 变更范围与 PR #4 批准 delta 的对应

- `git diff --stat b09fe12..95dc6b3` → **127 files, +2971/−189**，与 Round 3 对 `b09fe12..66280bf` 记录的 127 / +2971 / −189 完全一致。
- 文件集合检查（排序后 `comm`）：
  - **PR #5 变更文件不包含任何 PR #4 批准 delta 之外的文件**（差集为空）。产品面文件仅：`.gitattributes`、`go.mod`/`go.sum`、`internal/{contract,delivery,event,identity,manifest,plugin,sbi}`、`plugin.yaml`、4 个 `schemas/*.json`、27 个 `testdata/fixtures/event-contract/v1/` 目录（100 files）。
  - PR #4 delta（`4232b20..66280bf`，133 files）中有 6 个文件不出现在 `main..head` diff 中：`cmd/openamsm-plugin/classifier_gate_{default,testonly}.go`、`cmd/openamsm-plugin/main.go`、`internal/delivery/delivery_test.go`、`internal/manifest/manifest.go`、`internal/plugin/e2e_helpers_test.go`。逐 blob 校验这 6 个文件在 `b09fe12` 与 `66280bf` 中 **blob 完全相同**（PR #3 merge 已带入同一版本），故对 main 无净变化——不是丢失。
- 结论：`main..head` = 已批准 PR #4 contract layer 对 main 的净增量，**无额外产品变更**。

## 3. 测试 / 构建 / CI（本机实测）

- `go test ./... -count=1 -v` → **PASS**，exit 0：**114** top-level、**206** cases，`--- FAIL`/`--- SKIP` 均为 0。与 `docs/evidence/AC-017-02-verification.md` §3 记录的 merged-tree 114/206 一致（8 个包有测试，4 个无测试文件）。
- `go test ./... -count=1 -race` → **PASS**，8/8 包 ok，`DATA RACE` 计数 0。
- `go vet ./...` → 干净；`gofmt -l .` → 空；`git diff --check`（工作树与 `b09fe12..95dc6b3`）→ 干净。
- 构建：生产 `go build -trimpath ./cmd/openamsm-plugin` OK；`-tags testonlyclassifier` OK；生产二进制带 `--test-only-classifier-double` → **exit 2** 且提示需 `-tags testonlyclassifier`（test-only 门保持）。
- **AC-017-02 定向**：`go test ./internal/contract/... ./internal/plugin/... -run AC01702 -count=1 -v` → **12 top-level / 46 cases（含 34 subtest）PASS**，与 evidence §3 的 12/46 一致。
- **PR #3 P1 回归定向**（跨包）：`TestAC00905AckNestedDetailsFailClosed`（plugin）、`TestAC00905AckNestedErrorDetailsRejected`（delivery）、`TestAC00905MissingDeliveryIDFailsClosed`、`TestAC00905MissingDeliveryIDFailsBeforeAnyResult`、`TestAC00905SecondDispatchAfterDeliveryFails` → **全部 PASS**。代码路径未相对批准树变化：单一扫描器仍为 `internal/identity.ForbiddenKeys`（7 键）/`identity.Find`，`delivery.ValidateNoHostIdentity` 委托之，`Ack.Validate`/`SafeError.Validate`/`ResultPayload.Validate` 复用；`handleAck` 仍以 `ACK_ERROR_DETAILS_HOST_IDENTITY` / `ACK_EVENT_ID_MISSING` / `ACK_DISPOSITION_INVALID` exit 2 且不投递；`handleDispatch` 首查 `DELIVERY_ID_MISSING`（`internal/plugin/handlers.go:97`），空/缺 `deliveryId` 永不发布 `delivery.result`。
- Fixture：27 个目录 / 100 files（`95dc6b3` tree 计数），与 §4.2.6 固定矩阵一致。
- 测试函数集合（main→head）：仅移除 `TestAC00904RejectMissingN1`（PR #4 `625430f` 以“Create 无二进制合法”语义取代，属已批准变更，见 P2-07）；新增 23 个含全部 12 个 AC01702 与 delivery-result 系列。PR #3 的 P1/P2 回归测试没有因本次 stacked merge 丢失。
- **CI：** `gh pr view 5` Head = `95dc6b3…`，state `OPEN`、`isDraft=false`、`mergeable=MERGEABLE`；4 个 check **全 SUCCESS**（latest run `46285230153` ubuntu/windows，前次 run `46284364173` ubuntu/windows），无 FAILURE/CANCELLED/IN_PROGRESS。

## 4. 边界 / 状态（未变化）

- AC-017-02 仍 **NOT PASS**（independent review 与真实 Next/目标验收未完成）；SR-017 仍 **DRAFT**；`plugin.yaml` `metadata.version: 0.1.0` 仅为 candidate，非正式 Package Release。
- 生产 T0 classifier **BLOCKED_EXTERNAL_INPUT**；continuation Ext1 **NOT_RUN**（fail-closed）；真实 Next/OpenAMSM E2E 与 Host 三向 obligation/channel/delivery 权威 **NOT_RUN**。
- docs（README/acceptance/architecture/implementation/evidence）与批准树逐字节相同，未出现提升性表述。

## 5. Findings

### P0
无。

### P1
无。

### P2-07（carried from PR #4 Round 3，非阻断，docs 表述过宽）

`docs/evidence/AC-017-02-verification.md:118` 仍写 “No PR #3 or PR #4 test was removed”，与树事实不符：`TestAC00904RejectMissingN1` 在 `b09fe12` 存在、在 Head 不存在（被 `625430f` 以 `TestAC00904CreateWithoutBinaryIsValidAndUpdateNeedsDiscriminator` 取代）；同句还称“只改名一个”，实际合并树相对 PR #3 有三个改名。该文件与批准树逐字节相同，**非本 PR 引入**，且取代属 F06 §4.2.5 已批准语义、已被 AC-009 evidence 与 implementation §8 记录，无覆盖损失。建议下个 docs 提交改为“无测试被删除且均有记录；main 侧三个改名全部保留”。

### P2-08（carried from PR #4 Round 3，非阻断，观察）

统一 ACK 路径使多重违规的传输码优先级改变：PR #3 先报 `ACK_ERROR_DETAILS_HOST_IDENTITY`，合并后 `Ack.Validate` 先报 `ACK_EVENT_ID_MISSING` / `ACK_DISPOSITION_INVALID`。两者都 exit 2、不投递 ACK、无 `delivery.result`，冻结契约未规定优先级，故不阻断；建议补 combined-violation 测试或在 implementation 记录优先级。同样与批准树一致，非本 PR 引入。

## 6. 结论

PR #5 的 Head 树与 PR #4 已批准树**同一 tree hash**，`main..head` patch 与 `main..66280bf` 逐字节相同；无额外产品变更、无未评审代码、无 PR #3 P1 回归；本机全套测试/race/vet/gofmt/diff-check/双构建与 AC-017-02、P1 定向全通过；CI 4/4 SUCCESS。

**Verdict：APPROVE_FOR_READY**（0 P0 / 0 P1；2 个 carried 非阻断 P2）。

**Artifact：** `reviews/PR-5/round-1-95dc6b3.md`。
---

## 7. 评论回读记录

- 新 top-level 评论 databaseId **`7259110233`**，URL <https://github.com/odango-chan/ca-openamsm-plugin/pull/5#issuecomment-7259110233>，`created_at` = `2026-11-29T16:42:07Z`，`updated_at` 与之相同（未编辑既有评论或 PR body）。
- Artifact 首次提交 `16779d9d65858cc59ccc8e784cb5e283fc92dcc8`（branch `review/pr5-r1`，仅 `reviews/PR-5/round-1-95dc6b3.md` 一个文件；本段为回读后追加的第二提交）。
