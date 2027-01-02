# Security Policy

## Supported versions

Security fixes target the current Reasonix Wails `main` line and its latest 0.1.x releases. Upstream 1.x and 2.x releases, forks, and modified builds are not covered unless the issue is reproducible in this repository.

## Reporting a vulnerability

Report security issues privately. Do not open a public issue with exploit details, secrets, crash dumps, or proof-of-concept payloads.

1. Use GitHub private vulnerability reporting for this repository when available.
2. Otherwise open a minimal public issue asking for a private maintainer contact path; do not include exploit details.

Include the affected version or commit, operating system, installation method, the surface involved, reproduction steps with dummy credentials, expected impact, and logs with secrets and personal data redacted.

Do not send real provider API keys, tokens, private workspace files, or third-party user data.

## Security boundaries

Reasonix Wails is a local coding agent; many features intentionally operate on the user's machine and workspace. A finding is security-relevant when it crosses a documented boundary or bypasses an explicit guard, such as:

- workspace confinement for file operations described as workspace-scoped;
- permission checks for tool calls, shell commands, file writes, and approvals;
- sandbox behavior for built-in shell execution where the platform supports it;
- secret handling for provider keys, tokens, and credential stores;
- desktop and bot session isolation, including configured bot allowlists;
- updater, install, and release verification paths.

Local inputs the user intentionally supplies are trusted unless another bug lets an untrusted actor control them: CLI arguments, project configuration, `@path` references, installed MCP servers and hooks, and configured provider base URLs.

## Out of scope

Reports normally out of scope unless they demonstrate a bypass of a boundary above:

- a local user intentionally asks Reasonix to read, edit, or send their own files to a configured provider;
- a local user installs a malicious MCP server, hook, slash command, or plugin and grants it permission;
- denial-of-service issues that only affect the local user's own session;
- issues requiring administrator or root access before interacting with Reasonix.

## Coordinated disclosure

Maintainers will make a best-effort assessment, ask follow-up questions when needed, and coordinate fixes before public disclosure for confirmed vulnerabilities. Give reasonable time to investigate and release a fix before publishing exploit details.
