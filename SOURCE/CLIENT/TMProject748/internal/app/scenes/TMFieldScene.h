#pragma once
#include "../../game/entities/AirMoveMotion.h"
#include "../../application/AttackVisualTiming.h"
#include "../../application/SkillCastPolicy.h"
#include "../../wire/DropListPacket.h"
#include "../../wire/QuotedSalePacket.h"
#include "../../wire/QuotePackets.h"
#include "../../wire/PartyManagerPacket.h"
#include "../../wire/GuildBoardPacket.h"
#include "../../wire/GuildInvitationPacket.h"
#include "../../wire/MessagePanelPacket.h"

#include "Basedef.h"
#include "TMScene.h"
#include "../../wire/QuizEventPacket.h"
#include "../../wire/InstanceQuestionPacket.h"
#include "../../wire/PremiumShopPacket.h"
#include "../../platform/windows/PremiumNellWindow.h"
#include "../../wire/KefraPortalPacket.h"
#include "../../wire/MerchantPricePolicyPacket.h"
#include "../../game/entities/BerielAuraPolicy.h"
#include "../../render/effects/weather/FieldAmbience.h"
#include "../../ui/NativeScoreHud.h"
#include "TMHuman.h"
#include "Structures.h"
#include "../../application/SlotItemConfirmation.h"
#include "../../application/PotionDelayPolicy.h"
#include "../../application/FieldChatSubmitPolicy.h"
#include "../../ui/FieldChatControl.h"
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
namespace skill_target { struct Caster; }
class SButton;
class SPanel;
class SProgressBar;
class SGridControl;
class SEditableText;
class SReelPanel;
class TMEffectMesh;
class TMEffectBillBoard;
class TMEffectBillBoard2;
class TMRain;
class TMSnow;

