#include "pch.h"
#include "TMGlobal.h"

NewApp* g_pApp;
CPSock* g_pSocketManager;
ObjectManager* g_pObjectManager;
EventTranslator* g_pEventTranslator;
MeshManager* g_pMeshManager;
TextureManager* g_pTextureManager;
TimerManager* g_pTimerManager;
TMScene* g_pCurrentScene;
RenderDevice* g_pDevice;
SCursor* g_pCursor;
CSoundManager* g_pSoundManager;

int g_bDebugMsg = 1;
char g_szFontName[128] = { "Tahoma" };
int g_nFontBold = 500;
float g_ClipNear = 0.69f;
float g_ClipFar = 540.0f;

int g_nServerCountList[11];
char g_szServerNameList[11][16];
char g_szServerName[10][10][9];

char g_UIString[500][64];

int g_bHideEffect;
int g_bHideSkillBuffEffect;
int g_bHideSkillBuffEffect2;
int g_nPlayDemo = 1;
int g_UIVer = 2;
int g_nKeyType;


int g_HeightWidth = 256;
int g_HeightHeight = 256;
int g_HeightPosX = 2048;
int g_HeightPosY = 2048;

STRUCT_MIXHELP g_pItemMixHelp[11500];
STRUCT_ITEMHELP g_pItemHelp[6500];

unsigned short g_usLastPacketType;
int g_bLastStop;
int g_bCastleWar;
int g_bCastleWar2;

int g_GameAuto;

int g_GameAuto_mountValue = 30;
int g_GameAuto_hpValue = 30;


unsigned int g_dwStartQuitGameTime;


unsigned int g_dwServerTime;
unsigned int g_pLastFixTime;

unsigned int LastSendTime;


float g_fWide;

HINSTANCE g_hInstance;


int g_objectnumber;
int g_effectnumber;

int g_nUpdateGuildName;

 

char g_pAttribute[1024][1024];

int g_nBattleMaster;

int g_bMoveServer;

int g_bHideBackground = FALSE;

int g_nWeather;

unsigned int CurrentTime;
int g_nMyHumanSpeed = 3;



stMinimapPos g_MinimapPos[256];

int g_bEvent;

int g_bRunning = 1;

int g_nCombineMode = 0;

int g_nSpringTree;
