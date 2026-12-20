#define NOMINMAX
#include "../internal/application/SceneSafetyPolicy.h"
#include "../internal/application/ChatListRows.h"
#include "../internal/application/BoundedText.h"
#include "../internal/platform/windows/FontGdiResources.h"
#include "../internal/wire/ChatMessagePacket.h"
#include "../internal/wire/WhisperMessagePacket.h"
#include <cassert>
#include <cstdio>
#include <fstream>
#include <string>

template<class Message>
void Chat()
{
    for (int length = 0; length <= 96; ++length) {
        Message packet{};
        memset(packet.String, 'A', length);
        if (length >= 95) packet.String[94] = 'Z';
        chat_rows::Terminate(packet.String);
        assert(strlen(packet.String) == static_cast<size_t>(length > 95 ? 95 : length));
        if (length >= 95) assert(packet.String[94] == 'Z');
        for (int cut : {39, 40, 42, 43, 54, 55}) {
            char head[96]{};
            const auto* tail = chat_rows::Split(packet.String, cut, head);
            assert(std::string(head) + tail == packet.String);
        }
    }
}

void Prompts(HDC dc, int width, const char* file)
{
    std::ifstream input(file, std::ios::binary);
    for (int row : {152, 300, 350, 356}) {
        char raw[128]{}, text[129]{};
        input.seekg(row * 128);
        assert(input.read(raw, sizeof(raw)));
        for (auto& value : raw) value ^= 0x5a;
        bounded_text::Prepare(text, raw, sizeof(raw), false);
        const int length = static_cast<int>(strlen(text));
        assert(length > 0 && !strchr(text, '_'));
        const int end = resource_text::PromptBreak(dc, text, length, width);
        assert(end > 0 && end <= length);
        assert(end == length || text[end] == ' ' || text[end - 1] == ' ');
        assert(std::string(text, end) + (text + end) == text);
        const int first = resource_text::PromptWidth(dc, text, end);
        const int second = resource_text::PromptWidth(dc, text + end, length - end);
        printf("%s %d px %d %d/%d\n", file, row, first, second, width);
        fflush(stdout);
        if (first > width || second > width) exit(3);
    }
    const std::string token(52, static_cast<char>(0xc9));
    const int cut = resource_text::PromptBreak(dc, token.c_str(), 52, width);
    assert(cut > 0 && cut < 52 && token.substr(0, cut) + token.substr(cut) == token);
    assert(resource_text::PromptWidth(dc, token.c_str(), cut + 1) > width);
}

int main()
{
    Chat<MSG_MessageChat>();
    Chat<MSG_MessageWhisper>();
    for (int rank = 0; rank <= 9; ++rank) {
        assert(guild_prompt::CanPromote(42, 9, 42, rank) == (rank == 0));
        assert(!guild_prompt::CanPromote(42, rank, 43, 0));
        assert(guild_prompt::CanPromote(42, rank, 42, 0) == (rank == 9));
    }
    char body[96]{};
    assert(!guild_prompt::CopyPromotionTarget(body, "Player", "Other"));
    assert(guild_prompt::CopyPromotionTarget(body, "Player", "player"));
    assert(strcmp(body, "Player") == 0);
    font_gdi::NativeApi api;
    HDC dc = api.CreateContext();
    assert(dc);
    for (int percent : {100, 125, 150, 200}) {
        auto font = api.CreateTypeface((13 * percent + 50) / 100, 500, "Tahoma");
        assert(font);
        auto old = api.Select(dc, font);
        for (const char* file : {"UI/strdef.bin", "EN/UI/strdef.bin", "PT/UI/strdef.bin"})
            Prompts(dc, 210 * percent / 100, file);
        api.Select(dc, old);
        api.DeleteResource(font);
    }
    api.DeleteContext(dc);
}
