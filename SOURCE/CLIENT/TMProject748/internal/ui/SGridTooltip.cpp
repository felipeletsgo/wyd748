#include "pch.h"
#include "ResourceTextGdi.h"
#include "WeatherPacket.h"
// SGridControl split by responsibility; see SGrid.cpp for the grid model.
#include "SGrid.h"
#include "GridInputPolicy.h"
#include "GridInsertion.h"
#include "../application/NativeVolatileRoutes.h"
#include "../application/NativeCostumeSlot.h"
#include "TMGlobal.h"
#include "SControlContainer.h"
#include "TMMesh.h"
#include "TMFieldScene.h"
#include "TMUtil.h"
#include "ItemEffect.h"
#include "ClientDiagnostics.h"
#include "SellConfirmationText.h"
#include "NativeSaleQuote.h"
#include "HuntressMerchantQuote.h"
#include "ServerSaleQuote.h"
#include "SGridSupport.h"
#include "SkillRequirementPresentation.h"
#include "ItemHelpText.h"
#include "ItemBonusText.h"
#include "TooltipPolicy.h"
#include "../application/SceneSafetyPolicy.h"
#include "../wire/InventoryTransactionContract.h"

namespace
{
// Every computed tooltip row goes through this bound. FieldScene2 has twelve
// rows; guild, grade and refine rows after a full description are dropped
// instead of writing the m_pSkillHelpText controls that follow (A27-03).
bool SetTooltipRow(TMFieldScene* scene, int row, const char* text, unsigned int color)
{
	SText* control = scene ? tooltip_rows::At(scene->m_pParamText, row) : nullptr;
	if (!control)
		return false;
	control->SetText(const_cast<char*>(text), 0);
	control->SetTextColor(color);
	return true;
}

// Catalog row of a hovered item, or null for an index outside ItemList (C-35).
const STRUCT_ITEMLIST* CatalogRow(int itemIndex)
{
	return itemIndex >= 0 && itemIndex < MAX_ITEMLIST ? &g_pItemList[itemIndex] : nullptr;
}

bool IsTimedMountTooltip(int itemIndex)
{
	return itemIndex >= 3980 && itemIndex <= 3999 && itemIndex != 3993 && itemIndex != 3994;
}

unsigned int FilledCapsuleId(const STRUCT_ITEM& item)
{
	constexpr int filledCapsuleEffect = 59;
	if (item.sIndex != 3443 || item.stEffect[0].cEffect != filledCapsuleEffect)
		return 0;
	return (static_cast<unsigned char>(item.stEffect[0].cValue) << 8) |
		static_cast<unsigned char>(item.stEffect[1].cValue);
}

constexpr unsigned int kCapsuleReplyTimeoutMs = 5000;
constexpr unsigned int kCapsuleQueueRetryMs = 1000;

bool CapsuleQueryDue(const TMFieldScene& scene, unsigned int id, unsigned int now)
{
	const auto pending = scene.m_capsuleTooltipQueries.find(id);
	return pending == scene.m_capsuleTooltipQueries.end() ||
		now - pending->second.attemptedAt >=
			(pending->second.queued ? kCapsuleReplyTimeoutMs : kCapsuleQueueRetryMs);
}

const char* LoadingTooltipText()
{
	return ui_text::RowOr(g_UIString, 278, "Loading...");
}
}

void SGridControl::RefreshDynamicTooltip(TMFieldScene& scene, unsigned int now)
{
	const bool nightmare = nightmare_tooltip::IsTicket(m_sLastMouseOverIndex);
	if ((!nightmare && m_sLastMouseOverIndex != 3443) || !m_pLastMouseOverItem ||
		!scene.m_pDescPanel || !scene.m_pDescPanel->IsVisible() || !scene.m_pControlContainer ||
		scene.m_pControlContainer->m_bInvisibleUI || !g_pCursor ||
		g_pCursor->GetStyle() != ECursorStyle::TMC_CURSOR_HAND || g_pCursor->m_pAttachedItem ||
		!g_pObjectManager->m_stMobData.CurrentScore.CurHP)
		return;

	auto* item = m_pLastMouseOverItem;
	if (!item->m_pItem || item->m_pItem->sIndex != m_sLastMouseOverIndex)
		return;
	if (nightmare)
	{
		if (nightmare_tooltip::ClockSeconds(scene.m_nightmareReplyTime, scene.m_nightmareReplySeconds, now) ==
			scene.m_nightmareDisplayedSecond &&
			!nightmare_tooltip::ShouldRequestTime(scene.m_nightmareReplyTime, now,
				scene.m_dwNightmareRequestTime, scene.m_hasNightmareRequest))
			return;
	}
	else
	{
		const auto id = FilledCapsuleId(*item->m_pItem);
		if (!id || id != scene.m_capsuleHoverId || (!scene.m_capsuleTooltipDirty &&
			(scene.m_capsuleTooltipInfo.CIndex == id || !CapsuleQueryDue(scene, id, now))))
			return;
	}

	auto* grid = item->m_pGridControl;
	auto* root = scene.m_pControlContainer->MouseEventRoot();
	if (!grid || !root || !grid->m_bEnable || !grid->m_bSelectEnable)
		return;
	int x = 0, y = 0;
	for (SControl* control = grid; control; control = static_cast<SControl*>(control->m_pTop))
	{
		if (!control->IsVisible() || control->m_cDeleted)
			return;
		if (control == scene.m_pControlContainer->m_pControlRoot && control != root)
			return;
		if (control != grid)
		{
			x += static_cast<int>(control->m_nPosX);
			y += static_cast<int>(control->m_nPosY);
		}
		if (control != root)
			continue;
		const auto cursor = g_pCursor->GetPos();
		x = static_cast<int>(cursor.x) - x;
		y = static_cast<int>(cursor.y) - y;
		if (!PointInRect(x, y, grid->m_nPosX, grid->m_nPosY, grid->m_nWidth, grid->m_nHeight))
			return;
		const int cellX = grid_cell_geometry::CellAt(x - grid->m_nPosX, grid->m_nWidth, grid->m_nColumnGridCount);
		const int cellY = grid_cell_geometry::CellAt(y - grid->m_nPosY, grid->m_nHeight, grid->m_nRowGridCount);
		if (grid->GetItem(cellX, cellY) == item && grid->MouseOver(cellX, cellY, 1) == 1)
			grid->UpdateDescPanelHeight();
		return;
	}
}


void SGridControl::UpdateDescPanelHeight()
{
	auto pFScene = static_cast<TMFieldScene*>(g_pCurrentScene);
	// Native 7.48 FUN_00435b13 initializes every tooltip control before grids
	// receive mouse input.  Compatibility bootstrap is intentionally defensive:
	// a missing or custom FieldScene2 tooltip must disable resizing, never turn a
	// harmless mouse move into a null dereference inside SGridControl::OnMouseEvent.
	if (!pFScene || !pFScene->m_pDescPanel)
		return;
	auto lastParamText = pFScene->m_pParamText[pFScene->GetLascDescParamId()];
	if (!lastParamText)
		return;
	float descPanelHeight = lastParamText->m_nPosY + lastParamText->m_Font.m_FontSize + 25.0f;
	if (IsSkill(SGridControl::m_sLastMouseOverIndex) && pFScene->m_pDescNameText)
	{
		// Prose and computed requirements must never share a text control. Measure
		// this hover before anchoring it, including the first hover from the belt.
		float width = pFScene->m_fDescPanelWidth;
		const auto measure = [&](SText* text) {
			if (!text || !text->GetText()[0]) return;
			SIZE extent{};
			resource_text::Measure(g_pDevice->m_hDC, text->GetText(),
				static_cast<int>(strlen(text->GetText())), &extent);
			const float required = static_cast<float>(extent.cx) + 24.0f * RenderDevice::m_fUIScaleX;
			if (required > width) width = required;
		};
		measure(pFScene->m_pDescNameText);
		for (auto text : pFScene->m_pParamText) measure(text);
		for (auto text : pFScene->m_pSkillHelpText) measure(text);
		// SText font metrics are not populated before the first render, so
		// stack rows with the resource's native row pitch instead.
		float lineStep = pFScene->m_vecDescParamPos[1].y - pFScene->m_vecDescParamPos[0].y;
		if (lineStep < 8.0f * RenderDevice::m_fUIScaleY)
			lineStep = static_cast<float>(RenderDevice::m_nFontSize) + 4.0f * RenderDevice::m_fUIScaleY;
		if (width > g_pDevice->m_dwScreenWidth) width = static_cast<float>(g_pDevice->m_dwScreenWidth);
		pFScene->m_pDescPanel->SetSize(width, descPanelHeight);
		const float offset = (width - pFScene->m_fDescPanelWidth) / 2.0f;
		pFScene->m_pDescNameText->SetPos(pFScene->m_vecDescNamePos.x + offset, pFScene->m_vecDescNamePos.y);
		// Name, then the calculated skill data, then the description prose.
		float y = pFScene->m_vecDescNamePos.y + lineStep + 6.0f * RenderDevice::m_fUIScaleY;
		for (int i = 0; i < NUM_ITEM_DESC_PARAMS; ++i)
		{
			auto text = pFScene->m_pParamText[i];
			if (!text) continue;
			text->SetVisible(text->GetText()[0] != '\0');
			if (!text->GetText()[0]) continue;
			text->SetPos(pFScene->m_vecDescParamPos[i].x + offset, y);
			y += lineStep;
		}
		y += 6.0f * RenderDevice::m_fUIScaleY;
		for (auto text : pFScene->m_pSkillHelpText)
		{
			if (!text || !text->GetText()[0]) continue;
			// Centred across the whole tooltip, like the name and data rows.
			text->SetPos(0, y);
			text->SetSize(width, text->m_nHeight);
			y += lineStep;
		}
		descPanelHeight = y + 8.0f * RenderDevice::m_fUIScaleY;
	}
	pFScene->m_pDescPanel->SetHeight(descPanelHeight);
	const auto cursor = g_pCursor->GetPos();
	const auto origin = item_help_748::Position(cursor.x, cursor.y,
		pFScene->m_pDescPanel->m_nWidth, descPanelHeight,
		static_cast<float>(g_pDevice->m_dwScreenWidth), static_cast<float>(g_pDevice->m_dwScreenHeight),
		RenderDevice::m_fUIScaleY);
	pFScene->m_pDescPanel->SetRealPos(origin.x, origin.y);
}

