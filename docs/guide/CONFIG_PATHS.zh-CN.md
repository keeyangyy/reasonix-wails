# 配置路径

从 **Reasonix v1.8.1** 开始，Reasonix 使用一个用户可见的全局目录存放配置和用户状态。CLI 与桌面端共用这个目录。

## Reasonix Home

| 平台 | Reasonix home |
| --- | --- |
| macOS | `~/.reasonix` |
| Linux | `~/.reasonix` |
| Windows | `%APPDATA%\reasonix` |

可以设置 `REASONIX_HOME` 覆盖 Reasonix home，主要用于测试、CI 或便携安装。普通用户通常不需要设置。

设置 `REASONIX_HOME` 后，运行时会变成完整自包含模式：配置、状态、缓存和数据都会位于该目录树下。
Legacy 迁移、OS home 约定目录扫描以及其他 fallback 路径都会跳过，避免从系统级正式安装带入或写回数据。

高级测试或便携安装可以设置 `REASONIX_STATE_HOME` 来移动 sessions、archive、memory 等运行状态。
它不会移动全局配置或 provider 凭据；这些仍然位于 `REASONIX_HOME` 下。如果旧版本曾把 provider key
写到 `REASONIX_STATE_HOME/.env`，Reasonix 会在 `<Reasonix home>/.env` 缺少对应 key 时非破坏性导入。

## Wails 自有数据根

本仓库是 Wails 线：与 Reasonix Studio 共用 `<Reasonix home>` 下的配置、凭据、规则、skills、plugins、hooks 与 MCP，以及 `<state root>` 下的共享记忆与主题，但会话及其衍生数据放在 `<state root>/wails/`，缓存索引放在 `<cache root>/wails/`，避免两条线的会话格式互读。

- 共用（`<Reasonix home>`）：`config.toml`、`.env`、`commands/`、`skills/`、`plugins/`、`settings.json`、`mcp-*`、`remote/`。
- 共用（`<state root>`）：`memory/`、`projects/<slug>/memory/`、`themes/`。
- `<state root>/wails/`：`sessions/`、`archive/`、`desktop-*.json`、`global/`、`stats/`、`logs/`、`heartbeat-tasks.json`、`weixin/`、`bot/`、`crash-fatal/`、`diagnostics/` 等 Wails 自有状态。全局工作区文件夹仍是 `<Reasonix home>/global-workspace`（保持其会话 slug 不变）；它的会话在 `<state root>/wails/projects/<slug>/sessions/`。
- `<cache root>/wails/`：`session-catalog/`、`history-search/`、`usage-catalog/`、`task-catalog/`、`environment/`、`mcp/`、`model-capabilities-*.json`、`updates/` 等 Wails 自有缓存。
- 跨进程锁 `workspace-leases/` 与 `repair-mutation-locks/` 固定在操作系统用户缓存目录的 `reasonix/` 下（不跟随 `REASONIX_CACHE_HOME`）；`worktrees/` 在 Windows 默认位于系统缓存目录的 `reasonix/worktrees`，在 macOS/Linux 默认位于状态根的 `worktrees/`（跟随状态目录覆盖）。它们不随 Wails 私有数据移动。

`<state root>` 默认等于 `<Reasonix home>`；只有设置 `REASONIX_STATE_HOME` 时才会不同。设置 `REASONIX_HOME` 隔离运行时，`wails` 子目录仍位于该隔离目录内。

### 从旧版升级的迁移步骤

旧版把 Wails 数据直接写在 `<state root>` 与 `<cache root>` 下。升级到目录隔离版本前，先退出 Wails（Studio 不必退出，不要移动 Studio 数据），然后：

