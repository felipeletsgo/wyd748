#include "pch.h"
#include "../../render/d3d11/FrameRenderer11.h"
#include "../../render/d3d11/TextureUpload11.h"
#include "../../render/FontMask.h"
#include "ResourceTextGdi.h"
#include "TMFont2.h"
#include "TMGlobal.h"
#include "SingleLineTextLayout.h"
#include <climits>
#include <limits>

namespace {

static_assert(WYD_RGBA(0xb8u, 0x88u, 0x4cu, 0u) == 0x00b8884cu);
static_assert(WYD_RGBA(0xb8u, 0x88u, 0x4cu, 0x80000000u) == 0x80b8884cu);
static_assert(WYD_RGBA(0xb8u, 0x88u, 0x4cu, 0xff000000u) == 0xffb8884cu);

// Keep the selected font and GDI state when a wide run needs a larger bitmap.
class ScopedFontBitmap
{
public:
	explicit ScopedFontBitmap(HDC dc) : m_dc(dc) {}
	~ScopedFontBitmap()
	{
		if (m_previous)
			SelectObject(m_dc, m_previous);
		if (m_bitmap)
			DeleteObject(m_bitmap);
	}

	bool Create(int width, int height, unsigned int*& bits)
	{
		BITMAPINFO info{};
		info.bmiHeader.biSize = sizeof(BITMAPINFOHEADER);
		info.bmiHeader.biWidth = width;
		info.bmiHeader.biHeight = -height;
		info.bmiHeader.biPlanes = 1;
		info.bmiHeader.biBitCount = 32;
		info.bmiHeader.biCompression = BI_RGB;
		void* pixels = nullptr;
		m_bitmap = CreateDIBSection(m_dc, &info, DIB_RGB_COLORS, &pixels, nullptr, 0);
		if (!m_bitmap || !pixels)
			return false;
		const auto previous = SelectObject(m_dc, m_bitmap);
		if (!previous || previous == HGDI_ERROR)
			return false;
		m_previous = previous;
		bits = static_cast<unsigned int*>(pixels);
		return true;
	}

	ScopedFontBitmap(const ScopedFontBitmap&) = delete;
	ScopedFontBitmap& operator=(const ScopedFontBitmap&) = delete;

private:
	HDC m_dc;
	HBITMAP m_bitmap{};
	HGDIOBJ m_previous{};
};

}

TMFont2::TMFont2()
{
	m_dwShadeColor = 0xFF000000;
	m_dwColor = 0xFFFFFFFF;
	m_fSize = 1.0f;
	m_bMultiLine = 0;
	m_nLineNumber = 0;
	m_fMaximumWidth = 0.0f;
	m_fRasterScale = m_fSize;
	m_bRasterMultiLine = m_bMultiLine;
	m_bCheckZero = 0;
	memset(m_szString, 0, sizeof(m_szString));
	memset(m_szStringArray, 0, sizeof(m_szStringArray));
	memset(m_szStringSize, 0, sizeof(m_szStringSize));

	m_nPosX = -1;
	m_nPosY = -1;
}

TMFont2::~TMFont2()
{
}

bool TMFont2::HasRaster() const
{
	return m_mask.Get() != nullptr;
}

int TMFont2::SetText(const char* szString, unsigned int dwColor, int bCheckZero)
{
	if (!StoreText(szString, dwColor, bCheckZero))
		return 0;
	return Rasterize();
}

unsigned int TMFont2::DimForBrightness(unsigned int color)
{
	if (RenderDevice::m_nBright <= 58)
		return color;
	const int amount = RenderDevice::m_nBright - 40;
	const auto dim = [amount](unsigned int channel) {
		return static_cast<unsigned int>((std::max)(0, static_cast<int>(channel) - amount));
	};
	return WYD_RGBA(dim(WYDCOLOR_RED(color)), dim(WYDCOLOR_GREEN(color)), dim(WYDCOLOR_BLUE(color)), WYDCOLOR_ALPHA(color));
}

int TMFont2::StoreText(const char* szString, unsigned int dwColor, int bCheckZero)
{
	if (!szString)
		return 0;
	const auto nStrLength = strnlen_s(szString, MAX_STRLENGTH);
	if (nStrLength >= MAX_STRLENGTH)
		return 0;
	m_nLineNumber = 0;

	m_dwColor = DimForBrightness(dwColor);

	// Render may retry with this instance's own buffer after a device failure.
	memmove(m_szString, szString, nStrLength + 1);
	if (m_bMultiLine != 1)
		m_szString[82] = 0;
	m_bCheckZero = bCheckZero;
	return 1;
}

