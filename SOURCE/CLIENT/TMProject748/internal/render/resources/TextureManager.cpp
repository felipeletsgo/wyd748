#include "pch.h"
#include "AssetFileOpen.h"
#include "../../platform/diagnostics/PerfTrace.h"
#include "TextureManager.h"
#include "TMGlobal.h"
#include "TMLog.h"
#include "WYD748Assets.h"
#include "ModelTextureDirectory.h"
#include "../mesh/CostumeTable.generated.h"
#include "../../application/CCModePolicy.h"
#include "../../application/InventoryTrash.h"
#include "../../application/WrappedTexture.h"
#include "../d3d11/FrameRenderer11.h"
#include "../d3d11/TextureUpload11.h"

stGuildMark::stGuildMark() = default;
stGuildMark::~stGuildMark() = default;

int TextureManager::DYNAMIC_TEXTURE_WIDTH = 256;
int TextureManager::DYNAMIC_TEXTURE_HEIGHT = 256;

TextureManager::TextureManager()
	: m_stUITextureList{}, m_stEffectTextureList{}, m_stModelTextureList{}, m_stEnvTextureList{}
{
	if (g_pTextureManager != nullptr)
		throw std::exception("TextureManager already initialized");

	m_LastLoadTime = 0;
	sprintf(m_szTGAHeader, "TRUEVISION-XFILE");
	sprintf(m_szDDSHeader, "DDS");

	m_szTGAHeader[16] = 46;
	m_szTGAHeader[17] = 0;

	memset(m_UITextureSetList, 0, sizeof(m_UITextureSetList));
	for (auto& texture : m_stUITextureList)
		texture.cAlpha = 'N';
	for (auto& texture : m_stEffectTextureList)
		texture.cAlpha = 'N';
	for (auto& texture : m_stModelTextureList)
		texture.cAlpha = 'N';
	for (auto& texture : m_stEnvTextureList)
		texture.cAlpha = 'N';

	g_pTextureManager = this;
}

TextureManager::~TextureManager()
{
	ReleaseUITextureSetList();
	Release_GuildMarkList();

	g_pTextureManager = nullptr;
}

int TextureManager::InitTextureManager()
{
	if (!InitUITextureList())
	{
		LOG_WRITELOG("Error in Init UI Texture\r\n");
		return 0;
	}

	if (!InitUITextureSetList())
	{
		LOG_WRITELOG("Error in Init UI Texture Set\r\n");
		return 0;
	}

	if (!InitEffectTextureList())
	{
		LOG_WRITELOG("Error in Init Effect Texture\r\n");
		return 0;
	}

	if (!InitModelTextureList())
	{
		LOG_WRITELOG("Error in Init Model Texture\r\n");
		return 0;
	}

	if (!InitEnvTextureList())
	{
		LOG_WRITELOG("Error in Init Environment Texture\r\n");
		return 0;
	}

	return 1;
}


void TextureManager::ReleaseNotUsingTexture()
{
	unsigned int dwCurrentTime = timeGetTime();
	if (dwCurrentTime - m_LastLoadTime >= 900u)
	{
		m_LastLoadTime = dwCurrentTime;
		auto* renderer = g_pDevice ? g_pDevice->NativeFrame() : nullptr;
		if (!renderer)
			return;

		for (int nIndex = 0; nIndex < MAX_UI_TEXTURE; ++nIndex)
		{
			if (dwCurrentTime - m_stUITextureList[nIndex].dwLastUsedTime > m_stUITextureList[nIndex].dwShowTime)
				renderer->ReleaseUITexture(nIndex);
		}

		for (int nIndex = 0; nIndex < m_effectTextureCount; ++nIndex)
		{
			if (dwCurrentTime - m_stEffectTextureList[nIndex].dwLastUsedTime > m_stEffectTextureList[nIndex].dwShowTime)
				renderer->ReleaseMeshTexture(nIndex, true);
		}

		for (int nIndex = 0; nIndex < MAX_MODEL_TEXTURE; ++nIndex)
		{
			if (dwCurrentTime - m_stModelTextureList[nIndex].dwLastUsedTime > m_stModelTextureList[nIndex].dwShowTime)
				renderer->ReleaseMeshTexture(nIndex, false);
		}

		for (int nIndex = 0; nIndex < MAX_ENV_TEXTURE; ++nIndex)
		{
			if (dwCurrentTime - m_stEnvTextureList[nIndex].dwLastUsedTime > m_stEnvTextureList[nIndex].dwShowTime)
				renderer->ReleaseEnvTexture(nIndex);
		}
	}
}


