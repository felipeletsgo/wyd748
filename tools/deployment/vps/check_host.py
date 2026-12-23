#!/usr/bin/env python3
"""Measure a candidate Linux host before a migration. It installs and sends nothing.

Each round loads every processor for a short time, because a crowded host
shows steal only under load. Then it writes and flushes 8 KiB blocks, like
the write-ahead log of PostgreSQL. The limits are initial operator values.
"""
import argparse
import multiprocessing
import os
import sys
import tempfile
import time

LIMITS = {"processors": 4, "memory_gib": 7.5, "steal": 3.0, "shared_speed": 0.4, "flush_p99_ms": 10.0}
FLUSHES = 200


def cpu_times(text):
    """Return (total, steal) of the first line of /proc/stat."""
    fields = text.splitlines()[0].split()
    if fields[0] != "cpu" or len(fields) < 9:
        raise ValueError("unsupported /proc/stat")
    values = [int(value) for value in fields[1:9]]  # guest time is already part of user time
    return sum(values), values[7]


def steal_percent(before, after):
    total = after[0] - before[0]
    return 100.0 * (after[1] - before[1]) / total if total > 0 else 0.0


def percentile(values, share):
    ordered = sorted(values)
    return ordered[min(len(ordered) - 1, int(len(ordered) * share))]


def spin(seconds):
    """Count fixed work in one process."""
    end, count = time.monotonic() + seconds, 0
    while time.monotonic() < end:
        sum(range(20000))
        count += 1
    return count / seconds


def flush_times(directory, count=FLUSHES):
    """Return the time of each 8 KiB write and flush in milliseconds."""
    block, times = os.urandom(8192), []
    with tempfile.TemporaryFile(dir=directory, buffering=0) as output:
        for _ in range(count):
            start = time.perf_counter()
            output.write(block)
            os.fsync(output.fileno())
            times.append((time.perf_counter() - start) * 1000)
    return times


def verdict(result):
    """Return the failed limits of one complete measurement."""
    failed = [name for name in ("processors", "memory_gib", "shared_speed") if result[name] < LIMITS[name]]
    return failed + [name for name in ("steal", "flush_p99_ms") if result[name] > LIMITS[name]]


def read(path):
    with open(path, encoding="ascii") as source:
        return source.read()


def measure(minutes, directory, load_seconds=5.0, pause=60.0):
    processors = len(os.sched_getaffinity(0))
    memory = int(read("/proc/meminfo").split("MemTotal:")[1].split()[0]) / 1024 / 1024
    steals, ratios, flushes, worst = [], [], [], 0.0
    with multiprocessing.Pool(processors) as pool:
        for number in range(max(1, minutes)):
            started = time.monotonic()
            alone = pool.apply(spin, (load_seconds / 2,))
            before = cpu_times(read("/proc/stat"))
            together = pool.map(spin, [load_seconds] * processors, chunksize=1)
            steal = steal_percent(before, cpu_times(read("/proc/stat")))
            ratio = sum(together) / processors / alone
            times = flush_times(directory)
            steals.append(steal)
            ratios.append(ratio)
            flushes += times
            worst = max(worst, max(times))
            print(f"{time.strftime('%Y-%m-%d %H:%M')} steal={steal:.1f}% speed={alone:.0f} "
                  f"shared_speed={ratio:.2f} flush_p99={percentile(times, 0.99):.1f}ms", flush=True)
            if number + 1 < minutes:
                time.sleep(max(0.0, pause - (time.monotonic() - started)))
    return {"processors": processors, "memory_gib": memory, "steal": percentile(steals, 0.95),
            "shared_speed": percentile(ratios, 0.05), "flush_p99_ms": percentile(flushes, 0.99), "flush_max_ms": worst}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--minutes", type=int, default=60, help="one round each minute")
    parser.add_argument("--directory", default=".", help="a directory on the disk for the database")
    args = parser.parse_args()
    if not sys.platform.startswith("linux"):
        parser.error("run this tool on the Linux host")
    result = measure(args.minutes, args.directory)
    failed = verdict(result)
    print()
    for name, value in result.items():
        limit = LIMITS.get(name)
        print(f"{name:14} {value:8.2f}  " + (f"limit {limit}  {'FAIL' if name in failed else 'ok'}" if limit else "for information"))
    print("RESULT: " + ("does not meet: " + ", ".join(failed) if failed else "meets the limits"))
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
