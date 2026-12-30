#include "pch.h"
// TMScene split by responsibility; the scene lifecycle and dispatch stay in TMScene.cpp.
#include "SControlContainer.h"
#include "SGrid.h"
#include "UIBinary.h"
#include "RCControlTransaction.h"
#include <memory>
#include <new>
#include "TMGround.h"
#include "TMSky.h"
#include "TMSun.h"
#include "TMLight.h"
#include "TMCamera.h"
#include "TMObjectContainer.h"
#include "TMItem.h"
#include "TMGlobal.h"
#include "TMLog.h"
#include "TMScene.h"
#include "QuestSubjectLevel.h"
#include "../../application/SceneSafetyPolicy.h"
#include "TMFieldScene.h"
#include "TMEffectFirework.h"
#include "TMSnow.h"
#include "TMRain.h"
#include "WYD748Assets.h"
#include <share.h>

namespace
{
	bool AttachRCControl(SControlContainer* container, SControl* control, int parentID)
	{
		SControl* parent = parentID ? container->FindControl(parentID) : container->m_pControlRoot;
		if (!parent)
		{
			LOG_WRITELOG("Missing RC parent [%d] for control [%u]\r\n",
				parentID, control->GetControlID());
			return false;
		}
		parent->AddChild(control);
		return true;
	}

	bool CopyUIString(int stringIndex, char* output, size_t outputCapacity,
		int controlID, const char* resourceName)
	{
		if (!CopyRCIndexedCaption(g_UIString, stringIndex, output, outputCapacity))
		{
			LOG_WRITELOG("Invalid or missing UI caption [%d] for control [%d] in [%s]\r\n",
				stringIndex, controlID, resourceName ? resourceName : "<unknown>");
			return false;
		}

		return true;
	}
}

int TMScene::LoadRC(const char* szFileName) try
{
	char szBinFileName[128]{};
	if (!ResolveRCBinaryPath(szFileName, szBinFileName, sizeof(szBinFileName)))
	{
		LOG_WRITELOG("Invalid RC resource path\r\n");
		return 0;
	}
	if (!m_pControlContainer)
		m_pControlContainer = new SControlContainer(this);

	return ReadRCBin(szBinFileName);
}
catch (const std::bad_alloc&)
{
	LOG_WRITELOG("Cannot allocate RC control container\r\n");
	return 0;
}

void TMScene::PlaceCaptions(const caption_placement::Row* rows, std::size_t count)
{
	for (const auto* row = rows; m_pControlContainer && row != rows + count; ++row)
	{
		auto* control = m_pControlContainer->FindControl(row->control);
		if (!control || control->m_eCtrlType != CONTROL_TYPE::CTRL_TYPE_TEXT)
			continue;
		control->SetPos(RenderDevice::UiPx(row->x), RenderDevice::UiPx(row->y));
		control->SetSize(RenderDevice::UiPx(row->width), RenderDevice::UiPx(row->height));
		static_cast<SText*>(control)->m_dwAlignType = static_cast<unsigned int>(row->align);
	}
}

