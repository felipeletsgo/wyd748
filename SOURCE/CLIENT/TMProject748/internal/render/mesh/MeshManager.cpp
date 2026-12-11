#include "pch.h"
#include "TMMesh.h"
#include "MeshManager.h"
#include "TMGlobal.h"
#include "TMLog.h"
#include "TMPaths.h"
#include "../../application/AssetLoadValidation.h"
#include <climits>
#include <memory>
#include <new>
static_assert(sizeof(WydMATRIX) == 64, "Animation extents require 64-byte matrices");

namespace {
constexpr unsigned char ObjectMaskEncKeys[172] =
{
   0xB1, 0xDD, 0xB0, 0xAD, 0xBB, 0xEA, 0xC3, 0xA3, 0xBE, 0xC6, 0xB0, 0xA1, 0xC0, 0xDA, 0xC0, 0xCF, 0xB8,
   0xB8, 0xC0, 0xCC, 0xC3, 0xB5, 0xBA, 0xC0, 0xBA, 0xBC, 0xBC, 0xF6, 0xB7, 0xCF, 0xBE, 0xC6, 0xB8, 0xA7,
   0xB4, 0xE4, 0xB0, 0xED, 0xBD, 0xC5, 0xBA, 0xF1, 0xC7, 0xCF, 0xB1, 0xB8, 0xB3, 0xAA, 0xBF, 0xEC, 0xB8,
   0xAE, 0xB3, 0xAA, 0xB6, 0xF3, 0xC1, 0xC1, 0xC0, 0xBA, 0xB3, 0xAA, 0xB6, 0xF3, 0xBB, 0xF5, 0xB3, 0xAA,
   0xB6, 0xF3, 0xC0, 0xC7, 0xBE, 0xEE, 0xB8, 0xB0, 0xC0, 0xCC, 0xB4, 0xC2, 0xC0, 0xCF, 0xC2, 0xEF, 0xC0,
   0xCF, 0xBE, 0xEE, 0xB3, 0xB3, 0xB4, 0xCF, 0xB4, 0xD9, 0xC0, 0xE1, 0xB2, 0xD9, 0xB7, 0xAF, 0xB1, 0xE2,
   0xBE, 0xF8, 0xB4, 0xC2, 0xB3, 0xAA, 0xB6, 0xF3, 0xBF, 0xEC, 0xB8, 0xAE, 0xB3, 0xAA, 0xB6, 0xF3, 0xC1,
   0xC1, 0xC0, 0xBA, 0xB3, 0xAA, 0xB6, 0xF3, 0xB9, 0xAB, 0xB1, 0xC3, 0xC8, 0xAD, 0xB9, 0xAB, 0xB1, 0xC3,
   0xC8, 0xAD, 0xBF, 0xEC, 0xB8, 0xAE, 0xB3, 0xAA, 0xB6, 0xF3, 0xB2, 0xC9, 0xBB, 0xEF, 0xC3, 0xB5, 0xB8,
   0xAE, 0xB0, 0xAD, 0xBB, 0xEA, 0xBF, 0xA1, 0xBF, 0xEC, 0xB8, 0xAE, 0xB3, 0xAA, 0xB6, 0xF3, 0xB2, 0xC9,
   0x00, 0x00
};
}

// Frees every bone animation buffer once and clears the pointers, so calling
// it again (application shutdown after the mesh manager) is a no-op.
void MeshManager::ReleaseBoneAnimations()
{
	for (auto& animation : MeshManager::m_BoneAnimationList)
	{
		free(animation.pBone);
		free(animation.matAnimation);
		free(animation.matQuaternion);
		animation = {};
	}
	memset(MeshManager::m_sAnimationArray, 0, sizeof(MeshManager::m_sAnimationArray));
	memset(g_nMaxSizeOffset, 0, sizeof(g_nMaxSizeOffset));
	MeshManager::m_nFullCount = 0;
}

int g_nMaxSizeOffset[MAX_BONE_ANIMATION_LIST];

