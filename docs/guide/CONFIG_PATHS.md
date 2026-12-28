# Configuration Paths

Starting with **Reasonix v1.8.1**, Reasonix uses one user-facing home directory
for global configuration and user-owned state. CLI and desktop share this
location.

## Reasonix Home

| Platform | Reasonix home |
| --- | --- |
| macOS | `~/.reasonix` |
| Linux | `~/.reasonix` |
| Windows | `%APPDATA%\reasonix` |

Set `REASONIX_HOME` to override Reasonix home for tests, CI, or portable
installations. Normal users should not need it.

When `REASONIX_HOME` is set, the runtime is fully self-contained: all
configuration, state, cache, and data live under that directory tree. Legacy
migration, OS-home convention directory scanning, and all other fallback paths
are skipped so no data leaks in from a system-wide production install.

Advanced test and portable setups may set `REASONIX_STATE_HOME` to move runtime
state such as sessions, archives, and memory. It does not move global config or
provider credentials: those remain under `REASONIX_HOME`. If an older build wrote
provider keys to `REASONIX_STATE_HOME/.env`, Reasonix imports those keys
non-destructively when `<Reasonix home>/.env` is missing them.

## Wails-owned data roots

This repository is the Wails line: it shares configuration, credentials, rules, skills, plugins, hooks and MCP under `<Reasonix home>` with Reasonix Studio, and shared memory and themes under `<state root>`, while sessions and their derived state live under `<state root>/wails/` and cache indexes under `<cache root>/wails/` so the two lines never read each other's differently formatted sessions.

- Shared under `<Reasonix home>`: `config.toml`, `.env`, `commands/`, `skills/`, `plugins/`, `settings.json`, `mcp-*`, `remote/`.
- Shared under `<state root>`: `memory/`, `projects/<slug>/memory/`, `themes/`.
- `<state root>/wails/`: `sessions/`, `archive/`, `desktop-*.json`, `global/`, `stats/`, `logs/`, `heartbeat-tasks.json`, `weixin/`, `bot/`, `crash-fatal/`, `diagnostics/`, and other Wails-owned state. The global workspace folder stays at `<Reasonix home>/global-workspace` so its session slug remains stable; its sessions live under `<state root>/wails/projects/<slug>/sessions/`.
- `<cache root>/wails/`: `session-catalog/`, `history-search/`, `usage-catalog/`, `task-catalog/`, `environment/`, `mcp/`, `model-capabilities-*.json`, `updates/`, and other Wails-owned caches.
- Cross-process locks `workspace-leases/` and `repair-mutation-locks/` stay in the OS user cache directory under `reasonix/` (they ignore `REASONIX_CACHE_HOME`); `worktrees/` defaults to `reasonix/worktrees` in the OS cache on Windows and `<state root>/worktrees` on macOS/Linux (following state directory overrides). They do not move with Wails private data.

`<state root>` defaults to `<Reasonix home>`; it only differs when `REASONIX_STATE_HOME` is set. When `REASONIX_HOME` isolates a run, the `wails` subdirectory stays inside that isolated directory.

### Migrating from a pre-isolation Wails build

Older Wails builds wrote their state directly under `<state root>` and `<cache root>`. Before upgrading to a build with these isolated roots, quit Wails (Studio may keep running; never move Studio data), then:

1. Back up `<Reasonix home>` and `<state root>` (if different) to a separate backup directory; handle only Wails-owned files, never move the shared root as a whole.
2. Identify Wails sessions under `<state root>/projects/<slug>/sessions/`: a session whose `.events.jsonl` first line has `schema_version: 2`, or whose `.jsonl.meta` contains `log_schema: 2` or `head_id`, belongs to the Wails line. Sessions without those markers are not automatically Studio sessions: older Wails builds also wrote schema 1 logs, and schema 1 metadata has no `head_id` or `log_schema`. List schema 1 or unmarked sessions as candidates and confirm their ownership with the user before migrating; if ownership cannot be determined, leave them in place for explicit confirmation instead of assuming they are Studio data. Move every same-stem file/directory of each confirmed Wails session (`.jsonl`, `.jsonl.meta`, `.outputs/`, `.ckpt/`, and so on) to `<state root>/wails/projects/<slug>/sessions/`; leave confirmed Studio sessions untouched; move Wails global sessions to `<state root>/wails/sessions/`. Also copy (do not move) subagent records belonging to each confirmed Wails session: in `<state root>/projects/<slug>/sessions/subagents/` (or `<state root>/sessions/subagents/` for global sessions), a `*.meta.json` whose `parentSession` equals the confirmed parent session ID owns the matching `<ref>.jsonl` and its sidecars; copy those files only for the confirmed Wails parents into the new session directory's `subagents/` folder, and leave every other subagent record untouched. The global workspace keeps its original slug; move its Wails sessions to `<state root>/wails/projects/<original slug>/sessions/`.
3. Move/copy Wails-only state (only if present) into the matching paths under `<state root>/wails/`. Desktop files that older builds read through `desktopConfigDir()` live under `<Reasonix home>`: copy `<Reasonix home>/desktop-projects.json` to `<state root>/wails/desktop-projects.json`, and copy `<Reasonix home>/desktop-project-tree-organization.json` to `<state root>/wails/desktop-project-tree-organization.json` (this preserves project groups and manual ordering when a downgrade left them out of `desktop-projects.json`); optional `desktop-tabs.json` handling is described below. The remaining Wails-only state lives under `<state root>`: `desktop-workspace`, `desktop-workspaces.json`, `heartbeat-tasks.json` (plus `heartbeat-tasks.runs.json`), `weixin/`, `bot/pairing.json`, `crash-pending.json` and `crash-pending/`, `crash-fatal/`, `diagnostics/webview2-recovery.jsonl`, `diagnostics/crash-upload-ledger-v1.json`, `metrics-pending.json`, `desktop-theme-state.json`, `desktop-window.json`, `desktop-zoom.json`; move or copy those into the matching paths under `<state root>/wails/`. Also carry over the authoritative Topic SQLite databases into the `wails/` tree: `<state root>/desktop/topic-state-v1.sqlite` → `<state root>/wails/desktop/topic-state-v1.sqlite`, and `<state root>/projects/<slug>/desktop/topic-state-v1.sqlite` → `<state root>/wails/projects/<slug>/desktop/topic-state-v1.sqlite` (keep the project slug unchanged; a scope with only SQLite and no JSON mirror must be migrated too, or its titles/created-at state cannot be recovered). Keep the shared legacy databases at their original paths and never move or modify them, even after every process has quit — Studio still reads them from the shared paths on its next launch. Copy a consistent snapshot (e.g. with SQLite's online backup API, which includes uncheckpointed WAL data) into the `wails/` paths. `desktop-tabs.json` is not rebuilt with the old tabs: without it the new build starts with a single default Global tab and does not restore previous tabs, their order, or the active tab. To keep them, copy `<Reasonix home>/desktop-tabs.json` to `<state root>/wails/desktop-tabs.json` and update every `SessionPath` that points at a migrated session to its new `<state root>/wails/...` path. Copy legacy global topic `desktop-topic-*.json` files from `<Reasonix home>/global/` (the old `desktopConfigDir()` location, not `<state root>/global/`) to `<state root>/wails/global/` only if you want to keep them (older builds read only the shared root and will not see mirrored updates there). Old compacted-history archives live directly under `<state root>/archive/`, while the new build's history search indexes only `<state root>/wails/archive/`. Inspect `<state root>/archive/` and copy (do not move) only the archives produced by confirmed Wails sessions into `<state root>/wails/archive/`; if you cannot tell whether an archive belongs to Wails or Studio, confirm with the user before copying, and never move or modify shared archives still used by Studio.
4. Never move shared `config.toml`, `.env`, `memory/`, `themes/`, `skills/`, `plugins/`, hooks, MCP state, or shared locks/worktrees; `<state root>/stats/` may stay as old history while new usage goes to `<state root>/wails/stats/`. To bring old stats into the new statistics panel, quit Wails first and back up the target files under `<state root>/wails/stats/`. Stats files are named by date, so if you already ran the new build on the upgrade day, copying an old file directly can overwrite that day's new records: copy only dates missing from the target, or merge same-day files safely (deduplicate records) instead of overwriting, to avoid duplicate imports.
5. Start the new build and verify sessions, search, shared config and memory; `history-search`, `session-catalog`, `task-catalog`, and `usage-catalog` rebuild under `<cache root>/wails/`. To roll back, quit the new Wails build and reinstall the old build: move the migrated sessions and the other Wails-only files from `<state root>/wails/` back to their original locations under `<state root>`; restore the desktop files that older builds read via `desktopConfigDir()` (`desktop-projects.json`, `desktop-tabs.json`, and `desktop-project-tree-organization.json`) to `<Reasonix home>`, not `<state root>`; and remove the copied `subagents/` records from the new session directories (the originals were never moved). The backup from step 1 is a separate backup directory, not a restore target. For the shared Topic SQLite databases, keep the shared legacy databases and both backups intact; do not overwrite the shared databases with the `wails/` snapshots, because Studio may have written records since migration. Stop every process using those databases first, then merge only the Wails metadata you need to recover (or discard the `wails/` copies if the old build can use the shared legacy state as-is).

## What Lives There

| Data | Path |
| --- | --- |
| Global config | `<Reasonix home>/config.toml` |
| Global provider credentials | `<Reasonix home>/.env` |
| Legacy credentials import source | `<Reasonix home>/credentials` |
| Global slash commands | `<Reasonix home>/commands/` |
| Global skills | `<Reasonix home>/skills/` |
| Global hooks | `<Reasonix home>/settings.json` |
| Remote-SSH managed known_hosts | `<Reasonix home>/remote/known_hosts` |
| Sessions | `<state root>/wails/sessions/` |
| Archives | `<state root>/wails/archive/` |
| Memory | `<state root>/memory/` and `<state root>/projects/` |
| Global Desktop topic metadata | `<state root>/wails/desktop/topic-state-v1.sqlite` |
| Project Desktop topic metadata | `<state root>/wails/projects/<workspace slug>/desktop/topic-state-v1.sqlite` |
| Disposable session catalog | `<cache root>/wails/session-catalog/v8.sqlite` |
| Disposable history search catalog | `<cache root>/wails/history-search/v1.sqlite` |
| Disposable usage catalog | `<cache root>/wails/usage-catalog/v1.sqlite` |
| Disposable task catalog | `<cache root>/wails/task-catalog/v1.sqlite` |

`<state root>` defaults to `<Reasonix home>`. It only differs when
`REASONIX_STATE_HOME` is set.

Desktop topic titles, title sources, creation times, and automatic-title state
are authoritative in these SQLite files. On first access, Desktop imports the
legacy `desktop-topic-*.json` files from a project's `.reasonix/` directory (or
the global Reasonix directory). A scope with legacy files continues mirroring
them for downgrade compatibility; a fresh scope does not create them. Legacy
files are retained, and project-local settings, skills, commands, attachments,
and `reasonix.toml` are unaffected. In this Wails line the desktop metadata lives
under `<state root>/wails/`: legacy global files are read and mirrored only at
`<state root>/wails/global/`, files left in the shared `<Reasonix home>/global/`
are not imported automatically (copy them per the upgrade steps above), and older
builds do not see mirrored updates under `wails/`.