int TextureManager::InitUITextureList()
{
	// Translate the compact 7.48 rows before the renderer indexes this table.
	if (!WYD748_LoadTextureList(
		TextureListNList_Path,
		"UI\\UITextureList.bin",
		m_stUITextureList,
		_countof(m_stUITextureList)))
	{
		LOG_WRITELOG("Cannot init UI Texture List\n");
		return 0;
	}

	// Isolated 7.59 CC atlas; slot 511 is empty in the shipped 7.48 table.
	if (m_stUITextureList[cc_mode::TextureSlot].szFileName[0] == '\0')
	{
		strcpy_s(m_stUITextureList[cc_mode::TextureSlot].szFileName, "UI\\CC759.wyt");
		m_stUITextureList[cc_mode::TextureSlot].cAlpha = 'A';
	}
	if (m_stUITextureList[inventory_trash::TextureSlot].szFileName[0] == '\0')
	{
		strcpy_s(m_stUITextureList[inventory_trash::TextureSlot].szFileName, inventory_trash::TextureFile);
		m_stUITextureList[inventory_trash::TextureSlot].cAlpha = 'A';
	}
	return 1;
}


ScreenTexture* TextureManager::GetUITexture(int nIndex, std::uint32_t showTime)
{
	if (!wrapped_texture::ValidIndex(nIndex, MAX_UI_TEXTURE))
		return nullptr;

	auto* renderer = g_pDevice->NativeFrame();
	auto* texture = renderer ? renderer->UITexture(nIndex, *this) : nullptr;
	if (texture) {
		m_stUITextureList[nIndex].dwLastUsedTime = timeGetTime();
		m_stUITextureList[nIndex].dwShowTime = showTime;
	}
	return texture;
}

int TextureManager::InitUITextureSetList()
{
	FILE* fp = fopen(TextureSetList_Path, "rb");

	if (!fp)
		return 0;

	std::string text;
	char buffer[4096];
	for (size_t read; (read = fread(buffer, 1, sizeof(buffer), fp)) > 0;)
		text.append(buffer, read);
	fclose(fp);

	// Parse the whole file first: a malformed block can no longer desynchronize
	// the reader, write outside the table or leave rows uninitialized.
	ui_texture_set::Report report{};
	auto records = ui_texture_set::Parse(text, MAX_UI_TEXTURE_SET_LIST, report);
	if (report.skipped || report.truncated || report.duplicates)
		LOG_WRITELOG("UI TextureSetList: %d set(s), %d skipped, %d short, %d duplicate\r\n",
			report.sets, report.skipped, report.truncated, report.duplicates);

	for (auto& record : records)
	{
		auto& set = m_UITextureSetList[record.setIndex];
		delete[] set.pTextureCoord; // a later duplicate replaces the earlier block
		set.nCount = static_cast<int>(record.coords.size());
		set.pTextureCoord = set.nCount ? new ControlTextureCoord[set.nCount] : nullptr;
		for (int nCount = 0; nCount < set.nCount; ++nCount)
		{
			set.pTextureCoord[nCount] = record.coords[nCount];
			// Set 526 is a 10x10 grid of 100-pixel icons regardless of its rows.
			if (record.setIndex == 526)
			{
				const int icon = nCount % 100;
				set.pTextureCoord[nCount].nStartX = 100 * (icon % 10);
				set.pTextureCoord[nCount].nStartY = 100 * (icon / 10);
				set.pTextureCoord[nCount].nWidth = 100;
				set.pTextureCoord[nCount].nHeight = 100;
			}
		}
	}
	// 7.59 UITextureSetList: 455/456/458..465 and 525, atlas NUI/main.wyt.
	// Reserve new sets so the native 318/319 buttons retain their original art.
	const int ccX[] = {212, 92, 62, 122, 122, 152, 32, 2, 242, 110};
	for (int i = 0; i < _countof(ccX); ++i)
	{
		auto& set = m_UITextureSetList[cc_mode::FirstTextureSet + i];
		if (set.pTextureCoord)
			continue;
		set.nCount = 4;
		set.pTextureCoord = new ControlTextureCoord[4];
		for (int state = 0; state < 4; ++state)
			set.pTextureCoord[state] = {cc_mode::TextureSlot, ccX[i], i == 9 ? 23 : 98,
				i == 9 ? 30 : 29, i == 9 ? 30 : 29, 0, 0};
	}
	if (auto& set = m_UITextureSetList[inventory_trash::TextureSet]; !set.pTextureCoord)
	{
		set.nCount = 4;
		set.pTextureCoord = new ControlTextureCoord[4];
		// The states are normal, over, pressed and selected.
		for (int state = 0; state < 4; ++state)
			set.pTextureCoord[state] = {inventory_trash::TextureSlot,
				state == 1 || state == 2 ? inventory_trash::Tile : 0, 0,
				inventory_trash::Tile, inventory_trash::Tile, 0, 0};
	}
	return 1;
}

