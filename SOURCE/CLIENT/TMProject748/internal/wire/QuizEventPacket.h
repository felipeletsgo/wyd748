#pragma once
#include "MessageHeader.h"
#include <array>
#include <cstdint>
#include <cstring>

// EXTENSAO_COORDENADA v1. Legacy 0x1C6/0x2C7 cannot authorize rewards.
namespace quiz_event
{
    constexpr unsigned short ChallengeOpcode = 0x7F10;
    constexpr unsigned short AnswerOpcode = 0x7F11;
    constexpr std::uint32_t RoundTimeoutMs = 10000;
    enum Kind : std::uint16_t { Close, Show, Retry };
    struct Challenge
    {
        MSG_STANDARD Header;
        std::uint16_t Version, Kind;
        std::array<unsigned char, 16> Token;
        std::uint32_t TimeoutMs;
        char Question[96];
        std::int32_t Answers[4];
    };
    struct Answer
    {
        MSG_STANDARD Header;
        std::uint16_t Version, Choice;
        std::array<unsigned char, 16> Token;
        std::uint32_t Reserved;
    };
    static_assert(sizeof(Challenge) == 148 && offsetof(Challenge, Question) == 36 &&
        offsetof(Challenge, Answers) == 132, "Quiz challenge ABI");
    static_assert(sizeof(Answer) == 36 && offsetof(Answer, Token) == 16 &&
        offsetof(Answer, Reserved) == 32, "Quiz answer ABI");

    inline bool Parse(const void* bytes, std::size_t size, Challenge& out)
    {
        if (!bytes || size != sizeof(Challenge)) return false;
        Challenge p{};
        std::memcpy(&p, bytes, sizeof(p));
        if (p.Header.Size != sizeof(p) || p.Header.Type != ChallengeOpcode ||
            p.Version != 1 || p.Kind > Retry || p.Token == std::array<unsigned char, 16>{}) return false;
        if (p.Kind == Show)
        {
            if (p.TimeoutMs != RoundTimeoutMs || !p.Question[0] || !std::memchr(p.Question, 0, sizeof(p.Question))) return false;
            for (int i = 0; i < 4; ++i)
            {
                if (p.Answers[i] <= 0) return false;
                for (int j = 0; j < i; ++j) if (p.Answers[i] == p.Answers[j]) return false;
            }
        }
        if (p.Kind == Retry &&
            (p.TimeoutMs == 0 || p.TimeoutMs > RoundTimeoutMs || p.Answers[0] <= 0 ||
             p.Answers[1] != 0 || p.Answers[2] != 0 || p.Answers[3] != 0 ||
             std::memcmp(p.Question, Challenge{}.Question, sizeof(p.Question)) != 0)) return false;
        out = p;
        return true;
    }

    enum class SubmitResult { Ignored, Rejected, Queued };

    class State
    {
        enum class Phase { Closed, Ready, Pending };
        Phase Current = Phase::Closed;
        std::uint32_t OpenedAt = 0;
        std::uint32_t WindowMs = 0;
        std::int32_t LastRetrySerial = 0;
        std::array<unsigned char, 16> Token{};
        std::array<char, 96> Question{};

    public:
        bool Visible() const { return Current == Phase::Ready; }
        const char* QuestionText() const { return Question.data(); }

        bool Expire(std::uint32_t now)
        {
            if (Current == Phase::Closed || now - OpenedAt < WindowMs) return false;
            Current = Phase::Closed;
            return true;
        }

        bool Apply(const Challenge& p, std::uint32_t now)
        {
            if (p.Kind == Show)
            {
                if (Token == p.Token) return false;
                Token = p.Token;
                OpenedAt = now;
                WindowMs = p.TimeoutMs;
                LastRetrySerial = 0;
                std::memcpy(Question.data(), p.Question, Question.size());
                Current = Phase::Ready;
                return true;
            }
            if (Token != p.Token || Current == Phase::Closed) return false;
            if (p.Kind == Close)
            {
                Current = Phase::Closed;
                return true;
            }
            const std::uint32_t elapsed = now - OpenedAt;
            if (p.Kind != Retry || Current != Phase::Pending || elapsed >= WindowMs ||
                p.Answers[0] <= LastRetrySerial) return false;
            if (p.TimeoutMs < WindowMs - elapsed)
                WindowMs = elapsed + p.TimeoutMs;
            LastRetrySerial = p.Answers[0];
            Current = Phase::Ready;
            return true;
        }

        template<class Enqueue>
        SubmitResult Submit(std::uint16_t id, unsigned int choice, std::uint32_t now, Enqueue enqueue)
        {
            if (Expire(now) || !Visible() || choice > 3) return SubmitResult::Ignored;
            Answer answer{};
            answer.Header.Size = sizeof(answer);
            answer.Header.Type = AnswerOpcode;
            answer.Header.ID = id;
            answer.Version = 1;
            answer.Choice = static_cast<std::uint16_t>(choice);
            answer.Token = Token;
            if (!enqueue(answer)) return SubmitResult::Rejected;
            Current = Phase::Pending;
            return SubmitResult::Queued;
        }
    };
}
