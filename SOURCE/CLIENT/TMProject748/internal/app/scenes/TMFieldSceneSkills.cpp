#include "pch.h"
#include "../../application/FieldPresentation.h"
#include "TMFieldScene.h"
#include "PartySkillTargets.h"
#include "FieldActionPolicy.h"
#include "DirShow.h"
#include "SGrid.h"
#include "SControlContainer.h"
#include "MapRegion.h"
#include "TMGlobal.h"
#include "../../application/CCModePolicy.h"
#include "../../application/CannonTargeting.h"
#include "TMGround.h"
#include "TMUtil.h"
#include "TMItem.h"
#include "ItemEffect.h"
#include "TMSkillHolyTouch.h"
#include "TMSkillTownPortal.h"
#include "TMSkillMagicArrow.h"
#include "TMSkillJudgement.h"
#include "TMSkillPoison.h"
#include "TMSkillMeteorStorm.h"
#include "TMSkillThunderBolt.h"
#include "TMSkillSlowSlash.h"
#include "TMSkillMagicShield.h"
#include "TMSkillFreezeBlade.h"
#include "TMEffectMesh.h"
#include "TMEffectBillBoard.h"
#include "TMEffectBillBoard2.h"
#include "TMEffectSkinMesh.h"
#include "TMEffectStart.h"
#include "TMEffectSWSwing.h"
#include "TMEffectSpark.h"
#include "TMEffectParticle.h"
#include "TMShade.h"
#include "TMArrow.h"
#include "TMSkillHeavenDust.h"
#include "TMSkillFlash.h"
#include "TMEffectCharge.h"
#include "TMSkillExplosion2.h"
#include "TMCannon.h"
#include "TMSkinMesh.h"
#include "../../application/SkillCooldownPolicy.h"
#include "../../application/SkillDamagePreview.h"
#include "../../application/FieldInteractionPolicy.h"
#include "../../application/SkillRequestPolicy.h"
#include "../../application/SkillTargetRules.h"
#include "../../wire/SkillAttackRequest.h"
#include "ClientDiagnostics.h"
#include "TMHuman.h"
#include "TMObjectContainer.h"

#include <algorithm>
#include <limits>

namespace
{
constexpr int kRetryApproachCast = -1;

bool HasSelectableSkillIdentity(const TMHuman* actor)
{
	// Validate before narrowing to the attack target WORD. Dead actors can
	// still have a valid identity for resurrection.
	return actor && !actor->m_cDeleted && !actor->m_sDelayDel && !actor->m_dwDelayDel &&
		actor->m_dwID > 0 && actor->m_dwID <= (std::numeric_limits<unsigned short>::max)();
}

bool UsesReportedMonsterPosition(const TMHuman& target, const STRUCT_SPELL& skill)
{
	return skill.TargetType == 1 && skill.Aggressive && skill.Range > 0 &&
		field_action::IsNonPlayerTarget(target.m_dwID, target.m_bParty != 0, target.m_cSummons != 0) &&
		(target.m_nClass != 56 || target.m_stLookInfo.FaceMesh);
}

IVector2 SkillTargetCell(const TMHuman& target, bool useReportedPosition)
{
	const auto reported = target.m_vecReportedMoveTarget;
	if (useReportedPosition && reported.x >= 0 && reported.y >= 0)
		return reported;
	return {static_cast<int>(target.m_vecPosition.x), static_cast<int>(target.m_vecPosition.y)};
}

// Kefra in its large form takes hits from any side.
bool IsLargeKefra(const TMHuman& human)
{
	return human.m_nClass == 56 && !human.m_stLookInfo.FaceMesh;
}

bool IsUnseenShadow(const TMHuman& target, const TMHuman& caster)
{
	return target.m_cShadow == 1 && target.m_nClass == 66 && !caster.m_JewelGlasses;
}

// Cape guards accept attacks only from another cape.
bool IsGuardOfOwnCape(const TMHuman& target, const TMHuman& caster)
{
	return (target.m_stScore.Merchant & 0xF) == 15 &&
		(!caster.m_cMantua || caster.m_cMantua > 0 && target.m_cMantua == caster.m_cMantua);
}

bool IsInSkillFreeRoom(const TMHuman& human)
{
	const int x = static_cast<int>(human.m_vecPosition.x), y = static_cast<int>(human.m_vecPosition.y);
	return x >= 2362 && x <= 2370 && y >= 3927 && y <= 3935;
}

int HasSpectralForce()
{
	return g_pObjectManager->m_stMobData.LearnedSkill[0] & 0x20000000 ? 1 : 0;
}

bool CarriesSkillWeapon(int skill)
{
	return skill_request::SkillWeaponAllowed(skill, BASE_GetItemAbility(&g_pObjectManager->m_stMobData.Equip[6], 21));
}

skill_target::Actor SkillActor(TMHuman& human)
{
	return {human.m_dwID > 0 && human.m_dwID < 1000, human.m_bParty == 1, human.m_cSummons == 1,
		human.IsInPKZone() == 1, human.IsInTown() == 1, human.m_usGuild, human.m_cMantua};
}

bool IsAreaCandidate(const skill_target::Caster& caster, TMHuman& human)
{
	return HasSelectableSkillIdentity(&human) && human.m_cDie != 1 &&
		(human.m_dwID < 1000 || human.m_cSummons || !human.IsMerchant()) && caster.MayHitInArea(SkillActor(human));
}
}

void TMFieldScene::InitializeCompatSkillBelts()
{
	if (!m_pControlContainer)
		return;

	for (int i = 0; i < 24; ++i)
		m_pSkillSecGrid[i] = static_cast<SGridControl*>(
			m_pControlContainer->FindControl(TMG_SKILL_SEC1_1 + i));

	// FieldScene2.bin serializes the three native 7.48 belt grids (571, 573 and
	// 586).  Ghidra FUN_00435b13 binds these exact controls, so never allocate
	// modern 655xx overlays that intercept field clicks and corrupt ownership.
	m_pGridSkillBelt = static_cast<SGridControl*>(m_pControlContainer->FindControl(TMG_SKILL_BELT));
	m_pGridSkillBelt2 = static_cast<SGridControl*>(m_pControlContainer->FindControl(TMG_SKILL_BELT2));
	m_pGridSkillBelt3 = static_cast<SGridControl*>(m_pControlContainer->FindControl(TMG_SKILL_BELT3));
	// FUN_00435b13 stores control 575 as the native auto-skill selection bar.
	m_pAutoSkillPanel = static_cast<SPanel*>(m_pControlContainer->FindControl(TMP_SKILL_SEL));
	SetAutoSkillNum(m_nAutoSkillNum);
	SetAutoTarget(true);
	// FUN_00435b13 also owns the page selectors 587/588. Binding their native
	// instances keeps keyboard Z and mouse clicks on the same 7.48 state path.
	m_pShortSkillTglBtn1 = static_cast<SButton*>(m_pControlContainer->FindControl(TMB_SHORTSKILL_TGL1));
	m_pShortSkillTglBtn2 = static_cast<SButton*>(m_pControlContainer->FindControl(TMB_SHORTSKILL_TGL2));
	// FUN_00435b13 assigns grid type 5 only to the shortcut belts 573/586. Grid
	// 571 lists learned special skills: as a belt, a click selected a shortcut
	// slot instead of picking the skill up, so Sephira skills could not be placed.
	if (m_pGridSkillBelt2)
		m_pGridSkillBelt2->m_eGridType = TMEGRIDTYPE::GRID_SKILLB;
	if (m_pGridSkillBelt3)
		m_pGridSkillBelt3->m_eGridType = TMEGRIDTYPE::GRID_SKILLB;
	// The resource starts with both overlapping pages visible. The full scene
	// hides page two later, but compatibility returns before that initializer.
	// Only the selected page may draw or update the shared hover description.
	if (m_pGridSkillBelt2)
		m_pGridSkillBelt2->SetVisible(!m_bSkillBeltSwitch);
	if (m_pGridSkillBelt3)
		m_pGridSkillBelt3->SetVisible(m_bSkillBeltSwitch != 0);
	if (m_pShortSkillTglBtn1)
		m_pShortSkillTglBtn1->SetSelected(!m_bSkillBeltSwitch);
	if (m_pShortSkillTglBtn2)
		m_pShortSkillTglBtn2->SetSelected(m_bSkillBeltSwitch != 0);

	WYD748_DiagnosticsLog("compat native skill grids bound learned=%p belt2=%p belt3=%p\r\n",
		m_pGridSkillBelt, m_pGridSkillBelt2, m_pGridSkillBelt3);
}

