"""Check the player role grants that the Compose project applies on each start."""
from pathlib import Path
import unittest

VPS = Path(__file__).resolve().parent / "vps"
SQL = (VPS / "player-privileges.sql").read_text(encoding="utf-8")


class PlayerPrivileges(unittest.TestCase):
    def test_guild_mark_projection_is_read_only(self):
        grant = "GRANT SELECT ON public.player_guild_mark_targets TO wyd_player;"
        self.assertEqual(SQL.count(grant), 1)
        self.assertNotIn("player_guild_mark_targets", SQL.replace(grant, ""))

    def test_compose_installs_the_registration_check(self):
        self.assertIn("FUNCTION public.wyd_check_player_registration()", SQL)
        self.assertIn("TRIGGER wyd_player_registration BEFORE INSERT ON public.accounts", SQL)
        compose = (VPS / "compose/compose.yaml").read_text(encoding="utf-8")
        self.assertIn("--single-transaction, -f, /player-privileges.sql]", compose)
        self.assertIn("../player-privileges.sql:/player-privileges.sql:ro", compose)


if __name__ == "__main__":
    unittest.main()
