#include "pch.h"
// BASE_* functions split by domain; declarations stay in Basedef.h, global tables and loaders in Basedef.cpp.
#include "Basedef.h"
#include "TMGlobal.h"
#include "ItemEffect.h"
#include "NativeItemVolatile.h"

// Item, equipment, and effect rules.
int BASE_GetItemSanc(STRUCT_ITEM* item)
{
    if (item->sIndex >= 2330 && item->sIndex < 2390)
        return 0;

    if (item->sIndex >= 3200 && item->sIndex < 3300)
        return 0;

    if (item->sIndex >= 3980 && item->sIndex < 4000)
        return 0;

    int sanc{};

    if (item->stEffect[0].cEffect != EF_SANC && item->stEffect[1].cEffect != EF_SANC && item->stEffect[2].cEffect != EF_SANC)
    {
        if (item->stEffect[0].cEffect >= 115 && item->stEffect[0].cEffect <= 126)
            sanc = item->stEffect[0].cValue;

        else if (item->stEffect[1].cEffect >= 115 && item->stEffect[1].cEffect <= 126)
            sanc = item->stEffect[1].cValue;

        else if (item->stEffect[2].cEffect >= 115 && item->stEffect[2].cEffect <= 126)
            sanc = item->stEffect[2].cValue;
    }
    else if (item->stEffect[0].cEffect == EF_SANC)
        sanc = item->stEffect[0].cValue;

    else if (item->stEffect[1].cEffect == EF_SANC)
        sanc = item->stEffect[1].cValue;

    else
        sanc = item->stEffect[2].cValue;

    if (item->sIndex != 786 && item->sIndex != 1936 && item->sIndex != 1937)
    {
        if (sanc < 230)
            sanc %= 10;
        else
            sanc -= 220;

        if (sanc >= 10 && sanc <= 35)
            sanc = (sanc - 10) / 4 + 10;
    }

    return sanc;
}

