#include "../internal/core/WYD748Assets.h"
#include "../internal/core/Basedef.h"
#include "../internal/wire/SkillAttackRequest.h"
#include "../internal/application/SkillRequestPolicy.h"

#include <cstdio>
#include <cstring>
#include <limits>

namespace
{
// Independent oracle for the four original scene request-initialization blocks.
// Use the real native packet definition, not a test-only layout or encoder.
MSG_Attack LegacyRequest(bool area, unsigned int actor, unsigned char skill,
    int x, int y, int nextX, int nextY, unsigned int target)
{
    MSG_Attack packet{};
    packet.Header.Type = MSG_Attack_Multi_Opcode;
    packet.Header.ID = static_cast<decltype(packet.Header.ID)>(actor);
    packet.AttackerID = static_cast<unsigned short>(actor);
    if (area) {
        packet.PosX = static_cast<unsigned short>(x);
        packet.PosY = static_cast<unsigned short>(y);
        packet.TargetX = static_cast<unsigned short>(x);
        packet.TargetY = static_cast<unsigned short>(y);
        if (nextX) {
            packet.PosX = static_cast<unsigned short>(nextX);
            packet.TargetX = packet.PosX;
            packet.PosY = static_cast<unsigned short>(nextY);
            packet.TargetY = packet.PosY;
        }
    } else {
        packet.PosX = static_cast<unsigned short>(nextX);
        packet.PosY = static_cast<unsigned short>(nextY);
        packet.TargetX = static_cast<unsigned short>(x);
        packet.TargetY = static_cast<unsigned short>(y);
        packet.FlagLocal = 0;
        packet.Dam[0].TargetID = static_cast<decltype(packet.Dam[0].TargetID)>(target);
    }
    packet.CurrentMp = static_cast<unsigned short>(-1);
    packet.SkillIndex = skill;
    packet.SkillParm = 0;
    packet.Motion = -1;
    return packet;
}
}

