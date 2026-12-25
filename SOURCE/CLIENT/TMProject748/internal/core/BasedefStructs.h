#pragma once
// Game data structures (STRUCT_*) and their layout checks. Split from Basedef.h in original order; include "Basedef.h" for the whole set.
#include "BasedefLimits.h"

// Canonical WYD 7.48+ score shared byte-for-byte with model.Score.
// Every field is one unsigned 32-bit word; no legacy aliases are retained.
// Game state structures materialized from 7.48 data.
struct STRUCT_SCORE
{
	unsigned int Version;
	unsigned int Level;
	unsigned int Attack;
	unsigned int MagicAttack;
	unsigned int Defense;
	unsigned int MaxHP;
	unsigned int MaxMP;
	unsigned int CurHP;
	unsigned int CurMP;
	unsigned int Str;
	unsigned int Int;
	unsigned int Dex;
	unsigned int Con;
	unsigned int Accuracy;
	unsigned int Evasion;
	unsigned int Parry;
	unsigned int Critical;
	unsigned int Range;
	unsigned int ResistFire;
	unsigned int ResistIce;
	unsigned int ResistHoly;
	unsigned int ResistThunder;
	unsigned int SaveMana;
	unsigned int MagicAmp;
	unsigned int RegenHP;
	unsigned int RegenMP;
	unsigned int StatusPts;
	unsigned int MasterPts;
	unsigned int SkillPts;
	unsigned int Mastery[4];
	unsigned int AttackRun;
	unsigned int Merchant;
};

union STRUCT_BONUSEFFECT
{
	struct
	{
		unsigned char cEffect;
		unsigned char cValue;
	};
	short sValue;
};

struct STRUCT_ITEM
{
	short sIndex;
	STRUCT_BONUSEFFECT stEffect[3];
};

static_assert(sizeof(STRUCT_BONUSEFFECT) == 2, "WYD item effect must be 2 bytes");
static_assert(sizeof(STRUCT_ITEM) == 8, "WYD item must be 8 bytes");
static_assert(offsetof(STRUCT_ITEM, sIndex) == 0, "WYD item index offset changed");
static_assert(offsetof(STRUCT_ITEM, stEffect) == 2, "WYD item effects offset changed");

struct STRUCT_SELCHAR
{
	unsigned short HomeTownX[4];
	unsigned short HomeTownY[4];
	char MobName[4][16];
	STRUCT_SCORE Score[4];
	STRUCT_ITEM Equip[4][MAX_EQUIPITEM];
	unsigned short Guild[4];
	unsigned int Coin[4];
	long long Exp[4];
};

struct STRUCT_MOB
{
	char MobName[16];
	char Clan;
	unsigned short Guild;
	char Class;
	char Rsv;
	unsigned short Quest;
	unsigned int Coin;
	long long Exp;
	unsigned short HomeTownX;
	unsigned short HomeTownY;
	STRUCT_SCORE BaseScore;
	STRUCT_SCORE CurrentScore;
	STRUCT_ITEM Equip[MAX_EQUIPITEM];
	STRUCT_ITEM Carry[64];
	unsigned int LearnedSkill[2];
	char ShortSkill[4];
	char GuildLevel;
	char dummy[227];
	unsigned short CurrentKill;
	unsigned short TotalKill;
bool HasSoulSkill() const
	{
		return this->LearnedSkill[0] & 0x40000000;
	}
};

struct STRUCT_AFFECT
{
	char Type;
	char Level;
	short Value;
	int Time;
};
static_assert(sizeof(STRUCT_AFFECT) == kUpdateAffectEntrySize,
	"TMProject748 affect entry size changed");
static_assert(offsetof(STRUCT_AFFECT, Type) == kUpdateAffectTypeOffset,
	"TMProject748 affect Type offset changed");
static_assert(offsetof(STRUCT_AFFECT, Level) == kUpdateAffectLevelOffset,
	"TMProject748 affect Level offset changed");
static_assert(offsetof(STRUCT_AFFECT, Value) == kUpdateAffectValueOffset,
	"TMProject748 affect Value offset changed");
static_assert(offsetof(STRUCT_AFFECT, Time) == kUpdateAffectTimeOffset,
	"TMProject748 affect Time offset changed");

struct STRUCT_POSITION
{
	int X;
	int Y;
};

struct STRUCT_MIXHELP
{
	short Color[9];
	short Icon;
	char Help[9][128];
	char Name[128];
};

// Runtime catalog effect. The 7.48 ItemList.bin stores 16-bit values; the
// value is 32-bit in memory so ItemListWide.csv can carry the server's full
// catalog bonuses (WYD-Go extension).
struct STRUCT_STATICEFFECT
{
	short sEffect;
	int sValue;
};

struct STRUCT_ITEMLIST
{
	char Name[64];
	short nIndexMesh;
	short nIndexTexture;
	short nIndexVisualEffect;
	short nReqLvl;
	short nReqStr;
	short nReqInt;
	short nReqDex;
	short nReqCon;
	STRUCT_STATICEFFECT stEffect[12];
	int nPrice;
	short nUnique;
	short UNK_1;
	int nPos;
	short nExtra;
	short nGrade;
	int UNK_2;
	short mType;
	short mData;
	short UNK_3;
	short UNK_4;
};

struct STRUCT_EXT1
{
	int Data[8];
	STRUCT_AFFECT Affect[32];
};

struct STRUCT_SUBCLASS
{
	unsigned int LearnedSkill[2];
	STRUCT_ITEM Equip;
	STRUCT_SCORE CurrentScore;
	long long Exp;
	char ShortSkill[20];
	char Reserved[4];
};

struct STRUCT_EXT2
{
	char Quest[12];
	unsigned int LastConnectTime;
	STRUCT_SUBCLASS SubClass[2];
	char ItemPassWord[16];
	unsigned int ItemPos;
	int SendLevItem;
	short AdminGuildItem;
	char Dummy[126];
};

struct STRUCT_DAM
{
	unsigned short TargetID;
	// WYD 7.48 stores each target as one WORD id plus one signed WORD damage.
	// Keeping this pair at four bytes restores AttackOne/Two/Multi to 48/52/96.
	short Damage;
};

struct STRUCT_SPELL
{
	int SkillPoint;
	int TargetType;
	int ManaSpent;
	int Delay;
	int Range;
	int InstanceType;
	int InstanceValue;
	int TickType;
	int TickValue;
	int AffectType;
	int AffectValue;
	int AffectTime;
	char Act1[8];
	char Act2[8];
	int InstanceAttribute;
	int TickAttribute;
	int Aggressive;
	int MaxTarget;
	int bParty;
	int AffectResist;
	int Passive;
	int ForceDamage;

	int UNK_01;
	int UNK_02;

};

struct STRUCT_AIRMOVELIST
{
	int nX;
	int nY;
};

struct STRUCT_TOTOLIST
{
	char szTime[32];
	char szTeamA[32];
	char szTeamB[32];
};

struct STRUCT_REQ
{
	bool Class;
	bool Level;
	bool Str;
	bool Dex;
	bool Int;
	bool Con;
};
struct
	STRUCT_ITEMHELP
{
	int Color[9];
	char Help[9][128];
};

struct STRUCT_GUILDZONE
{
	int ChargeGuild;
	int ChallangeGuild;
	int GuildStartX;
	int GuildStartY;
	STRUCT_POSITION Start;
	int vx1;
	int vy1;
	int vx2;
	int vy2;
	int ax1;
	int ay1;
	int ax2;
	int ay2;
	int hx;
	int hy;
	int gx;
	int gy;
	int Tax;
	int ChargeClan;
	int ChargeCount;
};