namespace
{
// The requirement or position column of the item list for one ability type.
int CatalogColumn(const STRUCT_ITEMLIST& entry, char type)
{
    switch (type)
    {
    case EF_LEVEL: return entry.nReqLvl;
    case EF_REQ_STR: return entry.nReqStr;
    case EF_REQ_INT: return entry.nReqInt;
    case EF_REQ_DEX: return entry.nReqDex;
    case EF_REQ_CON: return entry.nReqCon;
    case EF_POS: return entry.nPos;
    default: return 0;
    }
}

// An attack speed of 1 in the item data means 10.
int EffectAmount(char type, int value)
{
    return type == EF_ATTSPEED && value == 1 ? 10 : value;
}

int SumItemEffects(const STRUCT_ITEM& item, char type)
{
    int sum = 0;
    for (const auto& effect : item.stEffect)
        if (effect.cEffect == type)
            sum += EffectAmount(type, effect.cValue);
    return sum;
}

// Some bonuses have a second form that replaces the first form.
char ReplacementType(const STRUCT_ITEM& item, char type, int nPos)
{
    const auto uses = [&](int second) {
        return item.stEffect[1].cEffect == second || item.stEffect[2].cEffect == second;
    };
    if (type == EF_CRITICAL && uses(EF_CRITICAL2)) return EF_CRITICAL2;
    if (type == EF_DAMAGE && nPos == 32 && uses(EF_DAMAGE2)) return EF_DAMAGE2;
    if (type == EF_MPADD && uses(EF_MPADD2)) return EF_MPADD2;
    if (type == EF_HPADD && uses(EF_HPADD2)) return EF_HPADD2;
    if (type == EF_ACADD && uses(EF_ACADD2)) return EF_ACADD2;
    return type;
}

// Reads a mount. It returns false when the item is not a mount.
// lastFixed is the last item index of the mounts with fixed bonuses.
bool ReadMountAbility(const STRUCT_ITEM& item, char type, int lastFixed, int& value)
{
    const int idx = item.sIndex;
    if (idx >= 2330 && idx < 2390)
    {
        switch (type)
        {
        case EF_MOUNTHP: value = item.stEffect[0].sValue; return true;
        case EF_MOUNTSANC: value = item.stEffect[1].cEffect; return true;
        case EF_MOUNTLIFE: value = item.stEffect[1].cValue; return true;
        case EF_MOUNTFEED: value = item.stEffect[2].cEffect; return true;
        case EF_MOUNTKILL: value = item.stEffect[2].cValue; return true;
        }
        if (idx < 2362 || item.stEffect[0].sValue <= 0)
            return true;

        const int level = item.stEffect[1].cEffect;
        const auto& bonus = g_pMountBonus[idx - 2360];
        switch (type)
        {
        case EF_DAMAGE: value = bonus[0] * (level + 20) / 100; break;
        case EF_MAGIC: value = bonus[1] * (level + 15) / 100; break;
        case EF_PARRY: value = bonus[2]; break;
        case EF_RESISTALL: value = bonus[3]; break;
        }
        return true;
    }
    if (idx < 3980 || idx > lastFixed)
        return false;
    const auto& bonus = g_pMountBonus2[idx - 3980];
    switch (type)
    {
    case EF_DAMAGE: value = bonus[0]; break;
    case EF_MAGIC: value = bonus[1]; break;
    case EF_PARRY: value = bonus[2]; break;
    case EF_RESISTALL: value = bonus[3]; break;
    }
    return true;
}

// The refinement of an item, with one more level for accessories from +9.
int AbilitySanc(STRUCT_ITEM* item)
{
    const int sanc = BASE_GetItemSanc(item);
    return sanc >= 9 && g_pItemList[item->sIndex].nPos & 0xF00 ? sanc + 1 : sanc;
}

int RefinedValue(int value, int sanc, char type)
{
    if (!sanc)
        return value;
    switch (type)
    {
    case EF_GRID: case EF_CLASS: case EF_POS: case EF_WTYPE: case EF_RANGE:
    case EF_LEVEL: case EF_REQ_STR: case EF_REQ_INT: case EF_REQ_DEX: case EF_REQ_CON:
    case EF_VOLATILE: case EF_INCUBATE: case EF_INCUDELAY: case EF_PREVBONUS:
        return value;
    }
    if (sanc <= 10)
        return value * (sanc + 10) / 10;

    constexpr int percent[] = { 0, 220, 250, 280, 320, 370, 400 };
    const int level = sanc - 10;
    return (level <= 6 ? percent[level] : level) * 10 * value / 100 / 10;
}

int RunSpeed(int value, int sanc)
{
    if (value >= 3)
        value = 2;
    return value > 0 && sanc >= 9 ? value + 1 : value;
}
}

int BASE_GetItemAbility(STRUCT_ITEM* item, char Type)
{
    int idx = item->sIndex;

    if (idx <= 0 || idx >= MAX_ITEMLIST)
        return 0;

    if (Type == EF_VOLATILE)
        return native_item_volatile::GetAbility(idx, g_pItemList[idx].stEffect, item->stEffect);

    int nUnique = g_pItemList[idx].nUnique;
    if ((Type == EF_DAMAGEADD || Type == EF_MAGICADD) && (nUnique < 41 || nUnique > 50))
        return 0;

    Type = ReplacementType(*item, Type, g_pItemList[idx].nPos);
    int value = CatalogColumn(g_pItemList[idx], Type);
    if (Type != EF_INCUBATE)
    {
        for (const auto& effect : g_pItemList[idx].stEffect)
        {
            if (effect.sEffect == Type || effect.sEffect == EF_HPADD && Type == EF_HPADD2)
                value += EffectAmount(Type, effect.sValue);
        }
    }

    if (ReadMountAbility(*item, Type, 3999, value))
        return value;

    value += SumItemEffects(*item, Type);
    const int sanc = idx <= 40 ? 0 : AbilitySanc(item);

    switch (Type)
    {
    case EF_REGENMP: case EF_REGENHP:
        return value * sanc;
    case EF_TRANS: case EF_REFLEVEL: case EF_GAMEROOM: case EF_FAME:
        return value;
    case EF_HWORDGUILD: case EF_LWORDGUILD:
        return static_cast<unsigned char>(RefinedValue(value, sanc, Type));
    case EF_GRID:
        return value < 0 || value > 7 ? 0 : value;
    case EF_RUNSPEED:
        return RunSpeed(RefinedValue(value, sanc, Type), sanc);
    default:
        return RefinedValue(value, sanc, Type);
    }
}

