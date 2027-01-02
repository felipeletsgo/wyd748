#pragma once

#include "Structures.h"
class TMObject;
class TreeNode
{
public:
	TreeNode(unsigned int id);
	static unsigned long long DestructionCount() { return s_destructionCount; }
	virtual ~TreeNode();
	virtual int OnPacketEvent(unsigned int dwCode, char* buf);
	virtual int OnMouseEvent(unsigned int Flags, unsigned int wParam, int xp, int yp);
	virtual int OnKeyDownEvent(unsigned int iKeyCode);
	virtual int OnKeyUpEvent(unsigned int iKeyCode);
	virtual int OnCharEvent(char iCharCode, int lParam);
	virtual int FrameMove(unsigned int dwServerTime);
	virtual int Render();
	virtual void RestoreDeviceObjects();

	void AddChild(TreeNode* pChild);
	void AddChild(TreeNode* pChild, unsigned int id, unsigned int key);
	void SetPrevNode(TreeNode* pPrev);
	void SetNextNode(TreeNode* pNext);
	// Removes this node (and its subtree) from its parent without deleting it.
	void Unlink();
	void AddChildWithKey(TreeNode* node, unsigned int Key);
	TreeNode* FindNodeWithKey(unsigned int Key);
	void DeleteOwner(TMObject* pOwner);
	// A node without a sector key is always near.
	bool InCameraSector(int sectors = kNearSectors) const;

 public:
	TreeNode* m_pTop;
	TreeNode* m_pPrevLink;
	TreeNode* m_pNextLink;
	TreeNode* m_pDown;
	char m_cDeleted;
	unsigned int m_dwKey;
	TMObject* m_pOwner;
	unsigned int m_dwID;

public:
	// Map sectors around the camera. The first four are the nearest.
	static constexpr int kNearSectors = 4;
	static constexpr int kAllSectors = 9;
	static unsigned int s_cameraSectors[kAllSectors];
	// In the field, each map sector in the camera view is also near.
	static constexpr int kSectorSize = 32;
	static constexpr int kViewSectors = 11;
	struct ViewSectors
	{
		int x{};
		int y{};
		bool shown[kViewSectors][kViewSectors]{};
		bool Contains(unsigned int key) const;
	};
	inline static ViewSectors s_viewSectors;
private:
	inline static unsigned long long s_destructionCount = 0;
};