int SGridControl::MouseOver(int nCellX, int nCellY, int bPtInRect)
{
	const auto eCursorStyle = g_pCursor->GetStyle();
	const bool bSkillBeltCrossHair =
		m_eGridType == TMEGRIDTYPE::GRID_SKILLB && eCursorStyle == ECursorStyle::TMC_CURSOR_CROSS_HAIR;
	if (eCursorStyle != ECursorStyle::TMC_CURSOR_HAND && !bSkillBeltCrossHair)
	{
		return MouseOverWithoutHandCursor(eCursorStyle, nCellX, nCellY);
	}

	m_dwEnableColor = 0;
	m_vecPickupedPos.x = 0;
	m_vecPickupedPos.y = 0;
	m_vecPickupedSize.x = 0;
	m_vecPickupedSize.y = 0;
	if (!bPtInRect && g_pCurrentScene->m_pDescPanel)
	{
		m_dwEnableColor = 0;
		return 0;
	}
	auto pFScene = static_cast<TMFieldScene*>(g_pCurrentScene);

	auto pItem = GetItem(nCellX, nCellY);
	auto pDescPanel = pFScene->m_pDescPanel;
	if (!pDescPanel || !pFScene->m_pParamText[11])
		return 2;
	pDescPanel->SetAlwaysOnTop(0);
	pDescPanel->SetVisible(0);

	// FUN_00435b13 creates exactly twelve native description rows (0..11).
	// Keep price/status text on the last real FieldScene2 control instead of
	// addressing the two tooltip rows introduced by TMProject 7.59.
	auto pParamText = pFScene->m_pParamText[11];
	pParamText->SetTextColor(0xFFFFFFFF);

	if (!pItem || !pDescPanel || !pItem->m_pItem)
		return 2;
	// SGridItem keeps a malformed wire item in its grid without drawing it. The
	// description reads ItemList rows, so only catalog items and the mix-help
	// rows (10000..11499) have a tooltip (C-35).
	{
		const int hoveredIndex = pItem->m_pItem->sIndex;
		const bool mixHelpRow = hoveredIndex >= 10000 &&
			hoveredIndex < static_cast<int>(_countof(g_pItemMixHelp));
		if (!mixHelpRow && !CatalogRow(hoveredIndex))
			return 2;
	}

	if (!IsSkill(pItem->m_pItem->sIndex))
	{
		// Restore the resource layout when leaving a compact skill tooltip.
		pDescPanel->SetSize(pFScene->m_fDescPanelWidth, pDescPanel->m_nHeight);
		if (pFScene->m_pDescNameText)
			pFScene->m_pDescNameText->SetPos(pFScene->m_vecDescNamePos.x, pFScene->m_vecDescNamePos.y);
		for (int i = 0; i < NUM_ITEM_DESC_PARAMS; ++i)
			if (auto text = pFScene->m_pParamText[i])
			{
				text->SetPos(pFScene->m_vecDescParamPos[i].x, pFScene->m_vecDescParamPos[i].y);
				text->SetVisible(1);
			}
		for (auto text : pFScene->m_pSkillHelpText)
			if (text) { text->SetVisible(0); text->SetText((char*)"", 0); }
	}


	float nPosX = 0.0f;
	float nPosY = 0.0f;

	auto vecCursorPos = g_pCursor->GetPos();
	auto vecDescPanelPos = pDescPanel->GetPos();

	if ((float)g_pDevice->m_dwScreenWidth <= ((float)(pDescPanel->m_nWidth / 2.0f) + vecCursorPos.x))
		nPosX = (float)g_pDevice->m_dwScreenWidth - pDescPanel->m_nWidth;
	else
		nPosX = vecCursorPos.x - (float)(pDescPanel->m_nWidth / 2.0f);

	if ((float)((g_pDevice->m_dwScreenHeight >> 1) - 30) <= vecCursorPos.y)
		nPosY = (float)(vecCursorPos.y - pDescPanel->m_nHeight) - (float)(10.0f * RenderDevice::m_fUIScaleY);
	else
		nPosY = (float)(30.0f * RenderDevice::m_fUIScaleY) + vecCursorPos.y;

	pDescPanel->SetRealPos(nPosX, nPosY);
	pDescPanel->SetVisible(1);

	if (pItem->m_pItem->sIndex >= 10000 && pItem->m_pItem->sIndex < 11500)
	{
		auto pDescNameText = pFScene->m_pDescNameText;
		pDescNameText->SetText(g_pItemMixHelp[pItem->m_pItem->sIndex].Name, 0);
		pDescNameText->SetTextColor(0x0FFAAAAFF);

		pFScene->m_pParamText[0]->SetText((char*)"                                 ", 0);
		pFScene->m_pParamText[1]->SetText((char*)"                                 ", 0);

		if (g_pItemMixHelp[pItem->m_pItem->sIndex].Color[0])
		{
			for (int i = 0; i < 9; ++i)
			{
				pFScene->m_pParamText[i + 2]->SetText((char*)"                                 ", 0);

				if (g_pItemMixHelp[pItem->m_pItem->sIndex].Help[i][0] != '\0')
				{
					pFScene->m_pParamText[i + 2]->SetTextColor(g_pItemMixHelp[pItem->m_pItem->sIndex].Color[i]);
					pFScene->m_pParamText[i + 2]->SetText(g_pItemMixHelp[pItem->m_pItem->sIndex].Help[i], 0);
				}
			}
		}

		SGridControl::m_pLastMouseOverItem = pItem;
		SGridControl::m_sLastMouseOverIndex = pItem->m_pItem->sIndex;
		return 1;
	}
	else if (pItem->m_pItem->sIndex == 3443)
	{
		int extractedResult{};
		const ExtractedFlow extractedFlow = DescribeItem3443(pItem, pParamText, extractedResult);
		if (extractedFlow == ExtractedFlow::Return)
			return extractedResult;
	}
	else if (pItem->m_pItem->sIndex == 3444)
	{
		int extractedResult{};
		const ExtractedFlow extractedFlow = DescribeItem3444(pFScene, pItem, pParamText, extractedResult);
		if (extractedFlow == ExtractedFlow::Return)
			return extractedResult;
	}

	SGridControl::m_pLastMouseOverItem = pItem;
	SGridControl::m_sLastMouseOverIndex = pItem->m_pItem->sIndex;

	int nSanc = BASE_GetItemSanc(pItem->m_pItem);
	unsigned int nItemPos = BASE_GetItemAbility(pItem->m_pItem, EF_POS);
	int nGuildId = nItemPos <= 1
		? BASE_GetItemAbility(pItem->m_pItem, EF_LWORDGUILD) | (BASE_GetItemAbility(pItem->m_pItem, EF_HWORDGUILD) << 8)
		: 0;

	auto pDescNameText = pFScene->m_pDescNameText;

	if (pDescNameText && nGuildId)
	{
		char szText[128]{};
		char src[128]{};

		strcat(szText, g_pItemList[pItem->m_pItem->sIndex].Name);
		if (nSanc > 0 && BASE_GetItemAbility(pItem->m_pItem, 17) > 0)
		{
			sprintf(src, " +%d", nSanc);
			strcat(szText, src);
		}

		pDescNameText->SetText(szText, 0);
		pDescNameText->SetTextColor(BASE_GetItemColor(pItem->m_pItem));
	}
	else if (pDescNameText)
	{
		DescribeItemName(pItem, pDescNameText, nSanc);
	}

	int nAddHP = BASE_GetItemAbility(pItem->m_pItem, 4);
	int nAddMP = BASE_GetItemAbility(pItem->m_pItem, 5);
	int nWeaponType = BASE_GetItemAbility(pItem->m_pItem, 21);
	int nClassType = BASE_GetItemAbility(pItem->m_pItem, 18);
	int nLineId = 0;
	if (nClassType & 1)
	{
		SGridControl::m_szParamString[23] = g_pMessageStringTable[106];
		SGridControl::m_szParamString[24] = g_pMessageStringTable[107];
		SGridControl::m_szParamString[25] = g_pMessageStringTable[108];
		SGridControl::m_szParamString[26] = g_pMessageStringTable[109];
	}
	else if (nClassType & 2)
	{
		SGridControl::m_szParamString[23] = g_pMessageStringTable[106];
		SGridControl::m_szParamString[24] = g_pMessageStringTable[110];
		SGridControl::m_szParamString[25] = g_pMessageStringTable[111];
		SGridControl::m_szParamString[26] = g_pMessageStringTable[112];
	}
	else if (nClassType & 4)
	{
		SGridControl::m_szParamString[23] = g_pMessageStringTable[106];
		SGridControl::m_szParamString[24] = g_pMessageStringTable[113];
		SGridControl::m_szParamString[25] = g_pMessageStringTable[114];
		SGridControl::m_szParamString[26] = g_pMessageStringTable[115];
	}
	else if (nClassType & 8)
	{
		SGridControl::m_szParamString[23] = g_pMessageStringTable[106];
		SGridControl::m_szParamString[24] = g_pMessageStringTable[133];
		SGridControl::m_szParamString[25] = g_pMessageStringTable[134];
		SGridControl::m_szParamString[26] = g_pMessageStringTable[135];
	}
	if (nClassType == 255)
	{
		SGridControl::m_szParamString[23] = g_pMessageStringTable[95];
		SGridControl::m_szParamString[24] = g_pMessageStringTable[96];
		SGridControl::m_szParamString[25] = g_pMessageStringTable[97];
		SGridControl::m_szParamString[26] = g_pMessageStringTable[98];
	}

	auto pMobData = &g_pObjectManager->m_stMobData;

	unsigned int dwColor = 0;
	if (BASE_CanEquip(pItem->m_pItem, &pMobData->CurrentScore, -1, pMobData->Equip[0].sIndex, pMobData->Equip,
		g_pObjectManager->SelectedCharFaceIndex(), pMobData->HasSoulSkill()))
	{
		dwColor = 0x0FFFFFFF;
	}
	else
		dwColor = 0xFFFF0000;

	// FieldScene2.bin exposes only the twelve rows recovered from FUN_00435b13.
	for (int l = 0; l < NUM_ITEM_DESC_PARAMS; ++l)
		pFScene->m_pParamText[l]->SetText((char*)"", 0);

	if (pItem->m_pItem->sIndex >= 10000)
		return 0;

	for (auto text : pFScene->m_pSkillHelpText)
		if (text) { text->SetVisible(0); text->SetText((char*)"", 0); }
	const bool timedMount = IsTimedMountTooltip(pItem->m_pItem->sIndex);
	if (!timedMount && pItem->m_pItem->sIndex >= 0 && pItem->m_pItem->sIndex < _countof(g_pItemHelp)
		&& g_pItemHelp[pItem->m_pItem->sIndex].Color[0])
	{
		// FUN_00418828 places the nine help lines in native rows 2..10.
		int nId = item_help_748::FirstTooltipRow;
		for (int m = 0; m < item_help_748::Rows; ++m)
		{
			if (strcmp(g_pItemHelp[pItem->m_pItem->sIndex].Help[m], ""))
			{
				auto text = IsSkill(pItem->m_pItem->sIndex)
					? pFScene->m_pSkillHelpText[m] : pFScene->m_pParamText[nId];
				if (text)
				{
					text->SetTextColor(g_pItemHelp[pItem->m_pItem->sIndex].Color[m]);
					text->SetText(g_pItemHelp[pItem->m_pItem->sIndex].Help[m], 0);
					text->SetVisible(1);
				}

			}
			++nId;
		}
	}

	char szDesc[128]{};
	const auto* catalog = CatalogRow(pItem->m_pItem->sIndex);
	const int nGrade = catalog ? catalog->nGrade : 0;
	struct BonusRow { char text[128]; unsigned int color; } bonusRows[6]{};
	int bonusRowCount = 0;
	const auto addBonusRow = [&](const char* text, unsigned int color) {
		if (bonusRowCount == _countof(bonusRows)) return;
		auto& row = bonusRows[bonusRowCount++];
		strcpy_s(row.text, text);
		row.color = color;
	};
	item_bonus_text::ForEachCombat(pItem->m_pItem, addBonusRow);
	if (nItemPos > 1 && !(nItemPos & 0x4000))
	{
		int gemValues[4]{};
		constexpr int baseGemValues[]{8, 40, 2, 40};
		if (nGrade >= 5 && nGrade <= 8)
			gemValues[nGrade - 5] = baseGemValues[nGrade - 5];
		const int raw = BASE_GetSancEffValue(*pItem->m_pItem);
		if (raw >= 230 && raw <= 253)
		{
			const int gem = (raw - 230) % 4;
			const int scale = gem % 2 == 0 ? 1 : (raw - 230) / 4 + 1;
			gemValues[gem] += baseGemValues[gem] * scale;
		}
		for (int gem = 0; gem < 4; ++gem)
		{
			if (!gemValues[gem]) continue;
			const char* label = g_pMessageStringTable[195 + gem];
			if (gem % 2 == 0) sprintf_s(szDesc, label, gemValues[gem]);
			else sprintf_s(szDesc, "%s : %d", label, gemValues[gem]);
			addBonusRow(szDesc, 0xFF88AAFF);
		}
	}
	if (IsSkill(pItem->m_pItem->sIndex) == 1)
	{
		DescribeSkillItem(pItem, pFScene, dwColor, nLineId, szDesc);
	}
	else if (nightmare_tooltip::IsTicket(pItem->m_pItem->sIndex))
	{
		const auto now = timeGetTime();
		if (nightmare_tooltip::ShouldRequestTime(pFScene->m_nightmareReplyTime, now,
			pFScene->m_dwNightmareRequestTime, pFScene->m_hasNightmareRequest))
		{
			MSG_MessageWhisper msg{};
			msg.Header.ID = g_pObjectManager->m_dwCharID;
			msg.Header.Type = MSG_MessageWhisper_Opcode;
			strcpy_s(msg.MobName, "nig");
			pFScene->m_dwNightmareRequestTime = now;
			pFScene->m_hasNightmareRequest = true;
			SendOneMessage(reinterpret_cast<char*>(&msg), sizeof(msg));
		}
		const auto seconds = nightmare_tooltip::ClockSeconds(pFScene->m_nightmareReplyTime,
			pFScene->m_nightmareReplySeconds, now);
		pFScene->m_nightmareDisplayedSecond = seconds;
		if (!seconds)
		{
			SetTooltipRow(pFScene, nLineId++, LoadingTooltipText(), 0xFFFFFFAA);
		}
		else
		{
			const auto itemIndex = pItem->m_pItem->sIndex;
			const bool longCycle = itemIndex == 3328 || itemIndex == 3329;
			const unsigned int cycle = longCycle ? 1800 : 1200;
			unsigned int offset = 0;
			if (itemIndex == 3325 || itemIndex == 3391)
				offset = 300;
			else if (itemIndex == 3326 || itemIndex == 3392)
				offset = 600;
			const unsigned int left = cycle - *seconds % cycle + offset;
			const unsigned int minutes = left / 60 % (cycle / 60);
			if (minutes >= cycle / 60 - 4)
			{
				SetTooltipRow(pFScene, nLineId++, "0 : 0", 0xFFFFFFAA);
				SetTooltipRow(pFScene, nLineId++, g_pMessageStringTable[280], 0xFFFFFFFF);
			}
			else
			{
				sprintf_s(szDesc, "%02u : %02u", minutes, left % 60);
				SetTooltipRow(pFScene, nLineId++, szDesc, 0xFFAAFFAA);
				SetTooltipRow(pFScene, nLineId++, g_pMessageStringTable[281], 0xFFAAFFAA);
			}
		}
	}
	else if (pItem->m_pItem->sIndex >= 3000 && pItem->m_pItem->sIndex <= 3015
		|| pItem->m_pItem->sIndex >= 3050 && pItem->m_pItem->sIndex <= 3099)
	{
		auto itemEffect = pItem->m_pItem->stEffect;

		unsigned char date = 0;
		unsigned char year = 0;
		unsigned char month = 0;
		for (int i = 0; i < 3; ++i)
		{
			switch (itemEffect[i].cEffect)
			{
			case EF_DATE:
				date = (unsigned char)itemEffect[i].cValue;
				break;
			case EF_YEAR:
				year = (unsigned char)itemEffect[i].cValue;
				break;
			case EF_MONTH:
				month = (unsigned char)itemEffect[i].cValue;
				break;
			}
		}

		char formattedDate[128]{};
		char formattedYear[128]{};
		char formattedMonth[128]{};

		if (date)
			sprintf(formattedDate, g_pMessageStringTable[291], date);
		else
			sprintf(formattedDate, "");
		if (year)
			sprintf(formattedYear, g_pMessageStringTable[297], year + 2000);
		else
			sprintf(formattedYear, "");
		if (month)
			sprintf(formattedMonth, g_pMessageStringTable[296], month);
		else
			sprintf(formattedMonth, "");

		char timeTypeStr[128]{};
		sprintf(timeTypeStr, g_pMessageStringTable[298], 0);
		sprintf(szDesc, "%s %s %s %s 0%s", g_pMessageStringTable[299], formattedYear, formattedMonth, formattedDate, timeTypeStr);

		SetTooltipRow(pFScene, nLineId, szDesc, 0xFFFFFFAA);
		++nLineId;

		for (int i = 1; i < 49; ++i)
		{
			int add = BASE_GetStaticItemAbility(pItem->m_pItem, dwEFParam[i]);
			if (dwEFParam[i] == 2 && BASE_GetItemAbility(pItem->m_pItem, 17) != 32)
			{
				sprintf(szDesc, "%s : %d", SGridControl::m_szParamString[i], add);
				SetTooltipRow(pFScene, nLineId, szDesc, 0xFFFFFFFF);
				++nLineId;
			}
		}
	}
	else if (pItem->m_pItem->sIndex >= 3900 && pItem->m_pItem->sIndex < 3980)
	{
		DescribeTimedItem(pItem, pFScene, nLineId, szDesc);
	}
	else if (pItem->m_pItem->sIndex >= 4106 && pItem->m_pItem->sIndex < 4110)
	{
		// Yeah!
	}
	else if (pItem->m_pItem->sIndex == 4147)
	{
		return DescribeItem4147(nLineId, pFScene, pItem, szDesc);
	}
	else
	{
		DescribeGeneralItem(pItem, pFScene, dwColor, nItemPos, nLineId, nWeaponType, pMobData, szDesc,
			NUM_ITEM_DESC_PARAMS - bonusRowCount);
	}

	for (int i = 0; i < bonusRowCount; ++i)
		SetTooltipRow(pFScene, nLineId++, bonusRows[i].text, bonusRows[i].color);

	if (nGrade == 9 || nGrade == 10 || (nGrade >= 20 && nGrade <= 22) || nGrade == 25 || nGrade == 26)
	{
		int sancCalc = 10;

		if (nGrade >= 20)
			sancCalc = 15;
		if (nGrade >= 23)
			sancCalc = 30;
		if (nGrade >= 26)
			sancCalc = 40;

		int otherSancCalc = nSanc * sancCalc / 10;
		if (nSanc >= 9)
			otherSancCalc = sancCalc;

		switch (nGrade)
		{
		case 9:
			sprintf(szDesc, "%s : %d", g_pMessageStringTable[196], otherSancCalc + sancCalc);
			break;
		case 10:
			sprintf(szDesc, "%s : %d", g_pMessageStringTable[198], otherSancCalc + sancCalc);
			break;
		case 20:
			sprintf(szDesc, "%s : %d", g_pMessageStringTable[196], otherSancCalc + sancCalc);
			break;
		case 21:
			sprintf(szDesc, "%s : %d", g_pMessageStringTable[198], otherSancCalc + sancCalc);
			break;
		case 22:
			sprintf(szDesc, "%s : %d", g_pMessageStringTable[196], otherSancCalc + sancCalc);
			SetTooltipRow(pFScene, nLineId, szDesc, 0xFF88AAFF);
			++nLineId;
			sprintf(szDesc, "%s : %d", g_pMessageStringTable[198], otherSancCalc + sancCalc);
			break;
		case 24:
			sprintf(szDesc, "%s : %d", g_pMessageStringTable[196], otherSancCalc + sancCalc);
			break;
		case 25:
			sprintf(szDesc, "%s : %d", g_pMessageStringTable[196], otherSancCalc + sancCalc);
			SetTooltipRow(pFScene, nLineId, szDesc, 0xFF88AAFF);
			++nLineId;
			sprintf(szDesc, "%s : %d", g_pMessageStringTable[198], otherSancCalc + sancCalc);
			break;
		case 26:
			sprintf(szDesc, "%s : %d", g_pMessageStringTable[196], otherSancCalc + sancCalc);
			SetTooltipRow(pFScene, nLineId, szDesc, 0xFF88AAFF);
			++nLineId;
			sprintf(szDesc, "%s : %d", g_pMessageStringTable[198], otherSancCalc + sancCalc);
			break;
		}

		SetTooltipRow(pFScene, nLineId, szDesc, 0xFF88AAFF);
		++nLineId;
	}

	if (timedMount)
	{
		auto& help = g_pItemHelp[pItem->m_pItem->sIndex];
		for (int row = 0; row < item_help_748::Rows && nLineId < NUM_ITEM_DESC_PARAMS - 1; ++row)
			if (help.Help[row][0])
				SetTooltipRow(pFScene, nLineId++, help.Help[row], help.Color[row]);
	}

	if (!pParamText)
		return 1;

	if (m_eGridType != TMEGRIDTYPE::GRID_SHOP)
	{
		return DescribeOutsideShop(pItem, pParamText);
	}



	const int itemIndex = pItem->m_pItem->sIndex;
	int nItemPrice = WYD748_IsValidItemIndex(static_cast<short>(itemIndex))
		? g_pItemList[itemIndex].nPrice : 0;
	if (!pFScene->m_premiumShop.Open && pFScene->m_nIsMP == 0) {
		const auto& character = g_pObjectManager->m_stMobData;
		nItemPrice = huntress_merchant_quote::PurchaseBase(nItemPrice, character.Class,
			character.LearnedSkill[0], character.CurrentScore.Mastery[2]);
	}
	char szText[128]{};

	// FUN_00418828 in WYD.exe 7.48 has exactly three shop-price modes: the
	// fixed 1% tax group, MP, and Gold plus the current kingdom tax.  Removing
	// later donate/coupon/repurchase branches keeps the displayed amount equal
	// to the value used by native BuyItem and by the 7.48 server protocol.
	if (pFScene->m_premiumShop.Open)
	{
		// Premium shop cells are priced in donate by 0x7F20, not by ItemList.
		const int slot = CompactBuyShopSlot(pItem->m_nCellIndexX + 9 * pItem->m_nCellIndexY);
		sprintf_s(szText, ui_text::RowOr(g_UIString, ui_text::kNellDonatePrice, "Price: %u Donate"),
			pFScene->m_premiumShop.PriceAt(slot));
	}
	else if (itemIndex == 4010 || itemIndex == 4011 ||
		(itemIndex >= 4026 && itemIndex <= 4029))
	{
		sprintf(szText, g_pMessageStringTable[57], nItemPrice + nItemPrice / 100);
		tooltip_text::Append(szText, " (%s:%d%%)", g_pMessageStringTable[146], 1);
	}
	else if (pFScene->m_nIsMP == 1)
	{
		sprintf(szText, g_pMessageStringTable[385], nItemPrice);
	}
	else
	{
		const int taxPrice = static_cast<int>(static_cast<float>(nItemPrice)
			* (static_cast<float>(g_pObjectManager->m_nTax) / 100.0f));
		sprintf(szText, g_pMessageStringTable[57], nItemPrice + taxPrice);
		tooltip_text::Append(szText, " (%s:%d%%)", g_pMessageStringTable[146],
			g_pObjectManager->m_nTax);
	}

	pParamText->SetText(szText, 0);
	return 1;
}

