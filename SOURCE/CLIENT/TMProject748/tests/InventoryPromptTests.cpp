#include "../internal/application/SceneSafetyPolicy.h"
#include "../internal/app/scenes/FieldActionPolicy.h"
#include <cassert>
#include <string>

int main()
{
    for (int length = 1; length <= 16; ++length)
        for (int i = 0; i < length; ++i)
            for (int ch = 32; ch < 127; ++ch)
            {
                std::string name(length, 'a');
                name[i] = static_cast<char>(ch);
                const bool letter = (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z');
                assert(character_name::ValidCapsuleName(name.c_str()) == (length >= 4 && length <= 12 && letter));
            }
    assert(std::strstr(character_name::CapsulePrompt(true), "Nome: 4-12"));
    assert(std::strstr(character_name::CapsulePrompt(false), "Name: 4-12"));
    struct Item { int sIndex; } carry[64]{};
    carry[62].sIndex = 412;
    carry[63].sIndex = 413;
    using field_action::PickupHint;
    assert(PickupHint(-1, false, 3915, 412, carry, 63) == 0);
    assert(PickupHint(-1, false, 3915, 413, carry, 63) == -1);
    assert(PickupHint(-1, false, 3914, 412, carry, 63) == -1);
    assert(PickupHint(-1, true, 0, 412, carry, 63) == 0);
    assert(PickupHint(11, false, 3915, 412, carry, 63) == 11);
}
