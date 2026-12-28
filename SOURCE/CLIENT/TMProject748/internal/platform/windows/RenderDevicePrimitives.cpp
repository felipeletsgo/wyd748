#include "pch.h"
#include "NativeInventoryLighting.h"
#include "../../ui/NativeInventoryGlow.h"
#include "../../ui/InventoryProjection.h"
// RenderDevice split by responsibility; device lifecycle stays in RenderDevice.cpp.
#include "TextureManager.h"
#include "MeshManager.h"
#include "TMFont2.h"
#include "SingleLineTextLayout.h"
#include "RenderDevice.h"
#include "TMGlobal.h"
#include "TMMesh.h"
#include "../../render/d3d11/FrameRenderer11.h"


void RenderDevice::RenderRect(float iStartX, float iStartY, float iCX, float iCY, float iDestX, float iDestY, ScreenTexture* pTexture, float fScaleX, float fScaleY)
{
	RenderRectRot(iStartX, iStartY, iCX, iCY, iDestX, iDestY, iCX / 2.0f + iStartX,
		iCY / 2.0f + iStartY, 0.0f, pTexture, fScaleX, fScaleY);
}


void RenderDevice::RenderRectCoord(float iDestX, float iDestY, float iCX, float iCY, ScreenTexture* pTexture, DWORD dwColor, float fU, float fV)
{
	if (m_nativeFrame && pTexture)
		m_nativeFrame->DrawScreen(pTexture->view.Get(), screen_quads::Rectangle(iDestX, iDestY, iCX, iCY, fU, fV),
			{0xffffffffu, textured_draw11::Blend::Opaque, textured_draw11::Sampling::LinearWrap, 8});
	(void)dwColor;
}

void RenderDevice::RenderRectNoTex(float iX, float iY, float iCX, float iCY, DWORD dwColor, int bTrans)
{
	const auto quad = screen_quads::Rectangle(iX, iY, iCX, iCY);
	if (m_nativeFrame)
		m_nativeFrame->DrawScreen(nullptr, quad, {dwColor,
			bTrans == 1 ? textured_draw11::Blend::Alpha : textured_draw11::Blend::Opaque});
}