int TMFieldScene::GetSkillDelay(int skillIndex) const
{
	if (skillIndex < 0 || skillIndex >= 248)
		return 1;
	return skill_cooldown::DelaySeconds(skill_damage_preview::CooldownSeconds(skillIndex, g_pSpell[skillIndex].Delay));
}

bool TMFieldScene::IsSkillCoolingDown(int skillIndex, unsigned int now) const
{
	if (skillIndex < 0 || skillIndex >= 248)
		return true;
	if (m_pendingCast.serial && m_pendingCast.skill == skillIndex && m_pendingCast.Active(now, CastConnection()))
		return true;
	return skill_cooldown::Active(now, m_dwSkillLastTime[skillIndex], GetSkillDelay(skillIndex));
}

void TMFieldScene::UpdateSkillCooldownUI(unsigned int now)
{
	if (m_pendingCast.target && (!m_pendingCast.Active(now, CastConnection()) || !m_pMyHuman || m_pMyHuman->m_cDie))
		m_pendingCast = {};
	if (!g_pObjectManager)
		return;
	for (int slot = 0; slot < 20; ++slot)
	{
		auto grid = slot < 10 ? m_pGridSkillBelt2 : m_pGridSkillBelt3;
		SGridControlItem* item = nullptr;
		// GetItem(x, y) changes hover state; a timer tick must not change selection.
		if (grid)
			for (int i = 0; i < grid->m_nNumItem; ++i)
				if (grid->m_pItemList[i] && grid->m_pItemList[i]->PtAtItem(slot % 10, 0))
				{
					item = grid->m_pItemList[i];
					break;
				}
		if (!item)
			continue;
		item->m_fTimer = 1.0f;
		int skill = static_cast<unsigned char>(g_pObjectManager->m_cShortSkill[slot]);
		if (skill >= 105)
			skill += 95;
		if (skill >= 248 || !item->m_pItem)
			continue;
		const int icon = skill < 200 ? skill + 5000 : skill + 5200;
		if (item->m_pItem->sIndex == icon)
			item->m_fTimer = skill_cooldown::Progress(now, m_dwSkillLastTime[skill], GetSkillDelay(skill));
	}
}

// Portals, the Alt key, hiding and a stun stop every cast.
bool TMFieldScene::CastBlocked() const
{
	return m_pPotalPanel && m_pPotalPanel->m_bVisible == 1 || g_pEventTranslator->m_bAlt == 1 ||
		m_pMyHuman->m_cHide == 1 || m_pMyHuman->m_cCantAttk;
}

// The skill of the selected belt slot, or -1 when it names no castable skill.
int TMFieldScene::SelectedCastSkill() const
{
	// A05-02: an empty belt slot (raw 255) must not wrap to skill 94, and a
	// selection outside the 20 belt slots names no skill.
	const int slot = g_pObjectManager->m_cSelectShortSkill;
	if (!field_action::ValidShortSkillSlot(slot))
		return -1;
	const int skill = field_action::ResolveShortSkill(static_cast<unsigned char>(g_pObjectManager->m_cShortSkill[slot]));
	return skill >= 0 && IsValidClassSkill(skill) ? skill : -1;
}

IVector2 TMFieldScene::CasterCell(bool useMoveStop) const
{
	if (useMoveStop && m_stMoveStop.NextX)
		return {m_stMoveStop.NextX, m_stMoveStop.NextY};
	return {static_cast<int>(m_pMyHuman->m_vecPosition.x), static_cast<int>(m_pMyHuman->m_vecPosition.y)};
}

bool TMFieldScene::HasClearPath(IVector2 from, IVector2 to) const
{
	int x = to.x, y = to.y;
	BASE_GetHitPosition(from.x, from.y, &x, &y, (char*)m_HeightMapData, 8);
	return x == to.x && y == to.y;
}

skill_target::Caster TMFieldScene::SkillCaster() const
{
	return {m_bPK != 0, m_pMyHuman->IsInPKZone() == 1, m_pMyHuman->IsInTown() == 1, m_pMyHuman->m_usGuild,
		g_pObjectManager->m_usAllyGuild, g_pObjectManager->m_usWarGuild, m_pMyHuman->m_cMantua};
}

