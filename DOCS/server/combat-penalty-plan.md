# Combat penalty and party EXP plan

This plan owns the rules that the owner selected on 2026-12-26 after the comparison with the supplied 7.59 server.
Status: planned. Only the guild attack rule of package 6, package 9 and package 10 are implemented. This plan does not authorize other work or publication.

Classify each package `MODERNIZACAO_COMPATIVEL`. The source is server 7.59 (`N` = `TMSRVIN.c`), not native 7.48 proof.
All packages are server changes. Confirm during implementation that no client patch is necessary.

## Owner decisions

| Subject | Decision |
| --- | --- |
| Refinement rates and failure | Keep the current rules |
| Death by a monster | Add the EXP penalty, with the CP multiplier |
| Item loss with negative CP | Add it. The item falls to the ground and any player can take it |
| Drop by level difference | Do not add it. Level does not change drops |
| EXP by level difference | Add the reduction |
| Party EXP | Keep the full reward and the bonus per member. Add a distance limit outside instances |
| Self-defence | Add it |
| Mount hunger | Keep the current rule |
| Merchant resale and buyback | Keep the current resale price. Do not add buyback |
| Guild leadership transfer | Add it |
| Attack between members of one guild | Reject it while both show the guild. Allow it when one of them hides the guild |
| Wait after leaving a guild | Do not add it. Keep recruitment closed on Sunday |
| Bless Revival (31) | Also revive guild members outside the party |
| Personal shop | Open it in all cities, as in 7.59 |
| Aylin composition | Keep the current rule |
| Direct damage between players | Use the 7.59 calculation: double defense against basic attacks and division by 4 |
| Potion delay | Use 500 ms on the server and in the client, also for C.C |
| PvP class balance | Keep Mana Control at 80% between players, reduce the MP of the Foema and adjust each class. Compare builds with the same grade and refinement |

## Values

