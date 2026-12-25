# Handoff: <short scope>

Updated: YYYY-MM-DD
Outcome: `complete | partial | blocked`
Evidence level: `IMPLEMENTED | STATICALLY VERIFIED | AUTOMATED TESTED | CLIENT-TESTED`
Observed HEAD: `<commit>`

## Objective and boundaries

State the required result and what this scope excludes.

## Acceptance criteria

```text
criterion | met, unmet or unverified | evidence
```

## Sources and artifacts

```text
artifact | role | verified hash or version
```

## Confirmed evidence

- Fact: source file, function or test, and date.

## Rejected hypotheses

- Hypothesis: evidence against it.

## Working tree and active files

- File: change of this scope, or preserved change of another owner.
- If `HEAD` or the tree differs in the next session, the current tree prevails.
  Update these assumptions. Do not reconstruct the recorded state.

## Last validation

```text
command:
result:
covered inputs and environment:
repeat only if:
```

## External actions

List actions with an unknown result and the identifier to query before a retry.
Write `None` when no such action exists.

## Next executable step

State the first concrete action of the next session.
For a blocker, name the missing evidence or access and the parts that can continue.