stAniSoundTable2 g_MobAniTableEx[4][2];
stAniSoundTable g_MobAniTable[60];

stBoneAni MeshManager::m_BoneAnimationList[MAX_BONE_ANIMATION_LIST]{};
short MeshManager::m_sAnimationArray[MAX_ANI_CLASS][MAX_ANI_TYPE][MAX_ANI_MOTION]{};
char MeshManager::m_aObjectMask[MAX_OBJECT_MASK][MAX_MASK_X][MAX_MASK_Y]{};
int MeshManager::m_nFullCount{0};

MeshManager::MeshManager()
{
	memset(m_stCommonMesh, 0, sizeof(m_stCommonMesh));
	memset(m_stSkinMeshList, 0, sizeof(m_stSkinMeshList));
	memset(m_stValidAniList, 0, sizeof(m_stValidAniList));

	for (int nClass = 0; nClass < MAX_ANI_CLASS; ++nClass)
	{
		for (int nAniTypeNum = 0; nAniTypeNum < MAX_ANI_TYPE; ++nAniTypeNum)
		{
			for (int nAniMotionNum = 0; nAniMotionNum < MAX_ANI_MOTION; ++nAniMotionNum)
			{
				MeshManager::m_sAnimationArray[nClass][nAniTypeNum][nAniMotionNum] = 0;
			}
		}
	}

	m_LastLoadTime = 0;
}

MeshManager::~MeshManager()
{
	ReleaseMesh();
	ReleaseBoneAnimations();
	if (g_pMeshManager == this)
		g_pMeshManager = nullptr;
}

int MeshManager::InitMeshManager()
{
	if (!InitBoneAnimation())
	{
		LOG_WRITELOG("Initialize Bone Animation Failed\r\n");
		return 0;
	}

	FILE* fp = nullptr;
	fopen_s(&fp, MeshList_Path, "rt");

	if (fp == nullptr)
		return 0;

	char line[512]{};
	for (;;)
	{
		const auto result = asset_load::ReadLine(fp, line);
		if (result == asset_load::LineResult::End) break;
		if (result == asset_load::LineResult::Blank) continue;
		int index, count, parts;
		std::string path;
		if (result == asset_load::LineResult::Invalid ||
			!asset_load::ParseList(line, index, path, count, parts, false, false,
				MAX_COMMON_MESH, sizeof(m_stCommonMesh[0].szFileName)))
		{ fclose(fp); return 0; }
		strcpy_s(m_stCommonMesh[index].szFileName, path.c_str());
	}

	fclose(fp);

	return ReadObjectMask();
}