| ID | Value | Status and reason |
| --- | --- | --- |
| C1 | Party distance: 16 cells on each axis, from the dead monster | Decided on 2026-12-26. Same as 7.59. The current rule is the same 128-cell sector |
| C2 | Instance monsters have level 399 or more | Decided and done in the data on 2026-12-26. See [instance monster level](data-layout.md#instance-monster-level). The reduction has no effect there |
| C3 | A Celestial killed by a monster loses EXP directly, not below the start of the level | Decided on 2026-12-26. 7.59 removes EXP. The level floor is a project limit |
| C4 | A PvP death uses the 7.59 rule: one sixth of the base value, with the CP multiplier | Decided on 2026-12-26. The current PvP debt is larger |
| C5 | Leadership transfer costs 100,000,000 gold. Only the leader can use it | Decided on 2026-12-26. Same fee as 7.59 for rank 9 |

## Package 1: party EXP and level reduction

Current owner: `internal/game/party.go` and `internal/game/kill_rewards.go`.

- In an instance, give the reward to each living party member in the same gameplay space. Ignore distance and sectors.
- This covers Water, Nightmare, Magic Chamber (Duel Card), Rune Track, Hell Gate and Cube.
- Treat each `quest_zones.json` rectangle and the active Colosseum area as one instance for this rule. These areas have no runtime ID.
- Outside an instance, require the member inside the C1 distance. Remove the sector comparison.
- A member outside the instance gets nothing, also in the same party.
- Count only members who receive EXP for the bonus per member.
- Add `party_exp_range` to the server configuration, with validation and both templates.
- Use the same selection in the account batches of `affects.go`, `skills.go` and `critical_persistence_fences.go`.

Apply the level reduction to each receiver, after the 350 minimum and before personal bonuses. 7.59 uses the level of the killer (`N:74678`).
Keep the reduction only. Do not add the 7.59 increase for stronger monsters.

`ratio = 100 * (monster level + 1) / (player level + 1)`. A Celestial counts as level 400.

| Ratio | EXP received |
| --- | --- |
| 80 or more, or a player below level 50 | 100% |
| 75 | 50% |
| 70 | 40% |
| 60 | 20% |
| 50 or less | 0% |

Between 50 and 79, use `60 + 2 * (ratio - 80)` percent. Quest item EXP does not change.

## Package 2: self-defence

- A player who hits another player becomes the aggressor for 64 seconds. Each new hit starts the time again.
- Do not mark a player who hits an active aggressor. Do not mark for a miss.
- The killer loses no CP when the victim is an active aggressor.
- Show the aggressor with the CP color of a chaotic player during this time, through the existing CreateMob CP byte.
- Exclude guild wars, player challenges, arenas and safe areas.
- Keep the state in memory. Clear it on death and logout. Never write the display value to the saved CP.
- Cover melee, area skills, damage over time and player summons.

Evidence: `N:81035`, `N:83440`, `N:68648`, `N:75567`.

## Package 3: death by a monster

Use the existing level divisors and the cap of 10% of the level EXP.

| Step | Rule |
| --- | --- |
| Base | Level EXP divided by 20 to 100, by level. Maximum 30,000 |
| Death by a player | Divide the base by 6 (C4) |
| CP from -50 to -64 | Multiply by 3 |
| CP -65 or less | Multiply by 5 |
| Mortal and Arch | Add held EXP. Later combat EXP pays it first |
| Celestial and Subcelestial | Lose EXP directly on a monster death (C3) |

Do not apply the penalty in cities, instances, quest zones, Colosseum, guild wars or player challenges.
`applyMobDamageToPlayer` changes memory only. Move the lethal step to a critical account write, like `preparePvPKillMutation`.
For PvP, also compare the 7.59 kingdom rule (`N:75508`): the killer of an opposing kingdom pays held EXP with two thirds of the value.
Publish the death after acknowledgement. Quarantine an indeterminate result.

## Package 4: item loss with negative CP

Run this in the same account write as package 3, for deaths by monsters and by players. Use the same excluded areas.

| CP | Inventory | Equipment |
| --- | --- | --- |
| Above -15 | None | None |
| -15 to -39 | 20% for each occupied slot. After each loss, 50% chance to stop. Maximum `-CP / 10` items | None |
| -40 to -45 | Same | 25% chance to select one slot |
| -46 to -55 | Same | 33% |
| -56 to -65 | Same | 50% |
| -66 or less | Same, maximum 7 items | 100% |

- An empty selected equipment slot loses nothing.
- Put each item on the ground with no owner. Any player can take it at once. Keep the current two-minute lifetime.
- Never drop account-bound items, filled seals, items blocked from a normal drop, or the 7.59 exempt items.
- The exempt items are 446, 747, 4140, 3310 to 3437, 3900 to 3988 and items with effect 111.
- When no free cell exists in the 3x3 area, the player keeps the item.
- Reserve the ground cells before the write. Publish the items after acknowledgement, with an economy record.
- Tell the victim which items fell.

Evidence: `sub_583880` (`N:83543`), called from `N:75595`. 7.59 deletes the item. The ground drop is an owner rule.

## Package 5: guild leadership transfer

The client already sends `handover` with a player name. The server rejects it in `client_command_admission.go`.

- Require the guild leader, an online recipient in the same guild and kingdom, and the C5 fee.
- Exchange the ranks: the recipient becomes leader and the leader receives the old rank of the recipient.
- Reject the transfer during a guild war or while a guild change is pending.
- Write both accounts, the guild and the gold in one critical transaction. Then publish both identities.

Evidence: `N:52012`.

## Package 6: guild attack rule

Done on 2026-12-26 and active since release `20261227T090215Z`. See [BUG-120](../bug-register.md#bug-120--guild-attack-rule) for the rule and its evidence.

The rule also protects the allied guild. The owner asked about area skills that reach an ally near the target.

Sunday recruitment has one gap. Packet `0x3D5` rejects it, but the `/invite` and `/accept` commands do not check the day.
Reject both commands on Sunday with the existing message.

## Package 7: Bless Revival for the guild

- Accept a dead member of the caster's guild outside the party. Keep the range, the chance and the restored HP.
- Confirm whether the client lets the player select that target.

Evidence: `N:55223`.

## Package 8: personal shop in all cities

- Replace the Armia check with the five areas of the client table `g_pGuildZone`: Armia, Azran, Erion, Nippleheim and Noatum.
- Keep the Noatum area free of shops during the castle war.
- Keep the shop clone, the Cargo locks and the purchase transaction. Keep the shop without a city tax.
- Correct the two messages that name only Armia, in English and Portuguese.

## Package 9: direct PvP damage

Done on 2026-12-26 and active since release `20261227T090215Z`. The owner selected the 7.59 calculation, for longer and balanced fights.
Classification: `MODERNIZACAO_COMPATIVEL`. No client patch is necessary. `AUTOMATED TESTED`. `CLIENT-TESTED` pending.

| Step | Rule | Evidence |
| --- | --- | --- |
| Basic attack | Defense counts twice. A critical rolls 130, 140 or 150% | `N:53971` |
| Skill | Defense counts once | `N:54846` |
| Physical skill (type 1) | Lose 10%, or 25% above level 354. Lose 26% on an Arch above level 354 and 42% on a Celestial | `N:54875` |
| Elemental skill (types 2 to 5) | Lose one quarter of the resistance as a percentage | `N:54905` |
| Area skill | Fire loses 10% and sacred loses 20% for each further target | `N:54932` |
| Voice of Sylph (50) with the eighth skill | Add 20% of the current HP of the target | `N:54849` |
| Direct damage, last | Divide by 4. The cannon (97) divides by 2 | `N:54080` |

The division also applies to a direct player hit on a combat summon. The attack of a summon keeps its 30% factor.
Mount, gem, equipment and Mana Control modifiers run after the division. Poison and damage on monsters do not change.

These parts stay different from 7.59:

- Resistance has a limit of 100 here, so it removes 25% at most. 7.59 also has rules for values above 200.
- A hit that lands deals 1 damage or more.
- Weapon critical damage stays an addition to the critical roll.

| Attack 4,000 on defense 2,000 | Before | Now |
| --- | --- | --- |
| Normal | 2,970 to 3,300 | 495 to 550 |
| Critical | 4,158 to 5,060 | 792 to 1,100 |
| Double | 5,940 to 6,600 | 990 to 1,100 |
| Double critical | 8,316 to 10,120 | 1,584 to 2,200 |

These values are for a basic attack without a mount or equipment bonus.
Tests: [pvp_damage_test.go](../../SOURCE/SERVER/internal/game/pvp_damage_test.go).

## Package 10: PvP class balance

Done on 2026-12-26 and active since release `20261227T090215Z`. The owner approved changes to Mana Control and to the strength of each class.
The magic TransKnight values of 2026-12-28 are active since release `20261228T052320Z`. The previous values were 68% and 31%.
Classification: `MODERNIZACAO_COMPATIVEL`. The potion delay needs client revision 15. `AUTOMATED TESTED`. `CLIENT-TESTED` pending.

Owner target: Huntress beats black Foema. Physical TransKnight and BeastMaster beat Huntress. No class is the strongest or the weakest.
The damage and evasion rules apply only between players. The Foema MP and the potion delay apply to all fights.

### Rules from 7.59

| Rule | Value between players | Evidence |
| --- | --- | --- |
| Evasion from DEX | 5% for each 100 DEX to 1,000, then 2.5% to 3,000, then 1.25%. Limit 65% | `N:25115` |
| Attacker accuracy | 2% for each 100 DEX, 10% for a basic attack, 10% for Concentration | `N:54146` |
| Assault | Mastery / 50 as a percentage. With Critical Armor, 65% more | `N:69050` |
| Dodge, Haste, Immunity | 10%, 5% and 5% evasion. Immunity evades at least 10% | `N:25115` |
| Item evasion | 10% at most | `N:25115` |
| Air Blade | Half of the mean of attack and mastery. The finisher adds 125 and a Celestial attacker 75. An Arch target takes two thirds and a Celestial one third | `N:53985` |
| Elemental BeastMaster skills 48, 50, 52, 55 with the finisher | Mana Control loses the MP twice | `N:54317` |

Item accuracy from 7.48 items also lowers evasion. Explosion Bash keeps 30% of the evasion.

### Project balance

Mana Control moves 80% of player damage to MP, as in 7.59. The owner rule of 90% stays for monsters.
7.59 moves nothing when the hit is as large as the current MP. WYD-Go uses the remaining MP (`N:54317`).
The owner rejected a share of 40% on 2026-12-26 and selected less maximum MP instead.

A Foema gains 1 maximum MP for each INT point, not 2. The rule covers all Foema builds, evolutions and fights.
Items keep their displayed percentage, which applies to the smaller value. MP from level does not change.
A black Foema with the E +11 set goes from 9,037 to 5,421 MP. With 2 MP for each point, it won 94% of the fights without potions.

| Class | Basic attack | Physical skill | Magic skill |
| --- | --- | --- | --- |
| TransKnight | 78% | 29% | 66%, Explosion Bash 20% |
| Foema | 100% | 100% | 68% |
| BeastMaster | 85% | 100% | 78% |
| Huntress | 102% | 35% | None |

These percentages apply after the division of package 9. The cannon does not change.
Change the values in [pvp_balance.go](../../SOURCE/SERVER/internal/game/pvp_balance.go) and [stats.go](../../SOURCE/SERVER/internal/game/stats.go).

### Simulation

Seven Mortal level 400 builds fought in pairs. Both sides always had the same grade and refinement.
The sets were D +9, D +11, E +9 and E +11, each with Ancient weapons of the same grade and refinement.
Both players used the C.C potion rule: HP first, then MP, below 90%, one 500-point potion each 500 ms.
The table uses D +11 and E +11, 100 fights for each pair and set, through the real packet path.
A fight without a winner after 90 seconds counts as half a win.

| Build | DEX Huntress | Physical TK | Physical BM | Black Foema | Elemental BM | Magic TK | Mean |
| --- | --- | --- | --- | --- | --- | --- | --- |
| DEX Huntress | - | 3% | 37% | 91% | 48% | 81% | 52% |
| Physical TK | 96% | - | 49% | 37% | 33% | 14% | 46% |
| Physical BM | 63% | 51% | - | 56% | 36% | 14% | 44% |
| Black Foema | 9% | 62% | 43% | - | 53% | 81% | 49% |
| Elemental BM | 51% | 67% | 64% | 47% | - | 0% | 45% |
| Magic TK | 19% | 86% | 86% | 19% | 100% | - | 62% |

Mean of each build against the five others, for each set:

| Build | D +9 | E +9 | D +11 | E +11 |
| --- | --- | --- | --- | --- |
| DEX Huntress | 59% | 52% | 54% | 50% |
| Physical TK | 58% | 47% | 53% | 38% |
| Physical BM | 54% | 54% | 52% | 35% |
| Black Foema | 43% | 46% | 35% | 64% |
| Elemental BM | 43% | 45% | 44% | 47% |
| Magic TK | 41% | 53% | 60% | 64% |

On 2026-12-27 the owner requested a stronger magic TK on the +9 sets. It had 21% on D +9 and 43% on E +9.
The change raises the magic of the TransKnight, and lowers the BeastMaster by a small amount.

With +11, the median fight takes 32 seconds, and 24% have no winner. With +9, the median is 55 seconds, and 45% have no winner.

### Perforation and absorption

The simulation above had no perforation or absorption gems. On 2026-12-28 the owner requested them.
Physical builds then used Emerald on each piece and an Emerald Ancient weapon. Mages used Garnet.
At +11, a set and a weapon give 520. At +9, only the weapon gives 40, because gems start at +10.
The server adds the value after the division of package 9, with the current class percentages and 80 fights for each pair.

| Build | D +9 | E +9 | D +11 | E +11 | Mean |
| --- | --- | --- | --- | --- | --- |
| DEX Huntress | 57% | 49% | 55% | 55% | 54% |
| Physical TK | 57% | 37% | 51% | 34% | 45% |
| Physical BM | 60% | 46% | 59% | 38% | 51% |
| Black Foema | 43% | 56% | 31% | 51% | 45% |
| Elemental BM | 43% | 51% | 52% | 48% | 48% |
| Magic TK | 38% | 57% | 50% | 72% | 54% |

The mean strength of each class stays near 50%. The length of the +11 fights is the defect:

| Fight at +11 | Full gems | Half gems between players |
| --- | --- | --- |
| Physical against physical, median of each pair | 2 to 7 s | 4 to 25 s |
| Mage against mage without a winner, by pair | 0 to 100%, and 100% on all D +11 pairs | 0 to 100%, with one D +11 pair at 100% |

Half gems is a proposal. The owner has not selected it, and no code changed.
A search of the class percentages with full gems did not correct the length of these fights.

On 2026-12-28 the owner requested a weaker magic TK and named buffs, passives or spell damage as the method.
The physical TK uses the same buffs and has only 35% on E +11, so only the spell damage changed.
Results with full gems and 120 fights for each pair:

| Magic TK | D +9 | E +9 | D +11 | E +11 | Mean |
| --- | --- | --- | --- | --- | --- |
| Magic 68%, Explosion Bash 31% | 39% | 56% | 48% | 71% | 53% |
| Magic 66%, Explosion Bash 20% | 38% | 49% | 51% | 67% | 51% |

A magic value of 65% gives 60% on E +11 but 28% on D +9 (60 fights).
Each player attacks one time each second with the strongest ready spell. No second passes without an attack while MP remains.

### Potion delay

On 2026-12-27 the owner selected 500 ms on the server and in the client. The rule applies to all fights, also with monsters.
HP and MP potions share the delay. The Great Potion restores both and waits 2 seconds, so its recovery per second equals the other potions.
The server accepts a packet 100 ms early and keeps the average rate. A refused potion stays in the inventory.
The Q and W keys, the C.C mode and a click use the same client delay ([PotionDelayPolicy.h](../../SOURCE/CLIENT/TMProject748/internal/application/PotionDelayPolicy.h)).
Client revision 15 contains the change. Publish the patch before the server.

With the earlier 200 ms, 94% of the simulated fights had no winner after 90 seconds.
With the Great Potion at 2 seconds on both sides, the black Foema wins about 82%.

Limits: the simulation has no movement, range, party buffs or BeastMaster summons.
Before this change, the black Foema won 100% and the DEX Huntress beat it in 0% of the fights on the E +11 set.
Tests: [pvp_balance_test.go](../../SOURCE/SERVER/internal/game/pvp_balance_test.go).

## Candidates without an owner decision

Static comparison of 2026-12-26. TMSRVIN 7.59 shows these rules. No game test ran.
They do not prove 7.48 behavior. Do not implement one before the owner selects it.

| Rule in TMSRVIN 7.59 | WYD-Go |
| --- | --- |
| Each hit on a monster gives EXP, up to 300 before bonuses. | Only the kill gives EXP. |
| A heal on another player outside a city gives up to 120 EXP. | No EXP. |
| Portals are free for the kingdom of the castle owner. | Every kingdom pays. |
| The guild that owns a city pays 30% less for NPC items up to 10,000,000 gold. | No discount. |

## Out of scope

- The 7.59 Kefra guild raid (`N:59110`, `sub_589310`) and its scrolls 1777 to 1779. The 7.48 catalog does not contain them.
- The four 7.59 recipes `0x2C4`, `0x2E2`, `0x2E6` and `0x2E9`. Ingredients or results are not fully recovered.

Chat channel switches are not a gap. The client already filters Normal, Party, Whisper and Guild with its tabs.

## Order and checks

Packages 9 and 10 are done in source. Implement 1, 2, 3, 4, then 5 to 8. Package 4 depends on package 3. The other packages are independent.

| Package | Necessary checks |
| --- | --- |
| 1 | Edges at 16 and 17 cells, sector borders, each instance type, member outside, dead member, level table edges, Celestial |
| 2 | First attacker, second attacker, renewal, expiry, area skill, damage over time, relogin, war and challenge |
| 3 | CP edges -49, -50, -64, -65; each excluded area; cap; rejected, indeterminate and repeated writes |
| 4 | CP edges, exempt items, full ground, no duplicate or lost item after failure or restart, simultaneous pickup |
| 5 | Each rejection, fee, rank exchange, offline recipient, war, failure and restart |
| 6 | Both visible, each side hidden, both hidden, ally, party, challenge, war, area skill, aura, summon |
| 7 | Guild member in and out of the party, other guild, range, living target |
| 8 | Each city edge, outside a city, instance, purchase, relogin and restart |
| 9 | Basic, double, critical, second target, skill, multi-hit skill, aura, mount share, Mana Control, summon and monster unchanged |
| 10 | Evasion limits, each accuracy source, Air Blade, balance table, Mana Control share in each path, monsters unchanged, potion delay |

Packages 3, 4 and 5 also require PostgreSQL, race and rollback checks and an independent review.
Run the complete suite once before publication.