1. 把 `<Reasonix home>` 与 `<state root>`（若不同）备份到单独的备份目录；只处理属于 Wails 的文件，不要整体搬走共享根。
2. 在 `<state root>/projects/<slug>/sessions/` 下识别 Wails 会话：`.events.jsonl` 首行 `schema_version: 2`，或 `.jsonl.meta` 含 `log_schema: 2` / `head_id` 的会话属于 Wails 线。未命中这些标记的会话不能直接判为 Studio：旧版 Wails 也写过 schema 1 日志，而 schema 1 的 metadata 没有 `head_id` / `log_schema`。请把 schema 1 或未标记的会话列为候选，与用户确认归属后再迁移；归属无法确定时留在原处等待确认，不要默认归为 Studio 数据。把每个已确认的 Wails 会话同一 stem 的全部文件/目录（`.jsonl`、`.jsonl.meta`、`.outputs/`、`.ckpt/` 等）移到 `<state root>/wails/projects/<slug>/sessions/`；确认属于 Studio 的会话保持原样；Wails 的全局会话移到 `<state root>/wails/sessions/`。同时复制（不要移动）已确认 Wails 会话的子代理记录：在 `<state root>/projects/<slug>/sessions/subagents/`（全局会话为 `<state root>/sessions/subagents/`）中，`*.meta.json` 的 `parentSession` 等于已确认父会话 ID 的记录属于该父会话，把对应 `<ref>.jsonl` 及其 sidecar 和 `.meta.json` 只复制到新会话目录的 `subagents/` 下；不要移动或复制其他会话的子代理记录。全局工作区保持原 slug，其 Wails 会话移到 `<state root>/wails/projects/<原 slug>/sessions/`。
3. 迁移 Wails 专属状态（存在才处理）到 `<state root>/wails/` 对应位置。旧版通过 `desktopConfigDir()` 读取的桌面文件位于 `<Reasonix home>`：把 `<Reasonix home>/desktop-projects.json` 复制到 `<state root>/wails/desktop-projects.json`，把 `<Reasonix home>/desktop-project-tree-organization.json` 复制到 `<state root>/wails/desktop-project-tree-organization.json`（降级后旧版保存项目时，分组与手动排序可能只保留在该文件中）。可选的 `desktop-tabs.json` 处理见下。其余 Wails 专属状态位于 `<state root>`：`desktop-workspace`、`desktop-workspaces.json`、`heartbeat-tasks.json`（及 `heartbeat-tasks.runs.json`）、`weixin/`、`bot/pairing.json`、`crash-pending.json` 与 `crash-pending/`、`crash-fatal/`、`diagnostics/webview2-recovery.jsonl`、`diagnostics/crash-upload-ledger-v1.json`、`metrics-pending.json`、`desktop-theme-state.json`、`desktop-window.json`、`desktop-zoom.json`；把这些复制或移动到 `<state root>/wails/` 下对应路径。权威 Topic SQLite 数据库也要迁移到 `wails/` 树：`<state root>/desktop/topic-state-v1.sqlite` → `<state root>/wails/desktop/topic-state-v1.sqlite`，`<state root>/projects/<slug>/desktop/topic-state-v1.sqlite` → `<state root>/wails/projects/<slug>/desktop/topic-state-v1.sqlite`（保持项目 slug 不变；只有 SQLite、没有 JSON 镜像的 scope 也必须迁移，否则标题与创建时间等状态无法恢复）。共享旧库始终保留在原路径，任何情况下都不要移动或修改（即使所有进程都已退出，Studio 下次启动仍要从共享路径读取）；请把一致快照复制到 `wails/` 对应位置（例如 SQLite 在线备份 API，可包含尚未 checkpoint 的 WAL 数据）。`desktop-tabs.json` 不会自动恢复旧标签：缺少该文件时新版只创建一个默认 Global 标签，原有标签、顺序和活动标签都会丢失。如要保留旧标签，请把 `<Reasonix home>/desktop-tabs.json` 复制到 `<state root>/wails/desktop-tabs.json`，并把其中指向已迁移会话的 `SessionPath` 改为对应的 `<state root>/wails/...` 路径。旧全局 Topic `desktop-topic-*.json` 文件位于 `<Reasonix home>/global/`（旧版 `desktopConfigDir()` 的位置，不是 `<state root>/global/`）；如要沿用，请复制到 `<state root>/wails/global/`（旧版本只读共享根，不会看到新路径的镜像更新）。旧的压缩历史归档直接位于 `<state root>/archive/`，而新版历史搜索只索引 `<state root>/wails/archive/`。请检查该目录，只把确认由 Wails 会话产生的归档复制（不要移动）到 `<state root>/wails/archive/`；无法判断归档属于 Wails 还是 Studio 时，先与用户确认再复制，不要移动或修改仍由 Studio 使用的共享归档。
4. 共享的 `config.toml`、`.env`、`memory/`、`themes/`、`skills/`、`plugins/`、hooks、MCP 与 `worktrees/` 不要移动；`<state root>/stats/` 可留作旧记录，Wails 新统计写入 `<state root>/wails/stats/`。如果把旧统计带入新版统计面板，请先退出 Wails 并备份 `<state root>/wails/stats/` 中的目标文件。统计文件按日期命名，如果升级当天已经使用过新版，直接复制旧文件可能覆盖同一天的新记录：只复制目标中不存在的日期，或安全合并同名文件（按记录去重）而不是覆盖，避免重复导入。
5. 启动新版，确认会话列表、搜索以及共享配置与记忆正常；`history-search`、`session-catalog`、`task-catalog`、`usage-catalog` 会在 `<cache root>/wails/` 重建。回滚时退出新版 Wails、装回旧版：把已迁移的会话和其他 Wails 专属文件从 `<state root>/wails/` 移回原 `<state root>` 位置；把旧版通过 `desktopConfigDir()` 读取的桌面文件（`desktop-projects.json`、`desktop-tabs.json`、`desktop-project-tree-organization.json`）恢复到 `<Reasonix home>`，不是 `<state root>`；删除新会话目录下复制过去的 `subagents/` 记录（原记录未移动）。第 1 步的备份位于单独的备份目录，不是恢复目标。对共享的 Topic SQLite 数据库，保留共享旧库与两侧备份，不要用 `wails/` 的快照整库覆盖共享旧库（Studio 可能在迁移后写入过记录）；请先停止所有使用这些数据库的进程，再只合并需要恢复的 Wails 元数据（如果旧版可直接使用共享旧库，丢弃 `wails/` 下的副本即可）。

