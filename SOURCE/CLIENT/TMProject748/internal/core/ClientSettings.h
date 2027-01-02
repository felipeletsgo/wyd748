#pragma once

#include <cctype>
#include <cerrno>
#include <climits>
#include <cmath>
#include <cstdlib>
#include <cstring>
#include <filesystem>
#include <fstream>
#include <limits>

// Modern client options kept outside the native 7.48 config.txt, whose strict
// schema must stay byte-compatible with the original launcher. The file holds
// "Key=Value" lines; '#' starts a comment, unknown keys are ignored and
// values are clamped, so a missing or partial file keeps the defaults.
struct ClientSettings
{
    int focusedFps = 0;      // frame cap with focus; 0 = monitor refresh (VSync)
    int idleFps = 15;        // light profile cap: unfocused or minimized window
    int idleHideAmbient = 1; // light profile pauses ambient creatures and weather particles
    int anisotropy = 4;      // anisotropic filtering level: 0 (off), 2, 4, 8 or 16
    int fieldCache = 4;      // visited fields kept in memory; 0 disables the cache
    float uiScale = 0.0f;    // interface scale; 0 = automatic from the resolution
    int weatherArea = 12;    // rain/snow half size in world units; 6 = classic 7.48 area
};

constexpr const char* ClientSettings_Path = "ClientSettings.txt";

inline int ClampSetting(int value, int low, int high)
{
    return value < low ? low : (value > high ? high : value);
}

inline bool ClientSettingsValueEnds(const char* text)
{
    while (std::isspace(static_cast<unsigned char>(*text)))
        ++text;
    return *text == '\0' || *text == '#';
}

inline bool ParseClientSettingsLine(const char* line, ClientSettings& settings)
{
    if (!line)
        return false;
    while (*line == ' ' || *line == '\t')
        ++line;
    if (*line == '#' || *line == '\0' || *line == '\r' || *line == '\n')
        return false;

    char key[32]{};
    std::size_t length = 0;
    while (line[length] && line[length] != '=' && length + 1 < sizeof(key))
    {
        key[length] = line[length];
        ++length;
    }
    if (line[length] != '=')
        return false;
    const char* text = line + length + 1;
    while (length > 0 && (key[length - 1] == ' ' || key[length - 1] == '\t'))
        key[--length] = '\0';

    if (std::strcmp(key, "UIScale") == 0)
    {
        while (*text == ' ' || *text == '\t')
            ++text;
        if (_strnicmp(text, "Auto", 4) == 0 && ClientSettingsValueEnds(text + 4))
        {
            settings.uiScale = 0.0f;
            return true;
        }
        char* scaleEnd = nullptr;
        errno = 0;
        const float scale = std::strtof(text, &scaleEnd);
        if (scaleEnd == text || errno == ERANGE || !std::isfinite(scale) ||
            !ClientSettingsValueEnds(scaleEnd))
            return false;
        settings.uiScale = scale <= 0.0f ? 0.0f : (scale < 0.5f ? 0.5f : (scale > 4.0f ? 4.0f : scale));
        return true;
    }

    while (*text == ' ' || *text == '\t')
        ++text;
    char* end = nullptr;
    errno = 0;
    const long parsed = std::strtol(text, &end, 10);
    if (end == text || errno == ERANGE || parsed < INT_MIN || parsed > INT_MAX ||
        !ClientSettingsValueEnds(end))
        return false;
    const int value = static_cast<int>(parsed);

    if (std::strcmp(key, "FocusedFps") == 0)
        settings.focusedFps = value <= 0 ? 0 : ClampSetting(value, 10, 500);
    else if (std::strcmp(key, "IdleFps") == 0)
        settings.idleFps = value <= 0 ? 0 : ClampSetting(value, 5, 500);
    else if (std::strcmp(key, "IdleHideAmbient") == 0)
        settings.idleHideAmbient = value ? 1 : 0;
    else if (std::strcmp(key, "Anisotropy") == 0)
        settings.anisotropy = value >= 16 ? 16 : value >= 8 ? 8 : value >= 4 ? 4 : value >= 2 ? 2 : 0;
    else if (std::strcmp(key, "FieldCache") == 0)
        settings.fieldCache = ClampSetting(value, 0, 16);
    else if (std::strcmp(key, "WeatherArea") == 0)
        settings.weatherArea = ClampSetting(value, 6, 20);
    else
        return false;
    return true;
}