void TextureManager::ReleaseUITextureSetList()
{
	for (int nIndex = 0; nIndex < MAX_UI_TEXTURE_SET_LIST; ++nIndex)
	{
		if (m_UITextureSetList[nIndex].pTextureCoord != nullptr)
		{
			delete[] m_UITextureSetList[nIndex].pTextureCoord;
			m_UITextureSetList[nIndex].pTextureCoord = nullptr;
		}
	}
}

ControlTextureSet* TextureManager::GetUITextureSet(int nIndex)
{
	if (!wrapped_texture::ValidIndex(nIndex, MAX_UI_TEXTURE_SET_LIST))
		return nullptr;

	return &m_UITextureSetList[nIndex];
}

int TextureManager::GetUITextureIndex(char* szTextureName)
{
	// Compare names without their 3-character extension. Table data is never
	// a format string, and empty or short rows never match.
	return model_texture_748::Find(szTextureName, m_stUITextureList, MAX_UI_TEXTURE);
}

int TextureManager::InitEffectTextureList()
{
	// Accept compact 7.48 rows and the wide effect table without remapping IDs.
	m_effectTextureCount = 0;
	if (!WYD748_LoadTextureList(
		EffectTextureList_Path,
		nullptr,
		m_stEffectTextureList,
		_countof(m_stEffectTextureList)))
	{
		LOG_WRITELOG("Cannot init Effect Texture List\n");
		return 0;
	}

	// Limit lookups and cache retirement to the populated range.
	m_effectTextureCount = MAX_EFFECT_TEXTURE;
	while (m_effectTextureCount > 0 && !m_stEffectTextureList[m_effectTextureCount - 1].szFileName[0])
		--m_effectTextureCount;
	return 1;
}


int TextureManager::GetEffectTextureIndex(char* szTextureName)
{
	// Same stem comparison as the UI and model tables.
	return model_texture_748::Find(szTextureName, m_stEffectTextureList, m_effectTextureCount);
}

int TextureManager::InitModelTextureList()
{
	// The 7.48 model table has 2048 compact rows; unused modern slots stay empty.
	if (!WYD748_LoadTextureList(
		MeshTextureList_Path,
		nullptr,
		m_stModelTextureList,
		_countof(m_stModelTextureList)))
	{
		LOG_WRITELOG("Cannot init model texture list \n");
		return 0;
	}
	if (!model_texture_748::RegisterCitizenMantles(m_stModelTextureList,
		_countof(m_stModelTextureList), [](const char* path) { return _access(path, 0) == 0; }))
	{
		LOG_WRITELOG("Cannot register citizenship cape textures: missing asset or table capacity\n");
		return 0;
	}
	if (!model_texture_748::RegisterTextures(m_stModelTextureList, _countof(m_stModelTextureList),
		costume748::Textures, _countof(costume748::Textures),
		[](const char* path) { return _access(path, 0) == 0; }))
	{
		LOG_WRITELOG("Cannot register costume textures: missing asset or table capacity\n");
		return 0;
	}
	const costume748::Texture crystalTexture[] = {
		{"mesh\\xc740101.wys", 'N'},
		{"mesh\\xc74crack1.wys", 'N'},
		{"mesh\\xc74crack2.wys", 'N'},
		{"mesh\\xc74crack3.wys", 'N'},
	};
	static_assert(_countof(crystalTexture) == _countof(m_crystalTextureIndices));
	if (!model_texture_748::RegisterTextures(m_stModelTextureList, _countof(m_stModelTextureList),
		crystalTexture, _countof(crystalTexture), [](const char* path) { return _access(path, 0) == 0; }))
	{
		LOG_WRITELOG("Cannot register corrupted crystal texture\n");
		return 0;
	}
	for (int i = 1; i <= corrupted_crystal::CriticalCracks; ++i)
		m_crystalTextureIndices[i] = model_texture_748::Find(crystalTexture[i].name,
			m_stModelTextureList, _countof(m_stModelTextureList));
	return 1;
}

int TextureManager::GetCrystalTextureIndex(int stage, int baseIndex) const
{
	if (stage > 0 && stage <= corrupted_crystal::CriticalCracks && m_crystalTextureIndices[stage] >= 0)
		return m_crystalTextureIndices[stage];
	return baseIndex;
}

