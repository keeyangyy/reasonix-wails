# Contributing to Reasonix Wails

Reasonix Wails is an independent Windows desktop build on the Go + Wails + WebView2 stack, derived from the Reasonix 1.x Wails implementation. The upstream project is archived; changes go to this repository.

- Repository rules and the rules index: [AGENTS.md](AGENTS.md) and `.agents/rules/`.
- Documentation entry: [docs/README.md](docs/README.md).
- Pull request template: [.github/pull_request_template.md](.github/pull_request_template.md).

## Prerequisites

- **Go 1.26+**
- **Node.js 24+ and pnpm 10** — only for the desktop frontend (`desktop/frontend`)
- **Wails v2 CLI** — run `make wails-install` so the CLI matches `.wails-version`

## Getting started

```bash
git clone https://github.com/keeyangyy/reasonix-wails.git
cd reasonix-wails
make build          # go build ./...
make test           # go test ./...
```

## Development workflow

1. Read [AGENTS.md](AGENTS.md), then the rules listed in its rules index.
2. Create a topic branch from `main`; see `.agents/rules/workflow.md`.
3. Run the focused precheck for the changed surface; see `.agents/rules/precheck.md` and `.agents/rules/testing.md`.
4. Open a draft pull request and fill in the PR template.
5. Merge once `gate` passes and all review threads are resolved; see `.agents/rules/workflow.md`.

## Commit messages

Use [Conventional Commits](https://www.conventionalcommits.org/) with a Chinese description, for example `fix(desktop): 修正窗口标题栏图标`.

## Reporting issues

Open an issue with reproduction steps, expected and actual behavior, the version or commit, operating system, and relevant logs with secrets and personal data removed.

## License

By contributing you agree that your contributions are licensed under the MIT license. Original copyright notices are retained.