int TMFieldScene::SkillUse(int nX, int nY, WydVECTOR3 vec, unsigned int dwServerTime, int bMoving, TMHuman* pTarget, skill_request::Invocation invocation)
{
	if (CastBlocked())
		return 0;
	m_pTargetItem = 0;
	if (m_pMyHuman->m_bSkillBlack == 1)
		return 0;

	TMHuman* pOver = pTarget ? pTarget : m_pMouseOverHuman;
	if (!HasSelectableSkillIdentity(pOver))
	{
		if (pTarget)
			return 0;
		pOver = nullptr;
	}
	const bool manual = invocation != skill_request::Invocation::Automatic;
	const bool afterApproach = invocation == skill_request::Invocation::Approach;
	const auto pickupOrStop = [&] { return manual && !pTarget ? GetItemFromGround(dwServerTime) : 0; };

	if (pOver && IsUnseenShadow(*pOver, *m_pMyHuman))
		return 0;

	m_pTargetHuman = nullptr;

	const int skill = SelectedCastSkill();
	if (skill < 0 || !CarriesSkillWeapon(skill))
		return 0;
	const auto& spell = g_pSpell[skill];
	SkillCast cast{skill, dwServerTime, pOver, vec, HasSpectralForce(), bMoving == 1, manual, afterApproach, false, -1};

	switch (skill)
	{
	case skill_request::BackpackSkill:
		// Backpack opens Cargo locally from anywhere; the server accepts Cargo
		// moves for a Huntress who learned it, with no banker ID.
		if (m_pCargoPanel && !m_pCargoPanel->IsVisible())
		{
			TMFieldScene::m_dwCargoID = 0;
			SetVisibleCargo(1);
		}
		return 1;
	case 99:
		return 0;
	case skill_request::BargainSkill:
		return 0; // Use the selected skill on a Carry item.
	case 97:
		for (int id = 15001; id <= 15100 && cast.cannon < 0; ++id)
		{
			const auto* cannon = static_cast<TMCannon*>(g_pObjectManager->GetItemByID(id));
			if (cannon && cannon->m_stItem.sIndex == 746 &&
				m_pMyHuman->m_vecPosition.x == cannon->m_vecBasePosition.x &&
				m_pMyHuman->m_vecPosition.y == cannon->m_vecBasePosition.y)
				cast.cannon = id;
		}
		if (cast.cannon < 0)
			// Conjure Cannon is a skill request, not a pickup fallback. The
			// server requires a cannon on the player's exact tile as well.
			return 1;
		break;
	}

	if (m_stAutoTrade.TargetID == m_pMyHuman->m_dwID || spell.Passive == 1)
		return pickupOrStop();
	if (pOver && spell.Aggressive == 1 && SkillCaster().IgnoresOnClick(SkillActor(*pOver)))
		return pickupOrStop();
	if (IsSkillCoolingDown(skill, dwServerTime) || IsInSkillFreeRoom(*m_pMyHuman))
		return 0;

	// A03-04: wrap-safe "now > last attack + 1000".
	if (field_time::After(dwServerTime, m_dwOldAttackTime, 1000) &&
		skill_request::CanCastAtMotion(m_pMyHuman->m_eMotion) &&
		skill_request::UsesAreaRequest(spell.TargetType))
		return SendAreaSkillRequest(cast);

	// WYD-Go: Samaritan is a self buff; it ignores the selected player or
	// monster, as the server does.
	if (spell.TargetType == 2 && !pOver || skill_request::IsSelfOnlySkill(skill))
	{
		pOver = cast.over = m_pMyHuman;
		pOver->m_bMouseOver = 1;
	}
	if (!pOver || (pOver->m_bMouseOver != 1 && !pTarget) ||
		!skill_request::CanCastAtMotion(m_pMyHuman->m_eMotion))
	{
		if (manual)
			m_pMouseOverHuman = nullptr;
		return pickupOrStop();
	}

	if (SkillManaCost(static_cast<unsigned char>(skill)) > static_cast<long long>(g_pObjectManager->m_stMobData.CurrentScore.CurMP))
	{
		ReportInsufficientMana(dwServerTime);
		return 1;
	}

	const auto caster = SkillCaster();
	const auto target = SkillActor(*pOver);
	if (target.inPkZone && !caster.inPkZone || !caster.MaySelect(target, spell.Aggressive == 1))
		return 1;
	if (field_action::IsNonPlayerTarget(pOver->m_dwID, target.party, target.summon) && pOver->IsMerchant()
		|| pOver->m_TradeDesc[0]
		|| field_time::NotAfter(dwServerTime, m_dwOldAttackTime, 1000))
		return pickupOrStop();
	if (spell.Aggressive == 1 && IsGuardOfOwnCape(*pOver, *m_pMyHuman))
		return 1;

	const bool targetedMonsterCast = manual && UsesReportedMonsterPosition(*pOver, spell);
	const auto targetCell = SkillTargetCell(*pOver, targetedMonsterCast);
	const auto start = CasterCell(!afterApproach);
	const int reach = skill_cast::Range(spell.Range, spell.Aggressive != 0, pOver->m_dwID, cast.spectral);
	const bool clearPath = HasClearPath(start, targetCell);
	if (!clearPath || skill_cast::Distance(start.x, start.y, targetCell.x, targetCell.y) > reach)
	{
		if (cast.moving && clearPath)
			return MoveIntoSkillRange(*pOver, skill, reach, dwServerTime);
		return pickupOrStop();
	}
	if (spell.Aggressive && target.player && !caster.MayAttackPlayer(target))
		return 1;

	auto stAttack = DirectSkillAttack(skill, *pOver);
	const int Size = skill_attack::SelectEnvelope(stAttack, spell.MaxTarget);
	const bool needsDecision = manual && spell.Aggressive && target.player;
	if (needsDecision) skill_cast::Tag(stAttack);
	if (!QueueClientPacket(reinterpret_cast<char*>(&stAttack), Size))
		return afterApproach ? kRetryApproachCast : 1;
	IncSkillSel();
	CommitManualSkillCast(stAttack, dwServerTime, cast.spectral, needsDecision || afterApproach || targetedMonsterCast);
	m_pMyHuman->ClearSkillApproach();

	return 1;
}

MSG_Attack TMFieldScene::DirectSkillAttack(int skill, const TMHuman& target)
{
	const auto cell = CasterCell(false);
	auto attack = skill_attack::Direct<MSG_Attack>(m_pMyHuman->m_dwID, static_cast<unsigned char>(skill),
		cell.x, cell.y, m_stMoveStop.NextX, m_stMoveStop.NextY, target.m_dwID);
	attack.Dam[0].Damage = -1;
	if (skill == 16 || skill == 12 || skill == 28)
		AddPartySkillTargets(1, target, attack);
	attack.TargetX = attack.PosX;
	attack.TargetY = attack.PosY;
	return attack;
}

void TMFieldScene::CommitManualSkillCast(const MSG_Attack& attack, unsigned int now, int spectralForce, bool awaitResult)
{
	if (awaitResult)
	{
		const unsigned serial = attack.Rsv == skill_cast::RequestV1 ? attack.CurrentExp : 0;
		m_pendingCast = {static_cast<unsigned>(attack.Dam[0].TargetID), attack.SkillIndex, serial, now, CastConnection()};
		if (!serial)
			m_dwOldAttackTime = now;
		return;
	}
	m_pendingCast = {};
	PreviewSkillCast(attack, now, spectralForce);
}

// Shows the queued cast at once and starts its timers.
void TMFieldScene::PreviewSkillCast(const MSG_Attack& attack, unsigned int now, int spectralForce)
{
	auto preview = attack;
	preview.FlagLocal = 1;
	if (spectralForce)
		preview.DoubleCritical |= 8u;
	OnPacketEvent(attack.Header.Type, reinterpret_cast<char*>(&preview));
	if (static_cast<unsigned>(attack.SkillIndex) < 248)
		m_dwSkillLastTime[attack.SkillIndex] = now;
	m_dwOldAttackTime = now;
}

// Ethereal Explosion: a quarter circle toward the picked position.
void TMFieldScene::AddConeSkillTargets(const SkillCast& cast, MSG_Attack& attack)
{
	const auto caster = SkillCaster();
	const auto& position = m_pMyHuman->m_vecPosition;
	const float facing = atan2f(cast.pick.x - position.x, cast.pick.z - position.y);
	const int radius = 3 + (std::min)(static_cast<int>(m_pMyHuman->m_stScore.Mastery[3]) / 75, 3);
	const auto start = CasterCell(true);
	const int limit = (std::min)(g_pSpell[cast.skill].MaxTarget, static_cast<int>(_countof(attack.Dam)));

	int count = 0;
	for (auto* node = static_cast<TMHuman*>(m_pHumanContainer->m_pDown); node && count < limit;
		node = static_cast<TMHuman*>(node->m_pNextLink))
	{
		if (node == m_pMyHuman || !IsAreaCandidate(caster, *node))
			continue;
		const IVector2 cell{static_cast<int>(node->m_vecPosition.x), static_cast<int>(node->m_vecPosition.y)};
		const bool large = IsLargeKefra(*node);
		const int distance = BASE_GetDistance(start.x, start.y, cell.x, cell.y) - (large ? 12 : 0);
		if (distance > radius || !skill_attack::InForwardCone(facing,
				atan2f(node->m_vecPosition.x - position.x, node->m_vecPosition.y - position.y)) ||
			!large && !HasClearPath(start, cell))
			continue;

		attack.Dam[count].TargetID = node->m_dwID;
		attack.Dam[count++].Damage = -1;
		attack.TargetX = cell.x;
		attack.TargetY = cell.y;
	}
}

