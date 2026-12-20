// Instrument only the two staged loopback clients.
#include "TMSelectServerScene.h"
#include "TMSelectCharScene.h"
#include "../../ui/controls/SEditableText.h"
#include "../../application/SkillRequestPolicy.h"
#include "ResourceControl.h"
#include <memory>
#include <share.h>
namespace {
void RunLocalGameplayProbe(TMScene* scene)
{
	static unsigned step = 0;
	char account[16]{}, password[12]{};
	const auto accountLength = GetEnvironmentVariableA("WYD_QA_RENDER_ACCOUNT", account, sizeof(account));
	if (!scene || !accountLength || accountLength >= sizeof(account) || strncmp(account, "botdx", 5) != 0) return;
	switch (scene->m_eSceneType) {
	case ESCENE_TYPE::ESCENE_SELECT_SERVER:
		if (step != 0) return;
		if (const auto size = GetEnvironmentVariableA("WYD_QA_RENDER_PASSWORD", password, sizeof(password));
			!size || size >= sizeof(password)) return;
		if (auto* lobby = static_cast<TMSelectServerScene*>(scene); lobby->m_pEditID && lobby->m_pEditPW &&
			g_pTimerManager->GetServerTime() - lobby->LastSendMsgTime > 1500) {
			strcpy_s(g_pApp->m_szServerIP, "127.0.0.1:55996");
			lobby->m_cLogin = 1;
			lobby->m_dwLoginTime = g_pTimerManager->GetServerTime();
			lobby->m_pEditID->SetText(account);
			lobby->m_pEditPW->SetText(password);
			lobby->OnControlEvent(B_LOGIN_OK, 0);
			LOG_WRITELOG("Visual test: account login requested on loopback\r\n");
			step = 1;
		}
		SecureZeroMemory(password, sizeof(password));
		break;
	case ESCENE_TYPE::ESCENE_SELCHAR:
		if (step != 1) return;
		if (auto* select = static_cast<TMSelectCharScene*>(scene); select->m_pHuman[0] && select->m_pBtnLogin &&
			g_pTimerManager->GetServerTime() - select->m_dwLastClickLoginBtnTime > 2000) {
			g_pObjectManager->m_cCharacterSlot = 0;
			select->OnControlEvent(TMB_SELECT_OK, 0);
			LOG_WRITELOG("Visual test: character entry requested\r\n");
			step = 2;
		}
		break;
	default:
		break;
	}
}
}

#include "TMFieldScene.h"
#include "TMHuman.h"
#include "TMCamera.h"