int RunSkillAttackRequestTests(int& checks)
{
    int failures = 0;
    const auto check = [&](bool passed, const char* message) {
        ++checks;
        if (!passed) {
            ++failures;
            std::fprintf(stderr, "FAIL skill attack request: %s\n", message);
        }
    };
    check(skill_attack::InForwardCone(3.13f, -3.13f), "cone crosses the angle wrap boundary");
    check(skill_attack::InForwardCone(0, 0.7f) && !skill_attack::InForwardCone(0, 1.0f),
        "area targets lie inside the forward cone");
    check(!skill_attack::InForwardCone(0, 3.14159f), "targets behind the caster are excluded");
    check(skill_attack::Facing(0.6f, 0, 0) == 0.6f, "self-centered packet preserves facing");
    check(std::fabs(skill_attack::Facing(0, 1, 0) - 3.14159265f) < 0.0001f &&
        std::fabs(skill_attack::Facing(0, -1, 0)) < 0.0001f,
        "area response faces targets on both sides of the caster");
    const unsigned int ids[]{0, 1, 999, 1000, 65535, 65536,
        (std::numeric_limits<unsigned int>::max)()};
    const int coordinates[][4]{
        {0, 0, 0, 0}, {123, 456, 0, 789}, {123, 456, 789, 0},
        {2362, 3927, 2369, 3934}, {-1, -2, -3, -4},
        {65535, 65536, 65537, 65538},
        {(std::numeric_limits<int>::min)(), (std::numeric_limits<int>::max)(), 0, -1},
        {23, 45, 65536, 65537}};
    for (const auto actor : ids)
    for (unsigned int skill = 0; skill <= 255; ++skill)
    for (const auto& coordinate : coordinates) {
        const auto index = static_cast<unsigned char>(skill);
        const auto target = ids[(skill + 3) % 7];
        const auto area = skill_attack::Area<MSG_Attack>(actor, index,
            coordinate[0], coordinate[1], coordinate[2], coordinate[3]);
        const auto expectedArea = LegacyRequest(true, actor, index,
            coordinate[0], coordinate[1], coordinate[2], coordinate[3], target);
        check(std::memcmp(&area, &expectedArea, sizeof(area)) == 0,
            "all 96 area bytes match the original, including stop sentinel and narrowing");
        const auto direct = skill_attack::Direct<MSG_Attack>(actor, index,
            coordinate[0], coordinate[1], coordinate[2], coordinate[3], target);
        const auto expectedDirect = LegacyRequest(false, actor, index,
            coordinate[0], coordinate[1], coordinate[2], coordinate[3], target);
        check(std::memcmp(&direct, &expectedDirect, sizeof(direct)) == 0,
            "all 96 direct bytes match the original, including target and reserved bytes");
    }
    for (int maximum : {-1, 0, 1, 2, 3, 7, 13, 14, 255})
    for (unsigned short opcode : {static_cast<unsigned short>(MSG_Attack_Multi_Opcode),
        static_cast<unsigned short>(MSG_Attack_One_Opcode), static_cast<unsigned short>(0x123)}) {
        MSG_Attack packet;
        std::memset(&packet, 0xAB, sizeof(packet));
        packet.Header.Type = opcode;
        auto expected = packet;
        int expectedSize = sizeof(MSG_Attack);
        if (maximum == 1) {
            expected.Header.Type = MSG_Attack_One_Opcode;
            expectedSize = sizeof(MSG_AttackOne);
        }
        if (maximum == 2) {
            expected.Header.Type = MSG_Attack_Two_Opcode;
            expectedSize = sizeof(MSG_AttackTwo);
        }
        expected.Header.Size = static_cast<decltype(expected.Header.Size)>(expectedSize);
        check(skill_attack::SelectEnvelope(packet, maximum) == expectedSize,
            "envelope size matches the original catalog routing");
        check(std::memcmp(&packet, &expected, sizeof(packet)) == 0,
            "selection sets the header before transport and preserves the payload");
        if (opcode == MSG_Attack_Multi_Opcode)
            check(IsClientToServerAttackPacketSize(packet.Header.Type, expectedSize),
                "normal skill envelopes remain accepted client-to-server prefixes");
    }
    auto growth = skill_attack::Area<MSG_Attack>(1, 13, 2100, 2100, 0, 0);
    growth.Dam[0].TargetID = growth.AttackerID;
    const int growthSize = skill_attack::SelectEnvelope(growth, 1);
    MSG_Attack preview{};
    std::memcpy(&preview, &growth, growthSize);
    preview.FlagLocal = 1;
    check(preview.Header.Size == sizeof(MSG_AttackOne) &&
        preview.Header.Type == MSG_Attack_One_Opcode && preview.SkillIndex == 13 &&
        preview.FlagLocal == 1 && preview.Dam[0].TargetID == preview.AttackerID,
        "Growth carries a complete local cast preview before socket send");
    check(!skill_request::SkillWeaponAllowed(74, 41) && skill_request::SkillWeaponAllowed(74, 101) &&
        skill_request::SkillWeaponAllowed(75, 41) && skill_request::SkillWeaponAllowed(79, 41) &&
        skill_request::BackpackSkill == 85 && skill_request::CoinArmorSkill == 86,
        "Enchant Frost rejects claws; Hide in Shadow and Another Soul accept them");
    check(skill_request::IsSelfOnlySkill(3) && !skill_request::IsSelfOnlySkill(4) &&
        !skill_request::IsSelfOnlySkill(31),
        "Samaritan is cast only on the caster");
    check(!skill_request::CanCastAtMotion(ECHAR_MOTION::ECMOTION_WALK) &&
        !skill_request::CanCastAtMotion(ECHAR_MOTION::ECMOTION_RUN) &&
        skill_request::CanCastAtMotion(ECHAR_MOTION::ECMOTION_STAND01) &&
        skill_request::CanCastAtMotion(ECHAR_MOTION::ECMOTION_ATTACK01),
        "locomotion blocks skill requests without adding an attack-motion gate");
    check(skill_request::CanOfferSecondaryPlayer(true, false, false, 32, 32) &&
        skill_request::CanOfferSecondaryPlayer(true, false, true, 32, 17) &&
        !skill_request::CanOfferSecondaryPlayer(true, false, false, 32, 17) &&
        !skill_request::CanOfferSecondaryPlayer(true, false, false, 0, 0) &&
        !skill_request::CanOfferSecondaryPlayer(true, false, false, 0xFFFF, 0xFFFF) &&
        !skill_request::CanOfferSecondaryPlayer(false, false, false, 32, 32) &&
        !skill_request::CanOfferSecondaryPlayer(true, true, false, 32, 32) &&
        !skill_request::CanOfferSecondaryPlayer(false, false, true, 32, 32) &&
        !skill_request::CanOfferSecondaryPlayer(true, true, true, 32, 32),
        "secondary player offers require a PK cell and a non-party PK or announced war enemy");
    for (int targetType = -256; targetType <= 256; ++targetType) {
        const bool expected = targetType == 0 || targetType == 3 ||
            targetType == 4 || targetType == 5 || targetType == 6;
        check(skill_request::UsesAreaRequest(targetType) == expected,
            "manual and automatic area routing retain all catalog cases and fallthroughs");
        const int expectedRadius = targetType == 3 ? 1 : targetType == 4 ? 2 :
            targetType == 6 ? 3 : -1;
        check(skill_request::AreaRadius(targetType) == expectedRadius,
            "area radius preserves each catalog case and the negative default");
    }
    for (int skill = -256; skill <= 256; ++skill) {
        const bool primaryAim = skill == 0 || skill == 7 || skill == 16 ||
            skill == 17 || skill == 23 || skill == 35 || skill == 39 ||
            skill == 51 || skill == 55 || skill == 30;
        // Rapid Hit (95) checks range in both paths; 97 stays manual-only.
        const bool manualRange = skill == 0 || skill == 7 || skill == 16 ||
            skill == 17 || skill == 23 || skill == 35 || skill == 39 ||
            skill == 51 || skill == 55 || skill == 30 || skill == 95 || skill == 97;
        const bool automaticRange = skill == 0 || skill == 7 || skill == 16 ||
            skill == 17 || skill == 23 || skill == 35 || skill == 39 ||
            skill == 51 || skill == 55 || skill == 30 || skill == 95;
        check(skill_request::AimsAtPrimaryTarget(skill) == primaryAim,
            "primary aim retains the original nine skill indices");
        check(skill_request::ChecksPrimaryTargetRange(skill,
            skill_request::Invocation::Manual) == manualRange,
            "manual range checks Rapid Hit 95 and skill 97");
        check(skill_request::ChecksPrimaryTargetRange(skill,
            skill_request::Invocation::Approach) == manualRange,
            "resuming an approach retains the manual range checks");
        check(skill_request::ChecksPrimaryTargetRange(skill,
            skill_request::Invocation::Automatic) == automaticRange,
            "automatic range checks Rapid Hit 95 but not manual-only 97");
    }
    check(skill_request::ApproachSettleTime(0, 7) == 0 &&
        skill_request::ApproachSettleTime(5, 7) == 858 &&
        skill_request::ApproachSettleTime(2, 3) == 1000,
        "skill approach allows one full authority step beyond integer animation time");
    const int positions[][4]{{0, 0, 0, 0}, {1, 0, 0, 0}, {0, 1, 0, 0},
        {1, 1, 0, 0}, {-1, -2, -1, -2},
        {(std::numeric_limits<int>::min)(), (std::numeric_limits<int>::max)(),
         (std::numeric_limits<int>::min)(), (std::numeric_limits<int>::max)()}};
    for (int distance : {-1, 0, 1, 2, 3, 4, (std::numeric_limits<int>::max)()})
    for (int radius : {-1, 0, 1, 2, 3, (std::numeric_limits<int>::max)()})
    for (const auto& position : positions) {
        const bool expected = distance <= radius && position[0] == position[2] &&
            position[1] == position[3];
        check(skill_request::ReachesAreaTarget(distance, radius, position[0],
            position[1], position[2], position[3]) == expected,
            "area geometry preserves inclusive radius and both hit coordinates");
    }
    for (int type : {-1, 0, 3, 4, 6, 256})
    for (int count : {-1, 0, 1, 2, 7, 8, 12, 13, 14,
        (std::numeric_limits<int>::min)(), (std::numeric_limits<int>::max)()})
    for (int maximum : {-1, 0, 1, 2, 7, 8, 12, 13, 14,
        (std::numeric_limits<int>::min)(), (std::numeric_limits<int>::max)()}) {
        const bool expected = (type == 3 && count > 7) || maximum <= count || count >= 13;
        check(skill_request::AreaTargetLimitReached(type, count, maximum) == expected,
            "area target cap preserves type-3 count eight, catalog cap and wire cap thirteen");
    }
    return failures;
}