int TMFont2::Rasterize()
{
	m_fRasterScale = m_fSize;
	m_bRasterMultiLine = m_bMultiLine;
	const auto failTexture = [this]() {
		m_mask.Reset();
		m_nRasterWidth = 0;
		m_nRasterHeight = 0;
		return FALSE;
	};
	if (!g_pDevice || !g_pDevice->m_hDC)
		return failTexture();
	const auto measure = [](const std::string& text) {
		float width = 0.0f;
		// Match the texture chunk boundaries, including their GDI metrics.
		for (size_t offset = 0; offset < text.size(); offset += 42) {
			SIZE size{};
			const int count = static_cast<int>((std::min)(size_t{42}, text.size() - offset));
			if (!resource_text::Measure(g_pDevice->m_hDC, text.data() + offset, count, &size))
				return std::numeric_limits<float>::infinity();
			width += size.cx;
		}
		return width;
	};
	const auto display = m_bMultiLine == 1 ? std::string(m_szString) :
		font_layout::Ellipsize(m_szString, m_fSize, m_fMaximumWidth, measure);
	const int nLen = static_cast<int>(display.size());

	// Windows-1252 has one byte per glyph, including accented letters. The
	// old DBCS boundary test could move an accent into the wrong chunk.
	memset(m_szStringArray, 0, sizeof(m_szStringArray));
	m_nLineNumber = (std::max)(1, (nLen + 41) / 42);
	for (int line = 0; line < m_nLineNumber; ++line)
	{
		const int offset = line * 42;
		const int count = (nLen - offset) > 42 ? 42 : nLen - offset;
		memcpy(m_szStringArray[line], display.data() + offset, count);
	}

	if (!g_pDevice->m_hbmBitmap || !g_pDevice->m_pBitmapBits || RenderDevice::m_nFontSize <= 0 ||
		RenderDevice::m_nFontSize >= INT_MAX / m_nLineNumber - 1)
		return failTexture();
	const int maskRows = m_nLineNumber * (RenderDevice::m_nFontSize + 1);
	const int maskHeight = (std::max)(RenderDevice::m_nFontTextureSizeY, maskRows);
	if (!font_mask::ValidMaskDimensions(RenderDevice::m_nFontTextureSize,
		RenderDevice::m_nFontTextureSize, maskRows))
		return failTexture();

	memset(m_szStringSize, 0, sizeof(m_szStringSize));
	const int baseWidth = RenderDevice::m_nFontTextureSize;
	int bitmapWidth = baseWidth;
	for (int line = 0; line < m_nLineNumber; ++line)
	{
		SIZE size{};
		if (!resource_text::Measure(g_pDevice->m_hDC, m_szStringArray[line],
			static_cast<int>(strlen(m_szStringArray[line])), &size) ||
			size.cx < 0 || size.cx >= D3D11_REQ_TEXTURE2D_U_OR_V_DIMENSION)
			return failTexture();
		m_szStringSize[line] = static_cast<short>(size.cx);
		// Keep one clear column beyond the measured run for edge sampling.
		bitmapWidth = (std::max)(bitmapWidth, static_cast<int>(size.cx) + 1);
	}

	ScopedFontBitmap wideBitmap(g_pDevice->m_hDC);
	int bitmapHeight = baseWidth;
	auto* bitmapBits = g_pDevice->m_pBitmapBits;
	if (bitmapWidth > baseWidth)
	{
		bitmapHeight = maskHeight;
		if (!wideBitmap.Create(bitmapWidth, bitmapHeight, bitmapBits))
			return failTexture();
	}
	{
		RECT rect;
		rect.left = 0;
		rect.top = 0;
		rect.right = bitmapWidth;
		rect.bottom = maskRows;

		if (!FillRect(g_pDevice->m_hDC, &rect, static_cast<HBRUSH>(GetStockObject(BLACK_BRUSH))))
			return failTexture();
		for (int nLine = 0; nLine < m_nLineNumber; ++nLine)
		{
			char szTemp[45]{};
			memset(szTemp, ' ', sizeof(szTemp));

			// This buffer contains only spaces and has no terminator yet.
			if (!resource_text::Draw(g_pDevice->m_hDC, 0, nLine * (RenderDevice::m_nFontSize + 1), szTemp, sizeof(szTemp)))
				return failTexture();

			sprintf(szTemp, "%s ", m_szStringArray[nLine]);

			if (strlen(szTemp) && !resource_text::Draw(g_pDevice->m_hDC, 0,
				nLine * (RenderDevice::m_nFontSize + 1), szTemp, static_cast<int>(strlen(szTemp))))
				return failTexture();

			if (m_bCheckZero)
			{
				char szTemp2[45]{};

				bool bFind = false;
				int nLenTemp = strlen(szTemp);

				for (int nT = 0; nT < nLenTemp; ++nT)
				{
					if (szTemp[nT] == '0')
					{
						szTemp2[nT] = '/';
						bFind = true;
					}
					else
					{
						szTemp2[nT] = ' ';
					}
				}

				if (bFind)
				{
					if (!SetBkMode(g_pDevice->m_hDC, TRANSPARENT))
						return failTexture();
					const BOOL drawn = resource_text::Draw(g_pDevice->m_hDC, 0,
						nLine * (RenderDevice::m_nFontSize + 1), szTemp2, static_cast<int>(strlen(szTemp2)));
					const int restored = SetBkMode(g_pDevice->m_hDC, OPAQUE);
					if (!drawn || !restored)
						return failTexture();
				}
			}

		}
	}

	auto* renderer = g_pDevice->NativeFrame();
	if (!renderer || !renderer->Context() || !GdiFlush())
		return failTexture();
	if (!m_mask.Get())
		m_mask.Store(renderer->CachedResources(), std::make_unique<texture_upload11::FontMask>());
	if (FAILED(m_mask.Get()->Update(renderer->Context(), bitmapBits, bitmapWidth,
		bitmapHeight, maskRows, maskHeight)))
		return failTexture();
	m_nRasterWidth = bitmapWidth;
	m_nRasterHeight = maskHeight;
	return TRUE;
}