// Collects the targets around the aim or the caster. A result ends the cast.
std::optional<int> TMFieldScene::AddAreaSkillTargets(const SkillCast& cast, MSG_Attack& attack)
{
	const int refused = cast.hunting ? 0 : 1;
	const auto& spell = g_pSpell[cast.skill];
	const auto caster = SkillCaster();
	const bool aimsAtTarget = skill_request::AimsAtPrimaryTarget(cast.skill);
	const bool rapidHit = cast.skill == 95;
	if (!cast.over && (aimsAtTarget || rapidHit))
		return rapidHit ? 0 : refused;
	if (rapidHit && caster.OwnGuild(SkillActor(*cast.over)))
		return refused;

	auto center = CasterCell(true);
	if (skill_request::ChecksPrimaryTargetRange(cast.skill, cast.hunting
		? skill_request::Invocation::Automatic : skill_request::Invocation::Manual))
	{
		center = {static_cast<int>(cast.pick.x), static_cast<int>(cast.pick.z)};
		if (cast.over && (aimsAtTarget || rapidHit || !center.x && !center.y))
			center = {static_cast<int>(cast.over->m_vecPosition.x), static_cast<int>(cast.over->m_vecPosition.y)};

		const auto start = CasterCell(!cast.approach);
		const bool clearPath = HasClearPath(CasterCell(false), center);
		const int distance = skill_cast::Distance(start.x, start.y, center.x, center.y);
		const int reach = skill_cast::Range(spell.Range, true, cast.over ? cast.over->m_dwID : 0, cast.spectral);
		if (distance > reach)
		{
			const bool approaches = cast.moving && clearPath && cast.over &&
				cast.skill != 35 && cast.skill != 39 && cast.skill != 97;
			return approaches ? MoveIntoSkillRange(*cast.over, cast.skill, reach, cast.now) : 0;
		}
		if (cast.skill == 97)
		{
			const auto* cannon = static_cast<TMItem*>(g_pObjectManager->GetItemByID(cast.cannon));
			const auto cell = CasterCell(false);
			if (distance < 4 || !cannon || !cannon_targeting::InFiringArc(cannon->m_fAngle,
				atan2f(static_cast<float>(center.x - cell.x), static_cast<float>(center.y - cell.y))))
				return refused;
		}
		if (cast.skill == 35 && !cast.hunting)
		{
			const auto target = SkillActor(*cast.over);
			if ((target.player || target.party) && !target.inPkZone)
				return refused;
		}
		if (!clearPath && !(cast.over && IsLargeKefra(*cast.over)))
			return refused;
	}

	// A click keeps slot 0 for the selected target until the scan finds it.
	const auto* reserved = aimsAtTarget && !cast.hunting ? cast.over : nullptr;
	const int radius = skill_request::AreaRadius(spell.TargetType);
	int count = reserved ? 1 : 0;
	const auto full = [&] { return skill_request::AreaTargetLimitReached(spell.TargetType, count, spell.MaxTarget); };
	for (auto* node = static_cast<TMHuman*>(m_pHumanContainer->m_pDown); node && (!full() || reserved && !attack.Dam[0].TargetID);
		node = static_cast<TMHuman*>(node->m_pNextLink))
	{
		if (node == m_pMyHuman || rapidHit && node != cast.over || node->m_cSummons == 1 || !IsAreaCandidate(caster, *node))
			continue;
		const int x = static_cast<int>(node->m_vecPosition.x), y = static_cast<int>(node->m_vecPosition.y);
		const int distance = BASE_GetDistance(center.x, center.y, x, y);
		if (distance > radius)
			continue;
		int hitX = x, hitY = y;
		BASE_GetHitPosition2(center.x, center.y, &hitX, &hitY, (char*)m_HeightMapData, 8);
		if (!skill_request::ReachesAreaTarget(distance, radius, hitX, hitY, x, y))
			continue;

		if (node == reserved)
		{
			attack.Dam[0].TargetID = node->m_dwID;
			attack.Dam[0].Damage = -1;
		}
		else if (!full())
		{
			attack.Dam[count].TargetID = node->m_dwID;
			attack.Dam[count].Damage = -1;
			if (cast.over == node)
				std::swap(attack.Dam[0], attack.Dam[count]);
			++count;
		}
	}
	attack.TargetX = center.x;
	attack.TargetY = center.y;
	return std::nullopt;
}

// Heal All and Shield of Life name the nearest party members, or the caster.
void TMFieldScene::AddPartyBuffTargets(const SkillCast& cast, MSG_Attack& attack)
{
	if (m_pMyHuman->m_bParty != 1)
	{
		attack.Dam[0].TargetID = m_pMyHuman->m_dwID;
		attack.Dam[0].Damage = -1;
		return;
	}
	party_skill_targets::Collector targets;
	const auto start = CasterCell(true);
	for (int k = 0; m_pPartyList && k < m_pPartyList->m_nNumItem; ++k)
	{
		const auto* member = static_cast<SListBoxPartyItem*>(m_pPartyList->m_pItemList[k]);
		if (!member || (member->m_nState != 0 && member->m_nState != 2))
			continue;
		auto* human = static_cast<TMHuman*>(g_pObjectManager->GetHumanByID(member->m_dwCharID));
		if (!HasSelectableSkillIdentity(human) || !m_pMyHuman->IsInPKZone() && human->IsInPKZone() == 1)
			continue;
		const int distance = BASE_GetDistance(start.x, start.y,
			static_cast<int>(human->m_vecPosition.x), static_cast<int>(human->m_vecPosition.y));
		if (distance < g_pSpell[cast.skill].Range + cast.spectral)
			targets.Add(member->m_dwCharID, distance);
	}
	targets.Emit(g_pSpell[cast.skill].MaxTarget, _countof(attack.Dam),
		[&](std::size_t slot, unsigned int id) {
			attack.Dam[slot].TargetID = id;
			attack.Dam[slot].Damage = -1;
		});
}

int TMFieldScene::SendIllusionMove(int skill, const WydVECTOR3& pick, unsigned int now)
{
	if (!field_time::After(now, m_pMyHuman->m_dwOldMovePacketTime, 1000))
		return 1;
	const auto start = CasterCell(false);
	int targetX = static_cast<int>(pick.x), targetY = static_cast<int>(pick.z);
	char route[48]{};
	BASE_GetRoute(start.x, start.y, &targetX, &targetY, route, 8, (char*)m_HeightMapData, 8);
	if (!route[0])
		return 1;

	MSG_Action stAction{};
	stAction.Header.ID = m_pMyHuman->m_dwID;
	stAction.PosX = start.x;
	stAction.PosY = start.y;
	stAction.Effect = 6;
	stAction.Header.Type = MSG_Action2_Opcode;
	stAction.Speed = g_nMyHumanSpeed;
	stAction.TargetX = targetX;
	stAction.TargetY = targetY;
	if (!QueueClientPacket(reinterpret_cast<char*>(&stAction), sizeof(stAction)))
		return 1;
	m_stMoveStop.LastX = start.x;
	m_stMoveStop.LastY = stAction.PosY;
	m_stMoveStop.NextX = stAction.TargetX;
	m_stMoveStop.NextY = stAction.TargetY;
	IncSkillSel();
	m_dwSkillLastTime[skill] = now;
	m_pMyHuman->m_dwOldMovePacketTime = now;
	return 1;
}

// Thorn Wall needs a free cell in reach and outside a protected town.
bool TMFieldScene::PlaceThornWall(const SkillCast& cast, MSG_Attack& attack) const
{
	const IVector2 cell{static_cast<int>(cast.pick.x), static_cast<int>(cast.pick.z)};
	const auto start = CasterCell(true);
	if (BASE_GetDistance(start.x, start.y, cell.x, cell.y) > g_pSpell[cast.skill].Range + cast.spectral ||
		!HasClearPath(start, cell))
		return false;
	const int attributes = g_pAttribute[cell.y >> 2][cell.x >> 2];
	if (attributes & 1 && !(attributes & 0x40))
		return false;
	attack.Dam[0].TargetID = m_pMyHuman->m_dwID;
	attack.Dam[0].Damage = -1;
	attack.TargetX = cell.x;
	attack.TargetY = cell.y;
	return true;
}