int BASE_GetSubGuild(int item)
{
    int ret = 0;
    if (item >= 3 && item <= 8)
        ret = item % 3 + 1;

    return ret;
}

int BASE_GetStaticItemAbility(STRUCT_ITEM* item, char Type)
{
    int idx = item->sIndex;

    if (idx <= 0 || idx >= MAX_ITEMLIST)
        return 0;

    if (idx >= 3200 && idx <= 3300)
        return 0;

    int value = CatalogColumn(g_pItemList[idx], Type);
    if (Type != EF_INCUBATE)
    {
        for (const auto& effect : g_pItemList[idx].stEffect)
        {
            if (effect.sEffect == Type)
                value += EffectAmount(Type, effect.sValue);
        }
    }

    if (ReadMountAbility(*item, Type, 3994, value))
        return value;

    const int sanc = AbilitySanc(item);
    if (Type == EF_REGENMP || Type == EF_REGENHP)
        return sanc > 0 ? value * sanc : value;

    value = RefinedValue(value, sanc, Type);
    return Type == EF_RUNSPEED ? RunSpeed(value, sanc) : value;
}

int BASE_GetItemAmount(STRUCT_ITEM* item)
{
    return BASE_GetEffectValue(item, EF_AMOUNT);
}

int BASE_GetOffhandRequirement(int requirement, int weaponType)
{
    return weaponType % 10 > 1 ? requirement * 130 / 100 : requirement;
}

namespace
{
bool MeetsItemTransformation(int requirement, int progression, bool hasSoulLimitSkill)
{
    switch (requirement)
    {
    case 1: return progression >= 6;
    case 2: return progression < 6;
    case 3: return progression >= 6 && hasSoulLimitSkill;
    default: return true;
    }
}
}

int BASE_CanEquip(STRUCT_ITEM* item, STRUCT_SCORE* score, int Pos, int Class, STRUCT_ITEM* pBaseEquip, int OriginalFace, bool hasSoulLimitSkill)
{
    int idx = item->sIndex;
    if (idx <= 0 || idx >= 6500)
        return FALSE;

    int nUnique = g_pItemList[idx].nUnique;
    if (Pos == 15)
        return FALSE;

    if (Pos != -1)
    {
        int tpos = BASE_GetItemAbility(item, EF_POS);
        int pos = (tpos >> Pos) & 1;

        if (pos == 0)
            return FALSE;

        if (Pos == 6 || Pos == 7)
        {
            int OtherPos = (Pos == 6) ? 7 : 6;
            int	OtherIdx = pBaseEquip[OtherPos].sIndex;

            if (OtherIdx > 0 && OtherIdx < MAX_ITEMLIST)
            {
                int nUnique2 = g_pItemList[OtherIdx].nUnique;
                int otherpos = BASE_GetItemAbility(&pBaseEquip[OtherPos], EF_POS);

                if (tpos == 64 || otherpos == 64)
                {
                    if (nUnique == 46)
                    {
                        if (otherpos != 128)
                            return FALSE;
                    }
                    else if (nUnique2 == 46)
                    {
                        if (tpos != 128)
                            return FALSE;
                    }
                    else
                        return FALSE;
                }
            }
        }
    }

    if (Class >= 22 && Class <= 25 || Class == 32)
        Class = OriginalFace;

    int trans = Class % 10;

    if (Pos == 1 && trans > 5
        && item->sIndex != 747
        && item->sIndex != 3500
        && item->sIndex != 3507
        && item->sIndex != 3501
        && item->sIndex != 3502
        && item->sIndex != 3303)
    {
        return FALSE;
    }

    if (!MeetsItemTransformation(BASE_GetItemAbility(item, EF_TRANS), trans, hasSoulLimitSkill))
        return FALSE;

    if (!((BASE_GetItemAbility(item, EF_CLASS) >> Class / 10) & 1))
    {
        if (trans <= 5)
            return FALSE;

        int pos = BASE_GetItemAbility(item, EF_POS);
        if (pos != 64 && pos != 128 && pos != 192)
            return FALSE;
    }
    if (nUnique % 10 >= 9 && nUnique < 40 && trans < 6)
        return FALSE;

    int lvl = BASE_GetItemAbility(item, EF_LEVEL);
    int str = BASE_GetItemAbility(item, EF_REQ_STR);
    int spt = BASE_GetItemAbility(item, EF_REQ_INT);
    int agi = BASE_GetItemAbility(item, EF_REQ_DEX);
    int con = BASE_GetItemAbility(item, EF_REQ_CON);

    if (Pos == 7)
    {
        const int weaponType = BASE_GetItemAbility(item, EF_WTYPE);
        lvl = BASE_GetOffhandRequirement(lvl, weaponType);
        str = BASE_GetOffhandRequirement(str, weaponType);
        spt = BASE_GetOffhandRequirement(spt, weaponType);
        agi = BASE_GetOffhandRequirement(agi, weaponType);
        con = BASE_GetOffhandRequirement(con, weaponType);
    }

    if (trans < 5)
    {
        if (lvl > static_cast<long long>(score->Level))
            return FALSE;
        if (str > static_cast<long long>(score->Str))
            return FALSE;
        if (spt > static_cast<long long>(score->Int))
            return FALSE;
        if (agi > static_cast<long long>(score->Dex))
            return FALSE;
        if (con > static_cast<long long>(score->Con))
            return FALSE;
    }

    return TRUE;
}

