#include "pch.h"
#include "ResourceTextGdi.h"
// Widget control; split from SControl.h/.cpp. Include "SControl.h" for the whole library.
#include "SGrid.h"
#include "SControl.h"
#include "TMGlobal.h"
#include "SControlContainer.h"
#include "TMFieldScene.h"
#include "../../application/BoundedText.h"
#include "../../platform/windows/SingleLineTextLayout.h"
#include "../FieldCaptionLayout.h"
#include "../CaptionPlacement.h"

SText::SText(int inTextureSetIndex, const char* istrText, unsigned int idwFontColor, float inX, float inY, float inWidth, float inHeight, int ibBorder, unsigned int idwBorderColor, unsigned int dwType, unsigned int dwAlignType)
	: SControl(inX, inY, inWidth, inHeight)
{
	m_GCText = GeomControl(RENDERCTRLTYPE::RENDER_TEXT, inTextureSetIndex, 0.0f, 0.0f, 0.0f, 0.0f, 0, idwFontColor);
	m_GCText2 = GeomControl(RENDERCTRLTYPE::RENDER_TEXT, inTextureSetIndex, 0.0f, 0.0f, 0.0f, 0.0f, 0, idwFontColor);
	m_GCText3 = GeomControl(RENDERCTRLTYPE::RENDER_TEXT, inTextureSetIndex, 0.0f, 0.0f, 0.0f, 0.0f, 0, idwFontColor);
	m_GCText4 = GeomControl(RENDERCTRLTYPE::RENDER_TEXT, inTextureSetIndex, 0.0f, 0.0f, 0.0f, 0.0f, 0, idwFontColor);

	m_dwAlignType = dwAlignType;
	m_dwTextType = dwType;
	m_cBorder = ibBorder;

	m_GCBorder = GeomControl(RENDERCTRLTYPE::RENDER_IMAGE_STRETCH, inTextureSetIndex, 0.0f, 0.0f, 0.0f, 0.0f, 0, idwBorderColor);

	m_cComma = 0;
	m_eCtrlType = CONTROL_TYPE::CTRL_TYPE_TEXT;

	SetType(m_dwTextType);

	m_GCText.strString[0] = 0;
	m_GCText.pFont = &m_Font;
	m_GCText2.strString[0] = 0;
	m_GCText2.pFont = &m_Font2;
	m_GCText3.strString[0] = 0;
	m_GCText3.pFont = &m_Font3;
	m_GCText4.strString[0] = 0;
	m_GCText4.pFont = &m_Font4;

	// Convert underscores in a bounded local copy, never in the caller's text.
	if (istrText != nullptr)
	{
		bounded_text::Prepare(m_GCText.strString, istrText, sizeof(m_GCText.strString) - 1, false);

		if (!strcmp(m_GCText.strString, " "))
			m_GCText.strString[0] = 0;
		if (m_GCText.strString[0] != 0)
			m_GCText.pFont->SetText(m_GCText.strString, m_GCText.dwColor, 0);
	}
}

SText::~SText()
{
	if (g_pCurrentScene != nullptr)
	{
		SControlContainer* pControlContainer = g_pCurrentScene->m_pControlContainer;
		if (pControlContainer != nullptr)
		{
			if (m_GCBorder.nLayer >= 0)
				RemoveRenderControlItem(pControlContainer->m_pDrawControl, &m_GCBorder, m_GCBorder.nLayer);
			if (m_GCText.nLayer >= 0)
				RemoveRenderControlItem(pControlContainer->m_pDrawControl, &m_GCText, m_GCText.nLayer);

			if (m_GCText2.nLayer >= 0)
			{
				RemoveRenderControlItem(pControlContainer->m_pDrawControl, &m_GCText2, m_GCText2.nLayer);
			}
			if (m_GCText3.nLayer >= 0)
				RemoveRenderControlItem(pControlContainer->m_pDrawControl, &m_GCText3, m_GCText3.nLayer);
			if (m_GCText4.nLayer >= 0)
				RemoveRenderControlItem(pControlContainer->m_pDrawControl, &m_GCText4, m_GCText4.nLayer);
		}
	}
}