// Skills with an area, a party or the caster as target. AutoSkillUse (hunting)
// sends only attacks and Heal All, and reports a refusal as 0.
int TMFieldScene::SendAreaSkillRequest(const SkillCast& cast)
{
	const int skill = cast.skill;
	const auto& spell = g_pSpell[skill];
	const int refused = cast.hunting ? 0 : 1;
	if (SkillManaCost(static_cast<unsigned char>(skill)) > static_cast<long long>(g_pObjectManager->m_stMobData.CurrentScore.CurMP))
	{
		ReportInsufficientMana(cast.now);
		return 0;
	}
	if (spell.TargetType == 0 && cast.hunting && skill != 29)
		return 0;
	if (skill == skill_request::CoinArmorSkill &&
		(100LL * m_pMyHuman->m_stScore.Mastery[2]) > g_pObjectManager->m_stMobData.Coin)
	{
		// A05-07: shares the cast-failure throttle of the mana warning.
		ReportCastFailure(155, cast.now);
		return 0;
	}
	if (m_pMyHuman->IsInTown() == 1 && spell.Aggressive == 1)
		return 0;

	const auto cell = CasterCell(false);
	auto stAttack = skill_attack::Area<MSG_Attack>(m_pMyHuman->m_dwID, static_cast<unsigned char>(skill),
		cell.x, cell.y, m_stMoveStop.NextX, m_stMoveStop.NextY);

	if (skill == 98 && !cast.hunting)
	{
		if (!PlaceThornWall(cast, stAttack))
			return 1;
	}
	else if (spell.TargetType == 5)
		AddConeSkillTargets(cast, stAttack);
	else if (spell.TargetType != 0)
	{
		if (const auto result = AddAreaSkillTargets(cast, stAttack))
			return *result;
	}
	else if (skill == 29 || skill == 44)
		AddPartyBuffTargets(cast, stAttack);
	else if (skill == 42 || skill == 102 && !IsValidSkill(31) && !IsValidSkill(39) && !IsValidSkill(47))
	{
		if (m_pMessagePanel)
		{
			const int message = skill == 102 ? 357 : m_pMyHuman->m_bParty == 1 ? 31 : 32;
			m_pMessagePanel->SetMessage(g_pMessageStringTable[message], 1000);
			m_pMessagePanel->SetVisible(1, 1);
		}
		return 1;
	}
	else if (skill == 73)
		return SendIllusionMove(skill, cast.pick, cast.now);
	else
	{
		stAttack.Dam[0].TargetID = m_pMyHuman->m_dwID;
		stAttack.Dam[0].Damage = -1;
	}

	if (!stAttack.Dam[0].TargetID && skill != 97 && skill != 35 && skill != 51)
		return refused;

	const int nSize = skill_attack::SelectEnvelope(stAttack, spell.MaxTarget);
	const bool needsDecision = cast.manual && spell.Aggressive &&
		stAttack.Dam[0].TargetID > 0 && stAttack.Dam[0].TargetID < 1000;
	if (needsDecision) skill_cast::Tag(stAttack);
	if (!QueueClientPacket(reinterpret_cast<char*>(&stAttack), nSize))
		return cast.approach ? kRetryApproachCast : refused;
	if (spell.TargetType == 5)
		m_pMyHuman->SetWantAngle(skill_attack::Facing(m_pMyHuman->m_fWantAngle,
			cast.pick.x - m_pMyHuman->m_vecPosition.x, cast.pick.z - m_pMyHuman->m_vecPosition.y));

	if (cast.hunting)
		PreviewSkillCast(stAttack, cast.now, cast.spectral);
	else
		CommitManualSkillCast(stAttack, cast.now, cast.spectral, cast.approach || needsDecision);
	IncSkillSel();
	// Summoning holds the next movement packet, too.
	if (skill >= 56 && skill <= 63 || skill == 200 || skill == 216)
		m_pMyHuman->m_dwOldMovePacketTime = cast.now;
	return 1;
}

int TMFieldScene::MoveIntoSkillRange(TMHuman& target, int skill, int range, unsigned int now)
{
	if (!m_pGround || m_pMyHuman->m_cCantMove || m_pMyHuman->m_cDie ||
		target.m_cDie || target.m_dwDelayDel || target.m_stScore.CurHP <= 0)
		return 0;

	const int motion = static_cast<int>(m_pMyHuman->m_eMotion);
	if (motion >= 4 && motion <= 9 && m_pMyHuman->m_pSkinMesh)
	{
		const auto* mesh = m_pMyHuman->m_pSkinMesh;
		const unsigned int frames = MeshManager::m_BoneAnimationList[m_pMyHuman->m_nSkinMeshType].numAniCut[mesh->m_nAniIndex];
		const unsigned int swing = 4 * (frames > 2 ? frames - 2 : frames) * mesh->m_dwFPS;
		if (g_pEventTranslator->button[0] && swing &&
			field_time::Before(now, m_pMyHuman->m_dwStartAnimationTime, swing))
			return 1;
	}

	const int startX = m_stMoveStop.NextX ? m_stMoveStop.NextX : static_cast<int>(m_pMyHuman->m_vecPosition.x);
	const int startY = m_stMoveStop.NextX ? m_stMoveStop.NextY : static_cast<int>(m_pMyHuman->m_vecPosition.y);
	const auto targetCell = SkillTargetCell(target, UsesReportedMonsterPosition(target, g_pSpell[skill]));
	const auto destination = skill_request::ApproachDestination(startX, startY, targetCell.x, targetCell.y,
		range, skill_cast::Distance);
	if (!destination)
		return 0;

	m_pMyHuman->SetSpeed();
	if (!m_pMyHuman->GetRoute({destination->x, destination->y}, 0, 0))
		return 0;

	m_pTargetItem = nullptr;
	m_pMyHuman->m_pMoveTargetHuman = nullptr;
	m_bAutoRun = 0;
	if (m_pAutoRunBtn)
		m_pAutoRunBtn->SetSelected(0);
	m_pMyHuman->m_moveSkillTargetID = target.m_dwID;
	m_pMyHuman->m_moveSkillIndex = skill;
	m_dwLastSetTargetHuman = now;
	return 1;
}

void TMFieldScene::ResumeSkillApproach(unsigned int now)
{
	auto& human = *m_pMyHuman;
	if (human.m_pendingMoveTarget.pending &&
		(!human.m_pendingMoveTarget.Due(now, human.m_dwOldMovePacketTime) ||
		 field_time::NotAfter(now, m_dwLastSetTargetHuman, client_send_cadence::GroundActionInterval)))
		return;

	auto* target = g_pObjectManager->GetHumanByID(human.m_moveSkillTargetID);
	const int skill = human.m_moveSkillIndex;
	const int slot = g_pObjectManager->m_cSelectShortSkill;
	if (!HasSelectableSkillIdentity(target) || target->m_cDie || target->m_stScore.CurHP <= 0 ||
		!field_action::ValidShortSkillSlot(slot) || skill != field_action::ResolveShortSkill(
			static_cast<unsigned char>(g_pObjectManager->m_cShortSkill[slot])))
	{
		human.ClearSkillApproach();
		return;
	}

	// Arrival can precede the end of the attack interval. Retain the cast until the next eligible frame.
	if (field_time::NotAfter(now, m_dwOldAttackTime, 1000) || IsSkillCoolingDown(skill, now))
		return;
	const auto steps = static_cast<unsigned int>(strnlen_s(human.m_cRouteBuffer, sizeof(human.m_cRouteBuffer)));
	const auto speed = static_cast<unsigned int>(BASE_GetSpeed(&human.m_stScore));
	if (!human.m_pendingMoveTarget.pending &&
		scene_countdown::Elapsed(now, human.m_dwStartMoveTime) < skill_request::ApproachSettleTime(steps, speed))
		return;

	// A successful retry may queue the next segment. Aim at the current target,
	// since hover and the original ground pick can change during movement.
	const auto position = target->m_vecPosition;
	const auto targetID = human.m_moveSkillTargetID;
	human.ClearSkillApproach();
	const int result = SkillUse(static_cast<int>(position.x), static_cast<int>(position.y),
		WydVECTOR3(position.x, target->m_fHeight, position.y), now, 1, target, skill_request::Invocation::Approach);
	if (result == kRetryApproachCast)
	{
		human.m_moveSkillTargetID = targetID;
		human.m_moveSkillIndex = skill;
	}
}