int TMScene::ReadRCBin(char* szBinFileName) try
{
	if (!szBinFileName || !m_pControlContainer)
		return 0;
	FILE* fpBinary = nullptr;

	// Keep validation and construction on stable bytes until this handle closes.
	fpBinary = _fsopen(szBinFileName, "rb", _SH_DENYWR);

	if (!fpBinary)
		return 0;

	const std::unique_ptr<FILE, decltype(&std::fclose)> fileOwner(fpBinary, &std::fclose);

	// Some older 7.48-compatible RC files store button/text captions inline.
	// Detect that ABI once per file while the primary Scene2 UI keeps the compact
	// indexed-string parser used by the live 7.48 selection screen.
	const bool legacyInlineCaptions = WYD748_IsLegacyRCFile(szBinFileName);
	RCValidationError validationError{};
	if (!ValidateRCStream(fpBinary, legacyInlineCaptions, static_cast<int>(_countof(g_UIString)),
		sizeof(SEditableText::m_strText),
		[this](unsigned int id) { return m_pControlContainer->FindControl(id) != nullptr; },
		WYD748_TranslateControlID, validationError, sizeof(GeomControl)))
	{
		LOG_WRITELOG("Invalid RC resource [%s] at byte [%ld], control [%d]: %s\r\n",
			szBinFileName, validationError.offset, validationError.controlID, validationError.reason);

		return 0;
	}

	RCControlTransaction<TreeNode> transaction(m_pControlContainer->m_pControlRoot);
	int rawControlType = 0;
	while (true)
	{
		const auto readResult = ReadRCControlType(fpBinary, rawControlType);
		if (readResult == RCControlTypeReadResult::End)
			break;
		if (readResult != RCControlTypeReadResult::Record)
		{
			LOG_WRITELOG("Incomplete RC control type in [%s]\r\n", szBinFileName);

			return 0;
		}
		const auto nControlType = static_cast<CONTROL_TYPE>(rawControlType);
		bool loaded = false;
		switch (nControlType)
		{
		case CONTROL_TYPE::CTRL_TYPE_PANEL:
			loaded = ReadRCPanel(fpBinary, nControlType, szBinFileName);
			break;
		case CONTROL_TYPE::CTRL_TYPE_GRID:
			loaded = ReadRCGrid(fpBinary, nControlType, szBinFileName);
			break;
		case CONTROL_TYPE::CTRL_TYPE_3DOBJ:
			loaded = ReadRC3DObj(fpBinary, nControlType, szBinFileName);
			break;
		case CONTROL_TYPE::CTRL_TYPE_BUTTON:
			loaded = ReadRCButton(fpBinary, nControlType, szBinFileName, legacyInlineCaptions);
			break;
		case CONTROL_TYPE::CTRL_TYPE_TEXT:
			loaded = ReadRCText(fpBinary, nControlType, szBinFileName, legacyInlineCaptions);
			break;
		case CONTROL_TYPE::CTRL_TYPE_EDITABLETEXT:
			loaded = ReadRCEditableText(fpBinary, nControlType, szBinFileName);
			break;
		case CONTROL_TYPE::CTRL_TYPE_PROGRESSBAR:
			loaded = ReadRCProgressBar(fpBinary, nControlType, szBinFileName);
			break;
		case CONTROL_TYPE::CTRL_TYPE_CHECKBOX:
			loaded = ReadRCCheckBox(fpBinary, nControlType, szBinFileName);
			break;
		case CONTROL_TYPE::CTRL_TYPE_LISTBOX:
			loaded = ReadRCListBox(fpBinary, nControlType, szBinFileName);
			break;
		default:
			LOG_WRITELOG("Not Support Control Type [%d]\r\n", nControlType);
			break;
		}
		if (!loaded)
			return 0;
	}

	transaction.Commit();
	return 1;
}
catch (const std::bad_alloc&)
{
	LOG_WRITELOG("RC construction ran out of memory in [%s]\r\n", szBinFileName);
	return 0;
}

// The local owner releases the control only after successful tree attachment.
bool TMScene::ReadRCPanel(FILE* fpBinary, CONTROL_TYPE nControlType, char* szBinFileName)
{
	BinPanel binPanelData;

	if (!fread(&binPanelData, sizeof(binPanelData), 1, fpBinary))
	{
		LOG_WRITELOG("Can't Read Resource Data[%d] in [%s]\r\n", nControlType, szBinFileName);

		return false;
	}

	std::unique_ptr<SPanel> controlOwner(new SPanel(
		binPanelData.nTextureSetIndex,
		(float)binPanelData.nStartX,
		(float)binPanelData.nStartY,
		(float)binPanelData.nWidth,
		(float)binPanelData.nHeight,
		binPanelData.nColor,
		static_cast<RENDERCTRLTYPE>(binPanelData.nFillType)));
	auto pPanel = controlOwner.get();

	pPanel->SetControlID(binPanelData.nID);
	pPanel->SetCenterPos(binPanelData.nID,
		(float)binPanelData.nStartX,
		(float)binPanelData.nStartY,
		(float)binPanelData.nWidth,
		(float)binPanelData.nHeight);

	if (!AttachRCControl(m_pControlContainer, pPanel, binPanelData.nParentID))
		return false;
	controlOwner.release();

	pPanel->m_bPickable = binPanelData.nPickable;
	return true;
}