void SText::SetText(char* istrText, int bCheckZero)
{
	// Format a bounded local copy. The legacy routine rewrote the caller's
	// buffer in place, so comma grouping overflowed tight caller buffers and
	// underscore conversion wrote into string literals.
	char szText[sizeof(m_GCText.strString)]{};
	bounded_text::Prepare(szText, istrText, sizeof(szText) - 1, m_cComma == 1 || m_cComma == 2);
	if (!strcmp(m_GCText.strString, szText) && !m_cComma)
		return;

	if (m_cComma != 2)
	{
		strncpy_s(m_GCText.strString, szText, _TRUNCATE);
		m_Font.SetText(m_GCText.strString, m_GCText.dwColor, bCheckZero);
		return;
	}

	GeomControl* layers[] = {&m_GCText, &m_GCText2, &m_GCText3, &m_GCText4};
	const unsigned int colors[] = {0xFFDDFFDD, 0xFF88FF88, 0xFFFFFF66, 0xFFFFFFFF};
	const auto length = strlen(szText);
	for (auto* layer : layers)
	{
		memset(layer->strString, ' ', length);
		layer->strString[length] = '\0';
	}
	int group = 0;
	for (std::size_t index = 0; index < length; ++index)
	{
		if (szText[index] == ',' && group < 3)
			++group;
		layers[group]->strString[index] = szText[index];
	}
	for (std::size_t index = 0; index < _countof(layers); ++index)
		layers[index]->pFont->SetText(layers[index]->strString, colors[index], bCheckZero);
}

void SText::SetTextColor(unsigned int dwFontColor)
{
	if (RenderDevice::m_nBright > 58)
	{
		int nR = WYDCOLOR_RED(dwFontColor) - (RenderDevice::m_nBright - 40);
		int nG = WYDCOLOR_GREEN(dwFontColor) - (RenderDevice::m_nBright - 40);
		int nB = WYDCOLOR_BLUE(dwFontColor) - (RenderDevice::m_nBright - 40);

		if (nR < 0)
			nR = 0;
		if (nG < 0)
			nG = 0;
		if (nB < 0)
			nB = 0;

		dwFontColor = nB | (nG << 8) | dwFontColor & 0xFF000000 | (nR << 16);
	}

	m_GCText.dwColor = dwFontColor;
	m_GCText.pFont->m_dwColor = dwFontColor;
}

char* SText::GetText()
{
	return m_GCText.strString;
}

void SText::SetType(unsigned int dwType)
{
	m_dwTextType = dwType;
	if (m_dwTextType == 0)
	{
		m_GCText.eRenderType = RENDERCTRLTYPE::RENDER_TEXT;
		m_GCText2.eRenderType = RENDERCTRLTYPE::RENDER_TEXT;
		m_GCText3.eRenderType = RENDERCTRLTYPE::RENDER_TEXT;
		m_GCText4.eRenderType = RENDERCTRLTYPE::RENDER_TEXT;
	}
	else if (m_dwTextType == 1)
	{
		m_GCText.eRenderType = RENDERCTRLTYPE::RENDER_SHADOW;
		m_GCText2.eRenderType = RENDERCTRLTYPE::RENDER_SHADOW;
		m_GCText3.eRenderType = RENDERCTRLTYPE::RENDER_SHADOW;
		m_GCText4.eRenderType = RENDERCTRLTYPE::RENDER_SHADOW;
	}
	else if (m_dwTextType == 2)
	{
		m_GCText.eRenderType = RENDERCTRLTYPE::RENDER_SHADOW;
		m_GCText2.eRenderType = RENDERCTRLTYPE::RENDER_SHADOW;
		m_GCText3.eRenderType = RENDERCTRLTYPE::RENDER_SHADOW;
		m_GCText4.eRenderType = RENDERCTRLTYPE::RENDER_SHADOW;
		m_GCBorder.nTextureSetIndex = -2;
		m_GCText2.nTextureSetIndex = -2;
		m_GCText3.nTextureSetIndex = -2;
		m_GCText4.nTextureSetIndex = -2;
	}
}

