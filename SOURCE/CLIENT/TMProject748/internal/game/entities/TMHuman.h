#pragma once

#include "TMObject.h"
#include "Structures.h"
#include "Basedef.h"
#include "Enums.h"
#include "../../application/PendingMoveTarget.h"
#include "../../application/EffectEmissionClock.h"
#include <optional>
#include <mmsystem.h>


struct PickRay;
class SText;
class SPanel;
class SProgressBar;
class TMItem;
class TMScene;
class TMFieldScene;
struct MSG_Attack;
class TMSkillMagicShield;
class TMEffectBillBoard;
class TMEffectBillBoard2;
class TMEffectCharge;
class TMEffectMesh;
class TMEffectMeshRotate;
class TMEffectSkinMesh;
class TMButterFly;
class TMShade;

struct stGuildMarkInfo
{
    SPanel* pGuildMark;
    int nSubGuild;
    int nGuildChannel;
    int nGuild;
    char strMarkFileName[128];
    int nMarkIndex;
    int bHideGuildmark;
    short sGuildIndex;
};


struct stPunchEvent
{
    unsigned int dwTime;
    int nDamage;
    TMVector2 vecFrom;
    short SkillIndex;
};

class TMHuman;
struct stEffectEvent
{
    std::optional<unsigned int> deadline;
    TMVector3 vecTo;
    TMHuman* pTarget;
    short sEffectIndex;
    short sEffectLevel;
    bool critical;
};

class TMHuman : public TMObject
{
public:
    TMHuman(TMScene* pParentScene);
    ~TMHuman();

