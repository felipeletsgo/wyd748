# Eternal patch 7817 client performance comparison

Reviewed on 2026-12-01 against `main` at `95276538c09099b2e734415976987c6c707b4964`.
The comparison used the current uncommitted 7.48 source and installed client.
The Eternal installation directory name contains `7782`, but `config.txt`
reports patch `7817`. The public download page describes a `7782` baseline.

| Input | SHA-256 |
| --- | --- |
| Eternal `WYD.exe` | `4e323daa4d1bc0192bfab07a3abb293d2be04bf054cf47e8750dfce71c27fb4f` |
| Eternal `ClientPatch.dll` | `f73e723725ab0151ba66a9a221d115d79c295cc88650e49cfd6b3c1c143cb1c4` |
| Native 7.48 `WYDoriginal.exe` | `b545ea104de50641e820f00b6bc54e4b2b14583ed75c7dcec06f50ba5042619c` |
| Installed WYD-Go `WYD.exe` | `cb3f6d8470284dc0db01397cc7d0671ffb4e4ce395d6259887db58bcb173114d` |

## Evidence

- `objdump -p` shows `Direct3DCreate8` in Eternal and native 7.48.
  The installed WYD-Go binary imports `D3D11CreateDevice`. These are PE import
  observations. A runtime module listing and paired frame times are pending.
- Eternal `ClientPatch.dll` handles `/noskill` at `0x10048038`.
  The branch sets or clears three visual flags. Alias references for
  `/noeffects` and `/effects2` appear at `0x10048167` and `0x100482f7`.
  In Eternal `WYD.exe` at `0x0047792c`, the first flag can skip allocation
  and construction of an effect. The publisher describes the setting as
  local presentation. [Eternal commands](https://www.wydeternal.com/comandos/)
- The `/fps` path in the Eternal patch at `0x10047fc1` publishes a display
  update. Both Eternal and native 7.48 carry the FPS diagnostic format.
  WYD-Go `fps` already opens a local FPS and ping readout.
- The bundled PowerShell collector samples CPU, resident memory, thread CPU,
  and window responsiveness. It also records application events 1000 and 1002.
  The folder contained no collector log or frame-time capture. WYD-Go records
  frame intervals, phases, and effect activity with its in-process trace.
- WYD-Go caps unfocused and minimized rendering and suppresses ambient effects.
  It wakes its frame wait on input or network messages. Eternal's imported
  message APIs provide insufficient evidence for equivalent frame pacing.

## Asset comparison

Compared complete bytes at case-insensitive relative paths in `Mesh`, `Effect`,
`Env`, `UI`, `NUI`, `Sound`, and `music`. There were 7,087 shared paths.
Of these, 6,091 were byte-identical and 996 differed.

- `Mesh/*.wys` had 1,880 shared paths and 273 changed files. Those changed
  files totaled 5,683,728 more bytes in Eternal. At equal dimensions,
  32 changed textures had fewer stored mip levels and 121 had more.
- `Mesh/AaWandOne.wys` is 256×256 in both clients. Eternal stores BC1 with
  one level and 32,897 file bytes. WYD-Go stores BC2 with four levels and
  87,169 bytes. The legacy wrapper loader maps a `2` marker to DXT1 and
  the other marker to DXT3. Different encoding and levels change the test
  scope for alpha, distance filtering, upload cost, and video memory.
- `Env/*.trn` had 104 shared paths. All 104 differed at equal file size.
  File differences alone leave the terrain rendering cost unresolved.

## Adaptation assessment

WYD-Go's local [`effects` command](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L2562)
already controls the equivalent three flags. The existing `effects2` command
uses a separate diagnostic flag. Improving access to `effects` would expose
existing behavior. Preserve the existing meaning of `effects2`.

One opportunity is to skip creation of optional effects in reduced mode.
For example, a [Beast Aura target effect](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombatPackets.cpp#L1829)
enters the scene even when [`TMEffectStart::Render`](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectStart.cpp#L39)
returns early. Confirm the effect's update and lifetime dependencies. Measure
before changing creation. Preserve damage, healing, hazards, sound dependencies,
and animations necessary to read combat.

Use only WYD-Go assets for a texture experiment. Measure first-load decode,
mipmap preparation, upload and video memory before changing a format. Compare
alpha, close views, and movement at distance with anisotropy active.

## Validation

**STATICALLY VERIFIED.** Read PE imports, disassembled command and effect
branches, and compared local asset bytes and headers. The external distribution
provides a comparison point for implementation choices. The native 7.48 binary
provides historical renderer provenance. The current client and server provide
the current behavior and admission contract.

**CLIENT-TESTED.** Pending for the comparative scenarios. No paired runtime
metrics or protocol login test were collected. The current Go login gate
requires protocol 748 and [the coordinated build](../../SOURCE/SERVER/internal/wire/client_build.go#L17).