## 目录内容

| 数据 | 路径 |
| --- | --- |
| 全局配置 | `<Reasonix home>/config.toml` |
| 全局 provider 凭据 | `<Reasonix home>/.env` |
| 旧 credentials 导入来源 | `<Reasonix home>/credentials` |
| 全局斜杠命令 | `<Reasonix home>/commands/` |
| 全局 skills | `<Reasonix home>/skills/` |
| 全局 hooks | `<Reasonix home>/settings.json` |
| 远程 SSH 托管 known_hosts | `<Reasonix home>/remote/known_hosts` |
| 会话 | `<state root>/wails/sessions/` |
| 归档 | `<state root>/wails/archive/` |
| 记忆 | `<state root>/memory/` 与 `<state root>/projects/` |
| 全局 Desktop Topic 元数据 | `<state root>/wails/desktop/topic-state-v1.sqlite` |
| 项目 Desktop Topic 元数据 | `<state root>/wails/projects/<workspace slug>/desktop/topic-state-v1.sqlite` |
| 可丢弃的会话 Catalog | `<cache root>/wails/session-catalog/v8.sqlite` |
| 可丢弃的历史搜索索引 | `<cache root>/wails/history-search/v1.sqlite` |
| 可丢弃的用量 Catalog | `<cache root>/wails/usage-catalog/v1.sqlite` |
| 可丢弃的 Task Catalog | `<cache root>/wails/task-catalog/v1.sqlite` |

`<state root>` 默认等于 `<Reasonix home>`；只有设置 `REASONIX_STATE_HOME`
时才会不同。

