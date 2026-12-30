# WYD-Go repository rules

This is the only active repository rule file.
Keep the root `CLAUDE.md` as an import of this file.
Do not add rule files inside source trees.
Keep procedures and examples in linked documents or skills.
Treat archived instructions as historical documentation.
Use [agent environments](DOCS/agent-environments.md) for environment guidance.

## Fast task routing

Read only the files and excerpts required for the current task.
Read this file and each selected skill entrypoint once per turn.
Reuse verified context, evidence, and existing tests.

| Task | Read | Skip |
| --- | --- | --- |
| Answer or inspection | Requested files | Skills and product builds |
| Rules, docs, or skills | `repo-architecture`, affected references | Product builds and runtime checks |
| Go or integrated feature | `wydgo748-feature`, affected topic references | Full research corpus |
| Legacy client contract | `wyd-client748-research`, required evidence references | Catalog when a valid seed exists |
| Native census or root selection | `wyd-client748-catalog`, catalog strategy when needed | Full adaptation procedure |
| Client assets | `wyd-client748-assets`, research only for an affected legacy boundary | Unrelated asset or UI references |
| Publication or deployment | `wyd-release`, affected DOCS sections, used scripts | Feature and research skills unless required |

Do not turn a one-off failure into a permanent procedure.

## Language and writing

- Write identifiers and engineering prose in English.
- Use ASD-STE100 vocabulary, active voice, and imperative instructions.
- Keep plans and reports concise. Keep instructions under 20 words and descriptions under 25 words when practical.
- Support English (`EN`) and Brazilian Portuguese (`PT`) in changed product content.
- Use locale resources and English fallback; never derive channel or citizenship from language.
- Translate only changed sections of legacy engineering prose.
- Preserve protocol bytes, resource IDs, persisted values, and established identifiers.
- Check locale keys, encoding, placeholders, layout, fallback, selection, and actual coverage.

## Layout and ownership