int MeshManager::InitBoneAnimation()
{
	ReleaseBoneAnimations();

	char szFileName[128]{};
	strcpy_s(szFileName, BoneAni4_Path);

	FILE* fpList = nullptr;
	fopen_s(&fpList, szFileName, "rt");

	if (fpList == nullptr)
		return 0;
	const auto fail = [&]() { fclose(fpList); ReleaseBoneAnimations(); return 0; };

	FILE* fpValidAni = nullptr;
	fopen_s(&fpValidAni, ValidIndex_Path, "rb");
	if (!fpValidAni)
	{
		LOG_WRITELOG("Cannot open animation index %s\r\n", ValidIndex_Path);
		return fail();
	}
	const bool complete = fread(m_stValidAniList, sizeof(m_stValidAniList), 1, fpValidAni) == 1;
	fclose(fpValidAni);
	if (!complete)
	{
		LOG_WRITELOG("Incomplete animation index %s\r\n", ValidIndex_Path);
		return fail();
	}

	int nCount = 0;
	int nAniTypeCount = 0;
	int nParts = 0;

	char line[512]{};
	bool loaded[MAX_BONE_ANIMATION_LIST]{};
	for (;;)
	{
		int nFullTickCount = 0;
		const auto result = asset_load::ReadLine(fpList, line);
		if (result == asset_load::LineResult::End) break;
		if (result == asset_load::LineResult::Blank) continue;
		std::string path;
		if (result == asset_load::LineResult::Invalid ||
			!asset_load::ParseList(line, nCount, path, nAniTypeCount, nParts, false, true,
				MAX_BONE_ANIMATION_LIST, 116) || loaded[nCount]) return fail();
		loaded[nCount] = true;

		MeshManager::m_BoneAnimationList[nCount].numAniTypeCount = nAniTypeCount;
		MeshManager::m_BoneAnimationList[nCount].numParts = nParts;

		strcpy_s(MeshManager::m_BoneAnimationList[nCount].szAniName, path.c_str());

		char szTemp[128];
		sprintf_s(szTemp, "%s.bon", MeshManager::m_BoneAnimationList[nCount].szAniName);

		int handle = _open(szTemp, _O_BINARY);
		if (handle < 0) return fail();
		int sz = _filelength(handle);
		if (sz <= 0) { _close(handle); return fail(); }

		MeshManager::m_BoneAnimationList[nCount].pBone = (unsigned int*)malloc(sz);

		if (!MeshManager::m_BoneAnimationList[nCount].pBone ||
			_read(handle, MeshManager::m_BoneAnimationList[nCount].pBone, sz) != sz)
		{ _close(handle); return fail(); }
		_close(handle);

		MeshManager::m_BoneAnimationList[nCount].numBone = sz / 8;
		MeshManager::m_BoneAnimationList[nCount].numBoneBytes = static_cast<unsigned int>(sz);
		unsigned int dwFileIndex = 0;
		std::size_t allocationBytes = 0;
		unsigned int ticks[186]{}, frames[186]{};
		for (size_t nFI = 0; nFI < MeshManager::m_BoneAnimationList[nCount].numAniTypeCount; ++nFI)
		{
			if (m_stValidAniList[nCount][nFI].nI < 0 || m_stValidAniList[nCount][nFI].nI == INT_MAX) return fail();
			const int pathLength = snprintf(szTemp, sizeof(szTemp), "%s%04d.ani", MeshManager::m_BoneAnimationList[nCount].szAniName, m_stValidAniList[nCount][nFI].nI + 1);
			if (pathLength < 0 || pathLength >= sizeof(szTemp)) return fail();
			handle = _open(szTemp, _O_BINARY, 0);

			if (handle >= 0)
			{
				std::size_t bytes = 0;
				const bool valid = asset_load::AnimationMapping(nCount, m_stValidAniList[nCount][nFI].nI) &&
					_read(handle, &ticks[nFI], 4) == 4 && _read(handle, &frames[nFI], 4) == 4 &&
					asset_load::AnimationBytes(ticks[nFI], frames[nFI], MeshManager::m_BoneAnimationList[nCount].numAniFrame, bytes) &&
					_filelength(handle) >= 8 && static_cast<std::size_t>(_filelength(handle) - 8) == bytes &&
					allocationBytes <= static_cast<std::size_t>(INT_MAX) - bytes;
				_close(handle);
				if (!valid) return fail();
				MeshManager::m_BoneAnimationList[nCount].numAniFrame = frames[nFI];
				allocationBytes += bytes;
				nFullTickCount += ticks[nFI];
				++dwFileIndex;
			}
		}

		MeshManager::m_nFullCount = nFullTickCount;
		MeshManager::m_BoneAnimationList[nCount].matAnimation = allocationBytes ? (LPWydMATRIX)malloc(allocationBytes) : nullptr;
		if (allocationBytes && !MeshManager::m_BoneAnimationList[nCount].matAnimation) return fail();

		// This is used on characters animation/bone read. (ch01/02)
		if (nCount == 0 || nCount == 1)
		{
			MeshManager::m_BoneAnimationList[nCount].matQuaternion = allocationBytes ? (LPWydQUATERNION)malloc(allocationBytes / sizeof(WydMATRIX) * sizeof(WydQUATERNION)) : nullptr;
			if (allocationBytes && !MeshManager::m_BoneAnimationList[nCount].matQuaternion) return fail();
		}		
		
		dwFileIndex = 0;
		int nOffset = 0;

		// This loop is related with weapon animations
		for (size_t nFI = 0; nFI < MeshManager::m_BoneAnimationList[nCount].numAniTypeCount; ++nFI)
		{
			if (!ticks[nFI]) continue; // Missing cuts remain sparse; never read newly appeared files into the allocation.
			const int pathLength = snprintf(szTemp, sizeof(szTemp), "%s%04d.ani", MeshManager::m_BoneAnimationList[nCount].szAniName, m_stValidAniList[nCount][nFI].nI + 1);
			if (pathLength < 0 || pathLength >= sizeof(szTemp)) return fail();
			handle = _open(szTemp, _O_BINARY, 0);

			if (handle < 0)
				return fail();

			unsigned int buffer = 0, frameCount = 0;
			std::size_t bytes = 0;
			const bool valid = _read(handle, &buffer, 4) == 4 && _read(handle, &frameCount, 4) == 4 &&
				buffer == ticks[nFI] && frameCount == frames[nFI] &&
				asset_load::AnimationBytes(buffer, frameCount, frames[nFI], bytes) &&
				bytes <= allocationBytes && static_cast<std::size_t>(nOffset) * sizeof(WydMATRIX) <= allocationBytes - bytes;
			if (!valid) { _close(handle); return fail(); }
			MeshManager::m_BoneAnimationList[nCount].numAniCut[dwFileIndex] = buffer;
			if (_read(handle, &MeshManager::m_BoneAnimationList[nCount].matAnimation[nOffset], static_cast<unsigned int>(bytes)) != static_cast<int>(bytes))
			{ _close(handle); return fail(); }

			if (nCount == 0 || nCount == 1)
			{
				for (size_t j = 0; j < MeshManager::m_BoneAnimationList[nCount].numAniFrame * buffer; ++j)
				{
					WydQuaternionRotationMatrix(
						&MeshManager::m_BoneAnimationList[nCount].matQuaternion[j + nOffset],
						&MeshManager::m_BoneAnimationList[nCount].matAnimation[j + nOffset]);
				}				
			}

			nOffset += MeshManager::m_BoneAnimationList[nCount].numAniFrame * buffer;
			_close(handle);

			if (nCount == 0 || nCount == 1)
			{
				int nArrayIndex = m_stValidAniList[nCount][nFI].nI + 1;
				int nWeapon = nArrayIndex / 100 - 1;
				int nAnimation = nArrayIndex % 100 - 1;
				MeshManager::m_sAnimationArray[nCount][nWeapon][nAnimation] = dwFileIndex;

				// TK-BM
				if (nCount == 0)
				{
					if (nAnimation >= 4 && nAnimation < 9)
					{
						for (int nRemainIndex = nAnimation + 1; nRemainIndex < 10; ++nRemainIndex)
							MeshManager::m_sAnimationArray[nCount][nWeapon][nRemainIndex] = MeshManager::m_sAnimationArray[nCount][nWeapon][nAnimation];
					}
					if (nAnimation >= 25 && nAnimation < 29)
					{
						for (int nRemainIndex = nAnimation + 1; nRemainIndex < 30; ++nRemainIndex)
							MeshManager::m_sAnimationArray[nCount][nWeapon][nRemainIndex] = MeshManager::m_sAnimationArray[nCount][nWeapon][nAnimation];
					}
					if (nWeapon >= 12)
					{
						MeshManager::m_sAnimationArray[0][nWeapon][11] = MeshManager::m_sAnimationArray[nCount][11][11];
						MeshManager::m_sAnimationArray[0][nWeapon][12] = MeshManager::m_sAnimationArray[nCount][11][12];
						MeshManager::m_sAnimationArray[0][nWeapon][14] = MeshManager::m_sAnimationArray[nCount][11][14];
					}
					if (nArrayIndex == 138)
					{
						for (int nAniTypeNum = 1; nAniTypeNum < 60; ++nAniTypeNum)
						{
							for (int nAniMotionNum = 0; nAniMotionNum < 56; ++nAniMotionNum)
								MeshManager::m_sAnimationArray[nCount][nAniTypeNum][nAniMotionNum] = MeshManager::m_sAnimationArray[nCount][0][nAniMotionNum];
						}
					}
				}
				else if (nCount == 1)
				{
					if (nAnimation >= 4 && nAnimation < 9)
					{
						for (int nRemainIndex = nAnimation + 1; nRemainIndex < 10; ++nRemainIndex)
							MeshManager::m_sAnimationArray[nCount][nWeapon][nRemainIndex] = MeshManager::m_sAnimationArray[nCount][nWeapon][nAnimation];
					}
					if (nAnimation >= 25 && nAnimation < 29)
					{
						for (int nRemainIndex = nAnimation + 1; nRemainIndex < 30; ++nRemainIndex)
							MeshManager::m_sAnimationArray[nCount][nWeapon][nRemainIndex] = MeshManager::m_sAnimationArray[nCount][nWeapon][nAnimation];
					}
					if (nWeapon == 2 && nAnimation == 4)
					{
						for (int nRemainIndex = 0; nRemainIndex < 4; ++nRemainIndex)
							MeshManager::m_sAnimationArray[nCount][nWeapon][nRemainIndex] = MeshManager::m_sAnimationArray[nCount][1][nRemainIndex];
					}
					if (nArrayIndex == 137)
					{
						for (int nAniTypeNum = 1; nAniTypeNum < MAX_ANI_TYPE; ++nAniTypeNum)
						{
							for (int nAniMotionNum = 0; nAniMotionNum < MAX_ANI_MOTION; ++nAniMotionNum)
								MeshManager::m_sAnimationArray[nCount][nAniTypeNum][nAniMotionNum] = MeshManager::m_sAnimationArray[nCount][0][nAniMotionNum];
						}
					}
				}
			}
			else if(nCount == 2)
			{
				int nArrayIndex = m_stValidAniList[2][nFI].nI + 1;
				int nWeapon = nArrayIndex / 100 - 1;
				int nAnimation = nArrayIndex % 100 - 1;
				MeshManager::m_sAnimationArray[2][nWeapon][nAnimation] = dwFileIndex;

				if (nAnimation == 3)
				{
					for (int i = 4; i < 5; ++i)
						MeshManager::m_sAnimationArray[nCount][nWeapon][i] = MeshManager::m_sAnimationArray[nCount][nWeapon][nAnimation];
				}
				if (nArrayIndex == 307)
				{
					for (int nAniMotionNum = 0; nAniMotionNum < MAX_ANI_MOTION; ++nAniMotionNum)
						MeshManager::m_sAnimationArray[nCount][3][nAniMotionNum] = MeshManager::m_sAnimationArray[nCount][2][nAniMotionNum];
				}
				if (nArrayIndex == 107)
				{
					for (int nAniTypeNum = 1; nAniTypeNum < MAX_ANI_TYPE; ++nAniTypeNum)
					{
						for (int nAniMotionNum = 0; nAniMotionNum < MAX_ANI_MOTION; ++nAniMotionNum)
							MeshManager::m_sAnimationArray[nCount][nAniTypeNum][nAniMotionNum] = MeshManager::m_sAnimationArray[nCount][0][nAniMotionNum];
					}
				}
			}
			else if (nCount == 3 || nCount == 5)
			{
				const int number = m_stValidAniList[nCount][nFI].nI + 1;
				const int weapon = number / 100 - 1;
				const int motion = number % 100 - 1;
				m_sAnimationArray[nCount][weapon][motion] = dwFileIndex;
			}
			else if (nCount == 4)
			{
				int nArrayIndex = m_stValidAniList[4][nFI].nI + 1;
				int nWeapon = nArrayIndex / 100 - 1;
				int nAnimation = nArrayIndex % 100 - 1;
				MeshManager::m_sAnimationArray[4][nWeapon][nAnimation] = dwFileIndex;

				if (nAnimation == 3)
				{
					for (int ll = 4; ll < 5; ++ll)
						MeshManager::m_sAnimationArray[nCount][nWeapon][ll] = MeshManager::m_sAnimationArray[nCount][nWeapon][nAnimation];
				}
				if (nArrayIndex == 108)
				{
					for (int nAniTypeNum = 1; nAniTypeNum < MAX_ANI_TYPE; ++nAniTypeNum)
					{
						for (int nAniMotionNum = 0; nAniMotionNum < MAX_ANI_MOTION; ++nAniMotionNum)
							MeshManager::m_sAnimationArray[nCount][nAniTypeNum][nAniMotionNum] = MeshManager::m_sAnimationArray[nCount][0][nAniMotionNum];
					}
				}
			}
			// Resource IDs 7 and 28 are not character classes in the six-class mapping.
			// Their former alias branch indexed outside m_sAnimationArray.

			if (++dwFileIndex >= MeshManager::m_BoneAnimationList[nCount].numAniTypeCount)
				break;
		}
		if (nCount == 3 || nCount == 5)
		{
			// The two explicit banks belong to this skeleton. Other weapon
			// stances use the default bank.
			for (int weapon = 2; weapon < MAX_ANI_TYPE; ++weapon)
				std::copy_n(m_sAnimationArray[nCount][0], MAX_ANI_MOTION, m_sAnimationArray[nCount][weapon]);
		}
		g_nMaxSizeOffset[nCount] = static_cast<int>(allocationBytes);
	}

	fclose(fpList);
	return 1;
}