// The local owner releases the control only after successful tree attachment.
bool TMScene::ReadRCGrid(FILE* fpBinary, CONTROL_TYPE nControlType, char* szBinFileName)
{
	BinGrid binGridData;

	if (!fread(&binGridData, sizeof(binGridData), 1, fpBinary))
	{
		LOG_WRITELOG("Can't Read Resource Data[%d] in [%s]\r\n", nControlType, szBinFileName);

		return false;
	}

	std::unique_ptr<SGridControl> controlOwner(new SGridControl(
		binGridData.nTextureSetIndex,
		binGridData.nRowCount,
		binGridData.nColumnCount,
		(float)binGridData.nStartX,
		(float)binGridData.nStartY,
		(float)binGridData.nWidth,
		(float)binGridData.nHeight,
		static_cast<TMEITEMTYPE>(binGridData.nType)));
	auto pGrid = controlOwner.get();

	pGrid->SetControlID(binGridData.nID);

	pGrid->SetCenterPos(binGridData.nID,
		(float)binGridData.nStartX,
		(float)binGridData.nStartY,
		(float)binGridData.nWidth,
		(float)binGridData.nHeight);

	pGrid->SetEventListener(static_cast<IEventListener*>(m_pControlContainer));

	if (!AttachRCControl(m_pControlContainer, pGrid, binGridData.nParentID))
		return false;
	controlOwner.release();
	return true;
}

// The local owner releases the control only after successful tree attachment.
bool TMScene::ReadRC3DObj(FILE* fpBinary, CONTROL_TYPE nControlType, char* szBinFileName)
{
	Bin3DObj bin3DObjData;

	if (!fread(&bin3DObjData, sizeof(bin3DObjData), 1, fpBinary))
	{
		LOG_WRITELOG("Can't Read Resource Data[%d] in [%s]\r\n", nControlType, szBinFileName);

		return false;
	}

	std::unique_ptr<S3DObj> controlOwner(new S3DObj(bin3DObjData.n3DObjIndex,
		(float)bin3DObjData.nStartX,
		(float)bin3DObjData.nStartY,
		(float)bin3DObjData.nWidth,
		(float)bin3DObjData.nHeight));
	auto p3DObj = controlOwner.get();

	p3DObj->SetControlID(bin3DObjData.nID);
	p3DObj->SetCenterPos(bin3DObjData.nID,
		(float)bin3DObjData.nStartX,
		(float)bin3DObjData.nStartY,
		(float)bin3DObjData.nWidth,
		(float)bin3DObjData.nHeight);

	if (!AttachRCControl(m_pControlContainer, p3DObj, bin3DObjData.nParentID))
		return false;
	controlOwner.release();
	return true;
}