- Build the Go server as an executable. Run it from `SOURCE/SERVER/`.
- Do not patch or deliver historical binaries.
- Keep active source roots limited to `SOURCE/CLIENT/` and `SOURCE/SERVER/`.
- Keep the adapted C++ client and runtime assets under `SOURCE/CLIENT/`.
- Keep authoritative game state and tests under `SOURCE/SERVER/`.
- Keep release candidates under `RELEASE/` and generated build data under `build/temporary/`.
- Support only the Windows Win32 native Direct3D 11 client. Do not add OpenGL or Linux client ports. Preserve Direct3D 9 under `references/` only.
- Keep the active launcher in `SOURCE/CLIENT/NativeLauncher/`. Treat `SOURCE/CLIENT/WYDLauncher/` as retired.
- Validate client intentions on the server with versioned, testable contracts.
- Keep durable documentation in `DOCS/`, indexed by `DOCS/README.md` and its map.
- Use the [documentation organization](DOCS/README.md#organization) and the [topic catalog](DOCS/documentation-catalog.json).
- Update the canonical owner in place. Link to its section from other documents.
- Update procedures and contracts in the same change as their implementation.
- Update bug disposition and evidence in the bug register in the same change as the correction.
- Record deployment and launch gates in current state. Put dated evidence in the owning history.
- Mark retired documents historical and link their current owner. Use current documents for task routing.
- Keep skills in `.agents/skills/`, evidence in `.agents/research/`, and handoffs in `.agents/handoffs/`.
- For native server work, read `references/decompilacao server/dlls/rea-analysis/README.md` first.
- Keep `references/` local-only and preserve original binaries and third-party sources.
- Keep native inputs and raw native server REA under `references/`. Record decisions and proof limits in the owning evidence record.
- Use Docker, Railway, or external deployment manifests only when requested.

## Compatibility and evidence

- Classify each functional change once: `PARIDADE_NATIVA`, `MODERNIZACAO_COMPATIVEL`, or `EXTENSAO_COORDENADA`.
- Use native 7.48 evidence before claiming legacy parity; reuse valid records for unchanged contracts.
- Do not require native equivalents for new coordinated contracts or internal compatible changes.
- Keep catalog entries distinct from `CLIENT_TESTED` execution evidence.
- Enforce channel ownership first across clustered and standalone topologies. Within a channel, use `RuntimeID` to separate public and private spaces.
- Keep client 7.48 and server 7.59 evidence separate.
- Document account, guild, and persistence coordination as shared only where the contract defines it.
- Stage durable economy, guild, and instance mutations through critical persistence. Confirm success after acknowledgement. Quarantine indeterminate errors.
- Use paired measurements before adding persistent hot-path caches or indexes.
- Distinguish source, built, installed, published, active, and gameplay evidence.
- Do not invent missing recipes, probabilities, timers, rewards, or descriptive text.

## Work and authorization

- Before nontrivial work, check the branch, `HEAD`, `git status --short`, and the scoped diff once.
- Define packets, state, validation, failures, lifecycle, and ownership before cross-project UI or effects.
- Reproduce a defect before the correction. Check parallel paths for the same cause.
- Implement only changes required to resolve the problem. Preserve unrelated dirty files.
- After two attempts without new evidence, change the method or report the blocker.
- Preserve bounded failure diagnostics with exit status and causal error.
- Separate an environment failure from a test failure. Neither is a pass.
- Keep diagnosis and review read-only for product code. Correct verified documentation drift.
- Preserve dated evidence; mark superseded status and link the current record.
- A correction does not authorize publication, restart, commit, push, or security changes.
- Never guess credentials, disable host verification, or change firewalls to bypass refusal.
- Install each verified client build in `SOURCE/CLIENT/client748/` for local testing.
- Require authorization to launch the game or replace another installation.

## Client admission

- Treat every published client patch as mandatory.
- Raise `ClientBuildContract.h` revision and `client_build.go` minimum together.
- Set both to the last published revision plus one in the first commit for the next patch.
- Keep that revision across commits for the same unpublished patch.
- Publish and verify the patch before activating a server release that requires it.
- Require explicit restart or reload authority for activation.
- Never lower or reuse a published revision.
- Reset only with an owner-requested full-client reset and a new prefix.

## Files, outputs, and cleanup

- Put generated task output in ignored root `build/<task>/`.
- Put client builds, tests, tools, and native research output in `build/temporary/client-build/`.
- Keep pinned client SDK and third-party source dependencies under
  `SOURCE/CLIENT/TMProject748/Dependencies/` and bootstrap them by version and
  checksum. Keep generated dependency caches ignored by Git. Never make a
  build output directory the only copy of a dependency required by the source
  tree.
- Put Go executables in root `build/` or system temporary storage with absolute paths.
- Never use `SOURCE/SERVER/build/`, `SOURCE/SERVER/bin/`, or arbitrary `bin/` and `obj/` output.
- Build clients through `SOURCE/CLIENT/Build-Client.ps1` or the solution.
- Keep scratch files in agent temporary storage; keep product crash evidence in ignored `SOURCE/CLIENT/client748/dumps/`.
- Run Python with `-B` or `PYTHONDONTWRITEBYTECODE=1`.
- Do not commit generated executables or duplicate documentation.
- Never delete `references/` or, when they exist, `build/temporary/client-build/tools/` and `build/temporary/client-build/native-research/`.
- Resolve exact cleanup paths and stop when policy blocks cleanup.
- Add legitimate output locations to `.gitignore` and the layout validator allowlist.

## Validation and delivery

Prefer automated regression tests. Use manual QA only for requirements that automation cannot verify.
Run focused tests and mandatory checks for affected components.
Expand validation only for shared impact or a concrete unresolved risk.
Repeat checks only after relevant changes, failures, or missing evidence.
Confirm that each check executed cases and reached the changed path.
On the development PC, run one heavy process at a time.
Limit it to 4 logical processors and 2 GB unless the owner allows more.

| Change | Minimum checks |
| --- | --- |
| Rules, docs, or skills | Topic ownership, links, layout, changed-skill validation, `git diff --check` |
| Scripts or build | Changed path and relevant failure; targeted build when output changes |
| Internal server | Changed flow, package, and consumers; full Go suite and vet for shared integration |
| C++ source | Focused tests, WARP render/scene gates when rendering changes, and incremental affected-target build |
| Wire, ABI, or coordinated feature | Both contracts, rejection/failure tests, sizes, affected builds, integrated flow |
| Persistence, economy, or concurrency | [Failure sequences](.agents/skills/wydgo748-feature/references/repository-contracts.md#failure-sequences), rollback, PostgreSQL, race checks, and independent review |
| Assets | Identity, format, IDs, loader, fallback, and client flow |

Use PowerShell 7 for client builds. Use `-NoDeploy` for CI or explicitly requested build-only checks.
WARP render gates prove `AUTOMATED TESTED`, not physical-GPU `CLIENT-TESTED`.
Use clean rebuilds only for dependency or configuration needs.
Record skipped checks as pending.
For replicated state, cover owners, observers, creation, updates, removal, scene changes, and relogin.
Report `STATICALLY VERIFIED`, `AUTOMATED TESTED`, and `CLIENT-TESTED` separately.
Report the outcome as complete, partial, or blocked. Name each unmet criterion.
Report changed and removed files, checks, and pending requirements.
Stop when the acceptance criteria are satisfied.

## Git

Work directly on `main`.
Do not create branches, worktrees, or PRs for ordinary repository work.
Do not use `git reset --hard`, `git checkout --`, or broad deletion.
When the user asks for a commit, commit the whole pending working tree on `main`.
Do not limit a commit to the files of the current task.
Never commit secrets, credentials, environment files, private runtime state, or prohibited generated outputs.
Scan staged paths and contents for prohibited files and data before each commit.
Use handoffs only for continuation or an independent blocker.
