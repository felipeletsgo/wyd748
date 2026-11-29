# Scoped language migration

> Historical record. Use [agent environments](agent-environments.md) for current guidance.

Engineering identifiers and prose use English. Changed player-facing product
content supports English (`EN`) and Brazilian Portuguese (`PT`) through locale
resources, with English fallback when a translation is unavailable. The
repository is not fully migrated; this document tracks remaining English
engineering-prose work without treating supported Portuguese as debt or a
release blocker.

## Completed entry points

- Root repository rules and all active skill entry points.
- The Codex `agents/openai.yaml` metadata of all six canonical skills; keys and
  `$skill` references are unchanged. The Claude Code entry points (`CLAUDE.md`,
  `.claude/`) were authored in English.
- The emulator and cross-cutting contract references in the server feature
  skill are in English. The latter no longer permits Portuguese logs or
  comments; both now follow the repository-wide rule. Its session-continuity
  reference is also in English.
- Root README and documentation README.
- Generated documentation inventory labels and layout-validator messages.
- `SOURCE/CLIENT/Build-Client.ps1` help, diagnostics, and validation status.
- The staff portal's static and dynamic UI text, including forms, event controls,
  moderation, teleportation, status messages, and English date/number formatting.
- The in-source 7.48 client CC-mode control labels, including the compact
  auto-combat panel modes and positions, the item position, and the selected
  server endpoint diagnostic. The compact panel retains its existing control
  IDs, textures, and state mapping; in-client visual validation remains pending.
- The runtime `SOURCE/CLIENT/client748/sn.bin` group labels: `Channel` and
  `Featured` replaced the Portuguese and Korean labels while retaining all
  eleven fixed-width slots, group orders, and the 143-byte file layout. Since
  October 11, 2026 the table holds one public group, `WYD-Go`, and the hidden
  `Featured` admit group.
- Character-selection preview loading now validates the original four-row
  `selchar.txt` resource before item lookups; its new diagnostic and adjacent
  source comments are in English. Visual client validation remains pending.
- Effect-name loading now bounds every fixed-width row and rejects malformed
  assets without publishing partial data. The shipped English 7.48 names and
  their indexes are preserved; the optional subeffect file is not shipped.
  The adjacent Basedef documentation is now in English. In-client validation
  remains pending.
- `UIString.txt` loading now preserves labels containing spaces and rejects
  malformed or out-of-range rows without publishing a partial table. The
  original resource bytes and numeric IDs remain unchanged. In-client
  validation remains pending.
- `Itemname.bin` loading now validates 68-byte records, indexes, and duplicates
  before overlaying decoded names onto the 7.48 item table. The shipped 2,883
  records, resource bytes, item IDs, and non-name fields remain unchanged.
  Legacy Portuguese comments in the affected `Basedef.cpp` were translated;
  in-client validation remains pending.
- The main [7.48 client port guide](client/port-748.md),
  [score contract](SCORE.md), and [build guide](build-and-integration.md), as
  well as the client diagnostics interface comments, are in English. This was
  a prose-only client change; no client build or visual validation is implied.
- Account-registration API responses, validation errors, logs, and adjacent
  tests are in English. JSON field names and HTTP status codes are unchanged;
  focused account and account-API tests cover the translated validation text.
- Native packet-framing and client-integrity diagnostics in `internal/wire`,
  their adjacent comments, and focused test output are in English. Sentinel
  errors and packet bytes are unchanged; the wire package tests pass.
- The architecture map, login/character-selection dispatch guide, shared
  packet-fixture guide, upstream provenance note, and Windows development
  guide have been translated. These are prose-only changes and do not imply
  client, server, or visual validation.
- The water-macro overview, boss configuration guide, and official WYD2 guide
  index and URL map are now in English. Existing source URLs, document paths,
  NPC and skill-data identifiers, and boss example filenames remain unchanged.
  These are documentation-only changes.
- The official quest and event technical summary is now in English. Historical
  values, item names, the `/qst` command, and source URLs were preserved; this
  translation does not establish native 7.48 gameplay parity.
- The guild-war guide now describes the current schedule, collector contract,
  economy, and remaining real-client gate in English. Session-specific build
  and test history was removed from that guide; no gameplay contract changed.
- The opcode and wire-contract catalog is now in English. Opcode values,
  packet sizes, offsets, and contract identifiers were preserved; this
  translation does not add protocol coverage or client validation.
- The web-admin starter and client-asset audit scripts now use English help,
  comments, and diagnostics. Their switches, paths, and behavior are unchanged.