The session catalog is a rebuildable query projection, not user data. Session
JSONL, event logs, metadata sidecars, and `desktop-projects.json` remain
authoritative. See [Session Catalog and Desktop Startup](../design/SESSION_CATALOG.md).
The history projection is documented in
[History Search Catalog](../design/HISTORY_SEARCH_CATALOG.md).
The usage rollup projection is documented in [Usage Catalog](../design/USAGE_CATALOG.md).
Task snapshots and event logs likewise remain authoritative; the rebuildable
cross-project projection is documented in [Task Catalog](../design/TASK_CATALOG.md).

The global user config is named `config.toml`. Project-local config files keep
the name `reasonix.toml`. If someone says "global reasonix.toml", they usually
mean `<Reasonix home>/config.toml`.

## Global `config.toml`

`<Reasonix home>/config.toml` stores non-secret configuration shared by the CLI
and desktop app. It may contain the same provider, plugin, UI, desktop, tool,
skill, sandbox, bot, and agent settings that Reasonix renders into user config.
Provider entries store the name of the credential variable in `api_key_env`, not
the secret value.

Saved provider and bot credential variables are removed from every
model-controlled child-process environment. The global credential `.env` is
also hidden from Reasonix's file readers, sandboxed shell commands, and MCP
servers; this does not change the visibility of a project's ordinary `.env`.
On Windows, shell commands remain outside an OS sandbox as documented in the
Guide, so approve shell access only for trusted tasks.

Example:

```toml
config_version = 1
default_model = "deepseek/deepseek-v4-flash"
language = "zh"
credentials_store = "auto"   # legacy compatibility; provider keys are in .env

[ui]
theme = "auto"
cursor_shape = "bar"         # CLI/TUI text cursor: underline|block|bar
show_turn_usage = false       # hide per-request token/cost receipts in the TUI; default true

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

Do not put API key values in `config.toml`. This file is regular configuration:
it is safe to inspect, edit, migrate, and include in diagnostics after standard
redaction. Secrets belong in the global `.env` below.

`[ui].cursor_shape` affects only the CLI/TUI composer. The default `bar` stays
visible without covering double-width CJK characters; use `block` or
`underline` if you prefer those cursor shapes.

`[ui].show_turn_usage = false` hides the token and cost receipt appended to the
TUI transcript after each model request. Accounting and live status updates
remain active. The default is `true`.

### Custom provider `api_key_env` names

When a custom provider is added from the desktop settings or `reasonix setup`,
Reasonix stores a generated `api_key_env` in `config.toml` and writes the secret
value to the matching key in the global `.env`. The generated name is stable, so
the same provider keeps using the same credential slot after restart.

Reasonix derives the default from the provider name. Names that normalize to
ASCII keep readable env names such as `LOCAL_GATEWAY_API_KEY`; names made
entirely of non-ASCII characters get a stable hash suffix such as
`CUSTOM_d39b9067_API_KEY` so two Chinese provider names do not share
`CUSTOM_API_KEY`. Names beginning with a digit get a `CUSTOM_` prefix so the
generated environment variable remains valid; for example, `9router` becomes
`CUSTOM_9ROUTER_API_KEY`.

In the CLI custom-provider wizard, the provider name is generated from the base
URL first, then the same provider-name rule is applied. For example
`https://token.sensenova.cn/v1` creates provider name
`custom-token-sensenova-cn`, whose default key env is
`CUSTOM_TOKEN_SENSENOVA_CN_API_KEY`. Press Enter to accept that default, or type
an explicit env name such as `CUSTOM_API_KEY` if you intentionally want to share
one credential across providers.

Existing configs are not rewritten on upgrade. If an old custom provider already
uses `CUSTOM_API_KEY`, it will keep working with that key. If several old custom
providers accidentally share `CUSTOM_API_KEY`, edit each provider's
`api_key_env` to a distinct name and save the corresponding API key again.

### Custom provider endpoint URLs

The desktop custom-provider form treats its **API address** as the exact request
URL and stores it in `request_url`; Reasonix does not append or rewrite its path.
Existing TOML entries are not reinterpreted: legacy `chat_url` keeps its former
OpenAI-only behavior, while Anthropic and Responses continue deriving their path
from `base_url` until the provider is explicitly saved in the current desktop UI.
Saving an OpenAI-compatible provider mirrors the exact address into legacy
`chat_url`, so previous releases continue using the same target. Previous
releases cannot honor arbitrary Anthropic or Responses request paths.
If model discovery needs a separate address, set `models_url`; otherwise Reasonix
probes candidates derived from `base_url`.

If a gateway requires vendor-specific top-level request body fields, set
`extra_body`, for example `extra_body = { enable_thinking = true }`. These values
are merged into the OpenAI-compatible chat JSON request body without allowing
core fields such as `model`, `messages`, `tools`, or `stream` to be overridden.

## Global `.env`

`<Reasonix home>/.env` is the single runtime source for provider API keys saved
by Reasonix. The setup wizard, desktop settings, CLI missing-key prompts, and
provider-key delete actions all read or write this file through the same
credential helpers.

Structure:

```dotenv
DEEPSEEK_API_KEY=sk-...
GEMINI_API_KEY=...
ANTHROPIC_API_KEY=...
# reasonix-cleared OLD_API_KEY
```

Rules:

- one `KEY=value` assignment per line;
- blank lines and `#` comments are ignored;
- `export KEY=value` and quoted values are accepted when reading;
- multiline values are rejected by Reasonix writes;
- keys must use shell-style names such as `DEEPSEEK_API_KEY`;
- `# reasonix-cleared KEY` comments are non-secret tombstones written after a key
  is deleted so legacy stores do not silently re-import it;
- Reasonix writes this file with restricted permissions where the OS supports
  them.

