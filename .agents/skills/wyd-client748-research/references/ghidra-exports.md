# Ghidra exports and caller searches

The [research method](research-method.md) decides when an export is necessary.
This reference covers the export modes, their validation, and their limits.

## Flow exports

When using `ExportWydFlow.java`, pass only the functions, vtable bases, and
slots that answer the record's question. The data window provides structural
context, but a slot's xrefs count as evidence only when the exact address was
also requested. Do not version a broad sweep merely to preserve future search
possibilities.

To search for computed virtual dispatch, use `virtualslot:<offset>` with a
hexadecimal offset, with or without the `0x` prefix. The report records each
matching `CALL [reg+offset]` and ends with `virtual_slot_search`, including
hits, candidates, and scanned instructions. The same offset occurs in vtables
of different classes: the instruction owner is not necessarily the receiver
owner. Before naming a class, prove the receiver register's origin, the
observed vptr, the vtable, and the lifecycle transition that makes the instance
reachable.

Headless Ghidra can catch a script exception and still exit with code `0`.
Validate every run using all three conditions: no `SCRIPT ERROR` in the log,
the expected SHA-256 on the `program` line, and the requested mode summary in
the TSV. Invalid arguments must produce `SCRIPT ERROR` and no accepted summary;
an exit code alone is not a test.

## Batch differential correlation

`ExportWydFingerprints.java` extracts byte, mnemonic, normalized-operand,
p-code, and CFG hashes for each function, along with strings, imports,
constants, and direct neighbors. Run it in separate read-only Ghidra projects
for the 7.48 binary and the exact candidate executable being compared. The export
must contain the program SHA-256; the correlator must also validate the
binaries when they are available.

`correlate_fingerprints.py` uses uniqueness, reciprocal best matches, margin,
and limited call-graph support. Interpret its classes as follows:

- `EXACT_MATCH`: a unique structural fingerprint or unique bytes, still
  subject to flow review;
- `STRONG_MATCH`: a unique candidate with stable signals and sufficient margin;
- `CANDIDATE`: useful for prioritizing manual analysis, not a behavior decision;
- `NO_MATCH`: no useful correlation; does not prove absence from the source.

Correlation narrows the search but does not prove semantics, ABI, receiver
type, ownership, reachability, or lifecycle. Review the root and relevant
neighbors in Ghidra before recording a name or promoting a record. Complete
exports are regenerable caches outside Git; version only focused excerpts
supporting a record's claims.

## Callers without a typed xref

When a function has no typed xref, use `pointers:<entry>` to find its raw
32-bit VA throughout loaded memory. Record the number of hits and classify
each slot in the project. Zero hits rule out only that literal representation;
they do not rule out a computed call, thunk, slot constructed at runtime, or
reference not yet materialized by analysis.

To distinguish the absence of a literal pointer from the absence of a direct
call, also use `relatives:<entry>`. This mode scans the decoded listing and
resolves only five-byte `CALL E8` and `JMP E9` instructions by their signed
`rel32` displacement. Validate the scanner with at least one known target in
the same binary. Zero hits rule out only those decoded branches; indirect
calls, unanalyzed regions, and runtime-computed targets remain open.

When an entry point has no xref, use `bodyrefs:<entry>` to find external xrefs
to any instruction in the function body, not just its entry. The report
separates `FLOW`, `DATA`, other types, and recognized thunks, and records the
immediately preceding instruction and its fallthrough. An external `FLOW`
xref or thunk may reveal another static entry; `DATA` xrefs forming internal
jump tables describe the switch CFG and are not callers. No `FLOW` or thunk
still does not rule out indirect calls or runtime-computed targets.

Use `rawrelatives:<entry>` to complete the listing scan: it examines every
byte of initialized executable blocks and resolves `E8/E9 rel32` candidates,
including in regions not yet decoded. Each hit is classified as `instruction`,
`data`, or `undefined` and requires Ghidra review. Zero hits rule out only
this encoding in the recorded blocks and bytes, not indirect calls, derived
targets, runtime-built tables, or memory absent from the analyzed program.

Run `bodyrefs` and `rawrelatives` against functions with known direct callers
in the same binary as positive controls. Record hits, candidates, bytes,
blocks, and errors. If the controls do not recover the expected entries, a
zero result for the target is invalid and cannot support a conclusion.