class TMFieldScene : public TMScene
{
public:
	void InitializeInventoryTrash();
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
	int PickupDestination(TMItem* item);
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
    void StartGambleRequest(unsigned int balance);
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
    SButton* m_helpExtensionButtons[3]{};
    enum class GuildPrompt { None, Expel, Leave, EndAlliance, CancelWar };
    void OpenGuildBoard();
    void CloseGuildBoard();
    void UpdateGuildBoard();
    void UpdateGuildControls();
    bool CancelGuildPrompt();
    void SendGuildBoard(guild_board::Action action, unsigned int offset, const char* target = nullptr);
    int GuildBoardControl(unsigned int id, unsigned int event);
    int OnGuildBoardState(const void* bytes, unsigned int size);
    SPanel* m_guildPanel{};
    SListBox* m_guildRoster{};
    SText* m_guildTitle{};
    SText* m_guildCount{};
    SText* m_guildInfo{};
    SText* m_guildAlly{};
    SText* m_guildWar{};
    SText* m_guildPage{};
    SText* m_guildEmpty{};
    SText* m_guildQuestion{};
    SText* m_guildStatus{};
    GuildPrompt m_guildPrompt{};
    char m_guildPromptName[17]{};
    guild_board::State m_guildState{};
    unsigned int m_guildPending{}, m_guildSentAt{}, m_guildPollDelay{};
    bool m_guildHasState{};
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
	void CloseSkillMaster();
	void SetVisibleSkill();
	void SetVisibleServerWar();
	void SetVisibleRefuseServerWar();
	void SetInVisibleInputCoin();
	SGridControlItem* GetAutoTradePriceItem() const;
	static constexpr unsigned int AutoTradePriceSelectionColor = 0xFFFF00FF;
	void SetGridState();
	void SetEquipGridState(int bDefault);
	void UpdateScoreUI();
	void ProjectHpBars(const STRUCT_SCORE& score);
	void ShowVitalTexts(char* name, const STRUCT_SCORE& score);
	static void ShowNumber(SText* text, int value);
	void UpdateMountHealthUI();
	void RefreshSelectedSkillDamage();
	void UpdateSkillBelt();
	void UpdateMyHuman();
	void SetMyHumanExp(long long unExp, int nFakeExp);
	void IncSkillSel();
	void SetShortSkill(int nIndex, SGridControlItem* pGridItem);
	void SetSkillColor(TMHuman* pAttacker, int skillIndex);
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
	void SendReqBuy(unsigned int dwControlID);
	int GetItemFromGround(unsigned int dwServerTime, bool prioritizePickup = false);
	int GetWeaponDamage();
	void SetWeather(int nWeather);
	void UpdateWeatherEffects();
	void UpdateAmbience(unsigned int now);
	void UpdateBerialAura(unsigned int now);
	int LoadMsgText(SListBox* pListBox, const char* szFileName);
	void StartPotionDelay(STRUCT_ITEM* item, unsigned int now);
	bool CanUseItemAt(unsigned int now) const;
	int CarryUseSlot(const SGridControlItem* item) const;
	void SendUseItem(int carrySlot, int equipSlot, unsigned int now);
	char UsePotion(SGridControlItem* pItem);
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
	void MobStop(WydVECTOR3 vec);
	void UpdateAutoRun();
	void InitializeGroundClickMarker();
	void PlaceGroundClickMarker(float x, float z);
	void UpdateGroundClickMarker(unsigned int now);
	int ZonePresentation();
	void UpdateZoneMusic();
	void UpdateFlashOverlay(unsigned int now);
	void UpdateKefraDeathEffects(unsigned int now);
	void VisibleInputTradeName();
	void VisibleInputGuildName(const TMHuman& target);
	void VisibleInputCharName(SGridControlItem* pItem, int nCellX, int nCellY);
	bool UseItem(SGridControlItem* pItem, int nType, int nItemSIndex, int nCellX, int nCellY);
	bool SendCapsuleItem();
	int OnMsgBoxEvent(unsigned int idwControlID, unsigned int idwEvent, unsigned int dwServerTime);
	int OnKeySkill(char iCharCode, int lParam);
	int OnKeyDash(char iCharCode, int lParam);
	int OnKeyPlus(char iCharCode, int lParam);
	int OnKeyPK(char iCharCode, int lParam);
	int OnKeyName(char iCharCode, int lParam);
	int OnKeyAutoTarget(char iCharCode, int lParam);
	int OnKeyGuildBoard(char iCharCode, int lParam);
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
	int OnPacketMessageChat(MSG_MessageChat* pStd);
	int OnPacketMessageChat_Index(MSG_MessageChat* pStd);
	int OnPacketMessageWhisper(MSG_MessageWhisper* pMsg);
	int OnPacketAction(MSG_STANDARD* pStd);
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
	int OnPacketMerchantPricePolicy(const merchant_price_policy::Packet* packet);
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
	enum class PartyUpdate { Roster, Vitals, Departure, Death };
	void ProjectPartyMember(unsigned id, TMHuman* actor, PartyUpdate update = PartyUpdate::Vitals);
	int OnPacketAddParty(MSG_AddParty* pStd);
	int OnPacketRemoveParty(MSG_RemoveParty* pStd);
	int OnPacketDeposit(MSG_STANDARD* pStd);
	int OnPacketWithdraw(MSG_STANDARD* pStd);
	int OnPacketReqChallange(MSG_STANDARD* pStd);
	unsigned int m_formRevision{};
	int OnPacketSetShortSkill(MSG_FormBarV1* pStd);
	int OnPacketCombineComplete(MSG_STANDARD* pStd);
	int OnPacketCastleState(MSG_STANDARDPARM* pStd);
	int OnPacketStartTime(MSG_STANDARDPARM* pStd);
	int OnPacketRemainCount(MSG_STANDARDPARM* pStd);
	int OnPacketWarInfo(MSG_STANDARDPARM3* pStd);
	int OnPacketGuildDisable(MSG_STANDARDPARM* pStd);
	int OnPacketEnvEffect(MSG_STANDARD* pStd);
	int OnPacketRESULTGAMBLE(MSG_ResultGamble* pStd);
	int OnPacketREQArray(MSG_STANDARD* pStd);
	int OnPacketAttack(MSG_STANDARD* pStd);
	int OnPacketCapsuleInfo(MSG_CAPSULEINFO* pStd);
	int OnPacketDelayQuit(MSG_SysQuit* pStd);
	int Guildmark_Create(stGuildMarkInfo* pMark);
	void RefreshGuildMarkLabel(stGuildMarkInfo& mark, bool visible);
	// Creates textures for guild marks downloaded off the render thread.
	void PumpGuildMarkDownloads();
	int Guildmark_Find_ArrayIndex(int nGuild);
	int Guildmark_Find_EmptyArrayIndex();
	int Guildmark_DeleteIdleGuildmark(unsigned int now);
	void Guildmark_Link(SPanel* pPanel, int nMarkIndex, int nGuildIndex);
	void SysMsgChat(char* str);
	void GetTimeString(char (&text)[128], int seconds, int nativeTime);
	void AirMove_Main(unsigned int dwServerTime);
	bool AirMove_Start(int nIndex);
	enum class AirMoveEndReason { Arrived, Death, ExternalTeleport };
	void AirMove_End(AirMoveEndReason reason = AirMoveEndReason::Arrived);
	int AirMove_ShowUI(bool bShow);

	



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
	// One cast attempt of SkillUse or AutoSkillUse (hunting).
	struct SkillCast
	{
		int skill;
		unsigned int now;
		TMHuman* over;
		WydVECTOR3 pick;
		int spectral;
		bool moving, manual, approach, hunting;
		int cannon;
	};
	bool CastBlocked() const;
	int SelectedCastSkill() const;
	IVector2 CasterCell(bool useMoveStop) const;
	bool HasClearPath(IVector2 from, IVector2 to) const;
	skill_target::Caster SkillCaster() const;
	int SendAreaSkillRequest(const SkillCast& cast);
	void AddConeSkillTargets(const SkillCast& cast, MSG_Attack& attack);
	std::optional<int> AddAreaSkillTargets(const SkillCast& cast, MSG_Attack& attack);
	void AddPartyBuffTargets(const SkillCast& cast, MSG_Attack& attack);
	int SendIllusionMove(int skill, const WydVECTOR3& pick, unsigned int now);
	bool PlaceThornWall(const SkillCast& cast, MSG_Attack& attack) const;
	MSG_Attack DirectSkillAttack(int skill, const TMHuman& target);
	void CommitManualSkillCast(const MSG_Attack& attack, unsigned int now, int spectralForce, bool awaitResult);
	void PreviewSkillCast(const MSG_Attack& attack, unsigned int now, int spectralForce);
	int MoveIntoSkillRange(TMHuman& target, int skill, int range, unsigned int now);
	void AddPartySkillTargets(int targetIndex, const TMHuman& target, MSG_Attack& stAttack);
	// Helpers extracted from TMFieldScene::OnControlEvent.
	std::optional<int> OnCompatFieldControl(unsigned int dwServerTime, unsigned int& idwControlID);
	int OnHellStoreSelect(unsigned int idwControlID);
	int OnGambleButton(unsigned int idwControlID);
	int OnChatEditSubmit(unsigned int dwServerTime, STRUCT_MOB* pMobData);
	void CloseShortcutChatEditor();
	bool FinishDelayedChatSubmit(bool accepted, std::string& pendingDraft);
	int OnMoneyButton();
	int OnPgtPartyButton();
	int OnPgtTradeButton();
	int OnPgtGuildButton();
	int OnPgtGuildCommonButton();
	int OpenNativeServerPanel();
	int OnPgtGuildChiefButton();
	int OnPgtChallengeButton(unsigned int idwControlID);
	void SendApplyBonus(int type, int detail);
	int OnStatusButton(int detail);
	int OnMasteryButton(const STRUCT_MOB* pMobData, int slot);
	int OnPartyListSelect(int cktrans, unsigned int dwServerTime, unsigned int idwEvent);
	int OnTradeMyCheck();
	int OnAutoTradeRun();
	int OnPortalButton();
	// Helpers extracted from TMFieldScene::OnPacketAttack.
	void ShowMissText(const TMHuman* attacker, const TMHuman* target, unsigned int delay);
	void ShowHealText(const MSG_Attack* pAttack, int index, const TMHuman* attacker, const TMHuman* target, unsigned int delay);
	void AddHitNumber(char* text, const attack_visual::HitNumber& number, const MSG_Attack* pAttack, const TMHuman* attacker,
		const TMHuman* target, unsigned int delay, int half, attack_visual::DoubleHitNumbers& timing);
	void ShowCriticalArmor(const TMHuman* target);
	std::optional<int> ApplyTargetedAttackHits(MSG_Attack* pAttack, int targetCount, TMHuman* pAttacker, const TMVector2& vecAttackerPos, int& nClass, unsigned int dwDelay);
	std::optional<int> ApplyGroundAttackHits(MSG_Attack* pAttack, int targetCount, TMHuman* pAttacker, bool bomb, TMVector3& vecStart, TMVector3& vecTarget, unsigned int dwDelay);
	// Helpers extracted from TMFieldScene::OnPacketAttack.
	std::optional<int> DispatchAttackSkillVisuals(MSG_Attack* pAttack, int targetCount, TMHuman* pAttacker, TMHuman* pTarget, float& fHeight);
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
	void PositionCompatNotices();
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
	SGridControl* EquipGrid(int slot) const;
	SGridControl* GridFor(int place, int slot, int& cellX, int& cellY) const;
	SGridControlItem* PickupFrom(int place, int slot);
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
	air_move_motion::Phase m_airMovePhase{air_move_motion::Phase::Idle};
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
	int m_bMountDead{};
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
	char m_cGuildOnOff{};
	unsigned int m_dwStartFlashTime{};
	float m_fFlashTerm{};
	unsigned int m_dwOpID{};
	unsigned int m_pendingChallengeNPC{};
	int m_nCoinMsgType{};
	// Sub-guild prompt (coin mode 8) target, captured when the prompt opens.
	unsigned int m_dwGuildPromptTargetID{};
    unsigned int m_recruitRequest{}, m_recruitFee{};
    unsigned short m_recruitTarget{};
    char m_recruitName[16]{};
    int ReceiveRecruitFee(MSG_STANDARD* packet);
	char m_szGuildPromptTarget[16]{};
	int m_nLastAutoTradePos{};
	int m_nChatListSize{};
	short m_sWhisperIndex{};
	short m_sChatIndex{};
	char m_szLastChatList[5][128]{};
	std::string m_pendingReloDraft{};
	std::string m_pendingWhisperDraft{};
	char m_szWhisperList[5][16]{};
	unsigned int m_dwLastDustTime{};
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
	MSG_QuotedSale m_saleConfirmation{};
	SlotItemConfirmation<STRUCT_ITEM> m_pendingPortalItem{};
	MSG_CAPSULEUSEITEM m_stCapsuleItem{};
	char m_cLastTown{};
	char m_cLastTeleport{};
	char m_cLastRelo{};
	char m_cLastWhisper{};
	MSG_MessageWhisper m_stLastWhisper{};
	char m_szSummoner2[256]{};
	unsigned int m_dwLastDeadTime{};
	bool m_bRespawnPromptOffered = false;
	char m_cResurrect{};
	unsigned int m_dwOldAttackTime{};
	unsigned int m_dwLastManaWarning = 0;
	bool m_bManaWarned = false;
	unsigned int m_dwKeyTime{};
	// FUN_004776c3 hold-to-repeat state for the eight Character '+' buttons.
	native_score_hud::ButtonRepeat m_scoreButtonRepeat{};
	SText* m_pStatusPKText = nullptr;
	SText* m_pStatusAutoRunText = nullptr;
	SText* m_pStatusRunText = nullptr;
	unsigned int m_dwPGTTime{};
	unsigned int m_dwGetItemTime{};
	std::optional<unsigned int> m_lastDropTime{};
	unsigned int m_dwUseItemTime{};
	potion_delay::Timer m_potionDelay{};
	unsigned int m_dwNPCClickTime{};
	unsigned int m_ownerAffectReceivedAt{};
	GuardTimers m_guardTimers{};
	std::uint64_t m_guardTimerSync{};
	chat_submit::FloodHistory m_chatFloodHistory{};
	unsigned int m_dwLastCheckTime{};
	unsigned int m_dwLastSetTargetHuman{};
	MSG_AutoTrade m_stAutoTrade{};
    unsigned short m_ownedShop{};
    unsigned long long m_ownerSerial{}, m_stopSerial{}, m_browseSerial{};
    void SendShopControl(unsigned char action, unsigned short id, unsigned long long serial);
    int ReceiveShopControl(MSG_STANDARD* packet);
    void RefreshShopName(TMHuman* actor);
	IVector2 m_vecMyNext{};
	unsigned int m_dwLastMouseDownTime{};
	int m_nLastTime{};
	unsigned int m_dwStartRankTime{};
	unsigned int m_dwHellStoreID{};
	int m_nHellStoreValue{};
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
    MSG_CAPSULEINFO m_peerSeals[15]{};
    unsigned long long m_tradeSession{}, m_tradeSerial{};
    unsigned int m_peerRevision{};
    unsigned int m_peerTradeGold{};
    unsigned short m_tradePeer{};
    unsigned char m_tradePhase{};
    unsigned char m_challengePrompt[32]{};
    kibita_quote::Confirm m_kibitaDecision{};
    unsigned int m_stoneSerial{}, m_stoneForm{};
    celestial_quote::Decision m_stoneDecision{};
    STRUCT_ITEM m_stoneSource{};
    bool RequestStone(int slot, const STRUCT_ITEM& item);
    int ReceiveStone(MSG_STANDARD* packet);
    void DecideStone(bool accept);
    void SendTradeDecision(unsigned char action, const MSG_Trade& trade);
    void ResetTradeSession();
    int ReceiveTradeState(MSG_STANDARD* packet);
    int ReceiveKibitaQuote(MSG_STANDARD* packet);
    guild_invitation::Prompt m_guildInvitation{};
    unsigned int m_guildInvitationTime{};
    int ReceiveGuildInvitation(MSG_STANDARD* packet);
    void AnswerGuildInvitation(guild_invitation::Action action);
    void AskClearInventory();
	unsigned int m_capsuleHoverId{};
	bool m_capsuleTooltipDirty{};
	int m_nYear{};
	int m_nDays{};
	std::optional<unsigned int> m_dwEventTime{};
	int m_nBet{};
	unsigned int m_dwKhepraID{};
	char m_pLevelQuest[500]{};
	int m_bRankTimeOn{};
	// Instance HUD state is driven by the server packets (0x3A1/0x3B0), not
	// by the terrain's legacy dungeon-coordinate table.  Keep it separate from
	// the shared text controls so every instance can use the same HUD.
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
	SButton* m_PkButton{};
	SText* m_pMoney1{};
	SText* m_pMoney2{};
	SText* m_pMoney3{};
	SText* m_pCHP{};
	SText* m_pCMP{};
	SText* m_pSkBonus{};
	SGridControl* m_pSkillSecGrid[24]{};
	SButton* m_pCC_Btn{};
	SText* m_pMainInfo2_Lv{};
	SText* m_pSkillDam{};
	SText* m_pMainCharName{};
	SText* m_pInfoText{};
	SText* m_pCurrentHPText{};
	SText* m_pMaxHPText{};
	SText* m_pCurrentMPText{};
	SText* m_pMaxMPText{};
	SText* m_pCurrentMHPText{};
	SText* m_pMaxMHPText{};
	SProgressBar* m_pHPBar{};
	SProgressBar* m_pMPBar{};
	SProgressBar* m_pMHPBar{};
	SProgressBar* m_pMHPBarT{};
	int m_nAutoSkillNum{};
	SListBox* m_pChatList{};
	SPanel* m_pChatSelectPanel{};
	char m_cChatType[32]{};
	char m_cChatSelect[32]{};
	char m_cWhisperName[32]{};
	SListBox* m_pChatListnotice{};
	SPanel* m_pChatPanel{};
	SButton* m_pChatGeneral{};
	SButton* m_pChatParty{};
	SButton* m_pChatWhisper{};
	SButton* m_pChatGuild{};
	SButton* m_pChatGeneral_C{};
	SButton* m_pChatParty_C{};
	SButton* m_pChatWhisper_C{};
	SButton* m_pChatGuild_C{};
	SText* m_pPositionText{};
	// FPS and TCP round-trip time shown under the minimap coordinates.
	SText* m_pNetStatsText = nullptr;
	// Toggled by the local /fps chat command; hidden by default.
	bool m_bShowNetStats = false;
	unsigned int m_dwNetStatsTime = 0;
	field_chat::IdleRow m_chatIdleRow{};
	SPanel* m_pFadePanel{};
	SPanel* m_pAutoSkillPanel{};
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
	SListBox* m_pMsgList{};
	SButton* m_pQuestBtn{};
	SButton* m_pAutoRunBtn{};
	TMHuman* m_pAutoTarget{};
	int m_AutoStartPointX{};
	int m_AutoStartPointY{};
	unsigned int m_dwAttackDelay{};
	SButton* m_pCCPotionBtn{};
	SButton* m_pCCFeedBtn{};
	SButton* m_pMGameAutoBtn{};
	SButton* m_pSetType{};
	SText* m_pCCModeHpSte{};
	SText* m_pCCModeMountSte{};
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
	SButton* m_pHelpMemo{};
	SButton* m_pHelpSummon{};
	SPanel* m_pQuestPanel{};
	SButton* m_pQuestButton[4]{};
	SListBox* m_pQuestList[4]{};
	SListBox* m_pQuestContentList[4]{};
	SButton* m_pQuestMemo{};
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
	SPanel* m_pSkillMPanel{};
	SListBox* m_pSkillMDesc{};
	SText* m_pSkillMSec1{};
	SText* m_pSkillMSec2{};
	SText* m_pSkillMSec3{};
	SPanel* m_pTradePanel{};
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
	SText* m_pEnchant[4]{};
	SPanel* m_pAffectIcon[32]{};
	SPanel* m_pTargetAffectIcon[32]{};
	SPanel* m_pPartyAffectIcon[13][32]{};
	int m_bAutoParty{};
	SText* m_pAffectDesc{};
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
	SGridControl* m_pGridInv{};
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
	SGridControl* m_pGridHellStore{};
	MSG_MOVESTOP m_stMoveStop{};
	SPanel* m_pDropListPanel{};