// Extracted from SGridControl::MouseOver; behavior is unchanged.
int SGridControl::MouseOverWithoutHandCursor(const ECursorStyle& eCursorStyle, int& nCellX, int& nCellY)
{
	// A stale enable color must not remain visible after the cursor releases
	// its item or changes mode outside the native pickup flow.
	m_dwEnableColor = 0;
	if (eCursorStyle == ECursorStyle::TMC_CURSOR_PICKUP && g_pCursor->m_pAttachedItem)
	{
		auto pDescPanel = g_pCurrentScene->m_pDescPanel;
		if (pDescPanel)
			pDescPanel->SetVisible(0);

		m_vecPickupedPos.x = nCellX;
		m_vecPickupedPos.y = nCellY;
		m_vecPickupedSize.x = g_pCursor->m_pAttachedItem->m_nCellWidth;
		m_vecPickupedSize.y = g_pCursor->m_pAttachedItem->m_nCellHeight;

		if (m_vecPickupedSize.x < 0 || m_vecPickupedSize.x > 16)
			return 2;
		if (m_vecPickupedSize.y < 0 || m_vecPickupedSize.y > 16)
			return 2;

		auto pFScene = static_cast<TMFieldScene*>(g_pCurrentScene);

		// Only the native 7.48 Carry and Cargo controls can clip a dragged item
		// against their visible bounds; later-client page controls do not exist.
		if (pFScene->m_pGridInv == this || pFScene->m_pCargoGrid == this)
		{
			IVector2 vecGrid;
			vecGrid.x = m_vecPickupedSize.x + nCellX;
			vecGrid.y = m_vecPickupedSize.y + nCellY;

			if (vecGrid.x > m_nColumnGridCount)
				m_vecPickupedSize.x -= vecGrid.x - m_nColumnGridCount;
			if (vecGrid.y > m_nRowGridCount)
				m_vecPickupedSize.y -= vecGrid.y - m_nRowGridCount;
		}

		if (CanChangeItem(g_pCursor->m_pAttachedItem, nCellX, nCellY, 1))
			m_dwEnableColor = 0x330000FF;
		else if (m_eGridType == TMEGRIDTYPE::GRID_SHOP)
			m_dwEnableColor = 0x330000FF;
		else if (m_eGridType == TMEGRIDTYPE::GRID_SKILLB)
			m_dwEnableColor = 0x33FF0000;
		else
		{
			auto pItem = GetItem(nCellX, nCellY);
			int nSrcVolatile = BASE_GetItemAbility(g_pCursor->m_pAttachedItem->m_pItem, 38);

			int nSanc = 0;
			int nGrade = 0;
			int nUnique = 0;

			if (pItem && pItem->m_pItem)
			{
				nSanc = BASE_GetItemSanc(pItem->m_pItem);
				if (const auto row = CatalogRow(pItem->m_pItem->sIndex))
				{
					nGrade = row->nGrade;
					nUnique = row->nUnique;
				}
			}

			int nDstVolatile = -1;
			if (pItem)
				nDstVolatile = BASE_GetItemAbility(pItem->m_pItem, 38);

			int nCheckType = CheckType(m_eItemType, m_eGridType);
			int nCheckPos = CheckPos(m_eItemType);

			if ((nSrcVolatile >= 4 && nSrcVolatile <= 6 || nSrcVolatile >= 90 && nSrcVolatile < 95 ||
				nSrcVolatile == 9 || nSrcVolatile == 15 || nSrcVolatile == 16 || nSrcVolatile == 179) &&
				!nDstVolatile && !nCheckType && pItem)
			{
				m_dwEnableColor = 0x3300FF00;
			}
			else if (nSrcVolatile >= 180 && nSrcVolatile <= 183 && !nDstVolatile && !nCheckType && pItem)
			{
				m_dwEnableColor = 0x33FF0000;

				if (nSanc > 9 && (m_eItemType == TMEITEMTYPE::ITEMTYPE_HELM || m_eItemType == TMEITEMTYPE::ITEMTYPE_COAT ||
					m_eItemType == TMEITEMTYPE::ITEMTYPE_PANTS || m_eItemType == TMEITEMTYPE::ITEMTYPE_GLOVES || m_eItemType == TMEITEMTYPE::ITEMTYPE_BOOTS ||
					// WYD-Go: a +10/+11 earring (Lac) also takes a gem.
					m_eItemType == TMEITEMTYPE::ITEMTYPE_RING || nUnique == 51) ||
					nGrade >= 5 && nGrade <= 8 && (m_eItemType == TMEITEMTYPE::ITEMTYPE_LEFT || m_eItemType == TMEITEMTYPE::ITEMTYPE_RIGHT &&
						nUnique == 51))
				{
					m_dwEnableColor = 0x3300FF00;
				}
			}
			else if (nSrcVolatile == 186 && !nDstVolatile && !nCheckType && pItem)
			{
				m_dwEnableColor = 0x33FF0000;
				// Dye only paints the armor set; the server rejects shields,
				// weapons, capes and accessories (wydgo748 isArmorSetPiece).
				if (m_eItemType == TMEITEMTYPE::ITEMTYPE_HELM || m_eItemType == TMEITEMTYPE::ITEMTYPE_COAT ||
					m_eItemType == TMEITEMTYPE::ITEMTYPE_PANTS || m_eItemType == TMEITEMTYPE::ITEMTYPE_GLOVES ||
					m_eItemType == TMEITEMTYPE::ITEMTYPE_BOOTS)
				{
					m_dwEnableColor = 0x3300FF00;
				}
			}
			else if (nSrcVolatile >= 235 && nSrcVolatile <= 238 && !nDstVolatile && !nCheckType && pItem)
			{
				m_dwEnableColor = 0x33FF0000;
				if (nSanc >= 11 &&
					(m_eItemType == TMEITEMTYPE::ITEMTYPE_COAT || m_eItemType == TMEITEMTYPE::ITEMTYPE_PANTS ||
						m_eItemType == TMEITEMTYPE::ITEMTYPE_GLOVES || m_eItemType == TMEITEMTYPE::ITEMTYPE_BOOTS || nUnique == 51)
					|| nGrade >= 5 && nGrade <= 8 &&
					(m_eItemType == TMEITEMTYPE::ITEMTYPE_LEFT || m_eItemType == TMEITEMTYPE::ITEMTYPE_RIGHT && nUnique == 51))
				{
					m_dwEnableColor = 0x3300FF00;
				}
			}
			else if (nSrcVolatile == 241 && pItem)
			{
				m_dwEnableColor = 0x33FF0000;
				if (nDstVolatile == 16)
					m_dwEnableColor = 0x3300FF00;
			}
			else if (nSrcVolatile >= 239 && nSrcVolatile <= 240 && pItem)
			{
				m_dwEnableColor = 0x33FF0000;
				if (m_eItemType == TMEITEMTYPE::ITEMTYPE_HELM || m_eItemType == TMEITEMTYPE::ITEMTYPE_COAT ||
					m_eItemType == TMEITEMTYPE::ITEMTYPE_PANTS || m_eItemType == TMEITEMTYPE::ITEMTYPE_GLOVES ||
					m_eItemType == TMEITEMTYPE::ITEMTYPE_BOOTS || m_eItemType == TMEITEMTYPE::ITEMTYPE_RIGHT &&
					BASE_GetItemAbility(pItem->m_pItem, 21) <= 0)
				{
					m_dwEnableColor = 0x3300FF00;
				}
			}
			else if (nSrcVolatile == 190 && pItem && !nCheckType)
			{
				m_dwEnableColor = 0x33FF0000;

				unsigned int nItemPos = BASE_GetItemAbility(pItem->m_pItem, 17);
				m_vecPickupedPos.x = pItem->m_nCellIndexX;
				m_vecPickupedPos.y = pItem->m_nCellIndexY;
				m_vecPickupedSize.x = pItem->m_nCellWidth;
				m_vecPickupedSize.y = pItem->m_nCellHeight;

				if (nItemPos == 2 || nItemPos == 4 || nItemPos == 8 || nItemPos == 16 || nItemPos == 32)
				{
					auto pSrcItemId = (g_pCursor->m_pAttachedItem->m_pItem->sIndex - 4016) % 5 + 1;
					int nRefLevel = BASE_GetItemAbility(pItem->m_pItem, 87);
					if (pSrcItemId == nRefLevel && nSanc < 10)
						m_dwEnableColor = 0x330000FF;
				}
			}
			else
			{
				m_dwEnableColor = 0x33FF0000;
			}
		}

		if (nCellX < 0 || nCellX >= m_nColumnGridCount || nCellY < 0 || nCellY >= m_nRowGridCount)
			m_dwEnableColor = 0;
	}
	return 2;

}