Desktop Topic 的标题、标题来源、创建时间和自动标题状态以这些 SQLite 文件为权威存储。
首次访问时，Desktop 会导入项目 `.reasonix/` 目录（或全局 Reasonix 目录）中的旧
`desktop-topic-*.json`。检测到旧文件的 scope 会继续镜像旧格式以支持降级；全新 scope
不会创建这些 JSON。旧文件不会被删除，项目本地 settings、skills、commands、attachments
以及 `reasonix.toml` 均不受影响。本 Wails 线的桌面元数据位于 `<state root>/wails/` 下：
全局旧文件只从 `<state root>/wails/global/` 读取和镜像，留在共享 `<Reasonix home>/global/`
的旧文件不会自动导入（按上面的升级迁移步骤复制）；旧版本也不会读取 `wails/` 下的镜像更新。

会话 Catalog 是可重建的查询投影，不是用户数据；JSONL、event log、
metadata sidecar 和 `desktop-projects.json` 仍是权威数据。详见
[Session Catalog and Desktop Startup](../design/SESSION_CATALOG.zh-CN.md)。Task snapshot 和
event log 也仍是权威数据；可重建的跨项目投影见
[Task Catalog](../design/TASK_CATALOG.zh-CN.md)。

全局用户配置文件名是 `config.toml`。项目本地配置文件仍叫 `reasonix.toml`。
如果有人说“全局 reasonix.toml”，通常指的是 `<Reasonix home>/config.toml`。

## 全局 `config.toml`

`<Reasonix home>/config.toml` 存放 CLI 与桌面端共用的非密钥配置。它可以包含
Reasonix 写入用户配置的 provider、plugin、UI、desktop、tool、skill、sandbox、
bot 和 agent 设置。Provider 条目只保存 `api_key_env` 里的凭据变量名，不保存真实密钥值。

已保存的 provider 与 bot 凭据变量不会进入任何由模型控制的子进程环境。Reasonix 的
文件读取工具、受沙盒保护的 shell 命令和 MCP server 也无法读取全局凭据 `.env`；
项目自身的普通 `.env` 可见性保持不变。Windows 的 shell 命令仍不具备 OS 级沙箱，
详见《使用指南》，因此只应为可信任务批准 shell 权限。

示例：

```toml
config_version = 1
default_model = "deepseek/deepseek-v4-flash"
language = "zh"
credentials_store = "auto"   # 旧兼容字段；provider key 保存在 .env

[ui]
theme = "auto"
cursor_shape = "bar"         # CLI/TUI 输入光标：underline|block|bar
show_turn_usage = false       # 隐藏 TUI 每轮 token/费用回执；默认 true

[desktop]
provider_access = ["deepseek"]

[[providers]]
name        = "deepseek"
kind        = "anthropic"
base_url    = "https://api.deepseek.com/anthropic"
models      = ["deepseek-v4-flash", "deepseek-v4-pro", "deepseek-v4-flash-vision-exp"]
default     = "deepseek-v4-flash"
api_key_env = "DEEPSEEK_API_KEY"
web_search  = true

[[plugins]]
name    = "example"
command = "example-mcp-server"
```

不要把 API key 的真实值写进 `config.toml`。这个文件是普通配置：可以查看、编辑、
迁移，也可以在常规脱敏后用于诊断。密钥值属于下面的全局 `.env`。

`[ui].cursor_shape` 只影响 CLI/TUI 的输入框。默认值 `bar` 清晰可见，同时不会覆盖
CJK 双宽字符；如果偏好其它形状，可以设为 `block` 或 `underline`。

`[ui].show_turn_usage = false` 会隐藏 TUI transcript 中每次模型请求完成后的 token 与
费用回执；统计和运行中状态仍正常更新。默认值为 `true`。

### 自定义 provider 的 `api_key_env` 命名

通过桌面端设置或 `reasonix setup` 添加自定义 provider 时，Reasonix 会把生成的
`api_key_env` 保存到 `config.toml`，并把真实密钥值写入全局 `.env` 中同名的 key。
生成结果是稳定的，因此同一个 provider 重启后仍会读取同一个凭据槽位。

