# Perseus handover and implementation plan

Discussion snapshot: 24 December 2026. The [CLI contract](CLI.md) records milestone 1 decisions made after the discussion. The [IAM runbook](IAM.md) records the current implementation and its limits.

## Vision and boundaries

Perseus Kluster (`pk`) wraps uncloud to initialise and maintain its own cluster components: a small operator IAM and optional tools such as Rootprint and Mailpit. It can run independently in a homelab. Personal-first, open-source, usable by others.

## Decisions and requirements

- One monorepo, separate deliverables. Go CLI was the recommended direction; SvelteKit + Better Auth + SQLite for Cluster IAM is the chosen stack. Shell is appropriate for a tiny binary installer, not the orchestration core.
- CLI name `pk`. Pass through to `uc` for everything not strictly related to IAM and Perseus-owned components. Preserve arguments, interactive input, output, signals and exit codes. Reserve a clear namespace to avoid upstream command collisions; the reserved namespace is `pk perseus`.
- Install a compatible `uc` if missing. If already installed but incompatible, warn and do not overwrite. Block owned operations on unverified versions and keep passthrough available; never silently upgrade the user's installation.
- The wrapper installs IAM on the first cluster machine. Persistent SQLite data must survive redeployments. SQLite is single-instance here; do not imply automatic failover.
- Bootstrap a master operator through a command inside the cluster. SSH-based recovery must not depend on IAM, browser authentication or public DNS working.
- Cluster IAM handles identities, sessions, JIT account creation and explicit service-access grants. JIT provisioning is not automatic privilege assignment. A custom identity-provider project is outside this project's current scope; its eventual trust contract remains open.
- Register services with stable IDs and one or more domains. Assign service access to identities; groups may be added when justified. Caddy checks every managed app request through IAM. New services default to Allowed. Protected services require explicit grants. The dashboard and CLI change the policy without reloading Caddy.
- Protect Studio, Mailpit, observability and otherwise unauthenticated tools such as Solidcraft. Authentication alone does not give a downstream app a usable internal identity unless it supports that integration.
- Login and authentication callback routes must remain reachable without recursively requiring IAM authentication. Define an explicit policy for outages and revocation latency.
- Prefer native uncloud configuration and deployment conventions over forking uncloud or building a second scheduler. A thin CLI executing supported `uc` commands is the initial recommendation, not an embedded copy of its internals.

## DNS and ingress

A fully independent setup can initialise with `uc machine init ... --no-dns`, then set an externally managed cluster domain using `uc dns set cluster.example.com`. The latter is currently experimental; verify against the pinned version.

The user/provider configures `*.cluster.example.com` A/AAAA records to reachable ingress addresses. No Route53 or Uncloud DNS service is involved in this mode. `uc dns set` configures the base for newly generated ingress hostnames; it does not manage external records or rename existing endpoints.

Suggested addresses: `iam.cluster.example.com`, `rootprint.cluster.example.com`, `mail.cluster.example.com`. Keep IAM's external origin stable because callbacks and sessions depend on it. Wildcard DNS does not require a wildcard certificate: normal Caddy certificate issuance can cover individual reachable hostnames.

Alternative: retain managed Uncloud DNS (`*.id.uncld.dev`) and point custom CNAMEs to its generated hostnames. Declare every custom hostname in ingress configuration so Caddy routes it and obtains its certificate. Managed DNS is a cluster wildcard, not a DNS write per service.

A self-operated Uncloud DNS API, potentially hosted separately, is optional future work. Upstream currently uses Route53; Vercel DNS would need a backend adaptation or compatible implementation. A direct Vercel API integration is another option. Do not introduce either without settling the desired bootstrap UX.

## Service integration

Register each protected service and its domains independently. Apply access checks to the UI and privileged API routes. Audit the actual operator and keep application customer identities separate.

## Proposed repository shape

```text
cli/                 Go module and pk executable
apps/iam/            SvelteKit + Better Auth + SQLite
contracts/           Service registration/auth API definitions and fixtures
deploy/              Versioned Compose bundles and Caddy configuration
scripts/install.sh   Small CLI download/install entry point
docs/                Architecture, operations and contributor handover
```

Do not create empty framework scaffolds until the initial contracts and version choices are verified. No custom worktree tooling.

## Implementation sequence

### 1. Define the thin CLI boundary

Verify current uncloud version/commands and supported OS/architecture targets. Pick a collision-resistant namespace for Perseus commands. Specify config schema, version compatibility and bundle manifest. Implement argument passthrough and missing-uc detection first. Test interactive behavior, signals, exit codes and incompatible-version preservation.

### 2. Establish IAM and ingress contracts

Specify identity/session behavior, master bootstrap, service registration, grants and Caddy verification responses. Validate Better Auth integration and SQLite deployment constraints. Build one protected demo service before integrating another application. Include denial, revocation, spoofed headers, bypass paths and login-loop checks.

### 3. Deliver resumable cluster bootstrap

Compose the verified uncloud commands, chosen domain mode, persistent IAM deployment, master bootstrap and health checks. Re-read actual state before each mutation. A failed optional tool must not cause cluster reinitialisation, account reset or database replacement on retry. Do not print secrets.

### 4. Add optional tool bundles

Deploy Rootprint/Mailpit only when requested. Register their service domains and protect them before exposure. Verify the actual Rootprint deployment/configuration upstream; its wiring has not been researched or decided. Separate internal telemetry ingestion from human UI access policies.

### 5. Service integration and operational lifecycle

Expose a stable registration contract for application deployments. Document credential provisioning, per-service grants and auditing. Add explicit upgrades and SQLite-consistent backup/restore for Perseus-owned components. General machine/app operations continue through uc passthrough. No automatic broad cluster updater.

## Acceptance criteria

- One documented flow produces a usable IAM and protected tool independently.
- An existing uc installation is preserved; unrelated commands behave as uc would.
- Retrying bootstrap cannot replace persistent IAM data or duplicate the master account.
- An operator granted service A cannot access service B without its own grant.
- Restarting/redeploying IAM preserves accounts and grants.
- SSH recovery and tested backup restoration exist before calling the setup production-ready.
- 99.9% IAM availability is an objective, not a guarantee of the first-machine SQLite design.

## Source starting points (reverify current behavior)

- https://uncloud.run/docs/cli-reference/uc_machine_init/
- https://uncloud.run/docs/cli-reference/uc_dns_set/
- https://uncloud.run/docs/concepts/ingress/publishing-services/
- https://uncloud.run/docs/concepts/ingress/managing-caddy/
- https://uncloud.run/docs/cli-config-reference/
- https://github.com/psviderski/uncloud-dns
- https://www.better-auth.com/docs
- https://caddyserver.com/docs/caddyfile/directives/forward_auth

## Unanswered questions

- External wildcard DNS is the first mode. Provider automation and private ingress remain open.
- Existing-context deployment, SSH recovery and explicit grants for the master are implemented. A single-machine deployment was verified with Solidcraft.
- Identity-provider trust contract and how JIT provisioning will integrate while that provider is a separate project.
- Additional login factors, machine credentials and handling long-lived streams after revocation.
- Automated registration credentials and per-application API protection boundaries.
- Rootprint deployment shape, telemetry credentials and whether it is per-cluster.
- Backup target, retention, recovery time and upgrade/rollback policy; data migrations may prevent simple image rollback.
- Open-source license and public release process.
