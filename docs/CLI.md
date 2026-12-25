# CLI contract

A standalone `pk --version` reports the CLI tag or `pk dev` without resolving uncloud. Use `pk version` to query uncloud. The first command `perseus` or `proseus` selects local commands. Local help requires no installation. Unknown local commands fail without contacting uncloud. All other invocations, including no arguments and help, replace the process with `uc`. The original arguments, environment, working directory and terminal descriptors pass through. No version probe runs on this path.

## Resolution and compatibility

1. Prefer the executable named `uc` on PATH. Reject implicit current-directory lookups and a link back to `pk`.
2. If missing, reuse `$XDG_DATA_HOME/perseus/uc/0.22.0/uc`. An unset or relative data root defaults to `$HOME/.local/share`. No PATH or shell edits are needed.
3. If both are missing, download the matching [uncloud v0.22.0 release](https://github.com/psviderski/uncloud/releases/tag/v0.22.0) for macOS or Linux on amd64 or arm64. Verify the archive against the SHA-256 pin in `cli/cmd/pk/install.go`, then publish a complete executable without overwriting an existing file. First use needs network access and a filesystem supporting hard links. For offline use put a trusted binary on PATH.

`pk perseus doctor` exits successfully only if `uc version -o json` reports exactly `0.22.0` in `Version`. Legacy `--version` output is diagnostic only. An unknown or incompatible version blocks Perseus operations with a warning. Select a compatible installation by prepending its directory to PATH. No automatic upgrades or fallback around a conflicting PATH installation.

The pinned binary's help confirms `machine init --no-dns` and experimental `dns set DOMAIN_NAME`. These commands remain passthrough. Doctor checks only the local CLI and makes no cluster changes.

## IAM

`pk -c NAME perseus init USER@HOST MACHINE BASE_DOMAIN [--caddy-image IMAGE@sha256:DIGEST]` creates a new cluster with global IAM ingress. In a terminal it also asks for the first administrator’s email and password. To finish later, run `pk -c NAME perseus admin bootstrap EMAIL`. Use the [new cluster procedure](IAM.md#global-ingress-and-new-clusters). Native `pk machine init` and `pk machine add` remain uncloud passthrough commands.

`pk perseus bootstrap MACHINE BASE_DOMAIN [--caddy-image IMAGE@sha256:DIGEST]` deploys the embedded [v1 bundle](../deploy/v1/compose.yaml) from any directory. Keep `cli/cmd/pk/global.Caddyfile` in sync with `deploy/caddy/global.Caddyfile`. The CLI tests check that they match. `pk perseus admin COMMAND ARGS...` runs the server-side administration command. Both require compatible uncloud and use its current context by default. Pass `--context NAME` (`-c NAME`) or `--connect ADDRESS` before or after the Perseus command. The CLI forwards these options and `--uncloud-config` directly to uc, which resolves `UNCLOUD_CONTEXT`, `UNCLOUD_CONNECT` and `UNCLOUD_CONFIG` as usual. For example, `pk perseus apps` and `pk -c lab perseus apps` select the current and lab contexts respectively. See [setup and recovery](IAM.md).

Use `pk perseus protect HOST` to register a hostname and require sign-in. Grant access with `pk perseus admin grant EMAIL HOST`. Run `pk perseus allow HOST` to restore public access. Existing service IDs still work. Use `pk perseus protect HOST --service ID` to group hostnames under one policy and set of grants.

## IAM backups

`pk perseus backup FILE` saves an owner-only, unencrypted IAM snapshot locally. `pk perseus restore FILE --confirm IAM_HOST` replaces IAM data and invalidates sessions. Read the [recovery procedure](IAM.md#back-up-and-restore-iam) before restoring.

## Upgrades

`pk perseus upgrade [iam|caddy] [--check]` compares deployed images with the corresponding GHCR stable manifests using Docker Buildx. Specify `--check` for a read-only comparison. Without it, the CLI applies changes immediately. See [releases and upgrades](IAM.md#releases-and-upgrades).

## Configuration and bundle specification

Milestone 1 needs no configuration file. Cluster selection and connection settings stay with uncloud. The following v1 JSON formats are proposed for bootstrap and have no runtime reader yet.

| File | Required fields |
| --- | --- |
| Operator config | `schemaVersion` (integer 1), `context` (nonempty uncloud context name), `bundles` (array of unique bundle IDs and exact versions) |
| Bundle manifest | `schemaVersion` (integer 1), `id` (stable lowercase slug), `version` (exact semantic version), `ucVersion` (exact CLI version), `compose` (relative file), `images` (service names mapped to digest-pinned image references), `persistentVolumes` (array of unique volume names) |

Each config bundle entry contains only `id` and `version` matching a manifest. Reject unknown keys, duplicate IDs, unsupported schemas, mismatched versions and paths outside the bundle before mutation. Keep credentials out of both files. Persistent volume names must remain stable across upgrades. DNS mode, identity settings and recovery policy remain open in the [handover](PLAN.md).
