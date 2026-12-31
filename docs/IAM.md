# Cluster IAM and protected demo

The original deployment pins SQLite to one machine. Global IAM runs one instance per machine and persists JSON in Uncloud through Caddy. Existing deployments keep their storage mode on upgrade. The local demo uses a separate Compose project. The cluster bundle publishes only IAM.

## Local verification

From the checkout root, use Node 26.13.1 with npm, Python 3, Go 1.27.5+, Docker Compose, curl and OpenSSL.

```sh
npm ci --prefix apps/iam
make check
make check-ingress
```

The first suite starts the built SvelteKit handler against a temporary database and exercises the CLI with a simulated cluster. The ingress suite binds Caddy to loopback ports 8443 and 8083, trusts its temporary CA only for test requests and exercises a complete login over HTTPS. It exercises two IAM replicas against a shared test storage directory, cross-replica backup and restore, revocation, cached access during an outage and denial after expiry. It does not simulate a Corrosion partition. It removes its own randomly named Compose project and test volumes.

## Global IAM

Use matching images built from this checkout. For a new cluster, supply both immutable image references after the usual init arguments.

```sh
pk -c lab perseus init root@server first lab.example.com --global \
  --caddy-image "$CADDY_IMAGE" --iam-image "$IAM_IMAGE"
pk -c lab perseus latency
```

The second command reports the last 1,024 decisions in each category per Caddy process. Timing starts inside the gate and stops before the downstream app. Fallback includes the internal HTTP round trip to IAM. A dash means no samples.

- Sign in with your bootstrap password. Under **My apps**, choose **Add passkey** and save it in Bitwarden or another WebAuthn provider. Sign out and choose **Sign in with a passkey**. Keep the IAM hostname stable. SSH password reset also removes the operator’s passkeys.
- The [global manifest](../cli/cmd/pk/global.yaml) mounts only the private state socket directory. Reserve group 65532 for IAM. Every IAM machine needs Perseus Caddy and the Uncloud API socket on the same host. Existing file-based TLS storage stays in place when upgrading Caddy by image alone.
- Caddy holds the Uncloud lease during a state transaction. IAM materializes the JSON in memory using SQLite for Better Auth and SQL constraints. The 2 MiB state limit suits small clusters. Treat Caddy storage and the socket as secrets. State includes password hashes, signing keys and sessions. Backups exclude signing keys and sessions.
- Reads and changes require a majority of machines to agree on the state. A two-machine cluster needs both for fresh decisions. An interrupted write can still propagate, so check the result before retrying. Avoid simultaneous membership changes. Keep clocks synchronized.
- The gate refreshes every five seconds. Each signed policy expires 30 seconds after issuance. A stale read cannot extend that deadline. New protection, logout and revocation can take up to that long to reach a node. Existing streams stay open. Keep sensitive new routes offline until protection is verified.
- An existing replicated service cannot switch mode in place. Back up IAM, preserve the old volume, pause administration and upgrade Caddy first. Restore the backup into the new state via the private socket and verify policies before replacing the old service with the global manifest. Use the same origin. Keep traffic closed during cutover. Roll back with the old manifest and original volume only after accounting for changes since migration. Never bootstrap an empty replacement over a lost cluster.
- Global restore stages a temporary database in shared memory. Its pre-restore copy in the container’s /data directory is temporary. Keep an off-machine backup. Global upgrades create a private backup in the current directory.

## Global ingress and new clusters

The [image source](../deploy/caddy/) pins Caddy 2.11.9, uncloud storage and Cloudflare DNS. A small Caddyfile adapter patch prepends the named route selected by `perseus_iam` to each HTTP server after site sorting. The [global configuration](../deploy/caddy/global.Caddyfile) checks policy before generated ports and custom sites. A missing named route rejects the configuration. Review the patch and rerun the HTTP and HTTPS tests whenever Caddy changes.

The Docker build uses the checked-in Go dependency graph. Its preparation script patches disposable copies of Caddy and uncloud. Only the Unix socket connector is needed for storage. Omitting SSH and TCP keeps the machine daemon and registry out of the proxy. To audit the actual build, copy `deploy/caddy` to a temporary directory, run `sh prepare.sh` there and use `GOOS=linux GOARCH=arm64 CGO_ENABLED=0 govulncheck .`. Keep both upstream module checksums in `go.sum` when refreshing dependencies.