// The local owner releases the control only after successful tree attachment.
bool TMScene::ReadRCButton(FILE* fpBinary, CONTROL_TYPE nControlType, char* szBinFileName, bool legacyInlineCaptions)
{
	BinButton binButtonData{};
	char strbuf[128]{};
	if (legacyInlineCaptions)
	{
		// Map the disk-only 7.48 record into the common modern fields;
		// the caption is already part of the record and needs no index.
		LegacyBinButton legacy{};
		if (!fread(&legacy, sizeof(legacy), 1, fpBinary))
		{
			LOG_WRITELOG("Can't Read Legacy Resource Data[%d] in [%s]\r\n", nControlType, szBinFileName);

			return false;
		}
		binButtonData.nID = legacy.nID;
		binButtonData.nParentID = legacy.nParentID;
		binButtonData.nTextureSetIndex = legacy.nTextureSetIndex;
		binButtonData.nStartX = legacy.nStartX;
		binButtonData.nStartY = legacy.nStartY;
		binButtonData.nWidth = legacy.nWidth;
		binButtonData.nHeight = legacy.nHeight;
		binButtonData.nColor = legacy.nColor;
		binButtonData.nSound = legacy.nSound;
		strcpy_s(strbuf, legacy.szString);
		WYD748_LocalizeCaption(szBinFileName, static_cast<int>(nControlType),
			legacy.nID, legacy.nParentID, legacy.nTextureSetIndex, strbuf, sizeof(strbuf));
	}
	else
	{
		if (!fread(&binButtonData, sizeof(binButtonData), 1, fpBinary))
		{
			LOG_WRITELOG("Can't Read Resource Data[%d] in [%s]\r\n", nControlType, szBinFileName);

			return false;
		}
		if (!CopyUIString(binButtonData.nStringIndex, strbuf, sizeof(strbuf),
			binButtonData.nID, szBinFileName))
		{

			return false;
		}
	}

	std::unique_ptr<SButton> controlOwner(new SButton(
		binButtonData.nTextureSetIndex,
		(float)binButtonData.nStartX,
		(float)binButtonData.nStartY,
		(float)binButtonData.nWidth,
		(float)binButtonData.nHeight,
		binButtonData.nColor,
		binButtonData.nSound,
		strbuf));
	auto pButton = controlOwner.get();

	if (!pButton->IsCaptionReady())
	{
		LOG_WRITELOG("Cannot rasterize RC button caption [%d] in [%s]\r\n", binButtonData.nID, szBinFileName);
		return false;
	}
	pButton->SetControlID(binButtonData.nID);

	pButton->SetCenterPos(binButtonData.nID,
		(float)binButtonData.nStartX,
		(float)binButtonData.nStartY,
		(float)binButtonData.nWidth,
		(float)binButtonData.nHeight);

	if (!AttachRCControl(m_pControlContainer, pButton, binButtonData.nParentID))
		return false;
	controlOwner.release();

	pButton->SetEventListener(static_cast<IEventListener*>(m_pControlContainer));
	return true;
}

// The local owner releases the control only after successful tree attachment.
bool TMScene::ReadRCText(FILE* fpBinary, CONTROL_TYPE nControlType, char* szBinFileName, bool legacyInlineCaptions)
{
	BinText binTextData{};
	char strbuf[128]{};
	if (legacyInlineCaptions)
	{
		// Text records use the same inline-caption contract as legacy
		// buttons; copy fields explicitly so layouts never alias.
		LegacyBinText legacy{};
		if (!fread(&legacy, sizeof(legacy), 1, fpBinary))
		{
			LOG_WRITELOG("Can't Read Legacy Resource Data[%d] in [%s]\r\n", nControlType, szBinFileName);

			return false;
		}
		binTextData.nID = legacy.nID;
		binTextData.nParentID = legacy.nParentID;
		binTextData.nTextureSetIndex = legacy.nTextureSetIndex;
		binTextData.nStartX = legacy.nStartX;
		binTextData.nStartY = legacy.nStartY;
		binTextData.nWidth = legacy.nWidth;
		binTextData.nHeight = legacy.nHeight;
		binTextData.nFontColor = legacy.nFontColor;
		binTextData.nBorder = legacy.nBorder;
		binTextData.nBorderColor = legacy.nBorderColor;
		binTextData.nTextType = legacy.nTextType;
		binTextData.nAlignType = legacy.nAlignType;
		strcpy_s(strbuf, legacy.szString);
		WYD748_LocalizeCaption(szBinFileName, static_cast<int>(nControlType),
			legacy.nID, legacy.nParentID, legacy.nTextureSetIndex, strbuf, sizeof(strbuf));
	}
	else
	{
		if (!fread(&binTextData, sizeof(binTextData), 1, fpBinary))
		{
			LOG_WRITELOG("Can't Read Resource Data[%d] in [%s]\r\n", nControlType, szBinFileName);

			return false;
		}
		if (!CopyUIString(binTextData.nStringIndex, strbuf, sizeof(strbuf),
			binTextData.nID, szBinFileName))
		{

			return false;
		}
	}

	std::unique_ptr<SText> controlOwner(new SText(
		binTextData.nTextureSetIndex,
		strbuf,
		binTextData.nFontColor,
		(float)binTextData.nStartX,
		(float)binTextData.nStartY,
		(float)binTextData.nWidth,
		(float)binTextData.nHeight,
		binTextData.nBorder,
		binTextData.nBorderColor,
		binTextData.nTextType,
		binTextData.nAlignType));
	auto pText = controlOwner.get();

	if (!pText->IsCaptionReady())
	{
		LOG_WRITELOG("Cannot rasterize RC text caption [%d] in [%s]\r\n", binTextData.nID, szBinFileName);
		return false;
	}
	pText->SetControlID(binTextData.nID);

	pText->SetCenterPos(binTextData.nID,
		(float)binTextData.nStartX,
		(float)binTextData.nStartY,
		(float)binTextData.nWidth,
		(float)binTextData.nHeight);

	if (!AttachRCControl(m_pControlContainer, pText, binTextData.nParentID))
		return false;
	controlOwner.release();
	return true;
}