void MeshManager::ReleaseMesh()
{
	for (int nIndex = 0; nIndex < MAX_COMMON_MESH; ++nIndex)
	{
		SAFE_DELETE(m_stCommonMesh[nIndex].pMesh);
	}

	for (int nIndex = 0; nIndex < MAX_SKIN_MESH_LIST; ++nIndex)
	{
		memset(m_stSkinMeshList[nIndex].szFileName, 0, sizeof(m_stSkinMeshList[nIndex].szFileName));
		
		SAFE_DELETE(m_stSkinMeshList[nIndex].pMesh);

		if (m_stSkinMeshList[nIndex].m_pBoneMatrix != nullptr)
		{
			free(m_stSkinMeshList[nIndex].m_pBoneMatrix);
			m_stSkinMeshList[nIndex].m_pBoneMatrix = nullptr;
		}
		if (m_stSkinMeshList[nIndex].m_dwNames != nullptr)
		{
			free(m_stSkinMeshList[nIndex].m_dwNames);
			m_stSkinMeshList[nIndex].m_dwNames = nullptr;
		}
	}
}

void MeshManager::ReleaseNotUsingMesh()
{
	unsigned int dwCurrentTime = timeGetTime();
	if (dwCurrentTime - m_LastLoadTime >= 1200u)
	{
		m_LastLoadTime = dwCurrentTime;

		for (int nIndex = 0; nIndex < MAX_COMMON_MESH; ++nIndex)
		{
			if (m_stCommonMesh[nIndex].pMesh != nullptr)
			{
				if (dwCurrentTime - m_stCommonMesh[nIndex].pMesh->m_dwLastUsedTime > m_stCommonMesh[nIndex].pMesh->m_dwShowTime)
				{
					SAFE_DELETE(m_stCommonMesh[nIndex].pMesh);
				}
			}
		}
	}
}

