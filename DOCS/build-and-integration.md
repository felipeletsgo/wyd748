# Build and integration

The paths below start at the repository root. Relative server data paths are
resolved from `SOURCE/SERVER/`.

## Server

Requirements:

- Go at the exact or compatible version specified in `SOURCE/SERVER/go.mod`;
- Node.js `22.12` or later to build the Astro staff panel;
- PostgreSQL for startup and database integration tests.

The versioned `data/config/server.txt` enables the panel. In a fresh clone,
build the panel before first startup or disable `web_admin_enabled`.
The portal generates its catalog, static pages, and build cache under
`build/temporary/server-portal/`. Astro keeps its local type declarations
in the ignored `.astro/` directory next to `tsconfig.json`.

```powershell
pwsh -NoProfile -File tools/web-admin/Start-WYDAdmin.ps1 -NoBrowser

$repoRootPath = (Get-Location).Path
$serverOutput = Join-Path $repoRootPath 'build/server'
New-Item -ItemType Directory -Force $serverOutput | Out-Null
Push-Location SOURCE/SERVER
try {
    go test -count=1 ./...
    go vet ./...
    go build -o (Join-Path $serverOutput 'tm.exe') ./cmd/server
    go build -o (Join-Path $serverOutput 'account-create.exe') ./cmd/account-create
    go build -o (Join-Path $serverOutput 'player-api.exe') ./cmd/player-api
} finally {
    Pop-Location
}
```

| Output | Purpose |
| --- | --- |
| `build/server/tm.exe` | game server with integrated staff panel |
| `build/server/account-create.exe` | interactive local account registration |
| `build/server/player-api.exe` | public account, player, ranking and guild API; keep the listener private behind HTTPS |
| `build/temporary/server-portal/dist/` | static assets for the integrated panel and server packaging |

Start `build/server/tm.exe` with `SOURCE/SERVER/` as the current directory; starting
it from the repository root makes relative `data/...` paths point to the wrong
location.

```powershell
Push-Location SOURCE/SERVER
try {
    & ..\..\build\server\tm.exe
} finally {
    Pop-Location
}
```
See [server operations](server/operations.md) for database, configuration,
accounts, ports, shutdown, and backups.

The server reads the file selected by the last parsed `-config` flag. Flags
end at `--` or the first positional argument. An explicitly supplied path or
address flag overrides the corresponding value from the selected file.

The deployed player API is separate from the game process and normally listens
on loopback port `8083`. `cmd/account-api` remains a legacy registration utility,
not the current public deployment entry point. The staff listener on `8082`
must also remain private. See [current deployment state](current-state.md).

### Linux server package verification

On 2026-11-28, the repository build moved the portal catalog, static pages,
and cache to `build/temporary/server-portal/` (`MODERNIZACAO_COMPATIVEL`).
The local server and release script use that output. The Linux package
continues to serve the staff panel from `game/web/` and the public site
from `web/`.

- **AUTOMATED TESTED.** Astro checked 116 files without diagnostics. The
  build produced 3,322 pages and all 117 portal tests passed. Packaging
  rejected missing portal output before staging. `go test ./...` and
  `go vet ./...` passed.
- **STATICALLY VERIFIED.** The working-tree package contains 7,765 files
  verified against its manifest. It includes three Linux AMD64 binaries.
  Every `game/data/` entry matches the previous archive. The staff pages
  appear only under `game/web/`. The game and player API are the only
  changed payload files.
- `RELEASE/SERVER/WYD-server-linux-amd64-reorg-portal-20261128.tar.gz`
  has SHA-256 `32367F6AFCA69FC3D0D28A71C6EFBFC55EB8CC809CA7B8B767B422BCE5D1C34B`.
  The package was verified locally. The tree keeps its manifest without the archive.
- The former portal `dist/` and generated catalog were moved to the ignored
  `build/pre-push-portal-20261128/` directory. The inventory in
  `build/dx11-reorg-20261128/portal-output-before.csv` records 3,343 files
  and 9,568,699 bytes. That directory also holds the build logs and package receipt.

