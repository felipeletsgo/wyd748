#pragma once
#include "../../game/entities/AirMoveRoutes.h"
#include "ExtractedFlow.h"
#include "../../wire/DropListPacket.h"
#include "../../wire/PartyManagerPacket.h"
#include "../../wire/MessagePanelPacket.h"

#include "Basedef.h"
#include "TMScene.h"
#include "../../wire/QuizEventPacket.h"
#include "../../wire/InstanceQuestionPacket.h"
#include "../../wire/PremiumShopPacket.h"
#include "../../platform/windows/PremiumNellWindow.h"
#include "../../wire/KefraPortalPacket.h"
#include "../../game/entities/BerielAuraPolicy.h"
#include "../../ui/NativeScoreHud.h"
#include "TMHuman.h"
#include "Structures.h"
#include "../../application/SlotItemConfirmation.h"
#include <optional>
#include <string>
#include <unordered_map>
// Native WYD 7.48 FUN_00435b13 binds twelve FieldScene2 tooltip rows (0..11).
// Later TMProject controls 800/801 are outside this single-version client ABI.
constexpr auto NUM_ITEM_DESC_PARAMS = 12;
class SGridControlItem;
// SGrid.h owns the grid-mode enum; the scene header only needs its opaque type
// here, which avoids pulling the full control implementation into every scene user.
enum class TMEGRIDTYPE;
namespace skill_request { enum class Invocation; }
class SButton;
class SPanel;
class SProgressBar;
class SGridControl;
class SEditableText;
class SReelPanel;
class TMEffectMesh;
class TMEffectBillBoard;
class TMEffectBillBoard2;
class CSoundManager;
class TMRain;
class TMSnow;

class TMFieldScene : public TMScene
{
public:
	TMFieldScene();
	~TMFieldScene();

	int InitializeScene() override;
	int OnControlEvent(unsigned int idwControlID, unsigned int idwEvent) override;
	int OnCharEvent(char iCharCode, int lParam) override;
	int OnKeyDownEvent(unsigned int iKeyCode) override;
	int OnMouseEvent(unsigned int dwFlags, unsigned int wParam, int nX, int nY) override;
	int OnPacketEvent(unsigned int dwCode, char* buf) override;
	int FrameMove(unsigned int dwServerTime) override;
	int OnAccel(int nMsg) override;
	
