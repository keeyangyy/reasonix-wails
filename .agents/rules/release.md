# 发布

详细手册：[docs/ops/RELEASING.md](../../docs/ops/RELEASING.md)；本文件只写执行要点和门禁。

## 原则

- 发版只能由用户明确发起；不擅自打 tag、发布 Release 或 dispatch 发版 workflow。
- 只发 Windows 桌面端（仅 amd64）。
- 发版前：目标 commit 是 `origin/main` 最新且该 commit 全量 CI 通过（flaky 重跑，不忽略）；发版提交只含发布材料。
- 先 draft 后公开：Release 先以 draft 创建，产物与签名齐全、验证通过后才公开。
- 已公开版本不替换资产、不移动 tag；tag 指错且已公开只能发下一 patch；draft 阶段失败按手册重跑修复。
- `wails-latest` 是可变更新锚点，永不作为 GitHub Latest Release。
- 签名失败默认阻断发布。
- 发完核对：产物齐全 + `wails-latest` 更新（只看附件下载不够）。

## 版本

- 正式：`vMAJOR.MINOR.PATCH`；预发布：`vMAJOR.MINOR.PATCH-beta.N`。
- 必须三段数字；四段会让 NSIS 版本无效。
- 版本号属于本仓库，与上游 1.x / 2.x 无关。

## 发版准备

1. 所有代码 PR 合入 `main`，main 的全量 CI 为绿。
2. 从 `main` 开 `release/vX.Y.Z`，只改 `CHANGELOG.md` 和 `release-notes/releases.json`。
3. 开 PR；它走文档档（快），全绿后合并。
4. 合并后 main push 触发全量；这个 commit 就是 tag 将要指向的对象。

## 流程

1. Actions → `Release`，输入 `X.Y.Z`（不带 `v`）和 notes。
2. 工作流并行做两件事：跑内存筛查（`memory` job），以及等待该 commit 的 CI 并校验 release commit 只改文档。
3. 两者都绿 → 创建 annotated tag → 创建 draft Release → dispatch `Build release Windows`。
4. 任一红 → 中止，**不产生 tag**，draft 也不公开。
5. `Build release Windows` 构建桌面端、安装器、CLI，签名、上传、写 `latest.json`、刷新 `wails-latest`。
6. 产物齐全后才发布；draft 不得提前公开。

直接 push tag 也能触发 `build-release-windows.yml`，但绕过“CI 必须绿”的门禁；除重发已有 tag 外不要用。

## 产物

- `Reasonix-windows-amd64-portable.exe`（便携、自更新）
- `Reasonix-windows-amd64-portable.exe.minisig`
- `Reasonix-windows-amd64-installer.exe`
- `reasonix-cli-windows-amd64.exe`
- `latest.json`
- `wails-latest` 锚点上的 `latest.json` / `versions.json`

## 发版说明

notes 必写，骨架：

```
<1~3 句面向用户的概览>

## 新增
## 变更
## 修复
## 其他（可选）
## 注意（可选）

---

## 变更总览（<上一版 tag> → <本版 tag>）
```

章节顺序固定，无内容省略；总览按时间正序、去掉 hash、过滤 `chore(release)` 与 merge 行。发完把远端 body 与本地 notes 逐字比对。

## 签名

- 更新器与更新清单用 Minisign，secrets：`MINISIGN_PRIVATE_KEY`、`MINISIGN_PASSWORD`。
- Authenticode 未配置；SmartScreen 首次运行会提示。

## 核对

- tag 指向目标提交；Release 非 draft；产物齐全；`wails-latest` 已含新版本。
- `gh release view <tag> -R keeyangyy/reasonix-wails --json isDraft,name,assets`。
- 只有下载附件成功，不能证明应用内更新已发布。

## 恢复

- draft 阶段失败：重派 `build-release-windows.yml`（同 tag 可重建/替换 draft 资产）。
- 已公开版本：不替换资产、不移动 tag；tag 指错且已公开只能发下一 patch。
- 已公开但 `wails-latest` 锚点未更新：dispatch `build-release-windows.yml`，传 `tag` 和 `anchor_only=true`。
- 完整恢复步骤见 [docs/ops/RELEASING.md](../../docs/ops/RELEASING.md)。