    int InitObject() final;
    void SetTabLabel(const char* text, unsigned char color);
    int Render() final;
    int FrameMove(unsigned int dwServerTime) final;
    void InitPosition(float fX, float fY, float fZ) final;
    void InitFieldPosition(TMScene& scene, TMVector2 position);
    void ResetPositionRoute(TMVector2 position);
    void ApplyMotionHeight();
    void InitAngle(float fYaw, float fPitch, float fRoll) final;
    void SetAngle(float fYaw, float fPitch, float fRoll) final;
    void SetPosition(float fX, float fY, float fZ) final;
    void RestoreDeviceObjects() final;
    int IsMouseOver() final;
    int OnCharEvent(char iCharCode, int lParam) final;
    int OnPacketEvent(unsigned int dwCode, char* buf) final;
    int OnPacketMove(MSG_Action* pAction);
    int OnPacketChaosCube(MSG_Action* pAction);
    int OnPacketRouteCorrection(MSG_Action* pAction);
    int OnPacketIllusion(MSG_STANDARD* pStd);
    int OnPacketFireWork(MSG_Motion* pStd);
    int OnPacketPremiumFireWork(MSG_PremiumFirework* pFirework);
    int OnPacketRemoveMob(MSG_STANDARD* pStd);
    int OnPacketSendItem(MSG_STANDARD* pStd);
    int OnPacketUpdateEquip(MSG_STANDARD* pStd);
    int OnPacketUpdateAffect(MSG_STANDARD* pStd);
    int OnPacketUpdateScore(MSG_STANDARD* pStd);
    int OnPacketSetHpMp(MSG_SetHpMp* pStd);
    int OnPacketSetHpDam(MSG_STANDARD* pStd);
    int OnPacketMessageChat(MSG_STANDARD* pStd);
    int OnPacketMessageWhisper(MSG_MessageWhisper* pMsg);
    int OnPacketUpdateEtc(MSG_STANDARD* pStd);
    int OnPacketTrade(MSG_Trade* pStd);
    int OnPacketQuitTrade(MSG_STANDARD* pStd);
    int OnPacketCarry(MSG_Carry* pStd);
    int OnPacketCNFCheck(MSG_STANDARD* pStd);
    int OnPacketReqRanking(MSG_STANDARDPARM2* pStd);
    int OnPacketVisualEffect(MSG_STANDARD* pStd);
    int IsMerchant();
    void Init();
    void SetRace(short sIndex);
    void UpdateScore();
    void SetAnimation(ECHAR_MOTION eMotion, int nLoop);
    void SetColorMaterial();
    void AnimationFrame(int nWalkSndIndex);
    void UpdateLabelPosition(bool commonMesh);
    void HideLabel();
    void RenderEffect();
    void FrameMoveEffect(unsigned int dwServerTime);
    void SetFamiliarItem(short itemIndex);
    void FrameMoveEffect_AvatarTrans();
    void FrameMoveEffect_AvatarFoema();
    void FrameMoveEffect_AvatarBMaster();
    void FrameMoveEffect_AvatarHunter();
    void MoveTo(TMVector2 vecPos);
    TMHuman* FindPierceTarget(TMFieldScene& scene, TMHuman& target, bool ordinaryMonsters, unsigned short* neutralTarget);
    int SelectPhysicalRequest(TMFieldScene& scene, TMHuman& target, MSG_Attack& attack, int singleTargetSize,
        bool ordinaryMonsters, unsigned short* neutralTarget);
    bool SendPhysicalAttack(TMFieldScene& scene, TMHuman& target, int motionIndex, int singleTargetSize);
    void MoveAttack(TMHuman* pTarget);
    bool CanOfferIronSpearSecondaryPlayer(TMHuman& target);
    void MoveGet(TMItem* pTarget);
    void Attack(ECHAR_MOTION eMotion, TMVector2 vecTarget, short sSkillIndex);
    void Attack(ECHAR_MOTION eMotion, TMHuman* pTarget, short cSkillIndex);
    void Punched(int nDamage, TMVector2 vecFrom, short sSkillIndex = -1);
    void Fire(TMObject* pTarget, int nSkill);
    void Die();
    void SetWantAngle(float fAngle);
    void SetWeaponType(int nWeaponType);
    void CheckWeapon(short sIndexL, short sIndexR);
    void PlayAttackSound(ECHAR_MOTION eMotion, int nLR);
    void PlayPunchedSound(int nType, int nLR);
    void SetMotion(ECHAR_MOTION eMotion);
    bool GetRoute(IVector2 vecTarget, int nCount, int bStop, bool groundMove = false);
    void ClearSkillApproach();
    void SetGroundMoveTarget(IVector2 target);
    void ClearGroundMoveTarget();
    void UpdateGroundMove(unsigned int now);
    bool HasGroundMoveTarget() const { return m_groundMovePending; }
    void GenerateRouteTable(int nSX, int nSY, char* pRouteBuffer, TMVector2* pRouteTable, int* pMaxRouteIndex);
    int ChangeRouteBuffer(int nSX, int nSY, TMVector2* pRouteTable, int* pMaxRouteIndex);
    void SetHandEffect(int nHandEffect);
    void CheckAffect();
    void SetChatMessage(const char* szString);
    void SetPacketMOBItem(STRUCT_MOB* pMobData);
    void SetPacketEquipItem(unsigned short* sEquip);
    void SetColorItem(char* sEquip2);
    void SetInMiniMap(unsigned int dwCol);
    void SetSpeed();
    void UpdateGuildName();
    void GetLegType();
    void DelayDelete();
    void SetCharHeight(unsigned int con);
    int StartKhepraDieEffect();
    void SetAvatar(char cAvatar);
    void UpdateMount();
    float GetMyHeight();
    int Is2stClass() const;
    int IAmkhepra() const;

    void SetMantua(int nTexture);
    // Rebuilds only the cape mesh from the current cape state and the costume
    // selected by the last InitObject (citizenship metadata refresh).
    void RefreshMantua();
    int SetCitizenMantle(int BaseSkin);
    int MAutoAttack(TMHuman* pTarget, int mode);
    void SetMountCostume(unsigned int index);
    // Imported KR mounts use full item IDs that cannot be represented by the
    // legacy one-byte costume selector; true means the ID was fully handled.
    bool SetImportedMountCostume(unsigned int itemIndex);
    bool IsHiddenFromObserver() const;

private:
	friend class CFrame;
	friend class TMSkinMesh;
    void LabelPosition(bool commonMesh);
    bool ProjectLabel(int& x, int& y) const;
    void ShowLabel(TMFieldScene& scene, bool commonMesh, int x, int y);
    void PlaceBars(bool commonMesh, float centerX, float y);
    void ShowBars(const TMFieldScene& scene, const TMHuman& owner, bool commonMesh);
    void ShowTitle(bool visible);
    void HideNameplate(bool hideShopSign);
    bool IsPicked(const PickRay& ray) const;
    void FinishLabelVisibility(TMFieldScene& scene, bool targetMob);
	bool UsesAirMoveMountVisual() const;
	float MountVisualScale() const;
	void ApplyMountScale();
	void ClearMountFlames();
	void UpdateMountFlame(int index, const TMVector3& position);
	TMEffectBillBoard* m_mountFlames[7]{};

