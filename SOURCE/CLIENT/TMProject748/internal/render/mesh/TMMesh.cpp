#include "pch.h"
#include "AssetFileOpen.h"
#include "TMMesh.h"
#include "TMGlobal.h"
#include "TMLog.h"
#include <cfloat>
#include <algorithm>
#include <memory>
#include <vector>
#include "../d3d11/FrameRenderer11.h"
#include "SkinMeshLoad.h"

TMMesh::TMMesh()
{
	m_bDummy = 0;
	m_bFirst = 1;
	m_sizeVertex = 0;
	m_dwFVF = 0;
	m_dwAttCount = 0;
	m_nMeshType = 0;
	m_dwLastUsedTime = 0;
	// SetTexture reads the retention time; meshes built outside GetCommonMesh
	// (for example TMSea) never receive one.
	m_dwShowTime = 0;

	m_fScaleV = 1.0f;
	m_fScaleH = 1.0f;
	m_fRadius = 1.0f;

	// Native WYD 7.48 FUN_004baf10 initializes every maximum with FLT_MIN
	// (0x00800000) and every minimum with FLT_MAX (0x7F7FFFFF).  The recovered
	// source had lost the decimal exponents, which biased m_vecCenter and moved
	// inventory/equipment meshes away from the centre of their controls.
	m_fMaxX = FLT_MIN;
	m_fMinX = FLT_MAX;
	m_fMaxY = FLT_MIN;
	m_fMinY = FLT_MAX;
	m_fMaxZ = FLT_MIN;
	m_fMinZ = FLT_MAX;

	m_bEffect = 0;

	memset(m_AttRange, 0, sizeof(m_AttRange));
	memset(m_nTextureIndex, 0, sizeof(m_nTextureIndex));
	std::fill_n(textureTables, 32, Table::Caller);
}

TMMesh::~TMMesh()
{
}


WydMATRIX TMMesh::WorldTransform(float x, float y, float z, float yaw, float pitch, float roll) const
{
	return WorldTransform(x, y, z, yaw, pitch, roll, m_fScaleH, m_fScaleV);
}

WydMATRIX TMMesh::WorldTransform(float x, float y, float z, float yaw, float pitch, float roll,
	float horizontalScale, float verticalScale) const
{
	WydMATRIX mat{};
	WydMATRIX matPosition{};
	WydMATRIX matScale{};

	WydMatrixScaling(&matScale, horizontalScale, verticalScale, horizontalScale);
	WydMatrixTranslation(&matPosition, x, y, z);
	WydMatrixRotationYawPitchRoll(&mat, yaw, pitch - WydToRadian(90), roll);
	WydMatrixMultiply(&mat, &g_pDevice->m_matWorld, &mat);
	WydMatrixMultiply(&mat, &mat, &matScale);
	WydMatrixMultiply(&mat, &mat, &matPosition);
	return mat;
}


int TMMesh::RenderForUI(int nX, int nY, float fAngle, float fScale, DWORD dwColor, int nMultiTex,
	int nTexOffset, short sLegend, DWORD ankhTint)
{
	if (!g_pDevice->m_viewport.Width || !g_pDevice->m_viewport.Height)
		return 0;

	// WYD 7.48 Ghidra FUN_004BBCB5 uses 6.68 for the regular viewport and
	// 6.26 only below the 1.26 aspect threshold. These camera constants keep
	// legacy 3D inventory meshes centered in the native FieldScene2 cells.
	float fWidthRatio = 6.68f;
	if (((float)g_pDevice->m_viewport.Width / (float)g_pDevice->m_viewport.Height) < 1.26f)
		fWidthRatio = 6.26f;

	float fX = (float)nX / (float)((float)g_pDevice->m_viewport.Width / fWidthRatio);
	float fY = (float)nY / (float)((float)g_pDevice->m_viewport.Height / 4.96f) - 2.48f;

	fX = fX - (float)(fWidthRatio / 2.0f);
	float fYaw = atan2f(fX, 50.0f);
	float fPitch = atan2f(fY, 50.0f);

	WydMATRIX matScale;
	WydMATRIX matPosition;
	WydMATRIX mat;

	WydMatrixScaling(&matScale, 0.51999998f * fScale, 0.51999998f * fScale, 0.51999998f * fScale);
	WydMatrixTranslation(&matPosition,
		-fX - ((m_vecCenter.x * 0.51999998f) * fScale),
		-fY - ((m_vecCenter.z * 0.51999998f) * fScale),
		-(m_vecCenter.y * 0.51999998f) * fScale);

	WydMatrixRotationYawPitchRoll(&mat, fYaw + fAngle, fPitch + -1.5707964f, 0.0);
	WydMatrixMultiply(&mat, &g_pDevice->m_matWorld, &mat);
	WydMatrixMultiply(&mat, &mat, &matScale);
	WydMatrixMultiply(&mat, &mat, &matPosition);

	WydColorValue color{};
	color.r = (float)((dwColor >> 16) & 0xFF) / 256.0f;
	color.g = (float)((unsigned short)dwColor >> 8) / 256.0f;
	color.b = (float)((unsigned char)dwColor) / 256.0f;

	WydMaterial materials{};
	materials.Emissive.r = (color.r * 0.30000001f) + 0.1f;
	materials.Emissive.g = (color.r * 0.30000001f) + 0.1f;
	materials.Emissive.b = (color.r * 0.30000001f) + 0.1f;
	materials.Diffuse.r = color.r;
	materials.Diffuse.g = color.g;
	materials.Diffuse.b = (float)((unsigned char)dwColor) / 256.0f;
	materials.Diffuse.a = color.a;
	materials.Specular.r = color.r;
	materials.Specular.g = color.g;
	materials.Specular.b = (float)((unsigned char)dwColor) / 256.0f;
	materials.Specular.a = color.a;
	materials.Power = 0;

	if (auto* renderer = g_pDevice->NativeFrame())
		renderer->DrawInventory(*this, mat, materials, nMultiTex, nTexOffset, sLegend, ankhTint, *g_pDevice);
	return 1;
}