// The second target of Holy Touch, Triumphal Blow and Divine Smite stands one
// cell behind the first.
void TMFieldScene::AddPartySkillTargets(int targetIndex, const TMHuman& target, MSG_Attack& stAttack)
{
	const int x = static_cast<int>(target.m_vecPosition.x), y = static_cast<int>(target.m_vecPosition.y);
	const int TX = x + std::clamp(x - static_cast<int>(m_pMyHuman->m_vecPosition.x), -1, 1);
	const int TY = y + std::clamp(y - static_cast<int>(m_pMyHuman->m_vecPosition.y), -1, 1);
	// Examine every node; the local human is excluded by identity below.
	for (auto* pNode = static_cast<TMHuman*>(m_pHumanContainer ? m_pHumanContainer->m_pDown : nullptr); pNode;
		pNode = static_cast<TMHuman*>(pNode->m_pNextLink))
	{
		if (pNode == m_pMyHuman || pNode == &target || !HasSelectableSkillIdentity(pNode)
			|| (int)pNode->m_vecPosition.x != TX
			|| (int)pNode->m_vecPosition.y != TY)
			continue;

		if (pNode->m_dwID < 1000
			? !skill_request::CanOfferSecondaryPlayer(pNode->IsInPKZone(), pNode->m_bParty == 1,
				TMFieldScene::m_bPK != 0, g_pObjectManager->m_usWarGuild, pNode->m_usGuild)
			: !TMFieldScene::m_bPK && pNode->m_cSummons == 1)
			continue;

		stAttack.Dam[targetIndex].TargetID = pNode->m_dwID;
		stAttack.Dam[targetIndex].Damage = -1;
		return;
	}
}

int TMFieldScene::AutoSkillUse(int nX, int nY, WydVECTOR3 vec, unsigned int dwServerTime, int bMoving, TMHuman* pTarget)
{
	if (CastBlocked() || !HasSelectableSkillIdentity(pTarget) || pTarget->IsMerchant() || pTarget->m_cSummons == 1 ||
		pTarget->m_cDie == 1 || m_pMyHuman->IsInTown() == 1 ||
		!skill_request::CanCastAtMotion(m_pMyHuman->m_eMotion) ||
		pTarget->m_nClass == 44 && pTarget->m_sHeadIndex == 219 || m_pMyHuman->m_bSkillBlack == 1)
		return 0;

	dwServerTime = g_pApp->m_pTimerManager->GetServerTime();
	m_pTargetItem = 0;
	if (IsUnseenShadow(*pTarget, *m_pMyHuman))
		return 0;

	const int skill = SelectedCastSkill();
	if (skill < 0 || pTarget->m_dwID < 1000 && skill != 27 && skill != 29 && skill != 44)
		return 0;
	// A03-04: wrap-safe "now < last attack + 1000".
	if (field_time::Before(dwServerTime, m_dwOldAttackTime, 1000) || IsSkillCoolingDown(skill, dwServerTime) ||
		IsInSkillFreeRoom(*m_pMyHuman) || !CarriesSkillWeapon(skill))
		return 0;

	const auto& spell = g_pSpell[skill];
	const SkillCast cast{skill, dwServerTime, pTarget, vec, HasSpectralForce(), false, false, false, true, -1};
	if (skill_request::UsesAreaRequest(spell.TargetType))
		return SendAreaSkillRequest(cast);

	if (m_stAutoTrade.TargetID == m_pMyHuman->m_dwID)
		return 0;
	if (SkillManaCost(static_cast<unsigned char>(skill)) > static_cast<long long>(g_pObjectManager->m_stMobData.CurrentScore.CurMP))
	{
		// Nothing was cast: report (throttled under CC) and let the caller
		// retry later instead of treating the attempt as a successful attack.
		ReportInsufficientMana(dwServerTime);
		return 0;
	}

	const auto caster = SkillCaster();
	const auto target = SkillActor(*pTarget);
	if (!caster.MaySelect(target, spell.Aggressive == 1) || pTarget->m_TradeDesc[0] ||
		spell.Aggressive == 1 && IsGuardOfOwnCape(*pTarget, *m_pMyHuman))
		return 0;

	const auto position = SkillTargetCell(*pTarget, UsesReportedMonsterPosition(*pTarget, spell));
	const auto start = CasterCell(true);
	const int reach = skill_cast::Range(spell.Range, spell.Aggressive != 0, pTarget->m_dwID, cast.spectral);
	if (skill_cast::Distance(start.x, start.y, position.x, position.y) > reach || !HasClearPath(start, position))
		return 0;

	auto stAttack = DirectSkillAttack(skill, *pTarget);
	const int Size = skill_attack::SelectEnvelope(stAttack, spell.MaxTarget);
	if (!QueueClientPacket(reinterpret_cast<char*>(&stAttack), Size))
		return 0;
	IncSkillSel();
	PreviewSkillCast(stAttack, dwServerTime, cast.spectral);
	m_pMyHuman->ClearSkillApproach();
	return 1;
}

void TMFieldScene::CloseSkillMaster()
{
	if (m_lessonGeneration || (m_shopPending && m_pGridSkillMaster &&
		m_pGridSkillMaster->m_dwMerchantID == m_sShopTarget))
		RequestMerchantList(0);
	if (!m_pSkillMPanel || !m_pSkillMPanel->IsVisible())
		return;

	m_pSkillMPanel->SetVisible(0);
	if (m_pSkillPanel)
	{
		m_pSkillPanel->SetVisible(0);
		if (g_pDevice)
			m_pSkillPanel->SetPos(
				(static_cast<float>(g_pDevice->m_dwScreenWidth) - m_pSkillPanel->m_nWidth) * 0.5f,
				(static_cast<float>(g_pDevice->m_dwScreenHeight) - m_pSkillPanel->m_nHeight) * 0.5f);
	}
	if (m_pControlContainer)
		if (auto button = static_cast<SButton*>(m_pControlContainer->FindControl(TMB_SKILL)))
			button->SetSelected(0);
}