	void PGTVisible(unsigned int dwServerTime);
	void MouseMove(int nX, int nY);
	int SkillUse(int nX, int nY, WydVECTOR3 vec, unsigned int dwServerTime, int bMoving, TMHuman* pTarget, skill_request::Invocation invocation);
	void ResumeSkillApproach(unsigned int now);
	int AutoSkillUse(int nX, int nY, WydVECTOR3 vec, unsigned int dwServerTime, int bMoving, TMHuman* pTarget);
	// Mana cost of one skill for the current character (0 for another class).
	long long SkillManaCost(unsigned char cSkillIndex);
	// Shows the native "not enough MP" line; throttled (1 s manual, 3 s CC).
	void ReportInsufficientMana(unsigned int dwServerTime);
	// Shows message-table row messageIndex as a failed-cast line (same throttle).
	void ReportCastFailure(int messageIndex, unsigned int dwServerTime);
	int GetSkillDelay(int skillIndex) const;
	bool IsSkillCoolingDown(int skillIndex, unsigned int now) const;
	void UpdateSkillCooldownUI(unsigned int now);
	int MouseClick_NPC(int nX, int nY, WydVECTOR3 vec, unsigned int dwServerTime);
	int CheckMerchant(TMHuman* pOver);
	enum class MobAttackResult { Unhandled, Handled, Retry };
	MobAttackResult MobAttack(unsigned int wParam, WydVECTOR3 vec, unsigned int dwServerTime, TMHuman* target = nullptr);
	void UpdatePhysicalAttack(unsigned int dwServerTime);
	void DropItem(unsigned int dwServerTime);
	int TimeDelay(unsigned int dwServerTime);
	int GetItem(TMItem* pItem);
	void SetVisibleInventory();
	void SetVisibleCharInfo();
	void SetVisibleShop(int bShow, bool showPanels = true);
	void SetVisibleCargo(int bShow);
	void SetVisibleTrade(int bShow);
	void SetVisibleMixItem(int bShow);
	void SetVisibleMixItem2(int bShow);
	void SetVisibleMixItem3(int bShow);
	void SetVisibleMixItemTiini(int bShow);
	void SetVisibleMixItem5(int bShow);
	void SetVisibleMixItem6(int bShow);
	void SetVisibleHellGateStore(int bShow);
	void SetVisibleGamble(int bShow, char cType);
    void StartGambleRequest(int balance);
    void UpdateFieldActionTimeouts();
    void OnFieldActionRejected(field_action_notice::Rejection action);
    void StopGambleRequestAnimation();
    void ToggleDropSearch();
    void OpenDropSearch();
    void CloseDropSearch();
    bool IsDropSearchVisible() const;
    bool IsHelpExtensionVisible() const;
    void SearchDrops(unsigned int offset);
    void SearchDropCatalog();
    void UpdateDropSearch();
    int DropSearchControl(unsigned int id);
    int OnDropSearchResult(const void* bytes, unsigned int size);
    void SetDropSearchFeedback(int row, const char* fallback);
    SEditableText* m_dropSearchEdit{};
    SText* m_dropSearchHint{};
    SText* m_dropSearchBonus{};
    SText* m_dropSearchStatus{};
    SText* m_dropSearchMessage{};
    SText* m_dropSearchHeadings[3]{};
    SText* m_dropSearchNotes[3]{};
    SText* m_dropSearchRows[drop_list::PageSize][3]{};
    SButton* m_dropCatalogRows[drop_list::PageSize]{};
    std::uint64_t m_dropCatalogSelections[drop_list::PageSize]{};
    drop_list::PendingQuery m_dropPending{};
    std::uint64_t m_dropSelection{};
    unsigned int m_dropRequestTime{}, m_dropOffset{}, m_dropTotal{};
    unsigned int m_dropDeferredOffset{}, m_dropCatalogOffset{};
    bool m_dropDeferred{};
    unsigned char m_dropMode{};
    char m_dropQuery[64]{}, m_dropSelectionName[64]{};
    void ToggleHelpTab(int tab);
    void SetHelpPanelVisible(bool visible);
    void InitializeHelpExtensions();
    void OpenPartyManager();
    void ClosePartyManager();
    void UpdatePartyManager();
    enum class PartyPrompt { None, Create, Join, Lock, Transfer, Kick };
    void OpenPartyPrompt(PartyPrompt prompt, const char* member = nullptr);
    void ResetPartyPrompt();
    bool CancelPartyPrompt();
    void SendPartyManager(party_manager::Action action, unsigned int offset, unsigned int group = 0,
        unsigned int view = 0, unsigned short target = 0, const char* password = nullptr);
    void UpdatePartyControls();
    int PartyManagerControl(unsigned int id, unsigned int event);
    int OnPartyManagerState(const void* bytes, unsigned int size);
    SButton* m_helpExtensionButtons[2]{};
    int m_helpTab{};
    SPanel* m_partyManagerPanel{};
    SListBox* m_partyDirectory{};
    SListBox* m_partyRoster{};
    SEditableText* m_partyPassword{};
    SText* m_partyPasswordLabel{};
    SText* m_partyStatus{};
    SText* m_partyPage{};
    SText* m_partyMode{};
    SText* m_partyRosterTitle{};
    SText* m_partyDirectoryEmpty{};
    SText* m_partyRosterEmpty{};
    SText* m_partyMemberHint{};
    PartyPrompt m_partyPrompt{};
    party_manager::State m_partyState{};
    unsigned int m_partyPending{}, m_partySentAt{};
    bool m_partyHasState{};
	void UpdateInstanceTimerHud(unsigned int dwServerTime);
	void SetVisiblePotal(int bShow, int nPos);
	void CancelPortalSelection();
	void SetVisibleMiniMap();
	void SetVisibleParty();
	void SetVisibleSkillMaster();
	void SetVisibleSkill();
	void SetVisibleServerWar();
	void SetVisibleRefuseServerWar();
	void SetInVisibleInputCoin();
	SGridControlItem* GetAutoTradePriceItem() const;
	static constexpr unsigned int AutoTradePriceSelectionColor = 0xFFFF00FF;
	void SetGridState();
	void SetEquipGridState(int bDefault);
	void UpdateScoreUI(unsigned int unFlag);
	void UpdateSkillBelt();
	void UpdateMyHuman();
	void SetMyHumanExp(long long unExp, int nFakeExp);
	void IncSkillSel();
	void SetShortSkill(int nIndex, SGridControlItem* pGridItem);
	void SetSkillColor(TMHuman* pAttacker, char cSkillIndex);
	void OnESC();
	void SetAutoSkillNum(int nCount);
	void SetCameraView();
	void InitCameraView();
	void SetPK();
	void SetVisibleNameLabel();
	void SetAutoTarget(bool enabled);
	void SetVisibleAutoTrade(int bShow, int bCargo);
	void SetWhisper(char cOn);
	void SetPartyChat(char cOn);
	void SetGuildChat(char cOn);
	void SetKingDomChat(char cOn);
	void SendReqBuy(unsigned int dwControlID);
	void SetSanc();
	int GetItemFromGround(unsigned int dwServerTime, bool prioritizePickup = false);
	int GetWeaponDamage();
	void SetMyHumanMagic();
	void SetWeather(int nWeather);
	void UpdateWeatherEffects();
	void UpdateBerialAura(unsigned int now);
	int LoadMsgText(SListBox* pListBox, const char* szFileName);
	void SetPosPKRun();
	char UseHPotion();
	char UseMPotion();
	void UsePPotion();
	int IsFeedPotion(short sMountIndex, short sItemIndex);
	char FeedMount();
	void SetRunMode();
	void UseTicket(int nCellX, int nCellY);
	void InitializeFireWorkControls();
	void InitializeQuizEventControls();
	int OnPacketQuizEvent(MSG_STANDARD* packet);
	int OnPacketPremiumShopState(MSG_STANDARD* packet);
	int OnPacketPremiumBuyResult(MSG_STANDARD* packet);
	void TickPremiumNell();
	void RefreshPremiumNell();
	void UpdateFireWorkButton(int nIndex);
	void ClearFireWork();
	void ApplyFireWorkPreset(int preset);
	void UseFireWork();
	void SubmitQuizAnswer(unsigned int choice);
	void TotoSelect();
	void TotoBuy();
	void TotoClose();
	void MobStop(WydVECTOR3 vec);
	void UpdateAutoRun();
	void InitializeGroundClickMarker();
	void PlaceGroundClickMarker(float x, float z);
	void UpdateGroundClickMarker(unsigned int now);
	void UpdateZoneMusic();
	void UpdateFlashOverlay(unsigned int now);
	void UpdateKefraDeathEffects(unsigned int now);
	void VisibleInputTradeName();
	void VisibleInputPass();
	void VisibleInputGuildName();
	void VisibleInputCharName(SGridControlItem* pItem, int nCellX, int nCellY);
	bool UseItem(SGridControlItem* pItem, int nType, int nItemSIndex, int nCellX, int nCellY);
	bool SendCapsuleItem();
	void SetQuestStatus(bool bStart);
	int OnMsgBoxEvent(unsigned int idwControlID, unsigned int idwEvent, unsigned int dwServerTime);
	int OnKeySkill(char iCharCode, int lParam);
	int OnKeyDash(char iCharCode, int lParam);
	int OnKeyPlus(char iCharCode, int lParam);
	int OnKeyPK(char iCharCode, int lParam);
	int OnKeyName(char iCharCode, int lParam);
	int OnKeyAutoTarget(char iCharCode, int lParam);
	int OnKeyAuto(char iCharCode, int lParam);
	int OnKeyHelp(char iCharCode, int lParam);
	int OnKeyRun(char iCharCode, int lParam);
	int OnKeyFeedMount(char iCharCode, int lParam);
	int OnKeyHPotion(char iCharCode, int lParam);
	int OnKeyMPotion(char iCharCode, int lParam);
	int OnKeyPPotion(char iCharCode, int lParam);
	int OnKeySkillPage(char iCharCode, int lParam);
	int OnKeyQuestLog(char iCharCode, int lParam);
	int OnKeyAutoRun(char iCharCode, int lParam);
	int OnKeyGuildOnOff(char iCharCode, int lParam);
	int OnKeyShortSkill(char iCharCode, int lParam);
	int SelectShortSkill(int slot);
	int OnKeyVisibleSkill(char iCharCode, int lParam);
	int OnKeyCamView(char iCharCode, int lParam);
	int OnKeyVisibleInven(char iCharCode, int lParam);
	int OnKeyVisibleCharInfo(char iCharCode, int lParam);
	int OnKeyVisibleMinimap(char iCharCode, int lParam);
	int OnKeyVisibleParty(char iCharCode, int lParam);
	int OnKeyReturn(char iCharCode, int lParam);
	int OnKeyNumPad(unsigned int iKeyCode);
	int OnKeyTotoTab(char iCharCode, int lParam);
	int OnKeyTotoEnter(char iCharCode, int lParam);
	int OnPacketMessageChat(MSG_MessageChat* pStd);
	int OnPacketMessageChat_Index(MSG_MessageChat* pStd);
	int OnPacketMessageWhisper(MSG_MessageWhisper* pMsg);
	int OnPacketLongMessagePanel(const MSG_STANDARD* packet);
	int OnPacketReqSummon(MSG_ReqSummon* pStd);
	int OnPacketCancelSummon(MSG_STANDARD* pStd);
	int OnPacketAction(MSG_STANDARD* pStd);
	int OnPacketSoundEffect(MSG_STANDARDPARM* pStd);
	// The 7.48 FieldScene resource has a smaller control set than the source
	// tree's newer field scene.  This path keeps world/character creation
	// independent from optional HUD controls until those controls are mapped.
	int OnPacketCreateMobCompat(MSG_STANDARD* pStd);
	int OnPacketCNFCharacterLogout(MSG_STANDARD* pStd);
	bool RequestChannelTransfer(MSG_MessageWhisper& request);
	bool OnChannelTransferDisconnect();
	int OnPacketCNFRemoveServer(MSG_CNFRemoveServer* pStd);
	// WYD-Go sends the native account-login aggregate, whose SecretCode precedes
	// STRUCT_SELCHAR. The remove-server aggregate has a different field order.
	int OnPacketCNFAccountLogin(MSG_CNFAccountLogin* pStd);
	int OnPacketCNFCharacterLogin(MSG_CNFCharacterLogin* pStd);
	int OnPacketItemSold(MSG_STANDARDPARM2* pStd);
	int OnPacketUpdateCargoCoin(MSG_STANDARDPARM* pStd);
	int OnPacketWeather(MSG_STANDARDPARM* pStd);
	int OnPacketKefraPortalState(const kefra_portal::State* packet);
	int OnPacketCreateItem(MSG_CreateItem* pMsg);
	int OnPacketCNFDropItem(MSG_CNFDropItem* pMsg);
	int OnPacketCNFGetItem(MSG_CNFGetItem* pMsg);
	int OnPacketUpdateItem(MSG_UpdateItem* pMsg);
	int OnPacketRemoveItem(MSG_STANDARDPARM* pStd);
	int OnPacketAutoTrade(MSG_STANDARD* pStd);
	int OnPacketSwapItem(MSG_STANDARD* pStd);
	int OnPacketShopList(MSG_STANDARD* pStd);
	int OnPacketBuy(MSG_STANDARD* pStd);
	int OnPacketSell(MSG_STANDARD* pStd);
	int OnPacketCNFMobKill(MSG_CNFMobKill* pStd);
	int OnPacketREQParty(MSG_REQParty* pStd);
	int OnPacketAddParty(MSG_AddParty* pStd);
	int OnPacketRemoveParty(MSG_RemoveParty* pStd);
	int OnPacketSetHpMode(const MSG_STANDARD* packet);
	int OnPacketDeposit(MSG_STANDARD* pStd);
	int OnPacketWithdraw(MSG_STANDARD* pStd);
	int OnPacketReqChallange(MSG_STANDARD* pStd);
	int OnPacketCloseShop(MSG_STANDARD* pStd);
	int OnPacketSetShortSkill(MSG_SetShortSkill* pStd);
	int OnPacketClearMenu(MSG_STANDARD* pStd);
	int OnPacketCombineComplete(MSG_STANDARD* pStd);
	int OnPacketCastleState(MSG_STANDARDPARM* pStd);
	int OnPacketStartTime(MSG_STANDARDPARM* pStd);
	int OnPacketRemainCount(MSG_STANDARDPARM* pStd);
	int OnPacketWarInfo(MSG_STANDARDPARM3* pStd);
	int OnPacketGuildDisable(MSG_STANDARDPARM* pStd);
	int OnPacketEnvEffect(MSG_STANDARD* pStd);
	int OnPacketRemainNPCCount(MSG_STANDARDPARM* pStd);
	int OnPacketRESULTGAMBLE(MSG_ResultGamble* pStd);
	int OnPacketREQArray(MSG_STANDARD* pStd);
	int OnPacketAttack(MSG_STANDARD* pStd);
	int OnPacketItemPrice(MSG_STANDARDPARM2* pStd);
	int OnPacketCapsuleInfo(MSG_CAPSULEINFO* pStd);
	int OnPacketRunQuest12Start(MSG_STANDARDPARM* pStd);
	int OnPacketRunQuest12Count(MSG_STANDARDPARM2* pStd);
	int OnPacketDelayQuit(MSG_SysQuit* pStd);
	int Guildmark_Create(stGuildMarkInfo* pMark);
	void RefreshGuildMarkLabel(stGuildMarkInfo& mark, bool visible);
	// Creates textures for guild marks downloaded off the render thread.
	void PumpGuildMarkDownloads();
	void Guildmark_MakeFileName(char* szStr, int nGuild, int nChief, int nChannel);
	int Guildmark_Find_ArrayIndex(int nGuild);
	int Guildmark_Find_EmptyArrayIndex();
	int Guildmark_DeleteIdleGuildmark(unsigned int now);
	int Guildmark_IsCorrectBMP(char* szMarkBuffer);
	void Guildmark_Link(SPanel* pPanel, int nMarkIndex, int nGuildIndex);
	void SysMsgChat(char* str);
	void GetTimeString(char* szVal, int sTime, int nTime, int i);
	void Bag_View();
	void AirMove_Main(unsigned int dwServerTime);
	bool AirMove_Start(int nIndex);
	enum class AirMoveEndReason { Arrived, Death, ExternalTeleport };
	void AirMove_End(AirMoveEndReason reason = AirMoveEndReason::Arrived);
	int AirMove_ShowUI(bool bShow);

