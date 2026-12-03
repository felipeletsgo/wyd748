#pragma once

#include <windows.h>
#include <cstddef>
#include <cstdint>
#include <type_traits>

// Renderer-owned data types keep the asset and animation layouts stable.
// DirectXMath supplies the implementation without a legacy API dependency.
struct WydColorValue {
    float r, g, b, a;
    constexpr WydColorValue() : r(0), g(0), b(0), a(0) {}
    constexpr WydColorValue(float r, float g, float b, float a) : r(r), g(g), b(b), a(a) {}
};

using WydPackedColor = std::uint32_t;

// Local render-state and mesh-layout identifiers retain their original values.
enum D3DRENDERSTATETYPE : unsigned {
    D3DRS_ZENABLE = 7,
    D3DRS_SHADEMODE = 9,
    D3DRS_ZWRITEENABLE = 14,
    D3DRS_ALPHATESTENABLE = 15,
    D3DRS_SRCBLEND = 19,
    D3DRS_DESTBLEND = 20,
    D3DRS_CULLMODE = 22,
    D3DRS_ZFUNC = 23,
    D3DRS_ALPHAREF = 24,
    D3DRS_ALPHAFUNC = 25,
    D3DRS_DITHERENABLE = 26,
    D3DRS_ALPHABLENDENABLE = 27,
    D3DRS_FOGENABLE = 28,
    D3DRS_SPECULARENABLE = 29,
    D3DRS_FOGCOLOR = 34,
    D3DRS_FOGSTART = 36,
    D3DRS_FOGEND = 37,
    D3DRS_RANGEFOGENABLE = 48,
    D3DRS_LIGHTING = 137,
    D3DRS_AMBIENT = 139,
    D3DRS_FOGVERTEXMODE = 140,
    D3DRS_COLORVERTEX = 141,
    D3DRS_NORMALIZENORMALS = 143,
    D3DRS_DIFFUSEMATERIALSOURCE = 145,
    D3DRS_SPECULARMATERIALSOURCE = 146,
    D3DRS_ANTIALIASEDLINEENABLE = 176,
    D3DRS_MULTISAMPLEANTIALIAS = 161,
    D3DRS_STENCILENABLE = 52,
    D3DRS_FILLMODE = 8,
    D3DRS_CLIPPING = 136,
    D3DRS_VERTEXBLEND = 151,
    D3DRS_INDEXEDVERTEXBLENDENABLE = 167
};

enum D3DBLEND : unsigned {
    D3DBLEND_ZERO = 1,
    D3DBLEND_ONE = 2,
    D3DBLEND_SRCCOLOR = 3,
    D3DBLEND_DESTCOLOR = 9,
    D3DBLEND_INVSRCCOLOR = 4,
    D3DBLEND_INVSRCALPHA = 6,
    D3DBLEND_SRCALPHA = 5
};

enum D3DCMPFUNC : unsigned { D3DCMP_GREATEREQUAL = 7, D3DCMP_ALWAYS = 8 };
enum D3DCULL : unsigned { D3DCULL_NONE = 1, D3DCULL_CW = 2, D3DCULL_CCW = 3 };
constexpr unsigned D3DZB_FALSE = 0;
constexpr unsigned D3DFVF_XYZ = 0x002;
constexpr unsigned D3DFVF_NORMAL = 0x010;
constexpr unsigned D3DFVF_TEX1 = 0x100;
enum D3DMATERIALCOLORSOURCE : unsigned { D3DMCS_MATERIAL = 0, D3DMCS_COLOR1 = 1 };
enum D3DLIGHTTYPE : unsigned { D3DLIGHT_POINT = 1, D3DLIGHT_DIRECTIONAL = 3 };
enum D3DTEXTURESTAGESTATETYPE : unsigned { D3DTSS_ALPHAOP = 4 };
enum D3DTEXTUREOP : unsigned { D3DTOP_SELECTARG1 = 2 };

struct WydViewport {
    std::uint32_t X = 0;
    std::uint32_t Y = 0;
    std::uint32_t Width = 0;
    std::uint32_t Height = 0;
    float MinZ = 0.0f;
    float MaxZ = 1.0f;
};

struct WydVECTOR2 {
    float x, y;
    WydVECTOR2() = default;
    constexpr WydVECTOR2(float x, float y) : x(x), y(y) {}
};