Build locally with `make build-caddy`. To release from a trusted checkout, authenticate Docker to GHCR and use a multi-platform Buildx builder with `make publish-caddy CADDY_RELEASE=2.11.9-pk.1` (example tag). This pushes an ARM64 and AMD64 manifest to `ghcr.io/saasak/perseus-caddy`. Set the package visibility to public for anonymous pulls or provide registry credentials to every machine. Use the published **index digest** from the final inspect output. Never substitute the local image ID.

For a **new** cluster only, run

```sh
pk -c lab perseus init root@host first cluster.example.com
```

The default is [v1.2.1](https://github.com/orgs/saasak/packages/container/package/perseus-caddy), pinned to `ghcr.io/saasak/perseus-caddy@sha256:d0642b9c5d35bf48a7530ad919636a790cf64d6413ce047015af13b4e36a30f2`. Override it with `--caddy-image IMAGE@sha256:DIGEST` for another verified release.

This runs machine init with uncloud 0.22.0, no default Caddy and no DNS reservation. It checks the machine, creates missing IAM storage, deploys and health-checks IAM, then proposes global Caddy deployment. Configure external DNS separately. At a terminal, `init` prompts for the first administrator’s email and password after Caddy deploys. With redirected stdin, create the administrator separately using `admin bootstrap`. After a partial failure inspect the machine and volume and resume with bootstrap. Never repeat init for recovery. Add machines with `pk -c lab machine add root@another-host`. Uncloud reuses the Caddy service specification subject to its placement restrictions.

## Releases and upgrades

Pushes to `main` that change [IAM](../.github/workflows/iam.yml) or [Caddy](../.github/workflows/caddy.yml) run the corresponding workflow. Editing the shared workflow runs both. Each runs IAM tests on both architectures and the HTTP/HTTPS integration suite on AMD64. After both native builds succeed, GHCR receives a multi-platform index tagged `v1.RUN.ATTEMPT`, `sha-COMMIT` and `stable`. Architecture-specific staging tags can appear before the complete release. The workflows use GitHub's repository token and have no cluster credentials.

Use the installed CLI with Docker Buildx and uncloud 0.22.0. Upgrades can run outside the checkout. Select the cluster with the usual uncloud flags or environment variables. Check the target first. The commands without `--check` apply immediately.

```sh
pk perseus upgrade --check
pk perseus upgrade iam
pk perseus upgrade caddy
pk perseus upgrade
```

The last command processes IAM then Caddy. Each step resolves `stable` to an index digest and skips unchanged images. IAM uses the embedded v1 service definition and preserves the machine, domain and named volume. Use this only for standard Perseus installations. Caddy retains its current global configuration and machine placement. A new image does not migrate custom Caddyfile rules. Review those separately when the global configuration changes.

IAM creates a private SQLite snapshot under `/data/pre-upgrade-*.sqlite` and checks its integrity before replacing the container. Store independent off-machine backups too. There is no automatic snapshot pruning. A single replica causes brief downtime while it restarts. The CLI checks the installed image and IAM health, or the first route of each Caddy HTTP server. On failure it attempts to restore the previous image of the failing component. A completed IAM upgrade remains in place if Caddy subsequently fails. Rollback never overwrites live database contents. An incompatible schema change may require manual recovery from a snapshot. Keep the previous image available until verification finishes.

## Existing uncloud cluster

The CLI embeds the IAM and global Caddy configuration. The [v1 bundle](../cli/cmd/pk/iam.yaml) uses the pinned public IAM image. The local test suite builds from source. The named context must connect over SSH, the selected first machine must be up, and uncloud Caddy must handle ingress. Point external wildcard DNS at reachable ingress addresses. Reserve the IAM and application subdomains. Check for service and domain conflicts before deploying. Replace the sample context, machine, domain and operator below. The database refuses a changed IAM origin.

Check storage first. Only create a volume for a **new installation**. If an existing volume is missing, investigate before continuing.

```sh
pk perseus doctor
pk --context lab machine ls -o json
pk --context lab volume ls --machine first
# New installations only
pk --context lab volume create perseus-iam-data --machine first
```

Review the native uncloud deployment plan when prompted.

```sh
pk -c lab perseus bootstrap first cluster.example.com
```

To install global ingress on an existing cluster, first review the current global Caddyfile, certificate storage, machine placement and any service-local authentication. Preserve required site settings and back up storage. Append `--caddy-image "$IMAGE"` to bootstrap to propose replacing the global config after IAM is healthy. Without the flag bootstrap leaves Caddy alone. The supplied config uses uncloud certificate storage. Avoid switching storage unintentionally.

**Migration order matters.** Verify global enforcement on a test hostname before removing any old service-local checks. An old second check may prompt again because the global gate removes IAM cookies. Schedule the change accordingly. Restore per-site protection before rolling back the global gate.

Bootstrap rechecks the machine and named volume on every run. It requests one replica with stop-first updates and checks the internal health endpoint. It never runs machine init, DNS commands, volume creation or password reset.

For an existing cluster, create the first administrator separately. At a terminal, enter a password of 12–128 characters twice. Scripts can pipe a single line to `admin bootstrap`, `admin add` or `admin reset`. Keep passwords out of arguments and environment variables.

```sh
pk -c lab perseus admin bootstrap admin@example.com
pk -c lab perseus protect 3d.cluster.example.com
pk -c lab perseus admin grant admin@example.com 3d.cluster.example.com
```

Sign in at `https://iam.cluster.example.com` and check the grant. Registration does not publish an application or change DNS. **Only deploy this template after verifying the global gate on every ingress machine.** It contains no local IAM check. From the repository root, to deploy the [Solidcraft route](../deploy/v1/solidcraft.yaml), set `PK_SOLIDCRAFT_IMAGE` to the verified image reference including its SHA-256 digest. Check the existing service for mounts and custom settings before using this stateless template. It targets the uncloud service named `solidcraft`.

```sh
export PK_SOLIDCRAFT_HOST=3d.cluster.example.com PK_MACHINE=first
pk --context lab deploy -f deploy/v1/solidcraft.yaml solidcraft
```

The route checks every request with IAM over the private uncloud network and removes cookies and Authorization before proxying to Solidcraft. Test anonymous denial, the browser redirect, authenticated assets and sign-out. Do not expose port 8080 directly. The CLI alias `pk proseus` also works.

Rerunning master bootstrap with the same email preserves credentials. A different master is rejected. Re-registering the same domain for another service fails. Registration accepts multiple space-separated hostnames. The master dashboard also supports creating local operators and adding or removing grants.

## Back up and restore IAM

From a computer with SSH access to the cluster, choose a new local filename.

```sh
pk -c lab perseus backup lab-iam.pk
```

This saves a consistent SQLite snapshot on the computer running `pk`. It includes operators, password hashes, public passkey credentials, grants, policies and listings. New exports and pre-restore copies exclude the signing secret and temporary login data. Older exports may contain both. Use an up-to-date CLI to restore either format. Back up application data, DNS and Caddy separately. The file is owner-only and **unencrypted**. Store it on an encrypted disk. The checksum detects damage but cannot prove who made the file. Restore only trusted backups.

### Restore a snapshot

1. Select the intended cluster and check `pk -c lab perseus apps`. Both commands need a healthy, single IAM replica with the same database schema and IAM hostname as the backup. No IAM login is needed. On a replacement machine, deploy IAM with the original domain first. Keep app routes offline until you have verified protection.
2. Pause administration and tell operators they’ll need to sign in again. Restoring replaces accounts, passwords, suspensions, grants and service settings with the saved versions. It can reinstate previously revoked access. If only a password was lost, use [reset](#recovery) instead.
3. Confirm the destination by typing its IAM hostname.

```sh
pk -c lab perseus restore lab-iam.pk --confirm iam.lab.example.com
pk -c lab perseus apps
```

4. Sign in with the saved credentials. Check grants, suspensions and every protected hostname before reopening routes. Existing streams can stay open until disconnected.

The command refuses a restore that would make a currently protected hostname public. Use a newer backup or review those hosts with their routes offline. It also checks the origin, checksum, schema, SQLite integrity and administrator account. It saves the previous state in `/data/pre-restore-*.pk` on the IAM volume before changing rows in one transaction. A failed transaction leaves the original data intact. The destination keeps its signing secret. Sessions, challenges and tickets are cleared. If the connection drops or the final health check fails, inspect the cluster before retrying.

To retrieve a pre-restore file, replace the filename below with the path printed during restore. Use a fresh local path. The earlier `pre-upgrade-*.sqlite` files are raw SQLite snapshots and cannot be passed directly to `pk perseus restore`.

```sh
(umask 077; set -C; pk -c lab exec -T perseus-iam cat /data/pre-restore-ID.pk > previous.pk)
```

## Recovery

With a working SSH context, run `pk -c lab perseus admin reset admin@example.com` to replace a lost password and invalidate sessions for that identity. Use `add EMAIL` to create another operator. To restore access without the web UI, use `grant EMAIL SERVICE` or `revoke EMAIL SERVICE`. These commands run inside the service via `uc exec -T` and require neither DNS nor an IAM session.

If the web process is down, SSH to the machine. Check that the existing volume is present with `docker volume inspect perseus-iam-data` and identify the installed image with `docker inspect` on the existing IAM container. With the service stopped and the original volume confirmed, set `installed_image_id` to that image ID and use the original origin. Never guess a volume name. Docker may create a blank volume.

```sh
read -rs password
printf '%s\n' "$password" | docker run --rm -i --network none \
  --mount type=volume,source=perseus-iam-data,target=/data \
  -e ORIGIN=https://iam.cluster.example.com "$installed_image_id" \
  node admin.js reset admin@example.com
unset password
```

## Dashboard

**My apps** lists the visible applications available to the signed-in operator. Only the master sees **Services** and **Operators**. Each list is searchable. Selecting an entry opens its own page, and the URL can be bookmarked.

In **Services**, choose **Register service** and enter the hostnames. The first hostname becomes the ID unless you specify one. To add an alias, select an existing service and choose **Add domains**. New registrations default to Allowed. Select Protected during registration to require a grant immediately. Every domain added to an existing service inherits its policy and grants. Registration leaves DNS and routing unchanged. Use **Edit listing** to rename or hide the launcher link.

In **Operators**, choose **Add operator**, set the initial credentials and deliver them securely. No invitation email is sent. Grant or revoke access from either the operator or the service page. Session counts reflect the last page load.

- **End sessions** signs the operator out on all devices. They can sign in again.
- **Suspend operator** ends sessions and blocks new logins. Existing grants are retained. Allowed services are still public.
- **Restore operator** enables sign-in with the existing password. Old sessions stay invalid.

These actions cannot target the master. Password recovery remains available over SSH. Existing open streams may remain active until disconnected.

```sh
pk perseus admin signout operator@example.com
pk perseus admin suspend operator@example.com
pk perseus admin resume operator@example.com
```

## Service access

With global ingress installed, Caddy checks every application request and delegates cache misses to `/verify`. A valid unregistered hostname is Allowed by default. Caddy still needs a matching site to serve an app. Register every hostname and alias that should be protected. IAM does no service discovery.

- **Allowed** is the default for new registrations. Anyone can reach the app without an IAM login. The app can still enforce its own login.
- **Protected** requires a session and service grant. Services registered before this upgrade remain Protected.

Change the policy under **Services** on the selected service’s page or use the CLI. The setting covers every alias and leaves grants intact. No Caddy reload is needed. Both modes fail closed when the cache expires and IAM is unavailable. No URL bypasses are configured.

```sh
pk -c lab perseus protect reports.cluster.example.com
pk -c lab perseus admin grant admin@example.com reports.cluster.example.com
pk -c lab perseus allow reports.cluster.example.com
pk -c lab perseus apps
```

The first `protect` registers the hostname as Protected in one transaction. Use a hostname without a scheme, port or path. Any alias or the service ID works for policy changes, grants, revocations and listings. An unknown hostname is already Allowed, so `allow` leaves it unregistered.

To group two new hostnames under a short ID, run

```sh
pk -c lab perseus protect charts.cluster.example.com --service charts
pk -c lab perseus protect graphs.cluster.example.com --service charts
```

If the group is Allowed, protect it first. You can also add aliases under **Services → Add domains**. Adding domains with `register` preserves the existing mode. Allowed requests perform one prepared lookup in the local SQLite file without loading user sessions.

## Access contract

- Only the IAM page, login, logout, management endpoint and static assets are public on the IAM hostname. Better Auth runs server-side. Public sign-up is disabled. Management checks both the exact Origin and live master session. Protected apps require explicit service grants, including for the master.
- The global gate strips incoming identity headers and supplies the request hostname for Caddy's internal `GET /verify`. Allowed requests return 204 without an identity. Protected requests return 204 with `X-Perseus-Operator` after authentication and a grant check. Missing grants return 403. Legacy per-site checks reject unregistered hosts. The global gate preserves native app credentials and removes IAM access and proof cookies before proxying. Unauthenticated non-browser requests to protected services return 401. Failed checks never reach the protected handler.
- HTML GETs start a five-minute login challenge. An opaque, single-use callback code is bound to the host, a browser proof cookie and the IAM session. Successful callbacks return to the service root. IAM and service cookies are host-only, Secure, HttpOnly and SameSite=Lax. The eight-hour session issues a host-bound five-minute signed proof. Later requests can use its handle while the signed snapshot confirms that it is still active. Caddy checks the grant and session on each request. Already-open streams are not terminated.
- Keep IAM's internal endpoint and downstream listeners inaccessible to untrusted clients. Never accept identity headers from direct connections. Do not log callback queries or credentials. A downstream app still needs its own CSRF defenses, identity integration and permissions.
- In pinned mode SQLite contains the authentication secret and password hashes. Protect the volume as a secret. The session lookup and recovery command depend on the pinned Better Auth schema. Run the integration suites before upgrades.

See [Better Auth SQLite](https://www.better-auth.com/docs/adapters/sqlite), [Caddy forward_auth](https://caddyserver.com/docs/caddyfile/directives/forward_auth) and [uncloud custom ingress](https://uncloud.run/docs/concepts/ingress/publishing-services/).

### Solidcraft browser sessions

The protected hostname uses a network-only service worker. The upstream offline worker treats the IAM callback as an application asset, which can return a cached 503 after signing out and back in. It could also serve an offline build without a current grant. The replacement worker at `/sw.js` passes through the same access check. It removes Solidcraft's versioned app caches and page-to-build mapping, leaving project storage alone. Offline launch is disabled.

Verify changes in a browser profile that already loaded Solidcraft. Open the root URL, sign in, wait for the editor canvas, reload, sign out at IAM and open the root again. A new login must reach the editor through the callback. Check that unauthenticated bundle requests still return 401. A first visit in a clean browser alone does not exercise this case.

## Launcher and access API

IAM lists only services registered explicitly. Configure Caddy during application deployment, then register the domain and grant access. No discovery, cluster socket or route management runs in IAM. The launcher shows each visible Allowed hostname and the Protected hosts granted to the signed-in operator. Changing a listing affects all domains of the service. Hide removes the links while preserving access. Revoke removes access for that operator on Protected services.

```sh
pk -c lab perseus apps
pk -c lab perseus admin listing solidcraft show SolidCraft
pk -c lab perseus admin listing solidcraft hide SolidCraft
```

With a live browser session, `GET /manage` returns the signed-in operator's launcher as JSON. Master-only `POST /manage` accepts HTML form fields or JSON. Supply the exact IAM Origin and the session cookie. JSON success returns `{"ok":true}`. Example request bodies follow.

```json
{"action":"create-service","service":"reports","domains":"reports.cluster.example.com"}
{"action":"add-domains","service":"reports","domains":"charts.cluster.example.com"}
{"action":"policy","service":"reports","mode":"protected"}
{"action":"listing","service":"reports","mode":"show","name":"Reports"}
{"action":"grant","email":"operator@example.com","service":"reports"}
{"action":"revoke","email":"operator@example.com","service":"reports"}
{"action":"signout","email":"operator@example.com"}
{"action":"suspend","email":"operator@example.com"}
{"action":"resume","email":"operator@example.com"}
```

The original `register` action still accepts a new or existing service ID. Use `create-service` to reject duplicate IDs and `add-domains` to require an existing service.

The SSH CLI shares the same server-side operations and remains available independently of browser authentication.
