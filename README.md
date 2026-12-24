# Perseus Kluster

Perseus internally. Public name **Perseus Kluster**. CLI **`pk`**.

A small layer over uncloud that bootstraps a cluster with operator identity, protected tools and optional observability. Personal-first, open-source and usable by others.

The first milestone implements the Go CLI, uncloud passthrough and compatibility checks. IAM and cluster bootstrap are still planned.

## Try the CLI

Use Go 1.26 or later on macOS or Linux, amd64 or arm64.

```sh
make check
make build
pk perseus help
pk perseus doctor
pk --help
```

Run `make` or `make build` from the repository root to rebuild and install `pk` into `~/.local/bin`. Include that directory on PATH. Use `make compile` to build only `cli/bin/pk`.

For a local test, run `make check && make build`. To also commit and push the current branch to the public repository, invoke the [`$cp3r` skill](.agents/skills/cp3r/SKILL.md) in Codex.

Only `pk perseus` is reserved. Other arguments go straight to `uc`. If `uc` is missing, doctor and passthrough download a checksum-verified private copy. An existing incompatible version keeps working for passthrough and fails doctor.

See the [CLI contract](docs/CLI.md) and [implementation plan](docs/PLAN.md).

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

No license or tagged release has been issued yet.