- Ghost-shop and player-trade errors shown to players, diagnostics, and adjacent
  source comments and tests are in English. Focused automated tests cover title
  validation, trade-item rejection, purchase errors, and the existing flows.
  Packet layouts and game-state logic are unchanged; no client visual validation
  is implied.
- Chat-command channel-switch rejection and character-information labels shown
  to players are in English, as are the adjacent server diagnostics, comments,
  and test descriptions. Existing command aliases, packet layouts, and state
  transitions are unchanged; in-client visual validation remains pending.
- The neutral kingdom display name is now `Neutral`; the numeric kingdom IDs,
  cape mappings, and native conversion rules are unchanged. A focused model
  test guards the English label.
- The cargo-slot, character-login use-case, and grid-insertion test descriptions,
  plus the adjacent cargo and login application comments, are in English.
  Release architecture tests pass; this prose-only batch changes no client
  behavior or packet contract.
- The native server entry point and load-test command now use English for
  flag help, startup and failure diagnostics, and adjacent comments. Flag
  names, default values, configuration keys, and server behavior are unchanged.
- The official item-reference guide and the inert demo-scene comments are now
  in English. The shared client/server structure header's introductory comment
  is also in English. This prose-only translation changes no item IDs, wire
  layouts, resource files, or runtime behavior.
- The TMProject target-architecture guide is now in English, including its
  transport boundary, ownership, validation scope, and outstanding send-result
  debt. No source, wire contract, or runtime asset changed in that batch.
- The server operations guide now uses the current English staff-panel labels
  and README anchors. Three client wire-header comments are also in English;
  packet layouts and opcodes are unchanged.
- The 7.48 research-record template, its maintenance reference, validator
  diagnostics, and validator tests now use English. Existing records with
  legacy section names remain readable during migration. The skill-belt
  page-selection record is in English and no longer lists already-handled
  insertion rejection as an open rollback bug; real-client testing remains
  pending. The adjacent grid-insertion and SGrid comments are in English.
- The cube-box visual removal path now releases the detached visual after
  clearing interaction aliases. A source-contract check protects that
  ownership ordering; no client execution is implied.

- The server's shared ingress/security file (`internal/game/security.go`) now
  uses English comments and rejection diagnostics, including framing, phase,
  opcode, movement, and sale-source checks. The sale ingress helper and its
  regression tests are also in English. The full Go suite and vet passed in
  `64336041`; packet bytes and established identifiers are unchanged. This
  does not migrate the separate legacy `handlers.go` or all server output.
- The client's received-packet dispatch tests
  (`tests/ReceivedPacketDispatch*Tests.cpp` and their support header) are in
  English, covering comments and check descriptions. Code tokens are unchanged
  except for two fixture strings, `"preservado"` -> `"stale-data"` and
  `"Teste"` -> `"Hello"`. Each replacement has the same length, so the packet
  sizes, offsets, and assertions those cases check are unchanged. The client
  units moved by the source-organization plan
  ([plan](client/tmproject-source-organization-plan.md)) were translated where
  they were touched.
- The server boss runtime and spawning (`internal/game/boss.go`,
  `boss_spawn.go` and its integration test), the gameplay summary log, the TMSrv
  listener, and the account-api command are in English. This covers comments,
  flags, startup and boss logs, and the two boss-configuration errors with the
  test assertions that match them. Two local variables were renamed (`raio` ->
  `radius`, `postos` -> `placed`, plus `ocupada`/`chave`). No packet, persisted
  value, or configuration key changed, and the full Go suite and vet pass.

- The staged critical-persistence lifecycle binding, deferred-disconnect guards,
  packet/movement reservation diagnostics and their regression tests are in
  English. This does not translate remaining gameplay consumers or complete the
  scoped engineering-prose review.
- The character-sidecar model (`internal/model/charstate.go`) now uses English
  documentation for persistence, buffs, counters and economic provenance.
  Persisted field names, identifiers and `CharStateVersion` are unchanged.
  Model and game package tests pass; this is a bounded documentation migration,
  not completion of the server or scoped engineering-prose migration.
- The combat reservation batch translates all remaining prose in
  `internal/game/combat.go`, `mob_combat.go` and `skill_pvp.go`, including logs
  and trade-cancellation diagnostics. The skill death-notification kind is now
  `"player"`: its consumer only formats the English whisper, with no persisted
  value or dispatch key. A regression test decrypts packets from the actual
  lethal skill path and verifies the resulting English notification. Packet
  IDs, sizes, fields and formulas are unchanged; the notification text changes
  intentionally. The CP/timed-item guards and their new tests are in English.
  Untouched combat callers and other output remain pending scoped review; this
  batch does not complete the engineering-prose migration.