ExtractedFlow SGridControl::DescribeItem3443(SGridControlItem*& pItem, SText*& pParamText, int& extractedResult)
{
	const auto id = FilledCapsuleId(*pItem->m_pItem);
	if (!id)
		return ExtractedFlow::Next;

	auto& scene = *static_cast<TMFieldScene*>(g_pCurrentScene);
	if (m_pLastMouseOverItem != pItem || m_sLastMouseOverIndex != 3443 || scene.m_capsuleHoverId != id)
	{
		scene.m_capsuleTooltipInfo = {};
		scene.m_capsuleHoverId = id;
	}
	m_pLastMouseOverItem = pItem;
	m_sLastMouseOverIndex = pItem->m_pItem->sIndex;
	scene.m_capsuleTooltipDirty = false;

	for (auto* row : scene.m_pParamText)
		if (row)
			row->SetText(const_cast<char*>(""), 0);
	if (scene.m_pDescNameText)
	{
		scene.m_pDescNameText->SetText(g_pItemList[3443].Name, 0);
		scene.m_pDescNameText->SetTextColor(0xFFFFFFAA);
	}

	if (scene.m_capsuleTooltipInfo.CIndex == id)
		UpdateCapsuleInfo(scene.m_capsuleTooltipInfo);
	else
	{
		SetTooltipRow(&scene, 0, LoadingTooltipText(), 0xFFFFFFAA);
		const auto now = timeGetTime();
		if (scene.m_pMyHuman && CapsuleQueryDue(scene, id, now))
		{
			auto& requests = scene.m_capsuleTooltipQueries;
			for (auto it = requests.begin(); it != requests.end();)
			{
				if (now - it->second.attemptedAt >= kCapsuleReplyTimeoutMs)
					it = requests.erase(it);
				else
					++it;
			}
			MSG_STANDARDPARM request{};
			request.Header.Type = MSG_RequestCapsuleInfo_Opcode;
			request.Header.ID = scene.m_pMyHuman->m_dwID;
			request.Parm = id;
			const bool queued = QueueClientPacket(reinterpret_cast<char*>(&request), sizeof(request));
			requests[id] = { now, queued };
		}
	}

	char price[128]{};
	if (pParamText && AutoSellShowPrice(price))
		pParamText->SetText(price, 0);
	extractedResult = 1;
	return ExtractedFlow::Return;
}

