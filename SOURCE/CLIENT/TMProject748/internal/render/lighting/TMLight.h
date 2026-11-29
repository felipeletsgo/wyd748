#pragma once

#include "TreeNode.h"
#include "Structures.h"

class RenderDevice;

// A map light supplies terrain color and a visible point light each frame.
class TMLight : public TreeNode
{
public:
	TMLight(WydColorValue col, int bEnable, float range);
	static void BeginFrame();
	static bool PublishFrame(RenderDevice& renderer);

	virtual void InitPosition(float fX, float fY, float fZ);
	int FrameMove(unsigned int dwServerTime) override;
	virtual int IsVisible();

public:
	float m_fRadius;
	int m_bEnable;
	int m_bVisible;
	WydLight m_Light;
	TMVector2 m_vecPosition;

	static unsigned int m_selectionLightCount;
};
