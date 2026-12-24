"""Require one successful execution of each database contract in Go JSON logs."""

import json
import re
import sys

PORTAL = ("wydgo/internal/playerportal", "TestPlayerDatabaseIntegration")
RESTORE = ("wydgo/internal/playerportal", "TestRestoredGameDatabase")
SERVER = {
    RESTORE,
    ("wydgo/internal/playerportal", "TestGuildMark41RowsBeforeExport"),
    ("wydgo/internal/authlimit", "TestDurableQuotaIntegration"),
    ("wydgo/internal/payments", "TestPaymentOrdersIntegration"),
    ("wydgo/cmd/server", "TestStartWebAdminPostgres"),
    ("wydgo/internal/store", "TestEconomyHistoryRecordsOneEventSetPerCommit"),
    ("wydgo/internal/store", "TestEconomyAuditFindsEachDefect"),
    ("wydgo/internal/store", "TestPostgresPremiumPurchaseWaitsForConcurrentCatalogEdit"),
    ("wydgo/internal/store", "TestUpgradePostgresSchemaKeepsPlayers"),
    ("wydgo/internal/game", "TestEconomyMirrorPostgres"),
}


def verify_report(path, required):
    results = {key: [] for key in SERVER | {PORTAL}}
    packages = {package: [] for package, _ in required}
    restore_counts = []
    with open(path, encoding="utf-8") as stream:
        for line in stream:
            event = json.loads(line)
            package, test = event.get("Package"), event.get("Test")
            key = package, test
            action = event["Action"]
            if key in results and action in {"run", "pass", "fail", "skip"}:
                results[key].append(action)
            if test is None and package in packages and action in {"start", "pass", "fail", "skip"}:
                packages[package].append(action)
            if key == RESTORE and action == "output" and event["Output"].startswith("RESTORED_ACCOUNTS="):
                restore_counts.append(event["Output"].strip())

    problems = []
    for key, actions in sorted(results.items()):
        expected = ["run", "pass"] if key in required else []
        if actions != expected:
            problems.append(f"{' '.join(key)}: expected {expected}, got {actions}")
    for package, actions in sorted(packages.items()):
        if actions != ["start", "pass"]:
            problems.append(f"{package}: expected package start and pass, got {actions}")
    if RESTORE in required and (len(restore_counts) != 1 or
                                not re.fullmatch(r"RESTORED_ACCOUNTS=[1-9][0-9]*", restore_counts[0])):
        problems.append("Restore must report one positive restored account count")
    return problems


def main(paths):
    if len(paths) != 2:
        print("Supply the portal report followed by the server report", file=sys.stderr)
        return 2

    failed = False
    for path, required in zip(paths, ({PORTAL}, SERVER)):
        try:
            problems = verify_report(path, required)
        except (OSError, ValueError, KeyError, AttributeError, TypeError) as error:
            problems = [f"Cannot read database test receipt: {error}"]
        for problem in problems:
            print(f"{path}: {problem}", file=sys.stderr)
        if not problems:
            print(f"{path}: verified {len(required)} database tests")
        failed |= bool(problems)
    return int(failed)


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
