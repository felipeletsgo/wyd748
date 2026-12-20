#!/usr/bin/env bash
# The release can check an installed migration. Applying it is a separate operation.
set -euo pipefail
migration="$(dirname "$0")/player-privileges.sql"
expected=$(python3 -B - "$migration" <<'PY'
import hashlib
from pathlib import Path
import sys

text = Path(sys.argv[1]).read_text(encoding="utf-8")
body = text.split("FUNCTION public.wyd_check_player_registration()", 1)[1].split("$$")[1]
print(hashlib.sha256(body.encode()).hexdigest())
PY
)
actual=$(timeout -s KILL 5s runuser -u postgres -- psql -X -qAt -p 5433 -d wydgo -v ON_ERROR_STOP=1 <<'SQL'
SELECT encode(sha256(convert_to(replace(p.prosrc, E'\r\n', E'\n'), 'UTF8')), 'hex')
FROM pg_trigger t JOIN pg_proc p ON p.oid=t.tgfoid
WHERE t.tgrelid='public.accounts'::regclass
  AND t.tgname='wyd_player_registration' AND t.tgenabled IN ('O','A')
  AND t.tgtype=7 AND t.tgqual IS NULL AND NOT t.tgisinternal
  AND p.oid=to_regprocedure('public.wyd_check_player_registration()');
SQL
) || { code=$?; echo "Registration revision query failed ($code)" >&2; exit "$code"; }
if [[ $actual != "$expected" ]]; then
    echo 'Registration revision mismatch. See DOCS/server/data-layout.md and tools/deployment/vps/player-privileges.sql for the authorized migration.' >&2
    exit 1
fi