### Database and race-test gates

Use a disposable local PostgreSQL database for integration tests, never the
operational database. `WYD_TEST_POSTGRES_URL` enables the store/S2 fixture tests;
they can create schema and write test data. A green package with skipped tests
does not prove those paths. Keep fixture URLs in the current shell, not in
versioned files, and record leaf skips as well as package results.

Run integration tests from the repository root with supported CGO tooling.
Set `WYD_TEST_POSTGRES_URL` to the isolated fixture.
Run packages serially when they share one database. The game process tests
end other game connections in that database to verify process replacement.

```powershell
$env:CGO_ENABLED = '1'
Push-Location SOURCE/SERVER
go test -p 1 -race -count=1 -timeout=300s ./...
go vet ./...
Pop-Location
```

| Conditional gate | Prerequisite |
| --- | --- |
| Store/S2 PostgreSQL tests | `WYD_TEST_POSTGRES_URL` points to a disposable writable database |
| Player API PostgreSQL tests | `WYD_TEST_PLAYER_OWNER_URL`, `WYD_TEST_PLAYER_DATABASE_URL` and `WYD_TEST_PLAYER_PRIVILEGES` identify an isolated fixture and its role grants |
| Payment PostgreSQL tests | `WYD_TEST_PAYMENT_OWNER_URL`, `WYD_TEST_PAYMENT_DATABASE_URL` and `WYD_TEST_PAYMENT_PRIVILEGES` identify the isolated `wyd_payment_validation` database. The test deletes its data |
| `TestStartWebAdminPostgres` in `cmd/server` | Separate `WYD_WEB_TEST_DATABASE_URL`; an initialized compatible database accessible through the read-only pool. This test does not migrate or seed it |
| `TestProjectAccountsUseCurrentSchema` in `internal/store` | Optional local `SOURCE/SERVER/data/accounts/*.json` fixtures; absent/empty local accounts produce a skip. Do not publish private account snapshots to satisfy it |

CI runs TestPlayerDatabaseIntegration once on wyd_portal_validation with separate owner and player roles.
It restores that database into wyd_restore_validation and checks TestRestoredGameDatabase for ownership and durable writes.
The remaining suite includes TestDurableQuotaIntegration, TestPaymentOrdersIntegration and TestStartWebAdminPostgres.
The [JSON verifier](../tools/repository/verify_database_tests.py) requires each named test to pass once in its expected report.
It also requires successful package completion and one positive restored account count.
The [restore rehearsal](../tools/deployment/vps/test-database.sh) requires both portal and restore passes from the same binary and a separate numeric account count.

The October 7 [S2 audit](server/s2-closure-audit-2026-10-07.md)
records a passing full race suite with its S2 PostgreSQL fixtures enabled, but
the two other conditional gates above skipped. That result is reusable for
unchanged code/inputs; documentation-only corrections need links/layout and
whitespace validation, not another product build or full suite. Actual
transport-loss/restart recovery remains distinct from injected worker outcomes.

## Server probe checks

The default-queue arrival probe checks the session, scene completion and visible objects after draining.
The serialization probe checks each write and reads back the saved character, gold and inventory outside the timed interval.
Timing measurements have no pass threshold.

Use an independent empty PostgreSQL database for each cold-start check.
`TestHellGateFixtureChannelGuards` checks both fixture channels before fencing.
`TestGuildSyncFixtureInitialCommit` checks the initial guild write through a second process identity.
The shared pickup fixture uses a controlled World clock for admission and expiry.

## CI and runtime

