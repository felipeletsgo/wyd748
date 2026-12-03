# Current project state

Reviewed on 2026-12-03. Use this page for the latest recorded deployment and
launch decisions. Use the owning documents for procedures and defect status.

## Active release 7.48.2

Game release `20261203T201602Z` runs both channels and the player API. The launcher feed starts at
`48200` and serves patch `48202`. Both channels require build `0x07480002`
or later in this release line. The public [download](https://wyd.forjago.com/download/)
still points to the verified full-client Drive ZIP. Launcher extraction and gameplay
acceptance remain pending. See the [patch receipt](../.agents/research/release-history.md#patch-48202).

Both channels continue to use the same PostgreSQL 18.6 database at schema v22.
Activation preserved the database, existing accounts and characters, and previous
release `20261202T012101Z`. Registration grants each new account one starter pack
in its shared Cargo. Recovery to the pre-reset release `20261121T172301Z` uses
the retained database `wydgo_before_7482_20261201`. See the
[full-client activation and recovery record](../.agents/research/release-history.md#vps-activation-of-7482).

## Source and candidate

The previous launcher feed and patches, including `48118`, are in the VPS
patch archive. The successor to the 7.48.2 baseline keeps the current protocol
and prefix. See the [reset procedure](client/launcher.md#7482-full-client-reset).

The server installs PostgreSQL schema v22 in an empty database. The startup
gate rejects legacy schemas before it fences game connections. See
[database setup](server/operations.md#prepare-postgresql) and the
[v22 candidate evidence](../.agents/research/release-history.md#postgresql-v22-beta-candidate-for-7482).

The source contains shutdown containment corrections, the effective `wyd_game`
restore gate, and the Go dependency updates. It also implements the PvP
challenge, the Noatum battle, and event-controlled tower spawns. The regression
for the Star Gem and Warp Scroll uses the actual 7.48 assets and EN/PT catalogs.
See the [launch audit snapshot](server/prelaunch-audit-2026-11-26.md#candidate-corrections),
[guild wars](guild-wars.md#noatum-and-player-challenge-runtime), and
[server operations](server/operations.md).

## Launch readiness

Keep the release in beta until these checks have evidence for the selected candidate.

| Acceptance | Evidence still required |
| --- | --- |
| Backup recovery | Restore a recent authorized archive as `wyd_game`. Record ownership, write and read after reopening. The synthetic local rehearsal verified the gate. [Restore procedure](server/public-launch.md#database-restore-rehearsal) |
| Launch topology | [IN-009](bug-register.md#in-009--standalone-channels-share-durable-instance-rows) passed local PostgreSQL checks. Run both Linux channel processes. Verify login, durable save, instance recovery after restart, channel transfer and relogin. [Deployment procedure](server/public-launch.md) |
| Final release artifacts | Match security and build checks to the executable hashes selected for launch. [Audit evidence](server/prelaunch-audit-2026-11-26.md#validation-and-release-evidence) |
| Client and advertised content | Verify launcher extraction and the release gameplay matrix on client 7.48 in PT and EN. Check challenge, Noatum, event towers and restricted item warps. [Bug register](bug-register.md#queue) · [Client adaptation](client/port-748.md) |

The [bug register](bug-register.md#queue) owns current report status.
The [persistence plan](server/critical-persistence-plan.md#current-gaps-and-acceptance-criteria)
owns recovery gaps. The [server correction plan](server/server-correction-plan.md#validation-and-delivery-gates)
owns reliability validation.

The [271-record client audit reconciliation](../.agents/research/client748-audit-reconciliation-2026-11-26.md)
records current source checks, historical receipts and acceptance limits.
The native DX11 client and Linux server packages are verified locally. The
client remains in beta pending loaded-module evidence in game for its exact
hash and the final cleanup. See the
[native client verification](client/performance-and-visuals-plan.md#native-build-and-package-verification)
and the [Linux server package verification](build-and-integration.md#linux-server-package-verification).

## Rollback and operations

Verify the launcher feed, admission minimum and running releases before
rollback. Follow [server operations](server/operations.md) and
[public deployment](server/public-launch.md) for authorized work.

## Historical records

The [release and implementation history](../.agents/research/release-history.md#november-2026-release-records)
keeps the earlier rollout records, hashes, backups and acceptance notes.
