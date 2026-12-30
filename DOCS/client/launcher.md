# WYD launcher and client patches

Use [current state](../current-state.md) for the recorded release. Use
[publish a patch](#publishing-a-patch) or
[build the launcher](#building-the-launcher) for procedures. Windows is the
only supported and distributed client platform; see the
[client platform decision](../architecture-map.md#client-platform-decision-2026-12-12).
The [launcher history](launcher-history.md) records past delivery. Add new release receipts to the
[release history](../../.agents/research/release-history.md).

## Launcher feed checks

Use the selected release receipt for the final feed number and ZIP SHA-256.
Run `NativeLauncherLanguageTests.exe --https-replay FEED NUMBER ZIP SHA256`
to check saved files offline. A baseline-only feed needs no ZIP.
Use placeholder arguments for its unused ZIP and hash.

The optional live test takes `DLL --https-live NUMBER SHA256` in a fresh
output directory. It checks the baseline and each successive ZIP name.
It downloads only the final patch when its number matches the receipt.
A reset-only feed skips the ZIP request. The test checks downloaded bytes
against the receipt before reporting success. It never extracts the ZIP.

The [November audit reconciliation](../../.agents/research/client748-audit-reconciliation-2026-11-26.md#item-by-item-record)
records that the distributed native launcher uses HTTPS (C-21) and that the
full package includes the x86 runtime installer (C-10). Clean Windows setup
and patch extraction remain acceptance checks. C-07 records the per-user WER
policy for concurrent clients. C-27 tracks a separate game transport decision.

## Crash capture release evidence

Keep `capture.log` and `receipt.json` together after the standard client build.
Pass the receipt to `Build-NativeClientRelease.ps1` with `-CaptureReceipt`.
Use the same option for patches that update `WYD.exe` or `WydCrashReporter.dll`.
Both packaging paths check the executable and reporter SHA-256 against the receipt.
The full-client builder checks and packages the installed pair from `SOURCE/CLIENT/client748/`.
Its archive verifier checks that both packaged hashes match the approved pair.
The gate requires all isolated crash scenarios to pass, including external logs and dumps for WER cases.
Builds without working WER remain pending. Gameplay acceptance has a separate record.

## Game window size

Select a resolution in the launcher settings, then start the game. The game
uses the saved `[RES]` entry as the window's client area. The frame supports
moving, minimizing, and closing. Alt+Enter toggles fullscreen and restores
the selected window size when returning to windowed mode.

## Native launcher retained (2026-11-02)

The owner requires the adapted native OnGame launcher. The replacement source
launcher and its projects, tests, manifest/blob tools and generated programs
have been removed. The native language extension remains under
`SOURCE/CLIENT/NativeLauncher/`; its PE adapter and validation scripts remain supported.
`Build-Client.ps1` builds the game and crash reporter without the removed project.
Native launcher SHA-256:
`85C9C648B389BE91CA348351590FCBEFA6752A4D4E849AFBBCB1F054CA12FDE2`.

The owner requires external full-client hosting. The site links to the verified
Google Drive baseline 7.48.100, with its archive size and SHA-256. No complete
client archive remains served by the VPS. Caddy retains only native patches,
guild resources and the portal. The earlier source-launcher and native full-ZIP
VPS downloads were withdrawn. Their dated verification receipts are historical.

The native feed now starts at 48100; patch 48018 is archived. The site points
to the external host, and the news is not published. The native launcher has
no automatic VC++ installation; the prepared local full client includes the
signed installer for manual use. See the
[retirement receipt](../../.agents/research/native-launcher-retirement-20261102.json).

## Building the launcher

`SOURCE/CLIENT/client748/WYDLauncher.exe` is an adapted copy of the native 7.47 launcher.
Its first adaptation is complete, and the generator of that step was removed on 2026-12-29.
[build_native_launcher_language.py](../../tools/client-assets/build_native_launcher_language.py)
adds the language controls and the HTTPS transport to the pinned executable.

| Adaptation | Detail |
| --- | --- |
| Update host | The adapted native transport upgrades the legacy patch strings to `https://wyd.forjago.com/patch/` before network access |
| FTP fallback | The fallback points to `127.0.0.1` and fails closed |
| Language | Every message, button, dialog label and the window title (`WYD 7.48`) is English before the language selection |
| Resolutions | The settings radios list the 11-entry `[RES]` table of this client (`NewApp.cpp` `stResList`) |
| Classic UI | Only RES 1 selects the classic UI |
| DirectX help | The help button opens `https://wyd.forjago.com/download/` |

Known residue: the MFC framework string tables (internal error messages)
remain Korean; they are not Portuguese and appear only on MFC failures.

## Client settings template

Patch 48205 delivers the tracked Windows version of
`SOURCE/CLIENT/client748/ClientSettings.txt` as `Defaults/ClientSettings.txt`.
Keep the personal root file outside the patch. Verify both a missing file
and a customized file after extraction. The [client settings loader](performance-and-visuals-plan.md#implementation)
handles installation on game startup.

## Traced protocol (Ghidra, native 7.47)

1. On start, the launcher reads `config.txt` (`[VERSION]` must be non-zero),
   `Music.txt` and `sound.txt`, normalizes values and rewrites them on exit.
2. It reads `update.htm` with one 8 KiB `InternetReadFile`, stores it as
   `update.dat` and requires the first line `[WYD]`.
3. `guilds.txt` is always downloaded first. The 7.48 client reads
   `./Guilds.txt` to show guild names; no packet carries them.
4. Each line is `<version> <file> [<file>...]` (`NOTIC w h url` shows a
   notice). The first line's version must not exceed the local version, or
   the launcher asks for a new full client. Files of every line whose version
   is greater than `[VERSION]` are queued; versions below 1000 are multiplied
   by ten.
5. If the newest version is in another ten-thousand range than the local one
   (`version / 10000` differs), the launcher asks for a new full client.
6. The legacy URL strings are upgraded to HTTPS before each request. The
   transport connects to port 443, validates the Windows certificate store,
   rejects redirects and disables FTP fallback. ZIPs are extracted over the client folder,
   creating folders, then deleted; `[VERSION]` advances after each patch.
7. **Start** copies `serverlist.<N>` over `serverlist.bin` if it exists (N is
   the server combo index, both entries are `WYD-Go`; no such file ships) and
   runs `WYD.EXE` from the launcher folder.

The launcher cannot delete files, replace itself while running, or verify
downloads beyond HTTPS status and ZIP CRCs. The adapted native transport
rejects certificate failures, redirects, foreign hosts and FTP fallback.

Client 7.48.110 included `SwapLauncher()`. This legacy path
can copy `TMPWYDLauncher.exe` over `WYDLauncher.exe` without authentication.
No migration patch or runtime acceptance was recorded for this path.

Client 7.48.111 removes this replacement and the startup call to
`Change.exe`. Both account creation dialogs open the official HTTPS registration
page. The message table supplies display text only for these dialogs.
Classification: `MODERNIZACAO_COMPATIVEL`.

Downloading the full client is not a technical requirement for launcher migration.
A small migration can preserve installed assets and settings. Before publication,
it needs authenticated HTTPS delivery, running-process handling, verified replacement,
failure recovery and client acceptance. The existing HTTP ZIP route alone does
not authenticate the first launcher or migration helper it delivers.

## Server feed

Caddy serves `/patch/` over HTTPS at `wyd.forjago.com`. HTTP requests receive
a 308 redirect to HTTPS. The distributed launcher connects directly over TLS.
Use the current full client package for installations with an HTTP-only launcher.

- `/patch/update.htm` and `/patch/patch-<version>.zip` from `/srv/wyd-go/patch`;
- `/patch/guilds.txt` from the game server's `Guilds.txt` export in
  `/srv/wyd-go/compose/guilds` (mounted at the `guilds_txt` directory of `server.txt`).

The current baseline is `[VERSION] 48200` in the distributed `config.txt`.
See the [full-client reset](#7482-full-client-reset).

### HTTPS-only patch delivery — 2026-12-21

The production Caddy configuration now redirects every HTTP request to
`https://wyd.forjago.com` with status 308. The `/patch/` feed, ZIPs and guild
export are served only from the HTTPS listener. The native launcher already
uses the HTTPS adapter, so its update flow remains compatible.

The release recovery verifier checks the HTTPS feed and archive once. It no
longer treats an HTTP launcher response as a required publication endpoint.
HTTP-only legacy launchers must install the current full client before they can
receive incremental patches.

## Release line 7.48

Traced in the operational launcher (pinned SHA-256 `A60DCA35…E2E901`, Ghidra
headless, 2026-10-23): the status text at `0x439ED8` is formatted at
`0x403F37` with `[VERSION] / 1000` and `[VERSION] % 1000`; the range check at
`0x4039D8` divides the local and newest versions by 10000 (`0x68DB8BAD`,
shift 12) and asks for a full client when they differ; `0x402946` rejects a
first feed line newer than the local version. The launcher keeps
`[VERSION]` in an int. The game's `WYD748_LoadClientConfig` used to bound every
key to `short`, so 48001 rejected the whole `config.txt` and the client fell
back to full-screen defaults; `VERSION` is now an int (> 0) while every other
key keeps the short range, with regression tests. The multilingual launcher build
changes only that format to `Ready to play.  (Version 7.%d.%03d)`, so
`[VERSION] 48001` shows **7.48.001**. All other native code and data stay
byte-identical.

The full-client reset retires every 100xx patch. The feed baseline is
`[WYD]` + `48001 notice.txt`: an old client (10045, range 1) sees a newer
first line and a different range and is told to download the full client.
Patches of this line are 48002..49999 (7.48.002..7.49.999), enforced by
`Build-ClientPatch.ps1`, `Publish-ClientPatch.ps1` and `vps/publish-patch.sh`;
build the first one with `-From` the commit that produced the 7.48.001 full
client. Each patch also raises the compiled admission revision
([contract v2](../login-dispatch.md)).

Activating the reset on the VPS is a one-time, authorized operation after the
full client is downloadable: upload `vps/update.htm` and `vps/reset-patch-feed.sh`
and run `sudo bash reset-patch-feed.sh <uploaded update.htm>`. It moves the
current list and every `patch-*.zip` to `/srv/wyd-go/patch-archive/<UTC>/`
(nothing is deleted) and installs the baseline list last. Then activate the
server release carrying contract v2 and deploy the portal.

## 7.48.2 full-client reset

The full-client package is 7.48.2. The native updater stores `[VERSION] 48200`
and displays `7.48.200` with its existing three-digit counter format.
The first successor patch is `48201`. The game protocol stays at `748`.
See the [admission contract](../login-dispatch.md#client-build-admission-for-7482).

Publish the complete client externally and verify the downloadable files.
Then use `reset-patch-feed.sh <prepared-update.htm> 48200` to archive the
previous feed and install the baseline `[WYD]` with `48200 notice.txt`.
The higher first line asks users with an older counter to download the full
client. Verify the new feed and activate the matching server on both channels.

## Player runtime prerequisite

`WYD.exe` requires the dynamic x86 Visual C++ runtime. The native full client
includes the signed Microsoft installer at `prerequisites/vc_redist.x86.exe`.
The November 26 audit verified installer version 14.51.36247.0 against the toolset requirement 14.51.36244.0.
It checked the Microsoft signature and confirmed that revision 118 imports `MSVCP140.dll` and
`VCRUNTIME140.dll`. See the [prerequisite evidence](../../.agents/research/client748-audit-reconciliation-2026-11-26.md#follow-up-on-partial-and-unverified-items).
`tools/deployment/Stage-ClientRuntime.ps1` verifies its Microsoft signature,
version and hash before packaging. It does not install software.

The native launcher does not provide the removed launcher's automatic runtime
check or installer button. If Windows reports a missing runtime, run the included
Microsoft installer and follow its prompts. Clean-machine installation and any
required reboot remain pending acceptance.

## Run the client with Wine

> Retired on 2026-12-12. Windows (Win32 x86, native Direct3D 11) is the only
> supported and distributed client platform. See the
> [client platform decision](../architecture-map.md#client-platform-decision-2026-12-12).

Linux client execution is not supported. An OpenGL Linux port was attempted
and rejected due to complexity, and the experimental Wine helper
(`SOURCE/CLIENT/Run-ClientWine.sh`) is retired and unmaintained. Do not track
Linux client acceptance or treat Wine as a supported distribution target.

## HTTPS launcher migration decision (2026-11-02)

Superseded by the owner's explicit native-launcher requirement on November 2.
The alternative C++ launcher, self-update implementation, format-1 feed builder,
publisher and tests were removed. Existing native settings, language selection,
site integration and `update.htm`/ZIP updates remain the supported product.

The later native-launcher follow-up added HTTPS-only transport through its
existing language extension while preserving the native feed and ZIP protocol.
The client now updates through that adapted launcher. Automatic VC++
installation remains unavailable: the external full client includes the signed
Microsoft installer for manual use, and clean-machine acceptance remains open.
See [native HTTPS transport](launcher-history.md#native-https-transport-distributed-externally-2026-11-02)
and the [current release record](../current-state.md).

The earlier publication evidence remains in
[release 748018](../../.agents/research/release-748018.json), marked superseded.
The source-launcher manifest and blob endpoints are withdrawn. Do not reintroduce
that launcher or its protocol as a substitute for the native product.

<a id="local-https-packaging-and-verification-2026-11-02"></a>
## Native full-client packaging (2026-11-02)

Classification: `MODERNIZACAO_COMPATIVEL`. Game packets, revision 18 and native
patching remain unchanged. Use a new output directory and immutable download name.

```powershell
pwsh -NoProfile -File tools/deployment/Build-NativeClientRelease.ps1 `
  -Release '<new-release-id>' -Version 48018 -OutputDirectory 'build/<task>/native-client' `
  -CaptureReceipt 'build/temporary/client-build/capture-receipts/<id>/receipt.json'
python -B tools/deployment/build_native_client_release.py verify --output 'build/<task>/native-client'
```

The builder checks the pinned native image, required launcher DLL and artwork,
reviewed asset roots, runtime receipt, source hashes and every archive entry.
The standalone verifier requires the install files and a file in each asset root.
It uses Visual Studio's `dumpbin` to inspect the PE inputs before creating
the ZIP. The game must import Direct3D 11. Legacy graphics imports fail
packaging. The receipt records the inspected imports and file hashes.
It rejects linked paths, collisions, unexpected binaries and output overwrite.
It excludes logs, dumps, screenshots and private settings. Generated defaults
apply only to fresh full installations; incremental patches preserve user settings.
The full ZIP includes the Microsoft installer, with manual installation guidance.
No alternate launcher, manifest/blob feed or self-update executable is generated.

Keep `release.json` private; it contains local paths and source provenance.
Build and verify the portal before publishing its new download metadata.
Archive checks, native extension tests and client builds do not establish visual
launcher acceptance or a fresh Windows installation.

## Crash reporter registration (maintenance)

Before registration, the client checks the longest temporary dump name with full-width process and thread IDs.
A path that cannot fit all 32 names makes external reporting unavailable. See `client-debug.log` for the HRESULT.
The client reuses a compatible per-user registration and leaves other existing values unchanged.
The registration uses `HKCU\Software\Microsoft\Windows\Windows Error Reporting\RuntimeExceptionHelperModules`
with the absolute `WydCrashReporter.dll` path as the value name and `REG_DWORD` 0.
Only newly created client values receive an ownership record in `HKCU\Software\WYD-Go\CrashReporterOwners`.
Normal exit unregisters the running module only. Concurrent clients keep their registration.

For managed removal, close all clients at the old path and complete folder removal first.
Run [Complete-ClientRemoval.ps1](../../tools/client-assets/Complete-ClientRemoval.ps1) under the same user from outside the removed folder.
Supply the original absolute `-InstallDirectory` and `-RemovalCompleted`. Use `-WhatIf` to preview the target.
The command never removes folders. It retains active installations, changed values and registrations without matching ownership.
Report unmanaged moves separately. A missing folder alone does not authorize cleanup.

The reporter creates a temporary file exclusively and flushes it before
publishing the dump. It uses the process and thread IDs in the first name.
It tries numbered alternatives when a temporary file or dump already exists.
The reporter tries at most 32 names and records the result in `wer-crash.log`.
See the [filename regression](../bug-register.md#b1108-repeated-process-and-thread-ids-can-discard-crash-dumps).

## Publishing a patch

A patch is the set of client files added or changed between two commits:

```powershell
$version = 48005 # Use the live maximum plus one; keep the value in 48002..49999.
pwsh -NoProfile -File tools/deployment/Build-ClientPatch.ps1 -From <released commit> -To HEAD -Version $version
pwsh -NoProfile -File tools/deployment/Publish-ClientPatch.ps1 -Version $version -SshTarget <user@host> -IdentityFile <key>
```

The current release line accepts versions from `48002` through `49999`.
The version in the example is illustrative.
Read the live feed before each publication and use its maximum plus one.

The default patch and full-client builders apply the [launch content policy](../server/public-launch.md#launch-content).
The patch publisher checks all ten launch catalogs before opening an SSH session.
It refuses incomplete archives and catalogs that retain reserved QA entries.
Every launch patch includes all ten base, EN and PT catalog, name, help and wide-effect files, even across an unchanged beta catalog.
The builder blanks reserved item slots, recomputes checksums and removes their names, help and wide effects.
Keep `-BetaQA` patches on isolated test installations. Never publish them to the production feed.

`Build-ClientPatch.ps1` takes bytes from Git with `core.autocrlf=true`
pinned (a fresh Windows clone), skips `config.txt`, `ClientSettings.txt` and
`lang.txt`, refuses `WYDLauncher.exe` and `WYDLauncherLanguage.dll` (the running
launcher cannot replace itself or its loaded extension), and reports deletions,
which players keep. It verifies the partial ZIP before moving it into place.
`Publish-ClientPatch.ps1` uses a separate upload directory for each attempt.
Compose preparation and publication use the same feed reader. Keep one `notice.txt` baseline,
increasing revisions, matching ZIP names and valid `NOTIC` entries. A reset can contain only the baseline.
Both paths check every listed ZIP. Reconcile unlisted archives before preparation.
Only publication can reuse an interrupted upload with the same version and digest.
The server validates the ZIP and its SHA-256 digest under the feed lock. It
publishes the ZIP before replacing `update.htm` and keeps the prior feed in
`.update.htm.previous`. Retry an interrupted publication with the same version
and ZIP. A launcher change requires a new full client.

Keep one [revision index](../../SOURCE/SERVER/web/portal/src/data/release-index.json) entry per published launcher revision.
Use the changelog date and a receipt under `.agents/research/`. A suffix after `#` identifies a release history heading.
Use `article` for published news. Keep `hold` for drafts awaiting approval.
Use `changelog-only` for historical releases without a separate article. Never turn a missing article into an approval.
The build checks article dates, revision order and the latest download manifest.
Run the release index test from a checkout containing the receipts after building the portal.

The local multilingual candidate preserves this native updater and adds a
source-built language selector to its main dialog. Build and install with
`pwsh -NoProfile -File tools/client-assets/Build-NativeLauncherLanguage.ps1`.
Distribute `WYDLauncher.exe` and `WYDLauncherLanguage.dll` together. See the
[multilingual client contract](multilingual-client.md) for pinned provenance,
the `lang.txt` contract, automated coverage and remaining visual validation.
The [7.48.001 full client](launcher-history.md#full-client-748001-2026-10-23-published) first published this pair.

Every client patch is a mandatory update. The game server rejects, before
authentication, any client whose compiled build revision is below its minimum
([client build admission](../login-dispatch.md)). Each patch therefore raises
`client_build::Revision` and the server's `MinimumClientBuildRevision`
together, one above the last published revision, and ships with the server
release that enforces it: publish and verify the patch first, then activate
the server. Record the revision in the patch receipt. Retired v1 line: patches
up to 10042 predate the gate; 10043, 10044 and 10045 carried revisions 1-3.
Release line 7.48: the 7.48.001 full client carries revision 1, so patch 48002
carries revision 2.

### Limit of the patch list

The publication tool refuses a patch list of more than 8,000 bytes. Each patch
uses 23 or 24 bytes, so the list holds approximately 330 patches. From base
48200 the limit is near patch 48530. Before that patch, plan a new full client
with a reset of the list. The recovery tool accepts versions up to 48999.

### Website release notes

Every published patch or player-visible server release also updates the
website: the `clientRelease` receipt and a `changelog` entry in
`SOURCE/SERVER/web/portal/src/data/public-content.ts`, and a player-facing news
post as a new file `SOURCE/SERVER/web/portal/src/content/news/<slug>.md`. A post
has `number` (the next one after the highest existing), `slug` (same as the
file name), `date`, `category`, `title` and `summary` front-matter lines.
Add `title-pt` and `summary-pt` for Brazilian Portuguese. Place English
paragraphs first, then add a line with `--- pt-BR ---` and the translated
paragraphs. Separate paragraphs with blank lines. The build rejects HTML and
incomplete translations. `tests/news-content.test.mjs`
checks every post, and `tests/public-content.test.mjs` fails when News does not
mention the latest published patch. Build the portal, run its tests and
deploy it with the release.

## Validation state

- Patcher: every original string, code byte and dialog verified against the
  7.47 image; output dialogs contain no non-ASCII text; code and data
  sections are byte-identical apart from the listed patches (automated).
- Feed: `https://wyd.forjago.com/patch/update.htm` and `/patch/guilds.txt`
  return 200. Every HTTP path redirects to HTTPS with status 308.
- Patch builder: a dry run produced a valid ZIP whose entries match the
  client tree.
- Not yet `CLIENT_TESTED`: the launcher window, settings dialog, a real
  patch download and **Start** need a person to run them.