unsigned int TextureManager::EffectTextureMipCount()
{
	return D3DDevice::m_nMipMap >= 10 ? 4u : 1u;
}

unsigned int TextureManager::ModelTextureMipCount(int index)
{
	const int quality = D3DDevice::m_nMipMap;
	return (quality >= 50 || (quality >= 30 && index > 11 && (quality >= 40 || index < 400))) ? 4u : 1u;
}


int TextureManager::GetModelTextureIndex(char* szTextureName)
{
	return model_texture_748::Find(szTextureName, m_stModelTextureList, MAX_MODEL_TEXTURE);
}

int TextureManager::InitEnvTextureList()
{
	// Environment textures also require field translation, not a raw fread.
	if (!WYD748_LoadTextureList(
		EnvTextureList_Path,
		nullptr,
		m_stEnvTextureList,
		_countof(m_stEnvTextureList)))
	{
		LOG_WRITELOG("Cannot init env texture list \n");
		return 0;
	}
	return 1;
}

unsigned int TextureManager::EnvTextureMipCount()
{
	return D3DDevice::m_nMipMap < 20 ? 1u : 4u;
}

std::unique_ptr<char[]> TextureManager::ReadWrappedTexture(const char* name, bool& isDds, int& size) const
{
	size = 0;
	const char* extension = std::strrchr(name, '.');
	isDds = extension && !_stricmp(extension, TextureList_FileFormat);
	const int handle = asset_file::Open("texture", name);
	if (handle == -1)
		return nullptr;

	std::unique_ptr<char[]> bytes(wrapped_texture::Read(handle, isDds, m_szTGAHeader, size));
	if (bytes && !isDds)
		size += 18;
	return bytes;
}

std::unique_ptr<char[]> TextureManager::ReadEnvTexture(int nIndex, bool& isDds, int& size) const
{
	if (!wrapped_texture::ValidIndex(nIndex, MAX_ENV_TEXTURE))
		return nullptr;
	return ReadWrappedTexture(m_stEnvTextureList[nIndex].szFileName, isDds, size);
}

std::unique_ptr<char[]> TextureManager::ReadUITexture(int nIndex, bool& isDds, int& size) const
{
	if (!wrapped_texture::ValidIndex(nIndex, MAX_UI_TEXTURE))
		return nullptr;
	return ReadWrappedTexture(m_stUITextureList[nIndex].szFileName, isDds, size);
}

std::unique_ptr<char[]> TextureManager::ReadMeshTexture(int index, bool effect, bool& isDds, int& size) const
{
	if (!wrapped_texture::ValidIndex(index, effect ? MAX_EFFECT_TEXTURE : MAX_MODEL_TEXTURE))
		return nullptr;
	const auto& entry = effect ? m_stEffectTextureList[index] : m_stModelTextureList[index];
	return ReadWrappedTexture(entry.szFileName, isDds, size);
}


void TextureManager::SetMinimapTiles(const std::array<int, 9>& tiles)
{
	if (auto* renderer = g_pDevice->NativeFrame())
		renderer->SetMinimapTiles(tiles);
}

int TextureManager::LoadGuildTexture(int nIndex, char* szMarkBuffer)
{
	if (!wrapped_texture::ValidIndex(nIndex, MAX_GUILD_MARK))
		return 0;

	if (!szMarkBuffer || m_stGuildMark[nIndex].HasImage())
		return 0;

	auto& slot = m_stGuildMark[nIndex];
	std::memcpy(slot.bitmap.data(), szMarkBuffer, slot.bitmap.size());
	// The callers validated the bitmap. Keep it across device loss and upload on first use.
	return 1;
}

ScreenTexture* TextureManager::GetGuildTexture(int nIndex)
{
	if (!wrapped_texture::ValidIndex(nIndex, MAX_GUILD_MARK))
		return nullptr;
	auto& slot = m_stGuildMark[nIndex];
	auto* renderer = g_pDevice->NativeFrame();
	return renderer ? renderer->GuildMark(slot.texture, slot.bitmap, GUILD_MARK_WIDTH, GUILD_MARK_HEIGHT) : nullptr;
}

void TextureManager::ReleaseGuildTexture(int nIndex)
{
	auto& slot = m_stGuildMark[nIndex];
	slot.texture.Reset();
	slot.bitmap = {};
}

void TextureManager::Release_GuildMarkList()
{
	for (int nIndex = 0; nIndex < MAX_GUILD_MARK; ++nIndex)
	{
		ReleaseGuildTexture(nIndex);

		m_stGuildMark[nIndex].nGuild = -1;
		m_stGuildMark[nIndex].dwLastRenderTime = 0;
	}
}
