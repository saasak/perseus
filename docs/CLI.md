# CLI contract

Only a literal first argument of `perseus` selects local commands. Local help requires no installation. Unknown local commands fail without contacting uncloud. All other invocations, including no arguments, global flags and help, replace the process with `uc`. The original arguments, environment, working directory and terminal descriptors pass through. No version probe runs on this path.

## Resolution and compatibility

1. Prefer the executable named `uc` on PATH. Reject implicit current-directory lookups and a link back to `pk`.
2. If missing, reuse `$XDG_DATA_HOME/perseus/uc/0.22.0/uc`. An unset or relative data root defaults to `$HOME/.local/share`. No PATH or shell edits are needed.
3. If both are missing, download the matching [uncloud v0.22.0 release](https://github.com/psviderski/uncloud/releases/tag/v0.22.0) for macOS or Linux on amd64 or arm64. Verify the archive against the SHA-256 pin in `cli/cmd/pk/install.go`, then publish a complete executable without overwriting an existing file. First use needs network access and a filesystem supporting hard links. For offline use put a trusted binary on PATH.

`pk perseus doctor` exits successfully only if `uc version -o json` reports exactly `0.22.0` in `Version`. Legacy `--version` output is diagnostic only. An unknown or incompatible version blocks Perseus operations with a warning. Select a compatible installation by prepending its directory to PATH. No automatic upgrades or fallback around a conflicting PATH installation.

The pinned binary's help confirms `machine init --no-dns` and experimental `dns set DOMAIN_NAME`. These commands remain passthrough. Doctor checks only the local CLI and makes no cluster changes.

## Configuration and bundle specification

Milestone 1 needs no configuration file. Cluster selection and connection settings stay with uncloud. The following v1 JSON formats are proposed for bootstrap and have no runtime reader yet.

| File | Required fields |
| --- | --- |
| Operator config | `schemaVersion` (integer 1), `context` (nonempty uncloud context name), `bundles` (array of unique bundle IDs and exact versions) |
| Bundle manifest | `schemaVersion` (integer 1), `id` (stable lowercase slug), `version` (exact semantic version), `ucVersion` (exact CLI version), `compose` (relative file), `images` (service names mapped to digest-pinned image references), `persistentVolumes` (array of unique volume names) |

Each config bundle entry contains only `id` and `version` matching a manifest. Reject unknown keys, duplicate IDs, unsupported schemas, mismatched versions and paths outside the bundle before mutation. Keep credentials out of both files. Persistent volume names must remain stable across upgrades. DNS mode, identity settings and recovery policy remain open in the [handover](PLAN.md).
