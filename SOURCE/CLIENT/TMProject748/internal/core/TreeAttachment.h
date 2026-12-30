#pragma once

namespace tree_attachment
{
    enum class Walk { Descend, SkipChildren, Stop };

    // Visit the root and then its descendants, parents first, without call stack.
    // The walk does not leave this subtree. It returns true when a visitor stops it.
    // It does not read the tree after a stop, because the visitor can retire it.
    template<class Node, class Visit>
    bool WalkTree(Node* root, Visit visit)
    {
        Node* node = root;
        while (node)
        {
            const Walk next = visit(node);
            if (next == Walk::Stop) return true;
            if (next == Walk::Descend && node->m_pDown)
            {
                node = static_cast<Node*>(node->m_pDown);
                continue;
            }
            while (node && node != root && !node->m_pNextLink) node = static_cast<Node*>(node->m_pTop);
            if (!node || node == root) break;
            node = static_cast<Node*>(node->m_pNextLink);
        }
        return false;
    }

    // Deleted nodes and their children do not receive the event.
    // The first node that answers 1 stops it.
    template<class Node, class Send>
    void SendEvent(Node* root, Send send)
    {
        WalkTree(root, [&](Node* node) {
            if (node->m_cDeleted) return Walk::SkipChildren;
            return send(node) == 1 ? Walk::Stop : Walk::Descend;
        });
    }

    // The visitor may update payload, but must not change the tree links.
    template<class Node, class Visit>
    void ForEachDescendant(Node* root, Visit visit)
    {
        WalkTree(root, [&](Node* node) {
            if (node != root) visit(node);
            return Walk::Descend;
        });
    }

    template<class Node, class Owner>
    void ClearOwner(Node* root, Owner* owner)
    {
        ForEachDescendant(root, [owner](Node* node) {
            if (!owner || node->m_pOwner == owner) node->m_pOwner = nullptr;
        });
    }

    template<class Node>
    bool CanAdopt(const Node* parent, const Node* child)
    {
        if (!child || parent == child) return false;
        const Node* slow = parent;
        const Node* fast = parent;
        for (const Node* ancestor = parent; ancestor; ancestor = ancestor->m_pTop)
        {
            if (ancestor == child) return false;
            slow = slow ? slow->m_pTop : nullptr;
            fast = fast && fast->m_pTop ? fast->m_pTop->m_pTop : nullptr;
            if (slow && slow == fast) return false;
        }
        return true;
    }
}