// The local owner releases the control only after successful tree attachment.
bool TMScene::ReadRCEditableText(FILE* fpBinary, CONTROL_TYPE nControlType, char* szBinFileName)
{
	BinEdit binEditData;

	if (!fread(&binEditData, sizeof(binEditData), 1, fpBinary))
	{
		LOG_WRITELOG("Can't Read Resource Data[%d] in [%s]\r\n", nControlType, szBinFileName);

		return false;
	}

	std::unique_ptr<SEditableText> controlOwner(new SEditableText(
		binEditData.nTextureSetIndex,
		binEditData.szString,
		binEditData.nMaxStringLength,
		binEditData.nPassword,
		binEditData.nFontColor,
		(float)binEditData.nStartX,
		(float)binEditData.nStartY,
		(float)binEditData.nWidth,
		(float)binEditData.nHeight,
		binEditData.nBorder,
		binEditData.nBorderColor,
		binEditData.nTextType,
		binEditData.nAlignType));
	auto pEdit = controlOwner.get();

	pEdit->SetControlID(binEditData.nID);

	pEdit->SetCenterPos(binEditData.nID,
		(float)binEditData.nStartX,
		(float)binEditData.nStartY,
		(float)binEditData.nWidth,
		(float)binEditData.nHeight);

	if (!AttachRCControl(m_pControlContainer, pEdit, binEditData.nParentID))
		return false;
	controlOwner.release();

	pEdit->SetEventListener(static_cast<IEventListener*>(m_pControlContainer));
	return true;
}

// The local owner releases the control only after successful tree attachment.
bool TMScene::ReadRCProgressBar(FILE* fpBinary, CONTROL_TYPE nControlType, char* szBinFileName)
{
	BinProgress binProgressData;

	if (!fread(&binProgressData, sizeof(binProgressData), 1, fpBinary))
	{
		LOG_WRITELOG("Can't Read Resource Data[%d] in [%s]\r\n", nControlType, szBinFileName);

		return false;
	}

	std::unique_ptr<SProgressBar> controlOwner(new SProgressBar(
		binProgressData.nTextureSetIndex,
		binProgressData.nCurrent,
		binProgressData.nMaxValue,
		(float)binProgressData.nStartX,
		(float)binProgressData.nStartY,
		(float)binProgressData.nWidth,
		(float)binProgressData.nHeight,
		binProgressData.nProgressColor,
		binProgressData.nColor,
		binProgressData.nStyle));
	auto pProgress = controlOwner.get();

	pProgress->SetControlID(binProgressData.nID);

	pProgress->SetCenterPos(binProgressData.nID,
		(float)binProgressData.nStartX,
		(float)binProgressData.nStartY,
		(float)binProgressData.nWidth,
		(float)binProgressData.nHeight);

	if (!AttachRCControl(m_pControlContainer, pProgress, binProgressData.nParentID))
		return false;
	controlOwner.release();

	pProgress->SetEventListener(static_cast<IEventListener*>(m_pControlContainer));
	return true;
}

