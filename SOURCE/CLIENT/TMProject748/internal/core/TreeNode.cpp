#include "pch.h"
#include "TreeNode.h"
#include "TreeAttachment.h"

unsigned int TreeNode::s_cameraSectors[kAllSectors]{ ~0u, ~0u, ~0u, ~0u, ~0u, ~0u, ~0u, ~0u, ~0u };

bool TreeNode::InCameraSector(int sectors) const
{
	return m_dwKey == ~0u || s_viewSectors.Contains(m_dwKey) ||
		std::find(s_cameraSectors, s_cameraSectors + sectors, m_dwKey) != s_cameraSectors + sectors;
}

bool TreeNode::ViewSectors::Contains(unsigned int key) const
{
	const int column = static_cast<int>(key & 0xFFFF) - x;
	const int row = static_cast<int>(key >> 16) - y;
	return column >= 0 && column < kViewSectors && row >= 0 && row < kViewSectors && shown[row][column];
}

TreeNode::TreeNode(unsigned int id)
{
	m_pTop = nullptr;
	m_pPrevLink = nullptr;
	m_pNextLink = nullptr;
	m_pDown = nullptr;
	m_cDeleted = 0;
	m_dwKey = -1;
	m_pOwner = nullptr;
	m_dwID = id;
}

TreeNode::~TreeNode()
{
	++s_destructionCount;
	// A child destructor can also remove a sibling. Read the live head again.
	while (m_pDown)
		delete m_pDown;

	if (m_pPrevLink)
		m_pPrevLink->m_pNextLink = m_pNextLink;

	if (m_pNextLink)
		m_pNextLink->m_pPrevLink = m_pPrevLink;

	if (m_pTop)
	{
		if (m_pTop->m_pDown == this)
		{
			m_pTop->m_pDown = m_pNextLink;

			if (m_pNextLink)
				m_pNextLink->m_pTop = m_pTop;
		}

		m_pTop = nullptr;
	}
}

int TreeNode::OnPacketEvent(unsigned int dwCode, char* buf)
{
	return 0;
}

int TreeNode::OnMouseEvent(unsigned int Flags, unsigned int wParam, int xp, int yp)
{
	return 0;
}

int TreeNode::OnKeyDownEvent(unsigned int iKeyCode)
{
	return 0;
}

int TreeNode::OnKeyUpEvent(unsigned int iKeyCode)
{
	return 0;
}

int TreeNode::OnCharEvent(char iCharCode, int lParam)
{
	return 0;
}

int TreeNode::FrameMove(unsigned int dwServerTime)
{
	return 1;
}

int TreeNode::Render()
{
	return 1;
}

void TreeNode::RestoreDeviceObjects()
{
}

void TreeNode::AddChild(TreeNode* pChild)
{
	if (!tree_attachment::CanAdopt(this, pChild) || pChild->m_pTop == this)
		return;
	pChild->Unlink();
	pChild->m_pTop = this;
	pChild->m_pNextLink = m_pDown;

	m_pDown = pChild;

	if (pChild->m_pNextLink)
		pChild->m_pNextLink->m_pPrevLink = pChild;
}

void TreeNode::AddChild(TreeNode* pChild, unsigned int id, unsigned int key)
{
	if (!tree_attachment::CanAdopt(this, pChild))
		return;
	AddChild(pChild);
	pChild->m_dwID = id;
	pChild->m_dwKey = key;
}

void TreeNode::SetPrevNode(TreeNode* pPrev)
{
	if (pPrev == this || !tree_attachment::CanAdopt(m_pTop, pPrev))
		return;
	pPrev->Unlink();
	pPrev->m_pTop = m_pTop;
	pPrev->m_pNextLink = this;

	// The first child has no previous sibling.
	if (m_pPrevLink)
		m_pPrevLink->m_pNextLink = pPrev;

	pPrev->m_pPrevLink = m_pPrevLink;

	m_pPrevLink = pPrev;

	if (m_pTop && m_pTop->m_pDown == this)
		m_pTop->m_pDown = pPrev;
}

void TreeNode::SetNextNode(TreeNode* pNext)
{
	if (pNext == this || !tree_attachment::CanAdopt(m_pTop, pNext))
		return;
	pNext->Unlink();
	pNext->m_pTop = m_pTop;

	pNext->m_pPrevLink = this;
	pNext->m_pNextLink = m_pNextLink;

	// Keep the old next sibling's back link on the inserted node.
	if (m_pNextLink)
		m_pNextLink->m_pPrevLink = pNext;

	m_pNextLink = pNext;
}

void TreeNode::Unlink()
{
	if (m_pPrevLink)
		m_pPrevLink->m_pNextLink = m_pNextLink;
	if (m_pNextLink)
		m_pNextLink->m_pPrevLink = m_pPrevLink;
	if (m_pTop && m_pTop->m_pDown == this)
	{
		m_pTop->m_pDown = m_pNextLink;
		if (m_pNextLink)
			m_pNextLink->m_pTop = m_pTop;
	}
	m_pTop = nullptr;
	m_pPrevLink = nullptr;
	m_pNextLink = nullptr;
}

void TreeNode::AddChildWithKey(TreeNode* node, unsigned int Key)
{
	TreeNode* n = FindNodeWithKey(Key);

	if (n)
		n->AddChild(node, 0, Key);
	else
		AddChild(node, 0, Key);
}

TreeNode* TreeNode::FindNodeWithKey(unsigned int Key)
{
	TreeNode* n;

	for (n = m_pDown; n && n->m_dwKey != Key; n = n->m_pNextLink);

	return n;
}

void TreeNode::DeleteOwner(TMObject* pOwner)
{
	tree_attachment::ClearOwner(this, pOwner);
}
