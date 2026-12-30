#include "pch.h"
// Names of the skin parts; mesh lifecycle and rendering stay in TMSkinMesh.cpp.
#include "TMSkinMeshCostumes.h"

namespace
{
bool StartsWith(const char* text, const char* prefix)
{
	return !strncmp(text, prefix, strlen(prefix));
}

// These skeletons have one mesh and one texture for each part.
bool FixedNumber(int skeleton)
{
	return skeleton == 45 || skeleton == 46 || skeleton == 53 || skeleton == 54;
}

// Skeletons whose parts all use the texture of the first part.
bool OneTexture(const char* prefix, int part)
{
	const char* name = prefix + 5;
	if (name[0] == 'g' || name[0] == 'o')
		return true;
	for (const char* family : { "be", "bo", "bm", "hy", "sp", "cr", "wb", "wf", "cb", "mi", "mo", "tw", "tr", "et", "bn", "rc", "fn", "bl", "tg" })
		if (StartsWith(name, family))
			return true;
	if (StartsWith(name, "dr") && name[3] == '1')
		return true;
	return part == 1 && (StartsWith(name, "bd") || StartsWith(name, "hs") || StartsWith(name, "dr") && name[3] == '2');
}

// Textures of the mantle that share a mesh with another number.
void ShareMantleMesh(skin_part::Names& names)
{
	int number = 0;
	if (!StartsWith(names.texture, "mesh\\mt0101") || sscanf_s(names.texture + 11, "%d.wyt", &number) != 1)
		return;
	if (number >= 170 && number <= 200 || number >= 32 && number <= 37)
		strcpy_s(names.mesh, "mesh\\mt010131.msh");
	else if (number == 24)
		strcpy_s(names.mesh, "mesh\\mt010124.msh");
}

bool IsBody(const char* name)
{
	return StartsWith(name, "mesh\\ch01") || StartsWith(name, "mesh\\ch02");
}

bool IsFirstPart(const char* name)
{
	return StartsWith(name, "mesh\\ch0101") || StartsWith(name, "mesh\\ch0201");
}

// Selects the male body and a two-digit number at the end of the name.
void SetBodyNumber(char* name, const char* number)
{
	char* end = name + strlen(name);
	end[-9] = '1';
	end[-6] = number[0];
	end[-5] = number[1];
}
}

skin_part::Names skin_part::Choose(int skeleton, const char* prefix, int part, const Look& look)
{
	Names names;
	const bool fixed = FixedNumber(skeleton);
	sprintf_s(names.mesh, "%s%02d%02d.msh", prefix, part + 1, fixed ? 1 : look.mesh + 20 * look.expand + 1);

	const int number = look.skin + look.mesh + 20 * look.expand + 1;
	if (OneTexture(prefix, part))
	{
		const bool ownTexture = skeleton == 53;
		sprintf_s(names.texture, "%s%02d%02d.wyt", prefix, ownTexture ? part + 1 : 1, ownTexture ? 1 : number);
		return names;
	}

	sprintf_s(names.texture, "%s%02d%02d.wyt", prefix, part + 1, fixed ? 1 : number);
	if (!strcmp(names.mesh, "mesh\\ch010218.msh") && !strcmp(names.texture, "mesh\\ch010219.wyt"))
		strcpy_s(names.texture, "mesh\\ch010214.wyt");
	else
		ShareMantleMesh(names);
	return names;
}

void skin_part::ReplaceTexture(char (&texture)[kNameSize])
{
	// Number 13 of the second body uses the first body.
	if (StartsWith(texture + 5, "ch") && texture[8] == '2' && texture[11] == '1' && texture[12] == '3' &&
		(texture[10] == '1' || texture[10] == '4' || texture[10] == '5'))
	{
		const char part = texture[10];
		strcpy_s(texture, "mesh\\ch010130.wyt");
		texture[10] = part;
	}

	static constexpr const char* kReplacements[][2]{
		{ "mesh\\ch020315.wyt", "mesh\\ch020314.wyt" },
		{ "mesh\\bm010102.wyt", "mesh\\mi010105.wyt" },
		{ "mesh\\tr13", "mesh\\tr130101.wyt" },
		{ "mesh\\tr14", "mesh\\tr130101.wyt" },
		{ "mesh\\tr15", "mesh\\tr130101.wyt" },
		{ "mesh\\tr16", "mesh\\tr130101.wyt" },
		{ "mesh\\tr17", "mesh\\tr130101.wyt" },
		{ "mesh\\tr190101", "mesh\\tr180101.wyt" },
		{ "mesh\\tr190102", "mesh\\tr180102.wyt" },
		{ "mesh\\tr200101", "mesh\\tr180101.wyt" },
		{ "mesh\\tr200102", "mesh\\tr180102.wyt" },
		{ "mesh\\ch010237", "mesh\\ch010137.wyt" },
		{ "mesh\\ch010238", "mesh\\ch010138.wyt" },
		{ "mesh\\ch020217", "mesh\\ch020117.wyt" },
	};
	for (const auto& replacement : kReplacements)
		if (StartsWith(texture, replacement[0]))
		{
			strcpy_s(texture, replacement[1]);
			return;
		}
}

void skin_part::HardcoreMantle(int color, Names& names)
{
	strcpy_s(names.mesh, "mesh\\newmt.msh");
	strcpy_s(names.texture, color == 0 ? "mesh\\newmtB000.wys" : color == 1 ? "mesh\\newmtR000.wys" : "mesh\\newmtW000.wys");
}

void skin_part::BaseCostume(int type, int& step, Names& names)
{
	const bool replacesParts = type == 1 || type == 3 || type == 5;
	if (replacesParts && step >= 1 && step <= 6)
	{
		const int number = type == 1 ? (step <= 2 ? 61 : 57) : type == 3 ? 90 : 17;
		sprintf_s(names.mesh, "mesh\\ch02%02d%02d.msh", step, number);
		// The first two parts of type 5 share one texture.
		sprintf_s(names.texture, "mesh\\ch02%02d%02d.wyt", type == 5 && step == 2 ? 1 : step, number);
		step = step % 6 + 1;
	}
	if (type == 3)
		strcpy_s(names.texture, "mesh\\SpiderCos.wyt");

	if (type == 2 || type == 4)
		for (char* name : { names.texture, names.mesh })
		{
			if (!IsBody(name))
				continue;
			// The second part of type 4 uses the texture of the first part.
			if (type == 4 && name == names.texture && StartsWith(name, "mesh\\ch0102"))
				name[strlen(name) - 7] = '1';
			SetBodyNumber(name, type == 4 ? "37" : IsFirstPart(name) ? "30" : "31");
		}
}

int skin_part::FixedTexture(const char* texture)
{
	static constexpr struct { const char* name; int index; } kFixed[]{
		{ "mesh\\LB010101.wyt", 1840 },
		{ "mesh\\LB010201.wyt", 1840 },
		{ "mesh\\LB010301.wyt", 1841 },
		{ "mesh\\LK010101.wyt", 1842 },
		{ "mesh\\LK010201.wyt", 1842 },
		{ "mesh\\LK010301.wyt", 1843 },
	};
	for (const auto& fixed : kFixed)
		if (!strcmp(texture, fixed.name))
			return fixed.index;
	return 0;
}