inline ClientSettings LoadClientSettings(const char* path)
{
    ClientSettings settings;
    if (!path)
        return settings;
    std::ifstream file(path);
    if (!file)
        return settings;

    char line[160]{};
    for (;;)
    {
        if (file.getline(line, sizeof(line)))
            ParseClientSettingsLine(line, settings);
        else if (file.eof() || file.bad())
            break;
        else
        {
            // Ignore the entire overlong record, including a partial setting.
            file.clear();
            file.ignore((std::numeric_limits<std::streamsize>::max)(), '\n');
        }
    }
    return settings;
}

// The launcher updates only the template. Never replace a player's settings.
inline ClientSettings LoadInstalledClientSettings(const char* path = ClientSettings_Path,
    const char* defaults = "Defaults/ClientSettings.txt")
{
    std::error_code error;
    std::filesystem::copy_file(defaults, path, std::filesystem::copy_options::skip_existing, error);
    if (error && !std::filesystem::exists(path, error) && !error)
        return LoadClientSettings(defaults);
    return LoadClientSettings(path);
}

// Loaded once at startup (wWinMain) before the device is created.
inline ClientSettings g_ClientSettings;

// True while the current frame uses the light profile (window unfocused or
// minimized). Set by NewApp::Run before each frame.
inline bool g_bIdleRenderProfile = false;

inline bool IdleHidesAmbient()
{
    return g_bIdleRenderProfile && g_ClientSettings.idleHideAmbient != 0;
}

// Interface scale for a WxH back buffer. Automatic mode keeps the 800x600
// layout proportions: the smaller of W/800 and H/600, never below 1. The
// exact ratio lets the bottom bar reach both window edges at 4:3 sizes.
inline float ResolveUIScale(float setting, unsigned int width, unsigned int height)
{
    if (setting > 0.0f)
        return setting;
    if (width == 0 || height == 0)
        return 1.0f;
    const float byWidth = static_cast<float>(width) / 800.0f;
    const float byHeight = static_cast<float>(height) / 600.0f;
    float scale = byWidth < byHeight ? byWidth : byHeight;
    if (scale < 1.0f)
        scale = 1.0f;
    if (scale > 4.0f)
        scale = 4.0f;
    return scale;
}

// Font pixel height for the scale: 13 px at 1.0, as FUN_0042ced1 uses. The
// 0.05 steps keep 16 px at 1024x768; 17 px cuts the widest names.
inline int ScaledFontSize(float scale)
{
    const float step = static_cast<float>(static_cast<int>(scale * 20.0f + 0.0001f)) / 20.0f;
    const int size = static_cast<int>(13.0f * step + 0.5f);
    return size < 13 ? 13 : size;
}

// Width of the per-text glyph texture; 44 characters must fit one line.
inline int FontTextureSizeFor(int fontSize)
{
    return fontSize > 20 ? 1024 : 512;
}

// Anisotropy level actually used: the setting clamped to the device limit,
// or 0 (plain linear filtering) when disabled or unsupported.
inline int EffectiveAnisotropy(int setting, unsigned int deviceMax, bool deviceSupports)
{
    if (setting < 2 || !deviceSupports || deviceMax < 2)
        return 0;
    return setting > static_cast<int>(deviceMax) ? static_cast<int>(deviceMax) : setting;
}

// Milliseconds to wait before the next frame may start under an FPS cap.
// cap <= 0 or no previous frame means "run now".
inline double FrameWaitMs(double nowMs, double lastFrameStartMs, int cap)
{
    if (cap <= 0 || lastFrameStartMs < 0.0)
        return 0.0;
    const double due = lastFrameStartMs + 1000.0 / cap;
    return due > nowMs ? due - nowMs : 0.0;
}
