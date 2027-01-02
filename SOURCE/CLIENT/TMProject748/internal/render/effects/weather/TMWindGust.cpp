#include "pch.h"
#include "TMWindGust.h"
#include "FieldAmbience.h"
#include "TMGlobal.h"
#include "../../d3d11/FrameRenderer11.h"

TMWindGust::TMWindGust(int index, float size, int texture) :
    m_index(index),
    m_size(size),
    m_texture(texture)
{
}

int TMWindGust::IsVisible()
{
    return m_bVisible = m_bShow; // The layer is on the screen, not in the world.
}

int TMWindGust::Render()
{
    if (g_bHideEffect == 1 || !IsVisible() || !g_pDevice || !g_pTextureManager)
        return 1;
    if (auto* renderer = g_pDevice->NativeFrame())
    {
        const auto frame = field_ambience::Gust(m_index, m_size, m_age, RenderDevice::UiPx(1.0f));
        renderer->DrawScreenEffect(m_texture, frame.quad,
            {frame.color, textured_draw11::Blend::Alpha, textured_draw11::Sampling::LinearWrap}, *g_pTextureManager);
    }
    return 1;
}

int TMWindGust::FrameMove(unsigned int dwServerTime)
{
    const auto age = m_ageClock.Advance(g_pTimerManager ? g_pTimerManager->GetServerTime() : dwServerTime);
    if (age > field_ambience::GustLife(m_index))
    {
        m_bShow = m_bVisible = 0;
        g_pObjectManager->DeleteObject(this);
        return 1;
    }
    m_age = static_cast<unsigned int>(age);
    return 1;
}
