#include "pch.h"
#include "TMBike.h"
#include "TMGlobal.h"
#include "TMCamera.h"
#include "TMUtil.h"
#include "TMObject.h"
#include "TMMesh.h"
#include "../../render/d3d11/FrameRenderer11.h"

TMBike::TMBike()
	: TMObject()
{
}

TMBike::~TMBike()
{
}

void TMBike::InitPosition(float fX, float fY, float fZ)
{
	m_vecStartPosition.x = fX;
	m_vecStartPosition.y = fZ;
	TMObject::InitPosition(fX, fY, fZ);
}

int TMBike::FrameMove(unsigned int dwServerTime)
{
    if (m_dwKey != -1 && m_dwKey != TreeNode::m_VisualKey1 && m_dwKey != TreeNode::m_VisualKey2 &&
        m_dwKey != TreeNode::m_VisualKey3 && m_dwKey != TreeNode::m_VisualKey4)
    {
        m_soundActive = false;
        return 0;
    }

    dwServerTime = g_pTimerManager->GetServerTime();
    const float phase = sinf(static_cast<float>(dwServerTime % 20000) * WydToRadian(180) / 10000.0f);
    const bool alongY = (m_fAngle > -0.01f && m_fAngle < 0.01f) ||
        (m_fAngle > 3.13f && m_fAngle < 3.15f) || (m_fAngle > 6.27f && m_fAngle < 6.29f);
    m_vecPosition = m_vecStartPosition;
    if (alongY)
        m_vecPosition.y += 3.0f * phase;
    else
        m_vecPosition.x += 3.0f * phase;

    bool audible = false;
    auto* camera = g_pObjectManager->m_pCamera;
    auto* focus = camera ? camera->GetFocusedObject() : nullptr;
    if (phase < 0.1f && focus && !g_bHideBackground && !m_bNullObj &&
        focus->m_vecPosition.DistanceFrom(m_vecPosition) < 4.0f)
    {
        auto* mesh = g_pMeshManager->GetCommonMeshData(m_dwObjType, 0, 3_min);
        audible = mesh && FrameRenderer11::IsStaticObjectInView(*mesh,
            m_vecPosition.x, m_fHeight, m_vecPosition.y, m_fAngle, *g_pDevice);
    }
    if (audible && !m_soundActive)
        GetSoundAndPlay(9, 0, 0);
    m_soundActive = audible;
    return 1;
}