For provider requests, Reasonix resolves only this global `.env`. Project `.env`
files, home `.env` files, inherited shell environment variables, the old
`credentials` file, and the OS keyring do not act as runtime provider-key
fallbacks. Project `.env`, home `.env`, and inherited shell environment values
are not imported into the global credentials file. The old `credentials` file
and old keyring entries are read only as non-destructive migration sources when
the new global `.env` is missing a key. Project `.env` files are still read as
workspace-scoped, non-provider expansion sources for `${VAR}` references in
MCP/plugin env, headers, URLs, commands, and args; those values are not written
into the process environment, and Reasonix control variables such as
`REASONIX_HOME`, `REASONIX_STATE_HOME`, and `XDG_CONFIG_HOME` are ignored there.

Caches remain in the OS cache directory, for example
`~/Library/Caches/reasonix` on macOS, `$XDG_CACHE_HOME/reasonix` or
`~/.cache/reasonix` on Linux, and `%LOCALAPPDATA%\reasonix\cache` on Windows.
Set `REASONIX_CACHE_HOME` to override the cache root. When `REASONIX_HOME` is
set, the cache is placed under `$REASONIX_HOME/cache` (unless
`REASONIX_CACHE_HOME` is also set, which takes precedence).

## Config Priority

Runtime configuration is resolved in this order:

```text
command-line flags
> project ./reasonix.toml
> global <Reasonix home>/config.toml
> compatible legacy global config
> built-in defaults
```

Writes always target the new global path:

```text
macOS/Linux: ~/.reasonix/config.toml
Windows:     %APPDATA%\reasonix\config.toml
```

## Legacy Migration

Starting with **v1.8.1**, Reasonix automatically checks legacy locations on
startup before the first config load. Migration is synchronous, one-time, and
non-destructive: old files are copied or converted to Reasonix home and left
untouched.

Legacy config sources include:

```text
~/Library/Application Support/reasonix/config.toml
~/.config/reasonix/config.toml
~/.reasonix/reasonix.toml
~/.reasonix/config.json
```

Legacy credentials, memory files, and sessions are also imported into Reasonix
home when the new destination does not already exist. Legacy provider keys are
copied into `<Reasonix home>/.env` only when that file does not already contain
the same key. If the new global config already exists, it wins and legacy config
files are only kept as compatibility fallbacks.

Starting in **v1.9.1**, Reasonix also backfills MCP servers from known legacy
paths, legacy `config.json`, desktop-registered projects, and restored tab
projects into the global `<Reasonix home>/config.toml`. Existing global
`[[plugins]]` entries win by name, so project or legacy entries never overwrite a
server the user already configured globally. Source files are left untouched, and
the backfill writes a one-time marker so a user-deleted global MCP server is not
recreated repeatedly from an old project config.

## Manual Migration Rescue

If Reasonix has already created the new home directory but some legacy data was
not present yet, or if the desktop app was opened before the old paths were
available, run the migration rescue command from either frontend:

```text
/migrate
```

In the CLI TUI, type `/migrate` into the chat input. In the desktop app, type the
same command into the composer. The command prints progress notices while it:

1. checks legacy config and credentials,
2. scans known legacy memory locations,
3. scans known legacy session directories,
4. imports memory files and sessions that were not previously imported, and
5. prints a final summary.

If old v0.x sessions live outside the known legacy locations — for example a
Windows v0.52 install/data directory chosen during setup — pass that directory
explicitly:

```text
/migrate --from "D:\OldReasonix"
```

The explicit form imports sessions only. The path may be the old install
directory, a `.reasonix`/data directory, or the `sessions` directory itself;
Reasonix checks the common layouts below that root and uses a source-specific
marker, so a previous plain `/migrate` run does not hide the later import.

The rescue command is intentionally non-destructive. It does not overwrite an
existing `<Reasonix home>/config.toml`; if the new config already exists, copy
any missing legacy settings across by hand. It copies legacy memory files only
when the destination file is absent. It also respects session import markers, so
sessions that were already imported and later deleted by the user will not be
restored on a later `/migrate` run.

Version limits:

- Automatic migration starts in **v1.8.1**.
- `/migrate` is available only in Go-based Reasonix builds that include the
  command. If Reasonix reports `unknown command`, upgrade first and rerun it.
- The command is not available in the legacy `0.x` TypeScript line.
- Plain `/migrate` rescans the legacy locations listed above. Use
  `/migrate --from <path>` only for a known v0.x session source; it is not a
  backup restore tool or a downgrade importer.