struct WydVECTOR3 {
    float x, y, z;
    WydVECTOR3() = default;
    constexpr WydVECTOR3(float x, float y, float z) : x(x), y(y), z(z) {}
    WydVECTOR3& operator+=(const WydVECTOR3& rhs) { x += rhs.x; y += rhs.y; z += rhs.z; return *this; }
    WydVECTOR3& operator-=(const WydVECTOR3& rhs) { x -= rhs.x; y -= rhs.y; z -= rhs.z; return *this; }
    WydVECTOR3& operator*=(float scale) { x *= scale; y *= scale; z *= scale; return *this; }
    WydVECTOR3& operator/=(float scale) { return *this *= 1.0f / scale; }
    WydVECTOR3 operator-() const { return {-x, -y, -z}; }
    friend WydVECTOR3 operator+(WydVECTOR3 lhs, const WydVECTOR3& rhs) { return lhs += rhs; }
    friend WydVECTOR3 operator-(WydVECTOR3 lhs, const WydVECTOR3& rhs) { return lhs -= rhs; }
    friend WydVECTOR3 operator*(WydVECTOR3 value, float scale) { return value *= scale; }
    friend WydVECTOR3 operator*(float scale, WydVECTOR3 value) { return value *= scale; }
    friend WydVECTOR3 operator/(WydVECTOR3 value, float scale) { return value /= scale; }
};

struct WydVECTOR4 {
    float x, y, z, w;
    WydVECTOR4() = default;
    constexpr WydVECTOR4(float x, float y, float z, float w) : x(x), y(y), z(z), w(w) {}
};

struct WydQUATERNION {
    float x, y, z, w;
    WydQUATERNION() = default;
    constexpr WydQUATERNION(float x, float y, float z, float w) : x(x), y(y), z(z), w(w) {}
};

struct WydCOLOR {
    float r, g, b, a;
    WydCOLOR() = default;
    constexpr WydCOLOR(float r, float g, float b, float a) : r(r), g(g), b(b), a(a) {}
    constexpr WydCOLOR(const WydColorValue& color) : WydCOLOR(color.r, color.g, color.b, color.a) {}
    WydCOLOR(WydPackedColor color);
    WydCOLOR& operator+=(const WydCOLOR& rhs) { r += rhs.r; g += rhs.g; b += rhs.b; a += rhs.a; return *this; }
    operator WydColorValue() const { return {r, g, b, a}; }
    operator WydPackedColor() const;
};

#pragma warning(push)
#pragma warning(disable: 4201)
struct WydMATRIX {
    union {
        struct {
            float _11, _12, _13, _14;
            float _21, _22, _23, _24;
            float _31, _32, _33, _34;
            float _41, _42, _43, _44;
        };
        float m[4][4];
    };
    WydMATRIX() = default;
    operator float*() { return &_11; }
    operator const float*() const { return &_11; }
    float& operator()(unsigned row, unsigned column) { return m[row][column]; }
    float operator()(unsigned row, unsigned column) const { return m[row][column]; }
    WydMATRIX& operator*=(const WydMATRIX& rhs);
    friend WydMATRIX operator*(WydMATRIX lhs, const WydMATRIX& rhs) { return lhs *= rhs; }
};
#pragma warning(pop)

struct WydMaterial {
    WydColorValue Diffuse{}, Ambient{}, Specular{}, Emissive{};
    float Power = 0.0f;
};

struct WydLight {
    std::uint32_t Type = 0;
    WydColorValue Diffuse{}, Specular{}, Ambient{};
    WydVECTOR3 Position{}, Direction{};
    float Range = 0.0f;
    float Falloff = 0.0f;
    float Attenuation0 = 0.0f;
    float Attenuation1 = 0.0f;
    float Attenuation2 = 0.0f;
    float Theta = 0.0f;
    float Phi = 0.0f;
};

struct alignas(16) WydMATRIXA16 : WydMATRIX {};
using LPWydMATRIX = WydMATRIX*;
using LPWydQUATERNION = WydQUATERNION*;

