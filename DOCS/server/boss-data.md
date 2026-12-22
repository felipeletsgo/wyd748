# data/content/boss — boss encounters

Each `.lua` file in this directory defines **one** boss. The server loads all
`.lua` files in alphabetical order at startup.

The supplied configurations leave the `boss` key commented out, so no Lua boss
is active at launch. Set `boss=data/content/boss` to load the directory. The four
`exemplo_*.lua` files show one boss of each type. To disable one, remove its
file or change its extension (only `.lua` files are loaded).

An error in any file **stops startup** intentionally. Failing immediately with
a message identifying the field is better than running with a boss that never
spawns or is unexpectedly weak because of a typo.

## How it works

- **Behavior is hardcoded in Go** (`internal/game/boss_types.go`). Lua selects
  the type by name and supplies numbers. A Lua file cannot invent a new rule
  or alter server state.
- **Appearance and base stats come from the NPC** named by `npc` (face,
  equipment, and base attributes come from `data/npcs/<name>.json`). The `stats`
  block overrides selected values; omitted values retain the NPC defaults.
  The effective `max_hp` must be positive after all overrides.
- **Prefer an NPC that `NPCGener.txt` does not spawn.** Reusing the appearance
  of an ordinary or quest mob (`Immort_Hydra`, `Aparicao`, `Elf_Servant1`, etc.)
  can confuse players. Many templates in `data/npcs/` have no public generator
  and are available as distinct boss appearances. To list NPCs outside the root
  generator file:

  ```bash
  comm -23 <(ls data/npcs/*.json | sed 's|.*/||; s|\.json$||' | sort) \
           <(tr -s ' \t' '\n' < data/spawns/NPCGener.txt | grep -oE '^[A-Za-z_.][A-Za-z0-9_.]*$' | sort -u)
  ```

  Adds (`summons`) are different: using ordinary mobs is expected because
  the adds are ordinary mobs.
  Each add template must be a hostile monster with positive maximum HP.
  The server checks the current template again when the boss summons.
  The `max_alive` cap applies to each entry in `summons`. Routine casts and
  shield phases share the cap for that entry, even if several entries use the
  same NPC. Pending kills occupy their slots until settlement.
  A guard shield delays lower health thresholds until the guards die.
  If the required summon leaves no guards, the shield clears after that attempt.
  When the encounter ends, a pending add kill retains the mob until its
  write settles. A commit grants its reward. A certified rejection removes
  the add. An unknown result keeps the kill under persistence containment.
- **Shields and thresholds apply to indirect damage.** Summon hits, poison,
  Lightning Storm and Elemental Stream apply the shield once. Nonlethal
  HP loss advances encounter rules. Lethal hits use the normal reward
  settlement and retain their source credit.
- **Bosses do not go through NPCGener.** This file controls spawn position and
  respawn. An ordinary world mob does not become a boss.
- **Placement requires a free public cell.** If the search fails at startup,
  the server reports the boss ID and spawn coordinates. A timed respawn
  retries after one minute. A staff summon returns `spawn_failed` and keeps
  the current respawn schedule.
- **HP does not regenerate.** Damage persists: bosses are intended to have
  very high HP and may take hours or multiple sessions to defeat. Only death
  creates a new instance after `respawn_seconds`.
  Compare HP with each threshold by cross multiplication in 64 bits.
  Use rounded percentages only for display.
  Check target eligibility, range, sight and skill availability before an instant spell consumes its cooldown.
  A valid miss still consumes the cooldown.
  Health thresholds and reactions run on nonlethal hits. A pending lethal
  hit pauses scheduled casts until the kill reward settles.
- **Pursuit uses the game's standard behavior.** Acquisition, leash, and
  attack ranges are the same as for other mobs and are not configurable here.
  The leash of 16 is intentional; a larger leash would let the boss roam too
  far from its origin.
- The base NPC's `carry` is ignored; boss drops come from `drops`.

## Sandbox

The interpreter runs **without** `os`, `io`, `package`, `debug`, `dofile`,
`loadfile`, or `load`, and has a five-second limit per file. Safe libraries
(`string`, `table`, `math`) remain available, so expressions such as
`max_hp = 500 * 1000` and loops that build lists are supported.

## Types

| Type | Behavior | Required field |
| --- | --- | --- |
| `chaser` | Pursues and attacks in melee. | — |
| `caster` | Casts configured skills when damaged. | `skills` |
| `summoner` | Summons groups of adds during combat. | `summons` |
| `phased` | Changes behavior at HP thresholds. | `phases` |

The type determines what is **required**, not what is permitted: a `phased`
boss can also have `skills` and `summons` and receives those behaviors.

## Fields

```lua
return {
  id   = "unique_identifier",      -- required; unique across files
  npc  = "NPC_Name",               -- required; must exist in data/npcs
  name = "Display name",           -- optional; empty uses the NPC name
  type = "phased",                -- chaser | caster | summoner | phased

  spawn = {
    x = 2100, y = 2100,           -- required; neither may be 0
    respawn_seconds = 1800,       -- 0 or absent means no respawn
  },

  stats = {                       -- all optional; omitted values use NPC stats
    level = 300, max_hp = 500000,
    attack = 900, defense = 450,
    attack_run = 0x64,
    exp_reward = 2000000, gold = 50000,
  },

  skills = {                      -- used by caster
    { id = 23, cooldown_seconds = 8, range = 4,   -- encounter range in tiles
      max_hp_percent = 100,       -- cast only at HP <= this value; 100 = always
      message = "text" },
  },

  summons = {                     -- used by summoner
    { npc = "Skeleton", count = 4,
      max_alive = 8,              -- concurrent cap; 0 = no cap
      cooldown_seconds = 30, message = "text" },
  },

  phases = {                      -- used by phased
    { hp_percent = 60,            -- threshold crossed from above
      type = "summoner",          -- empty retains the top-level type
      shield_percent = 100,       -- 0 = no shield; 100 = immune
      shield_until_adds_dead = true,
      message = "text" },
  },

  drops = {                       -- boss-specific rewards beyond EXP/gold
    { item = 697, chance_percent = 100, amount = 3 },   -- item: itemlist.csv
  },

  spawn_message = "text",         -- public players within 16 tiles (Chebyshev)
  death_message = "text",         -- same audience at the death location
}
```

An unknown field is an **error**, not a warning: `atack = 500` would otherwise
be silently ignored and produce an unexpectedly weak boss.

## Check the IDs

The server validates *structure*, but cannot determine whether an item or
skill is appropriate:

- **Skills** — Check the ID and range in `data/catalog/SkillData.csv`.
  The catalog lists 7 `Destiny` (5 tiles), 22 `Explosion_Bash` (4 tiles),
  23 `Freeze_Spiral` (4 tiles) and 28 `Holy_Shock` (5 tiles).
  Skill 27 `Heal` restores health. Choose a damage skill for an attack.
  The Archmage sets the encounter range to 10 tiles for both 23 and 28.
- **Items** (`data/catalog/itemlist.csv`): a nonexistent index produces a drop the
  client cannot render. Check the index with:

  ```bash
  awk -F, -v i=697 '$1==i {print $1" = "$2}' data/catalog/itemlist.csv
  ```
