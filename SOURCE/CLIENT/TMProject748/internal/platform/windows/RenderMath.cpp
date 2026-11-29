#include <windows.h>
#include "RenderMath.h"

#include <DirectXMath.h>
#include <algorithm>
#include <cmath>
#include <cstring>

using namespace DirectX;

namespace {
XMMATRIX Load(const WydMATRIX& value)
{
    XMFLOAT4X4 matrix;
    std::memcpy(&matrix, &value, sizeof(matrix));
    return XMLoadFloat4x4(&matrix);
}

XMVECTOR Load(const WydVECTOR3& value) { return XMVectorSet(value.x, value.y, value.z, 0); }
XMVECTOR Load(const WydQUATERNION& value) { return XMVectorSet(value.x, value.y, value.z, value.w); }
XMVECTOR Load(const WydCOLOR& value) { return XMVectorSet(value.r, value.g, value.b, value.a); }

WydMATRIX* Store(WydMATRIX* out, FXMMATRIX value)
{
    XMFLOAT4X4 matrix;
    XMStoreFloat4x4(&matrix, value);
    std::memcpy(out, &matrix, sizeof(matrix));
    return out;
}

WydVECTOR3* Store(WydVECTOR3* out, FXMVECTOR value)
{
    XMFLOAT3 vector;
    XMStoreFloat3(&vector, value);
    *out = {vector.x, vector.y, vector.z};
    return out;
}

template<class T>
T* Store(T* out, FXMVECTOR value)
{
    XMFLOAT4 vector;
    XMStoreFloat4(&vector, value);
    *out = T(vector.x, vector.y, vector.z, vector.w);
    return out;
}
}

WydCOLOR::WydCOLOR(WydPackedColor color)
    : WydCOLOR(((color >> 16) & 255) * (1.0f / 255), ((color >> 8) & 255) * (1.0f / 255),
        (color & 255) * (1.0f / 255), (color >> 24) * (1.0f / 255))
{
}

WydCOLOR::operator WydPackedColor() const
{
    const auto channel = [](float value) { return static_cast<DWORD>(std::clamp(value, 0.0f, 1.0f) * 255.0f + 0.5f); };
    return (channel(a) << 24) | (channel(r) << 16) | (channel(g) << 8) | channel(b);
}

WydMATRIX& WydMATRIX::operator*=(const WydMATRIX& rhs) { return *WydMatrixMultiply(this, this, &rhs); }
WydMATRIX* WydMatrixIdentity(WydMATRIX* out) { return Store(out, XMMatrixIdentity()); }

WydMATRIX* WydMatrixInverse(WydMATRIX* out, float* determinant, const WydMATRIX* matrix)
{
    XMVECTOR det;
    const XMMATRIX inverse = XMMatrixInverse(&det, Load(*matrix));
    const float value = XMVectorGetX(det);
    if (value == 0.0f) return nullptr;
    if (determinant) *determinant = value;
    return Store(out, inverse);
}

WydMATRIX* WydMatrixLookAtLH(WydMATRIX* out, const WydVECTOR3* eye, const WydVECTOR3* target, const WydVECTOR3* up)
{
    return Store(out, XMMatrixLookAtLH(Load(*eye), Load(*target), Load(*up)));
}

WydMATRIX* WydMatrixMultiply(WydMATRIX* out, const WydMATRIX* lhs, const WydMATRIX* rhs)
{
    return Store(out, XMMatrixMultiply(Load(*lhs), Load(*rhs)));
}

WydMATRIX* WydMatrixMultiplyTranspose(WydMATRIX* out, const WydMATRIX* lhs, const WydMATRIX* rhs)
{
    return Store(out, XMMatrixMultiplyTranspose(Load(*lhs), Load(*rhs)));
}

WydMATRIX* WydMatrixPerspectiveFovLH(WydMATRIX* out, float fov, float aspect, float nearZ, float farZ)
{
    return Store(out, XMMatrixPerspectiveFovLH(fov, aspect, nearZ, farZ));
}

WydMATRIX* WydMatrixRotationAxis(WydMATRIX* out, const WydVECTOR3* axis, float angle)
{
    return Store(out, XMMatrixRotationNormal(XMVector3Normalize(Load(*axis)), angle));
}

WydMATRIX* WydMatrixRotationQuaternion(WydMATRIX* out, const WydQUATERNION* rotation)
{
    return Store(out, XMMatrixRotationQuaternion(Load(*rotation)));
}

WydMATRIX* WydMatrixRotationX(WydMATRIX* out, float angle) { return Store(out, XMMatrixRotationX(angle)); }
WydMATRIX* WydMatrixRotationY(WydMATRIX* out, float angle) { return Store(out, XMMatrixRotationY(angle)); }
WydMATRIX* WydMatrixRotationZ(WydMATRIX* out, float angle) { return Store(out, XMMatrixRotationZ(angle)); }

WydMATRIX* WydMatrixRotationYawPitchRoll(WydMATRIX* out, float yaw, float pitch, float roll)
{
    return Store(out, XMMatrixRotationRollPitchYaw(pitch, yaw, roll));
}

WydMATRIX* WydMatrixScaling(WydMATRIX* out, float x, float y, float z) { return Store(out, XMMatrixScaling(x, y, z)); }
WydMATRIX* WydMatrixTranslation(WydMATRIX* out, float x, float y, float z) { return Store(out, XMMatrixTranslation(x, y, z)); }
WydMATRIX* WydMatrixTranspose(WydMATRIX* out, const WydMATRIX* matrix) { return Store(out, XMMatrixTranspose(Load(*matrix))); }

