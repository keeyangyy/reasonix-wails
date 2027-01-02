# 文档规则

- 入口：`docs/README.md`（目录内有 `README.md` 时优先读它作为入口）。
- 目录结构：
  - `guide/`：面向使用者的说明（唯一用户文档目录）。
  - `architecture.md`：架构导航与代码阅读入口。
  - `design/`、`spec/`、`ops/`：内部机制、实现契约、发布/运维流程。
  - `decisions/`、`research/`、`archive/`：本线台账（决策、调研/分析、历史归档）。
  - `plan/`、`docs/plan/`：本地/共享计划，不当作持久化文档；一次性过程留在 `tmp/`。
- 语言：上游产品文档保留英文原样，不做批量翻译；本仓库新增文档用中文，技术术语与专名保留英文；修改上游英文文档时保持英文。
- `docs/embed.go` 嵌入顶层 `*.md` 与 `guide/`、`spec/`、`design/`、`ops/`；不要把开发台账或临时资料放进这些被嵌入的位置。
- 长期价值的调研/分析结论放 `docs/research/` 或 `docs/design/`；过期或被取代的移入 `docs/archive/`。
- 文档之间的相对链接改动后要核对有效；新增文档后在 `docs/README.md` 或对应目录的 `README.md` 里可达。