// Extracted from SGridControl::MouseOver; behavior is unchanged.
ExtractedFlow SGridControl::DescribeItem3444(TMFieldScene*& pFScene, SGridControlItem*& pItem, SText*& pParamText, int& extractedResult)
{
	unsigned char nEFV1 = (unsigned char)pItem->m_pItem->stEffect[0].cValue;
	unsigned char nEFV2 = (unsigned char)pItem->m_pItem->stEffect[1].cValue;

	int nItemId = nEFV2 + (nEFV1 << 8);
	// The packed item ID comes from item effect bytes (0..65535). An ID outside
	// ItemList keeps the ordinary 3444 description (A27-04).
	const STRUCT_ITEMLIST* pPackedRow = nItemId ? CatalogRow(nItemId) : nullptr;
	if (pPackedRow)
	{
		auto pDescNameText = pFScene->m_pDescNameText;

		char Buffer[128]{};
		sprintf(Buffer, "%s", g_pItemList[3444].Name);

		pDescNameText->SetText(Buffer, 0);
		pDescNameText->SetTextColor(0x0FFFFFFAA);

		int nId = 0;
		pFScene->m_pParamText[nId]->SetText(const_cast<char*>(pPackedRow->Name), 0);
		pFScene->m_pParamText[nId]->SetTextColor(0x0FFFFBBFF);
		++nId;

		while (nId < NUM_ITEM_DESC_PARAMS)
		{
			pFScene->m_pParamText[nId]->SetText((char*)"", 0);
			pFScene->m_pParamText[nId]->SetTextColor(0x0FFFFBBFF);
			++nId;
		}

		// The native 7.48 tooltip reserves its final row for the item price.
		nId = NUM_ITEM_DESC_PARAMS - 1;
		int nPrice = pPackedRow->nPrice;
		if (!pFScene->m_premiumShop.Open && pFScene->m_nIsMP == 0) {
			const auto& character = g_pObjectManager->m_stMobData;
			nPrice = huntress_merchant_quote::PurchaseBase(nPrice, character.Class,
				character.LearnedSkill[0], character.CurrentScore.Mastery[2]);
		}

		auto vecPos = pFScene->m_pMyHuman->m_vecPosition;

		char szStrPrice[128]{};
		if (nItemId == 4010 || nItemId == 4011 || nItemId >= 4026 && nItemId <= 4029)
		{
			sprintf(szStrPrice, g_pMessageStringTable[57], nPrice + nPrice / 100);
			tooltip_text::Append(szStrPrice, " (%s:%d%%)", g_pMessageStringTable[146], 1);
		}
		else
		{
			float fTax = (float)g_pObjectManager->m_nTax / 100.0f;
			float fFinalPrice = (float)nPrice * fTax;

			if (pFScene->m_nIsMP == 2)
			{
				sprintf(szStrPrice, g_pMessageStringTable[487], nPrice);
			}
			else if (pFScene->m_nIsMP == 1)
			{
				sprintf(szStrPrice, g_pMessageStringTable[385], nPrice);
			}
			else
			{
				sprintf(szStrPrice, g_pMessageStringTable[57], nPrice + (int)fFinalPrice);
				tooltip_text::Append(szStrPrice, " (%s:%d%%)", g_pMessageStringTable[146], g_pObjectManager->m_nTax);
			}
		}

		pFScene->m_pParamText[nId]->SetText(szStrPrice, 0);
		pFScene->m_pParamText[nId]->SetTextColor(0xFFFFFFFF);
		if (pParamText)
		{
			char Price[128]{};
			if (AutoSellShowPrice(Price))
				pParamText->SetText(Price, 0);
		}
		{ extractedResult = 1; return ExtractedFlow::Return; }
	}
	return ExtractedFlow::Next;
}

// Extracted from SGridControl::MouseOver; behavior is unchanged.
int SGridControl::DescribeItem4147(int& nLineId, TMFieldScene*& pFScene, SGridControlItem*& pItem, char (&szDesc)[128])
{
	int match = 0;
	int scoreA = 0;
	int scoreB = 0;
	for (int i = 0; i < 3; ++i)
	{
		switch (pItem->m_pItem->stEffect[i].cEffect)
		{
		case 64:
			match = pItem->m_pItem->stEffect[i].cValue;
			break;
		case 65:
			scoreA = pItem->m_pItem->stEffect[i].cValue;
			break;
		case 66:
			scoreB = pItem->m_pItem->stEffect[i].cValue;
			break;
		}
	}

	if (match > 0 && nLineId < NUM_ITEM_DESC_PARAMS)
	{
		sprintf_s(szDesc, "Match: %d", match);
		SetTooltipRow(pFScene, nLineId++, szDesc, 0xFFFFFFAA);
	}
	if (match > 0 && nLineId < NUM_ITEM_DESC_PARAMS)
	{
		sprintf_s(szDesc, "Team A score: %d", scoreA);
		SetTooltipRow(pFScene, nLineId++, szDesc, 0xFFFFFFFF);
	}
	if (match > 0 && nLineId < NUM_ITEM_DESC_PARAMS)
	{
		sprintf_s(szDesc, "Team B score: %d", scoreB);
		SetTooltipRow(pFScene, nLineId++, szDesc, 0xFFFFFFFF);
	}
	return 1;

}

// Extracted from SGridControl::MouseOver; behavior is unchanged.
int SGridControl::DescribeOutsideShop(SGridControlItem*& pItem, SText*& pParamText)
{
	if (m_eGridType == TMEGRIDTYPE::GRID_SELL)
	{
		const auto scene = static_cast<TMFieldScene*>(g_pCurrentScene);
		const bool hellStore = scene && scene->m_pHellgateStore && scene->m_pHellgateStore->IsVisible();
		const auto shop = scene ? (hellStore ? scene->m_pGridHellStore : scene->m_pGridShop) : nullptr;
		const int nPrice = WYD748_MerchantSalePrice(scene, *pItem->m_pItem, shop ? shop->m_dwMerchantID : 0);
		char szText[128]{};
		sprintf(szText, g_pMessageStringTable[58], nPrice);
		pParamText->SetText(szText, 0);
	}
	else if (m_eGridType == TMEGRIDTYPE::GRID_SKILLM)
	{
		int nSkillPoint = g_pSpell[g_pItemList[pItem->m_pItem->sIndex].nIndexTexture].SkillPoint;
		char szText[128]{};

		// Skill-book affordability must compare against the uint32 counter
		// received from WYD-Go, not STRUCT_MOB's signed-short projection.
		if ((unsigned int)nSkillPoint > g_pObjectManager->m_stMobData.CurrentScore.SkillPts)
			pParamText->SetTextColor(0xFFFF0000);

		sprintf(szText, g_pMessageStringTable[59], nSkillPoint);
		pParamText->SetText(szText, 0);
	}



	else if (m_eGridType == TMEGRIDTYPE::GRID_TRADEMY2 || m_eGridType == TMEGRIDTYPE::GRID_TRADEOP)
	{
		char szText[128]{};
		if (AutoSellShowPrice(szText))
			pParamText->SetText(szText, 0);
	}
	else if (pItem->m_pItem->sIndex >= 666 && pItem->m_pItem->sIndex < 672)
	{
		int nSkillPoint = g_pSpell[pItem->m_pItem->sIndex - 570].SkillPoint;
		char szText[128]{};
		sprintf(szText, g_pMessageStringTable[59], nSkillPoint);
		pParamText->SetText(szText, 0);
	}
	else
	{
		pParamText->SetText((char*)"", 0);
	}
	return 1;

}