// The local owner releases the control only after successful tree attachment.
bool TMScene::ReadRCCheckBox(FILE* fpBinary, CONTROL_TYPE nControlType, char* szBinFileName)
{
	BinCheckBox binCheckBoxData;

	if (!fread(&binCheckBoxData, sizeof(binCheckBoxData), 1, fpBinary))
	{
		LOG_WRITELOG("Can't Read Resource Data[%d] in [%s]\r\n", nControlType, szBinFileName);

		return false;
	}

	std::unique_ptr<SCheckBox> controlOwner(new SCheckBox(
		binCheckBoxData.nTextureSetIndex,
		(float)binCheckBoxData.nStartX,
		(float)binCheckBoxData.nStartY,
		(float)binCheckBoxData.nWidth,
		(float)binCheckBoxData.nHeight,
		binCheckBoxData.nColor));
	auto pCheckBox = controlOwner.get();

	pCheckBox->SetControlID(binCheckBoxData.nID);

	pCheckBox->SetCenterPos(binCheckBoxData.nID,
		(float)binCheckBoxData.nStartX,
		(float)binCheckBoxData.nStartY,
		(float)binCheckBoxData.nWidth,
		(float)binCheckBoxData.nHeight);

	if (!AttachRCControl(m_pControlContainer, pCheckBox, binCheckBoxData.nParentID))
		return false;
	controlOwner.release();

	pCheckBox->SetEventListener(static_cast<IEventListener*>(m_pControlContainer));
	return true;
}

// The local owner releases the control only after successful tree attachment.
bool TMScene::ReadRCListBox(FILE* fpBinary, CONTROL_TYPE nControlType, char* szBinFileName)
{
	BinListBox binListBoxData;

	if (!fread(&binListBoxData, sizeof(binListBoxData), 1, fpBinary))
	{
		LOG_WRITELOG("Can't Read Resource Data[%d] in [%s]\r\n", nControlType, szBinFileName);

		return false;
	}

	std::unique_ptr<SListBox> controlOwner(new SListBox(
		binListBoxData.nTextureSetIndex,
		binListBoxData.nMaxCount,
		binListBoxData.nVisibleCount,
		(float)binListBoxData.nStartX,
		(float)binListBoxData.nStartY,
		(float)binListBoxData.nWidth,
		(float)binListBoxData.nHeight,
		binListBoxData.nColor,
		static_cast<RENDERCTRLTYPE>(binListBoxData.nFillType),
		binListBoxData.nSelect,
		binListBoxData.nScroll,
		0));
	auto pListBox = controlOwner.get();

	pListBox->SetControlID(binListBoxData.nID);

	pListBox->SetCenterPos(binListBoxData.nID,
		(float)binListBoxData.nStartX,
		(float)binListBoxData.nStartY,
		(float)binListBoxData.nWidth,
		(float)binListBoxData.nHeight);

	if (!AttachRCControl(m_pControlContainer, pListBox, binListBoxData.nParentID))
		return false;
	controlOwner.release();

	pListBox->SetEventListener(static_cast<IEventListener*>(m_pControlContainer));
	return true;
}


namespace
{
	using TextFile = std::unique_ptr<FILE, decltype(&std::fclose)>;

	TextFile OpenText(const char* szFileName)
	{
		FILE* fp{};
		fopen_s(&fp, WYD748_TextPath(szFileName).c_str(), "rt");
		return { fp, &std::fclose };
	}

	void AddTextLine(SListBox* pListBox, const char* text, DWORD color)
	{
		pListBox->AddItem(new SListBoxItem(text, color | 0xFF000000, 0.0f, 0.0f, pListBox->m_nWidth, 16.0f, 0,
			0x77777777u, 1u, 0));
	}

	// Adds one "RRGGBB text" line. Other lines are ignored.
	void AddColoredLine(SListBox* pListBox, char* line)
	{
		const char* body = message_text::LineBody(line, 6);
		char prefix[7]{};
		DWORD color{};
		if (!body)
			return;
		strncpy(prefix, line, 6);
		if (sscanf_s(prefix, "%x", &color) == 1)
			AddTextLine(pListBox, body, color);
	}

