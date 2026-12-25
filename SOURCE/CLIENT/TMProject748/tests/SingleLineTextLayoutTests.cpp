#include "../internal/platform/windows/SingleLineTextLayout.h"
#include "../internal/platform/windows/FontGdiResources.h"
#include "../internal/ui/FieldCaptionLayout.h"
#include "../internal/ui/CaptionPlacement.h"
#include <cstdio>
#include "../internal/platform/windows/ResourceTextGdi.h"
#include <vector>
#include <limits>
#include <algorithm>
#include <iterator>
#include <string>

int RunSingleLineTextLayoutTests(int& checks)
{
    int failures = 0;
    const auto check = [&](bool condition, const char* name) {
        ++checks;
        if (!condition) {
            ++failures;
            std::fprintf(stderr, "FAIL single-line text layout: %s\n", name);
        }
    };
    const auto unitMeasure = [](const std::string& text) { return static_cast<float>(text.size()); };
    const std::string source = "White Magic";
    check(font_layout::Ellipsize(source, 1, 8, unitMeasure) == "Whit...", "overflow uses complete characters and ellipsis");
    check(font_layout::Ellipsize(source, 1, 100, unitMeasure) == source, "wider bounds restore the complete source");
    check(font_layout::Ellipsize(source, 1, 0, unitMeasure) == source, "removing the bound restores the complete source");
    check(font_layout::Ellipsize(source, 1, 3, unitMeasure).empty(), "unusable bounds do not compress glyphs");
    check(font_layout::Ellipsize("", 1, 10, unitMeasure).empty(), "empty text stays empty");
    check(font_layout::Ellipsize(source, 0, 10, unitMeasure).empty(), "invalid scale has no geometry");
    check(font_layout::Ellipsize(source, 1, 10, [](const std::string&) {
        return std::numeric_limits<float>::infinity();
    }).empty(), "failed measurement has no overflowing geometry");
    const short chunks[]{230, 170, 0};
    check(font_layout::Measure(chunks, 3) == 400, "all texture chunks contribute to width");
    check(field_caption_layout::IsBoundedCaption(513, 5769), "resistance caption opts in");
    check(field_caption_layout::IsBoundedCaption(1905, 5786), "skill points caption opts in");
    check(field_caption_layout::IsBoundedCaption(0x7F410000u, 0) &&
        field_caption_layout::IsBoundedCaption(0x7F410000u, 0x7F410003u) &&
        field_caption_layout::IsBoundedCaption(0x7F431000u, 0),
        "Helper extension captions and edits opt into measured width limits");
    for (unsigned int id = 5781; id <= 5785; ++id)
        check(field_caption_layout::IsBoundedCaption(513, id), "character title opts in");
    for (unsigned int id = 5788; id <= 5791; ++id)
        check(field_caption_layout::IsBoundedCaption(1905, id), "skill title opts in");
    for (unsigned int id = 6050; id <= 6052; ++id)
        check(field_caption_layout::IsBoundedCaption(1889, id), "apprentice title opts in");
    for (const auto id : {1057u, 1121u, 5754u, 5758u})
        check(!field_caption_layout::IsBoundedCaption(513, id), "values and unaffected identity labels stay legacy");
    check(!field_caption_layout::IsBoundedCaption(257, 5788), "another panel stays legacy");
    check(!field_caption_layout::IsBoundedCaption(1905, 572), "skill point value stays legacy");

    // FieldScene2 character-panel geometry: the declared rectangles extend
    // past the panel or into the values despite their correct native IDs.
    const font_layout::Rectangle resistanceTitle{169, 115, 90, 16};
    check(font_layout::WithinPanel(resistanceTitle, 227, 2) == 56,
        "resistance title stops inside the panel even when its resource rectangle does not");
    const font_layout::Rectangle resistanceLabel{127, 148, 67, 16};
    const font_layout::Rectangle resistanceValue{174, 149, 67, 16};
    check(font_layout::BeforeNeighbor(resistanceLabel, 67, resistanceValue) == 47,
        "resistance caption reserves its neighboring numeric field");
    check(font_layout::BeforeNeighbor(resistanceLabel, 67, {174, 164, 67, 16}) == 67,
        "a value in the next row cannot shrink the current caption");
    check(font_layout::BeforeNeighbor(resistanceLabel, 67, {10, 148, 67, 16}) == 67,
        "a control on the left cannot shrink the caption");
    check(font_layout::WithinPanel({230, 115, 90, 16}, 227, 2) == 0,
        "a caption outside the panel has no drawing budget");

    // Native SText vtable 005a35c8 + 0x58 binds 0040268c, which draws
    // complete captions without clipping to the decorative texture notches.
    // The identity title at y=27 must not collide with the name row at y=42.
    check(!field_caption_layout::SharesRow({34, 27, 90, 16}, {55, 42, 90, 16}),
        "one-pixel rectangle overlap with the next row cannot truncate a title");
    check(field_caption_layout::SharesRow({67, 309, 67, 16}, {146, 310, 67, 16}),
        "one-pixel baseline offset still reserves the value in the same row");
    const auto skillTab = field_caption_layout::DrawingBounds(1905, 5788,
        {33, 40, 90, 16}, 90, 8, 2, 1);
    check(!skillTab.centered && skillTab.left == 41 && skillTab.right == 121,
        "skill title retains the native full text rectangle and left alignment");
    const auto apprenticeTab = field_caption_layout::DrawingBounds(1889, 6050,
        {14, 40, 90, 16}, 90, 2, 2, 1);
    check(!apprenticeTab.centered && apprenticeTab.left == 16 && apprenticeTab.right == 102,
        "apprentice title retains its full centered control rectangle");
    const auto resistTab = field_caption_layout::DrawingBounds(513, 5784,
        resistanceTitle, 56, 8, 2, 1);
    check(resistTab.left == 177 && resistTab.right == 223,
        "resistance title stays inside the panel without a decorative notch constraint");
    const auto nearNeighbor = field_caption_layout::DrawingBounds(1905, 5788,
        {33, 40, 90, 16}, 40, 8, 2, 1);
    check(nearNeighbor.right == 71, "a title cannot override a nearer neighbor");
    const auto unrelated = field_caption_layout::DrawingBounds(257, 5788,
        {33, 40, 90, 16}, 90, 8, 2, 1);
    check(!unrelated.centered && unrelated.left == 41 && unrelated.right == 121,
        "the same child ID in another panel retains ordinary layout");
    const auto points = field_caption_layout::DrawingBounds(1905, 5786,
        {51, 400, 60, 12}, 60, 8, 2, 1);
    check(!points.centered && points.left == 59 && points.right == 109,
        "skill points keep their own caption/value budget");

    // A caption uses the same free space on both sides of its button.
    const auto centered = font_layout::CenterCaption({100, 40, 87.5f, 26.25f}, 51, 16);
    check(centered.x == 118.25f && centered.y == 44.125f, "caption origin uses measured size");
    check(font_layout::CenterCaption({0, 0, 70, 21}, 94, 13).x == -12, "a wide caption exceeds both sides equally");
    check(caption_placement::LabelInset(85, 60, 6) == 6 && caption_placement::LabelInset(85, 82, 6) == 3 &&
        caption_placement::LabelInset(85, 90, 6) == 0, "long labels use the free space on the left");

    // Art boxes measured in the shipped textures, relative to the window.
    struct ArtBox { const caption_placement::Row* rows; std::size_t count; unsigned int control; float left, right; };
    using namespace caption_placement;
    const ArtBox boxes[]{
        {ServerSelection, std::size(ServerSelection), 5635, 0, 143},
        {ServerSelection, std::size(ServerSelection), 5636, 143, 299},
        {CharacterSelection, std::size(CharacterSelection), 5656, 0, 249},
        {CharacterSelection, std::size(CharacterSelection), 5681, 13, 137},
        {CharacterSelection, std::size(CharacterSelection), 5683, 151, 240},
        {CharacterSelection, std::size(CharacterSelection), 5661, 0, 250},
        {Field, std::size(Field), 5753, 43, 166},
        {Field, std::size(Field), 5781, 39, 97},
        {Field, std::size(Field), 5782, 17, 72},
        {Field, std::size(Field), 5784, 173, 214},
        {Field, std::size(Field), 5785, 128, 212},
        {Field, std::size(Field), 5787, 43, 166},
        {Field, std::size(Field), 5788, 30, 86},
        {Field, std::size(Field), 6048, 43, 166},
        {Field, std::size(Field), 6104, 0, 226},
    };
    for (const auto& box : boxes) {
        const auto* row = std::find_if(box.rows, box.rows + box.count,
            [&](const Row& candidate) { return candidate.control == box.control; });
        check(row != box.rows + box.count && row->align == Align::Center &&
            std::abs(row->x + row->width * 0.5f - (box.left + box.right) * 0.5f) <= 0.5f,
            "a title shares the center of its art box");
    }
    // The class name label starts right of the panel border at x=73.
    check(67 + 2 + LabelInset(85, 73.3f, 6) >= 74, "mastery names start inside their area");
    const auto* name = std::find_if(std::begin(CharacterSelection), std::end(CharacterSelection),
        [](const Row& row) { return row.control == 5665; });
    check(name != std::end(CharacterSelection) && name->y == 330 && name->x + name->width <= 104,
        "the name caption stays beside its input box");

    struct CaptionInput { unsigned int parent, control; float x, y, width, leftPadding, rightPadding; const char* text; };
    // FieldScene2.bin coordinates and the shipped EN/PT locale text. Expected
    // acceptance is complete names, not merely containment of an ellipsis.
    const CaptionInput completeCaptions[]{
        {513, 5781, 28, 25, 80, 2, 2, "Meus Dados"},
        {513, 5782, 5, 112, 79, 2, 2, "Meus Dados"},
        {513, 5783, 9, 290, 60, 2, 2, "Kingdom"},
        {513, 5784, 163, 112, 61, 2, 2, "Resist."},
        {513, 5785, 120, 288, 100, 2, 2, "Skill Mastery"},
        {513, 5768, 127, 132, 55, 8, 1, "Sagrado"},
        {513, 5769, 127, 148, 55, 8, 1, "Lightning"},
        {513, 5772, 115, 216, 67, 8, 1, "Move Speed"},
        {513, 5773, 115, 232, 67, 8, 1, "Atq. M\xE1g."},
        {513, 5776, 67, 309, 87, 8, 1, "Weapon Mastery"},
        {513, 5776, 67, 309, 87, 8, 1, "Aprender Arma"},
        {513, 5777, 67, 325, 87, 8, 1, "Magia Branca"},
        {513, 5778, 67, 341, 87, 8, 1, "Magia Negra"},
        {513, 5779, 67, 357, 87, 8, 1, "Magia Especial"},
        {513, 5779, 67, 357, 87, 8, 1, "Espada Magica"},
        {1905, 5788, 13, 39, 90, 2, 2, "Magia Branca"},
        {1905, 5789, 13, 129, 90, 2, 2, "Magia Negra"},
        {1905, 5790, 13, 219, 90, 2, 2, "Magia Especial"},
        {1905, 5790, 13, 219, 90, 2, 2, "Special Magic"},
        {1905, 5788, 13, 39, 90, 2, 2, "Sobreviv\xEAncia"},
        {1889, 6050, 14, 40, 90, 2, 2, "Confian\xE7" "a"},
        {1889, 6052, 14, 220, 90, 2, 2, "Espada M\xE1gica"},
        {1905, 5786, 51, 400, 60, 8, 2, "Pts. Hab."},
        {0x7F410000u, 0, 284, 68, 86, 2, 2, "Base chance"},
        {0x7F410000u, 0, 284, 68, 86, 2, 2, "Chance base"},
        {0x7F410000u, 0, 374, 68, 90, 2, 2, "With bonus"},
        {0x7F410000u, 0, 374, 68, 90, 2, 2, "Com b\xF4nus"},
        {0x7F410000u, 0, 0, 46, 464, 2, 2, "B\xF4nus de drop: +100%"},
        {0x7F410000u, 0, 0, 278, 464, 2, 2, "Chance per eligible kill. Item rolls are independent."},
        {0x7F410000u, 0, 0, 278, 464, 2, 2, "Chance por abate eleg\xEDvel. As rolagens s\xE3o independentes."},
        {0x7F410000u, 0, 0, 294, 464, 2, 2, "Bonus affects normal rates. Fixed rewards keep their rates."},
        {0x7F410000u, 0, 0, 294, 464, 2, 2, "O b\xF4nus afeta taxas normais. Pr\xEAmios fixos mant\xEAm a chance."},
        {0x7F431000u, 0, 0, 133, 252, 2, 2, "Nenhum grupo listado."},
        {0x7F431000u, 0, 0, 311, 464, 2, 2, "Grupo mudou ou est\xE1 indispon\xEDvel. Selecione novamente."},
        {0x7F431000u, 0, 0, 0, 146, 8, 4, "WWWWWWWWWWWWW"},
        {0x7F431000u, 0, 146, 0, 42, 2, 2, "13/13"},
        {0x7F431000u, 0, 188, 0, 64, 2, 2, "Com senha"},
        {0x7F431000u, 0, 262, 0, 202, 8, 4, "WWWWWWWWWWWWW  (L\xED" "der)"},
        {0x7F431000u, 0, 262, 21, 112, 2, 2, "Grupo com senha"},
        {0x7F431000u, 0, 0, 267, 464, 2, 2, "Expulsar WWWWWWWWWWWWW do grupo?"},
        {0x7F431000u, 0, 0, 267, 464, 2, 2, "Passar a lideran\xE7" "a para WWWWWWWWWWWWW?"},
        {0x7F431000u, 0, 0, 267, 252, 2, 2, "Defina a senha do novo grupo."},
        {0x7F431000u, 0, 124, 278, 128, 2, 2, "Create with password"},
        {0x7F431000u, 0, 262, 288, 132, 2, 2, "Transferir lideran\xE7" "a"},
    };

    // Measure the reported captions and representative values with real GDI
    // at the same font heights as the client. This does not launch the game.
    const char* captions[]{
        "Resist\xEA" "ncia", "Rel\xE2mpago", "Velocidade de Movimento",
        "Ataque M\xE1gico", "Velocidade de Ataque", "Dom\xEDnio de Habilidades",
        "Pontos de Habilidade", "Magia Branca", "Magia Negra", "Magia Especial",
        "Movement Speed", "Skill Points", "110152", "255/255", "[FelipeTr]",
        "White Magic", "Black Magic", "Special Magic", "Sephira", "Faith",
        "Transmutation", "Magic Sword", "Elemental", "Summon", "Nature",
        "Survival", "Trade", "Capture", "My Info", "Kingdom", "Skill Mastery",
        "A long caption crossing the forty-two-byte texture boundary",
        "WWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWW"
    };
    for (float uiScale : {1.0f, 1.25f, 1.5f, 2.0f}) {
        for (int weight : {500, 700}) {
            HDC dc = nullptr;
            HBITMAP bitmap = nullptr;
            HFONT font = nullptr;
            unsigned int* bits = nullptr;
            BITMAPINFO info{};
            font_gdi::NativeApi api;
            const bool created = font_gdi::Ensure(api, 1024, static_cast<int>(13.0f * uiScale),
                weight, "Tahoma", dc, bitmap, font, bits, info);
            check(created, "real client-sized GDI font is available");
            if (created) {
                const auto measure = [&](const std::string& text) {
                    float width = 0;
                    for (size_t offset = 0; offset < text.size(); offset += 42) {
                        SIZE size{};
                        const int count = static_cast<int>((std::min)(size_t{42}, text.size() - offset));
                        if (!resource_text::Measure(dc, text.data() + offset, count, &size))
                            return std::numeric_limits<float>::infinity();
                        width += size.cx;
                    }
                    return width;
                };
                const auto raster = [&](const std::string& text) {
                    RECT area{0, 0, 1024, 64};
                    check(FillRect(dc, &area, static_cast<HBRUSH>(GetStockObject(BLACK_BRUSH))) != 0,
                        "test mask clears successfully");
                    int x = 0;
                    for (size_t offset = 0; offset < text.size(); offset += 42) {
                        const auto chunk = text.substr(offset, 42);
                        check(resource_text::Draw(dc, x, 0, chunk.data(), static_cast<int>(chunk.size())) != FALSE,
                            "caption rasterizes successfully");
                        x += static_cast<int>(measure(chunk));
                    }
                    GdiFlush();
                    return std::vector<unsigned int>(bits, bits + 1024 * 64);
                };
                for (const auto* caption : captions) {
                    const std::string text(caption);
                    const auto baseline = raster(text);
                    check(measure(text) > 0 && std::isfinite(measure(text)), "caption has real GDI metrics");
                    const auto fitting = font_layout::Ellipsize(text, 1, measure(text) + 1, measure);
                    check(fitting == text && raster(fitting) == baseline,
                        "fitting text retains identical glyph pixels, including accents and chunk seams");
                    for (float baseWidth : {37.0f, 40.0f, 46.0f, 60.0f, 80.0f, 120.0f}) {
                        const float budget = baseWidth * uiScale;
                        const auto display = font_layout::Ellipsize(text, 1, budget, measure);
                        check(display.empty() || measure(display) + 1 <= budget,
                            "original-size glyphs and shadow stay inside the bound");
                        if (measure(text) + 1 <= budget)
                            check(display == text, "fitting text is never shortened");
                        else if (!display.empty())
                            check(display.size() >= 3 && display.substr(display.size() - 3) == "..." &&
                                text.compare(0, display.size() - 3, display, 0, display.size() - 3) == 0,
                                "overflow retains an intact source prefix and ellipsis");
                    }
                }
                if (weight == 500) for (const auto& caption : completeCaptions) {
                    const font_layout::Rectangle rect{caption.x * uiScale, caption.y * uiScale,
                        caption.width * uiScale, 16 * uiScale};
                    const auto band = field_caption_layout::DrawingBounds(caption.parent,
                        caption.control, rect, caption.width * uiScale,
                        caption.leftPadding * uiScale, caption.rightPadding * uiScale, uiScale);
                    const float budget = band.right - band.left;
                    const std::string text(caption.text);
                    const auto display = font_layout::Ellipsize(text, 1, budget, measure);
                    if (display != text)
                        std::fprintf(stderr, "incomplete caption '%s' scale %.2f budget %.2f width %.2f\n",
                            caption.text, uiScale, budget, measure(text));
                    check(display == text && raster(display) == raster(text),
                        "shipped field names remain complete with original native-sized glyphs");
                }
            }
            check(font_gdi::Release(api, dc, bitmap, font, bits, info), "GDI test resources release successfully");
        }
    }
    return failures;
}
