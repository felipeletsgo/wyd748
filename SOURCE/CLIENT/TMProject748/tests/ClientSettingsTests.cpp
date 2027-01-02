#include "../internal/core/ClientSettings.h"
#include <chrono>
#include <cstdio>
#include <initializer_list>
#include <string>
#include <utility>

int RunClientSettingsTests(int& checks)
{
    int failures = 0;
    auto check = [&](bool condition, const char* name) {
        ++checks;
        if (!condition) { ++failures; std::printf("FAIL client settings: %s\n", name); }
    };

    ClientSettings defaults;
    check(defaults.focusedFps == 0 && defaults.idleFps == 15 && defaults.idleHideAmbient == 1 &&
        defaults.anisotropy == 4 && defaults.fieldCache == 4, "defaults match the approved plan");

    namespace fs = std::filesystem;
    const auto folder = fs::temp_directory_path() /
        ("wyd-settings-" + std::to_string(std::chrono::steady_clock::now().time_since_epoch().count()));
    if (!fs::create_directory(folder))
        return failures + 1;
    const auto local = (folder / "ClientSettings.txt").string();
    const auto seed = (folder / "template.txt").string();
    check(LoadInstalledClientSettings(local.c_str(), seed.c_str()).anisotropy == 4 && !fs::exists(local),
        "older installations without a template retain built-in defaults");
    std::ofstream(seed) << "IdleFps=15\nAnisotropy=8\nWeatherArea=16\n";
    const auto installed = LoadInstalledClientSettings(local.c_str(), seed.c_str());
    check(fs::exists(local) && installed.anisotropy == 8 && installed.weatherArea == 16,
        "first launch copies and reads the supplied settings");
    std::ofstream(local) << "IdleFps=31\nAnisotropy=2\n";
    check(LoadInstalledClientSettings(local.c_str(), seed.c_str()).idleFps == 31 &&
        LoadClientSettings(local.c_str()).anisotropy == 2, "existing personal settings survive startup");
    check(LoadInstalledClientSettings((folder / "absent" / "settings.txt").string().c_str(),
        seed.c_str()).weatherArea == 16, "a failed installation can use the template directly");
    fs::remove(local);
    fs::remove(seed);
    fs::remove(folder);

    ClientSettings s;
    check(ParseClientSettingsLine("IdleFps=20\n", s) && s.idleFps == 20, "key=value is read");
    check(ParseClientSettingsLine("  FocusedFps = 144\r\n", s) && s.focusedFps == 144, "spaces and CRLF are accepted");
    check(!ParseClientSettingsLine("# IdleFps=30", s) && s.idleFps == 20, "comments are ignored");
    check(!ParseClientSettingsLine("Unknown=1", s), "unknown keys are ignored");
    check(!ParseClientSettingsLine("IdleFps=", s) && s.idleFps == 20, "a missing value keeps the previous one");
    for (const char* invalid : {"IdleFps=20fps", "IdleFps=20.5", "IdleFps=999999999999999999999",
        "IdleFps=-999999999999999999999", "IdleFps=20 IdleFps=30"})
        check(!ParseClientSettingsLine(invalid, s) && s.idleFps == 20,
            "invalid integers preserve the previous setting");
    check(ParseClientSettingsLine("IdleFps=25 # light profile\r\n", s) && s.idleFps == 25,
        "integer values allow trailing comments");
    ParseClientSettingsLine("IdleFps=1", s);
    check(s.idleFps == 5, "idle cap is clamped to at least 5 FPS");
    ParseClientSettingsLine("IdleFps=0", s);
    check(s.idleFps == 0, "zero disables the idle cap");
    ParseClientSettingsLine("Anisotropy=6", s);
    check(s.anisotropy == 4, "anisotropy rounds down to a supported level");
    ParseClientSettingsLine("FieldCache=99", s);
    check(s.fieldCache == 16, "field cache is bounded");

    check(EffectiveAnisotropy(8, 16, true) == 8 && EffectiveAnisotropy(16, 4, true) == 4 &&
        EffectiveAnisotropy(8, 16, false) == 0 && EffectiveAnisotropy(0, 16, true) == 0,
        "anisotropy follows the device limit and support");

    check(FrameWaitMs(1000.0, -1.0, 15) == 0.0, "the first frame runs at once");
    check(FrameWaitMs(1000.0, 990.0, 0) == 0.0, "no cap never waits");
    const double wait = FrameWaitMs(1000.0, 990.0, 15);
    check(wait > 56.6 && wait < 56.7, "15 FPS waits for the rest of the 66.7 ms period");
    check(FrameWaitMs(1100.0, 990.0, 15) == 0.0, "a late frame runs at once");

    ClientSettings scale;
    check(scale.uiScale == 0.0f, "the interface scale is automatic by default");
    check(ParseClientSettingsLine("UIScale=1.5", scale) && scale.uiScale == 1.5f, "a fixed scale is read");
    for (const char* invalid : {"UIScale=Au", "UIScale=Aut", "UIScale=Automatic", "UIScale=Autojunk",
        "UIScale=nan", "UIScale=-nan", "UIScale=inf", "UIScale=-inf", "UIScale=1e99",
        "UIScale=1e-99", "UIScale=1.5px", "UIScale=1.5 2", "UIScale=", "UIScale=A"})
        check(!ParseClientSettingsLine(invalid, scale) && scale.uiScale == 1.5f,
            "invalid scale tokens preserve the previous setting");
    check(ParseClientSettingsLine("UIScale=1.25 # uniform\r\n", scale) && scale.uiScale == 1.25f,
        "numeric scales allow trailing comments");
    check(ParseClientSettingsLine("UIScale=aUtO\t# resolution\r\n", scale) && scale.uiScale == 0.0f,
        "the complete Auto token is case insensitive and allows comments");
    check(ParseClientSettingsLine("UIScale=Auto", scale) && scale.uiScale == 0.0f, "Auto selects the automatic scale");
    ParseClientSettingsLine("UIScale=9", scale);
    check(scale.uiScale == 4.0f, "the fixed scale is bounded");
    check(ResolveUIScale(0.0f, 800, 600) == 1.0f && ResolveUIScale(0.0f, 640, 480) == 1.0f,
        "800x600 and smaller keep the native size");
    check(ResolveUIScale(0.0f, 1024, 768) == 1.28f, "1024x768 uses the exact ratio");
    // Bottom bar widths in layout pixels: chat 311, center 185, skills 264 and
    // menu button 40. The center panel sits 4 pixels right of the middle.
    for (const auto& size : {std::pair{800u, 600u}, {1024u, 768u}, {1280u, 960u}, {1280u, 1024u}})
    {
        const float barScale = ResolveUIScale(0.0f, size.first, size.second);
        const float width = static_cast<float>(size.first);
        const float center = width * 0.5f - 185.0f * barScale * 0.5f + 4.0f * barScale;
        const float left = center - 311.0f * barScale;
        const float right = (width - 40.0f * barScale) - (center + (185.0f + 264.0f) * barScale);
        check(left >= 0.0f && left <= 1.0f && right >= -1.0f && right <= 1.0f,
            "the bottom bar fills the window width without gaps");
    }
    check(ResolveUIScale(0.0f, 1280, 1024) == 1.6f, "1280x1024 is limited by its width");
    check(ResolveUIScale(0.0f, 1920, 1080) == 1.8f, "1920x1080 is limited by its height");
    check(ResolveUIScale(1.5f, 1920, 1080) == 1.5f, "a fixed scale overrides the automatic one");
    check(ScaledFontSize(1.0f) == 13 && ScaledFontSize(1.8f) == 23, "the font follows the scale");
    check(ScaledFontSize(1.28f) == 16 && ScaledFontSize(4.0f / 3.0f) == 17 && ScaledFontSize(1.6f) == 21,
        "the exact interface ratio keeps the font size of its 0.05 step");
    check(FontTextureSizeFor(13) == 512 && FontTextureSizeFor(23) == 1024,
        "larger fonts use a wider glyph texture");

    ClientSettings weather;
    check(weather.weatherArea == 12, "rain and snow cover a 24x24 area by default");
    check(ParseClientSettingsLine("WeatherArea=3", weather) && weather.weatherArea == 6,
        "the weather area never shrinks below the classic size");

    g_ClientSettings = ClientSettings{};
    g_bIdleRenderProfile = true;
    check(IdleHidesAmbient(), "the idle profile hides ambient decoration by default");
    g_bIdleRenderProfile = false;
    check(!IdleHidesAmbient(), "the focused profile draws everything");
    return failures;
}
