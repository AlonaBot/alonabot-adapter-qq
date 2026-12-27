# Package and release the QQ adapter

[简体中文](../zh-CN/releasing.md)

After [development verification](development.md), create a local package:

```fish
alonabot pack . --target linux/amd64 --out bin
```

The template release flow supports linux/amd64, linux/arm64, darwin/amd64, darwin/arm64 and windows/amd64. Archives contain the component declaration, executable, resources and `LICENSE`. The CLI generates the Core-managed executable's entry point from `qq.New()`. The command under `cmd/alonabot-adapter-qq/` serves standalone runs.

## Prepare a release

Update `plugin.yaml` and `changelog/<version>/{en-US,zh-CN}.md`. After review and maintainer merge, obtain release authorization before pushing the matching `v*` tag.

The [Release workflow](../../../.github/workflows/release.yml) uses the SDK version pinned in `go.mod` (upgraded by Dependabot), builds its matching CLI, runs tests/component checks and invokes:

```fish
bash scripts/release.sh v0.1.0 AlonaBot/alonabot-adapter-qq
```

The script checks version, source, bilingual changelogs, packages five platforms and generates bilingual release notes. The workflow publishes the archives as a GitHub Release. This implementation is delivered as a PR; maintainers control tags, merge and publication.

Release notes distinguish simulated verification from live QQ testing and retain actual account permission, channel capability and WebSocket availability restrictions.

The workflow verifies all five targets and installs and activates the Linux amd64 archive in a temporary Core. Once checks pass and the draft is ready, `FlanChanXwO` approves publication in `release-approval`.
