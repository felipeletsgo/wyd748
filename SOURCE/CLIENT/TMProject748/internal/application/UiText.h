#pragma once

#include <cstddef>

namespace ui_text
{
// A locale text row, or the English fallback when the row is absent or empty.
template <std::size_t Rows, std::size_t Width>
const char* RowOr(const char (&table)[Rows][Width], int index, const char* fallback)
{
    return index >= 0 && static_cast<std::size_t>(index) < Rows && table[index][0] ? table[index] : fallback;
}

// Locale rows (UI/UIString.txt in the root, EN and PT packs) for client text
// that had no locale resource. An empty row uses the English fallback.
// Rows 240-242 hold the kill label and item prompts.
constexpr int kShowExpOn = 243;
constexpr int kShowExpOff = 244;
constexpr int kNetStatsShown = 245;
constexpr int kNetStatsHidden = 246;
constexpr int kMonsterClass = 247;
constexpr int kCriticalDataError = 248;
constexpr int kDataFileNotFound = 249;
constexpr int kFileLostTitle = 250;
constexpr int kCombatOff = 229;
constexpr int kCombatSupport = 230;
constexpr int kMoveFixed = 232;
constexpr int kMoveFree = 233;
constexpr int kMoveCycle = 234;
constexpr int kCombatTitle = 235;
constexpr int kCombatHint = 236;
constexpr int kPotionHint = 237;
constexpr int kMountFeedHint = 238;
constexpr int kMovementHint = 239;
constexpr int kCombatConfigHint = 251;
constexpr int kCombatPhysical = 252;
constexpr int kCombatMagic = 253;
constexpr int kCharacterNameTooShort = 254;
constexpr int kCharacterNameTooLong = 255;
constexpr int kCharacterNameLetters = 256;
constexpr int kQuizCountdown = 257;
constexpr int kRemainingCount = 261;
constexpr int kCatalogItemFallback = 262;
constexpr int kNellComplete = 263;
constexpr int kNellRejected = 264;
constexpr int kNellWaiting = 265;
constexpr int kNellUnavailable = 266;
constexpr int kNellDonatePrice = 339;
constexpr int kQuizSendRejected = 340;
constexpr int kLoginTimedOut = 341;
constexpr int kChannelStatusUnavailable = 342;
constexpr int kFieldActionPending = 344;
constexpr int kTravelCost = 345;
constexpr int kChannelTransferPending = 346;
constexpr int kRuneDonationCaption = 347;
constexpr int kMoveCloserToInteract = 348;
constexpr int kGuildSubLeader = 349;
constexpr int kDionysCraftPrompt = 350;
constexpr int kHonorPrice = 351;
constexpr int kShopStopPrompt = 379;
constexpr int kRecruitPrompt = 380;
constexpr int kRecruitCost = 381;
constexpr int kPartyMemberUnavailable = 382;
constexpr int kGuildInvitation = 383;
constexpr int kAccept = 384;
constexpr int kRefuse = 385;
constexpr int kClearInventoryPrompt = 386;
constexpr int kConfirm = 387;
constexpr int kCancel = 388;
constexpr int kCitizenshipPrompt = 389;
constexpr int kGoldAmount = 390;
constexpr int kRecoverPoints = 391;
constexpr int kCraftPrompt = 392;
constexpr int kStonesAndGold = 393;
constexpr int kLearnSoul = 394;
constexpr int kPrize = 395;
constexpr int kCapsuleName = 396;
constexpr int kSealPending = 397;
constexpr int kTravelPrompt = 398;
constexpr int kGoldAndEntry = 399;
constexpr int kLessonCost = 400;
constexpr int kCelestialPrompt = 401;
constexpr int kCelestialReset = 402;
constexpr int kCelestialSkills = 403;
constexpr int kSubCelestialPrompt = 404;
constexpr int kFameCost = 405;
constexpr int kUnlockPrompt = 406;
constexpr int kFuryAndFame = 407;
constexpr int kArcanaPrompt = 408;
constexpr int kArcanaCost = 409;
constexpr int kSpentOnFailure = 410;
constexpr int kChannelFull = 411;
constexpr int kKiller = 412;
constexpr int kUnknownKiller = 413;
constexpr int kInventoryTrashHint = 414;
}
