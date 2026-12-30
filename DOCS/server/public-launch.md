# Public portal and VPS deployment

This document is an append-only deployment ledger: initial setup and older
feature descriptions reflect their recorded dates. Use [current state](../current-state.md)
for the latest verified release and [website feature status](website-feature-status.md)
for the reconciled implementation matrix. Hidden Valley access is documented
separately; its current server/data implementation is included in the latest release.

Production uses [Compose](#compose-deployment). The native game and player API units are historical.
The host still runs Caddy, `wyd-channels.service` and the log reader under systemd.
The owner disabled `wyd-backup.timer` on the test server on 2026-12-22. Enable it before launch.

Dated release records are in the [public launch history](public-launch-history.md).

## Launch content

Use [qa-content.json](../../tools/deployment/qa-content.json) for excluded template filenames, runtime names and reserved item IDs.
Keep the beta generators, names and catalog rows in source. Never assign reserved IDs to production items.
The VPS builder excludes the templates before copying runtime files. It filters catalog names, item definitions and volatile actions in staging.
Both release modes check the staged data with the Go loaders. Full releases export the portal catalog from the same staged tables.
Use the [launcher procedure](../client/launcher.md) for matching client assets.
Before activation, check current inventories, storage, overrides and shop records for reserved IDs.
Stop on existing ownership and resolve it explicitly. The filter does not migrate player state.
Keep beta assets and generator overlays on isolated QA installations.

## Compose recovery

Use [recover.py](../../tools/deployment/vps/compose/recover.py) from the reviewed deployment tools for application and portal recovery.
Retain the adjacent parent script `vps/publish-patch.py` for feed validation.
Keep the mandatory launcher feed unchanged. An older release with a lower admission revision is incompatible.
Prepare an approved full release matching the published patch, its prices and the current database schema.
Use the full committed-source manifest from `Build-VpsRelease.ps1`. Earlier full manifests with schema 2 remain valid.
Before activating a writer with fractional deadlines, verify a [compatible rollback reader](operations.md#equipment-and-effect-deadlines).
Keep the expanded `game/` and `web/` under one directory in `/srv/wyd-go/releases/`.
Use the independently approved release manifest digest, patch digest and local image ID.
Confirm a usable database backup and maintenance authority before stopping applications.
Keep the original activation failure and recovery result in separate logs.

```sh
python3 -I -B /srv/wyd-go/deployment/compose/recover.py \
  --release "$release" --manifest "$manifest" --approved "$manifest_sha256" \
  --image "$compatible_image" --image-id "$image_id" --patch-hash "$patch_sha256"
```

The default command checks current state. Append `--apply` only with explicit authorization to switch portals and restart applications.
Run without exported Compose image or state overrides. The command locks patch publication throughout recovery.
It verifies local and public feeds, the published ZIP, both web roots, all application images, catalog sources and item prices.
For each client catalog, it uses the newest matching entry in the published feed.
It checks every archive needed for that lookup against both public download routes.
Recovery stops if the feed cannot establish all three client catalogs.
It checks the game and API binaries, both channel heartbeats, staff and player sockets, and public readiness.
It preserves the replaced portal and environment under the printed recovery directory.
Exit 93 reports incomplete recovery and the failing phase. Inspect actual state before retrying.
With `COMPOSE_PROFILES=payments`, it also checks the [payment service](#payment-service) and starts it last.
A failure of that service leaves the game and portals recovered, with exit 93.
For a release without `wyd-payment-api`, it stops the service and removes the profile.
The command leaves PostgreSQL running and does not restore data. Use the separate backup procedure for database recovery.

## Compose deployment

The Compose migration is `MODERNIZACAO_COMPATIVEL`. It keeps the client
protocol and both channel IDs. The production project is `wyd`.
Use the [release receipt](../../.agents/research/release-history.md#docker-compose-and-patch-48203--2026-12-11)
for its image, configuration and verification.

- Run `Build-VpsRelease.ps1 -SourceCommit <commit>` to build the portal and server from the reviewed source. Copy `release/game/` as
  `game/` into an empty Docker build context. Use `compose/Dockerfile` from
  `tools/deployment/vps/` and record the archive hash and image digest.
- Keep an off-host copy of the launcher feed, `SrvCont.htm`, and ZIPs. Retain the
  externally hosted full-client archive. The baseline `notice.txt` row names
  the full-client reset marker. Restore the verified feed, ZIPs, and notice
  to `/srv/wyd-go/patch` on a fresh host. The publisher and Caddy HTTPS listener use this path.
- Keep `vps/compose/` alongside the rest of `vps/`. Install the `vps/` files
  at `/srv/wyd-go/deployment/` and expand the selected release at
  `/srv/wyd-go/current/`. Run `prepare-state.sh` with the absolute target
  `/srv/wyd-go/compose`, expanded release, and verified `SrvCont.htm` inventory.
  Put `WYD_STATE_ROOT` and `WYD_IMAGE` in `compose/release.env`. Set
  `WYD_POSTGRES_IMAGE` to the tested PostgreSQL 18 image digest. Use
  `WYD_GAME_BIND=127.0.0.1` for an isolated host rehearsal.
- Before installing host units, check UID/GID availability. The game user
  and group use `10048`. Create the host group `wyd-proxy` with GID `10050`.
  The API writes guild marks as `10049`. Add `wyd-proxy` to Caddy's
  supplemental groups for the HTTP relay directory on a new host. On the
  existing VPS, grant the Caddy user access with an ACL. The relays share their target's
  network namespace and reach its loopback HTTP listener. Caddy talks to the
  relays through Unix sockets. This retains the existing loopback proxy trust
  and leaves the admin and API TCP ports unpublished.
- Install the host `wyd-log-reader.service` and `.socket`. Prepare state before generating their Compose overrides.
  From the Compose directory, run `bash render-log-reader.sh "$WYD_STATE_ROOT" "$WYD_IMAGE" "$new_directory"`.
  Use the same local image as channel one. Keep the image user unchanged in Compose.
  The generator checks UID/GID 10048 against the host account, primary group and socket directory.
  Install the two generated files as `10-compose.conf` under the respective service and socket drop-in directories.
  Inspect the effective socket path, group, mode 0660 and service argument `-allow-user` on Linux staging.
  Verify game reads succeed and unrelated local users cannot read. Set journal retention. The helper reads fixed Compose tags for the game and player API.
  The helper still reads the backup service by its systemd unit. Install the
  Compose backup service and the existing timer together. Install the Compose
  `backup.sh` as `/usr/local/sbin/wyd-compose-backup`. Install
  `backup_recovery.py` and `backup_drive.py` under `/usr/local/lib/wyd-go/`.
  Provision the root-only `/var/backups/wyd-go` directory. Rehearse a dump and restore.
- Import the generated `config/wyd-site.caddy` from the host Caddyfile. Validate
  the Caddy configuration before loading it. Serve `/patch/` over HTTPS and
  keep the staff proxy authorization. Channel 1 prepares the schema.
  Its container check uses the local panel `/healthz`. The staff panel
  `/readyz` waits for both channels. Apply player-role grants before starting the player API.
- Validate Compose with `docker compose --env-file /srv/wyd-go/compose/release.env -f /srv/wyd-go/deployment/compose/compose.yaml config --quiet`.
  Use the same options for the isolated `up --wait` rehearsal. Verify API
  readiness, both channels, database ownership, socket permissions, the
  original client IP, host journal queries, and shutdown persistence.

### Candidate host measurement

Measure a new host before the migration, and before its refund period ends.
Copy `tools/deployment/vps/check_host.py` to the host. It installs nothing and sends nothing.
Run it in the evening, when other customers use the host. Run it again for a full day.

```sh
python3 check_host.py --minutes 60 --directory /srv
```

| Measurement | Initial limit | Meaning |
| --- | --- | --- |
| Processors and memory | 4 and 7.5 GiB | The minimum of the [launch plan](../launch-plan.md#lp-10--protected-production-host) |
| Steal, 95% of the rounds | 3% | The host gives processor time to other customers |
| Speed with all processors busy | 0.4 of one busy processor | A lower value shows an overloaded host. Two threads of one core give about 0.5 |
| Flush of 8 KiB, p99 | 10 ms | Each critical write waits for this flush |

These limits are operator values, not measured needs. The tool does not measure network latency or attack protection.
Measure the latency from the networks of several players. Get the protection terms in writing.

### Channel stop, restart and boot

`MODERNIZACAO_COMPATIVEL`. Both channels use `restart: on-failure`:

| Event | Result |
| --- | --- |
| Staff shutdown, exit `0` | Both channels stay stopped. The staff panel is offline. |
| Staff restart, exit `75` | Docker starts both channels again. |
| Crash or incomplete drain | Docker starts the channel again. |
| Host or Docker start | `wyd-channels.service` starts the channels, except after a completed staff shutdown. |

Start both channels after a shutdown:

```sh
sudo bash /srv/wyd-go/deployment/compose/start-channels.sh \
  /srv/wyd-go/deployment/compose/compose.yaml /srv/wyd-go/compose/release.env
```

Docker does not resume a cleanly stopped `on-failure` container when the engine starts.
Install and enable `compose/wyd-channels.service` together with this Compose file.
Its `--boot` mode compares the last completed maintenance plan with the channel start time.
An operator start after the shutdown permits later boot starts.

The staff and player relays share their target's network namespace. A restarted target gets a new one.
[relay.sh](../../tools/deployment/vps/compose/relay.sh) exits after four failed probes, so Docker starts it in the current namespace.
Install `relay.sh` beside the Compose file. The panel can take about 30 seconds to return after a restart.

**AUTOMATED TESTED.** `test_compose_channels.py` covers the policy, boot hold and relay exits.
A local Compose fixture with PostgreSQL 18 reproduced the stale relay and the unwanted start after exit `0`.
It then passed shutdown, restart, held boot and operator start.
The VPS runs this configuration since 2026-12-22. A killed channel restarted, and the panel returned after 14 seconds.
Both channels stayed stopped after exit `0`. `wyd-channels.service` then started them.
A staff panel shutdown and a full host reboot remain unverified on the VPS.

The `prepare-state.sh` target must be empty. The script validates the existing publisher feed.
It installs `SrvCont.htm` from the inventory and generates local database credentials
and a staff PIN. Keep `private/` out of the archive and Git. Enter the valid
Turnstile secret without echo during authorized setup. Use an isolated
credential for the rehearsal. Test real Turnstile verification separately.

### Client address behind Cloudflare

`MODERNIZACAO_COMPATIVEL`. Registration and sign-in quotas use the address in `X-Forwarded-For`.
[wyd-site.caddy](../../tools/deployment/vps/wyd-site.caddy) sets one address for the staff panel, player API and guild marks:

- A peer in the [Cloudflare networks](https://www.cloudflare.com/ips/) supplies the visitor in `CF-Connecting-IP`.
- Any other peer keeps its own address. Caddy ignores the headers it sends.

Compare the network list with the published list before each Caddy change. A missing network
makes its visitors share one quota. Regenerate the Compose copy from the reviewed source before loading it.

**AUTOMATED TESTED.** `test_caddy_client_address.py` sends IPv4, IPv6, forged and missing headers through Caddy 2.11.9.
Set `WYD_TEST_CADDY` when `caddy` is not in `PATH`. Without Caddy, the live cases skip.
The VPS loaded this rule on 2026-12-22. A capture at the player API showed the real visitor address through Cloudflare.
A direct request with forged headers kept its peer address.

### Payment service

`EXTENSAO_COORDENADA`. The Compose profile `payments` is off by default. The [payment contract](../protocol/donate-payments.md) owns its behavior.
Without the profile, the stack starts without `payment.env` and the payment routes return 502.

Prepare these items before you enable it:

1. Activate a game release with `wyd-payment-api`. Its database must have the schema version of that release.
2. Install the matching deployment files at `/srv/wyd-go/deployment/`. Compose 2.24 or later is necessary.
3. Check that UID 10051 is free on the host.
4. Install [`payment-packages.json`](../../tools/deployment/vps/payment-packages.json) at `/srv/wyd-go/compose/config/` with mode 0644.
   `prepare-state.sh` installs it in a new state.
5. Generate `config/wyd-site.caddy` again from the reviewed source.
   Map `127.0.0.1:8084` to `unix//srv/wyd-go/compose/proxy/payment.sock`. Validate it before you load it.

Run the script as root. It asks for the provider key and the optional webhook secret without echo:

```sh
sudo bash /srv/wyd-go/deployment/compose/enable-payments.sh \
  /srv/wyd-go/deployment/compose/compose.yaml /srv/wyd-go/compose/release.env test Account1,Account2
```

Use `live` without accounts for real payments. Run the script again to replace the keys. Each run also replaces the database password.
Run it again after each new database volume. The new volume has the earlier password, so the payment service cannot connect.
The script writes `private/payment.env` with mode 0600, applies
[`payment-privileges.sql`](../../tools/deployment/vps/payment-privileges.sql) and starts only the payment services.
It does not restart the channels. After a successful start it writes `COMPOSE_PROFILES=payments` in `release.env`.
Read the log with `journalctl CONTAINER_TAG=wyd-compose-payment`.

To stop payments, run this command. Then delete the line `COMPOSE_PROFILES=payments` from `release.env`.

```sh
sudo docker compose --env-file /srv/wyd-go/compose/release.env \
  -f /srv/wyd-go/deployment/compose/compose.yaml --profile payments stop payment-socket payment
```

A backup contains grants to `wyd_payment`. Create that role on a host before you restore the backup.

**AUTOMATED TESTED** with stub commands, PostgreSQL 16, Caddy 2.11.9 and `docker compose config`. No container was started.

## Scope and release gates

The public origin is `https://wyd.forjago.com`. Cloudflare holds the authoritative DNS
and proxies the web records to the VPS at `46.224.58.209`. The game ports use that address directly.
This is the same VPS as Forjago/app-td; that application's Docker database and Caddy host remain
unchanged. WYD runs in its own Compose project. Its PostgreSQL 18 container
has no published port. See [current state](../current-state.md#public-portal-and-launcher-routes).

This batch is `MODERNIZACAO_COMPATIVEL`: the public HTTP API is new, but game
account payloads, password hashing, the native credential limits and wire
packets remain unchanged. No client or historical binary is patched here.
The initial database was created empty; no local accounts, characters, guild
registry, staff credentials or test accounts were imported. This is an initial
installation decision, not a claim that the live database is still empty.

The game listeners are public on TCP ports 8281 and 8282, and
the distributed `serverlist.bin` points every channel at `46.224.58.209`. The
VPS never serves the game client: outbound traffic is a cost, so the full
client is distributed through an external Google Drive link; the VPS serves
only the small incremental patches of the [launcher](../client/launcher.md).
The download page links that package through `clientRelease` in
`web/portal/src/data/public-content.ts`.
The site theme reuses 7.48 NewUI textures exported by
`tools/client-assets/export_portal_ui.py`.
The exporter checks the WT10 headers, pixel lengths, crop bounds and logo heights.
It verifies all five PNGs under `build/temporary/portal-ui/` before replacing any output.
If a replacement fails, the exporter restores earlier files. If restoration fails, use the backup path in the error.
The web CI job checks artwork against the tracked PNGs in an isolated folder.
It builds the catalog and portal before running `npm test` and the two administration scripts.
Do not describe this deployment as a global client/server release: package
licensing and content review, the outstanding English migration and
critical-persistence recovery gates, and an actual remote game session remain
open. Automated checks do not mean `CLIENT_TESTED`.

## Website and HTTP contract v1

Only the player and registration pages include the shared player script.
Keep verification errors visible until verification recovers.
Enable logout independently of profile loading. Keep logout feedback separate from profile results.
Start one session list read when the account view opens. Read Cargo only on demand.
Hide the guild panel for confirmed absence. Offer manual retry after service failures.
Public guild profiles resolve relationships in the validated snapshot without a per-request lookup map.
News numbers use positive safe decimal integers. Dates must round-trip through UTC. Categories use the same plain-text check as titles.

Static Astro routes include `/`, `/register/`, `/player/`, `/ranking/`,
`/forgot-password/`, `/new-password/`, `/donate/`, `/guilds/`, `/guild-profile/`,
`/download/`, `/play/` and its guides, `/news/` and its articles,
`/changelog/`, `/roadmap/`, and `/client-manifest.json`.
The public and player HTML routes also have Brazilian Portuguese pages under `/pt/`.
Caddy applies the same Turnstile policy to `/register/`, `/player/`, `/forgot-password/`, and their Portuguese equivalents.
The localized guild profile uses `/pt/guild-profile/?name=<name>`.
The client maps the legacy `/SrvCont.htm` suffix in `serverlist.bin` to `/api/v1/channel-status` on the same origin.
Keep the old file for previous clients. Custom endpoints must serve the current contract.

The integrated panel serves uncached plain text. Marker `-101` precedes nine triples in channel order, starting at channel one.
Each triple reports admitted socket count, configured connection limit and sample time in seconds since Unix second 1700000000.
A missing channel returns `-1 0 0`. Each listener samples every five seconds outside the world loop.
Separate processes exchange samples through PostgreSQL topic `wyd_channel_capacity_v1`. Only configured peers supply remote observations.
The client requires clocks in sync. Future samples and samples aged 15 seconds or more are unknown.
Both lists hide unknown bars and show a question mark. Login remains advisory. Transfer selection requires a fresh available slot.
Listener and account checks retain final authority. A free socket does not guarantee admission.
Check the public route and both channel samples before activation.

Caddy rejects `/debug/*` and proxies `/api/player/*` to the
player service. The staff panel is published at `https://wyd.forjago.com/admin/`:
Caddy proxies `/admin` and `/api/v1/*` to the game process's integrated panel,
which listens only on `127.0.0.1:8082` (`web_admin_origin`,
`web_admin_trusted_proxies`). Sign-in needs the game password plus the PIN
`WYD_ADMIN_PIN`, exactly six ASCII digits (leading zeroes are valid), generated
once in root-only `/srv/wyd-go/compose/private/channel1.env`
(`admin_access_pin_env`); capabilities come from the versioned
`tools/deployment/vps/staff.json`, installed as `/srv/wyd-go/compose/config/staff.json`
(at most 32 capabilities per account). Sessions use a `__Host-` Secure cookie, CSRF
tokens and exact Host/Origin checks; cross-origin POSTs are rejected. Serve
launcher patches and guild files under `/patch/` over HTTPS. The HTTP listener
redirects all paths to the official HTTPS host with status 308.

The public pages and staff panel share `wyd-theme.css`: charcoal surfaces,
muted gold accents, modern typography and existing 7.48 logo/stone textures.
The anonymous staff page contains only sign-in and a public registration link;
staff navigation and administrative account creation remain hidden until
authentication. Hiding controls is presentation only: existing API permission,
PIN, CSRF, origin and session checks remain authoritative. Public player
registration does not require the staff PIN.

| Method and path | Authorization and response |
| --- | --- |
| GET `/api/player/v1/session` | Anonymous session bootstrap or current identity; CSRF token, version 1 |
| POST `/api/player/v1/accounts` | CSRF session and server-validated Turnstile token; create an empty game account, no automatic login |
| POST `/api/player/v1/login` | Same CSRF session; native password verification, cookie and CSRF rotation |
| POST `/api/player/v1/logout` | CSRF session; revoke the cookie server-side |
| GET `/api/player/v1/profile` | Authenticated cookie; own account only, ignoring client-supplied account selectors |
| GET `/api/player/v1/sessions` | Authenticated cookie; own active website sessions, independent display IDs and timestamps |
| POST `/api/player/v1/sessions/revoke` | Authenticated cookie and CSRF; revoke one owned display ID, 404 for unknown or another account's ID |
| POST `/api/player/v1/sessions/revoke-all` | Authenticated cookie and CSRF; revoke all current website sessions of this account, including this session |
| POST `/api/player/v1/password` | Authenticated cookie, CSRF and current password; change the password and end the other website sessions |
| POST `/api/player/v1/password-reset` | CSRF session and Turnstile token; equal answer for known and unknown addresses |
| POST `/api/player/v1/password-reset/complete` | CSRF session and single-use link; change the password and end all website sessions |
| GET, POST `/api/player/v1/orders` | Authenticated cookie, and CSRF for POST; list or request [Donate orders](../protocol/donate-payments.md) of the own account |
| GET `/api/player/v1/ranking` | Public, at most 100 persisted characters, cached for 30 seconds |
| GET `/healthz` | Process health |
| GET `/readyz` | One-second database reachability check |

Registration accepts 4–12 ASCII letters/digits for the account name and 8–10
printable ASCII password characters without spaces. The legacy wire limits
are explicit UI constraints, not a claim that short passwords are ideal.
Use a unique password. The email address is optional and not verified. It only receives
[password links](website-feature-status.md#password-recovery). An order request changes no balance:
the separate [payment process](../protocol/donate-payments.md) settles it.
This API has no staff permission or gameplay mutation.

Profiles expose username, saved premium balance, account creation and last
persisted timestamps, and character slot/name/class, internal zero-based level
and evolution. The UI displays level plus one. A single parameterized SQL
projection returns at most four characters without loading credentials, item
identities, inventory or cargo into the public profile result.
Ranking exposes character metadata only and orders by evolution, level,
experience and stable name/account keys. These are persisted snapshots, not
online presence or live combat state. No hashes, item identities, equipment,
cargo or private account names are returned in the ranking.
Concurrent visitors share one ranking read with a three-second deadline.
A visitor can leave without canceling that read for other visitors.
Cache successful rows for 30 seconds after completion. On failure, discard the rows and return HTTP 503 for five seconds.
The next request after that interval starts another read. Response writes run outside the cache lock.

JSON responses carry `version: 1`. Creation returns 201, bad JSON 400,
unauthenticated profile/bad credentials 401, host/origin/CSRF or human-verification failure 403,
duplicate name 409, wrong content type 415, invalid registration 422, rate
limit 429, and backend/capacity failures 503. No failed write is reported as
successful; database details are not returned. Registration POST bodies are
limited to 4,096 bytes, including the at-most-2,048-byte `turnstileToken`;
other POST bodies remain limited to 1,024 bytes. Unknown fields and trailing
JSON are rejected. Lost responses are
not automatically retried by the UI: check login before repeating a creation.

## Security and lifecycle

### Current authentication hardening (2026-10-12)

`MODERNIZACAO_COMPATIVEL`: HTTP authentication is hardened without changing
native 7.48 packets or password derivation. This section supersedes the
process-local-only quotas and registration-only challenge described in the
historical deployment records below.

- Player and staff login require server-validated Turnstile tokens bound to
  the exact hostname and actions `login` and `staff_login`; registration uses
  `register`. Tokens cannot cross these actions. Missing/rejected tokens return
  403; missing protection or verifier/database outages return 503, before
  password lookup. HTTPS staff authentication cannot opt out of protection.
- Durable PostgreSQL quotas survive service restarts and are shared across
  processes. Only a request with an accepted token uses a login quota.
  A stranger therefore cannot lock an account without solving challenges.
  Each login scope admits 600 attempts globally, 100 per IPv4 or
  IPv6 /64 network, and 40 per account per hour. Registration admits five per
  network per hour, ten per day, and global limits of 30/minute, 300/hour and
  1,000/day. These are database-clock-aligned fixed windows; earlier in-memory
  limits remain additional burst/work controls. Rejections roll back all quota
  reservations, return 429 and provide `Retry-After`.
- Five registration attempts are a network limit, not verified ownership of
  five accounts per human. Shared NATs share quotas, and invalid attempts count.
- Published staff account creation requires a live authorized staff session
  and the six-digit PIN, and shares the public registration quota. Anonymous
  PIN-only bootstrap is restricted to explicit local HTTP development.
- New web-created passwords require 8–10 printable ASCII characters. Existing
  shorter passwords still authenticate; the native ten-character limit remains
  a constraint, not a claim of modern password strength.
- Schema version 6 adds only `web_auth_limits`. The player role may read/write
  these security counters but still cannot update/delete accounts, read game
  tables, execute DDL or assume the owner role. Parameterized SQL, strict JSON,
  CSRF, exact Origin/Host checks, secure cookies and bounded password work remain
  in effect. Identifier keys are hashed; secrets and challenge tokens are not
  logged.

The channel 1 and player API environment files require the same Turnstile secret.
Both files are root-only with mode 0600. The command below reads the replacement from stdin
and preserves unrelated settings. For rotation on the VPS:

```bash
read -r -s -p 'New Turnstile secret: ' wyd_turnstile_secret
printf '\n'
printf '%s\n' "$wyd_turnstile_secret" | sudo python3 -B /srv/wyd-go/deployment/set-turnstile-secret.py
unset wyd_turnstile_secret
# Recreate only after confirming there are no game players connected.
sudo docker compose --env-file /srv/wyd-go/compose/release.env \
  -f /srv/wyd-go/deployment/compose/compose.yaml up -d --wait --force-recreate channel1 channel2 player staff-socket player-socket
```

The release updater takes a database backup, checks active game connections
before a necessary restart, verifies both API readiness endpoints and retains
the previous release/configuration. Rollback from the additive version-6
migration to a version-5 binary removes only its version marker, not account
data or the security-counter table. Unknown migrations are never rewound.

Validation: full Go tests and vet passed; focused final authentication tests
and race tests passed. PostgreSQL tests executed against an isolated VPS
fixture proved concurrent admission, restart persistence, expiry recovery,
real player-role grants and rejection of forged game-state writes. The
fixture was removed afterward. Portal check/build and ten frontend tests
passed; five POSIX secret-installer tests and shell syntax/invalid-option
checks passed. Successful real player/staff sign-in after these new challenges
still requires an operator test; static/build checks do not prove that flow.

This is application hardening, not a penetration-test certification or a
volumetric-DDoS guarantee. At that date the hostname had no Cloudflare proxy.
The [Cloudflare activation](../current-state.md#public-portal-and-launcher-routes) superseded that state on 2026-12-21. Game TCP protection and signed/authenticated
legacy-launcher updates remain separate deployment concerns.

The first publication attempt detected an established game
connection at 17:40 UTC and restored `/srv/wyd-go/releases/20261012T161218Z`
without restarting either service. Game PID 803621 and player API PID 918134
remained unchanged, schema remained version 5, and the account count remained
three. Both authentication environments retained mode 0600. WYD readiness and
the shared `forjago.com` site returned 200; no new warning journal entries
were present. The launcher feed hash was unchanged. The prepared candidate
`/srv/wyd-go/releases/20261012T174033Z` was not activated. A database backup
was taken before the attempt. No live account
or character data was removed; only the isolated validation database was
dropped after its tests.

Publication completed at 18:30 UTC in
`/srv/wyd-go/releases/20261012T183045Z`. The operator authorized a restart
even if players were connected, but the immediate connection check found no
established game connections, so the normal guarded updater sufficed. The
database backup completed successfully before publication. Game PID 944314
and player API PID 944364 started at 18:30:47 and 18:30:48 UTC respectively;
Caddy reloaded and the backup timer remains active. Schema migrated to 6;
the account count remained three. Actual player-role privileges permit
security-counter writes but deny account UPDATE/DELETE. Both environment
files remain root-owned mode 0600 and the installed rotation helper mode 0700.

Live HTTPS probes returned 200 for home, registration, player, staff, ranking,
downloads and readiness, and the shared `forjago.com` site remained available.
Authentication pages have their expected challenge actions and CSP. Requests
with valid CSRF but no challenge token returned 403 for both login APIs;
anonymous staff account creation returned 401. These probes used no real
credentials and created no account. No post-restart warning-level entries
were present in the game/API journal. The launcher feed hash is unchanged:
`5f31e286fd7bbddf14a6b1367957175cf23424f487ebd17b6fd03ffbe08137f0`.
Only the exact temporary deployment staging directory was removed by the
updater; previous release/configuration backups remain available. The existing
game binaries, assets and public pages were reused as the baseline and only
the tested server/API binaries and built portal were overlaid.

Published artifacts: server SHA-256
`d959039d61125f2e156bbc50922e15dffbc1c4156f739a7285b1bac8516b6a69`,
player API SHA-256
`0c08cdc01476394a5273f9ecf3082e31a44918ce490468a18a1dc85f727d22f0`,
portal archive SHA-256
`5e3f8ec481c53f69ced533a9005550ea130d51938131e01f010533eaf1d97c8d`.
The live server/API hashes match these tested artifacts. Portal archive
identity was verified before unpacking; successful real challenge/sign-in
remains an operator acceptance gate rather than an automated-test claim.

### Turnstile registration verification (2026-10-12)

This hardening is `MODERNIZACAO_COMPATIVEL`: game packets, account schema,
credentials and password derivation are unchanged. The registration form
loads Cloudflare's explicit Turnstile widget with action `register`, English
text and the existing dark theme. Its public site key is bundled into the
registration page; `PUBLIC_TURNSTILE_SITE_KEY` can override it at build time.
The token stays in browser memory, is cleared after each submission, and is
invalidated on widget expiry, timeout or error. Failed script loading/rendering is
bounded to 15 seconds and keeps submission disabled. CSP allows the challenge
script and iframe only on registration paths, without inline/eval allowances.

The API requires `WYD_TURNSTILE_SECRET` at startup. It is stored only in root-owned
mode-0600 environment files, never in source, static output, staging archives,
command arguments or diagnostic logs. Use the
[rotation command](#current-authentication-hardening-2026-10-12) to install or replace it.

Do not paste keys into command literals, chat, Git or deployment archives.
Revoking/rotating the provider secret requires updating this environment and
restarting only the player API; API sessions and in-memory quotas then reset.
Restart is not an abuse-limit bypass procedure. The operator should rotate
any key disclosed through an unprotected channel. No secret is recorded in
this document or project memory.

Admission/CSRF checks precede verification. Invalid tokens return 403 before
password work or account lookup; provider/configuration failures return 503,
never bypassing verification. Siteverify uses a fixed HTTPS endpoint, trusted
peer IP, a three-second deadline, bounded response body and no redirects.
Success must match `wyd.forjago.com` and action `register`; Cloudflare handles
expiry/reuse. One in-flight verification leaves password slots free for login.
Five attempts per network per hour still apply, including verification failures;
this is not a verified five-account-per-person ownership cap or a volumetric
DDoS guarantee. Registration cannot work offline when the provider is down.

Published release: `/srv/wyd-go/releases/20261012T160139Z`. Player API SHA-256:
`9570e0b91fc8081ffe97c4b605b903eedeb82bf20a8e0c2d836174368145e2c9`.
The previous release was cloned and only public web content and the API were
replaced; game files were compared unchanged. Old hashed web assets remain
available for cached pages. Configuration rollback backups are root-only in
`/var/backups/wyd-go/config-20261012T160139Z-turnstile`. Game PID 803621 and its
04:14:01 UTC start time did not change. Only `wyd-player` restarted; Caddy
reloaded. No live account was created, and no database, client or launcher feed
was changed.

Validation is `AUTOMATED TESTED` and deployment-verified: portal check/build
passed with zero diagnostics; nine frontend tests passed; Go player-portal and
account tests passed with race detection, and focused `go vet` passed. Linux
registration/verification tests and POSIX secret-installer tests passed on the
VPS. Windows skips POSIX permission/symlink assertions rather than claiming
Unix permission evidence. Shell syntax and configuration checks passed.
Live probes with no account credentials rejected missing and invalid tokens
with 403. Home, registration, player panel, ranking, downloads and readiness
returned 200; CSP was inspected on live routes; game/API/Caddy are active and
the post-update API warning journal was empty. Existing Caddy forwarded-header
and plain-HTTP-listener warnings remain, without a validation error.

Commands: `go test -race -count=1 ./internal/playerportal ./cmd/player-api`,
`go test -race -count=1 ./internal/account`, focused `go vet`, `npm run check`,
`npm run build`, `npm test`, `test_turnstile_secret.py`, `bash -n`, Caddy
validation and live HTTP/hash/process checks, repository layout validation
and scoped `git diff --check`. The dedicated database integration fixture was
unavailable locally; schema/persistence were not modified. At this deployment,
a successful real challenge and account creation still needed a browser test;
the challenge-only gate was subsequently completed as recorded below. Passing
checks are not `CLIENT_TESTED` or a global security/release certification.

Registration initialization hotfix: `/srv/wyd-go/releases/20261012T161218Z`.
The real asynchronous provider script rejects `turnstile.ready()` (code 3857),
so the initial form failed before rendering its widget. The loader now calls
`render()` directly from the script's `onload` handler, preserving its bounded
timeout, fail-closed behavior and token lifecycle. The frontend fixture now
rejects `ready()` just like the live async provider; all nine tests pass.
Astro check/build passed. Public web archive SHA-256:
`b9bab25b58d0816935c239c0c1e5d4041e06299ff86add0e63722212f041457e`.
The atomic static-web deployment compared every non-web file unchanged and
preserved previous hashed assets. Neither service restarted (game PID 803621,
player API PID 918134); the launcher feed checksum was unchanged. Reloading
the live registration page showed the real widget's `Success!` state and an
enabled Create button. The original readiness warning did not recur; opaque
provider-frame console messages were present despite the successful widget.
No token was logged or submitted and no live account was created. Full account
creation remains an operator gate. No files were removed. Commands for this
hotfix: `npm run check`, `npm run build`, `npm test`, `bash -n`, guarded web-only
deployment, browser inspection, repository layout validation and scoped
`git diff --check`.

`__Host-wyd_player` is Secure, HttpOnly, SameSite=Strict and path `/`. Random
256-bit cookie and CSRF values are independent; server storage indexes a hash
of the cookie. Anonymous sessions expire after 20 minutes and are IP-bound.
The API keeps at most 1,024 anonymous and 2,048 total sessions. When it is full, the oldest anonymous session ends;
authenticated sessions expire after eight hours, with a 30-minute idle timeout.
Logout invalidates the server record; restarting the API invalidates all
sessions. There is no localStorage token or CORS allowance.

All requests require the exact public Host. POST requires the exact HTTPS
Origin, JSON content type and constant-time CSRF comparison. Caddy overwrites
X-Forwarded-For with the actual peer; the API trusts only a single IP supplied
by a loopback proxy, never arbitrary external forwarding headers. Rate and
session storage are bounded, as are concurrent password derivations (two).
Read requests, authentication, registration and anonymous bootstrap have
separate per-peer/global limits. No password is logged.

### Registration flood controls (2026-10-12)

This internal hardening is `MODERNIZACAO_COMPATIVEL`: native credentials,
account payloads, database privileges and game packets remain unchanged.
Registration admission is checked after Host/Origin/content-type/session/CSRF
validation but **before** JSON parsing, password derivation or database access.
All admitted attempts count, including malformed JSON, invalid credentials,
duplicate names, capacity rejection and backend failures.

| Scope | Admitted registration attempts |
| --- | --- |
| One IPv4 address or IPv6 /64 network | 5 per hour and 10 per 24 hours |
| Entire player API, after the human verification | 30 per minute, 300 per hour and 1,000 per 24 hours |

These are fixed windows starting with the first admitted attempt, not rolling
windows or calendar periods. Quotas are charged atomically across all scopes;
rejected requests do not charge another quota or extend the lockout. A 429
response includes `Retry-After` in whole seconds, rounded up to the longest
blocking window. Other public rate limits return a 60-second retry hint.
Changing usernames, cookies or IPv6 addresses inside a /64 does not bypass
registration limits. IPv4-mapped IPv6 addresses share the IPv4 quota. Shared
NATs and IPv6 /64s share limits; legitimate groups may therefore be limited.

The five-attempt hourly allowance is a network abuse control, not a lifetime
five-account cap per person. Invalid attempts also consume it; another network
or a later window can admit more accounts. Enforcing a per-person ownership
cap would require a verified identity and a separate account-ownership policy.

Registration has at most one in-flight operation within the two shared
password-work slots and does not consume the login global hash quota. Login
still shares public read/session capacity: this does not guarantee availability
under a distributed HTTP flood. Anonymous session bootstrap, read and login
limits also aggregate IPv6 /64s; anonymous cookies remain bound to the exact
IP. Caddy must keep overwriting X-Forwarded-For with the actual peer. Direct
public forwarding headers cannot override quota identity. Only GET health or
readiness checks directly from literal loopback without X-Forwarded-For bypass
public quotas; proxied/public probes do not receive this exemption.

The registration limiter has a separate 4,096-bucket cap. When it is full, a new
network depends on the human verification and the durable quota; active quotas stay. Expired registration/read buckets are
swept at most once per minute instead of scanning the full map per request.
Both quota stores are process-local: restarting the API resets quotas and
sessions; multiple replicas would need a shared admission store. Operators
must not restart the service repeatedly to clear limits during an attack.

These controls bound application work and account creation, **not** volumetric
DDoS traffic before it reaches the VPS. Server-validated Turnstile is now
required, as documented below; bots rotating networks still encounter global
quotas. Before broad public promotion, review the VPS
provider's upstream DDoS protection. Do not enable a DNS HTTP proxy blindly.
Keep native game TCP separate from the web listener and preserve trusted
client-IP handling. The launcher patch feed now uses HTTPS only. Neither CSRF
nor the browser's disabled submit button is a bot challenge.

Validation: `AUTOMATED TESTED` with
`go test -race -count=1 -v ./internal/playerportal ./cmd/player-api`, the
unchanged account-service race tests, and focused `go vet`. Thirteen tests
cover network canonicalization, hour/day/global expiry, atomic concurrency,
bounded storage, malformed bodies, session/name rotation, proxy identity,
IPv6 rotation, CSRF rejection, login work capacity, local readiness and
amortized sweeping and five successful registrations followed by rejection of
the sixth. In the 60-request HTTP concurrency test, five requests
reached JSON validation and 55 received 429; no account was created. The
dedicated PostgreSQL fixture was unavailable locally and its integration test
was skipped, not treated as database evidence; persistence/schema code did not
change. The selected registration tests also passed in the Linux/amd64 test
executable on the VPS.

Initial deployment: `/srv/wyd-go/releases/20261012T151717Z`. Packaging reused
the prior release only after its complete 627-file game/web SHA-256 manifest
matched the deployed baseline, then replaced only `game/wyd-player-api`.
The API SHA-256 is
`ebc858712f4e81a1f1178243b055be23b165e72a4fb6eea10dc7fa2cdf7271b7`.
The normal checksum/rollback updater restarted only `wyd-player`; game PID
803621 and its 04:14:01 UTC start time remained unchanged. A live loopback
probe using a reserved documentation IP and empty JSON received
422/422/422/429 with `Retry-After: 3600`, without submitting an account payload.
The public home, registration, player panel, ranking and readiness paths
returned 200 afterward; the new API warning journal was empty. Existing Caddy
forwarded-header/plain-HTTP warnings remain; configuration validation passed.
No client, launcher feed, game binary, live account or database was modified.
At that initial release, human verification and upstream DDoS review were
pending. The later Turnstile release below adds verification, not a global
security or release certification.

Hourly-limit update (2026-10-12): `MODERNIZACAO_COMPATIVEL`, increasing the
network allowance from three to five without changing daily/global quotas,
game protocols or persistence. The focused player-portal/API race suite and
vet passed; the database fixture remained unavailable and was not counted as
evidence. The selected Linux/amd64 tests passed on the VPS, including five
successful in-memory registrations and rejection of the sixth. The current
release is `/srv/wyd-go/releases/20261012T152558Z`; API SHA-256:
`99e18c6b120ddc22ac140e4abdad20ce45cb8910ab157ff67360fc1349b69cdd`.
The checksum-verified API-only deployment copied the existing release,
verified unchanged game/web files and preserved the previous release for
rollback. Only `wyd-player` restarted; game PID 803621 remained unchanged.
A live empty-JSON probe on a reserved documentation IP returned five 422s
then 429 with `Retry-After: 3600`; it created no live account. No client,
launcher, database or infrastructure configuration changed.

`wyd_game` owns the authoritative database. `wyd_player` has CONNECT, schema
USAGE and SELECT/INSERT on `accounts` only, not UPDATE, DELETE, game tables,
DDL or a grant to assume the owner role. The deployment installs a trigger
which also rejects nonempty/forged registration payloads when this role inserts,
including premium balance, cargo gold, characters, cargo items and unknown
fields. Game-owner writes remain unaffected. Review this SQL whenever the
registration payload or password format changes.

Credentials are generated on the VPS and held in root-only
`/srv/wyd-go/compose/private/`, never in Git or deployment archives.

## Deployment and operations

Use [Compose deployment](#compose-deployment) for installation, updates and activation.

Build the portal first from `SOURCE/SERVER/web/portal` with `npm run check` and
`npm run build`. Package from the repository root:

```powershell
pwsh -NoProfile -File tools/deployment/Build-VpsRelease.ps1 -ReleaseId wyd-deploy-YYYYMMDD
```

This cross-builds Linux/amd64 Go executables,
packages an explicit static-data allowlist and the public website, and emits
a SHA-256 checksum into the ignored root `build/deploy/` directory. It does
not include local account state, development `server.txt`, staff identities,
native client executables or the staff HTML entry point. It refuses an existing
staging directory. The server installs its embedded schema in an empty database.
For the v22 beta cutover, follow [database setup](operations.md#prepare-postgresql).

Record the builder's `Release manifest SHA256` independently with the approved release.
Upload the archive, checksum, `release-manifest.json` and complete `config/`
to a unique `/tmp/wyd-deploy-*` directory. Keep the staged files unchanged during verification and installation.
Use Python 3 and a reviewed copy of `verify-release.py` before running any staged script.
Set `approved` from the independent record. Select `full` for installation or full updates.
Use `game-only` with `--game-only` for a game archive.

```sh
WYD_RELEASE_MANIFEST_SHA256="$approved" python3 -I -B ./verify-release.py "$stage" full
```

The verifier checks mode, archive, checksum and every configuration file.

`prepare-state.sh` preserves a valid six-digit PIN and stops at an incompatible PIN.
Run `admin-pin.py` with `--migrate` on the channel 1 environment file only after explicit approval.
It creates a new random PIN without printing it and keeps the other settings.
Retrieve the new PIN privately on the VPS. Never paste it into repository records, logs or screenshots.

Operational checks on the VPS:

```sh
cd /srv/wyd-go/deployment/compose
sudo docker compose --env-file /srv/wyd-go/compose/release.env ps
curl -f https://wyd.forjago.com/readyz
sudo journalctl CONTAINER_TAG=wyd-compose-game-ch1 CONTAINER_TAG=wyd-compose-game-ch2 CONTAINER_TAG=wyd-compose-player --since '10 minutes ago'
systemctl status caddy wyd-channels.service wyd-log-reader.socket
```

### Database backup

The test server has no backup since 2026-12-22. The reset removed the archives and their directory.
The backups use [Google Drive](#google-drive-copy). This replaced the unused Amazon S3 configuration on 2026-12-24.

| Backup | Interval | Content |
| --- | --- | --- |
| Daily dump | One each day | The database at that moment, from `pg_dump` |
| [Point-in-time recovery](#point-in-time-recovery) | Some minutes | Each change since the last base backup |

Turn on both backups with one script:

1. Complete the [Google Drive preparation](#prepare-google-drive).
2. Install the host tools: `sudo apt-get install age zstd`.
3. Get maintenance authority. Stop both channels from the staff panel. The script restarts PostgreSQL one time.
4. Run the script from the deployment folder of the release:

```sh
sudo bash /srv/wyd-go/deployment/compose/enable-backup.sh \
  /srv/wyd-go/deployment/compose/compose.yaml /srv/wyd-go/compose/release.env
```

5. Start the channels with the [start command](#channel-stop-restart-and-boot).
6. [Restore one copy](#restore-the-daily-dump) on another computer. A backup without a tested restore is not proof.

The script installs the programs, asks for the public recovery key and connects Google Drive.
It makes the first dump before it changes the database. It then turns on the WAL archive and all timers.
Run it again after a release to install newer programs. That run does not restart PostgreSQL.
Each new `release.env` must keep the three `WYD_WAL_` lines. Without them, the archive stops.

When enabled, daily `pg_dump -Fc` backups run under `wyd-backup.timer`.
Store the dump and its `.manifest.json` sidecar in root-only `/var/backups/wyd-go/`.
A single PostgreSQL snapshot supplies the dump and the independent content manifest.
The manifest records the archive SHA-256 and each table's row count and row digest.
The backup becomes available after `pg_restore --list` succeeds.
Configure [backup retention and monitoring](#backup-retention-and-monitoring) before launch.

Keep staging and archives on one filesystem that supports hard links.
Use [point-in-time recovery](#point-in-time-recovery) when a loss of one day is not acceptable.
Name collisions stop capture without replacing the existing archive or manifest.
Only a verified pair can update the latest receipt.
An orderly service stop removes incomplete capture files and preserves any complete pair.
A stop before receipt publication leaves the prior receipt in place.

Each backup writes a receipt to `/var/lib/wyd-go-backup/status.json` and
each release restore test writes `restore.json` there. The staff panel reads
them, together with the game, player API and backup journals, through the
`wyd-log-reader.socket`/`.service` pair (user `wyd-log-reader`, member of `systemd-journal`). The
game reaches it with `web_admin_log_reader_socket=/run/wyd-log-reader/socket`.
Compose mounts that directory from `/srv/wyd-go/compose/log-reader`;
see [staff operations](staff-operations.md#server-logs-and-backup-status).
Rolling back from schema v9/v10 removes only those version markers.

The Go integration test refuses any other database name, uses the actual
native store/schema and player-role trigger, and checks shared authentication,
duplicate races, privilege rejection, forged registrations, profiles and
ranking order. Fixture-skipped local tests are not database proof.

### Google Drive copy

`MODERNIZACAO_COMPATIVEL`. [backup_drive.py](../../tools/deployment/vps/backup_drive.py) encrypts each backup and sends it to the Google Drive of the owner.
It uses the Drive API directly. The host does not need a Google program.

- The permission is `drive.file`. The server sees only the files that it created, not the other files of the owner.
- The server has only the public recovery key. It cannot open its own copies.
- An upload is complete only after Google reports the same SHA-256 digest and size.
- An interrupted upload continues from the last received part. A failed dump is sent again the next day.
- The folder `wyd-backup` has the subfolders `dumps` and `wal`. The owner can move this folder, but must not delete it.

**Limit.** Google Drive has no deletion lock. An intruder with control of the server can delete these copies.
The [weekly copy on another computer](#weekly-copy-on-another-computer) covers this case and the loss of the Google account.

#### Prepare Google Drive

The owner does these steps in the account that has the storage. Keep the client secret out of the chat and the repository.

1. In the Google Cloud console, create one project for the backup. Enable the Google Drive API.
2. In Google Auth Platform, set the application name and the contact address. Select the external audience.
3. On the branding page, add the authorized domain, the home page and the privacy policy of the owner.
   Google requires these links for each external application in production.
4. Publish the application. In the testing state, Google cancels the permission after seven days.
5. Create one client of the type "TVs and Limited Input devices". Keep its ID and secret in a password manager.
   Google shows the full secret only once. If it is lost, add a new secret to the same client.
6. On the computer of the owner, make the recovery key with `age-keygen -o wyd-recovery-key.txt`.
7. Store that file in two safe places outside the server. Without it, no copy can be opened.

`enable-backup.sh` asks for the public key, the client ID and the secret. It then shows an address and a code.
Open the address in a browser, enter the code and approve the access to the Drive files.
The permission stays in `/etc/wyd-go/drive-backup.json`, mode `0600`. To replace it, run this command:

```sh
sudo python3 -B /usr/local/lib/wyd-go/backup_drive.py connect
```

A new permission needs the same client. Another client cannot see the earlier copies.
Only one server can use this folder. Turn off the backups of the old host before you turn them on in a new one.

#### Weekly copy on another computer

Use a computer that the server cannot reach. It needs Python 3.11 or later and its own permission.
Copy `backup_drive.py` and `backup_recovery.py` to one folder. Then run:

```powershell
python -B backup_drive.py --credential $HOME\wyd-drive.json connect
python -B backup_drive.py --credential $HOME\wyd-drive.json pull D:\wyd-backup
```

`pull` saves the newest encrypted dump, compares its digest and keeps the last eight copies. It replaces a damaged copy.
It fails when the newest dump is older than two days. Schedule it each week and read its result.

Keep the credential in the private folder of the Windows user, as in these commands. Another user can read a shared folder.

#### Restore the daily dump

`pull` needs only Python. `unpack` also needs the programs `age` and `zstd`, so use a Linux host for it.

```sh
python3 -B backup_drive.py --credential <file> pull <folder>
python3 -B backup_drive.py unpack <encrypted dump> <recovery key file> <new folder>
```

Select an earlier dump with `pull --archive <name>`. The new folder has the dump, its manifest and a `.recovered.json` receipt.
Use the three files in the [database restore rehearsal](#database-restore-rehearsal). Record the recovery point and the elapsed time.

### Backup retention and monitoring

| Setting in `/etc/wyd-go/backup.env` | Default | Function |
| --- | ---: | --- |
| `WYD_BACKUP_DAYS` | 9 | Days that Google Drive keeps |
| `WYD_BACKUP_LOCAL_DAYS` | 2 | Days that the server keeps |

- Google Drive always keeps the seven newest dumps, and the server keeps the two newest ones.
- Old files go to the trash of Google Drive for 30 more days. The trash uses the same storage.
- The server removes a local dump only when Google Drive lists its copy.
- A sibling `.keep` file, in place of the `.dump` suffix, protects a local dump.
- A dump does not start when free disk space is less than the WAL reserve plus twice the largest local dump.
- A daily run sends lost copies again while the server still has them.
- Files of a replaced database cluster go to the trash when its last file is older than the window.

On another host, register this service check with the operator's monitoring system.
Use `python3 -B check_backup.py --host <ssh-alias> --identity <file> --restore /var/lib/wyd-go-backup/restore.json --backup-hours <limit> --restore-hours <limit>`.
Use a restricted SSH account with read access to the timer, service status, `status.json` and `drive.json`.
Route exit code 2 to the on-call operator. Route the next exit code 0 as recovery.
With [point-in-time recovery](#verify-and-monitor-recovery), add its two options.
The check requires a copy in Google Drive that matches the latest capture, and a restore of such a copy.
A `restore.pending` marker indicates an incomplete or failed rehearsal.
Run the check after the backup and rehearsal windows.

### Point-in-time recovery

`MODERNIZACAO_COMPATIVEL`. The daily dump restores only the moment of its capture.
This separate path restores any selected time after the first base backup. It does not replace the dump.
It is off by default. The host does not run it yet.

| Part | Function |
| --- | --- |
| [archive-wal.sh](../../tools/deployment/vps/compose/archive-wal.sh) | PostgreSQL copies each WAL segment to a private spool |
| `wyd-wal.timer` | Each minute, encrypts and uploads the spool, then removes the plaintext |
| `wyd-base-backup.timer` | Each day, runs `pg_basebackup` and compares each file with the PostgreSQL manifest |
| [backup_pitr.py](../../tools/deployment/vps/backup_pitr.py) | Program for both timers and for the recovery host |

It uses the key, permission and retention of the [Google Drive copy](#google-drive-copy).
It refuses to run without that permission. Encrypted local copies stay in `/var/backups/wyd-go/pitr/`.

With `WYD_WAL_ARCHIVE_TIMEOUT=300`, the usual maximum loss is about seven minutes.
It is the archive timeout, one timer minute and the upload time. An upload failure increases it.

**Retention.** The [two windows](#backup-retention-and-monitoring) also apply here.
Before each new base backup, the service removes files that no time in the window needs, first from the server and then from Google Drive.
A failure of this step does not stop the new base backup. The service reports it at the end.

**Disk guard.** `WYD_WAL_RESERVE_MB` is the free space that archiving must leave. The default is 3072 MB.
Above the reserve, PostgreSQL keeps each segment until the copy succeeds.
Below the reserve, the archive command drops segments, because a full disk stops the game.
The database log then shows `WAL ARCHIVE GAP`. Recovery cannot cross a gap. Only a new base backup closes it.

#### Enable recovery

[enable-backup.sh](../../tools/deployment/vps/compose/enable-backup.sh) does all these steps. See [database backup](#database-backup).
Before you run it, check with `df -h` that free space is clearly larger than the reserve plus two database sizes.
It writes these lines to `/srv/wyd-go/compose/release.env`:

```text
WYD_WAL_ARCHIVE=on
WYD_WAL_ARCHIVE_TIMEOUT=300
WYD_WAL_RESERVE_MB=3072
```

To disable recovery, set `WYD_WAL_ARCHIVE=off` and `WYD_WAL_ARCHIVE_TIMEOUT=0`. Repeat the `up` command.
Then disable `wyd-wal.timer` and `wyd-base-backup.timer`, and remove the monitor options.
Do not stop only the timers: the spool would grow to the reserve.

#### Verify and monitor recovery

```sh
dc() { sudo docker compose --env-file /srv/wyd-go/compose/release.env -f /srv/wyd-go/deployment/compose/compose.yaml "$@"; }
cat /var/lib/wyd-go-backup/pitr-status.json
sudo journalctl -u wyd-wal.service -u wyd-base-backup.service --since '-1 hour'
dc exec -T --user postgres database psql -X -d wydgo -c 'SELECT * FROM pg_stat_archiver'
```

The status time advances only when all these conditions are true:

- The spool is in Google Drive and the segments since the last base have no gap.
- PostgreSQL has no segment that waited more than five minutes, and the disk guard dropped none.
- Free disk space is above the reserve.
- The base belongs to the present cluster and timeline.

Add `--wal-minutes 15 --base-hours 30` to the [monitor command](#backup-retention-and-monitoring).
A late status, a late base or a failed base service then gives exit code 2. The service journal shows the cause.
The status does not prove that Google Drive still has each earlier file. The daily base service compares the list and repairs it.
A file that only Google Drive had cannot be repaired. A rehearsal finds this loss.

| Journal message | Action |
| --- | --- |
| `cannot archive ... WAL files` | Read the database log. Check the spool owner and free space. |
| `WAL segment ... is missing` | Find the cause. Then start `wyd-base-backup.service`. |
| `cluster or timeline changed` | Start `wyd-base-backup.service`. |
| `Free disk space is ...` | Release disk space immediately. Then take a new base backup. |
| `Google cancelled the permission` | Run `backup_drive.py connect` again. |
| `storageQuotaExceeded` | Empty the trash of Google Drive or reduce `WYD_BACKUP_DAYS`. |
| `is in the trash of Google Drive` | Restore the folder `wyd-backup`. |

#### Restore a selected time on another host

Use a host without the production network address. Install Docker, Python 3.12 or later, age and zstd.
Copy the recovery key file and the three `backup_` programs to it. Connect Google Drive with the same client.
Reserve the database size plus 16 MB for each WAL segment. One day can have 288 segments or more.
Use the PostgreSQL image digest of production. Select a time before the damage, with its UTC offset.
Use `latest` instead of a time after the loss of a host.

```sh
sudo -i
umask 077
target=2026-01-31T18:30:00Z
image=<production PostgreSQL image digest>
work=/srv/wyd-restore
install -d -m 0700 "$work"
python3 -B backup_drive.py connect
python3 -B backup_pitr.py fetch --target "$target" "$work/store"
python3 -B backup_pitr.py prepare --target "$target" "$work/store" <identity> "$work/volume"
chown -R 999:999 "$work/volume"
docker run --rm --user 999:999 --network none -v "$work/volume:/var/lib/postgresql" "$image" \
  pg_verifybackup --no-parse-wal /var/lib/postgresql/18/docker
docker run -d --name wyd-restore --network none -v "$work/volume:/var/lib/postgresql" "$image"
docker logs -f wyd-restore
```

Run `fetch` again after an interruption. It keeps verified files. It refuses a directory with files of another cluster.
With `latest`, both commands refuse a gap in the WAL and name the missing segment. Select a time before that gap. If Google Drive has more than one cluster, it lists them.
Select the cluster with `--system`. The status file of the lost host has this value as `systemId`.
Recovery is complete when the log shows `archive recovery complete`. `recovery stopping before commit` shows the exact point.
`recovery ended before configured recovery target was reached` means that no commit after the target exists, or that WAL has a gap.
Each base backup writes one commit. A time after the last base backup can still have no later commit when nobody plays.
Remove `$work/volume`, select an earlier time and run `prepare` again.

Compare the result with the expected state before any use:

```sh
docker exec -i --user postgres wyd-restore psql -X -v ON_ERROR_STOP=1 -d wydgo <<'SQL'
SELECT pg_is_in_recovery();
SELECT max(updated_at) FROM accounts;
SELECT (SELECT count(*) FROM accounts) AS accounts, (SELECT count(*) FROM characters) AS characters,
       (SELECT count(*) FROM item_instances) AS items;
SELECT sum(value::text::numeric) AS gold
FROM accounts, jsonb_path_query(payload, 'strict $.** ? (@.type() == "object").keyvalue() ? (@.key == "gold" || @.key == "cargoGold").value') AS value;
SELECT count(*), sum(delta) FROM donate_ledger;
SQL
```

`pg_is_in_recovery` must be `f`. Record the target, the last account time, the counts and the elapsed time.
For a rehearsal, stop here. Remove the container and `$work`. They contain decrypted player data.

To use the result as the production database, prepare the [Compose state](#compose-deployment) on that host first.
Keep the old host stopped. Two hosts must never accept writes. Then continue as root:

```sh
docker exec -i --user postgres wyd-restore psql -X -v ON_ERROR_STOP=1 -d postgres <<'SQL'
ALTER SYSTEM RESET restore_command;
ALTER SYSTEM RESET recovery_target_time;
ALTER SYSTEM RESET recovery_target_timeline;
ALTER SYSTEM RESET recovery_target_action;
SQL
docker stop -t 60 wyd-restore
dc() { docker compose --env-file /srv/wyd-go/compose/release.env -f /srv/wyd-go/deployment/compose/compose.yaml "$@"; }
dc create database
docker run --rm --network none -v wyd_database:/target -v "$work/volume/18:/source:ro" --entrypoint sh "$image" -ec \
  'test ! -e /target/18/docker; install -d -o 999 -g 999 /target/18; cp -a /source/docker /target/18/'
dc up -d --no-deps --pull never --wait database
```

After the database starts, remove the container `wyd-restore` and the folder `$work`. They contain decrypted player data.
Remove the recovery key file from this host. A production host must keep only the public key, or an intruder could read all copies.

The restored roles keep their old passwords. If `private/` has new passwords, set them before starting the channels.
Use `\password wyd_game`, `\password wyd_player` and `\password wyd_payment` in `psql` as `postgres`.
The restored database starts a new timeline. Enable recovery on this host and take a base backup before players connect.

**AUTOMATED TESTED.** On 2026-12-22, `test_backup_pitr.py` restored a selected time and the latest state on Windows.
It used PostgreSQL 16.16 and age 1.2.1. A missing segment stopped the recovery.
On 2026-12-24 it also restored a time without a later player write. It then passed with zstd and a local Google Drive double.
On 2026-12-23, `archive-wal.sh` archived segments and applied its disk guard in a real PostgreSQL 18.7 container.
CI repeats the recovery test on Linux with PostgreSQL 18. It passed on 2026-12-24 with the earlier storage double.
The Google Drive version on PostgreSQL 18, a real Google account and the VPS remain unverified.

### Database restore rehearsal

Select a recent authorized archive and its same-name `.manifest.json` sidecar.
Keep the approved backup receipt separate from the archive and manifest.
Use `status.json` saved at capture, or the `.recovered.json` receipt of the [restored copy](#restore-the-daily-dump).

Use the Compose procedure for the active deployment. Run it from the deployment folder of the release.
Use the image digest of the production `database` service.

```sh
sudo bash compose/test-backup.sh "$postgres_image_digest" "$archive" "$backup_receipt"
```

[`test-backup.sh`](../../tools/deployment/vps/compose/test-backup.sh) starts a disposable PostgreSQL container without a network.
It checks both digests, restores the archive and compares each table with the source snapshot.
Each public table must belong to `wyd_game`. The script removes the container and writes `restore.json`.
A failure leaves `restore.pending` and keeps the last success. The production database is not opened.

**AUTOMATED TESTED.** On 2026-12-23, `test_backup_pg_restore.py` passed on Windows with PostgreSQL 16 and simulated Docker commands.
It also refused a changed archive.
The same day, the script restored a schema 27 archive in a real PostgreSQL 18.7 container on Docker Desktop. The VPS remains unverified.

For gameplay acceptance, restore the archive into a separate disposable
database owned by `wyd_game`. Apply the restricted portal grants there.
Generate channel configs with `config/channel-configs.py`. Point both configs
at the restored database, local listeners and staging-only export paths.
Disable production proxy, log reader and webhook destinations. Start one
`wyd-server` per channel from the candidate game directory. Record the
executable hash and verify login, save, channel transfer and relogin with a
disposable account. Stop both processes and repeat the durable read.
Record the restore duration and both process results.