namespace {
constexpr unsigned CaptureCount = 18;
constexpr DWORD CaptureInterval = 90;
struct CaptureRequest { ULONGLONG start{}; unsigned next{CaptureCount}; int skill{-10}; };
CaptureRequest captureRequests[2]{};

bool IsCombatProbe()
{
    static const bool enabled = GetEnvironmentVariableA("WYD_QA_RENDER_COMBAT", nullptr, 0) > 1;
    return enabled;
}

void CombatReceipt(const char* action, int skill, unsigned actor, unsigned target, int value, int mount)
{
    using ReceiptFile = std::unique_ptr<FILE, decltype(&std::fclose)>;
    static const ReceiptFile file([]() -> FILE* {
        const wchar_t* path = _wgetenv(L"WYD_QA_RENDER_RECEIPT");
        const char* session = getenv("WYD_QA_RENDER_SESSION");
        if (!path || !session) return nullptr;
        FILE* stream = _wfsopen(path, L"wx", _SH_DENYWR);
        if (!stream) return nullptr;
        fprintf(stream, "session\t%s\n", session);
        return stream;
    }(), &std::fclose);
    if (!file) return;
    std::fprintf(file.get(), "%llu\t%s\t%d\t%u\t%u\t%d\t%d\n", GetTickCount64(), action, skill, actor, target, value, mount);
    std::fflush(file.get());
}

void RunCombatProbe(TMScene* scene)
{
    static ULONGLONG next{};
    static unsigned action{};
    static constexpr int slots[] = {-1, 0, 1, 2, 3, 4, 7, 8, 5, 6};
    static constexpr int skills[] = {-1, 24, 32, 33, 34, 35, 27, 37, 41, 43};
    if (!IsCombatProbe() || !scene || scene->m_eSceneType != ESCENE_TYPE::ESCENE_FIELD || !scene->m_pMyHuman) return;
    const auto now = GetTickCount64();
    auto* field = static_cast<TMFieldScene*>(scene);
    auto* self = scene->m_pMyHuman;
    if (!next) {
        if (auto* camera = g_pObjectManager->m_pCamera) {
            camera->m_dwSetTime = 0;
            camera->m_nEarthLevel = 0;
            field->m_nCameraMode = 0;
            field->SetCameraView();
        }
        next = now + 6500;
        captureRequests[0] = { now + 1000, 0, -10 };
        CombatReceipt("field", -10, self->m_dwID, 0, self->m_stScore.CurMP, self->m_cMount);
        return;
    }
    if (now < next || action >= 20) return;
    const auto index = action % _countof(slots);
    action++;
    next = now + 3500;
    const auto skill = skills[index];

    auto* target = self;
    if (index <= 5) {
        target = nullptr;
        int distance = 14;
        auto* container = scene->m_pHumanContainer;
        for (auto* node = container ? container->m_pDown : nullptr; node; node = node->m_pNextLink) {
            auto* actor = static_cast<TMHuman*>(node);
            if (actor->m_dwID < 1000 || actor->m_cDeleted || actor->m_cDie || actor->m_dwDelayDel || !actor->m_stScore.CurHP) continue;
            if (strncmp(actor->m_szName, "Aguia", 5) && strncmp(actor->m_szName, "Porco", 5) &&
                strncmp(actor->m_szName, "Gremlin", 7) && strncmp(actor->m_szName, "Krill", 5)) continue;
            const auto range = BASE_GetDistance(static_cast<int>(self->m_vecPosition.x), static_cast<int>(self->m_vecPosition.y),
                static_cast<int>(actor->m_vecPosition.x), static_cast<int>(actor->m_vecPosition.y));
            if (range < distance) { distance = range; target = actor; }
        }
        if (!target) {
            CombatReceipt("position", skill, static_cast<unsigned>(self->m_vecPosition.x), static_cast<unsigned>(self->m_vecPosition.y), 0, self->m_cMount);
            CombatReceipt("no-target", skill, self->m_dwID, 0, 0, self->m_cMount);
            return;
        }
        CombatReceipt("position", skill, static_cast<unsigned>(self->m_vecPosition.x), static_cast<unsigned>(self->m_vecPosition.y), distance, self->m_cMount);
        if (distance >= 5) {
            self->SetGroundMoveTarget({ static_cast<int>(target->m_vecPosition.x), static_cast<int>(target->m_vecPosition.y) });
            action--;
            return;
        }
    }
    const WydVECTOR3 position(target->m_vecPosition.x, target->m_fHeight, target->m_vecPosition.y);
    const unsigned serverTime = g_pTimerManager->GetServerTime();
    int result;
    if (skill == -1) {
        result = field->MobAttack(0, position, serverTime, target) == TMFieldScene::MobAttackResult::Handled;
    } else {
        field->SelectShortSkill(slots[index]);
        result = field->SkillUse(static_cast<int>(position.x), static_cast<int>(position.z), position, serverTime, 1, target,
            skill_request::Invocation::Manual);
    }
    CombatReceipt("action", skill, self->m_dwID, target->m_dwID, result, self->m_cMount);
}

bool CombatSnapshotDue()
{
    if (!IsCombatProbe()) return false;
    const auto now = GetTickCount64();
    for (const auto& request : captureRequests)
        if (request.next < CaptureCount && now >= request.start + request.next * CaptureInterval) return true;
    return false;
}

void SnapshotCombatProbe(RenderDevice* device)
{
    if (!IsCombatProbe()) return;
    const auto now = GetTickCount64();
    for (auto& request : captureRequests) {
        if (request.next >= CaptureCount || now < request.start + request.next * CaptureInterval) continue;
        device->CaptureScreen();
        CombatReceipt("capture", request.skill, request.next * CaptureInterval, 0, static_cast<int>(now - request.start), 0);
        request.next++;
    }
}
}

void ObserveCombatProbe(int skill, unsigned actor, unsigned target, int damage, int localFlag, TMHuman* owner)
{
    if (!IsCombatProbe() || !owner) return;
    const unsigned self = owner->m_dwID;
    if (actor == self || target == self || (actor > 0 && actor < 1000)) {
        CombatReceipt(actor == self ? (localFlag ? "predicted" : "outgoing") : target == self ? "incoming" : "observer",
            skill, actor, target, damage, owner->m_cMount);
    }
    if (actor == self && !localFlag && (skill != -1 || damage > 0) && damage != -1 && skill >= -1 && skill < 104) {
        static bool captured[105]{};
        if (!captured[skill + 1]) {
            captured[skill + 1] = true;
            captureRequests[1] = { GetTickCount64(), 0, skill };
        }
    }
}