	int OnPacketInforPlay(MSG_SendInfoPlay* pStd);
	int OnPacketBattle(MSG_TowerWar* pStd);
	int OnPacketMacroWater(stWaterScrollMacro* pStd);
	int OnPacketSendExpMsg(MSG_Exp_MsgPanel* pStd);

	
	int OnPacketNewBuyCash(MSG_STANDARD* pStd);



	int Affect_Main(unsigned int dwServerTime);
	void UpdateCompatObservedAffects();
	unsigned int GetLascDescParamId();

	void GameAuto();
	bool OfferRespawnPrompt(bool playerAction);
	void CloseInteractionsOnDeath();
	void CloseActorInteractions(unsigned int actorID);
	bool OfferResurrectionPrompt(unsigned int wParam);

private:
	struct ChannelTransferTarget
	{
		int channel{};
		int slot{};
		char endpoint[128]{};
		unsigned long long generation{};
		unsigned long long startedAt{};
		bool accountReady{};
		bool receivedNotice{};
	};
	std::optional<ChannelTransferTarget> m_channelTransferTarget{};
	bool ConnectChannelTransfer(const MSG_CNFRemoveServer& ticket, int requestedChannel);
	bool ExpireChannelTransfer();
	bool HandleChannelTransferRefusal(const MSG_MessagePanel& packet);
	bool HandleChannelTransferNotice(const MSG_STANDARD& packet);
	void PublishChannelTransfer();
	void FailChannelTransfer(const char* message);