int TMMesh::TextureRow(unsigned subset, int offset) const
{
	const int row = m_nTextureIndex[subset];
	const int limit = UsesEffect(subset) ? MAX_EFFECT_TEXTURE : MAX_MODEL_TEXTURE;
	if (row < 0 || row >= limit || offset < -row || offset >= limit - row)
		return -1;
	return row + offset;
}

char TMMesh::TextureAlpha(const TextureManager& textures, unsigned subset) const
{
	const int row = TextureRow(subset);
	if (row < 0) return 'N';
	return UsesEffect(subset) ? textures.m_stEffectTextureList[row].cAlpha
		: textures.m_stModelTextureList[row].cAlpha;
}

void TMMesh::ResetToEmpty()
{
	vertices_.clear();
	indices_.clear();
	geometry_.Reset();
	effectUvOffset_ = {};
	skinInfluences_ = skinPalette_ = 0;
	m_dwFVF = 0;
	m_sizeVertex = 0;
	m_dwAttCount = 0;
	memset(m_AttRange, 0, sizeof(m_AttRange));
	memset(m_nTextureIndex, 0, sizeof(m_nTextureIndex));
	std::fill_n(textureTables, 32, Table::Caller);
}


void TMMesh::SetSkinData(std::vector<float> vertices, std::vector<std::uint16_t> indices,
	unsigned influences, unsigned palette)
{
	vertices_ = std::move(vertices);
	indices_ = std::move(indices);
	skinInfluences_ = influences;
	skinPalette_ = palette;
}

void TMMesh::ScrollEffectUv(float u, float v)
{
	if (m_dwFVF == msa_load::ColorFvf)
	{
		effectUvOffset_.x += u;
		effectUvOffset_.y += v;
	}
}

const textured_draw11::Geometry* TMMesh::NativeGeometry(FrameRenderer11& renderer)
{
	if (const auto* geometry = geometry_.Get())
		return geometry;
	if (vertices_.empty() || indices_.empty())
		return nullptr;

	const bool hasColor = m_dwFVF == msa_load::ColorFvf && m_sizeVertex == sizeof(RDLVERTEX);
	const bool hasUV = m_dwFVF == msa_load::UvAnimatedFvf && m_sizeVertex == sizeof(RDVERTEX2);
	const bool hasNormal = hasUV ||
		(m_dwFVF == msa_load::NormalUvFvf && m_sizeVertex == 8 * sizeof(float));
	if (!skinInfluences_ && !hasColor && !hasNormal)
		return nullptr;
	const size_t stride = m_sizeVertex / sizeof(float);
	std::vector<textured_draw11::Vertex> vertices(vertices_.size() / stride);
	for (size_t i = 0; i < vertices.size(); ++i) {
		const float* source = vertices_.data() + i * stride;
		auto& vertex = vertices[i];
		if (skinInfluences_) {
			skin_mesh_load::Vertex decoded;
			if (!skin_mesh_load::DecodeVertex(source, skinInfluences_, skinPalette_, decoded))
				return nullptr;
			vertex.position = DirectX::XMFLOAT3(decoded.position);
			vertex.normal = DirectX::XMFLOAT3(decoded.normal);
			vertex.uv = DirectX::XMFLOAT2(decoded.uv);
			vertex.weights = DirectX::XMFLOAT4(decoded.weights);
			vertex.bones = decoded.bones;
			continue;
		}
		vertex.position = {source[0], source[1], source[2]};
		if (hasNormal) {
			vertex.normal = {source[3], source[4], source[5]};
			vertex.uv = {source[6], source[7]};
			if (hasUV) vertex.overlayUv = {source[8], source[9]};
		}
		else {
			memcpy(&vertex.color, source + 3, sizeof(vertex.color));
			vertex.uv = {source[4], source[5]};
		}
	}
	auto geometry = std::make_unique<textured_draw11::Geometry>();
	if (FAILED(geometry->Create(renderer.Device(), vertices.data(), static_cast<UINT>(vertices.size()),
		indices_.data(), static_cast<UINT>(indices_.size()))))
		return nullptr;
	geometry_.Store(renderer.CachedResources(), std::move(geometry));
	return geometry_.Get();
}