Reasonix 会根据 provider 名称生成默认值。能规范化成 ASCII 的名称会得到可读的
env 名，例如 `LOCAL_GATEWAY_API_KEY`；如果名称全部由中文等非 ASCII 字符组成，则会
生成带稳定 hash 后缀的名称，例如 `CUSTOM_d39b9067_API_KEY`，避免多个中文 provider
都共用 `CUSTOM_API_KEY`。如果名称以数字开头，则会添加 `CUSTOM_` 前缀以保证生成的
环境变量名合法；例如 `9router` 会生成 `CUSTOM_9ROUTER_API_KEY`。

CLI 的自定义 provider 向导会先根据 base URL 生成 provider 名称，再套用同一套
provider-name 规则。例如 `https://token.sensenova.cn/v1` 会生成 provider 名
`custom-token-sensenova-cn`，默认 key env 是 `CUSTOM_TOKEN_SENSENOVA_CN_API_KEY`。
直接回车会接受这个默认值；如果你确实想让多个 provider 共用一个凭据，也可以手动输入
`CUSTOM_API_KEY` 或其他自定义 env 名。

升级时不会自动改写已有配置。旧配置中已经使用 `CUSTOM_API_KEY` 的自定义 provider 会继续
读取这个 key。若多个旧自定义 provider 已经意外共用了 `CUSTOM_API_KEY`，需要手动把各自的
`api_key_env` 改成不同名称，并重新保存对应的 API key。

### 自定义 provider 的端点 URL

桌面端自定义 provider 表单会把「API 地址」作为完整请求地址写入 `request_url`，
Reasonix 不会追加或改写路径。已有 TOML 配置不会被重新解释：旧 `chat_url` 继续
保持原来的 OpenAI 专用行为，Anthropic 和 Responses 仍会根据 `base_url` 推导请求
路径；只有用户在新版桌面端明确保存该 provider 后，才会写入并启用 `request_url`。
保存 OpenAI-compatible provider 时还会把完整地址同步到旧 `chat_url`，使旧版本
继续使用同一请求目标。旧版本无法识别 Anthropic 或 Responses 的任意自定义请求路径。
模型发现需要单独地址时可设置 `models_url`；否则 Reasonix 会继续从 `base_url`
推测模型发现地址。

## 全局 `.env`

`<Reasonix home>/.env` 是 Reasonix 保存的 provider API key 的唯一运行时来源。
setup 向导、桌面端设置页、CLI 缺 key 提示以及删除 provider key 的操作，都会通过同一套凭据 helper 读写这个文件。

结构：

```dotenv
DEEPSEEK_API_KEY=sk-...
GEMINI_API_KEY=...
ANTHROPIC_API_KEY=...
# reasonix-cleared OLD_API_KEY
```

规则：

- 每行一个 `KEY=value`；
- 空行和 `#` 注释会被忽略；
- 读取时接受 `export KEY=value` 和带引号的值；
- Reasonix 写入时会拒绝多行值；
- key 必须是类似 `DEEPSEEK_API_KEY` 的 shell 风格变量名；
- `# reasonix-cleared KEY` 是删除 key 后写入的非密钥标记，用来防止旧存储把它静默迁回；
- 在操作系统支持的情况下，Reasonix 会用受限权限写入该文件。

Provider 请求只会从这个全局 `.env` 解析 key。项目 `.env`、home `.env`、继承的 shell
环境变量、旧 `credentials` 文件和系统 keyring 都不再作为运行时 provider key fallback。项目 `.env`、home `.env` 和继承的 shell 环境变量不会自动导入到全局凭据文件。
旧 `credentials` 文件和旧 keyring 条目只会在新全局 `.env` 缺少对应 key 时作为非破坏性迁移来源读取。
项目 `.env` 仍会作为当前 workspace 范围内的非 provider 变量展开来源，例如 MCP/plugin 的 env、headers、URL、command 和 args 中的 `${VAR}`；这些值不会写入进程环境，`REASONIX_HOME`、`REASONIX_STATE_HOME`、`XDG_CONFIG_HOME` 等 Reasonix 控制变量也会被忽略。

