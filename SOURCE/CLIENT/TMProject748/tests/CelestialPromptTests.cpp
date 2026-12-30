#include "../internal/application/CelestialPrompt.h"
#include <cassert>
#include <initializer_list>

static const char* English(int, const char* text) { return text; }

int main()
{
    for (unsigned char op = 1; op <= 4; ++op)
    for (unsigned char job = 0; job < 4; ++job)
    {
        unsigned char b[48]{};
        b[12] = 1;
        b[13] = op;
        b[14] = 62;
        b[15] = job;
        b[18] = op < 3 ? 100 : op == 3 ? 60 : 30;
        b[26] = op == 2 ? 1 : op == 4 ? 4 : 0;
        b[32] = 1;
        unsigned short item = op < 3 ? 5338 : 3020;
        unsigned short ingredient = op == 2 ? 1760 + job : op == 4 ? 5334 : 0;
        unsigned fame = op == 1 ? 0 : op == 2 ? 100 : 500;
        std::memcpy(b + 16, &item, 2);
        std::memcpy(b + 20, &fame, 4);
        std::memcpy(b + 24, &ingredient, 2);
        celestial_prompt::Text t;
        assert(celestial_prompt::Format(*reinterpret_cast<const celestial_quote::Packet*>(b), item, English, t));
        const char* classes[] = {"TK", "FM", "BM", "HT"};
        if (op <= 2) assert(std::strstr(t.title, classes[job]));
        if (op == 1) assert(std::strstr(t.action, "XP") && std::strstr(t.cost, "Soul"));
        if (op == 2) assert(std::strstr(t.cost, "100") && std::strstr(t.action, "Sefirot"));
        if (op >= 3) assert(std::strstr(t.title, op == 3 ? "60%" : "30%") &&
            std::strstr(t.action, "500") && std::strstr(t.cost, "failure"));
        if (op == 4) assert(std::strstr(t.action, "4 Secret"));
        assert(!celestial_prompt::Format(*reinterpret_cast<const celestial_quote::Packet*>(b), 1, English, t));
        b[32] = 0;
        assert(!celestial_prompt::Format(*reinterpret_cast<const celestial_quote::Packet*>(b), item, English, t));
    }
}