void RenderDevice::RenderRectTex(float iStartX, float iStartY, float iCX, float iCY, float iDestX, float iDestY, float DestCX, float DestCY, ScreenTexture* pTexture, DWORD dwColor, int bTrans, float fAngle, float fScale)
{
	if (!m_nativeFrame || !pTexture)
		return;
	const float fTexWidth = static_cast<float>(pTexture->width);
	const float fTexHeight = static_cast<float>(pTexture->height);
	screen_quads::Quad quad;
	if (fAngle <= 0.1 && fAngle >= -0.1)
	{
		quad[0].x = iDestX;
		quad[0].y = iDestY;
		quad[1].x = (float)(DestCX * fScale) + iDestX;
		quad[1].y = iDestY;
		quad[2].x = (float)(DestCX * fScale) + iDestX;
		quad[2].y = (float)(DestCY * fScale) + iDestY;
		quad[3].x = iDestX;
		quad[3].y = (float)(DestCY * fScale) + iDestY;
	}
	else
	{
		float fRX = (float)(DestCX * fScale) / 2.0f;
		float fRY = (float)(DestCY * fScale) / 2.0f;
		float fCenterX = (float)((float)((float)(DestCX * fScale) + iDestX) + iDestX) / 2.0f;
		float fCenterY = (float)((float)((float)(DestCY * fScale) + iDestY) + iDestY) / 2.0f;
		float fSin = sinf(fAngle);
		float fCos = cosf(fAngle);
		quad[0].x = (float)((float)(-fRX * fCos)
			- (float)(-fRY * fSin))
			+ fCenterX;
		quad[0].y = (float)((float)(-fRX * fSin)
			+ (float)(-fRY * fCos))
			+ fCenterY;
		quad[1].x = (float)((float)(fCos * fRX)
			- (float)(-fRY * fSin))
			+ fCenterX;
		quad[1].y = (float)((float)(fSin * fRX)
			+ (float)(-fRY * fCos))
			+ fCenterY;
		quad[2].x = (float)((float)(fCos * fRX) - (float)(fSin * fRY)) + fCenterX;
		quad[2].y = (float)((float)(fSin * fRX) + (float)(fCos * fRY)) + fCenterY;
		quad[3].x = (float)((float)(-fRX * fCos)
			- (float)(fSin * fRY))
			+ fCenterX;
		quad[3].y = (float)((float)(-fRX * fSin)
			+ (float)(fCos * fRY))
			+ fCenterY;
	}

	const float fEndX = (iStartX + iCX) / fTexWidth;
	const float fEndY = (iStartY + iCY) / fTexHeight;

	quad[0].u = (float)(iStartX / fTexWidth) + (float)(0.5f / fTexWidth);
	quad[0].v = (float)(iStartY / fTexHeight) + (float)(0.5f / fTexHeight);
	quad[1].u = fEndX - (float)(0.5f / fTexWidth);
	quad[1].v = (float)(iStartY / fTexHeight) + (float)(0.5f / fTexHeight);
	quad[2].u = fEndX - (float)(0.5f / fTexWidth);
	quad[2].v = fEndY - (float)(0.5f / fTexHeight);
	quad[3].u = (float)(iStartX / fTexWidth) + (float)(0.5f / fTexWidth);
	quad[3].v = fEndY - (float)(0.5f / fTexHeight);

	if (m_fActiveTextureRotation != 0.0f)
	{
		// Showing content rotated by the angle samples the inverse rotation
		// around the crop centre, in texel units so non-square textures hold.
		const float fCenterU = (quad[0].u + quad[2].u) * 0.5f;
		const float fCenterV = (quad[0].v + quad[2].v) * 0.5f;
		const float fSin = sinf(-m_fActiveTextureRotation);
		const float fCos = cosf(-m_fActiveTextureRotation);
		for (int j = 0; j < 4; ++j)
		{
			const float fDU = (quad[j].u - fCenterU) * fTexWidth;
			const float fDV = (quad[j].v - fCenterV) * fTexHeight;
			quad[j].u = fCenterU + (fDU * fCos - fDV * fSin) / fTexWidth;
			quad[j].v = fCenterV + (fDU * fSin + fDV * fCos) / fTexHeight;
		}
	}

	const auto blend = bTrans == 1 ? textured_draw11::Blend::Alpha : textured_draw11::Blend::Opaque;
	// The fixed-function control takes RGB from the atlas and alpha from the tint.
	m_nativeFrame->DrawScreen(pTexture->view.Get(), quad,
		{0x00ffffffu | (dwColor & 0xff000000u), blend, textured_draw11::Sampling::LinearWrap});
}

void RenderDevice::RenderDamageGlyphs(const DamageGlyph* glyphs, unsigned count,
	ScreenTexture* texture, DWORD color, float scale)
{
	if (!m_nativeFrame || !texture || !glyphs || count == 0 || count > MaxDamageGlyphs)
		return;

	std::array<screen_quads::Quad, MaxDamageGlyphs> quads;
	const float width = static_cast<float>(texture->width);
	const float height = static_cast<float>(texture->height);
	for (unsigned i = 0; i < count; ++i)
		quads[i] = screen_quads::Damage(glyphs[i], scale * 0.5f, width, height);
	m_nativeFrame->DrawScreen(texture->view.Get(), quads.data(), count, {color});
}


void RenderDevice::RenderRectRot(float iStartX, float iStartY, float iCX, float iCY, float iDestX, float iDestY, float nCenX, float nCenY, float fAngle, ScreenTexture* pTexture, float fScaleX, float fScaleY)
{
	if (m_nativeFrame && pTexture)
		m_nativeFrame->DrawSprite(*pTexture, {static_cast<int>(iStartX), static_cast<int>(iStartY),
			static_cast<int>(iStartX + iCX), static_cast<int>(iStartY + iCY)},
			{iDestX, iDestY, fScaleX, fScaleY, nCenX, nCenY, -fAngle});
}

void RenderDevice::RenderGeomRectImage(GeomControl* ipControl)
{
	const float fPrevious = m_fActiveTextureRotation;
	m_fActiveTextureRotation = ipControl != nullptr && ipControl == m_pTextureRotationControl
		? m_fTextureRotation : 0.0f;
	RenderGeomRectImageCore(ipControl);
	m_fActiveTextureRotation = fPrevious;
}