char* TMFont2::GetText()
{
	return m_szString;
}

float TMFont2::GetSingleLineWidth() const
{
	const float width = font_layout::Measure(m_szStringSize, m_nLineNumber);
	return width > 0.0f ? width * m_fSize + 1.0f : 0.0f;
}

void TMFont2::SetMaximumWidth(float width)
{
	if (!std::isfinite(width) || width < 0.0f)
		width = 0.0f;
	if (m_fMaximumWidth == width && m_fRasterScale == m_fSize && m_bRasterMultiLine == m_bMultiLine)
		return;
	m_fMaximumWidth = width;
	Rasterize();
}

int TMFont2::Render(int nPosX, int nPosY, int nRenderType)
{
	if (m_nPosX != -1)
		nPosX = m_nPosX;
	if (m_nPosY != -1)
		nPosY = m_nPosY;

	nPosY = nPosY + 1;
	if (!g_pDevice ||
		((!HasRaster() || m_fRasterScale != m_fSize || m_bRasterMultiLine != m_bMultiLine) && !Rasterize()))
		return 0;

	int strLen = strlen(m_szString);

	if (strLen <= 0 || strLen >= MAX_STRRENDER)
		return 0;

	auto* renderer = g_pDevice->NativeFrame();
	const auto draw = [&](float sourceY, float width, float x, float y, DWORD color, float scale) {
		const auto quad = screen_quads::Font(0.0f, sourceY, width, static_cast<float>(RenderDevice::m_nFontSize),
			x, y, scale, scale, static_cast<float>(m_nRasterWidth),
			static_cast<float>(m_nRasterHeight));
		renderer->DrawFontMask(m_mask.Get()->View(), quad, color);
	};
	if (m_bMultiLine != 1 && GetSingleLineWidth() <= 0.0f)
		return 0;
	// Keep the unbounded legacy chunk positioning for non-UI font users.
	const float advanceScale = m_fMaximumWidth > 0.0f ? m_fSize : 1.0f;
	const float singleLineY = static_cast<float>(nPosY);

	int nLength = 0;
	for (int nLine = 0; nLine < m_nLineNumber; ++nLine)
	{
		const int width = m_szStringSize[nLine];
		const float sourceY = static_cast<float>(nLine) * static_cast<float>(RenderDevice::m_nFontSize + 1);
		const bool multiLine = m_bMultiLine == 1;
		const float x = multiLine ? static_cast<float>(nPosX) : static_cast<float>(nPosX) + nLength * advanceScale;
		const float y = multiLine ? singleLineY + static_cast<float>(nLine * RenderDevice::m_nFontSize) : singleLineY;
		const float scale = multiLine ? 1.0f : m_fSize;
		if (nRenderType != (int)RENDERCTRLTYPE::RENDER_TEXT)
			draw(sourceY, static_cast<float>(width), x + 1.0f, y + 1.0f, m_dwShadeColor, scale);
		draw(sourceY, static_cast<float>(width), x, y, m_dwColor, scale);
		nLength += width;
	}

	return TRUE;
}