namespace {
// Resolves one texture stem through the effect or model table.
int FindMeshTexture(bool effect, const char* stem, char (&path)[64])
{
	sprintf_s(path, effect ? EffectTexture_FileFormat_Path : MeshTexture_FileFormat_Path, stem);
	return effect ? g_pTextureManager->GetEffectTextureIndex(path)
		: g_pTextureManager->GetModelTextureIndex(path);
}
}

int TMMesh::LoadMsa(const char* szFileName)
{
	static_assert(sizeof(RDVERTEX2) == msa_load::UvAnimatedStride, "UV animation vertex layout");
	static_assert(sizeof(m_AttRange) / sizeof(m_AttRange[0]) == msa_load::MaxAttributes, "attribute capacity");

	if (!szFileName || !szFileName[0])
		return 0;

	FILE* handle = asset_file::OpenFile("msa", szFileName);
	if (!handle)
	{
		LOG_WRITELOG("ReadingError : %s\n", szFileName);
		return 0;
	}
	std::unique_ptr<FILE, decltype(&fclose)> input(handle, &fclose);
	const auto fail = [&](const char* reason) {
		LOG_WRITELOG("Invalid mesh %s: %s\r\n", szFileName, reason);
		ResetToEmpty();
		return 0;
	};

	if (_fseeki64(handle, 0, SEEK_END) != 0)
		return fail("size");
	const __int64 fileBytes = _ftelli64(handle);
	if (fileBytes < 0 || _fseeki64(handle, 0, SEEK_SET) != 0)
		return fail("size");
	const auto remaining = [&]() -> std::uint64_t {
		const __int64 position = _ftelli64(handle);
		return position < 0 || position > fileBytes ? 0 : static_cast<std::uint64_t>(fileBytes - position);
	};

	std::uint32_t header[3]{};
	if (fread(header, sizeof(header), 1, handle) != 1)
		return fail("header");
	if (!msa_load::ValidHeader(header[0], header[1], header[2]))
		return fail("header limits");
	m_dwFVF = header[0];
	m_sizeVertex = header[1];
	m_dwAttCount = header[2];
	if (fread(m_AttRange, sizeof(msa_load::Range), m_dwAttCount, handle) != m_dwAttCount)
		return fail("attribute ranges");

	// MeshList names are "<folder>\\<file>.msa"; the folder selects the table.
	const size_t len = strlen(szFileName);
	char szPathName[24] = { 0, };
	size_t nSeparator = 0;
	for (; nSeparator < len && szFileName[nSeparator] != '\\'; ++nSeparator)
	{
		if (nSeparator + 1 >= sizeof(szPathName))
			return fail("folder name");
		szPathName[nSeparator] = szFileName[nSeparator];
	}
	const char* fileName = szFileName + nSeparator;
	while (*fileName == '\\')
		++fileName;
	if (!*fileName)
		return fail("file name");

	char szTmpFileName[24] = { 0, };
	if (strncpy_s(szTmpFileName, fileName, _TRUNCATE) != 0)
		return fail("file name length");
	const bool bEffectFolder = !_stricmp(szPathName, "effect");

	char szTextureName[24] = { 0, };
	char szTemp[24] = { 0, };
	char szTex[64] = { 0, };

	for (size_t i = 0; i < m_dwAttCount; ++i)
	{
		memset(szTemp, 0, sizeof(szTemp));
		if (fread(szTemp, msa_load::TextureFieldBytes, 1, handle) != 1)
			return fail("texture name");

		if (szTmpFileName[0] != 'a' || szTmpFileName[1] != 'a')
		{
			const char* name = msa_load::TextureBasename(szTemp, msa_load::TextureFieldBytes);
			if (!msa_load::CopyStem(szTextureName, sizeof(szTextureName), name, sizeof(szTemp) - (name - szTemp)))
				return fail("texture name length");
		}
		else if (!msa_load::CopyStem(szTextureName, sizeof(szTextureName), szTmpFileName, sizeof(szTmpFileName)))
			return fail("texture name length");

		// Prefer the declared name in either table over a file-name fallback.
		const auto resolve = [&](bool effect) {
			const int row = FindMeshTexture(effect, szTextureName, szTex);
			if (row < 0) return false;
			textureTables[i] = effect ? Table::Effect : Table::Model;
			m_nTextureIndex[i] = row;
			return true;
		};
		// A Photoshop source name can match an unrelated effect (shield.psd).
		const char* extension = strrchr(szTemp, '.');
		const bool sourceArt = extension && !_stricmp(extension, ".psd");
		if (resolve(bEffectFolder) || (!sourceArt && resolve(!bEffectFolder)))
			continue;
		if (!msa_load::CopyStem(szTextureName, sizeof(szTextureName), szTmpFileName, sizeof(szTmpFileName)))
			return fail("texture name length");
		if (resolve(bEffectFolder))
			continue;
		if (strcmp(szTemp, "NoTextur") != 0)
			return fail("unresolved texture");
		m_nTextureIndex[i] = -1;
		textureTables[i] = Table::Model;
	}

	std::uint32_t indexBytes = 0;
	if (fread(&indexBytes, sizeof(indexBytes), 1, handle) != 1 ||
		!msa_load::ValidIndexBytes(indexBytes, remaining()))
		return fail("index buffer size");
	std::vector<std::uint16_t> indices(indexBytes / sizeof(std::uint16_t));
	if (fread(indices.data(), indexBytes, 1, handle) != 1)
		return fail("index data");

	std::uint32_t vertexBytes = 0;
	msa_load::VertexPlan plan;
	if (fread(&vertexBytes, sizeof(vertexBytes), 1, handle) != 1 ||
		!msa_load::PlanVertices(m_dwFVF, m_sizeVertex, vertexBytes, remaining(), plan))
		return fail("vertex buffer size");
	if (!msa_load::RangesFit(m_AttRange, m_dwAttCount,
		plan.vertices, indexBytes / sizeof(std::uint16_t)))
		return fail("attribute range");

	const int nNumVertex = static_cast<int>(plan.vertices);
	const unsigned int storedStride = m_sizeVertex;
	m_dwFVF = msa_load::LoadedFvf(m_dwFVF);
	std::vector<float> vertices((static_cast<size_t>(plan.bufferBytes) + 3) / sizeof(float));
	float* pVertex = vertices.data();

	bool verticesRead = true;
	if (!plan.addUv)
	{
		verticesRead = fread(pVertex, plan.readBytes, 1u, handle) == 1;
	}
	else
	{
		char* pVertexB = (char*)pVertex;
		for (int i = 0; i < nNumVertex && verticesRead; ++i)
			verticesRead = fread(&pVertexB[i * (storedStride + msa_load::AddedUvBytes)], storedStride, 1u, handle) == 1;
		m_sizeVertex = plan.loadedStride;
	}
	if (!verticesRead)
		return fail("vertex data");

	const auto stride = plan.loadedStride / sizeof(float);
	msa_load::Bounds bounds;
	const auto geometryError = msa_load::CalculateBounds(pVertex, stride, plan.vertices, indices, bounds);
	if (geometryError != msa_load::GeometryError::None)
		return fail(geometryError == msa_load::GeometryError::Index ? "vertex index" : "referenced vertex position");

	m_fMinX = bounds.minimum[0];
	m_fMaxX = bounds.maximum[0];
	m_fMinY = bounds.minimum[1];
	m_fMaxY = bounds.maximum[1];
	m_fMinZ = bounds.minimum[2];
	m_fMaxZ = bounds.maximum[2];
	if (m_dwFVF == msa_load::UvAnimatedFvf)
	{
		for (int i = 0; i < nNumVertex; ++i)
		{
			auto* vertex = pVertex + i * stride;
			vertex[8] = vertex[6];
			vertex[9] = vertex[7];
		}
	}

	if (fabsf(m_fMaxX) > m_fRadius)
		m_fRadius = fabsf(m_fMaxX);
	if (fabsf(m_fMinX) > m_fRadius)
		m_fRadius = fabsf(m_fMinX);

	if (fabsf(m_fMaxY) > m_fRadius)
		m_fRadius = fabsf(m_fMaxY);
	if (fabsf(m_fMinY) > m_fRadius)
		m_fRadius = fabsf(m_fMinY);

	if (fabsf(m_fMaxZ) > m_fRadius)
		m_fRadius = fabsf(m_fMaxZ);
	if (fabsf(m_fMinZ) > m_fRadius)
		m_fRadius = fabsf(m_fMinZ);

	m_vecCenter = TMVector3((float)(m_fMaxX + m_fMinX) * 0.5f,
		(float)(m_fMaxY + m_fMinY) * 0.5f,
		(float)(m_fMaxZ + m_fMinZ) * 0.5f);

	vertices_ = std::move(vertices);
	indices_ = std::move(indices);

	return 1;
}