	// Helpers extracted from TMFieldScene::FrameMove.
	void UpdateMainMenuSelector();
	// Helpers extracted from TMFieldScene::AutoSkillUse.
	ExtractedFlow SendAreaAutoSkillRequest(char& cSkillIndex, unsigned int& dwServerTime, int& nSpecForce, TMHuman*& pOver, WydVECTOR3& vec, int& extractedResult);
	ExtractedFlow ApplyAutoSkillPkRules(char& cSkillIndex, TMHuman*& pOver, int& extractedResult);
	void AddAutoPartySkillTargets(int& nDX, int& nDY, int& nTargetIndex, TMHuman*& pOver, TMHuman*& pTarget, MSG_Attack& stAttack);
	// Helpers extracted from TMFieldScene::SkillUse.
	ExtractedFlow SendAreaSkillRequest(int& bMoving, char& cSkillIndex, unsigned int& dwServerTime, int& nCannonIndex, int& nSpecForce, STRUCT_MOB*& pMobData, TMHuman*& pOver, WydVECTOR3& vec, int& extractedResult);
	int MoveIntoSkillRange(TMHuman& target, int skill, int range, unsigned int now);
	void AddPartySkillTargets(int& nDX, int& nDY, int& nTargetIndex, TMHuman*& pOver, TMHuman*& pTarget, MSG_Attack& stAttack);
	// Helpers extracted from TMFieldScene::InitializeScene.
	// Helpers extracted from TMFieldScene::OnControlEvent.
	ExtractedFlow OnCompatFieldControl(unsigned int& dwServerTime, unsigned int& idwControlID, int& extractedResult);
	ExtractedFlow OnHellStoreSelect(unsigned int& idwControlID, int& extractedResult);
	ExtractedFlow OnGambleButton(unsigned int& idwControlID, int& extractedResult);
	ExtractedFlow OnChatEditSubmit(unsigned int& dwServerTime, STRUCT_MOB*& pMobData, int& extractedResult);
	void CloseShortcutChatEditor();
	bool FinishDelayedChatSubmit(bool accepted, std::string& pendingDraft);
	ExtractedFlow OnMoneyButton(int& extractedResult);
	ExtractedFlow OnPgtPartyButton(int& extractedResult);
	ExtractedFlow OnPgtTradeButton(int& extractedResult);
	ExtractedFlow OnPgtGuildButton(int& extractedResult);
	ExtractedFlow OnPgtGuildCommonButton(int& extractedResult);
	int OpenNativeServerPanel();
	ExtractedFlow OnPgtGuildChiefButton(int& extractedResult);
	ExtractedFlow OnPgtChallengeButton(unsigned int& idwControlID, int& extractedResult);
	ExtractedFlow OnSpecialMastery1Button(STRUCT_MOB*& pMobData, int& extractedResult);
	ExtractedFlow OnSpecialMastery2Button(STRUCT_MOB*& pMobData, int& extractedResult);
	ExtractedFlow OnSpecialMastery3Button(STRUCT_MOB*& pMobData, int& extractedResult);
	ExtractedFlow OnSpecialMastery4Button(STRUCT_MOB*& pMobData, int& extractedResult);
	ExtractedFlow OnPartyListSelect(int& cktrans, unsigned int& dwServerTime, unsigned int& idwEvent, int& extractedResult);
	ExtractedFlow OnTradeMyCheck(int& extractedResult);
	ExtractedFlow OnAutoTradeRun(int& extractedResult);
	ExtractedFlow OnPortalButton(int& extractedResult);
	// Helpers extracted from TMFieldScene::OnPacketAttack.
	ExtractedFlow ApplyTargetedAttackHits(MSG_Attack*& pAttack, const int& targetCount, TMHuman*& pAttacker, TMVector2& vecAttackerPos, int& nClass, unsigned int& dwDelay, int& extractedResult);
	ExtractedFlow ApplyGroundAttackHits(MSG_Attack*& pAttack, const int& targetCount, TMHuman*& pAttacker, bool& bomb, TMVector3& vecStart, TMVector3& vecTarget, unsigned int& dwDelay, int& extractedResult);
	// Helpers extracted from TMFieldScene::OnPacketAttack.
	ExtractedFlow DispatchAttackSkillVisuals(MSG_Attack*& pAttack, const int& targetCount, TMHuman*& pAttacker, TMHuman*& pTarget, float& fHeight, int& extractedResult);
	// Builds the world and binds the native 7.48 FieldScene2 resource without
	// fabricating serialized control IDs; required runtime controls are explicit.
	int InitializeCompatFieldScene();
	void InitializeCompatCCControls();
	// Creates the three runtime text controls shared by the full and 7.48 paths.
	// The control container owns successful allocations until scene teardown.
	void InitializeRuntimeCounterTexts();
	// Projects the authoritative 7.48 MOB into the legacy HUD controls.  The
	// newer source uses different control IDs, so this adapter must stay on the
	// resource boundary instead of changing the packet or STRUCT_MOB ABI.
	void UpdateCompatScoreUI();
	void UpdateScoreButtonRepeat(unsigned int dwServerTime);
	// FUN_00435b13 status labels above the skill bar (PK, auto run, run).
	void CreateCompatStatusTexts(SControl* pShortSkillBar);
	void UpdateCompatStatusTexts();
	// Projects LearnedSkill[0] into the 24 native 7.48 skill-panel grids.
	// These controls are resource-owned; only their SGridControlItem children
	// are created and removed here.
	void UpdateCompatLearnedSkillUI();
	// Runs the native 7.48 portal-cell state machine for both scene paths.
	// The compatibility frame must execute this before its compact early return.
	int UpdateTeleportPrompt();
	// Materializes the 63 client-visible carry slots over the decorative 7.48
	// inventory panel, whose original resource contains no SGridControl object.
	void InitializeCompatInventory();
	// Recreates the two ten-slot shortcut grids used by the native 7.48 packet
	// handler (Ghidra FUN_00489023 -> FUN_004470b9).  FieldScene2.bin does not
	// serialize these runtime grids, so the imported 7.59 initializer cannot bind them.
	void InitializeCompatSkillBelts();
	// Reapplies the native FUN_00435b13 runtime composition for the three player
	// feature panels, whose FieldScene2 roots all serialize at the same position.
	void PositionCompatFeaturePanels();
	// FUN_00435b13 (UI mode 2) initial placement of the remaining modal and
	// feature roots that FieldScene2.bin serializes at 800x600 coordinates.
	void PositionCompatNativeRoots();
	// Reapplies the native centered ItemMix + right-hand Inventory composition
	// after another feature has moved the shared Inventory root.
	void PositionCompatNativeMixPanels();
	// Reapplies the native paired Shop + Inventory composition after another
	// feature (notably AutoTrade) has moved the shared Inventory root.
	void PositionCompatShopPanels();
	// Reapplies the native paired Trade + Inventory composition after another
	// feature has reused the shared Inventory root.
	void PositionCompatTradePanels();
	// Reapplies the native centered Gamble position after any persisted or
	// residual layout has moved root 6400.
	void PositionCompatGamblePanel();
	// Reapplies the native lower-left Party placement shared by root 1857 and
	// its bottom-bar toggle 5742.
	void PositionCompatPartyPanel();
	// Reapplies the exact native 7.48 viewport centering for the Quest root.
	void PositionCompatQuestPanel();
	void PositionCompatHelpPanel();
	// Keeps every Quest entry/exit path on one visibility, reload and button-state
	// transition for both the native 7.48 and imported control IDs.
	void SetQuestPanelVisible(bool visible);
	// Selects one of the four resource-owned Quest list/content pairs.
	void SelectQuestTab(int tabIndex);
	// Select one Helper tab and clear every other page.
	// The 7.48 resource keeps the Help pages and list boxes as independent
	// siblings, so hiding only the selected parent is not sufficient.
	void SelectHelpTab(int tabIndex);
	// Changes the interaction mode only on inventory grids materialized by the
	// active resource. FieldScene2 has one native 9x7 grid, not four newer pages.
	void SetInventoryGridType(TMEGRIDTYPE gridType);
	// Keeps the native 7.48 physical/magic selectors on one shared state path.
	int ToggleNativeCCMode(int mode);

public:
	// Centralizes the native 7.48 inventory ABI: one 9x7 Carry grid and one
	// nine-column Cargo grid. Every packet and UI caller shares this mapping so
	// later-client page IDs cannot leak into the recompilable 7.48 product.
	SGridControl* GetCarryGridForSlot(int slot) const;
	SGridControl* GetCargoGridForSlot(int slot) const;
	void GetCarryCellForSlot(int slot, int& cellX, int& cellY) const;
	void GetCargoCellForSlot(int slot, int& cellX, int& cellY) const;
	// Performs the inverse mapping for every C->S inventory interaction.  This
	// keeps mouse, macro, shop, trade and item-use packets on the same 7.48 slot
	// numbering instead of letting each caller recreate the newer paged formula.
	int GetCarrySlotForCell(const SGridControl* grid, int cellX, int cellY) const;
	int GetCargoSlotForCell(const SGridControl* grid, int cellX, int cellY) const;
	int GetCarrySplitSlot(const SGridControlItem* item);
	// Native mix grids reuse numeric enum values later assigned to quickslots.
	// Resolve them by the visible 7.48 panel and exact control pointer instead.
	int TryStageNativeMixItem(SGridControl* sourceGrid, SGridControlItem* sourceItem,
		SGridControl* preferredTarget);
	int TryRemoveNativeMixItem(SGridControl* mixGrid);
	void PrepareCarrySnapshot();
	void RefreshNativeMixCarry();
	// The recompilable client targets only WYD 7.48; dependent systems must not
	// select a second inventory ABI from runtime resource detection.
	bool UsesNative748InventoryLayout() const { return true; }

private:
	void CloseInventoryPeers(const SPanel* nextPanel = nullptr);
	void CancelFieldConfirmation();
	void TickNpcInteractions();
	bool IsNpcInInteractionRange(unsigned int npcID, int range = 8) const;
	// Freyja's donation uses the server's larger encounter activation range.
	static constexpr int RuneDonationRange = 16;
	unsigned int m_mixNpcTarget{};
	int m_mixNpcPanel{};
	unsigned int m_donationNpcTarget{};
	unsigned int m_lastNpcInteractionCheck{};
	// Reproduces the native 7.48 world-click movement path without touching the
	// optional 7.59 target/chat controls that are absent from FieldScene2.bin.
	int OnMouseEventCompat(unsigned int dwFlags, unsigned int wParam, int nX, int nY);
	SPanel* GetNativeMixPanel(int mixIndex) const;
	SGridControl* GetNativeMixGrid(int mixIndex, int slot) const;
	MSG_CombineItem* GetNativeMixPacket(int mixIndex);
	int GetNativeMixSlotCount(int mixIndex) const;
	void ResetNativeMixPacket(int mixIndex);
	void ClearNativeMix(int mixIndex, bool keepPanelState = false);
	bool IsNativeMixCarryReserved(int carrySlot);
	// Aylin (mix 2) shows four possible results of the staged pair once a
	// refinement gem is in slot 3, as native FUN_004110f5 does.
	void RefreshNativeMixPreview();
	static int NativeMixIndexForControl(unsigned int controlID);
	void DoNativeMix(int mixIndex);
	void SetVisibleNativeMix(int mixIndex, int bShow);
	int MouseClick_MixNPC(TMHuman* pOver);
	void MouseClick_PremiumNPC(TMHuman* pOver);
	int MouseClick_SkillMasterNPC(unsigned int dwServerTime, TMHuman* pOver);
	int MouseClick_QuestNPC(unsigned int dwServerTime, TMHuman* pOver);
	void NewCCMode(bool bResetCombat = false, bool bCapturePosition = false);
	