static_assert(sizeof(WydVECTOR2) == 8 && sizeof(WydVECTOR3) == 12 && sizeof(WydVECTOR4) == 16);
static_assert(sizeof(WydQUATERNION) == 16 && sizeof(WydCOLOR) == 16);
static_assert(sizeof(WydMATRIX) == 64 && alignof(WydMATRIX) == alignof(float));
static_assert(sizeof(WydMATRIXA16) == 64 && alignof(WydMATRIXA16) == 16);
static_assert(std::is_trivially_copyable_v<WydMATRIX> && std::is_trivially_copyable_v<WydQUATERNION>);

constexpr float WydToRadian(float degrees) { return degrees * (3.141592654f / 180.0f); }

WydMATRIX* WydMatrixIdentity(WydMATRIX* out);
WydMATRIX* WydMatrixInverse(WydMATRIX* out, float* determinant, const WydMATRIX* matrix);
WydMATRIX* WydMatrixLookAtLH(WydMATRIX* out, const WydVECTOR3* eye, const WydVECTOR3* target, const WydVECTOR3* up);
WydMATRIX* WydMatrixMultiply(WydMATRIX* out, const WydMATRIX* lhs, const WydMATRIX* rhs);
WydMATRIX* WydMatrixMultiplyTranspose(WydMATRIX* out, const WydMATRIX* lhs, const WydMATRIX* rhs);
WydMATRIX* WydMatrixPerspectiveFovLH(WydMATRIX* out, float fov, float aspect, float nearZ, float farZ);
WydMATRIX* WydMatrixRotationAxis(WydMATRIX* out, const WydVECTOR3* axis, float angle);
WydMATRIX* WydMatrixRotationQuaternion(WydMATRIX* out, const WydQUATERNION* rotation);
WydMATRIX* WydMatrixRotationX(WydMATRIX* out, float angle);
WydMATRIX* WydMatrixRotationY(WydMATRIX* out, float angle);
WydMATRIX* WydMatrixRotationZ(WydMATRIX* out, float angle);
WydMATRIX* WydMatrixRotationYawPitchRoll(WydMATRIX* out, float yaw, float pitch, float roll);
WydMATRIX* WydMatrixScaling(WydMATRIX* out, float x, float y, float z);
WydMATRIX* WydMatrixTranslation(WydMATRIX* out, float x, float y, float z);
WydMATRIX* WydMatrixTranspose(WydMATRIX* out, const WydMATRIX* matrix);
WydQUATERNION* WydQuaternionIdentity(WydQUATERNION* out);
WydQUATERNION* WydQuaternionRotationMatrix(WydQUATERNION* out, const WydMATRIX* matrix);
WydQUATERNION* WydQuaternionSlerp(WydQUATERNION* out, const WydQUATERNION* from, const WydQUATERNION* to, float amount);
WydVECTOR3* WydVec3Cross(WydVECTOR3* out, const WydVECTOR3* lhs, const WydVECTOR3* rhs);
float WydVec3Dot(const WydVECTOR3* lhs, const WydVECTOR3* rhs);
float WydVec3Length(const WydVECTOR3* vector);
WydVECTOR3* WydVec3Lerp(WydVECTOR3* out, const WydVECTOR3* from, const WydVECTOR3* to, float amount);
WydVECTOR3* WydVec3Normalize(WydVECTOR3* out, const WydVECTOR3* vector);
WydVECTOR3* WydVec3Project(WydVECTOR3* out, const WydVECTOR3* vector, const WydViewport* viewport,
    const WydMATRIX* projection, const WydMATRIX* view, const WydMATRIX* world);
WydVECTOR4* WydVec3Transform(WydVECTOR4* out, const WydVECTOR3* vector, const WydMATRIX* matrix);
WydVECTOR3* WydVec3TransformCoord(WydVECTOR3* out, const WydVECTOR3* vector, const WydMATRIX* matrix);
WydCOLOR* WydColorLerp(WydCOLOR* out, const WydCOLOR* from, const WydCOLOR* to, float amount);
WydCOLOR* WydColorModulate(WydCOLOR* out, const WydCOLOR* lhs, const WydCOLOR* rhs);
BOOL WydIntersectTri(const WydVECTOR3* a, const WydVECTOR3* b, const WydVECTOR3* c,
    const WydVECTOR3* origin, const WydVECTOR3* direction, float* u, float* v, float* distance);