	// Helpers extracted from TMHuman::FrameMoveEffect.
	void UpdateHiddenEffects();
	void PlayEffectEvent(unsigned int dwServerTime, TMFieldScene* pScene);
	// Helpers extracted from TMHuman::AnimationFrame.
	void PlayWalkFrame(int& nWalkSndIndex);
	void PlayNonAttackFrame();
	void PlayAttackFrame();
	// Helpers extracted from TMHuman::FrameMove.
	void UpdateEarthQuake(unsigned int dwServerTime, TMScene* pScene);
	std::optional<int> UpdateMoveTargetsOnArrival(unsigned int dwServerTime, int nRouteIndex, TMScene* pScene);
	void UpdateShadeVisibility(unsigned int& dwServerTime, int& nWalkSndIndex);
    void ClearMouseOver();
	void FrameMoveSkinMesh(unsigned int& dwServerTime, int& nWalkSndIndex);
	void RestoreBodySkin(int nCos);
	// Helpers extracted from TMHuman::InitObject.
	void SetLegacyMount(int item, int grade);
	void SetMountHealthBar(int item, int hp);
	void InitSkinLookInfo();
	void InitEyeFireEffects();
	void InitShadeEffects(TMVector2 position);
	// Creates m_pMantua when the cape state and costume selector allow a cape.
	void CreateMantua(int nCos);
    int SetHumanCostume();
    void RenderEffect_RudolphCostume(unsigned int dwServerTime);
    void RenderEffect_Khepra(unsigned int dwServerTime);
    void RenderEffect_LegendBerielKeeper(unsigned int dwServerTime);
    void RenderEffect_LegendBeriel(unsigned int dwServerTime);
    void RenderEffect_Pig_Wolf(unsigned int dwServerTime, effect_emission::Clock& emissionClock);
    void RenderEffect_DungeonBear(unsigned int dwServerTime);
    void RenderEffect_Hydra(unsigned int dwServerTime);
    void RenderEffect_DarkNightZombieTroll(unsigned int dwServerTime);
    void RenderEffect_DarkElf(unsigned int dwServerTime);
    void RenderEffect_Minotauros(unsigned int dwServerTime);
    void RenderEffect_EmeraldDragon(unsigned int dwServerTime);
    void RenderEffect_BoneDragon(unsigned int dwServerTime, unsigned int& lastEffectTime);
    bool DustDue(unsigned int dwServerTime, unsigned int interval);
    void RenderEffect_Golem(unsigned int dwServerTime);
    void RenderEffect_Skull();

public:
    int m_nWeaponTypeL;
    int m_nWeaponTypeR;
    char m_szName[16];
    char m_szNickName[26];
    unsigned char m_tabColor;
    short m_nCurrentKill;
    unsigned short m_nTotalKill;
    unsigned char m_ucChaosLevel;
    void UpdateNameColor748();
    TMSkinMesh* m_pMount;
    short m_sMountIndex;
    // True while the mount look comes from an imported KR visual or a
    // costume mount; selects the KR rider offsets in MountRiderOffset.h.
    bool m_bImportedMountVisual = false;
    LOOK_INFO m_stMountLook;
    SANC_INFO m_stMountSanc;
    SANC_INFO m_stOldMountSanc{};
    HUMAN_LOOKINFO m_stLookInfo;
    SANC_INFO m_stSancInfo;
    SANC_INFO m_stColorInfo;
    SANC_INFO m_stOldSancInfo{};
    SANC_INFO m_stOldColorInfo{};
    unsigned int m_dwDelayDel;
    unsigned int m_BigHp;
    unsigned int m_MaxBigHp;
    unsigned int m_usHP;
    // UpdateScore and the vitals sync read the MP pool before any packet.
    unsigned int m_BigMp = 0;
    unsigned int m_MaxBigMp = 0;
    float m_fMaxSpeed;
    float m_fMoveToAngle;
    float m_fWantHeight;
    bool m_waitingForGround{};
    float m_fWantAngle;
    float m_fProgressRate;
    int m_bSelected;
    int m_bMouseOver;
    int m_bSliding;
    int m_bMoveing;
    char m_cClone;
    char m_cDie;
    bool m_bRevivalShadePending{};
    int m_nCrystalCrackStage{};
    char m_cOnlyMove;
    char m_cLastMoveStop;
    bool m_bParty;
    char m_cSummons;
    int m_nClass;
    short m_sHeadIndex;
    short m_sHelmIndex;
    int m_nWillDie;
    int m_nLegType;
    int m_nWeaponTypeIndex;
    char m_cRouteBuffer[48];
    TMVector2 m_vecRouteBuffer[48];
    int m_nMaxRouteIndex;
    int m_nLastRouteIndex;
    SText* m_pNameLabel;
    SText* m_pKillLabel;
    SPanel* m_pAutoTradePanel;
    SText* m_pAutoTradeDesc;
    SText* m_pNickNameLabel;
    SText* m_pChatMsg;
    SPanel* m_pInMiniMap;
    SProgressBar* m_pProgressBar;
    SProgressBar* m_pProgressBar1;
    SProgressBar* m_pMountHPBar;
    SProgressBar* m_pTitleProgressBar;
    SText* m_pTitleNameLabel;
    STRUCT_SCORE m_stScore;
    TMVector3 m_vecOldFire;
    TMVector2 m_vecMoveToPos;
    IVector2 m_vecStartPos;
    IVector2 m_vecTargetPos;
    IVector2 m_vecReportedMoveTarget{-1, -1};
    IVector2 m_LastSendTargetPos;
    TMVector2 m_vecFromPos;
    TMVector2 m_vecDPosition;
    TMVector2 m_vecAttTargetPos;
    TMVector2 m_vecFireTargetPos;
    stPunchEvent m_stPunchEvent;
    stEffectEvent m_stEffectEvent;
    TMSkillMagicShield* m_pEleStream;
    TMSkillMagicShield* m_pEleStream2;
    TMSkillMagicShield* m_pRescue;
    TMSkillMagicShield* m_pMagicShield;
    TMSkillMagicShield* m_pCancelation;
    TMEffectBillBoard* m_pLightenStorm[2];
    TMShade* m_pShade;
    TMEffectBillBoard2* m_pAurora;
    TMEffectBillBoard2* m_pSkillAmp;
    TMEffectBillBoard2* m_pShadow;
    TMEffectBillBoard* m_pHuntersVision;
    TMEffectBillBoard* m_pOverExp;
    TMEffectBillBoard* m_pBraveOverExp;
    TMEffectBillBoard2* m_pbomb;
    TMEffectCharge* m_pLifeDrain;
    TMEffectMesh* m_pCriticalArmor;
    TMEffectMeshRotate* m_pSoul[2];
    TMEffectSkinMesh* m_pProtector;
    TMEffectSkinMesh* m_pFamiliar;
    TMEffectBillBoard* m_pEyeFire[7];
    TMEffectBillBoard* m_pEyeFire2[7];
    TMEffectMeshRotate* m_pRotateBone[7];
    TMButterFly* m_pFly[4];
    TMEffectMesh* m_pImmunity[5];
    unsigned int m_dwEdgeColor;
    int m_nLoop;
    unsigned int m_dwOldMovePacketTime;
    PendingMoveTarget m_pendingMoveTarget;
    IVector2 m_groundMoveTarget{};
    bool m_groundMovePending{};
    bool m_groundMoveRetarget{};
    effect_emission::Clock m_manaEmission, m_avatarEmission, m_attackEmission, m_monsterEmission, m_animationEmission;
    unsigned int m_dwMoveToTime;
    unsigned int m_dwStartMoveTime;
    unsigned int m_dwDeadTime;
    unsigned int m_dwStartAnimationTime;
    unsigned int m_dwWaterTime;
    unsigned int m_dwStartChatMsgTime;
    unsigned int m_dwLastMagicShield;
    unsigned int m_dwLastCancelTime;
    unsigned int m_dwLastLighten = 0;
    unsigned int m_dwChatDelayTime;
    unsigned int m_dwLastDummyTime;
    unsigned int m_dwLastWaste;
    unsigned int m_dwLastDFire;
    unsigned int m_dwLastHaste;
    unsigned int m_dwLastDustTime;
    unsigned int m_dwFootMastTime;
    unsigned int m_dwDodgeTime;
    unsigned int m_dwEarthQuakeTime;
    unsigned int m_dwGolemDustTime;
    unsigned int m_dwLiquidTime;
    unsigned int m_dwElimental;
    unsigned int m_dwPunishedTime;
    unsigned short m_wAttackerID;
    unsigned short m_usTargetID[13];
    short m_sLeftIndex;
    short m_sRightIndex;
    int m_bSwordShadow[2];
    float m_fSowrdLength[2];
    unsigned short m_usGuild;
    short m_sGuildLevel;
    unsigned short m_usAffect[32];
    STRUCT_AFFECT m_stAffect[32];
    char m_TradeDesc[24];
    ECHAR_MOTION m_SendeMotion;
    unsigned int m_emoteRequestedAt{};
    ECHAR_MOTION m_eMotion;
    ECHAR_MOTION m_eMotionBuffer[4];
    int m_nMotionIndex;
    int m_nMotionCount;
    int m_nSkillIndex;
    int m_bSkill;
    int m_bDoubleAttack;
    TMHuman* m_pMoveTargetHuman;
    unsigned int m_moveSkillTargetID{};
    int m_moveSkillIndex{};
    int m_nDoubleCount;
    char m_cSameHeight;
    int m_nHandEffect;
    char m_cPoison;
    char m_cHaste;
    char m_cAssert;
    char m_cFreeze;
    char m_cPunish;
    char m_cSlowSlash;
    char m_cSpeedUp;
    char m_cSpeedDown;
    char m_cShield;
    char m_cAurora;
    char m_cWeapon;
    char m_cCancel;
    char m_cSKillAmp;
    char m_cLighten;
    char m_cWaste;
    char m_cProtector;
    char m_cShadow;
    char m_cDodge;
    char m_cEnchant;
    char m_cHuntersVision;
    char m_cOverExp;
    // CheckAffect owns these flags, but the local actor reads them before its
    // first affect update.
    char m_bShield2 = 0;
    char m_cCantMove = 0;
    char m_cCantAttk = 0;
    int m_bSkillBlack;
    char m_DilpunchJewel;
    char m_JewelGlasses;
    char m_cImmunity;
    char m_cManaControl;
    char m_cArmorClass;
    char m_cHide;
    char m_cCoinArmor;
    char m_cElimental;
    char m_cCriticalArmor;
    char m_cSoul;
    char m_cAvatar;
    char m_cMount;
    char m_cLastMount;
    int m_nMountSkinMeshType;
    float m_fMountScale;
    char m_cLegend;
    char m_cDamageRate;
    TMSkinMesh* m_pMantua;
    short m_sMantuaIndex;
    char m_cMantua;
    unsigned short m_wMantuaSkin;
    char m_ucMantuaSanc;
    char m_ucMantuaLegend;
    short m_sCostume;
    short m_sFamiliar;
    short m_sFamCount;
    char m_cHasShield;
    short m_sAttackLR;
    short m_sPunchLR;
    short m_sDelayDel;
    short m_citizen = 0;
    // Costume selector of the last InitObject; RestoreDeviceObjects and
    // RefreshMantua rebuild the cape with it.
    int m_nCapeCostume = 0;

    static TMVector2 m_vecPickSize[100];
    static DWORD m_dwNameColor[9];

    TMScene* m_pParentScene;
    unsigned int m_dwLastPlayPunchedTime;
    unsigned int m_dwAttackEffectTime{};
    float m_fTargetHeight = 0.5f;
    bool m_bPunchEffect;
    unsigned int m_dwPunchEffectTime;
    unsigned int m_nAttackDestID;
    unsigned int m_dwAvatarEffTime;
    int m_bStartAvatarEffect;
    char m_c8thSkill;
    stGuildMarkInfo m_stGuildMark{};
    int m_bIgnoreHeight;
    TMVector2 m_vecAirMove;
    // Server time of the last portal; zero means no C.C. pause.
    unsigned int _dwAttackDelay = 0;
    int m_bCritical;

   
};




bool _locationCheck(TMVector2 vec2, int mapX, int mapY);
