#pragma once

#include "NewApp.h"
#include "CPSock.h"
#include "ObjectManager.h"
#include "MeshManager.h"
#include "TextureManager.h"
#include "TimerManager.h"
#include "TMScene.h"
#include "RenderDevice.h"
#include "EventTranslator.h"
#include "dsutil.h"
#include "SControl.h"
#include "TMPaths.h"
#include "ResourceControl.h"
#include "Basedef.h"

constexpr unsigned int WYDCOLOR_ALPHA(unsigned int color) { return color & 0xFF000000; }
constexpr unsigned int WYDCOLOR_RED(unsigned int color) { return (((unsigned int)0xFF0000 & color) >> 16); }
constexpr unsigned int WYDCOLOR_GREEN(unsigned int color) { return (((unsigned short)0xFF00 & color) >> 8); }
constexpr unsigned int WYDCOLOR_BLUE(unsigned int color) { return ((unsigned char)0xFF & color); }
constexpr unsigned int WYD_RGBA(unsigned int r, unsigned int g, unsigned int b, unsigned int alphaBits)
{
    return WYDCOLOR_ALPHA(alphaBits) | ((r & 0xFFu) << 16) | ((g & 0xFFu) << 8) | (b & 0xFFu);
}

constexpr DWORD operator""_min(unsigned long long min)
{
    return static_cast<DWORD>(min) * 60000;
}

extern NewApp* g_pApp;
extern CPSock* g_pSocketManager;
extern ObjectManager* g_pObjectManager;
extern EventTranslator* g_pEventTranslator;
extern MeshManager* g_pMeshManager;
extern TextureManager* g_pTextureManager;
extern TimerManager* g_pTimerManager;
extern TMScene* g_pCurrentScene;
extern RenderDevice* g_pDevice;
extern SCursor* g_pCursor;
extern CSoundManager* g_pSoundManager;

extern int g_bDebugMsg;
extern char g_szFontName[128];
extern int g_nFontBold;
extern float g_ClipNear;
extern float g_ClipFar;

extern int g_nServerCountList[11];
extern char g_szServerNameList[11][16];
extern char g_szServerName[10][10][9];

extern char g_UIString[500][64];

extern int g_bHideEffect;
extern int g_bHideSkillBuffEffect;
extern int g_bHideSkillBuffEffect2;
extern int g_nPlayDemo;
extern int g_UIVer;
extern int g_nKeyType;


extern int g_HeightWidth;
extern int g_HeightHeight;
extern int g_HeightPosX;
extern int g_HeightPosY;

extern HINSTANCE g_hInstance;
extern STRUCT_MIXHELP g_pItemMixHelp[11500];
extern STRUCT_ITEMHELP g_pItemHelp[6500];

extern unsigned short g_usLastPacketType;
extern int g_bLastStop;
extern int g_bCastleWar;
extern int g_bCastleWar2;


extern int g_GameAuto_mountValue;
extern int g_GameAuto_hpValue;


extern int g_GameAuto;


extern unsigned int g_dwStartQuitGameTime;

extern unsigned int g_dwServerTime;
extern unsigned int g_pLastFixTime;

extern unsigned int CurrentTime;
extern unsigned int LastSendTime;


extern float g_fWide;


extern int g_objectnumber;
extern int g_effectnumber;
extern int g_nUpdateGuildName;
extern int g_bMoveServer;

extern int g_nBattleMaster;

extern char g_pAttribute[1024][1024];

extern int g_bHideBackground;

extern int g_nWeather;

extern int g_nMyHumanSpeed;



extern stMinimapPos g_MinimapPos[256];

extern int g_bEvent;
extern int g_bRunning;

extern int g_nCombineMode;

extern int g_nSpringTree;

inline const TMVector3 g_vecItemBillPos[28] =
{
    {0.398f, 5.7620001f, 0.70599997f},
    {0.70599997f, 4.9320002f, 0.15700001f},
    {1.117f, 4.072f, 1.22f},
    {-0.66399997f, 3.8039999f, 0.22f},
    {-0.056000002f, 32.778999f, 1.841f},
    {0.035f, 2.605f, -0.46900001f},
    {-1.081f, 2.2149999f, 0.134f},
    {1.182f, 3.1470001f, 1.7359999f},
    {1.52f, 2.3399999f, 1.7359999f},
    {1.924f, 2.2839999f, 0.109f},
    {1.4859999f, 1.878f, -0.5f},
    {-0.164f, 1.425f, 1.908f},
    {1.536f, 0.92199999f, 1.192f},
    {-1.081f, 1.114f, -0.185f},
    {-0.21699999f, 4.5630002f, 1.277f},
    {0.84399998f, 4.0580001f, -0.26499999f},
    {0.84399998f, 4.0580001f, -0.26499999f},
    {1.712f, 3.2249999f, 0.49900001f},
    {-0.77899998f, 3.326f, 0.917f},
    {-0.85900003f, 2.2839999f, 1.835f},
    {0.61199999f, 1.2869999f, 2.2950001f},
    {0.079000004f, 1.467f, -1.028f},
    {0.79000002f, 1.467f, -1.028f},
    {1.679f, 3.8169999f, 0.56300002f},
    {-0.115f, 3.283f, 1.824f},
    {-0.57800001f, 2.77f, -0.041000001f},
    {-0.84799999f, 1.306f, 2.23f},
    {0.76899999f, 0.509f, -1.143f},
};


#include "../ui/AffectSkillIcons.h"

inline constexpr unsigned int g_dwHandIndex[101][2] =
{
    {19,25},{18,24},{15,21},{15,21},{12,18},{22,28},{23,29},
    {20,26},{24,30},{23,31},{32,17},{22,35},{34,44},{34,44},
    {34,44},{34,44},{34,44},{34,44},{34,44},{34,44},{0,0},
    {0,0},{0,0},{0,0},{0,0},{0,0},{0,0},{0,0},{0,0},{0,0},
    {0,0},{0,0},{0,0},{0,0},{0,0},{0,0},{0,0},{0,0},{0,0},
    {0,0},{0,0},{0,0},{0,0},{0,0},{0,0},{0,0},{0,0},{0,0},
    {0,0},{0,0},{0,0},{0,0},{0,0},{0,0},{0,0},{0,0},{0,0},
    {0,0},{0,0},{0,0},{0,0},{0,0},{0,0},{0,0},{0,0},{0,0},
    {0,0},{0,0},{0,0},{0,0},{0,0},{0,0},{0,0},{0,0},{0,0},
    {0,0},{0,0},{0,0},{0,0},{0,0},{0,0},{0,0},{0,0},{0,0},
    {0,0},{0,0},{0,0},{0,0},{0,0},{0,0},{0,0},{0,0},{0,0},
    {0,0},{0,0},{0,0},{0,0},{0,0},{0,0},{0,0},{0,0}
};