	bool InsertInChatList(SListBox* pChatList, STRUCT_MOB* pMobData, SEditableText* pEditChat, unsigned int dwColor, int colorId, unsigned int startId);

public:
	int m_bAirMove{};
	int m_nOldMountSkinMeshType{};
	LOOK_INFO m_stOldAirMoveMountLook{};
	char m_cOldAirMoveMount{};
	int m_nAirMove_State{};
	unsigned int m_dwAirMove_TickTime{};
	unsigned int m_dwAirMove_FrameTickTime{};
	int m_bAirMove_Wing{};
	TMVector2 m_vecAirMove_Origin{};
	TMVector2 m_vecAirMove_Dest{};
	float m_fAirMove_Speed{};
	int m_bAirmove_ShowUI{};
	int m_nAirMove_Index{};
	int m_nAirMove_RouteIndex{};
	ECHAR_MOTION m_eOldMotion{};
	int m_bEventCouponClick{};
	int m_bEventCouponOpen{};
	unsigned int m_dwInTownTime{};
	unsigned int m_dwFieldTime{};
	// True when the deployed 7.48 FieldScene2 resource does not expose the
	// newer HUD IDs expected by the imported source implementation.
	int m_nMySanc{};
	int m_bMountDead{};
	unsigned int m_nReqHP{};
	unsigned int m_nReqMP{};
	TMEffectMesh* m_pTarget1{};
	TMEffectMesh* m_pTarget2{};
	TMEffectBillBoard2* m_pTargetBill{};
	TMHuman* m_pTargetHuman{};
	TMHuman* m_pPGTOver{};
	TMItem* m_pTargetItem{};
	TMRain* m_pRain{};
	TMSnow* m_pSnow{};
	TMSnow* m_pSnow2{};
	char m_bLastMyAttr{};
	int m_nLastPotal{};
	char m_cAutoAttack{};
	unsigned int m_dwLastAutoAttackTime{};
	char m_cWarClan{};
	char m_cWhisper{};
	char m_cPartyChat{};
	char m_cGuildChat{};
	char m_cGuildOnOff{};
	unsigned int m_dwLastWolfSound{};
	int m_nWTime{};
	int m_bSandWind{};
	unsigned int m_dwStartFlashTime{};
	float m_fFlashTerm{};
	unsigned int m_dwOpID{};
	unsigned int m_pendingChallengeNPC{};
	int m_nCoinMsgType{};
	// Sub-guild prompt (coin mode 8) target, captured when the prompt opens.
	unsigned int m_dwGuildPromptTargetID{};
	char m_szGuildPromptTarget[16]{};
	int m_nLastAutoTradePos{};
	int m_nChatListSize{};
	short m_sWhisperIndex{};
	short m_sChatIndex{};
	char m_szLastChatList[5][128]{};
	std::string m_pendingReloDraft{};
	std::string m_pendingWhisperDraft{};
	char m_szWhisperList[5][16]{};
	unsigned int m_dwLastPappusTime{};
	unsigned int m_dwLastDustTime{};
	unsigned int m_dwDustTerm{};
	int m_nDustCount{};
	short m_nFireWorkCellX{};
	short m_nFireWorkCellY{};
	unsigned int m_dwLastRemain{};
	unsigned int m_dwLastLogout{};
	unsigned int m_dwLastSelServer{};
	unsigned long long m_channelStatusRevision = 0;
	unsigned int m_dwLastTown{};
	unsigned int m_dwLastTeleport{};
	unsigned int m_dwLastResurrect{};
	unsigned int m_dwLastRelo{};
	unsigned int m_dwLastWhisper{};
	MSG_UseItem m_stUseItem{};
	MSG_UseItem m_stPotalItem{};
	SlotItemConfirmation<STRUCT_ITEM> m_pendingItemConfirmation{};
	SlotItemConfirmation<STRUCT_ITEM> m_pendingBargain{};
	SlotItemConfirmation<STRUCT_ITEM> m_pendingPortalItem{};
	MSG_CAPSULEUSEITEM m_stCapsuleItem{};
	char m_cLastTown{};
	char m_cLastTeleport{};
	char m_cLastRelo{};
	char m_cLastWhisper{};
	MSG_MessageWhisper m_stLastWhisper{};
	char m_szSummoner[256]{};
	char m_szSummoner2[256]{};
	unsigned int m_dwLastDeadTime{};
	bool m_bRespawnPromptOffered = false;
	char m_cResurrect{};
	short m_sDay{};
	unsigned int m_dwLastGuildNameCheckTime{};
	unsigned int m_dwOldAttackTime{};
	unsigned int m_dwLastManaWarning = 0;
	bool m_bManaWarned = false;
	unsigned int m_dwChatTime{};
	unsigned int m_dwWeatherTime{};
	unsigned int m_dwKeyTime{};
	// FUN_004776c3 hold-to-repeat state for the eight Character '+' buttons.
	native_score_hud::ButtonRepeat m_scoreButtonRepeat{};
	SText* m_pStatusPKText = nullptr;
	SText* m_pStatusAutoRunText = nullptr;
	SText* m_pStatusRunText = nullptr;
	unsigned int m_dwPGTTime{};
	unsigned int m_dwGetItemTime{};
	unsigned int m_dwUseItemTime{};
	unsigned int m_dwNPCClickTime{};
	unsigned int m_ownerAffectReceivedAt{};
	GuardTimers m_guardTimers{};
	std::uint64_t m_guardTimerSync{};
	unsigned int m_dwLastChatTime[4]{};
	unsigned int m_dwLastCheckTime{};
	unsigned int m_dwLastSetTargetHuman{};
	unsigned int m_dwLastCheckAutoMouse{};
	unsigned int m_dwLastCheckPlayTime{};
	int m_nPlayTime{};
	int m_bWarning{};
	int m_bQuater{};
	MSG_AutoTrade m_stAutoTrade{};
	IVector2 m_vecMyNext{};
	int m_nVillage{};
	char m_cLastFlagLButtonUp{};
	unsigned int m_dwLastMouseDownTime{};
	int m_nLastTime{};
	unsigned int m_dwStartRankTime{};
	unsigned int m_dwLastMousePosTime{};
	int m_nLastMousePosX{};
	int m_nLastMousePosY{};
	unsigned int m_dwHellStoreID{};
	int m_nHellStoreValue{};
	short m_sDestType{};
	short m_sDestPos{};
	int m_bTab{};
	char m_szLastAttackerName[64]{};
	TMVector2 m_vecKnifePos[12]{};
	int m_bMoveing{};
	std::optional<unsigned int> m_nightmareReplyTime{};
	std::optional<unsigned int> m_nightmareDisplayedSecond{};
	unsigned int m_nightmareReplySeconds{};
	unsigned int m_dwNightmareRequestTime{};
	bool m_hasNightmareRequest{};

