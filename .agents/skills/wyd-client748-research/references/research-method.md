# 7.48 client research method

## Sources and limits

To understand work already implemented, first read the current source and its
diff; they reveal what actually needs a decision. For native parity claims,
consult these sources in order:

1. The historical `WYD.exe` with a confirmed hash and its Ghidra project;
2. The 7.48 assets actually consumed;
3. The current WYD-Go protocol and behavior;
4. The current buildable source, treated as a candidate implementation;
5. TMProject and guides as secondary semantic references. External legacy
   projects provide historical provenance, never parity authority. When data
   or behavior has already been independently validated in the real 7.48
   runtime, that 7.48 validation is reusable evidence.

The exported `.c` corpus supports bulk search but loses important information:
data xrefs, indirect calls, types, stack details, structures, and part of the
call graph. A missing textual occurrence does not prove there is no caller.
Resolve the question in the Ghidra project before promoting a record to
`TRACED`.

## Decision modes

- `PARIDADE_NATIVA`: the native client determines behavior; the record measures
  how well that behavior is understood.
- `MODERNIZACAO_COMPATIVEL`: the source may use a better internal structure;
  investigate only the native boundaries that must remain equivalent.
- `EXTENSAO_COORDENADA`: client and server define a new contract. Ghidra helps
  locate integration points and collisions, not prove an absent feature.

A `LOCATED` record blocks only the native claim that depends on it. Do not use
native research maturity to approve or reject an extension. Preserve existing
code and assets until concrete incompatibility is demonstrated.

## Flow boundary

Start with a transition that has observable input and output. Useful examples:

- Received bytes -> validated packet -> handler -> updated HUD;
- Slot click -> selection/drag -> sent intent -> received rollback;
- Login packet -> created scene -> bound resources -> active world;
- Key press -> toggled UI root -> changed focus -> destroyed window;
- Received affect -> local state -> rendered effect -> expiration/removal.

Avoid titles based on a file (`TMFieldScene.cpp`) or a broad feature
(`inventory`). A file contains many flows, and a flow spans files.

## Native evidence collection

Reuse records and exports that already support the decision with a valid
identity. The queries below address concrete gaps; they are not a checklist
to repeat every export mode in every investigation. Record the question and
stop collecting when the transition reaches the required adaptation gate.

For each entry point not yet proven:

1. Record the address, current name, inferred signature, and calling convention;
2. Record direct callers, relevant indirect xrefs, and why the entry is reached;
3. Record callees that mutate state, send network data, load resources, or alter
   lifecycle;
4. Identify globals read or written and pointer ownership;
5. Describe preconditions, success branches, rejection, teardown, and retry;
6. Record constants, strings, IDs, opcodes, and layouts only with context;
7. If an export times out, retry a focused export with a longer timeout. If it
   still fails, inspect the function in the project or record the gap. Never
   infer the missing block or repeat the same timeout unchanged.

Classify provider and execution failures separately from code evidence. Treat
`resource_constraint`, `provider_unavailable`, `spawn EPERM`, `EACCES`, missing
facets and provider timeouts as tooling limitations. They do not prove absent
functions, callers, xrefs or runtime behavior. Record the provider error,
command shape, attempt count and next bounded method in the research receipt.
After two attempts without new evidence, change the method or record the
limitation; do not broaden the query unchanged.

Read [Ghidra exports](ghidra-exports.md) only when you run or interpret an export,
a fingerprint correlation, or a caller search.

An address without a module and hash is not stable. For a crash, record the
module, loaded base, RVA, preferred VA, and invalid pointer.

## Wire and ABI

A wire record must contain:

- Direction (`C->S`, `S->C`, or local);
- Opcode and total size;
- Header, offsets, widths, signedness, and packing;
- Native constructor/emitter and consumer;
- Any larger final packet embedding the struct;
- The `internal/wire` equivalent and server input validation;
- A byte-for-byte corpus or test that makes the conclusion falsifiable.

A `static_assert` table in the candidate source protects the current
implementation but does not, by itself, prove a layout came from 7.48.

## UI, input, and rendering

Record together:

- Resource file, materialized root, and child IDs;
- Construction function and initial state;
- Binding in the candidate source;
- Mouse/key input and hit testing;
- Open/close callback and visibility condition;
- Ownership, focus, teardown, and access while closed;
- Resolution and scale used for comparison;
- Assets, texture, mesh, blend/depth, and draw order when visual.

A missing modern control may be `nullptr`; prove its callers and preserve the
main transition. Do not fabricate an ID merely to satisfy 7.59 topology. The
control can be materialized as a deliberate extension when its resource,
binding, input, ownership, and teardown are implemented and tested.

## Delta matrix

Compare by claim, not by entire file:

| Claim | Native 7.48 | Current source | TMProject | WYD-Go | Decision |
| --- | --- | --- | --- | --- | --- |
| Behavior/layout | Evidence | Implementation | Origin/risk | Contract | Port/keep/modernize/extend/remove/unconfirmed |

Use these classes:

- `CONFIRMED`: supported by reproducible primary evidence;
- `PROBABLE`: several consistent clues, but one link is still missing;
- `HYPOTHESIS`: a search candidate, never a contract;
- `REJECTED`: contradicted by stronger evidence.

## Review and promotion

Before promoting a native record:

1. Run `validate_research.py` on the changed record batch before accepting
   promotion; one final run may cover several records;
2. Confirm that relevant entries, callers, and callees have enough Ghidra
   evidence for the claim. Reopen only links not yet proven or invalidated;
   do not repeat full inspections already completed in this session;
3. Confirm that the recorded fingerprint still matches. Recalculate the hash
   only if path, size, or mtime changed, or if the record cannot otherwise
   identify the binary;
4. Ensure gaps and unconfirmed claims were not used to make the decision;
5. Record reproducible tests and the actual validation state.

`CLIENT_TESTED` requires running the affected flow in the identified built
candidate (normally installed as `SOURCE/CLIENT/client748/WYD.exe`), with its path
and SHA-256 recorded. A build, isolated startup, or an older `project.exe` is
insufficient. Respect blocked visual testing; preserve the pending gate instead
of silently installing or launching a replacement.

For lifecycle records at `TRACED`, `CONTRACT`, or `CLIENT_TESTED`, the validator
requires verifiable content for observable entry, transition matrix,
vtables/vptrs/receivers, ownership, partial failure, cleanup/teardown,
shutdown, and logout/relogin. When an item truly does not apply, record
`N/A:` with a reason; an empty marker does not close the gate.