The versioned workflow checks repository layout, research, assets, the Go
server with PostgreSQL, and the C++ client on Windows. It neither publishes
nor configures an external server. The local runtime is the native
`build/server/tm.exe` process started from `SOURCE/SERVER/`. Production runs the
Linux binaries in the [Compose project](server/public-launch.md#compose-deployment).

The historical `cmd/npcconvert` converter is not part of the runtime. When its
input format is needed, it requires explicit `-in` and `-out` arguments; it
does not fetch external projects or write active data by default. Review
converted results before incorporating them into `data/`.

## Client

Use Windows, PowerShell 7, Visual Studio with C++ x86 and toolset v145, and
the Windows SDK. Build the native Direct3D 11 client against the SDK. Windows
(Win32 x86) is the only supported and distributed client platform; OpenGL and
Linux client ports are out of scope (see
[client platform decision](architecture-map.md#client-platform-decision-2026-12-12)).
The first build retrieves the pinned DirectXTex source from GitHub,
verifies its SHA-256 and keeps the source and generated x86 library under
`SOURCE/CLIENT/TMProject748/Dependencies/DirectXTex/`. Include the upstream MIT notice in a
distribution that contains that library. The `build/temporary/client-build/` tree remains
disposable build output and is never the only dependency location.
The pinned WebView2 SDK is kept under `SOURCE/CLIENT/TMProject748/Dependencies/WebView2/` and is
restored by its bootstrap when either pinned input fails SHA-256 verification.
MSBuild runs both bootstrap scripts before compilation. Each checks the versioned JSON manifest under `tools/client-assets/`.
DirectXTex checks the public header and inline file with a nonempty Win32 library. Otherwise it checks all source inputs.
Each bootstrap verifies the archive and extracted inputs before replacing the version directory.
Previous directories remain under `build/temporary/client-build/`.
Run `tools/client-assets/Test-ClientDependencyCache.ps1` after the Release build to test offline recovery on copies.

Windows CI runs `tools/client-assets/Test-NativeLauncherOffline.ps1` with the newly built x86 DLL.
The offline tests require neither an installed launcher nor the live feed. Keep the pinned bootstrap fixture for release validation.

```powershell
pwsh -NoProfile -File SOURCE/CLIENT/Build-Client.ps1 -Configuration Release
```

The default script builds and validates the native DX11 candidate in
`build/temporary/client-build/TMProject748/Release/WYD.exe`. It runs architecture, socket,
crash-capture and DX11 graphics gates. The build output stays under
`build/temporary/`. After the gates pass, the script installs `WYD.exe` and
`WydCrashReporter.dll` in `SOURCE/CLIENT/client748/` and verifies their SHA-256.
Both client and launcher use [the pair installer](../tools/client-assets/install_client_pair.py) under one Windows file lock.
It stages files beside their destinations and records previous contents and absences before replacement.
The next installation recovers any pending switch before it changes files.
Keep `build/temporary/client-build/installation/` intact during recovery. Preserve the rollback folder named in the launcher receipt.
If an updated file is locked, close its owner and rerun the installation.
Use the packaging procedure to prepare a release archive.

The adapted native launcher remains separate from the game solution. Validate
its language extension with `Build-NativeLauncherLanguage.ps1 -NoDeploy`.
Its source is in `SOURCE/CLIENT/NativeLauncher/`. The alternative launcher is removed.
Use the [native packaging route](client/launcher.md#native-full-client-packaging-2026-11-02)
for a full installation with the native launcher and signed runtime installer.
Keep the resulting full-client ZIP on the owner's external file host, not the VPS.

Use `-NoDeploy` for CI or build-only checks. The script reports artifact paths
and SHA-256 in both modes. Record client execution separately as `CLIENT-TESTED`.

The socket suite and the [client I/O test](../SOURCE/CLIENT/TMProject748/tests/test_client_io_probe.py)
run before the crash-capture gate. The I/O test uses Python, a loopback HTTP
server on an ephemeral port, and a temporary asset file. It checks WinINet
body bounds, asynchronous cache results, and missing-asset recovery.

The native Direct3D 11 gate runs in both modes. The script
checks and hashes the executable and crash reporter in the same native
output directory. The crash-capture suite uses that native reporter.
The gate runs the pipeline and field scene tests on WARP in the selected
configuration. It runs the frame adapter test in Release.
`D3D11FrameRendererTests.exe` links the client renderer with a console
test entry point. It exercises frame submission, readback, and recovery.
Find the field scene metrics and captures in
`build/temporary/client-build/dx11/<configuration>/native-field-gate/`.

## Boundary between projects

The client sends intentions; the server validates them and responds with
authoritative state. For contract changes, record direction, opcode, size,
offsets, packing, rejections, and compatibility before implementing both
ends. The 7.69 architecture may remain where it does not impose incompatible
resources or formats; do not assume equivalence between versions.

Builds and tests do not prove connection, login, world entry, or
logout/relogin. Those flows require integrated validation with the built
client and current server. Each workstream's status is recorded in the
[research records](../.agents/research/client748/README.md); the
[client port](client/port-748.md) and [opcode catalog](wire-opcode-catalog.md)
identify known gaps. A historical handoff is not a live roadmap.

## Organization

```powershell
pwsh -NoProfile -File tools/repository/Test-RepositoryLayout.ps1
```

The command checks the inventory, local Markdown links, unique repository
rules, and authored documentation outside source trees. Generated client
build artifacts and installed frontend dependencies are excluded. Use
`-UpdateMap` only when inventory paths, entries, or categories change;
content-only changes do not require regenerating the map.

The `references/client748/` collection is evidence; its patchers are
historical, not active development tools.

<a id="windows-setup"></a>
## Windows checkout setup

<a id="windows-setup-windows-development-environment-for-wyd-go"></a>

This guide covers setup of the current checkout on Windows. For dependency
versions, consult `SOURCE/SERVER/go.mod`, `SOURCE/SERVER/web/portal/package.json`, and
the `.vcxproj` projects first. Do not reuse paths, executables, or credentials
from earlier installations.

<a id="windows-setup-tools"></a>
### Tools

- Git and PowerShell 7 (`pwsh`);
- the Go version declared in `SOURCE/SERVER/go.mod`;
- Node.js compatible with `SOURCE/SERVER/web/portal/package.json`, and `npm`;
- Visual Studio with MSBuild, x86 C++ tools, and the toolset specified in
  `SOURCE/CLIENT/TMProject748/TMProject748.vcxproj`;
- PostgreSQL and `psql` for server persistence;
- Python and Java only when native/Ghidra research requires them.

Use the [client build prerequisites](#client) for the graphics dependencies.
Keep the Ghidra project and its data outside the repository.
`references/client748/` contains read-only historical evidence.

<a id="windows-setup-prepare-the-checkout"></a>
### Prepare the checkout

Run from the repository root:

```powershell
git status --short
git rev-parse HEAD
pwsh -NoProfile -File .\tools\repository\Test-RepositoryLayout.ps1
go version
node --version
npm --version
psql --version
```

Preserve local changes before updating or moving the checkout. A fresh clone
does not replace untracked or ignored files, Ghidra projects, or secrets.
Keep credentials out of Git. See [Server operations](server/operations.md) for
`WYD_DATABASE_URL`, database setup, and backups.

<a id="windows-setup-build-and-validate"></a>
### Local client connection

Use the [client build procedure](#client) and [integration gates](#boundary-between-projects) above.

Run the server with `SOURCE/SERVER/` as its working directory. Run
`tools/client-assets/New-LocalServerList.ps1` from the repository root to create
`SOURCE/CLIENT/client748/serverlist.local.bin`. Use `-Force` to replace an
existing loopback-only override. The generator compares encoded bytes exactly and preserves identical files. Reopen the client after changing the list.

Select **WYD-Go** for VPS channels or **Teste** for local channels. The local
group uses `127.0.0.1:8281` and `127.0.0.1:8282` by default. Pass
`-ChannelPorts @{1 = 18281; 2 = 18282}` to change those ports. The optional
`-StatusUrl` supplies local population counts. Game connections work without
the population feed.

The versioned `sn.bin` names both groups. The public `serverlist.bin` exposes
only **WYD-Go**. Keep the ignored override in the development runtime. See
[server operations](server/operations.md) to start the local server.