	struct CapsuleTooltipQuery
	{
		unsigned int attemptedAt;
		bool queued;
	};
	std::unordered_map<unsigned int, CapsuleTooltipQuery> m_capsuleTooltipQueries{};
	MSG_CAPSULEINFO m_capsuleTooltipInfo{};
	unsigned int m_capsuleHoverId{};
	bool m_capsuleTooltipDirty{};
	int m_nYear{};
	int m_nDays{};
	unsigned int m_dwEventTime{};
	int m_nBet{};
	unsigned int m_dwLastClbuttonTime{};
	int m_bClbutton{};
	unsigned int m_dwKhepraID{};
	char m_pLevelQuest[500]{};
	SPanel* m_pLottoPanel{};
	SPanel* m_pitembackPanel{};
	SText* m_pLottoNumber[6]{};
	SText* m_pLottoCost{};
	int m_bRankTimeOn{};
	// Instance HUD state is driven by the server packets (0x3A1/0x3B0), not
	// by the terrain's legacy dungeon-coordinate table.  Keep it separate from
	// the shared text controls so every instance can use the same HUD.
	int m_bInstanceRemainOn{};
	SText* m_pRankTimeText{};
	SText* m_pDescNameText{};
	SText* m_pRemainText{};
	// WYD.exe 7.48 FUN_00435b13 owns exactly twelve tooltip rows (0..11).
	// Keeping the native bound in the type prevents later-client rows 12/13
	// from being addressed anywhere in the recompilable 7.48 client.
	SText* m_pParamText[NUM_ITEM_DESC_PARAMS]{};
	// Local presentation children; native resource IDs and parameter capacity stay unchanged.
	SText* m_pSkillHelpText[9]{};
	TMVector2 m_vecDescParamPos[NUM_ITEM_DESC_PARAMS]{};
	TMVector2 m_vecDescNamePos{};
	float m_fDescPanelWidth{};
	unsigned int m_dwRemainTime{};
	SButton* m_PkButton{};
	SText* m_pJPNBag_Day1{};
	SText* m_pJPNBag_Day2{};
	bool m_bJPNBag[4]{};
	SText* m_pPanelname{};
	SText* m_pMoney1{};
	SText* m_pMoney2{};
	SText* m_pMoney3{};
	SText* m_pMoney4{};
	int m_Coin{};
	int m_RMB{};
	SText* m_pCIName{};
	SText* m_pCIGuild{};
	SText* m_pCIClass{};
	SText* m_pCIClass2{};
	SText* m_pCHP{};
	SText* m_pCIHP{};
	SText* m_pCMP{};
	SText* m_pCIMP{};
	SText* m_pCIEXP{};
	SText* m_pCIEXPE{};
	SText* m_pCLevel{};
	int m_Level{};
	SText* m_pScBonus{};
	SText* m_pSpBonus{};
	SText* m_pSkBonus{};
	SText* m_pCIStr{};
	SText* m_pCIInt{};
	SText* m_pCIDex{};
	SText* m_pCICon{};
	SText* m_pCISpecial1{};
	SText* m_pCISpecial2{};
	SText* m_pCISpecial3{};
	SText* m_pCISpecial4{};
	SText* m_pCISp1Caption{};
	SText* m_pCISp2Caption{};
	SText* m_pCISp3Caption{};
	SText* m_pCISp4Caption{};
	SText* m_pCIFakeExp{};
	SPanel* m_pExpLamp[3]{};
	SPanel* m_pMessagePanels{};
	SGridControl* m_pSkillSecGrid[24]{};
	SGridControl* m_pSkillSecGrid2[12]{};
	SPanel* m_pSLPanel1{};
	SPanel* m_pSLPanel2{};
	SPanel* m_pSLPanel3{};
	SPanel* m_pSkillCover{};
	SText* m_pSkillSec1{};
	SText* m_pSkillSec2{};
	SText* m_pSkillSec3{};
	SPanel* m_pMainInfo1{};
	SPanel* m_pMainInfo1_BG{};
	SButton* m_pCC_Btn{};
	SPanel* m_pMainInfo2{};
	SText* m_pMainInfo2_Name{};
	SText* m_pMainInfo2_Lv{};
	SButton* m_pPotion_Btn{};
	SText* m_pDamage{};
	SText* m_pSkillDam{};
	SText* m_pSpeed{};
	SText* m_pDefence{};
	SText* m_pAttackSpeed{};
	SText* m_pCritical{};
	SText* m_pRegist1{};
	SText* m_pRegist2{};
	SText* m_pRegist3{};
	SText* m_pRegist4{};
	SText* m_pCargoCoin{};
	SText* m_pMyCargoCoin{};
	SPanel* m_pGridCharFace{};
	SText* m_pMainCharName{};
	SText* m_pInfoText{};
	SText* m_pCurrentHPText{};
	SText* m_pMaxHPText{};
	SText* m_pCurrentMPText{};
	SText* m_pMaxMPText{};
	SText* m_pCurrentMHPText{};
	SText* m_pMaxMHPText{};
	SPanel* m_pExpHold{};
	SProgressBar* m_pHPBar{};
	SProgressBar* m_pMPBar{};
	SProgressBar* m_pMHPBar{};
	SProgressBar* m_pMHPBarT{};
	int m_nAutoSkillNum{};
	SListBox* m_pChatList{};
	SButton* m_pChatlistSizeUp{};
	SButton* m_pChatType{};
	SPanel* m_pChatSelectPanel{};
	SPanel* m_pChatListPanel{};
	char m_cChatType[32]{};
	char m_cChatSelect[32]{};
	char m_cWhisperName[32]{};
	SListBox* m_pChatListnotice{};
	SPanel* m_pChatPanel{};
	SPanel* m_pChatBack{};
	SListBox* m_pSysMsgList{};
	SButton* m_pChatGeneral{};
	SButton* m_pChatParty{};
	SButton* m_pChatWhisper{};
	SButton* m_pChatGuild{};
	SButton* m_pChatGeneral_C{};
	SButton* m_pChatParty_C{};
	SButton* m_pChatWhisper_C{};
	SButton* m_pChatGuild_C{};
	SText* m_pKingdomText{};
	SButton* m_pKingDomGuild{};
	SButton* m_pKingDomGuild_C{};
	SButton* m_pMiniBtn{};
	SText* m_pPositionText{};
	// FPS and TCP round-trip time shown under the minimap coordinates.
	SText* m_pNetStatsText = nullptr;
	// Toggled by the local /fps chat command; hidden by default.
	bool m_bShowNetStats = false;
	unsigned int m_dwNetStatsTime = 0;
	SPanel* m_pFadePanel{};
	SPanel* m_pAutoSkillPanel{};
	SPanel* m_pAutoSkillPanelChild[10]{};
	SPanel* m_pEditChatPanel{};
	SEditableText* m_pEditChat{};
	SPanel* m_pInputBG2{};
	SPanel* m_pInvenPanel{};
	SPanel* m_pAutoTrade{};
	SGridControl* m_pGridAutoTrade[12]{};
	SPanel* m_pItemMixPanel{};
	SGridControl* m_pGridItemMix[8]{};
	SPanel* m_pItemMixPanel2{};
	SGridControl* m_pGridItemMix2[8]{};
	SPanel* m_pItemMixPanel3{};
	SGridControl* m_pGridItemMix3[6]{};
	SPanel* m_pHellgateStore{};
	SListBox* m_pHellStoreDesc{};
	SPanel* m_pGambleStore{};
	SPanel* m_pItemMixPanel4{};
	SGridControl* m_pGridItemMix4[8]{};
	SPanel* m_pItemMixPanel5{};
	SGridControl* m_pGridItemMix5[7]{};
	SPanel* m_pItemMixPanel6{};
	SGridControl* m_pGridItemMix6[3]{};
	SGridControl* m_pGridMixResult[4]{};
	SPanel* m_pSystemPanel{};
	SPanel* m_pPGTPanel{};
	SPanel* m_pInputGoldPanel{};
	SPanel* m_pCPanel{};
	SPanel* m_pKingDomFlag{};
	SPanel* m_pSkillPanel{};
	SPanel* m_pMsgPanel{};
	SPanel* m_pDropPanel[50]{};
	SListBox* m_pMsgList{};
	SText* m_pMsgText{};
	SButton* m_pQuestBtn{};
	SButton* m_pAutoRunBtn{};
	SButton* m_pInvPageBtn1{};
	SButton* m_pInvPageBtn2{};
	SButton* m_pInvPageBtn3{};
	SButton* m_pInvPageBtn4{};
	SButton* m_pStorePageBtn1{};
	SButton* m_pStorePageBtn2{};
	SButton* m_pStorePageBtn3{};
	TMHuman* m_pAutoTarget{};
	int m_AutoStartPointX{};
	int m_AutoStartPointY{};
	unsigned int m_dwAttackDelay{};
	SButton* m_pCCPotionBtn{};
	SButton* m_pCCFeedBtn{};
	SButton* m_pMGameAutoBtn{};
	SButton* m_pSGameAutoBtn{};
	SButton* m_pSetType{};
	SButton* m_pNativeCCPhysicalBtn{};
	SButton* m_pNativeCCMagicBtn{};
	SText* m_pCCModeHpSte{};
	SText* m_pCCModeMountSte{};
	SPanel* m_pDonateStore{};
	SPanel* m_pDailyRewardInfo{};
	SPanel* m_pGuildInfo{};
	SPanel* m_pNewPopup{};
	int m_AutoPostionUse{};
	int m_AutoHpMp{};
	SButton* m_pHelpBtn{};
	SPanel* m_pHelpPanel{};
	SButton* m_pHelpButton[4]{};
	SListBox* m_pHelpList[4]{};
	int m_nCurrInterfacePanelIndex{};
	SPanel* m_pHelpInterface{};
	SPanel* m_pHelpInterfacePanel[3]{};
	SListBox* m_pHelpInterfaceList[3]{};
	SText* m_pHelpText{};
	SButton* m_pHelpMemo{};
	SButton* m_pHelpSummon{};
	SPanel* m_pQuestPanel{};
	SButton* m_pQuestQuitBtn{};
	SButton* m_pQuestButton[4]{};
	SListBox* m_pQuestList[4]{};
	SListBox* m_pQuestContentList[4]{};
	SButton* m_pQuestMemo{};
	int m_bWriteLog{};
	SPanel* m_pGMsgPanel{};
	SText* m_pGMsgText{};
	SPanel* m_pGMsgListPanel{};
	SPanel* m_pGMsgViewPanel{};
	SPanel* m_pGMsgWritePanel{};
	SListBox* m_pGMsgList{};
	SListBox* m_pGMsgRContext{};
	SListBox* m_pGMsgReplyList{};
	SListBox* m_pGMsgWContext{};
	SEditableText* m_pGMsgEditRelpy{};
	SEditableText* m_pGMsgEditTitle{};
	SText* m_pGMsgTitile{};
	int m_nGMsgContentIndex{};
	int m_nBoardNumber{};
	unsigned short m_usBoardGuild{};
	SButton* m_pBtnBoardModify{};
	SButton* m_pBtnBoardDel{};
	SButton* m_pBtnBoardSaveGM{};
	SButton* m_pBtnSaveReply{};
	SButton* m_pBtnWrite{};
	SPanel* m_pPartyPanel{};
	SButton* m_pPartyBtn{};
	SPanel* m_pMiniMapDir{};
	SPanel* m_pMiniMapPanel{};
	SButton* m_pMiniMapZoomIn{};
	SButton* m_pMiniMapZoomOut{};
	SPanel* m_pMiniMapServerPanel{};
	SText* m_pMiniMapServerText{};
	SPanel* m_pShopPanel{};
	SPanel* m_pCargoPanel{};
	SPanel* m_pCargoPanel1{};
	SPanel* m_pSkillMPanel{};
	SListBox* m_pSkillMDesc{};
	SText* m_pSkillMSec1{};
	SText* m_pSkillMSec2{};
	SText* m_pSkillMSec3{};
	SPanel* m_pTradePanel{};
	SPanel* m_pQuizPanel{};
	SText* m_pQuizCaption{};
	SText* m_pQuizText[4]{};
	unsigned int m_dwQuizStart{};
	SPanel* m_pQuizBG{};
	SMessagePanel* m_pInstanceQuestionPanel = nullptr; // Owned by the scene container.
	instance_question::State m_instanceQuestion{};
	int OnPacketInstanceQuestion(MSG_STANDARD* packet);
	int m_nEntranceTicketSlot = -1;
	STRUCT_ITEM m_stEntranceTicket{};
	quiz_event::State m_quizEvent{};
	// Premium shop opened by a ShopType 4 list (DOCS/protocol/premium-shop.md).
	premium_shop::ClientState m_premiumShop{};
	premium_nell::Window m_premiumNell{};
	std::array<premium_nell::Item, premium_shop::Slots> m_premiumNellItems{};
	premium_shop::PendingPurchase m_premiumNellPending{};
	int m_premiumNellResult = -1;
	SText* m_pQuizQuestion{};
	SButton* m_pQuizButton[4]{};
	SPanel* m_pRPSGamePanel{};
	SButton* m_pRPSGameRock{};
	SButton* m_pRPSGamePaper{};
	SButton* m_pRPSGameScissor{};
	SText* m_pEnchant[4]{};
	SPanel* m_pAffectPanel{};
	SButton* m_pAffect_Btn{};
	SText* m_pAffect[32]{};
	SText* m_pAffectL[32]{};
	SPanel* m_pAffectIcon[32]{};
	SPanel* m_pTargetAffectIcon[32]{};
	SPanel* m_pPartyAffectIcon[13][32]{};
	SText* m_pPartyAffectText{};
	SButton* m_pPartyAutoButton{};
	SText* m_pPartyAutoText{};
	int m_bAutoParty{};
	SText* m_pAffectDesc{};
	SText* m_pAffectDescList[12]{};
	SGridControl* m_pGridSkillBelt{};
	SGridControl* m_pGridSkillBelt2{};
	SGridControl* m_pGridSkillBelt3{};
	SButton* m_pShortSkillTglBtn1{};
	SButton* m_pShortSkillTglBtn2{};
	SText* m_pPGTText{};
	SListBox* m_pPartyList{};
	SGridControl* m_pGridShop{};
	SGridControl* m_pGridSkillMaster{};
	SGridControl* m_pCargoGrid{};
	SGridControl* m_pCargoGridList[3]{};
	SGridControl* m_pGridInv{};
	SGridControl* m_pGridInvList[4]{};
	SGridControl* m_pQuicInvDelete{};
	SGridControl* m_pGridHelm{};
	SGridControl* m_pGridCoat{};
	SGridControl* m_pGridPants{};
	SGridControl* m_pGridGloves{};
	SGridControl* m_pGridBoots{};
	SGridControl* m_pGridRight{};
	SGridControl* m_pGridLeft{};
	SGridControl* m_pGridGuild{};
	SGridControl* m_pGridEvent{};
	SGridControl* m_pGridRing{};
	SGridControl* m_pGridNecklace{};
	SGridControl* m_pGridOrb{};
	SGridControl* m_pGridCabuncle{};
	SGridControl* m_pGridDRing{};
	SGridControl* m_pGridMantua{};
	SGridControl* m_pGridNewSlot1{};
	SGridControl* m_pGridNewSlot2{};
	SGridControl* m_pGridHellStore{};
	MSG_MOVESTOP m_stMoveStop{};
	SButton* m_pBTNCLOSEINVENT{};
	SButton* m_pBTNgoldINVENT{};
	SButton* m_btncloseskill{};
	SButton* m_pSlotGuardaCarga[40]{};
	SButton* m_pSlotSkill[47]{};
	SButton* m_pSlotShop[40]{};
	SButton* m_pSlotInventori[32]{};
	SButton* m_pSlotSkillShop[24]{};
	SButton* m_pSlotComp[33]{};
	SButton* m_pSlotTrade[30]{};
	SGridControl* m_pGridResultItem[35]{};
	SPanel* m_pMixPanel2{};
	SPanel* m_pMixPanel1{};
	SPanel* m_pMixPanel[17]{};
	SPanel* m_pSelectServerPanel{};
	SPanel* m_pDropListPanel{};
	SPanel* m_pPotalPanel11{};
	SListBox* m_ListBoxPanel{};
	SGridControl* m_GridPanel{};

