# WYD 7.48 — client and server

WYD-Go 7.48 monorepo: an authoritative Go server and a C++ client adapted for
the 7.48 runtime. Some flows still require in-game validation; a successful
build is not equivalent to testing them in the client.

Start with the [current state and continuation queue](DOCS/current-state.md)
to distinguish the working tree, installed client, and live VPS release.

| Location | Contents |
| --- | --- |
| `SOURCE/SERVER/` | Go server, configuration, and authoritative data |
| `SOURCE/CLIENT/TMProject748/` | C++ client source and tests |
| `SOURCE/CLIENT/client748/` | 7.48 client runtime and assets |
| `DOCS/` | Architecture, operations, and contract documentation |
| `references/` | Optional local-only, Git-ignored research material |

## Quick start on Windows

This procedure starts PostgreSQL, builds the web panel and server, creates an
account, and leaves the game server listening on TCP port `8281`.

### 1. Prerequisites

- PowerShell 7;
- the Go version specified in [`SOURCE/SERVER/go.mod`](SOURCE/SERVER/go.mod) (currently `1.26.5`);
- Node.js `22.12` or later, with `npm`;
- PostgreSQL 16 or later, with `psql` available in the terminal.

Clone the repository and open PowerShell at its root. Confirm that the
PostgreSQL service is running; on Windows, its name includes the installed
version:

```powershell
Get-Service -Name 'postgresql*'
```

If it is stopped, start it from an administrative PowerShell session with
`Get-Service -Name 'postgresql*' | Start-Service`. Create a dedicated role and
database in the SQL Shell (`psql`):

```powershell
psql -U postgres -d postgres
```

```sql
CREATE ROLE wydgo LOGIN PASSWORD 'wydgo-local';
CREATE DATABASE wydgo OWNER wydgo;
\q
```

Do not repeat these commands if the role and database already exist. Use a
different password in production, and expose port `5432` only to the private
or local network.

### 2. Configure the database and build

Set the environment variable in the same terminal that will start the server.
The PostgreSQL schema is installed and validated automatically on first boot.

```powershell
$env:WYD_DATABASE_URL = 'postgres://wydgo:wydgo-local@127.0.0.1:5432/wydgo?sslmode=disable'

pwsh -NoProfile -File .\tools\web-admin\Start-WYDAdmin.ps1 -NoBrowser

$serverOutput = Join-Path (Get-Location).Path 'build/server'
New-Item -ItemType Directory -Force $serverOutput | Out-Null
Push-Location .\SOURCE\SERVER
try {
    go build -o (Join-Path $serverOutput 'tm.exe') ./cmd/server
    go build -o (Join-Path $serverOutput 'account-create.exe') ./cmd/account-create
} finally {
    Pop-Location
}
```

The web-panel script only prepares web files; it does not start or stop the
server. To work without the panel, set `web_admin_enabled=false` in
[`SOURCE/SERVER/data/config/server.txt`](SOURCE/SERVER/data/config/server.txt) and skip that script.

### 3. Start the server

Always run it from `SOURCE/SERVER/` because `data/config/server.txt` uses paths relative
to that directory.

```powershell
Push-Location .\SOURCE\SERVER
try {
    & ..\..\build\server\tm.exe
} finally {
    Pop-Location
}
```

A successful boot reports authoritative PostgreSQL and finishes with the game
listener at `0.0.0.0:8281`. If the panel is enabled, open
`http://127.0.0.1:8082/admin/`. Change the example `admin_access_pin` before
using the panel outside a local environment. The administrative account must
also be authorized in `SOURCE/SERVER/data/config/staff.json`.

Use `Ctrl+C` so the server can drain persistence and shut down. Before a
subsequent start, check PostgreSQL. Then repeat the server command above.

```powershell
Get-Service -Name 'postgresql*'
```

### 4. Create an account

In the integrated panel, sign in with an authorized staff account and the
six-digit `admin_access_pin`, then open `http://127.0.0.1:8082/admin/#accounts`.
Creating accounts requires the corresponding staff capability and a valid
authenticated session; the PIN alone does not authorize anonymous creation.
Registration creates a regular account without administrative permissions.

To bootstrap the first account, or register locally without the panel, run the
local utility in another PowerShell session from the repository root:

```powershell
$env:WYD_DATABASE_URL = 'postgres://wydgo:wydgo-local@127.0.0.1:5432/wydgo?sslmode=disable'
Push-Location .\SOURCE\SERVER
& ..\..\build\server\account-create.exe
Pop-Location
```

The utility prompts for a username and password. Do not pass the password on
the command line.

### 5. Connect the client

Point the client to the server host's IP address or domain and TCP port `8281`.
For local testing, use `127.0.0.1`; from another computer, allow only
`8281/TCP` through the firewall and use the reachable host address. Keep the
PostgreSQL endpoint and administrative ports private.

To rebuild and install the client into the local runtime:

```powershell
pwsh -NoProfile -File .\SOURCE\CLIENT\Build-Client.ps1 -Configuration Release
```

The script installs the result as `RELEASE/CLIENT/WYD.exe`. For local
development, create an ignored loopback override without changing the shipped
public server list:

```powershell
pwsh -NoProfile -File .\tools\client-assets\New-LocalServerList.ps1
```

The client prefers `serverlist.local.bin` when present. Move that override out
of the runtime before connecting to the VPS; launcher updates do not remove
it. Use `tools/client-assets/Set-ServerListEndpoints.ps1` for reviewed endpoint
changes, and never edit a server-list binary as text. See the
[Windows setup guide](DOCS/build-and-integration.md#windows-setup) for the full
procedure.

## Quick troubleshooting

- PostgreSQL is configured but `WYD_DATABASE_URL` is empty: set the variable
  in the same process or terminal that starts the server.
- `connection refused` on `5432`: start PostgreSQL and check the host, port,
  username, and database in the URL.
- The game does not connect: confirm that the server announced
  `0.0.0.0:8281`, the client uses the correct address, and `8281/TCP` is open.
- The panel did not start: generate `SOURCE/SERVER/web/portal/dist` with
  `tools/web-admin/Start-WYDAdmin.ps1` or disable the panel in the configuration.
- `data/...` paths cannot be found: the process was started outside
  `SOURCE/SERVER/`.

The [server operations guide](DOCS/server/operations.md) covers the database,
accounts, panel, security, backup, and shutdown. Build and validation gates
are documented in [Build and integration](DOCS/build-and-integration.md).

## Documentation

- [Task-based index](DOCS/README.md)
- [Current state](DOCS/current-state.md)
- [Website feature status](DOCS/server/website-feature-status.md)
- [Hidden Valley ticket access](DOCS/server/hidden-valley-access.md)
- [Windows environment](DOCS/build-and-integration.md#windows-setup)
- [Complete documentation map](DOCS/documentation-map.md)
- [Server operations](DOCS/server/operations.md)
- [Open 7.48 adaptation work](DOCS/client/port-748.md)
- [Repository rules](AGENTS.md)

The server validates intentions and remains the authority for game state.
Later architecture is reused only when compatible with the 7.48 contract or
through an explicit extension tested on both sides. Native evidence and tests
must support every parity claim.