// Extracted from SGridControl::MouseOver; behavior is unchanged.
void SGridControl::DescribeItemName(SGridControlItem*& pItem, SText*& pDescNameText, int& nSanc)
{
	char szText[128]{};
	unsigned int nItemPos = BASE_GetItemAbility(pItem->m_pItem, 17);

	if (pItem->m_pItem->sIndex == 411 ||
		pItem->m_pItem->sIndex >= 400 && pItem->m_pItem->sIndex <= 409 ||
		pItem->m_pItem->sIndex >= 428 && pItem->m_pItem->sIndex <= 435 ||
		pItem->m_pItem->sIndex >= 680 && pItem->m_pItem->sIndex <= 691)
	{
		sprintf(szText, "%s", g_pItemList[pItem->m_pItem->sIndex].Name);
		pDescNameText->SetText(szText, 0);
		pDescNameText->SetTextColor(0xFFAAAAFF);
	}
	else if (pItem->m_pItem->sIndex == 412 || pItem->m_pItem->sIndex == 413 || pItem->m_pItem->sIndex == 4141 ||
		pItem->m_pItem->sIndex == 419 || pItem->m_pItem->sIndex == 420 ||
		nSanc > 0 && nItemPos == 0)
	{
		sprintf(szText, "%s", g_pItemList[pItem->m_pItem->sIndex].Name);
		pDescNameText->SetText(szText, 0);
		pDescNameText->SetTextColor(0xFFFFFFAA);
	}
	else if (!BASE_CanRefine(pItem->m_pItem) && nItemPos && nItemPos != (int)TMEITEMTYPE::ITEMTYPE_MOUNT)
	{
		sprintf(szText, g_pMessageStringTable[48], g_pItemList[pItem->m_pItem->sIndex].Name);

		int nRefLevel = BASE_GetItemAbility(pItem->m_pItem, 87) + 64;
		if (nRefLevel >= 65)
			tooltip_text::Append(szText, " [%c]", nRefLevel);

		pDescNameText->SetText(szText, 0);
		pDescNameText->SetTextColor(BASE_GetItemColor(pItem->m_pItem));
	}
	else if (nSanc > 0 && nItemPos > 0)
	{
		// g_pSuccessRate has ten entries; +9 and higher show no invented percentage (A27-02).
		int nSancSuccess = refine_tooltip::SuccessPercent(
			BASE_GetItemSancSuccess(pItem->m_pItem), nSanc, g_pSuccessRate);
		int nRefLevel = BASE_GetItemAbility(pItem->m_pItem, 87) + 64;

		if (nRefLevel >= 65)
		{
			if (nSancSuccess <= 0)
				sprintf(szText, "%s +%d [%c]", g_pItemList[pItem->m_pItem->sIndex].Name, nSanc, nRefLevel);
			else
				sprintf(szText, "%s + %d (+%d%%) [%c]", g_pItemList[pItem->m_pItem->sIndex].Name, nSanc, nSancSuccess, nRefLevel);

			if (pItem->m_pItem->sIndex >= 2390 && pItem->m_pItem->sIndex <= 2419)
				sprintf(szText, "%s +%d (%d)", g_pItemList[pItem->m_pItem->sIndex].Name, nSanc, pItem->m_pItem->stEffect[1].cValue);
		}
		else
		{
			if (nSancSuccess <= 0)
				sprintf(szText, "%s +%d", g_pItemList[pItem->m_pItem->sIndex].Name, nSanc);
			else
				sprintf(szText, "%s +%d (+%d%%)", g_pItemList[pItem->m_pItem->sIndex].Name, nSanc, nSancSuccess);

			if (pItem->m_pItem->sIndex >= 2390 && pItem->m_pItem->sIndex <= 2419)
				sprintf(szText, "%s +%d (%d)", g_pItemList[pItem->m_pItem->sIndex].Name, nSanc, pItem->m_pItem->stEffect[1].cValue);
		}

		pDescNameText->SetText(szText, 0);
		pDescNameText->SetTextColor(BASE_GetItemColor(pItem->m_pItem));
	}
	else if ((!pItem->m_pItem->stEffect[0].cEffect || pItem->m_pItem->stEffect[0].cEffect == 59) &&
		(!pItem->m_pItem->stEffect[1].cEffect || pItem->m_pItem->stEffect[1].cEffect == 59) &&
		(!pItem->m_pItem->stEffect[2].cEffect || pItem->m_pItem->stEffect[2].cEffect == 59))
	{
		int nRefLevel = BASE_GetItemAbility(pItem->m_pItem, 87) + 64;
		if (nRefLevel >= 65)
			sprintf(szText, "%s [%c]", g_pItemList[pItem->m_pItem->sIndex].Name, nRefLevel);
		else
			sprintf(szText, "%s", g_pItemList[pItem->m_pItem->sIndex].Name);

		pDescNameText->SetText(szText, 0);
		pDescNameText->SetTextColor(BASE_GetItemColor(pItem->m_pItem));

		if (pItem->m_pItem->sIndex == 753 || pItem->m_pItem->sIndex == 769 || pItem->m_pItem->sIndex == 1726)
			pDescNameText->SetTextColor(0xFFFFFFAA);
	}
	else
	{
		int nRefLevel = BASE_GetItemAbility(pItem->m_pItem, 87) + 64;
		if (nRefLevel >= 65)
			sprintf(szText, "%s [%c]", g_pItemList[pItem->m_pItem->sIndex].Name, nRefLevel);
		else if (pItem->m_pItem->sIndex >= 2360 && pItem->m_pItem->sIndex <= 2389 && (pItem->m_pItem->stEffect[2].cValue >= 10))
			sprintf(szText, g_pMessageStringTable[483], g_pItemList[pItem->m_pItem->sIndex].Name, g_pItemList[pItem->m_pItem->stEffect[2].cValue + 4179].Name);
		else
			sprintf(szText, "%s", g_pItemList[pItem->m_pItem->sIndex].Name);

		pDescNameText->SetText(szText, 0);
		pDescNameText->SetTextColor(BASE_GetItemColor(pItem->m_pItem));
	}

}

// Extracted from SGridControl::MouseOver; behavior is unchanged.
void SGridControl::DescribeSkillItem(SGridControlItem*& pItem, TMFieldScene*& pFScene, unsigned int& dwColor, int& nLineId, char (&szDesc)[128])
{
	dwColor = 0xFFFFFFFF;
	int SkillNumber = GetSkillIndex(pItem->m_pItem->sIndex);

	sprintf(szDesc, g_pMessageStringTable[49], g_pSpell[SkillNumber].Range);
	SetTooltipRow(pFScene, nLineId, szDesc, dwColor);
	++nLineId;

	auto mob = &g_pObjectManager->m_stMobData;
	if (SkillNumber == 22 || SkillNumber == 31)
	{
		sprintf(szDesc, g_pMessageStringTable[231]);
		SetTooltipRow(pFScene, nLineId, szDesc, dwColor);
		++nLineId;
	}
	else
	{
		int manaSpent = 0;
		const int masteryIndex = skill_requirement_748::ManaMastery(SkillNumber, mob->Class);
		if (masteryIndex >= 0)
		{
			int Special = mob->CurrentScore.Mastery[masteryIndex];
			manaSpent = BASE_GetManaSpent(SkillNumber, g_pObjectManager->m_stMobData.CurrentScore.SaveMana, Special);
		}

		char szText[128]{};
		sprintf(szText, g_pMessageStringTable[50], g_pSpell[SkillNumber].ManaSpent);
		if (manaSpent)
			sprintf(szDesc, "%s ( %d )", szText, manaSpent);
		else
			sprintf(szDesc, "%s", szText);

		SetTooltipRow(pFScene, nLineId, szDesc, dwColor);
		++nLineId;
	}

	// Same weather rule as the cast path and WYD-Go; heavy snow counts as snow.
	auto weather = g_nWeather == kWeatherHeavySnow ? kWeatherSnow : g_nWeather;
	if (g_pCurrentScene->m_pMyHuman)
	{
		auto vecPos = g_pCurrentScene->m_pMyHuman->m_vecPosition;
		weather = SkillDamageWeather(g_nWeather, (int)vecPos.x >> 7, (int)vecPos.y >> 7);
	}

	const int faceId = mob->Equip[0].sIndex;
	int nSkillDamage = BASE_GetSkillDamage(SkillNumber, mob, weather, pFScene->GetWeaponDamage(), faceId);

	char szText[128]{};
	sprintf(szText, g_pMessageStringTable[51], g_pSpell[SkillNumber].InstanceValue);

	if (nSkillDamage)
		sprintf(szDesc, "%s ( %d )", szText, nSkillDamage);
	else
		sprintf(szDesc, "%s", szText);

	SetTooltipRow(pFScene, nLineId, szDesc, dwColor);
	++nLineId;

	int attribute = 0;
	if (g_pSpell[SkillNumber].InstanceAttribute <= g_pSpell[SkillNumber].TickAttribute)
		attribute = g_pSpell[SkillNumber].TickAttribute;
	else
		attribute = g_pSpell[SkillNumber].InstanceAttribute;

	if (SkillNumber == 92)
		attribute = 5;

	static const char* attributes[6] = {
		g_pMessageStringTable[116],
		g_pMessageStringTable[117],
		g_pMessageStringTable[118],
		g_pMessageStringTable[119],
		g_pMessageStringTable[120],
		g_pMessageStringTable[481]
	};

	sprintf(szDesc, g_pMessageStringTable[52], attributes[attribute]);

	SetTooltipRow(pFScene, nLineId, szDesc, dwColor);
	++nLineId;

	static const char* requirements[12] = {
				g_pMessageStringTable[107],
				g_pMessageStringTable[108],
				g_pMessageStringTable[109],
				g_pMessageStringTable[110],
				g_pMessageStringTable[111],
				g_pMessageStringTable[112],
				g_pMessageStringTable[113],
				g_pMessageStringTable[114],
				g_pMessageStringTable[115],
				g_pMessageStringTable[133],
				g_pMessageStringTable[134],
				g_pMessageStringTable[135]
	};

	for (int l = 3; l < 6; ++l)
	{
		int reqScore = BASE_GetItemAbility(pItem->m_pItem, dwEFParam[l]);
		const int masteryIndex = l - 2;
		const int caption = skill_requirement_748::RequirementCaption(pItem->m_pItem->sIndex, masteryIndex);
		if (reqScore > 0 && caption >= 0 && nLineId < 11)
		{
			if (skill_requirement_748::MeetsMastery(mob->CurrentScore, masteryIndex, reqScore))
				dwColor = 0xFFFFFFFF;
			else
				dwColor = 0xFFFF0000;

			sprintf(szDesc, g_pMessageStringTable[53], requirements[caption], reqScore);

			SetTooltipRow(pFScene, nLineId, szDesc, dwColor);
			++nLineId;
		}
	}
	for (int l = 0; l < 3; ++l)
	{
		int req = BASE_GetItemAbility(pItem->m_pItem, dwEFParam[l]);
		if (req < 0 || nLineId >= 11)
			continue;

		if (l == 0)
		{
			dwColor = 0xFFFFFFFF;
			if (req == 255)
				continue;

			static const char* classRequirements[4] = {
				g_pMessageStringTable[121],
				g_pMessageStringTable[122],
				g_pMessageStringTable[123],
				g_pMessageStringTable[124]
			};

			auto mob = &g_pObjectManager->m_stMobData;
			sprintf(szDesc, "%s : ", SGridControl::m_szParamString[l]);

			for (int n = 0; n < 4; ++n)
			{
				if ((req & (1 << n)) == (1 << n))
				{
					if (mob->Class != n)
						dwColor = 0xFFFF0000;

					strcat(szDesc, classRequirements[n]);
				}
			}

			SetTooltipRow(pFScene, nLineId, szDesc, dwColor);
			++nLineId;
		}
		else if (l == 1 && m_eGridType == TMEGRIDTYPE::GRID_SKILLM)
		{
			if (static_cast<long long>(g_pObjectManager->m_stMobData.CurrentScore.Level) >= req)
				dwColor = 0xFFFFFFFF;
			else
				dwColor = 0xFFFF0000;

			sprintf(szDesc, g_pMessageStringTable[54], ++req);
			SetTooltipRow(pFScene, nLineId, szDesc, dwColor);
			++nLineId;
		}
		else if (l == 2 && m_eGridType == TMEGRIDTYPE::GRID_SKILLM && req)
		{
			dwColor = 0xFFFFFFFF;
			const int itemId = skill_requirement_748::BookLineage(pItem->m_pItem->sIndex);
			if (itemId < 0)
				continue;
			sprintf(szDesc, g_pMessageStringTable[55], requirements[itemId], req);

			SetTooltipRow(pFScene, nLineId, szDesc, dwColor);
			++nLineId;
		}
	}
	if (IsPassiveSkill(pItem->m_pItem->sIndex) == 1)
	{
		sprintf(szDesc, g_pMessageStringTable[139]);
		SetTooltipRow(pFScene, nLineId, szDesc, 0xFFAAFFAA);
		++nLineId;
	}

}