	SPanel* m_GridPanel1{};
	SButton* m_pPanelSend{};
	SButton* m_pbutonShop{};
	SButton* m_pbutonDrop{};
	SButton* m_pPanelDropClose{};
	SText* m_pMixPanelTextDrop[11]{};
	SButton* m_pbutonNewShop[13]{};

	SPanel* m_pItemMixPanel45{};
	SButton* m_pCompPanel[3]{};
	SButton* m_pCompbuton{};
	SButton* m_pCompbuton1{};
	SText* m_pCompvalue{};
	SText* m_pComptext{};
	SText* m_pMixPanelText{};
	SText* m_pMixPanelTextbuton{};
	SPanel* m_pccmode{};
	SText* m_pmsgskill{};


	SPanel* m_pFlagDesc{};
	SText* m_pFlagDescText[3]{};
	SButton* m_pBtnPGTParty{};
	SButton* m_pBtnPGTGuild{};
	SButton* m_pBtnPGTTrade{};
	SButton* m_pBtnPGTChallenge{};
	SButton* m_pBtnPGT1_V_1{};
	SButton* m_pBtnPGT5_V_5{};
	SButton* m_pBtnPGT10_V_10{};
	SButton* m_pBtnPGTAll_V_All{};
	SButton* m_pBtnPGTGuildDrop{};
	SButton* m_pBtnPGTGuildWar{};
	SButton* m_pBtnPGTGuildAlly{};
	SButton* m_pBtnPGTGuildInvite{};
	SButton* m_pBtnPGTGICommon{};
	SButton* m_pBtnPGTGIChief1{};
	SButton* m_pBtnPGTGIChief2{};
	SButton* m_pBtnPGTGIChief3{};
	SButton* m_pBtnGuildOnOff{};
	SButton* m_pBtnMountRun{};
	SPanel* m_pMiniPanel{};
	SControl* m_pMainMenuSelector{};
	SPanel* m_pShortSkillPanel{};
	SButton* m_pShortSkill_Btn{};
	SText* m_pShortSkill_Txt{};
	SText* m_pEventText{};
	SPanel* m_pEventPanel{};
	char m_szEventTextTemp[4][128]{};
	unsigned int m_dwEventStartTime{};
	int m_nCurrEventTextIndex{};
	SReelPanel* m_pReelPanel{};
	SReelPanel* m_pReelPanel2{};
	unsigned char m_cGambleType{};
	unsigned char m_gambleRequestPanel{};
	int m_compositionRequestPanel{};
	SPanel* m_pFireWorkPanel{};
	SButton* m_pFireWorkButton[100]{};
	SButton* m_pFireWorkOKButton{};
	SButton* m_pFireWorkQuitButton{};
	int m_nTotoNum{};
	SPanel* m_pTotoPanel{};
	SButton* m_pTotoSelect_Btn{};
	SButton* m_pTotoBuy_Btn{};
	SButton* m_pTotoQuit_Btn{};
	SText* m_pTotoTime_Txt{};
	SText* m_pTotoTeamA_Txt{};
	SText* m_pTotoTeamB_Txt{};
	SEditableText* m_pTotoScoreA_Edit{};
	SEditableText* m_pTotoScoreB_Edit{};
	SEditableText* m_pTotoNumber_Edit{};
	MSG_BuyToto m_stToto{};
	SPanel* m_pServerPanel{};
	SPanel* m_pChannelPanel[3]{};
	SPanel* m_pChannelPanelCenter[3]{};
	SPanel* m_pChannelPanelBottom[3]{};
	SListBox* m_pServerList{};
	MSG_CNFRemoveServer m_stRemoveServer{};
	int m_nServerMove{};
	SPanel* m_pPotalPanel{};
	SButton* m_pPotalPanelClose{};
	SListBox* m_pPotalList{};
	SText* m_pPotalText{};
	SText* m_pPotalText1{};
	SText* m_pPotalText2{};
	SText* m_pPotalText3{};
	char m_szAutoCaption[128]{};
	char m_szAutoClass[128]{};
	char m_szAutoFolder[128]{};
	char m_szAutoProcess[128]{};
	char m_szAutoFolder2[128]{};
	stCam m_stCamPos[2]{};
	unsigned int m_dwMoveCamTick{};
	TMObject* m_pKhepraPortal{};
	kefra_portal::ClientState m_kefraPortal{};
	TMEffectBillBoard* m_pKhepraPortalEff1{};
	TMEffectBillBoard* m_pKhepraPortalEff2{};
	unsigned int m_dwKhepraDieTime{};
	int m_nKhepraDieFlag{};
	int m_nQuest12MaxMobs{};
	SText* m_pQuestRemainTime{};
	unsigned int m_dwQuestStartTime{};
	int m_nCameraMode{};
	int m_bCantAttk{};
	unsigned int m_dwCantMoveTime{};
	int m_bTeleportMsg{};
	unsigned int m_dwLastSecProcessTime{};
	int m_nGuildMarkCount{};
	void* m_hInternetSession{};
	unsigned int m_dwLastGetGuildmarkTime{};
	int m_bIsDungeon{};
	int m_nMouseRDownX{};
	int m_nMouseRDownY{};
	unsigned int m_dwDeleteURLTime{};
	unsigned int m_dwSkillLastTime[248]{};
	unsigned int m_dwAffectBlinkTime[32]{};
	int m_nIsMP{};
	int m_bShowExp{};
	int m_bSkillBeltSwitch{};
	bool m_bTempCastlewar{};
	// Server weather and the BerialGuard darkness override (BerielAuraPolicy.h).
	beriel_aura::WeatherOverride m_berielAura{};
	SButton* m_pDailyQuestButton{};
	SPanel* m_pGambleStore1{};
	char m_stPass[16]{};
	SGridControl* m_pitemPassGrid{};
	unsigned short m_sShopTarget{};

