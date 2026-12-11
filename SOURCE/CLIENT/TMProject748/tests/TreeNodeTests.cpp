#include "../internal/core/TreeNode.h"

#include <cstdio>

namespace
{
struct DeletesPeer : TreeNode
{
    TreeNode* peer;
    explicit DeletesPeer(TreeNode* value) : TreeNode(1), peer(value) {}
    ~DeletesPeer() override { delete peer; }
};
}

int RunTreeNodeTests(int& checks)
{
    int failures = 0;
    const auto check = [&](bool pass, const char* label) {
        ++checks;
        if (!pass) {
            ++failures;
            std::fprintf(stderr, "FAIL TreeNode: %s\n", label);
        }
    };
    for (int cycle = 0; cycle < 64; ++cycle) {
        const auto before = TreeNode::DestructionCount();
        auto* owner = new TreeNode(0);
        auto* survivor = new TreeNode(2);
        auto* victim = new TreeNode(3);
        victim->AddChild(new TreeNode(4));
        survivor->AddChild(new TreeNode(5));
        owner->AddChild(survivor);
        owner->AddChild(victim);
        owner->AddChild(new DeletesPeer(victim));
        delete owner;
        check(TreeNode::DestructionCount() - before == 6,
            "nested sibling deletion destroys each attached node once");
    }
    {
        TreeNode owner(0);
        auto* survivor = new TreeNode(2);
        auto* victim = new TreeNode(3);
        auto* killer = new DeletesPeer(victim);
        owner.AddChild(survivor);
        owner.AddChild(killer);
        owner.AddChild(victim);
        const auto before = TreeNode::DestructionCount();
        delete killer;
        check(TreeNode::DestructionCount() - before == 2 && owner.m_pDown == survivor &&
            survivor->m_pTop == &owner && !survivor->m_pPrevLink && !survivor->m_pNextLink,
            "peer deletion repairs the parent's first child and survivor links");
    }
    {
        const auto before = TreeNode::DestructionCount();
        auto* owner = new TreeNode(0);
        auto* detached = new TreeNode(1);
        detached->AddChild(new TreeNode(2));
        owner->AddChild(new TreeNode(3));
        owner->AddChild(detached);
        detached->Unlink();
        delete owner;
        check(TreeNode::DestructionCount() - before == 2 && !detached->m_pTop &&
            !detached->m_pPrevLink && !detached->m_pNextLink && detached->m_pDown,
            "an unlinked subtree survives destruction of its previous parent");
        delete detached;
        check(TreeNode::DestructionCount() - before == 4,
            "the detached subtree still owns and destroys its descendants");
    }
    return failures;
}
