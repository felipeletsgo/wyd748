# Contrato nativo 7.48: seleção dos trajes KR

Procedência: síntese da análise já registrada na antiga documentação da cadeia
de patches, retirada da documentação operacional em 23/09/2026. Não representa
nova execução do client nem nova análise de Ghidra nesta revisão. O manifesto
`references/client748/Costumes-KR.json`, o binário de referência e o histórico
Git preservam os dados originais para conferência posterior.

## Fronteira observada

- `Equip[13]` (`Pos=8192`) alimenta a seleção do traje no 7.48.
- O seletor nativo admite originalmente apenas IDs `4151..4200`; a coleção KR
  precisa de admissão pela lista exata de itens disponíveis, preservando o
  comportamento original para IDs externos ao manifesto.
- A representação visual enviada ao mundo conserva os 12 bits baixos do item;
  o namespace `4xxx` precisa ser recomposto antes da consulta exata.
- A primeira parte pode conter geometria real. Quando `part0` está vazia, a
  face nativa continua; partes vazias posteriores não deslocam as demais.
- A marca `0x4000` em `m_nCosType` isola os renderers importados e é removida
  antes da consulta à tabela, sem interceptar personagens ou NPCs nativos.
- A classificação corporal no manifesto usa `EF_CLASS=5` para TK/BM,
  `EF_CLASS=10` para FM/HT e `EF_CLASS=15` somente para renderers dinâmicos.

Este registro preserva o contrato necessário à implementação em source, não o
procedimento antigo de modificação binária. O funcionamento visual do executável
recompilado ainda exige `CLIENT-TESTED` em ambiente que permita observá-lo.

## Costume faces: KR SetCostume part 0 (2026-10-29)

Provenance: read-only Ghidra 12.1.2 inspection of the WYD KR client
(`references/WYD_KR 7.70+/WYD.exe`, SHA-256
`71d2e7746831fae932313602cfe827575fa3c2a0c61d3566142563b2814c872a`, project
`SOURCE/CLIENT/build/native-research/kr/WYDKR.gpr`). Static evidence only.

- `TMSkinMesh::RestoreDeviceObjects` calls `SetCostume` (`0x005298F0`, call at
  `0x00537E9E`) for every part when `m_nCosType` (`+0x368`) is neither 0 nor
  100. `SetCostume` selects a case by type and a part by the cursor `+0x378`.
- Case `0x21` (type 33, Student_Set 4183) at `0x0052BB4C`: texture
  `mesh\ch0101114.wys`; jump table `0x00536314` maps cursor 1..6 to
  `ch0101114.msh` .. `ch0106114.msh`. Cursor 1 is part 0, the costume face.
- Case `0x19` (type 25, Dancing_Girl 4175) at `0x0052AA9C`: texture
  `mesh\ch0101105.wys`, meshes `ch0101105.msh` .. `ch0106105.msh`.
- Cases 131..138 and 271..274 have five entries (`02`..`06`) and no `01`
  face asset; the KR cursor puts mesh `02` into part 0.
- Asset bones: `ch0101114.msh` and `ch0101105.msh` bind only bone 8 (head).
  `ch0102114.msh` and `ch0102105.msh` bind the torso and bone 8; they form the
  neck and head shell around which the costume face sits.

Consequence: the manifest left part 0 empty for types 25 and 33, so the client
kept the native face inside the costume head shell, and the head showed no
face. The manifest now carries both KR face parts. An empty part 0 remains only
for the twelve five-entry types, where no costume face asset exists.

## Base costume type 4 texture selection (2026-12-09)

**USED** Read-only disassembly of `references/client748/WYDoriginal.exe`
(SHA-256 `B545EA104DE50641E820F00B6BC54E4B2B14583ED75C7DCEC06F50BA5042619C`)
and `references/client748/WYD 7.48 PORTUGUES/WYD.exe`
(SHA-256 `1FA945EB589B6CD8B2E1EA1D1B1AE83E5BDE66B5251344B4AC98B025489125C1`).
The KR executable above covers a different costume set.

- In the original, `0x004bfc56–0x004bfc82` tests `mesh\ch0101`
  and `mesh\ch0201`. The next branch at `0x004bfcc5–0x004bfcf1`
  tests `mesh\ch0102` and repeats `mesh\ch0201`. Its part-number
  rewrite runs at `0x004bfd13`. The generic branch at `0x004bfd45`
  handles `ch0202` and keeps part number 02.
- The Portuguese variant has the same prefix tests at
  `0x004bc8ad–0x004bc8d9` and `0x004bc91c–0x004bc948`.
  The generic branch starts at `0x004bc99c`.
- In the current client, item 4155 selects legacy type 4 with skeleton 0.
  `BoneAni4.txt` gives skeleton 0 the prefix `mesh\ch01`.
  The skin restore path builds the part name, runs the costume mapping,
  and looks up the resulting texture before attaching the mesh to its frame.
  The coat uses `ch010237.msh` and the texture stem `ch010137`.
  Both the mesh and `ch010137.wys` ship with the client.
- The duplicate second test has no effect. Replacing it with
  `mesh\ch0202` would change the emitted texture name for that input.
  Keep the existing mapping. This decision uses static native and current
  source evidence. The investigation did not run either reference client.
