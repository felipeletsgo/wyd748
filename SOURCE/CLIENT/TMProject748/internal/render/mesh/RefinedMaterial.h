#pragma once

// Native 7.48 FUN_004C3A1B darkens a refined skin before the glow texture is
// added. Without this step the glow washes out the base metal.
namespace refined_material {
template <class Material>
void Attenuate(Material& material, int level, int legend)
{
    if (level <= 0)
        return;
    auto& diffuse = material.Diffuse;
    const auto divide = [&diffuse](float red, float green, float blue)
    {
        diffuse.r /= red;
        diffuse.g /= green;
        diffuse.b /= blue;
    };

    divide(3.0f, 3.4f, 3.8f);
    material.Ambient = material.Specular = diffuse;
    if (level <= 6)
        return;
    if (legend == 4 && level < 10)
    {
        divide(2.0f, 2.4f, 2.8f);
        material.Ambient = diffuse;
        return;
    }
    divide(4.0f, 4.4f, 4.8f);
    material.Ambient.r = diffuse.r / 1.3f;
    material.Ambient.g = diffuse.g / 1.3f;
    material.Ambient.b = diffuse.b / 1.3f;
}
}
