# TMProject 7.48 architecture map

This document owns the current structure, [target architecture](#target-architecture),
[water macro ownership](#water-macro-ownership) and [upstream provenance](#upstream-provenance).
The source split is active. Windows (Win32 x86) with the native Direct3D 11
renderer is the only supported and distributed client. The structural map does
not certify gameplay acceptance.

## Repository layout and native renderer

| Origin | Current location |
| --- | --- |
| `tmproject/` client source, tests, pinned dependencies, and assets | `SOURCE/CLIENT/` |
| `wydgo748/` server source, tests, contracts, and runtime inputs | `SOURCE/SERVER/` |
| Client build and test output | `build/temporary/client-build/` |
| Generated staff panel and public portal | `build/temporary/server-portal/` |
| Distribution packages and manifests | `RELEASE/CLIENT/` and `RELEASE/SERVER/` |
| Retired graphics inputs and comparisons | Local `references/client748/dx9-retired/` |

`SOURCE/CLIENT/Build-Client.ps1` builds the native DX11 candidate without a
renderer selector. The Release executable is generated at
`build/temporary/client-build/TMProject748/Release/WYD.exe`. The
[packaging procedure](build-and-integration.md#client) puts the measured game
and crash reporter pair inside the full client archive.

The current Release candidate imports `d3d11.dll` and
`D3DCOMPILER_47.dll`. The import table contains no `d3d9.dll`, `D3DX9`, or
dgVoodoo module. Renderer-owned `Wyd*` types and functions replace the legacy
math calls. The layout validator rejects legacy graphics headers, library
dependencies, and DLL references in active client inputs. See the
[native build and package verification](client/performance-and-visuals-plan.md#native-build-and-package-verification)
for the checks and remaining gates.

### Client platform decision (2026-12-12)

Windows (Win32 x86) with native Direct3D 11 is the sole client platform that
this project builds, tests, and distributes. An OpenGL port for a native Linux
client was attempted and rejected due to complexity. Do not introduce OpenGL,
Linux client ports, or alternate client platforms. The Go server continues to
run on Linux AMD64 in production and on Windows for local development.

## Scope

This document records the `internal/` tree after its architectural migration.
The map is structural: file names do not prove native parity or change wire,
ABI, or lifecycle contracts.

| Domain | Responsibility |
|---|---|
| `app` | Bootstrap, scenes, and main-flow coordination |
| `core` | Shared types, tables, resources, and compatibility |
| `game` | Entities, combat, and game state |
| `platform` | Win32, input, media, and system integration |
| `render` | DirectX, world, effects, meshes, and visual resources |
| `ui` | Controls, grids, and HUD |
| `wire` | Messages, transport, and protocol |

## Active flow

```text
platform/bootstrap -> app/scenes -> wire/transport
                                  -> game/entities
                                  -> ui
                                  -> render/world + render/effects
```

`core` provides shared structures and services. `Basedef.h` remains a
compatibility facade for legacy structures. Layout constants and global
declarations have been extracted into `UiLayout.h` and `BasedefGlobals.h`
without changing structure order or layout.

## Large files and extraction decisions

Large files include `app/scenes/TMFieldScene.cpp`,
`game/entities/TMHuman.cpp`, and `ui/SGrid.cpp`. They coordinate private
state, callbacks, messages, and teardown. Automatic function-level splitting
would expose private state and could change initialization or dispatch order.
Future extraction should follow independent contracts, with a build check
after each extraction.

## Documentation status

Contract comments were added at compatibility boundaries and in the `Basedef`
loaders. `TMFieldScene.cpp` documents why its compatibility handlers remain
together. Functions without individual comments should be documented during
their next extraction, covering inputs, observable effects, ownership, and
cleanup where applicable.

## Rule for future changes

Classify each extraction as `MODERNIZACAO_COMPATIVEL`, preserve public names,
and add new files to `.vcxproj` and `.filters`. Validate with MSBuild Debug
Win32 and `git diff --check`. Do not claim `CLIENT_TESTED` without executing
the corresponding client flow.

<a id="target-architecture"></a>
## Target architecture and transport boundaries

This section preserves an incremental proposal and its dated transport evidence. It does not describe a completed migration.

<a id="target-architecture-tmproject-748-target-architecture"></a>

<a id="target-architecture-decision"></a>
### Decision

This is an incremental proposal, not a claim that the migration is complete.
The current layout is documented in [architecture-map.md](architecture-map.md).
On the client, domain logic means presentation, prediction, and reconciliation;
local formulas do not replace validation or authoritative state in `SOURCE/SERVER/`.

The project should evolve toward a layered architecture with inward-pointing
dependencies. Legacy compatibility belongs at the boundaries; game rules and
contracts must not depend on DirectX, Win32, or visual controls.

```text
platform -> adapters -> application -> domain
presentation (ui/scenes) -> application
wire <-> adapters        -> application
render <- presentation/adapters
```

`core` should not remain a catch-all. Reduce it incrementally: move domain
types to `domain`, message contracts to `wire`, and system services to
`platform` or `adapters`.

<a id="target-architecture-layers"></a>
### Layers

<a id="target-architecture-domain"></a>
#### `domain`

Pure state and rules: entities, inventory, combat, formulas, positions, and
value objects. No `HWND`, DirectX, global singletons, UI logging, or direct
packet sends. Functions should receive explicit inputs and return a result or
error.

<a id="target-architecture-application"></a>
#### `application`

Use cases and orchestration: login, scene changes, movement, trade, combat,
quests, and the field lifecycle. Defines ports for transport, time, resources,
audio, and rendering. `TMFieldScene` should become a use-case coordinator,
not the owner of game rules.

<a id="target-architecture-wire"></a>
#### `wire`

Messages, serialization, size/opcode validation, and translation into
application commands. Legacy layouts remain stable and require
`static_assert` and size tests before any change.

<a id="target-architecture-presentation"></a>
#### `presentation`

`ui` and scenes display state and translate input into commands. Controls
should not mutate entities directly; callbacks invoke use cases and update the
view. Lifecycle order remains explicit.

<a id="target-architecture-adapters"></a>
#### `adapters`

Concrete port implementations: current transport, tables/files, resources,
DirectX, and older APIs. This is the appropriate place to encapsulate globals
and `Basedef` functions during the transition.

<a id="target-architecture-platform"></a>
#### `platform`

Win32, windows, input, media, timing, and bootstrap. No game rules or protocol
decisions.

<a id="target-architecture-dependency-rules"></a>
### Dependency rules

1. `domain` does not include headers from `platform`, `render`, `ui`, or `wire`.
2. `application` depends only on `domain` and its own interfaces.
3. `wire`, `render`, and `platform` implement or adapt interfaces; domain code
   does not import them.
4. Existing globals are accessed through one adapter, initially compatible
   with `BasedefGlobals.h`.
5. Each extraction preserves ABI, packing, opcodes, ownership, and teardown.

<a id="target-architecture-migration-sequence"></a>
### Migration sequence

1. Freeze the inventory and add layout/opcode tests.
2. Extract ports for transport, time, resources, and rendering.
3. Move `TMFieldScene` message handling into application handlers, retaining a
   temporary facade.
4. Move `TMHuman` entities into `domain`, starting with pure functions.
5. Split `SGrid` into a data model and visual control.
6. Encapsulate `Basedef` globals in adapters and reduce the facade.
7. Remove forbidden cross-layer dependencies, one compiling step at a time.

Each step should be small, compilable, and reversible. A build proves
compilation, not completion of a migration or client flow.

<a id="target-architecture-incremental-transport-boundary"></a>
### Incremental transport boundary

On receive, `NewApp` passes `PacketView` to
`ObjectManager::OnPacketView`, a nonvirtual entry point that validates the
envelope and adapts it to the legacy virtual callback. The CPSock buffer
remains borrowed, writable, and valid for the duration of the call; this
entry point does not accept originally const storage. Scene routing and its
`char*` callbacks are unchanged. The pure `Dispatch` policy preserves the
pointer, opcode, and size, and delivers the view once; it does not validate
payloads by opcode. Disconnects and local events without a frame still use
`OnPacketEvent`.

The `0xFAA` receive path passes through `wire/ReceivedPacketDispatch.h`
before legacy adaptation in ObjectManager. The helper uses the view's actual
length and copies only the header for aligned access. It requires 52 bytes,
`Size=52`, and agreement between the view opcode and header `Type`.
Rejection invokes no handler and changes no bytes. Other opcodes retain the
previous minimum gate. `CharacterTransferPacket.h` uniquely owns the old
struct, re-exported by Basedef, with size, offset, and signed-width asserts.
No virtual slot, routing order, or layout changed. This validation does not
migrate the `char*` callbacks or prove other packets safe; add the next
contract only with its own evidence and test.

`internal/application/ports/PacketView.h` defines the non-owning DTO for
framed messages. `CPSock::ReadPacketView` preserves the size validated by
the socket; `CPSock::SendPacket` validates the range before delegating to
the legacy method. `NewApp` uses size-aware reads, while account and
character login use size-aware sends. Other senders remain compatible and
should be migrated in contract-specific groups, avoiding mechanical edits
that could hide size or ownership differences.

The legacy utility path also exposes `SendPacket(const MutablePacketView&)`.
It retains the existing frequency limit in `SendOneMessage`, while letting
macros and older modules specify opcode, buffer, and size without depending
on the concrete socket API.

<a id="target-architecture-source-verified-boundaries-and-ownership-2026-09-05"></a>
#### Source-verified boundaries and ownership (2026-09-05)

Local source provenance; `MODERNIZACAO_COMPATIVEL`, with no new native-parity
claim. `PacketView::HasSizeBetween` centralizes pure pointer and inclusive
size checks. Send facades require `sizeof(MSG_STANDARD)` before reading or
writing the header and reject overflow before narrowing `size_t`. The view
opcode remains metadata; the legacy send path uses `MSG_STANDARD::Type`.
There is no change to layouts, opcodes, encryption, or the order of valid
sends.

Important: `CPSock::AddMessage` writes `Size`, `KeyWord`, `CheckSum`, and
`Tick` into the sender's buffer before copying encrypted output into its
internal queue. The send facades therefore require `MutablePacketView`:
its `char*` makes the writable-buffer requirement explicit. Its 140 senders
no longer cast away constness to send; receive paths still use `PacketView`.
`AsReadOnly` permits only the safe conversion from writable to read-only.
The view neither owns nor extends the buffer's lifetime and cannot prove
its allocated capacity. The `INT_MAX` bound prevents conversion overflow,
but does not replace queue-capacity limits or per-opcode semantic validation.

`TMProject748/tests/ArchitectureTests.vcxproj` compiles pure tests without
Win32 or DirectX. `Build-Client.ps1` runs them before compiling or installing
the client. Static checks and assertions cover bounds, nullability, overflow,
mutable typing, borrowed buffers, single delivery, visible mutation,
rejection without sending, and failure propagation without retry. They do
not cover real sockets, encryption, or an in-game flow. The legacy dispatch
in NewApp still adapts received views to `char*` callbacks; their signatures
were not migrated in this batch.

`ITransport` no longer depends on `Basedef` or MSG types.
`SocketTransport<CPSock>` has a live consumer in character-selection sends
through `RequestCharacterLogin`; it has local lifetime and neither owns nor
closes the socket. The use case validates intent, `CharacterLoginSender`
constructs the wire request, and the scene retains UI and lifecycle duties.
`MessageHeader.h` and `CharacterLoginPacket.h` uniquely own the extracted
struct definitions, re-exported by the former facades.

The recorded 98 checks include byte-for-byte tests of all four login slots,
invalid-index rejection, failure without retry, and adapter borrowing. The
tests still avoid Win32/DirectX headers, but the wire structs require the
Windows integer model, enforced by asserts. A separate compilation unit
exercises the use case with a fake semantic port and no encoder: it tests
all four slots, `INT_MIN/-1/4/INT_MAX`, failure propagation, and no retry.
This prevents the encoder's additional defense from masking a regression in
application validation.

For this extracted flow, application code depends only on its ports. The use
case calls `ICharacterLoginSender`, implemented by the wire encoder
`CharacterLoginSender`. The encoder depends on `ITransport`, implemented by
`SocketTransport` in the platform layer. The scene composes these local
adapters without changing ownership. The four consumers of the former
`wire/PacketView.h` facade now include the application port directly. The
redundant facade was removed; definitions and behavior remain in the owning
header. This inversion applies to the extracted flow, not all of phases 1
and 2.

<a id="target-architecture-legacy-send-result-debt"></a>
#### Legacy send-result debt

In current source, `CPSock::SendOneMessage` ignores the result of
`AddMessage` and returns `SendMessageA`. Consequently the port's intended
meaning (`true` = locally accepted) is not guaranteed by the real backend
when the queue rejects a packet. Tests with a fake backend demonstrate
propagation but do not fix this defect. As before, the scene ignores the
result; no flow changed here. A later batch should test queue rejection,
overflow, key consumption, and partial sends before fixing propagation.
`RefreshSendBuffer` also copies from the receive queue and needs focused
review; it was not changed in this extraction.

<a id="water-macro"></a>
## Water macro ownership

<a id="water-macro-water-macro"></a>

The Go server owns Water scroll recovery and continuation. The old client
macro and its private `0x755` receive route were retired on 2026-12-09.
[Recovery contract](server/ground-items.md#water-scroll-recovery)
[Retired packet](protocol/opcode-compatibility-matrix.md#retired-field-routes-2026-12-09)

<a id="upstream-provenance"></a>
## Upstream provenance

<a id="upstream-provenance-upstream-provenance"></a>

This tree was imported from:

- Repository: <https://github.com/lorransouza/TMProject-Free>
- Branch: `main`
- Commit: `14937eda00d462c06dfd3a1ac5905f910d70a804`
- Import date: 2026-08-20
- Imported scope: `Source cliente/` (original upstream path)

The external repository's Git history, releases, prebuilt client, and server
source were not imported.

Upstream declares its code to be under GNU GPL v3 in its README. WYD-Go is
also distributed under GNU GPL v3; the root `LICENSE` applies to this modified
copy. Preserve upstream attribution when distributing this source.

This copy is WYD-Go's only source-built WYD 7.48 client. Review future upstream
updates field by field, and port only semantics proven for 7.48 in each commit.
Never bulk-import ABI definitions, packets, controls, loaders, or 7.59/7.69
branches, or maintain a second target version. This directory is not a
submodule and must not receive its own `.git` directory.

Historical executables and patchers do not participate in upstream sync,
builds, or validation. Every active change belongs in this source or in assets
consumed directly by `SOURCE/CLIENT/client748/WYD.exe`.