void TMFieldScene::SetVisibleSkillMaster()
{
	SGridControl::m_sLastMouseOverIndex = -1;

	// FieldScene2.bin 7.48 materializes the Skill Apprentice roots (1889/1905),
	// but newer auxiliary store controls may legitimately be absent.  Keep the
	// native paired lifecycle and never dereference a control the active layout
	// did not create.
	if (!m_pSkillMPanel || !m_pSkillPanel)
		return;

	const int bVisible = m_pSkillMPanel->IsVisible() == 0;
	const float viewportCenterX = g_pDevice
		? static_cast<float>(g_pDevice->m_dwScreenWidth) * 0.5f
		: 0.0f;
	const float viewportCenterY = g_pDevice
		? static_cast<float>(g_pDevice->m_dwScreenHeight) * 0.5f
		: 0.0f;

	if (bVisible == 1)
	{
		CloseInventoryPeers(m_pSkillMPanel);
		if (m_pSystemPanel)
			m_pSystemPanel->SetVisible(0);

		if (m_pInvenPanel)
			m_pInvenPanel->SetVisible(0);

		if (m_pCPanel)
			m_pCPanel->SetVisible(0);

		if (g_pDevice)
		{
			// Native FUN_0044c15c centers root 1889 and moves root 1905 to its
			// right, leaving a 10-pixel logical gap between the two panels.
			m_pSkillMPanel->SetPos(
				viewportCenterX - m_pSkillMPanel->m_nWidth * 0.5f,
				viewportCenterY - m_pSkillMPanel->m_nHeight * 0.5f);
			m_pSkillPanel->SetPos(
				viewportCenterX + m_pSkillPanel->m_nWidth * 0.5f + 10.0f,
				viewportCenterY - m_pSkillPanel->m_nHeight * 0.5f);
		}

		m_pSkillMPanel->SetVisible(1);
		m_pSkillPanel->SetVisible(1);
	}
	else
		CloseSkillMaster();

	if (g_pSoundManager)
	{
		auto pSoundData = g_pSoundManager->GetSoundData(51);

		if (pSoundData)
			pSoundData->Play(0, 0);
	}
}

void TMFieldScene::SetVisibleSkill()
{
	SGridControl::m_sLastMouseOverIndex = -1;
	// FUN_00435b13 binds root 1905 (the character Skill window) separately from
	// root 1889 (the NPC Skill Apprentice window) and hides 1889 at startup. The
	// player hotkey/button must therefore toggle only 1905; coupling both roots
	// resurrects the trainer shop whenever the ordinary Skill UI is opened.
	if (m_pSkillMPanel && m_pSkillMPanel->IsVisible())
	{
		CloseSkillMaster();
		return;
	}
	const int visible = m_pSkillPanel && m_pSkillPanel->IsVisible() == 0;
	if (m_pSkillPanel)
		m_pSkillPanel->SetVisible(visible);
	// Rebind the counter when the panel is opened.  Login and UpdateEtc can
	// arrive before the lazy skill panel controls are resolved, leaving the
	// authoritative value correct but the text widget blank until the next
	// full field refresh.
	if (visible && m_pSkBonus && g_pObjectManager)
	{
		char skillPoints[32]{};
		sprintf(skillPoints, "%u", g_pObjectManager->m_stMobData.CurrentScore.SkillPts);
		m_pSkBonus->SetText(skillPoints, 0);
	}
	if (!visible && m_pDescPanel)
		m_pDescPanel->SetVisible(0);
	GetSoundAndPlay(51, 0, 0);
	return;
}

void TMFieldScene::UpdateSkillBelt()
{
	RefreshSelectedSkillDamage();
	// Native 7.48 reaches this routine only after FUN_00441823 has constructed
	// both ten-slot pages.  Fail closed in the source port if scene setup ever
	// regresses; accepting opcode 0x378 with either pointer null previously
	// crashed inside SGridControl::PickupItem before diagnostics could flush.
	if (!m_pGridSkillBelt2 || !m_pGridSkillBelt3)
	{
		WYD748_DiagnosticsLog("UpdateSkillBelt skipped: belt2=%p belt3=%p\r\n",
			m_pGridSkillBelt2, m_pGridSkillBelt3);
		return;
	}

	for (int slot = 0; slot < field_action::kShortSkillSlots; ++slot)
	{
		auto* belt = slot < 10 ? m_pGridSkillBelt2 : m_pGridSkillBelt3;
		auto* previous = belt->PickupItem(slot % 10, 0);
		const auto skill = static_cast<unsigned char>(g_pObjectManager->m_cShortSkill[slot]);
		if (skill < 248)
		{
			auto* item = new STRUCT_ITEM{};
			item->sIndex = skill + (skill < 105 ? 5000 : 5295);
			auto* icon = new SGridControlItem(0, item, 0.0f, 0.0f);
			if (belt->AddSkillItem(icon, slot % 10, 0) != 1)
			{
				SAFE_DELETE(icon);
			}
			else if (g_pObjectManager->m_cSelectShortSkill == slot)
				icon->m_GCObj.nTextureSetIndex = 200;
		}
		if (g_pCursor && g_pCursor->m_pAttachedItem == previous)
			g_pCursor->m_pAttachedItem = nullptr;
		SAFE_DELETE(previous);
	}
}

void TMFieldScene::IncSkillSel()
{
	if (!m_pGridSkillBelt2 || !m_pGridSkillBelt3 || !g_pObjectManager ||
		m_cAutoAttack != 1 || m_nAutoSkillNum <= 0 || m_nAutoSkillNum > 10)
		return;

	const int pageStart = m_pGridSkillBelt3->m_bVisible ? 10 : 0;
	auto* belt = pageStart ? m_pGridSkillBelt3 : m_pGridSkillBelt2;
	const int first = pageStart + 10 - m_nAutoSkillNum;
	const int selected = g_pObjectManager->m_cSelectShortSkill;
	const int startOffset = selected >= first && selected < pageStart + 10
		? selected - first + 1 : 0;
	for (int offset = 0; offset < m_nAutoSkillNum; ++offset)
	{
		const int slot = first + (startOffset + offset) % m_nAutoSkillNum;
		if (!belt->GetItem(slot - pageStart, 0))
			continue;

		g_pObjectManager->m_cSelectShortSkill = slot;
		RefreshSelectedSkillDamage();
		for (int j = 0; j < field_action::kShortSkillSlots; ++j)
			if (auto* icon = (j < 10 ? m_pGridSkillBelt2 : m_pGridSkillBelt3)->GetItem(j % 10, 0))
				icon->m_GCObj.nTextureSetIndex = j == slot ? 200 : 199;
		return;
	}
}

void TMFieldScene::SetShortSkill(int nIndex, SGridControlItem* pGridItem)
{
	if (!m_pMyHuman || !g_pObjectManager || !g_pCursor)
		return;
	if (!pGridItem || !pGridItem->m_pItem || nIndex < 0 || nIndex >= 20 ||
		pGridItem->m_pItem->sIndex <= 0 || pGridItem->m_pItem->sIndex >= MAX_ITEMLIST ||
		IsPassiveSkill(pGridItem->m_pItem->sIndex))
		return;

	auto* belt = nIndex < 10 ? m_pGridSkillBelt2 : m_pGridSkillBelt3;
	if (!belt)
		return;
	const int cell = nIndex % 10;
	auto* previous = belt->PickupItem(cell, 0);
	auto* icon = new SGridControlItem(nullptr, new STRUCT_ITEM(*pGridItem->m_pItem), 0.0f, 0.0f);
	if (belt->AddItem(icon, cell, 0) != 1)
	{
		// A refused icon must not erase the previous shortcut.
		SAFE_DELETE(icon);
		if (previous && belt->AddItem(previous, cell, 0) != 1)
			SAFE_DELETE(previous);
		return;
	}
	if (g_pObjectManager->m_cSelectShortSkill == nIndex)
		icon->m_GCObj.nTextureSetIndex = 200;
	g_pCursor->DetachItem();
	SAFE_DELETE(previous);

	g_pObjectManager->m_cShortSkill[nIndex] = static_cast<char>(g_pItemList[pGridItem->m_pItem->sIndex].nIndexTexture);
	if (g_pObjectManager->m_cSelectShortSkill == nIndex)
		RefreshSelectedSkillDamage();
	MSG_FormBarV1 stSetShortSkill{};
	stSetShortSkill.Revision = m_formRevision;
	stSetShortSkill.Header.ID = m_pMyHuman->m_dwID;
	stSetShortSkill.Header.Type = MSG_FormBarV1_Opcode;
	memcpy(stSetShortSkill.Skill, g_pObjectManager->m_cShortSkill, sizeof(stSetShortSkill.Skill));
	for (int i = 0; i < 20; ++i)
	{
		if (stSetShortSkill.Skill[i] >= 0 && stSetShortSkill.Skill[i] < 96)
		{
			stSetShortSkill.Skill[i] -= 24 * g_pObjectManager->m_stMobData.Class;
		}
		else if (stSetShortSkill.Skill[i] >= 105 && stSetShortSkill.Skill[i] < 153)
		{
			stSetShortSkill.Skill[i] -= 12 * g_pObjectManager->m_stMobData.Class;
		}
	}

	SendPacket({reinterpret_cast<MSG_STANDARD*>(&stSetShortSkill)->Type, reinterpret_cast<char*>(&stSetShortSkill), sizeof(stSetShortSkill)});

	GetSoundAndPlay(31, 0, 0);
}