	// Splits one "LLL RRGGBB text" line.
	const char* LevelLine(char* line, int& level, DWORD& color)
	{
		const char* body = message_text::LineBody(line, 10);
		char prefix[11]{};
		if (!body)
			return nullptr;
		memcpy(prefix, line, 10);
		return sscanf_s(prefix, "%d %x", &level, &color) == 2 ? body : nullptr;
	}

	void ScrollToTop(SListBox* pListBox)
	{
		if (pListBox->m_pScrollBar)
			pListBox->m_pScrollBar->SetCurrentPos(0);
	}
}

int TMScene::LoadMsgText(SListBox* pListBox, const char* szFileName)
{
	if (!pListBox || !szFileName)
		return 0;
	const auto file = OpenText(szFileName);
	if (!file)
		return 0;

	char line[256]{};
	for (int i = 0; i < 100 && fgets(line, sizeof(line), file.get()); ++i)
		AddColoredLine(pListBox, line);
	ScrollToTop(pListBox);
	return 1;
}

int TMScene::LoadMsgText2(SListBox* pListBox, const char* szFileName, int nStartLine, int nEndLine)
{
	if (!pListBox || !szFileName)
		return 0;
	const auto file = OpenText(szFileName);
	if (!file)
		return 0;

	pListBox->Empty();
	const int capacity = pListBox->m_nMaxCount - pListBox->m_cEditable;
	char line[256]{};
	for (int i = 0; i <= nEndLine && pListBox->m_nNumItem < capacity && fgets(line, sizeof(line), file.get()); ++i)
		if (i >= nStartLine)
			AddColoredLine(pListBox, line);
	ScrollToTop(pListBox);
	return 1;
}

int TMScene::LoadMsgText3(SListBox* pListBox, const char* szFileName, int nLv, int ntrans)
{
	if (!pListBox || !szFileName)
		return 0;
	const auto file = OpenText(szFileName);
	if (!file)
		return 0;

	pListBox->Empty();
	const bool secondClass = m_pMyHuman && m_pMyHuman->Is2stClass() == 2;
	char line[256]{};
	for (int i = 0; i < 100 && fgets(line, sizeof(line), file.get()); ++i)
	{
		int level{};
		DWORD color{};
		const char* body = LevelLine(line, level, color);
		if (!body)
			continue;
		if (level > nLv || (level > 350 && ntrans < 6) || secondClass)
			color = 0xFF777777;
		AddTextLine(pListBox, body, color);
	}
	ScrollToTop(pListBox);
	return 1;
}

unsigned int TMScene::LoadMsgText4(char* pStr, int dwStrSize, const char* szFileName, int nLv, int ntrans)
{
	if (!pStr || dwStrSize <= 0 || !szFileName)
		return 0;
	pStr[0] = '\0';
	const auto file = OpenText(szFileName);
	if (!file)
		return 0;

	char line[256]{};
	for (int i = 0; i < 100 && fgets(line, sizeof(line), file.get()); ++i)
	{
		int level{};
		DWORD color{};
		const char* body = LevelLine(line, level, color);
		if (!body || level != nLv)
			continue;
		if (color == 0 || (color == 0xFFAAAA && ntrans >= 6) ||
			(level > quest_subject::kClassLevelBoundary && ntrans < 6))
			return 0xFF000000;
		snprintf(pStr, static_cast<std::size_t>(dwStrSize), "%s", body);
		return color | 0xFF000000;
	}
	return 0;
}

int TMScene::LoadMsgLevel(char* LevelQuest, std::size_t capacity, const char* szFileName, char cType)
{
	const auto file = OpenText(szFileName);
	if (!file)
		return 0;
	char line[256]{};
	for (int i = 0; i < 100 && fgets(line, sizeof(line), file.get()); ++i)
		quest_subject::Apply(LevelQuest, capacity, line, cType);
	return 1;
}
