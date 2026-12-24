# Website feature status

This matrix groups implemented surfaces and remaining scope from October 2026 source reviews and the dated [product plan](../WYD-WEB-PLATAFORM.md).
Browser acceptance remains separate from source implementation.
Deployment identities and validation limits are in [current state](../current-state.md).

## Implemented surfaces

| Feature | Current implementation | Boundary or remaining work |
| --- | --- | --- |
| Public navigation/theme | Home, News, Account, Ranking, Guilds, Download; shared modern 7.48-inspired theme | Play and Database are hidden from navigation; their guide/catalogue URLs remain |
| Registration | Same-origin account creation with Turnstile, durable quotas and an optional recovery address | Five network attempts/hour is not a verified five-account-per-person limit |
| Player authentication | Secure session cookie, login/logout, profile, session listing and revoke/revoke-all | Session controls do not replace in-game authority |
| Password change | Signed-in form on `/player` with the current password, attempt limits and revocation of the other website sessions | In source, not deployed. It needs schema v25 and the current privilege script for the [password function](#password-change) |
| Password recovery | Link by email to `/new-password`, requested on `/forgot-password` | In source, not deployed. It needs schema v27 and an [email service](#email-service). No real message was sent |
| Donate purchase | [Hosted checkout](../protocol/donate-payments.md), order list and reversals on `/donate` | In source, off by default and not deployed. No real or sandbox payment was made |
| Account characters | Private saved character summaries, attributes, equipment appearance, kingdom, CP, Fame, Gold and experience | Owned slot selectors only; saved/cached state, not a live World mirror |
| Inventory and Cargo | Private read-only snapshots with item presentation | No website item mutation, withdrawal or trading |
| Progression advice | Saved-state Arch, Celestial and SubCelestial advice | Advisory only; no web ascension or guaranteed live eligibility |
| Ranking | Persisted character ranking and supported filters | No separate competitive/event ladder projections |
| Guilds | Searchable name directory and public saved profiles: kingdom, Fame, members/roles, allies and war target; signed-in guild section on `/player` where the leader uploads or removes the guild mark | No member administration or war-history UI; nonempty production rendering remains manual |
| Downloads and updates | External full-client link, launcher patches, changelog and versioned manifest | Use the launcher guide and current release receipt for versions, hashes and installation evidence |
| News and roadmap | Validated news in `web/portal/src/content/news`, versioned roadmap and changelog, and an optional bilingual [site banner](#public-portal-languages) | Publishing is a Git change plus build and release by decision; there is no panel editor |
| Game reference content | Read-only item, skill and quest catalogues with detail URLs | Catalogue presence is not proof that every listed game mechanic is implemented |
| Staff panel | Authenticated, capability-gated account lookup/actions, existing game controls, persistent bans and chat mutes, scheduled notices and staff messages, scheduled maintenance shutdown/restart, a persisted audit history, runtime charts, account login/action history and storage, server logs and backup receipts, live map, instance list, content index and case notes ([staff operations and plan](staff-operations.md)) | Six-digit PIN supplements staff authorization; it is not an anonymous write credential. Use the latest release receipt for activation; source tests do not establish browser or gameplay acceptance |

## Public portal languages

`MODERNIZACAO_COMPATIVEL`. The public and player pages use English at their
existing URLs and Brazilian Portuguese under `/pt/`. The language links at
the top right open the same page in the other language. The browser carries query filters and
fragments across the switch. Guild profiles also accept a `name` query
parameter on the static profile page.

The flags represent the English and Brazilian Portuguese locale options.
Artwork comes from Wikimedia Commons. [United States flag](https://commons.wikimedia.org/wiki/File:Flag_of_the_United_States.svg), [Brazil flag](https://commons.wikimedia.org/wiki/File:Flag_of_Brazil.svg).

The page language controls labels, errors, dates, numbers and the player
verification widget. The portal keeps the account session on the same origin.
Catalog identifiers and names come from the same server tables in both
languages. The private staff panel has its own interface.

Keep interface phrases in `web/portal/src/lib/portal-pt.ts` and guide text in
`web/portal/src/data/editorial-pt.json`. Add titles and entries for both
languages to the changelog. Follow the [news format](../client/launcher.md#website-release-notes)
when adding a post. English supplies the fallback for missing translations.
Set `PUBLIC_SITE_BANNER_PT` for a Portuguese notice and `PUBLIC_SITE_BANNER`
for its English counterpart.

The current public service is `cmd/player-api`, behind Caddy with a loopback
listener, and the integrated staff panel remains on the game process's private
HTTP listener. Do not deploy `cmd/account-api` as an equivalent replacement.
OpenAPI and generated types are the HTTP contract, not the historical product
plan. Consult `SOURCE/SERVER/api/openapi.yaml` for the source API version.
Use [current state](../current-state.md) for the recorded active schema and release; avoid copying their versions into this feature matrix.

## Colosseum and OX controls — 2026-10-21

Local source now exposes `GET/POST /api/v1/staff/events/colosseum` and a
Colosseum section in `/admin`. Default starts are N 18:05, M 19:05 and A 20:05
in the configured guild-war timezone (`colosseum_event_hour=17`). A server
configuration override still takes precedence; the panel displays the actual
World schedule rather than a hard-coded browser clock.

Colosseum sends global five-minute and one-minute advance notices, an entrance
closure/start notice and a first-wave combat notice. Later waves announce to
arena participants only. The existing in-game HUD counts down to each next
wave; no new client packet or panel control is required. Notices use both the
transient panel and chat. An early staff start remains immediate and uses the
same relative wave countdowns, suppressing that tier's later scheduled notices.
This is local source behavior, not a gameplay or deployment acceptance claim.

Staff with `game.event.colosseum` may advance one selected tier before its
scheduled start. The early run keeps the same class restrictions, tier-A
elixir charge, waves, gates and 12-minute lifecycle. It replaces that tier's
scheduled session for the same local day in the current process; day claims
and operation receipts do not survive a process restart. Active events and
pending durable player exits block another start. A process epoch, expected
revision and bounded operation receipts reject stale commands and prevent
repeated requests from starting another event. Receipts expire after 24 hours.
An expired successful start fails the revision check on retry. Stale commands
do not occupy receipt space. The browser disables controls
while waiting and requires a fresh snapshot after an uncertain result.
An early run spanning another tier's start window can make that scheduled
session miss its existing minutes-5-through-6 admission window and be skipped;
the panel warns staff to review all three start times.

At the deadline, close combat and remove living wave mobs. Keep unpublished
mob deaths until the reward write settles. A committed reward publishes once.
A certified rejection removes the expired mob and grants no reward.

Tier A saves an entry credit with each successful elixir debit. Spend the
credit when the first wave opens for the character. Keep it for the next
eligible Tier A entry if the run ends or the character leaves before combat.
A late payment keeps the credit and cannot admit the character to the closed
run. The critical writer commits the roster before combat opens.
A process stop between commit and publication can consume an entry without combat.
See [persistence limits](critical-persistence-plan.md) for recovery.

The existing OX section adds "Start OX event" (`action=start`) to
`POST /api/v1/staff/events/ox`, requiring `game.event.ox`. It opens the six
loaded gates and enables quiz entry in one World command. If quiz mode is
already enabled, it leaves gates unchanged, including a locked question.
OX has no automatic schedule; question/result and end controls remain manual.
Turning quiz mode off does not automatically remove players from the arena.

Both controls keep same-origin staff sessions, CSRF, bounded input/rate limits,
audit and permission revalidation at World execution. They do not grant staff
membership or permissions: explicitly provision the required capability in
the private staff configuration before use. Standalone web sources cannot
start events. These are source changes with automated validation, not a VPS
publication or authenticated browser/gameplay acceptance receipt.

## Security policy

Configured registration admission limits are 30 global attempts/minute,
300/hour and 1,000/day; per network, five/hour and ten/day. Network identity
uses IPv4 or IPv6 `/64`. Failed attempts also consume admission, and NAT users
share a network quota. Do not market this as enforcement of five accounts per
human; no verified human identity/grouping contract exists.

Player login hourly limits are 600 globally, 100 per network and 40 per account,
with atomic durable admission. Turnstile validates the configured hostname and
separate `register`, `login`, `staff_login` and `password_reset` actions; unavailable verification
fails closed. Exact Host/Origin, CSRF, bounded password work and secure cookies
remain required. No secret key is reproduced here.

The game PostgreSQL role and player API role have different duties. Public
guild reads use an allowlisted security-barrier projection; private character
reads check account ownership and do not expose internal UIDs. Anonymous private
reads remain rejected. This describes implemented controls, not a penetration
test or a guarantee against SQL injection, credential stuffing or DDoS.

## Password change

`EXTENSAO_COORDENADA`. `POST /api/player/v1/password` accepts `currentPassword`,
`newPassword` and `newPasswordConfirmation` from a signed-in website session.
The session selects the account. The request requires the exact Origin and the CSRF token.

- New passwords follow the registration rules: 8 to 10 ASCII characters without spaces.
- The hourly limits equal the login limits, with separate counters for this action.
  The API also permits eight attempts per minute for each account and network.
- A success ends the other website sessions of the account. The current session stays open.
- A sign-in that verified the previous password during the change gets no session.
- Two concurrent changes have one winner. The other request receives 409.
- If the database answer is lost, the API reads the stored hash once.
  Without a confirmation it ends the other sessions and reports an unknown result.
- The API log records account, outcome and network prefix (`/24` or `/48`).
  It contains no password, hash, token or full address.

The stored account row is the only authority for the hash. A game save must keep
the stored hash, because the session holds the hash that it loaded at login.
The website role changes the hash only through `wyd_change_account_password`.
Schema v25 added the function. A server that opens v25 or later keeps the stored hash.
Without the function or its grant, the API answers 503.

**Active game session.** The game stays connected, and autosave, logout and channel
transfer keep the new password. The next password login uses the new password.
Character deletion compares the hash in memory. It requires the previous password
until the player signs in to the game again.

**Accepted limit.** `wyd_player` has `SELECT` on `accounts` and can read every hash.
The function accepts that hash as proof. A compromised portal process or role credential
can therefore change the password of any account.
The database check of the current hash prevents lost updates. It does not authenticate the player.
Only the API verifies the current password. Protect the role credential as access to all accounts.
The function still gives no write to items, gold or another account field.

## Password recovery

`EXTENSAO_COORDENADA`. The owner decided on 2026-12-23 that the address is optional and needs no confirmation.

1. The player can enter an address at registration. The API stores it in the same transaction as the account.
2. `POST /api/player/v1/password-reset` accepts `email`, `locale` and a Turnstile token.
3. The API answers 202 before it searches for the address. The answer is equal for a known and an unknown address.
4. One message has a link for each of the ten oldest accounts of the address.
5. The link opens `/new-password/#token=…`. The browser does not send the part after `#` to a server.
6. `POST /api/player/v1/password-reset/complete` changes the password and ends all website sessions of the account.

- A link works once and for 30 minutes. A password change ends all other links of the account.
- The database stores only the SHA-256 value of a link.
- The website role reads neither the addresses nor the links. Four functions in
  [`postgres_account_email.sql`](../../SOURCE/SERVER/internal/store/postgres_account_email.sql) are its only access.
- Only the registration transaction can add an address. Nobody can add one to an existing account through the website role.
- Limits for messages: 100 each hour in total, 5 each hour and 15 each day for a network, 3 each hour and 6 each day for an address.
- Only a request with a valid human verification uses a shared limit. Invalid requests cannot block the other players.
- The API makes three attempts to send a message. A stop waits up to five seconds for messages in progress. The player can ask again for a lost message.
- The log records outcome, number of accounts and network prefix. It contains no address and no link.
- The active game session follows the same rules as a [password change](#password-change).

**Accepted limits.** A wrong address at registration cannot be corrected on the website. The person who reads that mailbox
can change the password of the account. An account without an address needs a [staff link](staff-operations.md#password-link-for-a-player).
A staff account still needs its PIN after a recovery.

**Privacy.** The only purpose of the address is recovery. The registration page says so.
The address stays while the account exists. Deletion of the account row deletes the address and its links.

### Email service

Recovery stays off until all values are in the player API environment. Compose reads `private/player.env`.
The owner enters the credentials. Do not put them in Git, messages or command arguments.

| Variable | Value |
| --- | --- |
| `WYD_SMTP_ADDRESS` | Submission host and port of the provider, for example `smtp.example.com:587` |
| `WYD_SMTP_USERNAME` | User name from the provider |
| `WYD_SMTP_PASSWORD` | Password or key from the provider |
| `WYD_SMTP_FROM` | Sender, for example `WYD <no-reply@example.com>` |

The default service is Resend: host `smtp.resend.com:587`, user `resend`, and an API key as the password.
The mailbox of the sender can stay at another provider, for example iCloud.

1. Add the sender domain at the service, for sending only.
2. Copy the DNS records that its panel shows into the DNS zone. Use "DNS only" for CNAME records.
   Keep the MX, SPF and DKIM records of the mailbox provider.
3. Create an API key that can only send, and only for this domain.
4. Install a release with schema v27. Then run the script as root. It asks for the key without echo:

   ```sh
   sudo bash /srv/wyd-go/deployment/compose/enable-email.sh \
     /srv/wyd-go/deployment/compose/compose.yaml /srv/wyd-go/compose/release.env no-reply@example.com
   ```

5. Create a test account with your own address, and complete one recovery. Look for the message in the spam folder too.

The script changes only the four values in `private/player.env` and restarts only the player API.
It restores the previous values if the API does not start or refuses them.
For another service, add its `host:port` and user name after the sender. Use port 587 with STARTTLS, or port 465 with TLS.
The API refuses a connection without TLS. Some VPS providers block outgoing port 465, so prefer 587.

At most 50 recovery messages leave in one UTC day. The free plan of the service permits 100 a day for all domains of the owner.
`daily message quota` in the log shows that the limit stopped a message.

A line `password recovery failed` gives the failed step and the code of the provider.

## Outstanding product-plan features

- Change of the recovery address by a signed-in player.
- Staff-assisted recovery for an account without an address.
- Event calendar/registration/results and dedicated competitive rankings.
- Web marketplace, payments, cash/shop or website-authorized item transfers.
- Support-ticket lifecycle and staff assignment.
- Editable news/CMS publication and moderation workflow.
- War history, membership/leadership web actions.
- Public live world/map views or guaranteed live presence snapshots (the staff
  panel has a staff-only, bounded live map).

These are not enabled by adding routes alone. Each needs ownership, permissions,
authoritative commands, failures, persistence and acceptance criteria before
implementation. Cosmetic changes must not create an alternate write path that
bypasses the game actor or S2 persistence boundary.

The [public-launch ledger](public-launch.md) retains build/deployment evidence
for individual batches. Later guild, storage and progression entries supersede
earlier statements that those features are absent. Do not rewrite old receipts
as if they described the latest release.

## Guild marks

The guild leader manages the mark in the signed-in player panel (`/player`,
section Guild). `POST /api/player/v1/guild/mark` accepts a ready-to-use 16x12,
24-bit BMP of 630/632 bytes unchanged, or converts a PNG, JPEG, GIF or BMP up
to 64 KB. The player API stores each file in
`<guildmark-dir>/<target>/<guild:04>.bmp`. Caddy forwards the legacy
`/patch/guildmark/b<group:02><channel:02><guild:04>.bmp` path to the API.
The API resolves the current generation before serving the BMP. The
client downloads marks off the render thread from
`https://wyd.forjago.com/patch/guildmark/` from client 7.48.111 onward.
The client validates the complete BMP response.
The client creates textures on the render
thread, shows the mark next to the own character (score update) and other
characters (CreateMob), and retries a missing mark after five minutes.

The panel lists the account's memberships. The selected guild and character
stay visible when the owner confirms an upload or removal. Both commands
require the exact opaque `target` returned by `GET /api/player/v1/guild`.
The receipt includes that target and the guild ID. A mismatch requires a new selection.

The [mark projection](../../SOURCE/SERVER/internal/store/postgres_guild_public.sql)
reads committed guild rows and matches member names to account ownership.
Only the current leader can change a mark. A delayed directory export cannot
authorize a change or publish an older file. New guilds use their persisted
incarnation. Legacy rows use the full UTC creation instant when available.
Disable changes for a row with neither identity. Keep unbound legacy BMPs
offline until the leader uploads the mark again. Directory refresh reclaims
only retired generation files after a successful current roster read.

Before activation on existing schema v22, [check the mark view and portal role](operations.md#check-guild-mark-access-on-existing-v22-databases).
Startup checks the new view contract.
Coordinate the player API, panel and Caddy route. Verify both legacy URL schemes
and client refresh separately. No change can evict a cached texture immediately.