int MeshManager::ReadObjectMask()
{
	FILE* fp = nullptr;
	fopen_s(&fp, ObjectMask_Path, "rb");
	std::unique_ptr<FILE, decltype(&fclose)> input(fp, &fclose);
	if (!input)
	{
		LOG_WRITELOG("Cannot open object mask %s\r\n", ObjectMask_Path);
		return 0;
	}

	std::unique_ptr<signed char[][MAX_MASK_Y][MAX_MASK_X]> masks(
		new (std::nothrow) signed char[MAX_OBJECT_MASK][MAX_MASK_Y][MAX_MASK_X]);
	if (!masks)
	{
		LOG_WRITELOG("Cannot allocate object mask %s\r\n", ObjectMask_Path);
		return 0;
	}

	std::uint32_t fileChecksum = 0;
	if (fread(masks.get(), sizeof(m_aObjectMask), 1, input.get()) != 1 ||
		fread(&fileChecksum, sizeof(fileChecksum), 1, input.get()) != 1)
	{
		LOG_WRITELOG("Incomplete object mask %s\r\n", ObjectMask_Path);
		return 0;
	}

	// The file checksum uses signed byte remainders and wraps at 32 bits.
	std::uint32_t checksum = 0;
	for (int mask = 0; mask < MAX_OBJECT_MASK; ++mask)
		for (int row = 0; row < MAX_MASK_Y; ++row)
			for (const auto value : masks[mask][row])
				checksum += static_cast<std::uint32_t>(value % 4 + 2 * row + 5 * mask);

	if (checksum != fileChecksum)
	{
		LOG_WRITELOG("Object mask checksum mismatch in %s\r\n", ObjectMask_Path);
		return 0;
	}

	auto* bytes = reinterpret_cast<unsigned char*>(masks.get());
	const auto keyLength = std::strlen(reinterpret_cast<const char*>(ObjectMaskEncKeys));
	for (std::size_t i = 0; i < sizeof(m_aObjectMask); ++i)
		bytes[i] = static_cast<unsigned char>(bytes[i] - ObjectMaskEncKeys[i % keyLength] - i);
	std::memcpy(m_aObjectMask, masks.get(), sizeof(m_aObjectMask));
	return 1;
}

