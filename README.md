# Perseus Kluster

Perseus internally. Public name **Perseus Kluster**. CLI **`pk`**.

A small layer over uncloud that bootstraps a cluster with operator identity, protected tools and optional observability. Personal-first, open-source and usable by others.

The Go CLI includes new-cluster setup, existing-cluster bootstrap, global Caddy ingress and operator administration. See [Cluster IAM and the protected demo](docs/IAM.md) for the local HTTPS test and deployment procedure. This is development software.

**[Start a cluster and create your first operator](docs/FIRST-CLUSTER.md)**

## Install with Homebrew

```sh
brew install saasak/tap/pk
pk --version
pk perseus doctor
```

Update with `brew upgrade saasak/tap/pk`. Homebrew core has an unrelated `pk`, so use the full formula name. If asked, [review the formula](https://github.com/saasak/homebrew-tap/blob/main/Formula/pk.rb) and trust just that formula with `brew trust --formula saasak/tap/pk`.

[GitHub releases](https://github.com/saasak/perseus/releases) also include macOS and Linux archives for ARM64 and AMD64 with SHA-256 checksums. Cluster setup works from any directory.

## Local development

Use Go 1.27.5 or later on macOS or Linux, amd64 or arm64. The IAM checks also need Node 26.13.1, npm and Python 3.

```sh
npm ci --prefix apps/iam
make check
make build
pk perseus help
pk perseus doctor
pk --help
```

Run `make` or `make build` from the repository root to rebuild and install `pk` into `~/.local/bin`. Include that directory on PATH. Use `make compile` to build only `cli/bin/pk`. When both copies are installed, check `type -a pk`. Run `~/.local/bin/pk` for development or `"$(brew --prefix)/bin/pk"` for the release.

For a local test, run `make check && make build`. To also commit and push the current branch to the public repository, invoke the [`$cp3r` skill](.agents/skills/cp3r/SKILL.md) in Codex.

Use `pk perseus` or its alias `pk proseus` for local commands. Other arguments go straight to `uc`. If `uc` is missing, doctor and passthrough download a checksum-verified private copy. An existing incompatible version keeps working for passthrough and fails doctor.

See the [CLI contract](docs/CLI.md) and [implementation plan](docs/PLAN.md).

See [global IAM](docs/IAM.md#global-iam) for passkeys, replicated storage and `pk perseus latency`.

## Back up IAM

Run `pk perseus backup iam.pk` to save a private, unencrypted snapshot on your computer. Keep it on encrypted storage. See [backup and restore](docs/IAM.md#back-up-and-restore-iam).

## Updating a cluster

GitHub Actions publishes tested ARM64 and AMD64 images for [IAM](https://github.com/orgs/saasak/packages/container/package/perseus-iam) and [Caddy](https://github.com/orgs/saasak/packages/container/package/perseus-caddy) on relevant pushes to main. Deployment stays under operator control.

```sh
pk perseus upgrade --check
pk perseus upgrade iam
```

Use `pk perseus upgrade caddy` for ingress only or `pk perseus upgrade` for both. See [release and recovery details](docs/IAM.md#releases-and-upgrades) before upgrading.

## Repository and worktrees

Monorepo: Go CLI, SvelteKit IAM application, versioned deployment bundles and integration contracts. These are separate deliverables maintained together.

```text
saasak/perseus/
├── perseus.main/       # main checkout and Git repository
└── perseus.next/       # optional sibling Git worktree
```

Use ordinary Git worktrees; no custom helper. Example from the main checkout:

```sh
git worktree add -b next ../perseus.next
```

## CLI releases

Push a stable semantic version tag such as `v0.1.1` on a tested main commit. The [release workflow](.github/workflows/cli.yml) tests the CLI, publishes four archives and checksums, verifies the GitHub asset digests and updates [the tap](https://github.com/saasak/homebrew-tap) using the tap-only SSH deploy key stored as `HOMEBREW_TAP_KEY`. Re-running a release checks existing assets before updating the formula. CLI tags leave IAM and Caddy images unchanged.
