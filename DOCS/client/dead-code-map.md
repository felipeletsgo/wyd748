# TMProject dead-code map

> Historical record. Use [client source organization](tmproject-source-organization-plan.md) for current guidance.

Final audit of the client (`SOURCE/CLIENT/TMProject748`) for code that is dead,
has no function, or serves no 7.48 contract. A scan of the
linker map produced the sections from "Summary" on. Its tool was removed on 2026-12-29.

2026-11-01 update: improvement C-06 removed eight unused placeholder headers
and their project entries. The inventory below remains the earlier audit snapshot.

2026-12-09 update: the Water macro and its HUD dependency were retired.
[Current disposition](../bug-register.md#b0610-the-water-macro-has-no-producer)

2026-12-09 update: the unused demo scene and its project entries were removed.
[Current scene disposition](../bug-register.md#b0109-the-demo-scene-has-no-transition)

2026-12-10 update: the unused `NewClientB.h` placeholder and its project
entries were removed. [Current window disposition](../bug-register.md#b0118-unused-window-setup-and-write-only-fields)

## Method

1. **Linker reachability (authoritative for out-of-line code).** A Debug build
   compiled with `/Gy /Ob0` (one COMDAT per function, nothing inlined) is
   linked with `/OPT:REF /VERBOSE:REF`. Every project function the linker
   discards is unreachable from the entry points; a class that is never
   constructed loses its vtable and therefore its virtual functions too.
   The product build is not touched (output in `build/temporary/client-build/dead-code/`).
2. **Source checks** for what the linker never sees: header-only functions,
   declarations without a definition, data members never named again,
   pointers read but never assigned (always null), headers nobody includes,
   `#if 0` and commented-out code.
3. **Reachable but outside 7.48:** client handlers or senders of opcodes the
   native client does not know (`opcode-matrix.tsv`, gap B) and control IDs
   absent from every 7.48 resource (`ui-matrix.tsv`, gap X).

Limits: code reachable through a branch that never runs in 7.48 is only found
through the matrices, not by the linker. A name used only by `tests/` is
marked "uses it": removing it also removes the test. Fields of wire and
data-file structures are layout, so unused ones are counted, not proposed for
removal.

## Findings and decisions (2026-10-03)

- **Done: unreachable code removed.** The 145 project functions the linker
  discarded and the nine translation units without a reachable function
  (`TMFlail`, `TMEffectBillBoard4`, `TMEffectGold`, `TMSkillLusterFurnish`,
  `TMSkillSnow`, `SButtonBox`, `RenderDeviceDiagnostics`, plus the `JBlur` and
  `TMVideoWnd` stubs) are gone with their declarations and registrations. The
  vendored DirectX helpers (`DXUtil`, `DirShow`, `dsutil`) stay.
- **Done: stubs removed.** The plain functions that did nothing (web-browser
  switch, demo/video/blur, `OnPacketNuke`, `OnPacketAutoKick`,
  `OnPacketRandomQuiz`, `DrawCustomFireWork`, `OnKeyDebug`, `OnKeyReverse`,
  the `EventTranslator` IME/mouse stubs, the guild-battle HP/MP setters and the
  field/entity 0x105/0x106 no-ops) were removed with their callers; behavior is
  unchanged because every one of them was empty. 0x1C5, 0x1C6 and 0x2C8 are
  native receivers the server never sends: they are now ignored, as their empty
  handlers already did. The 52 empty virtuals left are base-class defaults.
  Each change is recorded as a reviewed removal in the relocation gates.
- **Pointers never assigned** (5): `m_pJPNBag_Day2`, `m_pMoney2`,
  `m_pInvPageBtn4`, `m_pRPSGamePanel` (7.69 HUD) and
  `HudController::Object_World.inventarioGrid`. The last one is read by the
  water-scroll macro (`MacroLevel.cpp`) and fed by opcode 0x755, which the
  server never sends: the whole macro path is dead.
- **RPS follow-up, 2026-12-09.** The RPS members and whisper callbacks
  were removed after checking both shipped field layouts. [Bug record](../bug-register.md#field-control-and-guild-menu-follow-up-2026-12-09)
- **Receive handlers for opcodes nobody sends** (10): 0x1CF/0x1D0/0x301 (RMB
  cash and shop), 0x457 (tower war), 0x755 (water macro), 0x2132 (play info),
  0x5000 (EXP message panel), 0x7DB (China playtime), 0xBFF (encode) and
  0xADA (server-list extension). None is native and the server never sends
  them. Recommendation: remove them with their features unless a feature is
  wanted, in which case it becomes a coordinated extension with a server side.
  The coordinated extensions 0x105/0x106, 0x10A, 0x2D4, 0x2E4/0x2E5 and
  0x7F10/0x7F11 stay.
- **Native gap found while mapping:** native `FUN_004776c3` (field
  `FrameMove`) switches the town/zone music and sends 0x291 (ChangeCity, 16
  bytes) when the player enters another town, also updating the selection
  screen's home town. The TMProject only had this in the 7.69 branch of
  `FrameMove`, which the 7.48 runtime never ran, so the client never sent
  0x291 (the server handles it). Port it as `PARIDADE_NATIVA`.

## Summary

| Category | Count |
| --- | --- |
| Functions unreachable at link time (project code) | 0 |
| Functions unreachable at link time (vendored DirectX helpers) | 64 |
| Translation units with no reachable function | 0 |
| Global data discarded by the linker | 0 |
| Header-only functions never used by the product | 10 |
| Functions whose body does nothing (plain / virtual) | 0 / 52 |
| Member declarations without a definition | 2 |
| Data members never used / pointers never assigned | 101 / 5 |
| Unused fields of wire or data-file layouts (kept for layout) | 60 |
| Sources not compiled / headers not included | 0 / 9 |
| `#if 0` and commented-out code blocks | 7 |
| Reachable handlers or senders of non-native opcodes | 18 |
| Control IDs absent from every 7.48 resource | 10 |

## Translation units with no reachable function

Every out-of-line function these files define was discarded by the linker.

None.

## Functions unreachable at link time

| File | Function | Tests |
| --- | --- | --- |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `CArrayList::Remove` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_ConvertAnsiStringToGenericCb` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_ConvertAnsiStringToWideCb` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_ConvertAnsiStringToWideCch` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_ConvertGUIDToStringCb` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_ConvertGUIDToStringCch` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_ConvertGenericStringToAnsiCb` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_ConvertGenericStringToAnsiCch` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_ConvertGenericStringToWideCb` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_ConvertGenericStringToWideCch` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_ConvertStringToGUID` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_ConvertWideStringToAnsiCb` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_ConvertWideStringToAnsiCch` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_ConvertWideStringToGenericCb` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_ConvertWideStringToGenericCch` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_FindMediaFileCb` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_FindMediaFileCch` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_GetDXSDKMediaPathCb` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_GetDXSDKMediaPathCch` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_LaunchReadme` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_ReadBoolRegKey` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_ReadGuidRegKey` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_ReadIntRegKey` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_ReadStringRegKeyCb` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_ReadStringRegKeyCch` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_Timer` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_Trace` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_WriteBoolRegKey` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_WriteGuidRegKey` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_WriteIntRegKey` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `DXUtil_WriteStringRegKey` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DXUtil.cpp` | `_tcsrchr` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp` | `DS_SOUND_CHANNEL::GetState` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp` | `DS_SOUND_CHANNEL::HasFilter` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp` | `DS_SOUND_CHANNEL::InitClass` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp` | `DS_SOUND_CHANNEL::Pause` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp` | `DS_SOUND_CHANNEL::SetBalance` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp` | `DS_SOUND_MANAGER::InitClass` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp` | `DS_SOUND_MANAGER::Pause` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp` | `DS_SOUND_MANAGER::PauseAll` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp` | `DS_SOUND_MANAGER::PauseSounds` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp` | `DS_SOUND_MANAGER::PlayASF` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp` | `DS_SOUND_MANAGER::PlayMusic2` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp` | `DS_SOUND_MANAGER::Run` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp` | `DS_SOUND_MANAGER::RunAll` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp` | `DS_SOUND_MANAGER::RunSounds` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp` | `DS_SOUND_MANAGER::SetEntBalance` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp` | `DS_SOUND_MANAGER::SetEntVolume` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp` | `DS_SOUND_MANAGER::Stop` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp` | `DS_SOUND_MANAGER::StopASF` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp` | `DS_SOUND_MANAGER::StopAll` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp` | `DS_SOUND_MANAGER::StopSounds` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/dsutil.cpp` | `CSound::Get3DBufferInterface` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/dsutil.cpp` | `CSound::Play3D` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/dsutil.cpp` | `CSoundManager::CreateFromMemory` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/dsutil.cpp` | `CSoundManager::CreateStreaming` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/dsutil.cpp` | `CSoundManager::SetSoundVolumeByIndex` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/dsutil.cpp` | `CStreamingSound::CStreamingSound` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/dsutil.cpp` | `CStreamingSound::HandleWaveStreamNotification` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/dsutil.cpp` | `CStreamingSound::Reset` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/dsutil.cpp` | `CStreamingSound::~CStreamingSound` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/dsutil.cpp` | `CWaveFile::OpenFromMemory` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/dsutil.cpp` | `CWaveFile::Write` | - |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/dsutil.cpp` | `CWaveFile::WriteMMIO` | - |

## Global data discarded by the linker

None.

## Header-only functions never used by the product

| File | Line | Function | Status |
| --- | --- | --- | --- |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | 374 | `UsesNative748InventoryLayout` | unreferenced |
| `SOURCE/CLIENT/TMProject748/internal/core/TMGlobal.h` | 26 | `_min` | unreferenced |
| `SOURCE/CLIENT/TMProject748/internal/core/TMGlobal.h` | 31 | `_sec` | unreferenced |
| `SOURCE/CLIENT/TMProject748/internal/game/entities/DeathMotionPolicy.h` | 29 | `ShouldOpenRespawnPrompt` | test-only |
| `SOURCE/CLIENT/TMProject748/internal/platform/network/ReceiveBuffer.h` | 10 | `CanReadFrame` | test-only |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/D3DSettings.h` | 55 | `SetDisplayMode` | unreferenced |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/D3DSettings.h` | 58 | `SetDepthStencilBufferFormat` | unreferenced |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/D3DSettings.h` | 67 | `SetVertexProcessingType` | unreferenced |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/D3DSettings.h` | 70 | `SetPresentInterval` | unreferenced |
| `SOURCE/CLIENT/TMProject748/internal/wire/ServerWarLetterContract.h` | 25 | `ServerWarPromptModeForItem` | test-only |

## Functions whose body does nothing

Empty, or only returning a literal. Callers keep them linked; each needs either the native behavior or removal together with its callers.

A virtual one is usually a base-class default or a deliberate override; a plain one is a stub.

| File | Line | Function | Body | Kind |
| --- | --- | --- | --- | --- |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMScene.cpp` | 998 | `TMScene::OnAccel` | `return 1;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSceneResources.cpp` | 58 | `TMScene::ParseRC` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/core/TreeNode.cpp` | 59 | `TreeNode::OnPacketEvent` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/core/TreeNode.cpp` | 64 | `TreeNode::OnMouseEvent` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/core/TreeNode.cpp` | 69 | `TreeNode::OnKeyDownEvent` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/core/TreeNode.cpp` | 74 | `TreeNode::OnKeyUpEvent` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/core/TreeNode.cpp` | 79 | `TreeNode::OnCharEvent` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/core/TreeNode.cpp` | 84 | `TreeNode::OnDataEvent` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/core/TreeNode.cpp` | 89 | `TreeNode::OnCommand` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/core/TreeNode.cpp` | 94 | `TreeNode::FrameMove` | `return 1;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/core/TreeNode.cpp` | 99 | `TreeNode::Render` | `return 1;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/core/TreeNode.cpp` | 104 | `TreeNode::RestoreDeviceObjects` | `empty` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/core/TreeNode.cpp` | 108 | `TreeNode::InvalidateDeviceObjects` | `empty` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/core/TreeNode.cpp` | 112 | `TreeNode::SetupGeomInformation` | `empty` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/core/TreeNode.cpp` | 116 | `TreeNode::InitTexture` | `empty` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/game/entities/TMObject.cpp` | 26 | `TMObject::InitObject` | `return 1;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/game/entities/TMObject.cpp` | 418 | `TMObject::IsInCastleZone` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/game/entities/TMObject.cpp` | 438 | `TMObject::IsChannelWarZone` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/game/entities/TMObject.cpp` | 668 | `TMObject::IsMouseOver` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/D3DDevice.cpp` | 898 | `D3DDevice::OneTimeSceneInit` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/D3DDevice.cpp` | 903 | `D3DDevice::InitDeviceObjects` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/D3DDevice.cpp` | 908 | `D3DDevice::RestoreDeviceObjects` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/D3DDevice.cpp` | 913 | `D3DDevice::FrameMove` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/D3DDevice.cpp` | 918 | `D3DDevice::Render` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/D3DDevice.cpp` | 923 | `D3DDevice::InvalidateDeviceObjects` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/D3DDevice.cpp` | 928 | `D3DDevice::DeleteDeviceObjects` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/D3DDevice.cpp` | 933 | `D3DDevice::FinalCleanup` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMDust.cpp` | 21 | `TMDust::Render` | `return 1;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffect.cpp` | 20 | `TMEffect::Render` | `return 1;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffect.cpp` | 25 | `TMEffect::FrameMove` | `return 1;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectParticle.cpp` | 111 | `TMEffectParticle::Render` | `return 1;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/render/mesh/MeshManager.cpp` | 347 | `MeshManager::RestoreDeviceObjects` | `return S_OK;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/render/world/sky/TMSun.cpp` | 169 | `TMSun::FrameMove` | `return 1;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/ui/controls/SControlBase.cpp` | 39 | `SControl::OnPacketEvent` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/ui/controls/SControlBase.cpp` | 51 | `SControl::OnKeyDownEvent` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/ui/controls/SControlBase.cpp` | 56 | `SControl::OnKeyUpEvent` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/ui/controls/SControlBase.cpp` | 61 | `SControl::OnCharEvent` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/ui/controls/SControlBase.cpp` | 66 | `SControl::OnChangeIME` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/ui/controls/SControlBase.cpp` | 71 | `SControl::OnIMEEvent` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/ui/controls/SControlBase.cpp` | 76 | `SControl::IsIMENative` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/ui/controls/SControlBase.cpp` | 101 | `SControl::Update` | `empty` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/ui/controls/SControlBase.cpp` | 105 | `SControl::FrameMove2` | `empty` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/ui/controls/SControlBase.cpp` | 149 | `SControl::ChildCount` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/ui/controls/SEditableText.cpp` | 188 | `SEditableText::OnChangeIME` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/ui/controls/SEditableText.cpp` | 289 | `SEditableText::IsIMENative` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/internal/ui/controls/SScrollBar.cpp` | 154 | `SScrollBar::OnControlEvent` | `return 1;` | virtual |
| `SOURCE/CLIENT/TMProject748/scenes/demo/TMDemoScene.cpp` | 15 | `TMDemoScene::InitializeScene` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/scenes/demo/TMDemoScene.cpp` | 21 | `TMDemoScene::OnControlEvent` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/scenes/demo/TMDemoScene.cpp` | 27 | `TMDemoScene::OnCharEvent` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/scenes/demo/TMDemoScene.cpp` | 33 | `TMDemoScene::OnPacketEvent` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/scenes/demo/TMDemoScene.cpp` | 40 | `TMDemoScene::OnMouseEvent` | `return 0;` | virtual |
| `SOURCE/CLIENT/TMProject748/scenes/demo/TMDemoScene.cpp` | 46 | `TMDemoScene::FrameMove` | `return 0;` | virtual |

## Member declarations without a definition

Declared in a class and defined nowhere; "mentions" counts every use of the name in the product.

| Header | Class | Member | Mentions |
| --- | --- | --- | --- |
| `SOURCE/CLIENT/TMProject748/internal/ui/HudController.h` | `HudController` | `Init` | 11 |
| `SOURCE/CLIENT/TMProject748/internal/ui/HudController.h` | `HudController` | `DiaryMission` | 1 |

## Data members without function

A member never named outside its declaration, or a pointer the product reads but never assigns (always null, so every branch behind it is dead).

| Header | Class | Member | Finding |
| --- | --- | --- | --- |
| `SOURCE/CLIENT/TMProject748/features/macro/MacroMsg.h` | `MacroMsg` | `WaterLevel` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_dwLastCheckPlayTime` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pitembackPanel` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pJPNBag_Day2` | pointer never assigned |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pPanelname` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pMoney2` | pointer never assigned |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pMoney4` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_RMB` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pCIGuild` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pCIClass2` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pCIHP` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pCIMP` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pCIEXPE` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_Level` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pSpBonus` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pCIStr` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pCIDex` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pCISp1Caption` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pCISp3Caption` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pMessagePanels` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pSLPanel2` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pSkillCover` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pSkillSec2` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pPotion_Btn` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pCritical` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pRegist2` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pRegist4` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pMyCargoCoin` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pExpHold` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pKingdomText` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pKingDomGuild_C` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pDropPanel` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pInvPageBtn2` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pInvPageBtn4` | pointer never assigned |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pStorePageBtn2` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pDailyRewardInfo` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pNewPopup` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_bWriteLog` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pGMsgText` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pGMsgViewPanel` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pGMsgList` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pGMsgReplyList` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pGMsgEditRelpy` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pGMsgTitile` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_nBoardNumber` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pBtnBoardModify` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pBtnBoardSaveGM` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pBtnWrite` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pRPSGamePanel` | removed 2026-12-09 |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pRPSGamePaper` | removed 2026-12-09 |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pAffect_Btn` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pAffectL` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pBTNgoldINVENT` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pSlotGuardaCarga` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pSlotShop` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pSlotSkillShop` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pMixPanel2` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pMixPanel` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pDropListPanel` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_ListBoxPanel` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_GridPanel1` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pbutonShop` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pPanelDropClose` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pbutonNewShop` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pCompPanel` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pCompbuton1` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pComptext` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pMixPanelTextbuton` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pmsgskill` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pBtnMountRun` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pShortSkill_Txt` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pChannelPanel` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pChannelPanelBottom` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_stCamPos` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pGambleStore1` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pArenaGamePanel` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pPvpDamage` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pPerfuDamage` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pPrecision` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pSaveMana` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pRegenMP` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pAttackRange` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pCriticalNew` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pBonusEXP` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h` | `TMFieldScene` | `m_pNickDROP` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectCharScene.h` | `TMSelectCharScene` | `m_pBtnDelCancel` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectCharScene.h` | `TMSelectCharScene` | `m_pStartPosCaption` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectServerScene.h` | `TMSelectServerScene` | `m_pSelectChanel` | never used |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectServerScene.h` | `TMSelectServerScene` | `m_pNGroupPanel` | never used |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefLimits.h` | `MSG_TowerWar` | `Point` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefPackets.h` | `MSG_REQShopList` | `ClickOK` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefPackets.h` | `MSG_DAILYREWARDINFO` | `Received` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefPackets.h` | `MSG_EnvEffect` | `EffectParm` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_NEEDITEM` | `Access` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_RESULT_ITEMLIST` | `dNPCHead` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_RESULT_ITEMLIST` | `stItemInfor` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_RESULT_ITEMLIST` | `dNeedItemList` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_RESULT_ITEMLIST` | `stSameList` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_OPTION` | `dClass` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_NEED_ITEMLIST` | `Textnum` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_NEED_ITEMLIST` | `stGridItem` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_NEED_ITEMLIST` | `stOption` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_REFER` | `dindex` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_REFER` | `bItemListrefer` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_ITEMLIST` | `UNK_1` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_ITEMLIST` | `UNK_2` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_ITEMLIST` | `mData` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_ITEMLIST` | `UNK_4` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_EXT2` | `SubClass` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_EXT2` | `ItemPos` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_EXT2` | `AdminGuildItem` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_SPELL` | `UNK_01` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_GUILDLIST` | `GuildIndex` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_GUILDLIST` | `GCount` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_GUILDLIST` | `Mandle` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_TREASURE` | `Rate` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_TOTODATA` | `B_BuyCount` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_TOTODATA` | `towshare` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_COMBINE` | `Refine` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_BEASTBONUS` | `Int_Damage` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_BEASTBONUS` | `Int_Ac` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_BEASTBONUS` | `Int_Hp` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_BEASTBONUS` | `Int_Run` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_BEASTBONUS` | `Int_Attack` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_BEASTBONUS` | `Int_Critical` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_BEASTBONUS` | `Int_Resist` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_BEASTBONUS` | `Int_Delay` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_BEASTBONUS` | `SancLevel` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_MISSION` | `Arrival` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_MISSION` | `rItem` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_MISSION` | `Condition` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_GUILDZONE` | `ChargeGuild` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_GUILDZONE` | `GuildStartX` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_GUILDZONE` | `ay1` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_GUILDZONE` | `ay2` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_GUILDZONE` | `hy` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_GUILDZONE` | `gy` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_GUILDZONE` | `ChargeClan` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_RARE` | `MonsterFace` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_RUNEQUESTZONE` | `StartX` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h` | `STRUCT_RUNEQUESTZONE` | `iLeader` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/ObjectManager.h` | `ObjectManager` | `m_strErrorMessage` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/Structures.h` | `LOOK_INFO` | `Mesh4` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/Structures.h` | `LOOK_INFO` | `Mesh5` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/Structures.h` | `stCam` | `fWantLength` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/Structures.h` | `stMobAni` | `sAni` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/Structures.h` | `stDemoHuman` | `nHumanAni` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/Structures.h` | `stCurse` | `szOriginal` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/core/Structures.h` | `stCurse_num` | `pCurseList` | layout field, unused |
| `SOURCE/CLIENT/TMProject748/internal/game/entities/TMHuman.h` | `TMHuman` | `m_vecFireTargetPos` | never used |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDevice.h` | `RenderDevice` | `m_matWaterView` | never used |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDevice.h` | `RenderDevice` | `m_CtrlProgressVertex` | never used |
| `SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDevice.h` | `RenderDevice` | `m_bShowTraje` | never used |
| `SOURCE/CLIENT/TMProject748/internal/render/camera/TMCamera.h` | `TMCamera` | `m_fOldVerticalAngle` | never used |
| `SOURCE/CLIENT/TMProject748/internal/render/camera/TMCamera.h` | `TMCamera` | `m_fOldCamHeight` | never used |
| `SOURCE/CLIENT/TMProject748/internal/render/resources/TextureManager.h` | `TextureManager` | `m_nOldShadowY` | never used |
| `SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMGround.h` | `TMGround` | `m_nOptTexture` | never used |
| `SOURCE/CLIENT/TMProject748/internal/ui/controls/SButton.h` | `SButton` | `m_cBlink1` | never used |
| `SOURCE/CLIENT/TMProject748/internal/ui/HudController.h` | `stObject_Human` | `GroupType` | never used |
| `SOURCE/CLIENT/TMProject748/internal/ui/HudController.h` | `stDropListEvent` | `DropSelected` | never used |
| `SOURCE/CLIENT/TMProject748/internal/ui/HudController.h` | `stPersonagem` | `ForceMob` | never used |
| `SOURCE/CLIENT/TMProject748/internal/ui/HudController.h` | `stObject_World` | `inventarioGrid` | pointer never assigned |
| `SOURCE/CLIENT/TMProject748/internal/ui/HudController.h` | `stObject_World` | `LabelDropBonus` | never used |
| `SOURCE/CLIENT/TMProject748/scenes/demo/TMDemoScene.h` | `TMDemoScene` | `m_bPlayingBGM` | never used |
| `SOURCE/CLIENT/TMProject748/scenes/demo/TMDemoScene.h` | `TMDemoScene` | `m_cPlayedFlag` | never used |
| `SOURCE/CLIENT/TMProject748/scenes/demo/TMDemoScene.h` | `TMDemoScene` | `m_pCoverPanel` | never used |

## Files outside the build

- never included: `SOURCE/CLIENT/TMProject748/internal/app/compat/NewClientB.h`
- Removed unused placeholder (2026-11-01): `SOURCE/CLIENT/TMProject748/internal/game/input/BlockKeyBoard.h`
- Removed unused placeholder (2026-11-01): `SOURCE/CLIENT/TMProject748/internal/game/quest/Quest.h`
- Removed unused placeholder (2026-11-01): `SOURCE/CLIENT/TMProject748/internal/platform/diagnostics/StackWalker.h`
- Removed unused placeholder (2026-11-01): `SOURCE/CLIENT/TMProject748/internal/wire/crypto/AES.h`
- Removed unused placeholder (2026-11-01): `SOURCE/CLIENT/TMProject748/internal/wire/crypto/Base64.h`
- Removed unused placeholder (2026-11-01): `SOURCE/CLIENT/TMProject748/internal/wire/crypto/desbase64.h`
- Removed unused placeholder (2026-11-01): `SOURCE/CLIENT/TMProject748/internal/wire/crypto/md5.h`
- Removed unused placeholder (2026-11-01): `SOURCE/CLIENT/TMProject748/internal/wire/crypto/MD5Checksum.h`

## Disabled code

| File | Line | Kind |
| --- | --- | --- |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp` | 5075 | 3 commented-out code lines |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMScene.cpp` | 441 | 7 commented-out code lines |
| `SOURCE/CLIENT/TMProject748/internal/app/scenes/TMScene.cpp` | 452 | 3 commented-out code lines |
| `SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp` | 753 | 11 commented-out code lines |
| `SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp` | 772 | 9 commented-out code lines |
| `SOURCE/CLIENT/TMProject748/internal/ui/controls/SCursor.cpp` | 146 | 3 commented-out code lines |
| `SOURCE/CLIENT/TMProject748/internal/ui/controls/SCursor.cpp` | 152 | 6 commented-out code lines |

## Reachable code for opcodes unknown to the native client

From `opcode-matrix.tsv` (gap B with a TMProject receiver or sender). Each row needs a recorded decision: a coordinated extension with the server, or removal.

| Opcode | Names | Client recv | Client send | Server recv | Server send |
| --- | --- | --- | --- | --- | --- |
| 0x105 | MSG_MessageIndexed_Opcode, OpMessageIndexed | True | False | False | True |
| 0x106 | MSG_MessageParameterized_Opcode, OpMessageParameterized | True | False | False | True |
| 0x10A | MSG_CNFAccountLogin_Opcode, OpCharList | True | False | False | True |
| 0x1CF | - | True | False | False | False |
| 0x1D0 | - | True | False | False | False |
| 0x2D4 | OpCombineExtracao | False | True | True | False |
| 0x2E4 | MSG_DeleteItem_Opcode, OpDeleteItem | False | True | True | False |
| 0x2E5 | MSG_SplitItem_Opcode, OpSplitItem | False | True | True | False |
| 0x301 | - | True | False | False | False |
| 0x457 | - | True | False | False | False |
| 0x755 | - | True | False | False | False |
| 0x7DB | MSG_ChinaPlaytime_Opcode | True | False | False | False |
| 0xADA | - | True | False | False | False |
| 0xBFF | MSG_Encode_Opcode | True | False | False | False |
| 0x2132 | - | True | False | False | False |
| 0x5000 | - | True | False | False | False |
| 0x7F10 | ChallengeOpcode, OpQuizChallenge | True | False | False | True |
| 0x7F11 | AnswerOpcode, OpQuizAnswer | False | True | True | False |

## Control IDs absent from every 7.48 resource

From `ui-matrix.tsv` (gap X); reasons are recorded in `ui-compatibility-matrix.md`.

- 1281 (0x501): TMSelectCharScene.cpp
- 1538 (0x602): TMSelectCharScene.cpp
- 1539 (0x603): TMSelectCharScene.cpp
- 1540 (0x604): TMSelectCharScene.cpp
- 1541 (0x605): TMSelectCharScene.cpp
- 5742 (0x166E): TMFieldSceneUI.cpp
- 65861 (0x10145): SGridCommerce.cpp
- 66828 (0x1050C): TMFieldSceneAutomation.cpp
- 66829 (0x1050D): TMFieldSceneAutomation.cpp
- 1054274 (0x101642): TMSelectCharScene.cpp