	//Arena Real
	SPanel* m_pArenaGamePanel{};
	SPanel* m_pArenaGameScorePanel{};

	SText* m_pPvpDamage{};
	SText* m_pPvpAc{};
	SText* m_pPerfuDamage{};
	SText* m_pAbsDamage{};
	SText* m_pPrecision{};
	SText* m_pParryRate{};
	SText* m_pSaveMana{};
	SText* m_pRegenHP{};
	SText* m_pRegenMP{};
	SText* m_pCriticalDamInc{};
	SText* m_pAttackRange{};
	SText* m_pSkillDelayDec{};
	SText* m_pCriticalNew{};
	SText* m_pAtkMagic{};
	SText* m_pBonusEXP{};
	SText* m_pBonusDROP{};
	SText* m_pNickDROP[7]{};


public:
	static RECT m_rectWarning[7];
	static int m_bPK;
	static unsigned short m_usProgress;
	static unsigned int m_dwCargoID;
};

static RECT rectTownInCastle = { 1036, 1700, 1088, 1774 };
static RECT g_rectField[2] = { { 2048, 1792, 2688, 2304 }, { 1920, 1408, 2688, 2048 } };


const static STRUCT_AIRMOVELIST g_pAirMoveList[5] =
{
  { 2112, 2051 },
  { 2372, 2099 },
  { 2220, 1714 },
  { 2365, 2279 },
  { 1826, 1771 }
};
