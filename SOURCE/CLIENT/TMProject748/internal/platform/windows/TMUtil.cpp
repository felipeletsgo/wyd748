#include "pch.h"
#include "TMUtil.h"
#include "PacketSendBoundary.h"
#include "AttackFrameContract.h"
#include "TMGlobal.h"
#include "TMCamera.h"
#include <climits>
#include <cmath>

TMVector3 ComputeNormalVector(TMVector3 v1, TMVector3 v2, TMVector3 v3)
{
    TMVector3 vec1 = v2 - v1;
    TMVector3 vec2 = v3 - v1;
    TMVector3 vResult = TMVector3Cross(&vec1, &vec2);

    const float length = vResult.Length();
    if (length <= 0.0f || !std::isfinite(length))
        return {0.0f, 1.0f, 0.0f};
    return vResult / length;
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

bool SendPacket(const MutablePacketView& packet)
{
    // Reject before the limiter reads Type or converts size to int.
    // Transitional facade: AddMessage edits Size/KeyWord/CheckSum/Tick in the
    // original buffer. Senders must provide writable storage.
    return SendValidatedPacket(packet, sizeof(MSG_STANDARD), [](char* data, int size) {
        return SendOneMessage(data, size);
    }) != 0;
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