void RenderDevice::RenderGeomRectImageCore(GeomControl* ipControl)
{
	if (!ipControl || !m_nativeFrame)
		return;

	if (ipControl->nTextureSetIndex >= 0)
	{
		const ExtractedFlow extractedFlow = RenderTexturedGeomRect(ipControl);
		if (extractedFlow == ExtractedFlow::Return)
			return;
	}
	else if (ipControl->nTextureSetIndex < -2)
	{
		ControlTextureSet* pUISet = g_pTextureManager->GetUITextureSet(-ipControl->nTextureSetIndex);
		if (pUISet != nullptr)
		{
			if (!UITextureCoordAt(pUISet, ipControl->nTextureIndex))
				return;

			auto* pTexture = g_pTextureManager->GetUITexture(pUISet->pTextureCoord[ipControl->nTextureIndex].nTextureIndex,
				2000);

			if (pTexture != nullptr)
			{
				RenderRectTex(
					(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nStartX,
					(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nStartY,
					(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nWidth,
					(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nHeight,
					(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nDestX + ipControl->nPosX,
					(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nDestY + ipControl->nPosY,
					ipControl->nWidth,
					ipControl->nHeight,
					pTexture,
					ipControl->dwColor,
					1,
					ipControl->fAngle,
					1.0);
			}

			return;
		}
	}
	else
	{
		RenderGuildMarkImage(ipControl);
	}
}

// Extracted from RenderDevice::RenderGeomRectImage; behavior is unchanged.
ExtractedFlow RenderDevice::RenderTexturedGeomRect(GeomControl*& ipControl)
{
	ControlTextureSet* pUISet = g_pTextureManager->GetUITextureSet(ipControl->nTextureSetIndex);

	if (pUISet == nullptr)
		return ExtractedFlow::Return;

	// Also rejects index == nCount and negative states, which read past the set.
	if (!UITextureCoordAt(pUISet, ipControl->nTextureIndex))
		return ExtractedFlow::Return;

	auto* pTexture = g_pTextureManager->GetUITexture(pUISet->pTextureCoord[ipControl->nTextureIndex].nTextureIndex, 2000);
	if (ipControl->eRenderType == RENDERCTRLTYPE::RENDER_IMAGE)
	{
		RenderRect(
			(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nStartX,
			(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nStartY,
			(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nWidth,
			(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nHeight,
			(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nDestX + (float)ipControl->nPosX,
			(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nDestY + (float)ipControl->nPosY,
			pTexture,
			1.0f,
			1.0f);
	}
	else if (ipControl->eRenderType == RENDERCTRLTYPE::RENDER_IMAGE_STRETCH)
	{
		float fScaleX = ipControl->nWidth / (float)pUISet->pTextureCoord[ipControl->nTextureIndex].nWidth;
		float fScaleY = ipControl->nHeight / (float)pUISet->pTextureCoord[ipControl->nTextureIndex].nHeight;

		if (ipControl->bClip == 1)
		{
			const float fTextureWidth = (float)pUISet->pTextureCoord[ipControl->nTextureIndex].nWidth;
			const float fTextureHeight = (float)pUISet->pTextureCoord[ipControl->nTextureIndex].nHeight;
			float fLeft = ipControl->fLeft;
			float fTop = ipControl->fTop;
			float fRight = ipControl->fRight;
			float fBottom = ipControl->fBottom;

			if (fLeft < 0.0f)
				fLeft = 0.0f;
			if (fTop < 0.0f)
				fTop = 0.0f;
			if (fRight > fTextureWidth)
				fRight = fTextureWidth;
			if (fBottom > fTextureHeight)
				fBottom = fTextureHeight;

			const float fClipWidth = fRight - fLeft;
			const float fClipHeight = fBottom - fTop;
			if (fClipWidth <= 0.0f || fClipHeight <= 0.0f)
				return ExtractedFlow::Return;

			fScaleX = ipControl->nWidth / fClipWidth;
			fScaleY = ipControl->nHeight / fClipHeight;
			RenderRectRot(
				(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nStartX + fLeft,
				(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nStartY + fTop,
				fClipWidth,
				fClipHeight,
				(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nDestX + ipControl->nPosX,
				(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nDestY + ipControl->nPosY,
				ipControl->nWidth / 2.0f,
				ipControl->nHeight / 2.0f,
				ipControl->fAngle,
				pTexture,
				fScaleX,
				fScaleY);
			return ExtractedFlow::Return;
		}


		if (ipControl->sSanc > 0)
		{
			float fLayoutScaleX = BASE_ScreenResize(2.0f) + ipControl->nWidth;
			float fLayoutScaleY = BASE_ScreenResize(2.0f) + ipControl->nHeight;
			float fLayoutPosX = BASE_ScreenResize(1.0f);
			float fLayoutPosY = BASE_ScreenResize(1.0f);
			float lev = (float)((float)ipControl->sSanc - 1.0f) * 35.0f;
			auto* pEfTexture = g_pTextureManager->GetUITexture(338, 20000);
			if (pEfTexture != nullptr)
			{
				if (g_pApp->m_dwScreenWidth == 1280 && m_dwScreenHeight == 800)
				{
					RenderRectRot(
						lev,
						0.0f,
						35.0f,
						35.0f,
						(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nDestX + ipControl->nPosX + -1,
						(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nDestY + ipControl->nPosY + -1,
						ipControl->nWidth / 2.0f,
						ipControl->nHeight / 2.0f,
						ipControl->fAngle,
						pEfTexture,
						1.37f,
						1.37f);
				}
				if (g_pApp->m_dwScreenWidth == 1280 && m_dwScreenHeight == 720)
				{
					RenderRectRot(
						lev,
						0.0f,
						35.0f,
						35.0f,
						(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nDestX + ipControl->nPosX + -1,
						(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nDestY + ipControl->nPosY + -1,
						ipControl->nWidth / 2.0f,
						ipControl->nHeight / 2.0f,
						ipControl->fAngle,
						pEfTexture,
						1.37f,
						1.24f);
				}
				if (g_pApp->m_dwScreenWidth == 1024 && m_dwScreenHeight == 768)
				{//
					RenderRectRot(
						lev,
						0.0f,
						35.0f,
						35.0f,
						(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nDestX + ipControl->nPosX + -1,
						(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nDestY + ipControl->nPosY + -1,
						ipControl->nWidth / 2.0f,
						ipControl->nHeight / 2.0f,
						ipControl->fAngle,
						pEfTexture,
						1.28f,
						1.33f);
				}
				if (g_pApp->m_dwScreenWidth == 800 && m_dwScreenHeight == 600)
				{//
					RenderRectRot(
						lev,
						0.0f,
						35.0f,
						35.0f,
						(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nDestX + ipControl->nPosX + -1,
						(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nDestY + ipControl->nPosY + -1,
						ipControl->nWidth / 2.0f,
						ipControl->nHeight / 2.0f,
						ipControl->fAngle,
						pEfTexture,
						1.01f,
						1.045f);
				}
				if (g_pApp->m_dwScreenWidth == 640 && m_dwScreenHeight == 480)
				{//
					RenderRectRot(
						lev,
						0.0f,
						35.0f,
						35.0f,
						(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nDestX + ipControl->nPosX + -1,
						(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nDestY + ipControl->nPosY + -1,
						ipControl->nWidth / 2.0f,
						ipControl->nHeight / 2.0f,
						ipControl->fAngle,
						pEfTexture,
						0.82f,
						0.85f);
				}
				if (g_pApp->m_dwScreenWidth == 1280 && m_dwScreenHeight == 960)
				{//
					RenderRectRot(
						lev,
						0.0f,
						35.0f,
						35.0f,
						(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nDestX + ipControl->nPosX + -1,
						(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nDestY + ipControl->nPosY + -1,
						ipControl->nWidth / 2.0f,
						ipControl->nHeight / 2.0f,
						ipControl->fAngle,
						pEfTexture,
						1.38f,
						1.66f);
				}
				if (g_pApp->m_dwScreenWidth == 1280 && m_dwScreenHeight == 1024)
				{//
					RenderRectRot(
						lev,
						0.0f,
						35.0f,
						35.0f,
						(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nDestX + ipControl->nPosX + -1,
						(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nDestY + ipControl->nPosY + -1,
						ipControl->nWidth / 2.0f,
						ipControl->nHeight / 2.0f,
						ipControl->fAngle,
						pEfTexture,
						1.38f,
						1.77f);
				}
				if (g_pApp->m_dwScreenWidth == 1600 && m_dwScreenHeight == 900)
				{//
					RenderRectRot(
						lev,
						0.0f,
						35.0f,
						35.0f,
						(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nDestX + ipControl->nPosX + -1,
						(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nDestY + ipControl->nPosY + -1,
						ipControl->nWidth / 2.0f,
						ipControl->nHeight / 2.0f,
						ipControl->fAngle,
						pEfTexture,
						1.71f,
						1.54f);
				}
				if (g_pApp->m_dwScreenWidth == 1600 && m_dwScreenHeight == 1024)
				{//
					RenderRectRot(
						lev,
						0.0f,
						35.0f,
						35.0f,
						(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nDestX + ipControl->nPosX + -1,
						(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nDestY + ipControl->nPosY + -1,
						ipControl->nWidth / 2.0f,
						ipControl->nHeight / 2.0f,
						ipControl->fAngle,
						pEfTexture,
						1.72f,
						1.77f);
				}
			}
		}
		if (ipControl->sLegend > 0)
		{
			float fStartX = 0.0f;
			float fStartY = 0.0f;

			auto* pEfTexture = g_pTextureManager->GetUITexture(338, 2000);
			switch (ipControl->sLegend)
			{
			case 5:
			case 9:
				fStartX = 315.0f;
				break;
			case 6:
			case 10:
				fStartX = 350.0f;
				break;
			case 7:
			case 11:
				fStartX = 385.0f;
				break;
			case 8:
			case 12:
				fStartX = 420.0f;
				break;
			case 13:
			case 14:
			case 15:
			case 16:
			case 17:
			case 18:
			case 19:
			case 20:
			case 21:
			case 22:
			case 23:
			case 24:
			case 25:
			case 26:
			case 27:
			case 28:
			case 29:
			case 30:
			case 31:
			case 32:
			case 33:
			case 34:
			case 35:
			case 36:
			case 37:
			case 38:
			case 39:
			case 40:
			case 41:
			case 42:
			case 43:
			case 44:
			case 45:
			case 46:
			case 47:
			case 48:
			case 49:
			case 50:
			case 51:
			case 52:
			case 53:
			case 54:
			case 55:
			case 56:
			case 57:
			case 58:
			case 59:
			case 60:
			case 61:
			case 62:
			case 63:
			case 64:
			case 65:
			case 66:
			case 67:
			case 68:
			case 69:
			case 70:
			case 71:
			case 72:
			case 73:
			case 74:
			case 75:
			case 76:
			case 77:
			case 78:
			case 79:
			case 80:
			case 81:
			case 82:
			case 83:
			case 84:
			case 85:
			case 86:
			case 87:
			case 88:
			case 89:
			case 90:
			case 91:
			case 92:
			case 93:
			case 94:
			case 95:
			case 96:
			case 97:
			case 98:
			case 99:
			case 100:
			case 101:
			case 102:
			case 103:
			case 104:
			case 105:
			case 106:
			case 107:
			case 108:
			case 109:
			case 110:
			case 111:
			case 112:
			case 113:
			case 114:
			case 115:
				pEfTexture = nullptr;
				break;
			case 116:
				fStartX = 100.0;
				fStartY = 35.0f;
				break;
			case 117:
				fStartX = 135.0f;
				fStartY = 35.0f;
				break;
			case 118:
				fStartX = 170.0f;
				fStartY = 35.0f;
				break;
			case 119:
				fStartX = 205.0f;
				fStartY = 35.0f;
				break;
			case 120:
				fStartX = 240.0f;
				fStartY = 35.0f;
				break;
			case 121:
				fStartX = 275.0f;
				fStartY = 35.0f;
				break;
			case 122:
				fStartX = 310.0f;
				fStartY = 35.0f;
				break;
			case 123:
				fStartX = 345.0f;
				fStartY = 35.0f;
				break;
			case 124:
				fStartX = 380.0f;
				fStartY = 35.0f;
				break;
			case 125:
				fStartX = 415.0f;
				fStartY = 35.0f;
				break;
			}

			if (pEfTexture != nullptr)
			{
				static constexpr struct
				{
					unsigned int width, height;
					float scaleX, scaleY;
				} presets[] = {
					{640, 480, 0.71f, 0.85f},
					{800, 600, 0.88f, 1.03f},
					{1024, 768, 1.11f, 1.33f},
					{1280, 720, 1.37f, 1.24f},
					{1280, 800, 1.37f, 1.37f},
					{1280, 960, 1.38f, 1.66f},
					{1280, 1024, 1.38f, 1.77f},
					{1600, 900, 1.68f, 1.51f},
					{1600, 1024, 1.70f, 1.74f},
				};
				float scaleX = (ipControl->nWidth + BASE_ScreenResize(2.0f)) / 35.0f;
				float scaleY = (ipControl->nHeight + BASE_ScreenResize(2.0f)) / 35.0f;
				for (const auto& preset : presets)
				{
					if (g_pApp->m_dwScreenWidth == preset.width && m_dwScreenHeight == preset.height)
					{
						scaleX = preset.scaleX;
						scaleY = preset.scaleY;
						break;
					}
				}
				const auto& coord = pUISet->pTextureCoord[ipControl->nTextureIndex];
				RenderRectRot(fStartX, fStartY, 35.0f, 35.0f,
					coord.nDestX + ipControl->nPosX - 1.0f, coord.nDestY + ipControl->nPosY - 1.0f,
					ipControl->nWidth / 2.0f, ipControl->nHeight / 2.0f,
					ipControl->fAngle, pEfTexture, scaleX, scaleY);
			}
		}
		RenderDevice::RenderRectRot(
			(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nStartX,
			(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nStartY,
			(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nWidth,
			(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nHeight,
			(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nDestX + ipControl->nPosX,
			(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nDestY + ipControl->nPosY,
			ipControl->nWidth / 2.0f,
			ipControl->nHeight / 2.0f,
			ipControl->fAngle,
			pTexture,
			fScaleX,
			fScaleY);
	}
	else if (ipControl->eRenderType == RENDERCTRLTYPE::RENDER_IMAGE_TILE)
	{
		RenderRectCoord(
			(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nDestX + ipControl->nPosX,
			(float)pUISet->pTextureCoord[ipControl->nTextureIndex].nDestY + ipControl->nPosY,
			ipControl->nWidth,
			ipControl->nHeight,
			pTexture,
			ipControl->dwColor,
			ipControl->nWidth / (float)pUISet->pTextureCoord[ipControl->nTextureIndex].nWidth,
			ipControl->nHeight / (float)pUISet->pTextureCoord[ipControl->nTextureIndex].nHeight);
	}
	return ExtractedFlow::Next;
}


// Extracted from RenderDevice::RenderGeomRectImage; behavior is unchanged.
void RenderDevice::RenderGuildMarkImage(GeomControl*& ipControl)
{
	int nMarkIndex = ipControl->nMarkIndex;
	// m_stGuildMark has MAX_GUILD_MARK (64) entries; index 64 is outside it.
	if (nMarkIndex >= 0 && nMarkIndex < MAX_GUILD_MARK)
	{
		if (auto* texture = g_pTextureManager->GetGuildTexture(nMarkIndex))
		{
			float iX = ipControl->nPosX - 2.0f;
			float iY = ipControl->nPosY - 2.0f;
			float iCX = 2.0f + 18.0f;
			float iCY = 2.0f + 14.0f;
			// FUN_0042f2e7 applies the ratio offsets only outside UI mode 2.
			float fWidthRatio = RenderDevice::m_fUIScaleX;
			float fHeightRatio = RenderDevice::m_fUIScaleY;
			if (RenderDevice::m_fUIScaleX != 1.0f)
			{
				iCX = RenderDevice::m_fUIScaleX * 18.5f;
				iCY = RenderDevice::m_fUIScaleY * 14.5f;
			}
			if (RenderDevice::m_fUIScaleY == 0.8f)
			{
				iX = iX - 0.0f;
				iY = iY + 1.0f;
			}
			else if (RenderDevice::m_fUIScaleY == 1.0f)
			{
				iX = iX + 0.0f;
				iY = iY + 0.0f;
			}
			else if (RenderDevice::m_fUIScaleX == 1.6f)
			{
				iX = iX - 1.0f;
				iY = iY + 0.0f;
			}
			else if (RenderDevice::m_fUIScaleX == 2.0f)
			{
				iX = iX - 1.0f;
				iY = iY + 0.0f;
			}
			if (ipControl->nMarkLayout == 1)
			{
				RenderRectNoTex(
					iX - (float)((float)(16.0f * RenderDevice::m_fUIScaleX) - 16.0f),
					iY - (float)((float)(12.0f * RenderDevice::m_fUIScaleY) - 12.0f),
					iCX,
					iCY,
					0xFFFFD700,
					1);
			}
			else if (ipControl->nMarkLayout == 2)
			{
				RenderRectNoTex(
					iX - (float)((float)(16.0f * RenderDevice::m_fUIScaleX) - 16.0f),
					iY - (float)((float)(12.0f * RenderDevice::m_fUIScaleY) - 12.0f),
					iCX,
					iCY,
					0xFFC0C0C0,
					1);
			}

			RenderRect(
				0.0,
				0.0,
				16.0,
				12.0,
				ipControl->nPosX - (float)((float)(16.0f * fWidthRatio) - 16.0f),
				ipControl->nPosY - (float)((float)(12.0f * fHeightRatio) - 12.0f),
				texture,
				fWidthRatio,
				fHeightRatio);
			g_pTextureManager->m_stGuildMark[nMarkIndex].dwLastRenderTime = timeGetTime();
		}
	}
	else
	{
		int bTrans = 0;
		if (ipControl->nTextureSetIndex == -2)
			bTrans = 1;
		RenderRectNoTex(
			ipControl->nPosX,
			ipControl->nPosY,
			ipControl->nWidth,
			ipControl->nHeight,
			ipControl->dwColor,
			bTrans);
	}

}


void RenderDevice::RenderGeomControl(GeomControl* ipControl)
{
	if (ipControl != nullptr && ipControl->bVisible == 1)
	{

		switch (ipControl->eRenderType)
		{
		case RENDERCTRLTYPE::RENDER_TEXT:
		case RENDERCTRLTYPE::RENDER_SHADOW:
			if (ipControl->pFont)
			{
				int nUp = 0;
				if (m_dwScreenWidth == 640)
					nUp = -1;
				ipControl->pFont->Render(
					(int)ipControl->nPosX,
					(int)ipControl->nPosY + nUp,
					(int)ipControl->eRenderType);
			}
			break;
		case RENDERCTRLTYPE::RENDER_IMAGE:
		case RENDERCTRLTYPE::RENDER_IMAGE_TILE:
		case RENDERCTRLTYPE::RENDER_IMAGE_STRETCH:
		case RENDERCTRLTYPE::RENDER_TEXT_FOCUS:
			RenderGeomRectImage(ipControl);
			if (ipControl->strString[0])
			{
				int nLength = strlen(ipControl->strString);
				if (nLength > 0 && nLength < 64 && ipControl->pFont)
				{
					int nUp = 0;
					if (m_dwScreenWidth == 640)
						nUp = -1;
					if (ipControl->nTextureSetIndex == 526)
					{
						ipControl->pFont->Render(
							(int)(float)((float)(ipControl->nWidth - (float)(10 * nLength)) + ipControl->nPosX),
							nUp + (int)(float)((float)(ipControl->nHeight - 18.0) + ipControl->nPosY),
							(int)ipControl->eRenderType);
					}
					else
					{
						const auto origin = font_layout::CenterCaption(
							{ ipControl->nPosX, ipControl->nPosY, ipControl->nWidth, ipControl->nHeight },
							ipControl->pFont->GetSingleLineWidth(), static_cast<float>(m_nFontSize));
						ipControl->pFont->Render(static_cast<int>(std::lround(origin.x)),
							nUp + static_cast<int>(std::lround(origin.y)), (int)ipControl->eRenderType);
					}
				}
			}
			break;
		case RENDERCTRLTYPE::RENDER_3DOBJ:
			if (ipControl->n3DObjIndex < 737 || ipControl->n3DObjIndex > 739)
			{
				TMMesh* pMesh = g_pMeshManager->GetCommonMeshData(ipControl->n3DObjIndex, 0, 3_min);
				// Port the exact WYD 7.48 control renderer from Ghidra
				// FUN_0042E8A1: classic UI keeps scale 1, UI mode 2 compensates
				// by the height ratio. The imported 7.59 resize and 0.9 factors
				// enlarged legacy 3D item meshes and moved them outside their cells.
				float fScale = g_UIVer == 2 ? inventory_projection::MeshScale(
					RenderDevice::m_fUIScaleX, RenderDevice::m_fHeightRatio) : 1.0f;
				if (ipControl->dwBGColor == -1)
					fScale = fScale * 0.80000001f;

				if (ipControl->n3DObjIndex >= 937 && ipControl->n3DObjIndex <= 946
					|| ipControl->n3DObjIndex >= 300 && ipControl->n3DObjIndex <= 303)
				{
					fScale = 0.5f;
				}

				if (pMesh)
				{
					pMesh->RenderForUI((int)ipControl->nPosX, (int)ipControl->nPosY, ipControl->fAngle, ipControl->fScale * fScale,
						ipControl->dwColor, ipControl->nTextureIndex, ipControl->nTextureSetIndex, ipControl->sLegend);
				}
				if (ipControl->dwBGColor)
				{
					int nTexIndex = 123;
					if (ipControl->dwBGColor == 0xFFFFFFAA)
						nTexIndex = 56;
					if (ipControl->dwBGColor == 0xFFFFFFFF)
						nTexIndex = 273;
					if (ipControl->dwBGColor == 0xFF8800BB)
						nTexIndex = 122;
					if (ipControl->dwBGColor == 0xFF444488)
						nTexIndex = 122;
					if (ipControl->dwBGColor == 0xFFFF0000)
						nTexIndex = 56;

					RenderGeomControlBG(ipControl, ipControl->dwBGColor, nTexIndex);
				}

			}
			else
			{
				static const unsigned int dwColor[3] = { 0xFFFF4400, 0xFF3366FF, 0xFF00FF00 };
				const float fScale = inventory_projection::MeshScale(
					RenderDevice::m_fUIScaleX, RenderDevice::m_fHeightRatio);
				TMMesh* pMesh = g_pMeshManager->GetCommonMeshData(ipControl->n3DObjIndex, 1, 3_min);
				if (pMesh && pMesh->m_sizeVertex == sizeof(RDLVERTEX))
				{
					pMesh->RenderForUI((int)ipControl->nPosX, (int)ipControl->nPosY, ipControl->fAngle, ipControl->fScale * fScale,
						ipControl->dwColor, ipControl->nTextureIndex, ipControl->nTextureSetIndex, ipControl->sLegend,
						dwColor[ipControl->n3DObjIndex - 737]);
				}
			}
			break;
		}

		return;
	}
}

void RenderDevice::RenderGeomControlBG(GeomControl* ipControl, DWORD dwColor, int nTextureIndex)
{
	if (m_dwStartTime == 0)
		m_dwStartTime = g_pTimerManager->GetServerTime();

	const auto dwCurrColor = native_inventory_glow::PulsedColor(
		dwColor, g_pTimerManager->GetServerTime() - m_dwStartTime);

	float fX = ipControl->nPosX;
	float fY = ipControl->nPosY;
	float fHalfWidth = (float)(ipControl->m_fWidth * 0.5f) * ipControl->fScale;
	float fHalfHeight = (float)(ipControl->m_fHeight * 0.5f) * ipControl->fScale;

	if (dwColor == -1)
	{
		fHalfWidth = fHalfWidth * 2.0f;
		fHalfHeight = fHalfHeight * 2.0f;
	}

	if (auto* renderer = NativeFrame())
	{
		const auto quad = screen_quads::Rectangle(fX - fHalfWidth, fY - fHalfHeight,
			2.0f * fHalfWidth, 2.0f * fHalfHeight, 1.0f, 1.0f);
		const auto alpha = static_cast<std::uint8_t>(native_inventory_lighting::AlphaReference(m_dwBitCount));
		renderer->DrawScreenEffect(nTextureIndex, quad, {dwCurrColor, textured_draw11::Blend::Additive,
			textured_draw11::Sampling::LinearWrap, alpha}, *g_pTextureManager);
	}
}