void TMFieldScene::SetSkillColor(TMHuman* pAttacker, int skillIndex)
{
	// A03-11: only the swing effects of the skin mesh change here.
	if (!pAttacker || !pAttacker->m_pSkinMesh)
		return;

	unsigned int dwIndex = 221;
	if (pAttacker->m_dwID > 0 && pAttacker->m_dwID < 1000)
	{
		const static unsigned int dwTextureIndex[MAX_SPELL_LIST] =
		{
			1, 5, 3, 5, 1, 5, 5, 5, 4, 0, 5, 0, 0, 5,
			5, 5, 2, 2, 4, 1, 3, 2, 4, 5, 1, 5, 3, 1,
			5, 5, 5, 5, 3, 1, 1, 3, 1, 0, 0, 5, 2, 0,
			5, 1, 1, 5, 1, 5, 0, 0, 1, 1, 0, 1, 5, 5,
			1, 0, 3, 0, 0, 0, 5, 5, 2, 5, 2, 5, 0, 5,
			5, 5, 0, 2, 1, 0, 2, 1, 5, 5, 5, 2, 3, 2,
			3, 5, 5, 5, 0, 5, 1, 2, 5, 5, 5, 5, 1, 5,
			5, 5, 5, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
			0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
			0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
			0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
			0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
			0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
			0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
			0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
			0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
			0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
			0, 0, 0, 0, 0, 0, 0, 0, 0, 0
		};

		if (skillIndex >= 0 && skillIndex < MAX_SPELL_LIST)
			dwIndex = dwTextureIndex[skillIndex] + 216;
		field_presentation::ApplySwing(pAttacker->m_pSkinMesh->m_pSwingEffect, dwIndex, skillIndex == 75);
		return;
	}

	dwIndex = field_presentation::SwingTexture(ZonePresentation(), pAttacker->m_sHeadIndex);
	field_presentation::ApplySwing(pAttacker->m_pSkinMesh->m_pSwingEffect, dwIndex, false);
}

int TMFieldScene::OnPacketSetShortSkill(MSG_FormBarV1* pStd)
{
	if (!pStd || !g_pObjectManager || pStd->Header.Size != sizeof(*pStd) ||
		!(pStd->Revision & 0x3FFFFFFFu)) return 0;
	m_formRevision = pStd->Revision;
	g_pObjectManager->m_stMobData.Class = static_cast<unsigned char>(m_formRevision >> 30);
	memcpy(g_pObjectManager->m_cShortSkill, pStd->Skill, sizeof(pStd->Skill));
	for (int i = 0; i < 20; ++i)
	{
		if ((unsigned char)g_pObjectManager->m_cShortSkill[i] < 105 || (unsigned char)g_pObjectManager->m_cShortSkill[i] >= 117)
		{
			if ((unsigned char)g_pObjectManager->m_cShortSkill[i] < 24)
				g_pObjectManager->m_cShortSkill[i] += 24 * g_pObjectManager->m_stMobData.Class;
		}
		else
		{
			g_pObjectManager->m_cShortSkill[i] += 12 * g_pObjectManager->m_stMobData.Class;
		}
	}

	UpdateSkillBelt();
	return 1;
}

int TMFieldScene::MouseClick_SkillMasterNPC(unsigned int dwServerTime, TMHuman* pOver)
{
	// A05-10: the NPC, the local actor and the skill-master controls are optional.
	if (!pOver || !m_pMyHuman || !m_pShopPanel || !m_pGridSkillMaster)
		return 0;
	if (g_pObjectManager->m_stMobData.Equip[10].sIndex == 1742 && m_pMessageBox && !m_pMessageBox->IsVisible())
	{
        // Close the lesson context before requesting a priced composition offer.
        if (m_lessonGeneration || m_shopPending)
            RequestMerchantList(0);
        if (m_pSkillMPanel && m_pSkillMPanel->IsVisible()) SetVisibleSkillMaster();
        MSG_UseNPC request{};
        request.Header.Type = MSG_UseNPC_Opcode;
        request.Header.ID = m_pMyHuman->m_dwID;
        request.TargetID = pOver->m_dwID;
        request.ClickOk = 2; // Preview only. Legacy servers charge on 1.
        SendPacket({request.Header.Type, reinterpret_cast<char*>(&request), sizeof(request)});
        m_dwNPCClickTime = dwServerTime;
		return 1;
	}

	if (!m_pShopPanel->IsVisible())
	{
		m_pGridSkillMaster->m_dwMerchantID = pOver->m_dwID;
		// Keep the master identity bound to the quoted book list.
		m_sShopTarget = pOver->m_dwID;

		RequestMerchantList(static_cast<unsigned short>(pOver->m_dwID));
		m_dwNPCClickTime = dwServerTime;
	}
	return 1;
}

long long TMFieldScene::SkillManaCost(unsigned char cSkillIndex)
{
	const auto& score = g_pObjectManager->m_stMobData.CurrentScore;
	int special = m_pMyHuman ? m_pMyHuman->m_stScore.Level : 0;
	if (cSkillIndex < 96)
	{
		const int mastery = (cSkillIndex - 24 * static_cast<unsigned char>(g_pObjectManager->m_stMobData.Class)) / 8 + 1;
		if (mastery < 1 || mastery > 3)
			return 0; // another class: the cast path rejects the skill itself
		special = score.Mastery[mastery];
	}
	return BASE_GetManaSpent(cSkillIndex, static_cast<int>((std::min)(99u, score.SaveMana)), special);
}

void TMFieldScene::ReportInsufficientMana(unsigned int dwServerTime)
{
	ReportCastFailure(30, dwServerTime);
}

void TMFieldScene::ReportCastFailure(int messageIndex, unsigned int dwServerTime)
{
	// A05-07: a held right button re-sends the cast on every frame. Report a
	// failed cast at most once per second manually and every 3 s under C.C.
	if (!field_action::ShouldReportCastFailure(g_GameAuto != 0, m_bManaWarned, dwServerTime, m_dwLastManaWarning))
		return;
	m_bManaWarned = true;
	m_dwLastManaWarning = dwServerTime;
	if (m_pChatList)
		m_pChatList->AddItem(new SListBoxItem(g_pMessageStringTable[messageIndex],
			0xFFFFAAAA, 0.0f, 0.0f, 300.0f, 16.0f, 0, 0x77777777, 1u, 0));
	GetSoundAndPlay(33, 0, 0);
}
