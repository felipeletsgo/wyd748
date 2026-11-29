#include "pch.h"
#include "TMUtil.h"
#include "PacketSendBoundary.h"
#include "AttackFrameContract.h"
#include "TMGlobal.h"
#include "TMCamera.h"
#include <climits>

TMVector3 ComputeNormalVector(TMVector3 v1, TMVector3 v2, TMVector3 v3)
{
    TMVector3 vec1 = v2 - v1;
    TMVector3 vec2 = v3 - v1;
    TMVector3 vResult = TMVector3Cross(&vec1, &vec2);

    float value = vResult.Length();

    vResult = vResult / value;
    return vResult;
}

TMVector3 TMVector3Cross(const TMVector3* pV1, const TMVector3* pV2)
{
    TMVector3 v{};
    v.x = (float)(pV1->y * pV2->z) - (float)(pV1->z * pV2->y);
    v.y = (float)(pV1->z * pV2->x) - (float)(pV1->x * pV2->z);
    v.z = (float)(pV1->x * pV2->y) - (float)(pV1->y * pV2->x);
    
    return v;
}

namespace
{
bool SubmitClientPacket(char* message, int size, unsigned int actionInterval, bool queueOnly)
{
    if (!g_pSocketManager || !message || size < static_cast<int>(sizeof(MSG_STANDARD)))
        return false;

    const auto opcode = reinterpret_cast<const MSG_STANDARD*>(message)->Type;
    if (IsAttackOpcode(opcode) && !IsClientToServerAttackPacketSize(opcode, static_cast<std::size_t>(size)))
        return false;

    if (!client_send_cadence::Allows(CurrentTime, LastSendTime,
        opcode == MSG_Action_Opcode, g_usLastPacketType == MSG_Action_Opcode,
        IsAttackOpcode(opcode), IsAttackOpcode(g_usLastPacketType), actionInterval))
        return false;

    const int accepted = queueOnly ? g_pSocketManager->AddMessage(message, size)
        : g_pSocketManager->SendOneMessage(message, size);
    if (!accepted)
        return false;

    g_usLastPacketType = opcode;
    return true;
}
}

bool SendOneMessage(char* Msg, int Size, unsigned int actionInterval)
{
    return SubmitClientPacket(Msg, Size, actionInterval, false);
}

bool QueueClientPacket(char* message, int size)
{
    return SubmitClientPacket(message, size, client_send_cadence::LegacyActionInterval, true);
}

void SendPacket(const MutablePacketView& packet)
{
    // Reject before the limiter reads Type or converts size to int.
    // Transitional facade: AddMessage edits Size/KeyWord/CheckSum/Tick in the
    // original buffer. Senders must provide writable storage.
    SendValidatedPacket(packet, sizeof(MSG_STANDARD), [](char* data, int size) {
        return SendOneMessage(data, size);
    });
}

void GetSoundAndPlay(int soundId, int priority, int flag)
{
    auto pSoundManager = g_pSoundManager;
    if (pSoundManager)
    {
        auto pSoundData = pSoundManager->GetSoundData(soundId);
        if (pSoundData)
            pSoundData->Play(priority, flag);
    }
}

void GetSoundAndPlayIfNot(int soundId, int priority, int flag)
{
    auto pSoundManager = g_pSoundManager;
    if (pSoundManager)
    {
        auto pSoundData = pSoundManager->GetSoundData(soundId);
        if (pSoundData && !pSoundData->IsSoundPlaying())
            pSoundData->Play(priority, flag);
    }
}

int BASE_IsInView(TMVector3 vec, float fRadius)
{
    if (g_pObjectManager->m_pCamera->m_fVerticalAngle >= -0.39269909f)
        return 1;

    bool bVisible = false;
    WydVECTOR3 vTemp{};
    WydVECTOR3 vPosTransformed{};
    WydVECTOR3 vecPos[9]{};

    for (int i = 0; i < 9; ++i)
    {
        vecPos[i].x = vec.x;
        vecPos[i].y = vec.y;
        vecPos[i].z = vec.z;
    }

    vecPos[1].x = vecPos[1].x - fRadius;
    vecPos[2].x = vecPos[2].x + fRadius;
    vecPos[3].z = vecPos[3].z - fRadius;
    vecPos[4].z = vecPos[4].z + fRadius;
    vecPos[5].x = vecPos[5].x - fRadius;
    vecPos[5].z = vecPos[5].z - fRadius;
    vecPos[6].x = vecPos[6].x - fRadius;
    vecPos[6].z = vecPos[6].z + fRadius;
    vecPos[7].x = vecPos[7].x + fRadius;
    vecPos[7].z = vecPos[7].z - fRadius;
    vecPos[8].x = vecPos[8].x + fRadius;
    vecPos[8].z = vecPos[8].z + fRadius;

    for (int i = 0; i < 9; ++i)
    {
        WydVec3TransformCoord(&vTemp, &vecPos[i], &g_pDevice->m_matView);
        WydVec3TransformCoord(&vPosTransformed, &vTemp, &g_pDevice->m_matProj);

        if (vPosTransformed.z >= -0.0099999998f && vPosTransformed.z < 1.0f)
        {
            int vPosInX = (int)(((vPosTransformed.x + 1.0f) * (float)(g_pDevice->m_dwScreenWidth - g_pDevice->m_nWidthShift)) / 2.0f);
            int vPosInY = (int)(((-vPosTransformed.y + 1.0f) * (float)(g_pDevice->m_dwScreenHeight - g_pDevice->m_nHeightShift)) / 2.0f);
            if (vPosInX > -30 && vPosInX < (signed int)(g_pDevice->m_dwScreenWidth - g_pDevice->m_nWidthShift + 30) && 
                vPosInY > -30 && vPosInY < (signed int)(g_pDevice->m_dwScreenHeight - g_pDevice->m_nHeightShift + 30))
            {
                return 1;
            }
        }
    }
    return bVisible;
}
