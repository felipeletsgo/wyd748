"""Validate shipped language resources against the active gameplay catalog.

Run from any directory with python -B tools/client-assets/test_client_locales.py.
Historical packages are needed only for explicit regeneration, not these tests.
"""
from collections import Counter
import copy
import hashlib
import json
from pathlib import Path
import re
import struct
import unittest

import build_client_locales as locales


class ClientLocalesTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.runtime = locales.RUNTIME
        cls.policy = json.loads(locales.POLICY.read_text(encoding='utf-8'))
        cls.base_items = locales.item_rows((cls.runtime / 'ItemList.bin').read_bytes())
        manifest = locales.POLICY.parents[1] / 'deployment/qa-content.json'
        qa = json.loads(manifest.read_text(encoding='utf-8'))
        cls.reserved_ids = {int(index) for index in qa['items']}
        cls.launch_partition = all(not any(cls.base_items[index]) for index in cls.reserved_ids)

    def read(self, language, relative):
        return (self.runtime / language / relative).read_bytes()

    def test_guild_promotion_prompt_uses_the_selected_member_name(self):
        for folder, language in (('', 'EN'), ('EN', 'EN'), ('PT', 'PT')):
            messages = self.read(folder, 'UI/strdef.bin')
            row = bytes(value ^ 0x5a for value in messages[363 * 128:364 * 128])
            text = row.split(b'\0', 1)[0].decode('cp1252')
            self.assertEqual(text, self.policy['messages']['363'][language])

    def test_poison_duration_and_timer_units_are_readable_in_both_locales(self):
        for language in ('EN', 'PT'):
            records = locales.help_records(self.read(language, 'skillhelp.dat'))
            rows = records[5040]
            self.assertIn(b'32', b' '.join(rows))
            self.assertIn(b'4 ', b' '.join(rows[3:]))
            self.assertTrue(all(len(row[9:]) <= 42 for row in rows))
            messages = self.read(language, 'UI/strdef.bin')
            for index in (291, 292, 293):
                row = bytes(x ^ 0x5a for x in messages[index*128:(index+1)*128]).split(b'\0', 1)[0]
                self.assertTrue(row.startswith(b'%d '), (language, index, row))

    def test_huntress_reported_regressions_use_reviewed_formulas(self):
        for language, field in [('', 'skill_help_en'), ('EN', 'skill_help_en'), ('PT', 'skill_help')]:
            records = locales.help_records(self.read(language, 'skillhelp.dat'))
            for key in (5075, 5077, 5079, 5082, 5083, 5090, 5091, 5094):
                expected = [row.encode('cp1252') for row in self.policy[field][str(key)]]
                self.assertEqual(records[key], expected, (language, key))
                self.assertTrue(all(len(row[9:]) <= 42 for row in expected))
        en = locales.help_records(self.read('EN', 'skillhelp.dat'))
        self.assertIn(b'Trade/10', b' '.join(en[5083]))
        self.assertIn(b'monster maximum HP/50 + Capture', b' '.join(en[5090]))
        self.assertIn(b'Capture', b' '.join(en[5094]))
        self.assertNotIn(b'Trade', b' '.join(en[5094]))

    def test_two_weapon_percent_matches_the_owner_selected_rule(self):
        for language, mastery in (('', b'Trade'), ('EN', b'Trade'), ('PT', b'Troca')):
            rows = locales.help_records(self.read(language, 'skillhelp.dat'))[5082]
            text = b' '.join(rows)
            self.assertIn(b'(10 + ' + mastery + b'/20)%', text)
            self.assertIn(b'+26%', text)
            self.assertIn(b'320', text)
            self.assertNotIn(mastery + b'/5', text)
            self.assertNotIn(b'120', text)

    def test_only_translation_resources_are_distributed(self):
        expected = {*locales.TEXT_FILES, 'ItemList.bin', 'Itemname.bin',
                    'itemhelp.dat', 'skillhelp.dat', 'UI/captions.txt'}
        expected = {name for name in expected if name == 'UI/captions.txt' or (self.runtime / name).is_file()}
        for language in ('EN', 'PT'):
            actual = {path.relative_to(self.runtime / language).as_posix()
                      for path in (self.runtime / language).rglob('*') if path.is_file()}
            self.assertEqual(actual, expected)
            self.assertNotIn('SkillData.bin', actual)

    def test_global_chat_help_matches_server_visibility(self):
        for language in ('EN', 'PT'):
            rows = self.read(language, 'UI/command.txt').decode('cp1252').splitlines()
            index = next(i for i, row in enumerate(rows) if row.startswith('33FFFF -- '))
            description = rows[index + 1].lower()
            self.assertIn('global', description)
            self.assertNotIn('allies', description)
            self.assertNotIn('aliados', description)

    def test_item_gameplay_bytes_and_wide_values_remain_canonical(self):
        for language in ('EN', 'PT'):
            data = self.read(language, 'ItemList.bin')
            self.assertEqual(struct.unpack('<I', data[-4:])[0], locales.checksum(data[:-4]))
            items = locales.item_rows(data)
            self.assertEqual(len(items), 6500)
            for index, (base, translated) in enumerate(zip(self.base_items, items)):
                self.assertEqual(base[64:], translated[64:], (language, index))
            self.assertFalse((self.runtime / language / 'ItemListWide.csv').exists())

    def test_sephira_weapons_keep_class_without_level_or_stats(self):
        for index, mask in enumerate((255, 255, 2, 5, 5, 10, 1, 1), start=938):
            row = self.base_items[index]
            self.assertEqual(struct.unpack_from('<5h', row, 70), (0, 0, 0, 0, 0), index)
            self.assertIn((18, mask), struct.iter_unpack('<hh', row[80:128]), index)

    def test_itemname_ids_and_names_match_each_localized_catalog(self):
        expected_ids = set(range(6500))
        if self.launch_partition:
            expected_ids -= self.reserved_ids
        for language in ('', 'EN', 'PT'):
            records = locales.names(self.read(language, 'Itemname.bin'))
            items = locales.item_rows(self.read(language, 'ItemList.bin'))
            for index in self.reserved_ids:
                self.assertEqual(not any(items[index]), self.launch_partition, (language, index))
                if self.launch_partition:
                    self.assertNotIn(index, records, (language, index))
            if not language:
                continue  # The legacy base name table is sparse.
            self.assertEqual(set(records), expected_ids, language)
            for index in expected_ids:
                item = items[index]
                self.assertEqual(item[:64].split(b'\0', 1)[0], records[index], (language, index))

    def test_catalog_labels_and_nightmare_letter(self):
        catalog = locales.catalog_contract()
        for folder in ('', 'EN', 'PT'):
            lang = folder or 'EN'
            names = locales.names(self.read(folder, 'Itemname.bin'))
            rows = locales.item_rows(self.read(folder, 'ItemList.bin'))
            for index in (431, 435, 688, 3020, 3389):
                self.assertEqual(names[index], rows[index][:64].split(b'\0')[0])
                field = 'item_names' if lang == 'PT' else 'english_item_names'
                self.assertEqual(names[index], self.policy[field][str(index)].encode('cp1252'))
            help_rows = locales.help_records(self.read(folder, 'itemhelp.dat'))[5137]
            self.assertEqual(help_rows, locales.nightmare_help(catalog[5137], lang))
            self.assertEqual(re.findall(rb'\d+', b' '.join(r[9:] for r in help_rows)), [b'13', b'12'])
            messages = self.read(folder, 'UI/strdef.bin')
            for key in (53, 350):
                raw = messages[key * 128:(key + 1) * 128]
                text = bytes(x ^ 90 for x in raw).split(b'\0')[0]
                self.assertEqual(text.decode('cp1252'), self.policy['messages'][str(key)][lang])
                self.assertEqual(locales.format_tokens(text), [b'%s', b'%d'] if key == 53 else [])

    def test_removed_mount_slots_are_empty(self):
        catalog = locales.catalog_contract()
        for folder in ('', 'EN', 'PT'):
            names = locales.names(self.read(folder, 'Itemname.bin'))
            rows = locales.item_rows(self.read(folder, 'ItemList.bin'))
            for index in locales.REMOVED_MOUNT_IDS:
                self.assertNotIn(index, catalog)
                self.assertEqual(rows[index], bytes(140), (folder, index))
                self.assertFalse(names.get(index), (folder, index))

    def test_reassigned_items_use_explicit_current_names(self):
        names = locales.names(self.read('PT', 'Itemname.bin'))
        for index in locales.PROTECTED_ITEMS:
            self.assertEqual(names[index], self.policy['item_names'][str(index)].encode('cp1252'))

    def test_new_and_imported_item_names_use_reviewed_aliases(self):
        for language, field in (('EN', 'english_item_names'), ('PT', 'item_names')):
            records = locales.names(self.read(language, 'Itemname.bin'))
            for key, text in self.policy[field].items():
                index = int(key)
                if self.launch_partition and index in self.reserved_ids:
                    self.assertNotIn(index, records, (language, index))
                else:
                    self.assertEqual(records[index], text.encode('cp1252'), (language, index))

    def test_custom_help_and_repliction_rules_survive_translation(self):
        for language in ('EN', 'PT'):
            records = locales.help_records(self.read(language, 'itemhelp.dat'))
            canonical = locales.help_records((self.runtime / 'itemhelp.dat').read_bytes())
            self.assertEqual(set(records), set(canonical))
            custom = b' '.join(line[9:] for line in records[3022])
            self.assertIn(b'+9', custom)
            self.assertIn(b'+10', custom)
            self.assertIn(b'+11', custom)
            for index in range(4016, 4026):
                text = b' '.join(line[9:] for line in records[index])
                self.assertIn(str(6 if index < 4021 else 9).encode(), text)
                self.assertNotIn(b'30%', text)

    def test_reviewed_help_after_skill_overrides(self):
        canonical = locales.help_records((self.runtime / 'itemhelp.dat').read_bytes())
        self.assertEqual([row.rstrip().decode('cp1252') for row in canonical[4153]], self.policy['item_help_en']['4153'])
        for lang in ('EN', 'PT'):
            items = locales.help_records(self.read(lang, 'itemhelp.dat'))
            skills = locales.help_records(self.read(lang, 'skillhelp.dat'))
            items.update(skills)
            for key, body in items.items():
                for line in body:
                    line.decode('cp1252')
                    self.assertNotIn(b'\xa1\xd8', line, (lang, key))
                    self.assertNotRegex(line, rb'[a-zA-Z]_[a-zA-Z]', (lang, key))
            skeleton = b' '.join(row[9:] for row in items[4153])
            self.assertIn(b'Skeleton' if lang == 'EN' else b'Esqueleto', skeleton)
            self.assertIn(b'30 days' if lang == 'EN' else b'30 dias', skeleton)
            self.assertEqual([row[:8] for row in items[4153][-3:]], [b'FF0000FF'] * 3, lang)
            if lang == 'EN':
                for key, body in self.policy['item_help_en'].items():
                    self.assertEqual([row.rstrip().decode('cp1252') for row in items[int(key)]], body)
        untouched = {800: [b'FFFFFFFF ITEM_ID'] * 9}
        self.assertEqual(locales.localized_help(untouched, []), locales.encode_help(untouched))

    def test_help_rows_fit_native_buffers(self):
        for language in ('EN', 'PT'):
            for name in ('itemhelp.dat', 'skillhelp.dat'):
                for index, rows in locales.help_records(self.read(language, name)).items():
                    self.assertEqual(len(rows), 9, (language, name, index))
                    for row in rows:
                        self.assertRegex(row, rb'^[0-9A-Fa-f]{8} ')
                        self.assertLess(len(row[9:]), 128, (language, name, index))

    def test_angel_item_help_matches_kr_bonuses(self):
        bonuses = {
            3900: [16], 3901: [32], 3902: [16, 32],
            3903: [16], 3904: [32], 3905: [16, 32],
            3906: [16], 3907: [32], 3908: [16, 32],
            3911: [32], 3912: [32], 3913: [32],
            3914: [16, 32], 3915: [18, 50],
        }
        paths = [self.runtime / directory / 'itemhelp.dat' for directory in ('.', 'EN', 'PT')]
        for path in paths:
            records = locales.help_records(path.read_bytes())
            for index, expected in bonuses.items():
                text = b' '.join(records[index])
                actual = [int(value) for value in re.findall(rb'\+(\d+)%', text)]
                self.assertEqual(actual, expected, (path, index))

    def test_skill_ids_and_formula_numbers_match_current_help(self):
        english = locales.help_records(self.read('EN', 'skillhelp.dat'))
        portuguese = locales.help_records(self.read('PT', 'skillhelp.dat'))
        self.assertEqual(len(english), 102)
        self.assertEqual(set(english), set(portuguese))
        for index in english:
            numbers = lambda rows: Counter(re.findall(rb'\d+(?:[.,]\d+)*', b' '.join(row[9:] for row in rows)))
            self.assertEqual(numbers(english[index]), numbers(portuguese[index]), index)

    def test_quest_keys_levels_and_page_boundaries_are_unchanged(self):
        for suffix in ('', '2', '3'):
            en = self.read('EN', f'UI/QuestSubjects{suffix}.txt').splitlines()
            pt = self.read('PT', f'UI/QuestSubjects{suffix}.txt').splitlines()
            self.assertEqual(len(en), len(pt))
            for before, after in zip(en, pt):
                self.assertEqual(before[:11], after[:11])
                self.assertEqual(re.search(rb'\bLV\s*\d+', before)[0], re.search(rb'\bLV\s*\d+', after)[0])
            for language in ('EN', 'PT'):
                pages = self.read(language, f'UI/QuestContents{suffix}.txt').splitlines()
                self.assertEqual(len(pages), len(en) * 20)
                for row in pages:
                    self.assertRegex(row, rb'^[0-9A-Fa-f]{6}( |$)')
                    self.assertLess(len(row[7:]), 128)

    def test_quest_numeric_rules_preserve_current_values(self):
        for suffix, indices in (('', (1, 3, 5, 6, 8, 9, 10, 11, 12)), ('3', (1, 2, 3, 4))):
            en = self.read('EN', f'UI/QuestContents{suffix}.txt').splitlines()
            pt = self.read('PT', f'UI/QuestContents{suffix}.txt').splitlines()
            for index in indices:
                numbers = lambda rows: Counter(re.findall(rb'\d+', b' '.join(row[7:] for row in rows)))
                self.assertEqual(numbers(en[index * 20:(index + 1) * 20]),
                                 numbers(pt[index * 20:(index + 1) * 20]), (suffix, index))

    def test_server_messages_keep_printf_contracts_and_valid_checksum(self):
        en = self.read('EN', 'UI/strdef.bin'); pt = self.read('PT', 'UI/strdef.bin')
        self.assertEqual(len(en), len(pt))
        self.assertEqual(struct.unpack('<I', pt[-4:])[0], locales.checksum(pt[:-4]))
        for offset in range(0, len(en) - 4, 128):
            decode = lambda data: bytes(value ^ 0x5a for value in data[offset:offset + 128]).split(b'\0', 1)[0]
            self.assertEqual(locales.format_tokens(decode(en)), locales.format_tokens(decode(pt)), offset // 128)

    def test_mystic_land_messages_are_localized_with_english_fallback(self):
        for language in ('EN', 'PT'):
            data = self.read(language, 'UI/strdef.bin')
            self.assertEqual(struct.unpack('<I', data[-4:])[0], locales.checksum(data[:-4]))
            for index in range(440, 445):
                raw = data[index * 128:(index + 1) * 128]
                text = bytes(value ^ 0x5a for value in raw).split(b'\0', 1)[0].decode('cp1252')
                self.assertEqual(text, self.policy['messages'][str(index)][language])
        base = (self.runtime / 'UI/strdef.bin').read_bytes()
        self.assertEqual(base, self.read('EN', 'UI/strdef.bin'))
        self.assertEqual(locales.message_overrides(base, self.policy['messages'], 'UNKNOWN'), base)
        gap = str((len(base) - 4) // 128 + 1)
        for invalid in ({gap: {'EN': 'Gap'}}, {'445': {'EN': '%d', 'PT': '%s'}},
                        {'445': {'EN': 'x' * 128}}, {'445': {'EN': 'Bad\nrow'}}):
            with self.assertRaises(ValueError):
                locales.message_overrides(base, invalid, 'PT')

    def test_pvp_and_ancient_tooltip_resources(self):
        expected_effects = {2171: (57, 12), 2175: (57, 10),
                            **{i: (76, 10) for i in range(3641, 3645)},
                            **{i: (75, 30) for i in range(3701, 3705)}}
        for language in ('.', 'EN', 'PT'):
            catalog = locales.item_rows(self.read(language, 'ItemList.bin'))
            for item, (effect, value) in expected_effects.items():
                self.assertIn((effect, value), struct.iter_unpack('<hh', catalog[item][80:128]))
            messages = self.read(language, 'UI/strdef.bin')
            for row, args in ((435, (4, 2)), (436, (2, 4)), (438, (37,)), (439, (60,))):
                text = bytes(x ^ 0x5a for x in messages[row * 128:(row + 1) * 128])
                text = text.split(b'\0', 1)[0].decode('cp1252')
                locale = 'PT' if language == 'PT' else 'EN'
                self.assertEqual(text, self.policy['messages'][str(row)][locale])
                self.assertTrue(text % args)

    def test_official_npc_messages_preserve_locale_and_parameter_contract(self):
        base = (self.runtime / 'UI/strdef.bin').read_bytes()
        for language in ('EN', 'PT'):
            data = self.read(language, 'UI/strdef.bin')
            self.assertEqual(struct.unpack('<I', data[-4:])[0], locales.checksum(data[:-4]))
            for index in range(445, 452):
                raw = data[index * 128:(index + 1) * 128]
                text = bytes(value ^ 0x5a for value in raw).split(b'\0', 1)[0]
                self.assertEqual(text.decode('cp1252'), self.policy['messages'][str(index)][language])
                self.assertLess(len(text), 128)
                self.assertEqual(locales.format_tokens(text), [b'%s', b'%s'] if index == 451 else [])
        self.assertEqual(base, self.read('EN', 'UI/strdef.bin'))
        self.assertEqual(locales.message_overrides(base, self.policy['messages'], 'UNKNOWN'), base)

    def test_project_travel_and_oath_contracts(self):
        for folder in ('', 'EN', 'PT'):
            language = folder or 'EN'
            data = self.read(folder, 'UI/PotalPos.txt')
            self.assertEqual(locales.hunting_rows(data), data)
            self.assertEqual(len(data.splitlines()), 60)
            self.assertTrue(data.splitlines()[3].endswith(b'2529 1881'))
            messages = self.read(folder, 'UI/strdef.bin')
            row = bytes(x ^ 90 for x in messages[300*128:301*128]).split(b'\0')[0]
            self.assertEqual(row.decode('cp1252'), locales.oath_messages()['300'][language])
            self.assertLessEqual(len(row[33:]), 33)
            self.assertIn(b'100', row[:33])
            self.assertIn(b'EXP', row[:33])
            help_rows = locales.help_records(self.read(folder, 'itemhelp.dat'))
            for item in range(4106, 4110):
                warning = b' '.join(help_rows[item])
                self.assertRegex(warning, rb'100[ _]+[Mm]il')
                self.assertIn(b'EXP', warning)
            self.assertEqual(locales.message_overrides(messages, {}, language), messages)

    def test_required_gameplay_actions(self):
        for lang in ('', 'EN', 'PT'):
            data = self.read(lang, 'UI/strdef.bin')
            self.assertEqual(locales.checksum(data[:-4]), struct.unpack('<I', data[-4:])[0])
            for index in (152, 364, 365, 407, 409):
                start = index * 128
                text = bytes(x ^ 90 for x in data[start:start+128]).split(b'\0')[0]
                self.assertTrue(text.strip())
                self.assertFalse(locales.format_tokens(text))
                if index != 152:
                    self.assertEqual(text.decode('cp1252'), self.policy['messages'][str(index)][lang or 'EN'])
                if index in (152, 407):
                    self.assertLessEqual(len(text), 34)

    def test_extended_ui_actions(self):
        scenes = locales.ROOT / 'SOURCE/CLIENT/TMProject748/internal/app/scenes'
        keys = ['kChannelTransferPending', 'kRuneDonationCaption', 'kMoveCloserToInteract', 'kGuildSubLeader']
        for lang in ('EN', 'PT'):
            data = self.read(lang, 'UI/UIString.txt')
            locales.validate_ui_strings(data)
            with self.assertRaises(ValueError):
                locales.validate_ui_strings(data + b'231\tReserved\r\n')
            for row in range(346, 350):
                self.assertTrue(any(line.startswith(str(row).encode() + b'\t') for line in data.splitlines()))
        for suffix, key in zip(('SessionPackets', 'Events', 'Input', 'UI'), keys):
            text = (scenes / ('TMFieldScene' + suffix + '.cpp')).read_text(encoding='utf8')
            self.assertIn('ui_text::RowOr(g_UIString, ui_text::' + key, text)

    def test_ui_string_indices_preserve_current_contract(self):
        def parse(data):
            result = {}
            for row in data.splitlines():
                if not row.strip(): continue
                index, text = row.split(None, 1)
                self.assertNotIn(int(index), result)
                self.assertLess(len(text), 64)
                result[int(index)] = text
            return result
        en = parse(self.read('EN', 'UI/UIString.txt')); pt = parse(self.read('PT', 'UI/UIString.txt'))
        self.assertEqual(set(en), set(pt))
        # Row 231 remains reserved.
        self.assertEqual(set(pt), locales.UI_STRING_IDS)
        self.assertEqual(self.read('', 'UI/UIString.txt'), self.read('EN', 'UI/UIString.txt'))
        for index in range(267, 414):
            self.assertTrue(en[index] and pt[index])
        for rows in (en, pt):
            self.assertEqual(locales.format_tokens(rows[328]), [b'%s'])
            self.assertEqual(locales.format_tokens(rows[329]), [b'%s'])
            self.assertEqual(locales.format_tokens(rows[339]), [b'%u'])
            self.assertEqual(locales.format_tokens(rows[351]), [b'%u'])
            for index in range(352, 414):
                self.assertEqual(locales.format_tokens(rows[index]), locales.format_tokens(en[index]))
        self.assertEqual(en[273].decode("cp1252"), "Base chance")
        self.assertEqual(en[274].decode("cp1252"), "With bonus")
        self.assertEqual(pt[273].decode("cp1252"), "Chance base")
        self.assertEqual(pt[274].decode("cp1252"), "Com bônus")
        self.assertEqual(pt[287].decode("cp1252"), "Bônus de drop:")
        self.assertEqual(pt[285].decode("cp1252"), "Busque monstros pelo nome.")
        self.assertEqual(pt[286].decode("cp1252"), "Busque itens pelo nome ou ID.")
        self.assertEqual(en[343].decode("cp1252"), "Kingdom War Field")
        self.assertEqual(pt[343].decode("cp1252"), "Campo da Guerra dos Reinos")
        self.assertEqual(locales.canonical_resource_sha256('UI/UIString.txt', self.read('', 'UI/UIString.txt')),
                         self.policy['canonical_text_sha256']['UI/UIString.txt'])
        policy_rows = {}
        for row in self.policy['files']['UI/UIString.txt'].splitlines():
            index, text = row.split(None, 1)
            policy_rows[int(index)] = text
        for index in range(267, 414):
            self.assertEqual(pt[index].decode("cp1252"), policy_rows[index], index)

    def test_custom_help_pagination_and_command_tokens_are_preserved(self):
        for name in ('interface.txt', 'interface1.txt', 'interface2.txt', 'interface3.txt',
                     'etc.txt', 'chat.txt', 'command.txt', 'hellStoredesc.txt'):
            self.assertEqual(len(self.read('EN', 'UI/' + name).splitlines()),
                             len(self.read('PT', 'UI/' + name).splitlines()), name)
        for language in ('EN', 'PT'):
            interface = self.read(language, 'UI/interface.txt')
            for token in (b'Shift', b'Ctrl', b'FFFFAA F / D'):
                self.assertIn(token, interface)
            # No key toggles automatic combat, so Help must not promise one.
            self.assertNotIn(b'C.C.', interface)

    def test_help_covers_all_server_player_aliases_and_client_commands(self):
        root = Path(__file__).resolve().parents[2]
        source = (root / 'SOURCE/SERVER/internal/game/commands.go').read_text(encoding='utf-8')
        aliases = source.split('var chatCommandAliases = map[string]string{', 1)[1].split('}', 1)[0]
        required = set(re.findall(r'"([a-z]+)"\s*:', aliases))
        required.update(['tab', *('tab' + str(n) for n in range(2, 10)), 'snd', 'fps', 'help'])
        required -= {'clearinv', 'limparinv'}  # The trash button of the inventory sends it.
        for language in ('EN', 'PT'):
            commands = self.read(language, 'UI/command.txt')
            documented = set(re.findall(rb'/([a-z][a-z0-9]*)', commands.lower()))
            self.assertTrue({name.encode() for name in required} <= documented,
                            (language, required - {name.decode() for name in documented}))
            for token in (b'guildon', b'guildoff', b'effects', b'effects2', b'effectold', b'exp'):
                self.assertIn(token, commands)
            for token in (b'/goto', b'/summonguildmembers', b'/endwar', b'/endallies', b'/town'):
                self.assertNotIn(token, commands.lower())
            rows = commands.splitlines()
            self.assertGreater(len(rows), 100)
            self.assertLessEqual(len(rows), 256)
            for row in rows:
                self.assertRegex(row, rb'^[0-9A-F]{6}( |$)')
                self.assertLessEqual(len(row[7:]), 66)
                row.decode('cp1252')
        self.assertEqual(self.read('', 'UI/command.txt'), self.read('EN', 'UI/command.txt'))
        self.assertEqual(locales.canonical_resource_sha256('UI/command.txt', self.read('', 'UI/command.txt')),
                         self.policy['canonical_text_sha256']['UI/command.txt'])
        self.assertEqual(self.read('PT', 'UI/command.txt').decode('cp1252').replace('\r\n', '\n'),
                         self.policy['files']['UI/command.txt'])

    def test_help_frame_tabs_pages_and_scroll_lists_share_the_centered_root(self):
        data = self.read('', 'UI/FieldScene2.bin')
        sizes = {1: 40, 2: 40, 3: 32, 6: 52, 10: 48, 12: 52, 13: 184, 15: 28, 16: 40}
        parents = {}; offset = 0
        while offset < len(data):
            kind, = struct.unpack_from('<i', data, offset)
            offset += 4
            control, parent = struct.unpack_from('<ii', data, offset)
            if control == 864 or 865 <= control <= 874 or control == 879 or 6055 <= control <= 6076:
                self.assertNotIn(control, parents)
            parents[control] = parent
            offset += sizes[kind]
        self.assertEqual(offset, len(data))
        for control in (865, 866, 867, 869, 870, 871, 872, 873, 874, 879, 6055,
                        *range(6064, 6077)):
            seen = set()
            while control != 864:
                self.assertNotIn(control, seen)
                seen.add(control)
                self.assertIn(control, parents)
                control = parents[control]

    def test_skill_slot_and_artisan_cost_layout(self):
        data = self.read('', 'UI/FieldScene2.bin')
        sizes = {1: 40, 2: 40, 3: 32, 6: 52, 10: 48, 12: 52, 13: 184, 15: 28, 16: 40}
        controls = {}
        offset = 0
        while offset < len(data):
            kind, control, parent = struct.unpack_from('<iii', data, offset)
            if control in (547, 548, 549, 6133, 6139, 6532, 6533):
                self.assertNotIn(control, controls)
                controls[control] = kind, parent, struct.unpack_from('<9i', data, offset + 12)
                if kind == 12:
                    controls[control] += struct.unpack_from('<2i', data, offset + 48)
            offset += 4 + sizes[kind]
        self.assertEqual(offset, len(data))
        for control in (547, 548, 549):
            self.assertEqual(controls[control][:2], (16, 1905))
            self.assertEqual(controls[control][2][0], -1)
        for number, label, parent, x, y, index in ((6133, 6139, 6110, 109, 233, 168),
                                                    (6532, 6533, 6512, 120, 299, 202)):
            self.assertEqual(controls[number][:2], (12, parent))
            self.assertEqual(controls[label][:2], (12, parent))
            self.assertEqual(controls[number][2][1:4], (x, y, 65))
            self.assertEqual(controls[number][3:], (1, index))
            _, left, top, width, *_ = controls[label][2]
            self.assertEqual(top, y)
            self.assertLess(left + width, x)
            self.assertEqual(controls[label][3:], (3, 345))
        for language, label, cost in (('EN', b'Cost', b'50,000,000'), ('PT', b'Custo', b'50.000.000')):
            strings = dict(row.split(None, 1) for row in self.read(language, 'UI/UIString.txt').splitlines())
            self.assertEqual((strings[b'345'], strings[b'168'], strings[b'202']), (label, cost, b'0'))

    def test_caption_keys_cover_all_shared_layout_captions(self):
        def parse(language):
            result = {}
            for row in self.read(language, 'UI/captions.txt').splitlines():
                key, value = row.split(b'\t', 1)
                self.assertNotIn(key, result)
                self.assertLess(len(value), 128)
                result[key] = value
            return result
        en = parse('EN'); pt = parse('PT')
        self.assertEqual(set(en), set(pt))
        self.assertEqual(len(pt), 259)
        for key in en:
            self.assertTrue((self.runtime / 'UI' / key.decode().split(':')[0]).is_file())

    def test_changed_canonical_help_requires_translation_review(self):
        policy = copy.deepcopy(self.policy)
        policy['canonical_text_sha256']['skillhelp.dat'] = '0' * 64
        with self.assertRaisesRegex(ValueError, 'Canonical text changed: skillhelp.dat'):
            locales.build(self.runtime, Path('unused-historical-input'), policy)

    def test_canonical_resource_hash_normalizes_only_text_line_endings(self):
        content = b'line\nnext\xe9\n'
        windows_content = content.replace(b'\n', b'\r\n')
        self.assertEqual(locales.canonical_resource_sha256('UI/interface.txt', windows_content),
                         hashlib.sha256(content).hexdigest())
        self.assertNotEqual(locales.canonical_resource_sha256('UI/interface.txt', content.replace(b'next', b'new')),
                            hashlib.sha256(content).hexdigest())
        self.assertEqual(locales.canonical_resource_sha256('UI/strdef.bin', windows_content),
                         hashlib.sha256(windows_content).hexdigest())

    def test_changed_catalog_or_names_requires_translation_review(self):
        for field, message in (('canonical_itemlist_sha256', 'Canonical item catalog changed'),
                               ('canonical_itemname_sha256', 'Canonical item names changed')):
            policy = copy.deepcopy(self.policy)
            if self.launch_partition and field == 'canonical_itemname_sha256':
                # Let the launch catalog reach the name guard without changing the beta input policy.
                policy['canonical_itemlist_sha256'] = hashlib.sha256(self.read('', 'ItemList.bin')).hexdigest()
            policy[field] = '0' * 64
            with self.assertRaisesRegex(ValueError, message):
                locales.build(self.runtime, Path('unused-historical-input'), policy)


if __name__ == '__main__':
    unittest.main(verbosity=2)
