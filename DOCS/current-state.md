# Current project state

Reviewed on 2026-11-26. Use this page for the latest recorded deployment and
launch decisions. Use the owning documents for procedures and defect status.

## Active release 7.48.117

The latest activation receipt records release `20261121T172301Z` on both
channels with patch `48117`. Both channels refused revision 116 and sent
revision 117 to credential validation. The rollback target is `20261121T171126Z`.
Launcher extraction and gameplay acceptance remain pending in the receipt.
See the [activation receipt](../.agents/research/release-748117-20261121.json).

## Source and candidate

`main` contains the admission contract for revision 118.
The public HTTPS feed returned patch `48117` on 2026-11-28. SSH rejected
the read-only check for the running game executables. The activation
receipt above remains the last verified game server identity.
Verify the matching launcher patch before activating a server that requires
revision 118. Follow the [launcher procedure](client/launcher.md#publishing-a-patch).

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
| Launch topology | Run both Linux channel processes against the restored database. Verify login, durable save, channel transfer and relogin. [Deployment procedure](server/public-launch.md) |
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