void SText::FrameMove2(stGeomList* pDrawList, TMVector2 ivParentPos, int inParentLayer, int nFlag)
{
	SetType(m_dwTextType);
	if (m_cBorder == 1)
	{
		m_GCBorder.nPosX = ivParentPos.x + m_nPosX;
		m_GCBorder.nPosY = ivParentPos.y + m_nPosY;
		m_GCBorder.nWidth = m_nWidth;
		m_GCBorder.nHeight = m_nHeight;
		m_GCBorder.nLayer = inParentLayer;

		if ((float)(m_GCBorder.nPosX + m_GCBorder.nWidth) < 0.0f ||
			(float)(m_GCBorder.nPosY + m_GCBorder.nHeight) < 0.0f ||
			m_GCBorder.nPosX > WYD748_UI_BASE_WIDTH * RenderDevice::m_fWidthRatio ||
			m_GCBorder.nPosY > WYD748_UI_BASE_HEIGHT * RenderDevice::m_fHeightRatio)
		{
			return;
		}

		AddRenderControlItem(pDrawList, &m_GCBorder, inParentLayer);
	}

	float fWidthRatio = RenderDevice::m_fUIScaleX;
	float fHeightRatio = RenderDevice::m_fUIScaleY;

	if (m_dwAlignType == 0)
	{
		m_GCText.nPosX = (float)(ivParentPos.x + m_nPosX) + (8.0f * fWidthRatio);
		if (m_cComma == 2)
		{
			m_GCText2.nPosX = (float)(ivParentPos.x + m_nPosX) + (8.0f * fWidthRatio);
			m_GCText3.nPosX = (float)(ivParentPos.x + m_nPosX) + (8.0f * fWidthRatio);
			m_GCText4.nPosX = (float)(ivParentPos.x + m_nPosX) + (8.0f * fWidthRatio);
		}
	}
	else if (m_dwAlignType == 1)
	{
		const auto dc = g_pDevice ? g_pDevice->m_hDC : nullptr;
		GeomControl* overlays[] = {&m_GCText2, &m_GCText3, &m_GCText4};
		char display[sizeof(m_GCText.strString)]{};
		bounded_text::Copy(display, m_GCText.strString, sizeof(display));
		const auto length = strlen(display);
		if (m_cComma == 2)
		{
			for (const auto* overlay : overlays)
				for (std::size_t i = 0; i < length && overlay->strString[i]; ++i)
					if (overlay->strString[i] != ' ')
						display[i] = overlay->strString[i];
		}

		SIZE extent{};
		const bool measured = dc && resource_text::Measure(dc, display, static_cast<int>(length), &extent);
		m_GCText.nPosX = ivParentPos.x + m_nPosX + (m_nWidth - (measured ? extent.cx : 0)) * 0.5f;
		if (m_cComma == 2)
		{
			for (auto* overlay : overlays)
			{
				overlay->nPosX = m_GCText.nPosX;
				if (!measured)
					continue;

				// Align the first glyph with its position in the complete amount.
				// In proportional fonts, padding spaces can be narrower than digits.
				const auto prefix = strspn(overlay->strString, " ");
				SIZE actual{};
				SIZE padded{};
				if (prefix > 0 && prefix < length &&
					resource_text::Measure(dc, display, static_cast<int>(prefix), &actual) &&
					resource_text::Measure(dc, overlay->strString, static_cast<int>(prefix), &padded))
				{
					overlay->nPosX += static_cast<float>(actual.cx - padded.cx);
				}
			}
		}
	}
	else if (m_dwAlignType == 2)
	{
		int len = strlen(m_GCText.strString);
		m_GCText.nPosX = (float)((float)(ivParentPos.x + m_nPosX) + m_nWidth)
			- (float)((float)(8 * len + 8) * fWidthRatio);

		if (m_cComma == 2)
		{
			m_GCText2.nPosX = (float)((float)(ivParentPos.x + m_nPosX) + m_nWidth)
				- (float)((float)(8 * len + 8) * fWidthRatio);
			m_GCText3.nPosX = (float)((float)(ivParentPos.x + m_nPosX) + m_nWidth)
				- (float)((float)(8 * len + 8) * fWidthRatio);
			m_GCText4.nPosX = (float)((float)(ivParentPos.x + m_nPosX) + m_nWidth)
				- (float)((float)(8 * len + 8) * fWidthRatio);
		}
	}
	else if (m_dwAlignType == 3)
	{
		m_GCText.nPosX = (float)(ivParentPos.x + m_nPosX)
			+ (float)(2.0f * RenderDevice::m_fUIScaleX);

		if (m_cComma == 2)
		{
			m_GCText2.nPosX = (float)(ivParentPos.x + m_nPosX) + (2.0f * fWidthRatio);
			m_GCText3.nPosX = (float)(ivParentPos.x + m_nPosX) + (2.0f * fWidthRatio);
			m_GCText4.nPosX = (float)(ivParentPos.x + m_nPosX) + (2.0f * fWidthRatio);
		}
	}
	else if (m_dwAlignType == 4)
	{
		m_GCText.nPosX = (float)((float)(ivParentPos.x + m_nPosX)
			+ (float)(8.0f * RenderDevice::m_fUIScaleX))
			+ (float)104;
		if (m_cComma == 2)
		{
			m_GCText2.nPosX = (float)(ivParentPos.x + m_nPosX + (8.0f * fWidthRatio))
				+ (float)104;
			m_GCText3.nPosX = (float)(ivParentPos.x + m_nPosX + (8.0f * fWidthRatio))
				+ (float)104;
			m_GCText4.nPosX = (float)(ivParentPos.x + m_nPosX + (8.0f * fWidthRatio))
				+ (float)104;
		}
	}

	// Native SText does not clip captions to decorative title tabs. Keep the
	// original font and reserve the actual next value's drawing position.
	const auto* parent = dynamic_cast<const SControl*>(m_pTop);
	if (parent && parent->m_eCtrlType == CONTROL_TYPE::CTRL_TYPE_PANEL &&
		field_caption_layout::IsBoundedCaption(parent->m_dwControlID, m_dwControlID) &&
		m_dwAlignType <= 3 && m_cComma != 2 && m_Font.m_bMultiLine == 0)
	{
		const font_layout::Rectangle bounds{m_nPosX, m_nPosY, m_nWidth, m_nHeight};
		const bool valueLabel = field_caption_layout::IsValueLabel(parent->m_dwControlID, m_dwControlID);
		const float initialWidth = valueLabel ? parent->m_nWidth - m_nPosX : m_nWidth;
		float controlWidth = font_layout::WithinPanel(
			{bounds.x, bounds.y, initialWidth, bounds.height}, parent->m_nWidth, 2.0f * fWidthRatio);
		for (auto* node = parent->m_pDown; node; node = node->m_pNextLink)
		{
			const auto* sibling = dynamic_cast<const SControl*>(node);
			if (!sibling || sibling == this || !sibling->m_bVisible || sibling->m_cDeleted)
				continue;
			if (sibling->m_eCtrlType != CONTROL_TYPE::CTRL_TYPE_TEXT &&
				sibling->m_eCtrlType != CONTROL_TYPE::CTRL_TYPE_BUTTON &&
				sibling->m_eCtrlType != CONTROL_TYPE::CTRL_TYPE_EDITABLETEXT)
				continue;
			const font_layout::Rectangle neighbor{sibling->m_nPosX, sibling->m_nPosY,
				sibling->m_nWidth, sibling->m_nHeight};
			if (!field_caption_layout::SharesRow(bounds, neighbor) || neighbor.x <= bounds.x)
				continue;
			float neighborLeft = neighbor.x;
			if (valueLabel && sibling->m_eCtrlType == CONTROL_TYPE::CTRL_TYPE_TEXT)
			{
				const auto* text = static_cast<const SText*>(sibling);
				// Left-aligned native values begin eight pixels inside their
				// rectangle; the rectangle itself is not a clipping boundary.
				if (text->m_dwAlignType == TEXT_ALIGN_LEFT)
					neighborLeft += 8.0f * fWidthRatio;
			}
			controlWidth = (std::min)(controlWidth, neighborLeft - bounds.x);
		}
		const float leftPadding = (m_dwAlignType == 0 ? 8.0f : 2.0f) * fWidthRatio;
		const float rightPadding = (valueLabel ? 1.0f : (m_dwAlignType == 2 ? 8.0f : 2.0f)) * fWidthRatio;
		const auto band = field_caption_layout::DrawingBounds(parent->m_dwControlID,
			m_dwControlID, bounds, controlWidth, leftPadding, rightPadding, fWidthRatio);
		const float availableWidth = band.right - band.left;
		m_Font.SetMaximumWidth((std::max)(1.0f, availableWidth));
		if (availableWidth <= 1.0f)
			return;
		const float textWidth = m_Font.GetSingleLineWidth();
		if (m_dwAlignType == 1 || band.centered)
			m_GCText.nPosX = ivParentPos.x + band.left + (availableWidth - textWidth) * 0.5f;
		else if (m_dwAlignType == 2)
			m_GCText.nPosX = ivParentPos.x + band.right - textWidth;
		else if (valueLabel)
			// The band starts at the minimum inset, two pixels inside the rectangle.
			m_GCText.nPosX = ivParentPos.x + band.left + caption_placement::LabelInset(
				availableWidth, textWidth, leftPadding - 2.0f * fWidthRatio);
		else
			m_GCText.nPosX = ivParentPos.x + band.left;
	}
	else if (m_dwControlID == field_caption_layout::PartyRowCaption ||
		m_dwControlID == field_caption_layout::PortalRowCaption)
	{
		const float padding = m_dwAlignType == TEXT_ALIGN_LEFT ? 12.0f : 4.0f;
		m_Font.SetMaximumWidth((std::max)(1.0f, m_nWidth - padding * fWidthRatio));
	}
	else
		m_Font.SetMaximumWidth(0.0f);

	const float textHeight = m_Font.m_bMultiLine == 1
		? static_cast<float>(m_Font.m_nLineNumber * RenderDevice::m_nFontSize) : 16.0f * fHeightRatio;
	m_GCText.nPosY = ivParentPos.y + m_nPosY + (m_nHeight - textHeight) * 0.5f + 2.0f;
	m_GCText.nWidth = m_nWidth;
	m_GCText.nHeight = m_nHeight;
	m_GCText.nLayer = inParentLayer;

	if ((float)(m_GCText.nPosX + m_GCText.nWidth) >= 0.0f &&
		(float)(m_GCText.nPosY + m_GCText.nHeight) >= 0.0f &&
		m_GCText.nPosX <= WYD748_UI_BASE_WIDTH * RenderDevice::m_fWidthRatio &&
		m_GCText.nPosY <= WYD748_UI_BASE_HEIGHT * RenderDevice::m_fHeightRatio)
	{
		AddRenderControlItem(pDrawList, &m_GCText, inParentLayer);

		if (m_cComma == 2)
		{
			m_GCText2.nPosY = ((ivParentPos.y + m_nPosY) +
				(((m_nHeight - (16.0f * fHeightRatio)) / 2.0f) + 2.0f));
			m_GCText2.nWidth = m_nWidth;
			m_GCText2.nHeight = m_nHeight;
			m_GCText2.nLayer = inParentLayer;
			AddRenderControlItem(pDrawList, &m_GCText2, inParentLayer);

			m_GCText3.nPosY = ((ivParentPos.y + m_nPosY)
				+ (((m_nHeight - (16.0f * fHeightRatio)) / 2.0f)
					+ 2.0f));
			m_GCText3.nWidth = m_nWidth;
			m_GCText3.nHeight = m_nHeight;
			m_GCText3.nLayer = inParentLayer;
			AddRenderControlItem(pDrawList, &m_GCText3, inParentLayer);

			m_GCText4.nPosY = ((ivParentPos.y + m_nPosY)
				+ (((m_nHeight - (16.0f * fHeightRatio)) / 2.0f)
					+ 2.0f));
			m_GCText4.nWidth = m_nWidth;
			m_GCText4.nHeight = m_nHeight;
			m_GCText4.nLayer = inParentLayer;
			AddRenderControlItem(pDrawList, &m_GCText4, inParentLayer);
		}
	}
}