WydQUATERNION* WydQuaternionIdentity(WydQUATERNION* out) { return Store(out, XMQuaternionIdentity()); }

WydQUATERNION* WydQuaternionRotationMatrix(WydQUATERNION* out, const WydMATRIX* matrix)
{
    // Some shipped skeleton matrices contain reflections. Preserve the
    // trace-based conversion and its magnitude for these animation tracks.
    const auto& m = *matrix;
    const float trace = m._11 + m._22 + m._33;
    if (trace > 0.0f) {
        const float root = std::sqrt(trace + 1.0f);
        const float factor = 0.5f / root;
        *out = {(m._23 - m._32) * factor, (m._31 - m._13) * factor,
            (m._12 - m._21) * factor, 0.5f * root};
    } else {
        unsigned axis = m._22 > m._11 ? 1 : 0;
        if (m._33 > m(axis, axis)) axis = 2;
        const unsigned next = (axis + 1) % 3;
        const unsigned last = (axis + 2) % 3;
        const float root = std::sqrt(1.0f + m(axis, axis) - m(next, next) - m(last, last));
        const float factor = 0.5f / root;
        float components[3];
        components[axis] = 0.5f * root;
        components[next] = (m(axis, next) + m(next, axis)) * factor;
        components[last] = (m(axis, last) + m(last, axis)) * factor;
        *out = {components[0], components[1], components[2], (m(next, last) - m(last, next)) * factor};
    }
    return out;
}

WydQUATERNION* WydQuaternionSlerp(WydQUATERNION* out, const WydQUATERNION* from, const WydQUATERNION* to, float amount)
{
    return Store(out, XMQuaternionSlerp(Load(*from), Load(*to), amount));
}

WydVECTOR3* WydVec3Cross(WydVECTOR3* out, const WydVECTOR3* lhs, const WydVECTOR3* rhs)
{
    return Store(out, XMVector3Cross(Load(*lhs), Load(*rhs)));
}

float WydVec3Dot(const WydVECTOR3* lhs, const WydVECTOR3* rhs) { return XMVectorGetX(XMVector3Dot(Load(*lhs), Load(*rhs))); }
float WydVec3Length(const WydVECTOR3* vector) { return XMVectorGetX(XMVector3Length(Load(*vector))); }

WydVECTOR3* WydVec3Lerp(WydVECTOR3* out, const WydVECTOR3* from, const WydVECTOR3* to, float amount)
{
    return Store(out, XMVectorLerp(Load(*from), Load(*to), amount));
}

WydVECTOR3* WydVec3Normalize(WydVECTOR3* out, const WydVECTOR3* vector) { return Store(out, XMVector3Normalize(Load(*vector))); }

WydVECTOR3* WydVec3Project(WydVECTOR3* out, const WydVECTOR3* vector, const WydViewport* viewport,
    const WydMATRIX* projection, const WydMATRIX* view, const WydMATRIX* world)
{
    const auto& vp = *viewport;
    return Store(out, XMVector3Project(Load(*vector), static_cast<float>(vp.X), static_cast<float>(vp.Y),
        static_cast<float>(vp.Width), static_cast<float>(vp.Height), vp.MinZ, vp.MaxZ,
        Load(*projection), Load(*view), Load(*world)));
}

WydVECTOR4* WydVec3Transform(WydVECTOR4* out, const WydVECTOR3* vector, const WydMATRIX* matrix)
{
    return Store(out, XMVector3Transform(Load(*vector), Load(*matrix)));
}

WydVECTOR3* WydVec3TransformCoord(WydVECTOR3* out, const WydVECTOR3* vector, const WydMATRIX* matrix)
{
    return Store(out, XMVector3TransformCoord(Load(*vector), Load(*matrix)));
}

WydCOLOR* WydColorLerp(WydCOLOR* out, const WydCOLOR* from, const WydCOLOR* to, float amount)
{
    return Store(out, XMVectorLerp(Load(*from), Load(*to), amount));
}

WydCOLOR* WydColorModulate(WydCOLOR* out, const WydCOLOR* lhs, const WydCOLOR* rhs)
{
    return Store(out, XMColorModulate(Load(*lhs), Load(*rhs)));
}

BOOL WydIntersectTri(const WydVECTOR3* a, const WydVECTOR3* b, const WydVECTOR3* c,
    const WydVECTOR3* origin, const WydVECTOR3* direction, float* u, float* v, float* distance)
{
    const WydVECTOR3 ab = *b - *a;
    const WydVECTOR3 ac = *c - *a;
    WydVECTOR3 perpendicular;
    WydVec3Cross(&perpendicular, direction, &ac);
    const float det = WydVec3Dot(&ab, &perpendicular);
    if (det == 0.0f) return FALSE;
    const WydVECTOR3 offset = *origin - *a;
    const float bWeight = WydVec3Dot(&offset, &perpendicular) / det;
    if (bWeight < 0.0f || bWeight > 1.0f) return FALSE;
    WydVec3Cross(&perpendicular, &offset, &ab);
    const float cWeight = WydVec3Dot(direction, &perpendicular) / det;
    if (cWeight < 0.0f || bWeight + cWeight > 1.0f) return FALSE;
    const float travel = WydVec3Dot(&ac, &perpendicular) / det;
    if (travel < 0.0f) return FALSE;
    if (u) *u = bWeight;
    if (v) *v = cWeight;
    if (distance) *distance = travel;
    return TRUE;
}
