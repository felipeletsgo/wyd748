#pragma once
#include "../../wire/CorruptedCrystalAppearance.h"

#include "RuntimeAssetLimits.h"
#include "UITextureSetList.h"
#include "../ScreenTexture.h"
#include "../d3d11/DeviceResources11.h"
#include <array>
#include <cstdint>
#include <memory>

constexpr auto MAX_UI_TEXTURE_SET_LIST = 600;
constexpr auto MAX_UI_TEXTURE = 512;
constexpr auto MAX_EFFECT_TEXTURE = 600;
constexpr auto MAX_DYNAMIC_TEXTURE = 72;

constexpr auto MAX_GUILD_MARK = 64;

constexpr auto GUILD_MARK_WIDTH = 16;
constexpr auto GUILD_MARK_HEIGHT = 12;

struct stGuildMark
{
	int nGuild = -1;
	unsigned int dwLastRenderTime = 0;
	stGuildMark();
	~stGuildMark();
	CachedDeviceResource11<ScreenTexture> texture;
	std::array<char, 632> bitmap{};
	bool HasImage() const { return bitmap[0] != 0; }
};

struct stTextureListInfo
{
	char szFileName[255];
	char szFilePart[255];
	char cAlpha;
	unsigned int dwLastUsedTime;
	unsigned int dwShowTime;
	unsigned int dwLastUsedTimeOld;
	unsigned int dwShowTimeOld;
};

class TextureManager
{
public:
	TextureManager();
	virtual ~TextureManager();

	int InitTextureManager();

	void ReleaseNotUsingTexture();

	int InitUITextureList();
	ScreenTexture* GetUITexture(int nIndex, std::uint32_t showTime);
	std::unique_ptr<char[]> ReadUITexture(int nIndex, bool& isDds, int& size) const;
	std::unique_ptr<char[]> ReadMeshTexture(int index, bool effect, bool& isDds, int& size) const;
	void SetMinimapTiles(const std::array<int, 9>& tiles);

	int InitUITextureSetList();
	void ReleaseUITextureSetList();
	ControlTextureSet* GetUITextureSet(int nIndex);
	int GetUITextureIndex(char* szTextureName);

	int InitEffectTextureList();
	int GetEffectTextureIndex(char* szTextureName);

	int InitModelTextureList();
	static unsigned int ModelTextureMipCount(int index);
	static unsigned int EffectTextureMipCount();
	int GetModelTextureIndex(char* szTextureName);
	int GetCrystalTextureIndex(int stage, int baseIndex) const;

	int InitEnvTextureList();
	static unsigned int EnvTextureMipCount();
	std::unique_ptr<char[]> ReadEnvTexture(int nIndex, bool& isDds, int& size) const;

	int LoadGuildTexture(int nIndex, char* szMarkBuffer);
	ScreenTexture* GetGuildTexture(int nIndex);
	void ReleaseGuildTexture(int nIndex);
	void Release_GuildMarkList();

public:
	stGuildMark m_stGuildMark[64];
	
	static int DYNAMIC_TEXTURE_WIDTH;
	static int DYNAMIC_TEXTURE_HEIGHT;

	char m_szTGAHeader[19];
	char m_szDDSHeader[4];
	int m_nOldShadowX;
	int m_nOldShadowY;
	unsigned int m_LastLoadTime;
	ControlTextureSet m_UITextureSetList[600];
	stTextureListInfo m_stUITextureList[512];
	stTextureListInfo m_stEffectTextureList[MAX_EFFECT_TEXTURE];
	stTextureListInfo m_stModelTextureList[MAX_MODEL_TEXTURE];
	stTextureListInfo m_stEnvTextureList[MAX_ENV_TEXTURE];

private:
	int m_effectTextureCount = 0;
	std::unique_ptr<char[]> ReadWrappedTexture(const char* name, bool& isDds, int& size) const;
	int m_crystalTextureIndices[corrupted_crystal::CriticalCracks + 1]{};
};
