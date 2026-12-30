# Classic UI assets

The client always runs the modern UI (`g_UIVer = 2`, as native
`FUN_0055bc0a` does; see the [UI compatibility matrix](ui-compatibility-matrix.md)).
The assets below serve only the classic UI. Removing them makes the runtime
about 4.7 MB lighter, roughly 0.5% of `SOURCE/CLIENT/client748` (973 MB): a small
gain, mainly in package size, since the client loads a texture only when a
control or effect asks for it.

A read-only scan produced this list in October 2026. A texture file is
classic-only when every texture set that reaches it (`UI/UITextureSetList.txt`
-> `UI/UITextureList.bin`) appears only in the classic scene resources
(`FieldScene.bin`, `SelCharScene.bin`, `SelServerScene.bin`, `LoginScene.bin`),
and no client source line handling texture sets, no direct path or path
pattern (client or native), and no other runtime list (Effect, Mesh, Env)
names it. The client loads only the modern scene resources (`*2.bin`).

Decision rule: remove only after approval and a client run of the four
modern scenes; keep the files of the last section until their use is traced
(`pck_backimage02..04` follow `pck_backimage01`, which a set uses, and may be
selected by index at run time). `LoginScene2.bin` is also never loaded by the
client but is not classic; it is out of this list.

## Classic-only textures

| File | Size | Texture sets |
| --- | --- | --- |
| `ui/inven02.wyt` | 0.19 MB | 101 |
| `ui/inven14.wyt` | 0.19 MB | 29 |
| `ui/inven15.wyt` | 0.19 MB | 31 |
| `ui/inven19.wyt` | 0.19 MB | 57 |
| `ui/inven22.wyt` | 0.19 MB | 148 |
| `ui/inven24.wyt` | 0.19 MB | 274 |
| `ui/inven25.wyt` | 0.19 MB | 275 |
| `ui/inven26.wyt` | 0.19 MB | 293 |
| `ui/inven27.wyt` | 0.19 MB | 294, 295, 296, 317 |
| `ui/inven28.wyt` | 0.17 MB | 299 |
| `ui/inven31.wyt` | 0.19 MB | 306, 308 |
| `ui/inven33.wyt` | 0.25 MB | 352 |
| `ui/inven34.wyt` | 0.25 MB | 353 |
| `ui/inven35.wyt` | 0.25 MB | 354 |
| `ui/inven37.wyt` | 0.19 MB | 361 |
| `ui/inven38.wyt` | 0.19 MB | 369 |
| `ui/inven39.wyt` | 0.19 MB | 370 |
| `ui/inven40.wyt` | 0.09 MB | 390 |
| `ui/potaloldui.wyt` | 0.50 MB | 367 |
| `ui/select04.wyt` | 0.25 MB | 123 |
| `ui/select06.wyt` | 0.25 MB | 136 |
| `ui/select07.wyt` | 0.19 MB | 121 |

## Classic scene resources

| File | Size |
| --- | --- |
| `ui/fieldscene.bin` | 0.07 MB |
| `ui/selcharscene.bin` | 0.01 MB |
| `ui/selserverscene.bin` | 0.00 MB |
| `ui/loginscene.bin` | 0.00 MB |

## UI textures with no reference found (verify before removing)

| File | Size |
| --- | --- |
| `ui/hellgate_icon.wyt` | 0.25 MB |
| `ui/minimap2.wyt` | 0.05 MB |
| `ui/monview.wyt` | 0.06 MB |
| `ui/pck_backimage02.wyt` | 1.37 MB |
| `ui/pck_backimage03.wyt` | 1.37 MB |
| `ui/pck_backimage04.wyt` | 1.37 MB |