	SPanel* m_pccmode{};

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
	SPanel* m_pMiniPanel{};
	SControl* m_pMainMenuSelector{};
	SReelPanel* m_pReelPanel{};
	SReelPanel* m_pReelPanel2{};
	unsigned char m_cGambleType{};
	unsigned char m_gambleRequestPanel{};
	int m_compositionRequestPanel{};
	SPanel* m_pFireWorkPanel{};
	SButton* m_pFireWorkButton[100]{};
	SPanel* m_pServerPanel{};
	SListBox* m_pServerList{};
	MSG_CNFRemoveServer m_stRemoveServer{};
	int m_nServerMove{};
	SPanel* m_pPotalPanel{};
	SListBox* m_pPotalList{};
	SText* m_pPotalText{};
	SText* m_pPotalText1{};
	SText* m_pPotalText2{};
	SText* m_pPotalText3{};
	TMObject* m_pKhepraPortal{};
	kefra_portal::ClientState m_kefraPortal{};
	merchant_price_policy::ClientRegistry m_merchantPricePolicies{};
	TMEffectBillBoard* m_pKhepraPortalEff1{};
	TMEffectBillBoard* m_pKhepraPortalEff2{};
	unsigned int m_dwKhepraDieTime{};
	int m_nKhepraDieFlag{};
	int m_nCameraMode{};
	int m_bTeleportMsg{};
	int m_bIsDungeon{};
	unsigned int m_dwSkillLastTime[248]{};
	skill_cast::Pending m_pendingCast{};
	unsigned long long CastConnection() const;
	unsigned int m_dwAffectBlinkTime[32]{};
	int m_bShowExp{};
	int m_bSkillBeltSwitch{};
	// Server weather and the BerialGuard darkness override (BerielAuraPolicy.h).
	beriel_aura::WeatherOverride m_berielAura{};
	field_ambience::Clock m_ambience{};
	unsigned short m_sShopTarget{};
    unsigned int m_shopSequence{};
    unsigned int m_shopPending{};
    unsigned int m_shopQuote{};
    unsigned int m_shopPrices[27]{};
    STRUCT_ITEM m_lessonBooks[27]{};
    unsigned int m_lessonGeneration{};
    int LessonSlot(int book) const;
    unsigned int LessonTerms(int book) const;
    unsigned int m_sealSequence{};
    unsigned long long m_sealToken{};
    STRUCT_ITEM m_selectedSeal{};
    void ClearPremiumCatalog();
    void RequestMerchantList(unsigned short merchant);

public:
	static int m_bPK;
	static unsigned short m_usProgress;
	static unsigned int m_dwCargoID;
};

inline constexpr RECT CastleTownBounds = { 1036, 1700, 1088, 1774 };