缓存仍放在系统缓存目录，例如 macOS 的 `~/Library/Caches/reasonix`、
Linux 的 `$XDG_CACHE_HOME/reasonix` 或 `~/.cache/reasonix`、Windows 的
`%LOCALAPPDATA%\reasonix\cache`。可以设置 `REASONIX_CACHE_HOME` 覆盖缓存根目录。
设置 `REASONIX_HOME` 后，缓存会放在 `$REASONIX_HOME/cache`；如果同时设置
`REASONIX_CACHE_HOME`，后者优先。

## 配置优先级

运行时配置按下面顺序解析：

```text
命令行参数
> 项目 ./reasonix.toml
> 全局 <Reasonix home>/config.toml
> 兼容读取的旧全局配置
> 内置默认值
```

写配置时始终写入新的全局路径：

```text
macOS/Linux: ~/.reasonix/config.toml
Windows:     %APPDATA%\reasonix\config.toml
```

## 旧路径迁移

从 **v1.8.1** 开始，Reasonix 启动时会在第一次加载配置前自动检查旧路径。迁移是同步、一次性、非破坏性的：旧文件会被复制或转换到 Reasonix home，原文件保留。

旧配置来源包括：

```text
~/Library/Application Support/reasonix/config.toml
~/.config/reasonix/config.toml
~/.reasonix/reasonix.toml
~/.reasonix/config.json
```

旧 credentials、memory 文件和 sessions 也会在新目标不存在时导入到 Reasonix home。
旧 provider key 只会在 `<Reasonix home>/.env` 尚未包含同名 key 时复制进去。若新的全局配置已经存在，则新配置优先；旧配置只作为兼容 fallback 保留。

从 **v1.9.1** 开始，Reasonix 还会在升级时把已知旧路径、legacy `config.json`、
桌面端已登记项目和恢复 tabs 对应项目里的 MCP 配置汇总补齐到全局
`<Reasonix home>/config.toml`。已有的全局 `[[plugins]]` 按名称优先，不会被旧
配置或项目配置覆盖；源文件会保留不变。该补齐会写入一次性 marker，避免用户之后
主动删除某个全局 MCP 时又被旧项目配置反复恢复。

## 手动补救迁移

如果 Reasonix 已经创建了新的 home 目录，但当时旧数据还不在可扫描路径里；或者先打开了桌面端，导致自动迁移没有把旧路径数据补齐，可以在任一前端运行补救命令：

```text
/migrate
```

在 CLI TUI 中，把 `/migrate` 输入到聊天输入框。在桌面端中，把同一个命令输入到 composer。命令会显示进度提示：

1. 检查旧配置和 credentials；
2. 扫描已知旧 memory 位置；
3. 扫描已知旧 sessions 目录；
4. 导入尚未迁移过的 memory 文件和 sessions；
5. 输出最终汇总。

如果旧 v0.x sessions 不在上述已知旧路径里，例如 Windows v0.52 安装时选择了自定义安装/数据目录，可以显式指定旧目录：

```text
/migrate --from "D:\OldReasonix"
```

显式形式只导入 sessions。这个路径可以是旧安装目录、`.reasonix`/数据目录，或者
`sessions` 目录本身；Reasonix 会在该根目录下检查常见布局，并使用按来源目录区分的
marker，因此之前已经运行过普通 `/migrate` 也不会挡住这次后补导入。

该补救命令仍然是非破坏性的。它不会覆盖已有的
`<Reasonix home>/config.toml`；如果新配置已经存在，需要手动把旧配置里缺失的设置复制过去。旧 memory 文件只会在目标文件不存在时复制。它也会尊重 session 导入 marker，因此已经迁移过、之后又被用户删除的会话，不会在后续 `/migrate` 中被重新恢复。

版本限制：

- 自动迁移从 **v1.8.1** 开始。
- `/migrate` 只存在于包含该命令的 Go 版 Reasonix 构建中。如果 Reasonix 提示 `unknown command`，请先升级后再运行。
- legacy `0.x` TypeScript 线没有这个命令。
- 普通 `/migrate` 只会重新扫描上面列出的旧路径。只有确认某个目录是 v0.x session 来源时，才使用 `/migrate --from <path>`；它不是备份恢复工具或降级导入工具。