int MeshManager::LoadCommonMesh(int nIndex, int bEffect)
{
	if (nIndex < 0 || nIndex >= MAX_COMMON_MESH)
		return 0;

	auto& slot = m_stCommonMesh[nIndex];
	if (slot.pMesh || !slot.szFileName[0] || GetTickCount64() < slot.retryLoadAt)
		return 0;

	auto mesh = std::make_unique<TMMesh>();
	mesh->m_bEffect = bEffect == 1;
	if (!mesh->LoadMsa(slot.szFileName))
	{
		constexpr ULONGLONG retryDelayMs = 1000;
		slot.retryLoadAt = GetTickCount64() + retryDelayMs;
		return 0;
	}

	slot.retryLoadAt = 0;
	slot.pMesh = mesh.release();
	return 1;
}


TMMesh* MeshManager::GetCommonMeshData(int nIndex, int bEffect, DWORD showTime)
{
	if (nIndex < 0 || nIndex >= MAX_COMMON_MESH)
		return 0;

	if (m_stCommonMesh[nIndex].pMesh == nullptr)
		LoadCommonMesh(nIndex, bEffect);

	if (m_stCommonMesh[nIndex].pMesh == nullptr)
		return 0;

	if (m_stCommonMesh[nIndex].pMesh->m_bEffect != bEffect)
		m_stCommonMesh[nIndex].pMesh->m_bEffect = bEffect;

	m_stCommonMesh[nIndex].pMesh->m_dwLastUsedTime = timeGetTime();
	m_stCommonMesh[nIndex].pMesh->m_dwShowTime = showTime;
	return m_stCommonMesh[nIndex].pMesh;
}

int MeshManager::GetSkinMeshIndex(char* szSkinMeshName)
{
	for (int nIndex = 0; nIndex < MAX_SKIN_MESH_LIST; ++nIndex)
	{
		if (m_stSkinMeshList[nIndex].pMesh != nullptr)
		{
			if (!strcmp(m_stSkinMeshList[nIndex].szFileName, szSkinMeshName))
				return nIndex;
		}
	}

	return -1;
}

int MeshManager::GetAvailableSkinMeshIndex()
{
	for (int nIndex = 0; nIndex < MAX_SKIN_MESH_LIST; ++nIndex)
	{
		if (m_stSkinMeshList[nIndex].pMesh == nullptr)
			return nIndex;
	}

	return -1;
}
