"""Reconcile two native mounted combat probe streams with distinct local server events."""

import argparse
import csv
import json
import re
import sys
from collections import defaultdict
from datetime import datetime
from pathlib import Path


def server_hits(lines, account, field_actor, utc_window):
    hits = defaultdict(list)
    session = None
    entered = False
    cast = None
    for line in lines:
        row = re.match(r"([\d/]+ [\d:]+) \[#(\d+)\] (.*)", line)
        if not row:
            continue
        clock, sender, message = row.groups()
        if message.startswith(f'LOGIN account="{account}"'):
            if session is not None:
                raise ValueError("Select one combat session per account")
            admission = datetime.strptime(clock, "%Y/%m/%d %H:%M:%S").timestamp()
            if not utc_window[0] - 1 < admission <= utc_window[1]:
                raise ValueError(f"Server admission outside the launch window for {account}")
            session = sender
        if session != sender:
            continue
        entry = re.match(r"ENTER-WORLD .*? id=(\d+)\b", message)
        if entry:
            if entered or int(entry[1]) != field_actor:
                raise ValueError(f"Server actor differs from the probe session for {account}")
            entered = True
        if not entered:
            continue
        physical = re.match(r"attacked mob id=(\d+) .*? dmg=(\d+)\b", message)
        spell = re.match(r"skill=(\d+) .*? mob=(\d+) dmg=(\d+)\b.*?magic=true\b", message)
        execute = re.match(r'executed skill=(\d+) .*? targets=1\b.*?magic=true\b', message)
        kill = re.match(r"KILLED mob id=(\d+) .*?calculated_damage=(\d+) applied=(\d+)\b", message)
        if physical:
            key = (-1, *map(int, physical.groups()))
        elif spell:
            key = tuple(map(int, spell.groups()))
        elif kill and cast and cast[0] == clock and int(kill[3]) > 0:
            key = (cast[1], int(kill[1]), int(kill[2]))
        else:
            if execute:
                cast = (clock, int(execute[1]))
            elif not message.startswith("DROP "):
                cast = None
            continue
        cast = None
        if key[2] > 0:
            hits[key].append(datetime.strptime(clock, "%Y/%m/%d %H:%M:%S").timestamp())
    if not entered:
        raise ValueError(f"Missing server field entry for {account}")
    return hits


def packets(rows, event):
    return sorted(set((int(tick), int(skill), int(actor), int(target), int(value), int(mount))
                      for tick, kind, skill, actor, target, value, mount in rows
                      if kind == event and int(value) > 0 and (event != "outgoing" or int(mount) > 0)))


def reconcile(own, peer, hits, boot_epoch):
    outgoing = packets(own, "outgoing")
    observer = defaultdict(list)
    for tick, skill, actor, target, value, _ in packets(peer, "observer"):
        observer[skill, actor, target, value].append(tick)
    result = []
    for tick, skill, actor, target, value, mount in outgoing:
        server = hits.get((skill, target, value), [])
        peers = observer[skill, actor, target, value]
        received = min(peers, key=lambda t: abs(t - tick), default=None)
        clock = tick / 1000 + boot_epoch
        logged = min(server, key=lambda t: abs(t - clock), default=None)
        if received is None or abs(received - tick) > 1000 or logged is None or abs(logged - clock) > 2:
            continue
        peers.remove(received)
        server.remove(logged)
        result.append((skill, actor, target, value, mount, tick, received))
    return result


def read_packets(folder, session, start, end):
    paths = list(folder.glob("RenderCombat-*.tsv"))
    if not re.fullmatch(r"[0-9a-f]{32}", session) or paths != [folder / f"RenderCombat-{session}.tsv"]:
        raise ValueError(f"Expected one probe stream in {folder}")
    with paths[0].open(encoding="utf-8-sig", newline="") as source:
        reader = csv.reader(source, delimiter="\t")
        if next(reader, None) != ["session", session]:
            raise ValueError(f"Receipt belongs to a different launch in {folder}")
        rows = list(reader)
    if any(len(row) != 7 or not start <= int(row[0]) <= end for row in rows):
        raise ValueError(f"Receipt outside the recorded launch window in {folder}")
    if sum(row[1] == "field" for row in rows) != 1:
        raise ValueError(f"Expected one field entry in {folder}")
    return rows


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("run", type=Path)
    parser.add_argument("locale", choices=("EN", "PT"))
    parser.add_argument("rider_account")
    parser.add_argument("observer_account")
    args = parser.parse_args()
    server = (args.run / "server.log").read_text(encoding="utf-8-sig").splitlines()
    run = json.loads((args.run / "session.json").read_text(encoding="utf-8-sig"))
    clients = run["clients"]
    if (args.rider_account.casefold() == args.observer_account.casefold()
            or run["locale"] != args.locale or clients["rider"]["account"] != args.rider_account
            or clients["observer"]["account"] != args.observer_account
            or clients["rider"]["session"] == clients["observer"]["session"]):
        raise ValueError("Combat run identity mismatch")
    start, end = run["startTick"], run["endTick"]
    if end <= start or abs((run["endUtcMs"] - run["startUtcMs"]) - (end - start)) > 1000:
        raise ValueError("Unstable host clock during the combat run")
    boot_epoch = (run["startUtcMs"] - start) / 1000
    rider, observer = (read_packets(args.run / f"{backend}-run", clients[backend]["session"], start, end)
                   for backend in ("rider", "observer"))
    results = []
    actors = set()
    for backend, own, peer, account in (("rider", rider, observer, args.rider_account),
                                        ("observer", observer, rider, args.observer_account)):
        actor = next(int(row[3]) for row in own if row[1] == "field")
        if actor <= 0 or actor in actors:
            raise ValueError("Expected distinct field actors")
        actors.add(actor)
        if any(int(row[3]) != actor for row in own if row[1] == "outgoing"):
            raise ValueError(f"Unexpected outgoing actor for {backend}")
        hits = server_hits(server, account, actor, (run["startUtcMs"] / 1000, run["endUtcMs"] / 1000))
        rows = reconcile(own, peer, hits, boot_epoch)
        if not any(r[0] == -1 for r in rows) or not any(r[0] >= 0 for r in rows):
            raise ValueError(f"Missing mounted physical or spell damage for {backend}")
        results.extend((backend, args.locale, *r) for r in rows)

    writer = csv.writer(sys.stdout, delimiter="\t", lineterminator="\n")
    writer.writerow(("backend", "language", "skill", "actor", "target", "damage", "mount", "receipt", "observerReceipt"))
    writer.writerows(results)


if __name__ == "__main__":
    main()