- The bounded support/effects reservation follow-up translates all authored
  prose in `internal/game/affects.go`, `skills.go` and `regen.go`. This includes
  comments, support/skill diagnostics and the kill-batch operation descriptions
  used for persistence-error diagnostics. Established function identifiers,
  affect/skill IDs, packet layouts and numeric formulas are preserved. The new
  `critical_persistence_effects_test.go` is in English. This affected-file review
  is not a global audit: remaining engineering prose and changed product
  locale surfaces still require scoped review.

- The bounded summon reservation follow-up translates all prose in
  `internal/game/skill_summons.go`, including creation logs, trade-cancellation
  diagnostics and death-notification kind. Template display names are now
  Boar, Bear, Tiger, Gorilla and Black Dragon; existing face IDs, template
  ordering, numeric formulas and the display suffix `^` are unchanged. These
  names are generated NPC display text, not persisted keys or dispatch values;
  repository consumer checks found no name-based references to these templates.
  The death kind only formats an English whisper. Regression tests materialize
  every template with its existing face and decrypt actual lethal summon-PvP
  packets to check the English notification. External contract-summon data names
  are not rewritten by this batch. New fence comments and summon tests are in
  English; the scoped migration remains incomplete.

- The bounded reward/mount and staged CP/egg-timer follow-up uses English
  diagnostics, comments, tests and documentation. All remaining prose in
  `internal/game/mount.go` is translated, including feed/revival messages and
  the generated follower name `Hatchling^`. This is display text, not a
  persisted key: consumer checks found no name-based dispatch. Face IDs
  315..344, item/effect IDs, equipment slot 14, numeric formulas, established
  identifiers and the `^` suffix are preserved. Regression tests check the
  follower face/name and the English feed/revival results returned by the
  mount-feed helper. They do not decode the outgoing feed packets. The remaining
  Portuguese attack log in `handlers.go` is translated. The new producer,
  reservation and actual-World-loop tests are in English; this does not close
  the scoped engineering-prose migration or establish a global release gate.

- Server messages sent to players moved to `data/content/language/en.txt` and
  `pt.txt`. Channel 1 sends Portuguese and channel 2 sends English; see
  [server messages](server/server-messages.md). Content data text, indexed
  client messages and operation labels inside sentences remain pending.

## Remaining work

1. Audit client-visible strings, resource text, and error paths in
   `SOURCE/CLIENT/TMProject748/` and `SOURCE/CLIENT/client748/`. Translate prose without
   changing resource IDs, binary formats, or protocol payloads. Validate
   affected UI flows in the actual 7.48 client when client testing is possible.
   `SOURCE/CLIENT/client748/SkillData.csv` is a local, Git-ignored audit input,
   not the runtime skill loader input; its labels are not evidence for skill
   semantics or in-client language. Keep numeric IDs and parameters intact.
2. Audit remaining server-facing and administrator-facing messages in
   `SOURCE/SERVER/`, then update corresponding tests and API documentation together.
3. Translate the remaining Portuguese engineering prose in
   `DOCS/GUIA/GUIAS_JOGABILIDADE.md`, `DOCS/w2pp-go-gap-analysis.md`, and
   `DOCS/WYD-WEB-PLATAFORM.md`, including headings and examples. The upstream
   path `Source cliente/` in [upstream provenance](architecture-map.md#upstream-provenance) is a preserved
   identifier, not prose to translate. Keep established paths stable unless
   every reference is updated.
4. Translate engineering prose, diagnostics, and test descriptions in `tools/`,
   `SOURCE/CLIENT/`, and `SOURCE/SERVER/` as each affected workflow is validated.
5. Translate engineering prose in `.agents/research/` and `.agents/handoffs/`
   where those records still guide current decisions; preserve technical
   evidence and provenance.
6. Translate remaining Portuguese engineering prose in active skill references.
   A translated skill entry point does not imply complete reference coverage.
7. Review legacy Portuguese chat-command aliases before changing command policy.
   Preserve established aliases unless a compatibility decision and command
   tests support their removal.

Code identifiers, persisted values, packet bytes, resource keys, and fixture
data require compatibility review before renaming. English engineering prose
is the goal; blind replacement of contract-bearing values is not.

Completion requires a review of changed engineering prose and validation of
affected client and server flows. Product locale coverage requires EN/PT keys,
encoding, placeholders, layout, fallback, and language-selection checks. A
keyword search cannot distinguish Portuguese prose from names, examples, and
protocol data. Do not claim complete locale coverage from a partial change.
