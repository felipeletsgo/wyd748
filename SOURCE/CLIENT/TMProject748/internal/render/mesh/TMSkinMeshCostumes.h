#pragma once

// Selection of the mesh and texture file of each skin part.
namespace skin_part
{
constexpr int kNameSize = 260;

struct Names
{
	char mesh[kNameSize]{};
	char texture[kNameSize]{};
};

// Mesh number, texture number and body extension of one part.
struct Look
{
	int mesh = 0;
	int skin = 0;
	int expand = 0;
};

// Prefix is the skeleton file prefix, for example "mesh\\ch01".
Names Choose(int skeleton, const char* prefix, int part, const Look& look);

// Reviewed native name replacements. Apply them after the mantle selection.
void ReplaceTexture(char (&texture)[kNameSize]);

void HardcoreMantle(int color, Names& names);

// Base costume types 1..5. Imported costumes use CostumeSelection.h. The step
// counts the parts 1..6 for the types that replace each part in order.
void BaseCostume(int type, int& step, Names& names);

// Weapon names without a file of their own select a fixed model texture.
// Returns zero for all other names.
int FixedTexture(const char* texture);
}