int BASE_CanEquip_RecvRes(STRUCT_REQ* req, STRUCT_ITEM* item, STRUCT_SCORE* score, int Class, int OriginalFace, bool hasSoulLimitSkill)
{
    if (!req)
        return 0;
    *req = {};
    int idx = item->sIndex;

    if (idx <= 0 || idx >= 6500)
        return 0;
    int nUnique = g_pItemList[idx].nUnique;

    if (Class >= 22 && Class <= 25 || Class == 32)
        Class = OriginalFace;
    int mount = 0;
    if (idx >= 2300 && idx < 2390)
        mount = (idx - 2300) % 30;
    int  trans = Class % 10;
    if ((mount == 19 || mount == 20) && trans <= 5)
        return 0;
    req->Class = 1;
    if (!MeetsItemTransformation(BASE_GetItemAbility(item, EF_TRANS), trans, hasSoulLimitSkill))
        req->Class = 0;

    int cls = (BASE_GetItemAbility(item, EF_CLASS) >> Class / 10) & 1;
    int tpos = BASE_GetItemAbility(item, EF_POS);
    if (!cls)
    {
        if (trans > 5)
        {
            if (tpos != 64 && tpos != 128 && tpos != 192)
                req->Class = 0;
        }
        else
        {
            req->Class = 0;
        }
    }
    if (Class <= 31 && Class % 10 != 1 && tpos == 2)
        req->Class = 0;
    if (nUnique % 10 >= 9 && nUnique < 40 && trans < 6)
        req->Class = 0;

    int lvl = BASE_GetItemAbility(item, EF_LEVEL);
    int str = BASE_GetItemAbility(item, EF_REQ_STR);
    int spt = BASE_GetItemAbility(item, EF_REQ_INT);
    int agi = BASE_GetItemAbility(item, EF_REQ_DEX);
    int con = BASE_GetItemAbility(item, EF_REQ_CON);

    const bool bypassStats = trans >= 5;
    req->Level = bypassStats || static_cast<long long>(score->Level) >= lvl;
    req->Str = bypassStats || static_cast<long long>(score->Str) >= str;
    req->Int = bypassStats || static_cast<long long>(score->Int) >= spt;
    req->Dex = bypassStats || static_cast<long long>(score->Dex) >= agi;
    req->Con = bypassStats || static_cast<long long>(score->Con) >= con;

    return 1;
}

