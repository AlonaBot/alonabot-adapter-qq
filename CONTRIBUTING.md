# Contribute to your plugin

[简体中文](CONTRIBUTING.zh-CN.md)

Follow the [coding standards](docs/agent/en/standards/README.md), synced from Core, and this repository's workflow. Use the [development guide](docs/agent/en/development/README.md) for tools and checks. Larger behavior or data changes start with an Issue describing the use case and proposed result. Explain new dependencies and alternatives, then obtain explicit maintainer approval before adding them.

The SDK version is pinned in `go.mod`; Dependabot checks daily and opens `build(deps): 升级 AlonaBot SDK` PRs to upgrade it.

## Branches and commits

Start from the latest `main`, with a focused branch such as `feat/greeting`, `fix/config` or `docs/usage`. Perform Git writes in an independent worktree; keep one coherent change per PR and preserve other contributors' work. Commits, pushes and releases follow the maintainer's explicit authorization.

Every commit should contain a complete, reviewable change: keep affected callers, configuration, translations and documentation in sync, run the checks relevant to that change, and omit local records, credentials, runtime data and temporary tests. Use Simplified Chinese commit messages describing the change and reason, following the PR conventions below. Code comments and internal maintenance instructions also use Simplified Chinese. Logs, errors, identifiers and CLI output use English; public guides and changelogs have matching English and Simplified Chinese versions.

Commit only integration tests through real entry points. The existing `integration/adapter_test.go` drives `New()` through real Core and a test Adapter. Local unit, boundary and temporary tests use ignored `*_local_test.go`; one-off scripts use ignored `tmp/test/`. A PR normally adds one main-path integration test; explain any additional tests and record the number of committed test lines added.

## Submit a PR

Commit messages, PR titles, and final squash messages follow the [Core contribution rules](https://github.com/AlonaBot/AlonaBot/blob/main/CONTRIBUTING.md).

1. Use `type(scope): 中文摘要`, for example `fix(config): 修复配置读取`. Use a Conventional Commits type supported by Core. Name the actual module with lowercase English letters or digits, optionally joined by hyphens. Describe the technical change in Simplified Chinese and omit task numbers, model names, and tool attribution.
2. For breaking changes, use `type(scope)!: 中文摘要` and a separate, non-empty `BREAKING CHANGE: impact and migration` line in the commit body, the PR compatibility section, and the final squash body.
3. Target `main` and complete the [PR template](.github/PULL_REQUEST_TEMPLATE.md) with reasons, actual verification, compatibility, risks, and confirmations. State added committed test lines and local uncommitted test results. Link issues with `Closes #number`.
4. [PR metadata](.github/workflows/pr-metadata.yml) validates the title, body, and every commit added relative to the base. It reads the trusted base and treats PR content and head Git objects only as data. Maintainers verify that confirmations match the changes.
5. Validate the final squash message with `go run github.com/AlonaBot/AlonaBot/scripts/commitcheck <message-file>`. Merging to `main` requires current-head checks, an up-to-date branch, and resolved discussions. Squash is the only merge method, and protection also applies to administrators.

Run `git config --local core.hooksPath scripts/hooks` at the repository root to enable commit message validation for this repository and its linked worktrees. Dependabot continues daily SDK updates; its commits and PRs follow the same rules.

CI [Repository](.github/workflows/ci.yml) checks whitespace and paths, allowing public skills while rejecting personal notes and local tools. `Component checks` selects Go, component and offline checks by path. [PR metadata](.github/workflows/pr-metadata.yml) validates non-draft PR titles, sections and checklist; [PR triage](.github/workflows/pr-triage.yml) applies labels from trusted configuration, with no contributor code execution. Derived repository maintainers configure labels, optional assignees and branch protection.

## Reports and license

Bug reports include plugin/SDK versions, OS/architecture, reproduction, expected and actual behavior, and full relevant errors. Remove credentials and real user data. Report vulnerabilities through [private security reporting](https://github.com/AlonaBot/AlonaBot/security/advisories/new); use the [discussion forum](https://github.com/AlonaBot/AlonaBot/discussions) for general questions. Derived repositories should update contact links for their own support channels.

Shared coding rules change in Core first; repository-specific dependencies and approved exceptions go in the standards' final section. See [releasing](docs/agent/en/releasing.md) for maintainer steps. Contributions are provided under the [MIT License](LICENSE); retain third-party notices where required.
