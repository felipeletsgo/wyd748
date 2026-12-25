---
name: wydgo748-feature
description: Implement or review WYD-Go 7.48 server behavior and integrated native DX11 client contracts; skip for documentation or organization without functional changes.
---

# WYD-Go 7.48 feature

Use this skill for Go server behavior or a feature connecting `SOURCE/SERVER/` and `SOURCE/CLIENT/`.
Skip it for documentation, organization, and isolated asset changes.

## Authority

- For native server logic, read references/decompilacao server/dlls/rea-analysis/README.md first.
- Reuse its maps, coverage, and saved evidence before new REA queries.
- Treat supplied server decompilation as primary server evidence and W2PP as secondary.
- Treat TMProject 7.69 as secondary evidence, not 7.48 contract proof.
- Use wyd-client748-research only for an affected legacy client boundary or parity claim.
- Never port later TMProject behavior to 7.48 without evidence.

The client sends intentions and displays state.
The server validates identity, permissions, rules, resources, cooldowns, collisions, and transitions.
The server persists authoritative state and sends snapshots or deltas.
Never trust client-provided position, item, damage, skill, or balance values.

## Route

1. Classify the delta as PARIDADE_NATIVA, MODERNIZACAO_COMPATIVEL, or EXTENSAO_COORDENADA.
2. Locate the live flow with rg from packet or input through state, persistence, and response.
3. For a defect, [reproduce it first](#correct-a-defect).
4. Define admission, reservations, rejection, indeterminate quarantine, concurrency, partial failure, and lifecycle for the affected path.
5. Check channel ownership and `RuntimeID` boundaries across both clustered and standalone topologies.
6. For extensions, define format, version/capability, IDs, validation, fallback, and both contracts.
7. Make the smallest patch; do not refactor unrelated code.

Trace conversions where representations can diverge, including canonical/wire IDs, stats, items, visuals, coordinates, channel IDs, and `RuntimeID`.
Read only the relevant section of the topic references.

## Correct a defect

1. Write a test that fails for the reported cause. If automation cannot reproduce it, record the manual reproduction or the gap.
2. State the violated invariant and the root cause. Keep a hypothesis separate from a confirmed cause.
3. Search for the same cause in parallel paths before the patch:
   - other callers, handlers, timers, and administrative actions that reach the state;
   - synchronous and critical variants of the operation;
   - the matching operation of another service, script, channel, or room type.
4. Correct each confirmed path in scope. Report the others with file and line.
5. Confirm that the new test passes, and that it fails without the correction.
   Use a temporary edit or a Go overlay in ignored `build/<task>/`. Never discard pending work for this check.
6. If the correction changes an expected result in another test or simulation, explain why the old expectation was wrong.

## Validation

- Select the package, consumers, and focused tests from AGENTS.md.
- Ensure filtered tests execute cases. For a simulation, check that it made the expected writes.
- State what a fake store, clock, or container cannot show. Cover that limit elsewhere or record it.
- For a durable mutation, cover the applicable [failure sequences](references/repository-contracts.md#failure-sequences).
- Use full Go suite and vet only for shared or cross-cutting changes.
- If both projects change, validate both; server tests do not validate client parsing, rendering, or UI.
- For native Direct3D 11 rendering or launcher changes, run the WARP render/scene or launcher gates in [client-dx11.md](references/client-dx11.md).
- Cover the failure-relevant lifecycle: owner/observer state, removal, teardown, visibility, rollback, and repetition.
- Record unavailable client execution as pending; WARP checks do not establish physical-GPU `CLIENT-TESTED`.
- Keep active changes in `SOURCE/CLIENT/` and `SOURCE/SERVER/`; do not overwrite `references/client748/`.
- Use wyd-release separately for packaging, publication, activation, or deployment.

## Independent review

Changes to durable mutations, value flows, or concurrency need a review by an agent that did not write them.
Prefer a different model. Follow the [review procedure](references/audit.md#independent-review-of-a-change).
If no reviewer is available or authorized, report the review as pending.

## References

- Server contracts: [emulator-contracts.md](references/emulator-contracts.md)
- Cross-project contracts: relevant sections of [repository-contracts.md](references/repository-contracts.md)
- Native Direct3D 11 client and launcher: [client-dx11.md](references/client-dx11.md)
- Legacy UI: [client-ui-748.md](references/client-ui-748.md)
- Native client evidence: [ghidra-client748.md](references/ghidra-client748.md)
- Audits and reviews: [audit.md](references/audit.md)
- Continuation: [session-continuity.md](references/session-continuity.md)