int BASE_GetBonusItemAbilityNosanc(STRUCT_ITEM* item, char Type)
{
    if (item->sIndex <= 0 || item->sIndex >= MAX_ITEMLIST)
        return 0;

    if (item->sIndex >= 3200 && item->sIndex <= 3300)
        return 0;

    if (item->sIndex >= 2330 && item->sIndex < 2390)
        return 0;

    if (item->sIndex >= 3980 && item->sIndex < 4000)
        return 0;

    return SumItemEffects(*item, Type);
}

int BASE_GetBonusItemAbility(STRUCT_ITEM* item, char Type)
{
    // Only an index of the item list gives a value.
    const int value = BASE_GetBonusItemAbilityNosanc(item, Type);
    return value ? RefinedValue(value, AbilitySanc(item), Type) : 0;
}

int BASE_GetItemAbilityNosanc(STRUCT_ITEM* item, char type)
{
    int itemId = item->sIndex;
    if (itemId < 0 || itemId >= MAX_ITEMLIST)
        return 0;

    int nUnique = g_pItemList[itemId].nUnique;
    if ((type == EF_DAMAGEADD || type == EF_MAGICADD) && (nUnique < 41 || nUnique > 50))
        return 0;

    type = ReplacementType(*item, type, g_pItemList[itemId].nPos);
    int value = CatalogColumn(g_pItemList[itemId], type);
    if (type != EF_INCUBATE && type != EF_HPADD && type != EF_HPADD2)
    {
        for (const auto& effect : g_pItemList[itemId].stEffect)
        {
            if (effect.sEffect == type)
                value += EffectAmount(type, effect.sValue);
        }
    }

    if (ReadMountAbility(*item, type, 3994, value))
        return value;
    return value + SumItemEffects(*item, type);
}

/**
 * Checks whether an effect slot is empty or contains replaceable refinement/color.
 * item is borrowed, required, and read-only. Returns false when all slots
 * contain other effects; does not validate category, cost, or server rules.
 */
bool BASE_CanRefine(STRUCT_ITEM* item)
{
	for (auto i : item->stEffect)
	{
		if (i.cEffect == 0 || i.cEffect == EF_SANC || (i.cEffect >= EF_COLOR0 && i.cEffect <= EF_COLOR9))
			return true;
	}

	return false;
}

/**
 * Identifies EF_SANC or a color in [EF_STARTCOL, EF_MAXCOL).
 * effect is a borrowed read-only reference; cValue is not validated.
 */
bool BASE_HasSancAdd(const STRUCT_BONUSEFFECT& effect)
{
    return effect.cEffect == EF_SANC || (effect.cEffect >= EF_STARTCOL && effect.cEffect < EF_MAXCOL);
}

/**
 * Returns cValue from the first effect recognized by BASE_HasSancAdd.
 * item is read-only. Zero also means no such effect; later effects are
 * neither summed nor used as fallbacks.
 */
int BASE_GetSancEffValue(const STRUCT_ITEM& item)
{
    for (auto& effect : item.stEffect)
    {
        if (BASE_HasSancAdd(effect))
            return effect.cValue;
    }

    return 0;
}

/**
 * Decodes refinement as integer division by 10 up to a maximum of 210.
 * item is borrowed and required. Returns 0 for larger values, missing effects,
 * or IDs 2330..2389, 3200..3299, and 3980..3999 without changing the item.
 * Despite its name, this function neither rolls success nor returns a
 * validated probability.
 */
int BASE_GetItemSancSuccess(STRUCT_ITEM* item)
{
    if (item->sIndex >= 2330 && item->sIndex < 2390)
        return 0;
    if (item->sIndex >= 3200 && item->sIndex < 3300)
        return 0;
    if (item->sIndex >= 3980 && item->sIndex < 4000)
        return 0;

    auto sanc = BASE_GetSancEffValue(*item);

    if (sanc <= 210)
        return sanc / 10;

    return 0;
}

/**
 * Finds effect and returns cValue from its first occurrence, or 0 if absent.
 * item must be non-null and remains unchanged. Zero does not distinguish an
 * absent effect from a present zero-valued one; repeated codes are not summed.
 */
int BASE_GetEffectValue(STRUCT_ITEM* item, int effect)
{
    for (auto i : item->stEffect)
    {
        if (i.cEffect == effect)
            return i.cValue;
    }

    return 0;
}