// Extracted from SGridControl::MouseOver; behavior is unchanged.
void SGridControl::DescribeTimedItem(SGridControlItem*& pItem, TMFieldScene*& pFScene, int& nLineId, char (&szDesc)[128])
{
	auto itemEffect = pItem->m_pItem->stEffect;

	unsigned char date = 0;
	unsigned char hour = 0;
	unsigned char min = 0;
	for (int i = 0; i < 3; ++i)
	{
		switch (itemEffect[i].cEffect)
		{
		case EF_DATE:
			date = (unsigned char)itemEffect[i].cValue;
			break;
		case EF_HOUR:
			hour = (unsigned char)itemEffect[i].cValue;
			break;
		case EF_MIN:
			min = (unsigned char)itemEffect[i].cValue;
			break;
		}
	}

	char formattedDate[128]{};
	char formattedHour[128]{};
	char formattedMin[128]{};

	if (date)
		sprintf(formattedDate, g_pMessageStringTable[291], date);
	else
		sprintf(formattedDate, "");
	if (hour)
		sprintf(formattedHour, g_pMessageStringTable[292], hour);
	else
		sprintf(formattedHour, "");
	if (min)
		sprintf(formattedMin, g_pMessageStringTable[293], min);
	else
		sprintf(formattedMin, "");


	// FUN_00418828 formats only day/hour/minute for familiars (remaining time
	// projected by the server); the "0 hour" suffix belongs to the date branch.
	sprintf(szDesc, "%s %s %s", formattedDate, formattedHour, formattedMin);

	SetTooltipRow(pFScene, nLineId, szDesc, 0xFFFFFFAA);
	++nLineId;

}

// Reserve the final rows for combat and gem bonuses.
void SGridControl::DescribeGeneralItem(SGridControlItem*& pItem, TMFieldScene*& pFScene, unsigned int& dwColor, unsigned int& nItemPos, int& nLineId, int& nWeaponType, STRUCT_MOB*& pMobData, char (&szDesc)[128], int lineLimit)
{
	if (IsTimedMountTooltip(pItem->m_pItem->sIndex))
	{
		if (timed_mount_tooltip::FormatExpiry(pItem->m_pItem->stEffect, g_pMessageStringTable[299], szDesc))
			SetTooltipRow(pFScene, nLineId++, szDesc, 0xFFFFFFAA);
	}
	// Imported KR costumes beyond 4420 share the costume expiry projection.
	else if (pItem->m_pItem->sIndex >= 4150 && pItem->m_pItem->sIndex <= 4189
		|| pItem->m_pItem->sIndex >= 4300 && pItem->m_pItem->sIndex <= 4420
		|| pItem->m_pItem->sIndex > 0 && pItem->m_pItem->sIndex < MAX_ITEMLIST &&
			costume_slot::IsCostume(g_pItemList[pItem->m_pItem->sIndex].nIndexMesh,
				g_pItemList[pItem->m_pItem->sIndex].nPos))
	{
		auto itemEffect = pItem->m_pItem->stEffect;

		unsigned char date = 0;
		unsigned char year = 0;
		unsigned char month = 0;
		for (int i = 0; i < 3; ++i)
		{
			switch (itemEffect[i].cEffect)
			{
			case EF_DATE:
				date = (unsigned char)itemEffect[i].cValue;
				break;
			case EF_YEAR:
				year = (unsigned char)itemEffect[i].cValue;
				break;
			case EF_MONTH:
				month = (unsigned char)itemEffect[i].cValue;
				break;
			}
		}

		char formattedDate[128]{};
		char formattedYear[128]{};
		char formattedMonth[128]{};

		if (date)
			sprintf(formattedDate, g_pMessageStringTable[291], date);
		else
			sprintf(formattedDate, "");
		if (year)
			sprintf(formattedYear, g_pMessageStringTable[297], year + 2000);
		else
			sprintf(formattedYear, "");
		if (month)
			sprintf(formattedMonth, g_pMessageStringTable[296], month);
		else
			sprintf(formattedMonth, "");

		char timeTypeStr[128]{};
		sprintf(timeTypeStr, g_pMessageStringTable[298], 0);
		sprintf(szDesc, "%s %s %s %s 0%s", g_pMessageStringTable[299], formattedYear, formattedMonth, formattedDate, timeTypeStr);

		SetTooltipRow(pFScene, nLineId, szDesc, 0xFFFFFFAA);
		++nLineId;
	}

	STRUCT_REQ req;
	BASE_CanEquip_RecvRes(
		&req,
		pItem->m_pItem,
		&pMobData->CurrentScore,
		-1,
		pMobData->Equip[0].sIndex,
		pMobData->Equip,
		g_pObjectManager->SelectedCharFaceIndex());

	for (int l = 0; l < 49 && nLineId < lineLimit; ++l)
	{
		// Mounted speed is fixed by the mount, not a bonus. Imported KR mounts
		// keep EF_RUNSPEED in their row as the server's final mounted speed, which
		// this generic path would mislabel as a clamped "speed increase".
		if (dwEFParam[l] == EF_RUNSPEED && (g_pItemList[pItem->m_pItem->sIndex].nPos & 0x4000))
			continue;

		int add = BASE_GetStaticItemAbility(pItem->m_pItem, dwEFParam[l]);
		if (dwEFParam[l] == 80 && add <= 0 && pItem->m_pItem->sIndex >= 2330 && pItem->m_pItem->sIndex <= 2389)
		{
			sprintf(szDesc, "%s", g_pMessageStringTable[168]);
			SetTooltipRow(pFScene, nLineId, szDesc, 0xFFFFFFFF);
			++nLineId;
		}
		else if (add)
		{
			if (l == 0)
			{
				int cktrans = 0;
				if (BASE_GetItemAbility(pItem->m_pItem, 112) == 1 && g_pItemList[pItem->m_pItem->sIndex].nUnique > 40)
					cktrans = 1;

				if (add != 255 && !cktrans && (pItem->m_pItem->sIndex < 4190 || pItem->m_pItem->sIndex > 4200))
				{
					static const char* reqs[4] = {
						 g_pMessageStringTable[121],
						 g_pMessageStringTable[122],
						 g_pMessageStringTable[123],
						 g_pMessageStringTable[124]
					};

					sprintf(szDesc, "%s : ", SGridControl::m_szParamString[l]);

					for (int mm = 0; mm < 4; ++mm)
					{
						if ((add & (1 << mm)) == 1 << mm)
							strcat(szDesc, reqs[mm]);
					}

					SetTooltipRow(pFScene, nLineId, szDesc, req.Class ? 0xFFFFFFFF : 0xFFFF0000);
					++nLineId;
				}
			}
			else if (l == 1)
			{
				if (nItemPos != 192 || l < 1 || l > 5 || nWeaponType % 10 <= 1)
				{
					sprintf(szDesc, "%s : %d", SGridControl::m_szParamString[l], add);
				}
				else
				{
					int someWeaponAdd = 100;
					if (!(nWeaponType / 10))
					{
						someWeaponAdd = 130;
					}
					else if ((nWeaponType / 10) == 6)
					{
						someWeaponAdd = 150;
					}

					char szText[128]{};
					sprintf(szDesc, "%s : %d ", SGridControl::m_szParamString[l], add);
					sprintf(szText, g_pMessageStringTable[56], someWeaponAdd * add / 100 + 1);
					strcat(szDesc, szText);
				}

				SetTooltipRow(pFScene, nLineId, szDesc, req.Level ? 0xFFFFFFFF : 0xFFFF0000);
				++nLineId;
			}
			else if (dwEFParam[l] == 2 && BASE_GetItemAbility(pItem->m_pItem, 17) != 32)
			{
				sprintf(szDesc, "%s : %d", SGridControl::m_szParamString[l], add);
				SetTooltipRow(pFScene, nLineId, szDesc, 0xFFFFFFFF);
				++nLineId;
			}
			else if (dwEFParam[l] == 3)
			{
				sprintf(szDesc, "%s : %d", SGridControl::m_szParamString[l], add);
				SetTooltipRow(pFScene, nLineId, szDesc, 0xFFFFFFFF);
				++nLineId;
			}
			else if (dwEFParam[l] == 60)
			{
				sprintf(szDesc, "%s : %d%%", SGridControl::m_szParamString[l], add);
				SetTooltipRow(pFScene, nLineId, szDesc, 0xFFFFFFFF);
				++nLineId;
			}
			else if ((dwEFParam[l] != 2 || BASE_GetItemAbility(pItem->m_pItem, 17) != 32)
				&& dwEFParam[l] != 42
				&& dwEFParam[l] != 53
				&& dwEFParam[l] != 67
				&& dwEFParam[l] != 68)
			{
				if (dwEFParam[l] == 26 || dwEFParam[l] == 45 || dwEFParam[l] == 46)
				{
					sprintf(szDesc, "%s : %d%%", SGridControl::m_szParamString[l], add);
					SetTooltipRow(pFScene, nLineId, szDesc, 0xFFFFFFFF);
					++nLineId;
				}
				else if (dwEFParam[l] >= 64 && dwEFParam[l] <= 66)
				{
					sprintf(szDesc, "%s", SGridControl::m_szParamString[l]);
					SetTooltipRow(pFScene, nLineId, szDesc, 0xFFFFFF00);
					++nLineId;
				}
				else if (dwEFParam[l] == 81)
				{
					if (pItem->m_pItem->sIndex >= 2360 && pItem->m_pItem->sIndex < 2390
						|| pItem->m_pItem->sIndex >= 2960 && pItem->m_pItem->sIndex < 3000)
					{
						sprintf(szDesc, "%s : %u", g_pMessageStringTable[167], add);
					}
					else
					{
						int growth = 100;
						if (pItem->m_pItem->sIndex == 2330)
							growth = 25;
						if (pItem->m_pItem->sIndex == 2331)
							growth = 35;
						if (pItem->m_pItem->sIndex == 2332)
							growth = 45;
						if (pItem->m_pItem->sIndex == 2333)
							growth = 55;
						if (pItem->m_pItem->sIndex == 2334)
							growth = 65;
						if (pItem->m_pItem->sIndex == 2335)
							growth = 75;

						sprintf(szDesc, "%s : %u/%d", SGridControl::m_szParamString[l], add, growth);
					}

					SetTooltipRow(pFScene, nLineId, szDesc, 0xFFFFFFFF);
					++nLineId;
				}
				else if (dwEFParam[l] == 83)
				{
					int nMountSanc = BASE_GetItemAbility(pItem->m_pItem, 81);
					int growth = 100;
					if (pItem->m_pItem->sIndex == 2330)
						growth = 25;
					if (pItem->m_pItem->sIndex == 2331)
						growth = 35;
					if (pItem->m_pItem->sIndex == 2332)
						growth = 45;
					if (pItem->m_pItem->sIndex == 2333)
						growth = 55;
					if (pItem->m_pItem->sIndex == 2334)
						growth = 65;
					if (pItem->m_pItem->sIndex == 2335)
						growth = 75;

					sprintf(szDesc, "%s : %d/%d", SGridControl::m_szParamString[l], add, nMountSanc + growth);
					SetTooltipRow(pFScene, nLineId, szDesc, 0xFFFFFFFF);
					++nLineId;
				}
				else if (dwEFParam[l] == 80)
				{
					if (add >= 0)
						sprintf(szDesc, "%s : %d", SGridControl::m_szParamString[l], add);
					else
						sprintf(szDesc, "%s", g_pMessageStringTable[168]);
					SetTooltipRow(pFScene, nLineId, szDesc, 0xFFFFFFFF);
					++nLineId;
				}
				else if (dwEFParam[l] == 40)
				{
					sprintf(szDesc, "%s : %d.%d%%", SGridControl::m_szParamString[l], add / 10, add % 10);
					SetTooltipRow(pFScene, nLineId, szDesc, dwColor);
					++nLineId;
				}
				else if (dwEFParam[l] == 84 && pItem->m_pItem->sIndex >= 2300 && pItem->m_pItem->sIndex < 2330 && add <= 0)
				{
					sprintf(szDesc, "%s", g_pMessageStringTable[170]);
					SetTooltipRow(pFScene, nLineId, szDesc, 0xFFFFFFFF);
					++nLineId;
				}
				else if (add)
				{
					if (nItemPos != 192 || l < 1 || l > 5 || nWeaponType % 10 <= 1)
					{
						sprintf(szDesc, "%s : %d", SGridControl::m_szParamString[l], add);
					}
					else
					{
						int someWeaponAdd = 100;
						if (!(nWeaponType / 10))
						{
							someWeaponAdd = 130;
						}
						else if ((nWeaponType / 10) == 6)
						{
							someWeaponAdd = 150;
						}

						char szText[128]{};
						sprintf(szDesc, "%s : %d ", SGridControl::m_szParamString[l], add);
						sprintf(szText, g_pMessageStringTable[56], someWeaponAdd * add / 100 + 1);
						strcat(szDesc, szText);
					}

					unsigned int dwRowColor = 0xFFFFFFFF;
					switch (l)
					{
					case 2:
						dwRowColor = req.Str ? 0xFFFFFFFF : 0xFFFF0000;
						break;
					case 3:
						dwRowColor = req.Int ? 0xFFFFFFFF : 0xFFFF0000;
						break;
					case 4:
						dwRowColor = req.Dex ? 0xFFFFFFFF : 0xFFFF0000;
						break;
					case 5:
						dwRowColor = req.Con ? 0xFFFFFFFF : 0xFFFF0000;
						break;
					default:
						break;
					}
					SetTooltipRow(pFScene, nLineId, szDesc, dwRowColor);

					++nLineId;
				}
			}
		}
	}

	item_bonus_text::ForEach(pItem->m_pItem, [&](unsigned int position, int effect, int value, char* text) {
		if (nLineId >= lineLimit) return;
		SetTooltipRow(pFScene, nLineId, text, BASE_GetOptionColor(position, effect, value));
		++nLineId;
	});
	// Optional lines stop at the final FieldScene2 row; the 7.59 tooltip's
	// extra controls do not exist in the 7.48 resource.
	if (nLineId < lineLimit && BASE_GetItemSanc(pItem->m_pItem) >= 9)
	{
		unsigned int nPos = BASE_GetItemAbility(pItem->m_pItem, 17);
		if (nPos == 4 || nPos == 8 || nPos == 128)
		{
			sprintf(szDesc, "%s : 25", g_pMessageStringTable[80]);
			SetTooltipRow(pFScene, nLineId, szDesc, 0xFF88AAFF);
			++nLineId;
		}
		else if (nPos == 16)
		{
			sprintf(szDesc, "%s : 1", g_pMessageStringTable[151]);
			SetTooltipRow(pFScene, nLineId, szDesc, 0xFF88AAFF);
			++nLineId;
		}
		else if (nPos == 64 || nPos == 192)
		{
			int nUnique = g_pItemList[pItem->m_pItem->sIndex].nUnique;
			if (nUnique == 47 || nUnique == 44)
			{
				sprintf(szDesc, "%s : 8%%", g_pMessageStringTable[104]);
				SetTooltipRow(pFScene, nLineId, szDesc, 0xFF88AAFF);
				++nLineId;
			}
			else
			{
				sprintf(szDesc, "%s : 40", g_pMessageStringTable[79]);
				SetTooltipRow(pFScene, nLineId, szDesc, 0xFF88AAFF);
				++nLineId;
			}
		}
	}

}



void SGridControl::UpdateCapsuleInfo(const MSG_CAPSULEINFO& info)
{
	auto* scene = static_cast<TMFieldScene*>(g_pCurrentScene);
	const int classDigit = info.Class % 10;
	const int celestialClass = info.Class / 10;
	if (info.Class < 0 || celestialClass > 3 || (classDigit != 0 && classDigit < 6))
		return;

	char text[256]{};
	if (classDigit >= 6)
		sprintf_s(text, "%s : %s[%s]", g_pMessageStringTable[73], g_pMessageStringTable[classDigit - 6 + 121],
			g_pMessageStringTable[celestialClass + 121]);
	else
		sprintf_s(text, "%s : %s", g_pMessageStringTable[73], g_pMessageStringTable[celestialClass + 121]);
	SetTooltipRow(scene, 0, text, 0xFFAAFFFF);

	const int values[] = {info.Level + 1, info.sStr, info.sInt, info.sDex, info.sCon};
	const int labels[] = {167, 100, 101, 102, 103};
	for (int index = 0; index < 5; ++index)
	{
		sprintf_s(text, "%s : %d", g_pMessageStringTable[labels[index]], values[index]);
		SetTooltipRow(scene, index + 1, text, 0xFFFFFFFF);
	}

	for (int branch = 0; branch < 3; ++branch)
	{
		text[0] = '\0';
		for (int slot = 0; slot < 3; ++slot)
		{
			const int skill = DecodeCapsuleSkill(static_cast<unsigned short>(info.skill[branch * 3 + slot]));
			if (skill >= 0)
				tooltip_text::Append(text, "%s%s", text[0] ? " " : "", g_pItemList[5000 + skill].Name);
		}
		SetTooltipRow(scene, 6 + branch, text, 0xFFFFBBFF);
	}

	int quest = 0;
	if (info.Quest & 1)
		quest = 1;
	if (info.Quest & 0x11)
		quest = 2;
	if (info.Quest & 0x111)
		quest = 3;
	if (info.Quest & 0x1111)
		quest = 4;
	sprintf_s(text, "%s : %d", g_pMessageStringTable[358], quest);
	SetTooltipRow(scene, 9, text, 0xFFFFFFFF);
}
