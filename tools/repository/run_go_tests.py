"""Run every Go server test in parallel processes.

The packages in SPLIT hold almost all of the test time and run their tests one
after the other. This runner compiles each of them once and shares its tests
between workers, longest first, with the times of the previous run. One more
job runs the other packages with `go test`. The runner fails when a listed test
does not run. It never splits one test, because the economy simulations also
compare their seeds with each other.
"""
import argparse
import json
import os
import queue
import re
import subprocess
import sys
import threading
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SERVER = ROOT / 'SOURCE' / 'SERVER'
OUTPUT = ROOT / 'build' / 'go-tests'
SPLIT = ('game', 'webadmin')
RESULT = re.compile(r'^--- (PASS|FAIL|SKIP): (\S+) \(([0-9.]+)s\)', re.M)
# Go reports a parent without the time of its parallel subtests.
SUBTEST = re.compile(r'^    --- \w+: ([^/\s]+)/\S+ \(([0-9.]+)s\)', re.M)
BATCH_SECONDS = 15
BATCH_TESTS = 150  # Windows accepts command lines of at most 32,767 characters.
NEW_TEST_SECONDS = 0.1


def batches(package, tests, times):
    """Return (seconds, package, tests) batches."""
    known = {name: times.get(f'{package}/{name}', NEW_TEST_SECONDS) for name in tests}
    result, current, seconds = [], [], 0.0
    for name in sorted(tests, key=lambda name: -known[name]):
        current.append(name)
        seconds += known[name]
        if seconds >= BATCH_SECONDS or len(current) >= BATCH_TESTS:
            result.append((seconds, package, current))
            current, seconds = [], 0.0
    return result + ([(seconds, package, current)] if current else [])


def read_results(text):
    """Return {test: (state, seconds)} for the top-level tests of one log."""
    below = {}
    for name, seconds in SUBTEST.findall(text):
        below[name] = below.get(name, 0.0) + float(seconds)
    return {name: (state, max(float(seconds), below.get(name, 0.0)))
            for state, name, seconds in RESULT.findall(text)}


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument('--workers', type=int, default=4, help='processes, one CPU each (default 4)')
    options = parser.parse_args()
    OUTPUT.mkdir(parents=True, exist_ok=True)
    for old in OUTPUT.glob('*.log'):
        old.unlink()
    started = time.monotonic()
    env = dict(os.environ, GOFLAGS='-p=2', GOMAXPROCS=str(options.workers), GOMEMLIMIT='1500MiB')
    worker_env = dict(env, GOFLAGS='-p=1', GOMAXPROCS='1', GOMEMLIMIT='450MiB')
    history = OUTPUT / 'times.json'
    times = json.loads(history.read_text()) if history.exists() else {}

    packages = subprocess.run(['go', 'list', './...'], cwd=SERVER, env=env, check=True,
                              capture_output=True, text=True).stdout.split()
    others = [name for name in packages if not name.endswith(tuple(f'/internal/{split}' for split in SPLIT))]
    if len(others) != len(packages) - len(SPLIT):
        raise SystemExit('A split package is missing from go list.')

    listed, jobs = set(), [(times.get('others', 60.0), None, others)]
    for package in SPLIT:
        binary = OUTPUT / f'{package}.test.exe'
        subprocess.run(['go', 'test', '-c', '-o', str(binary), f'./internal/{package}'], cwd=SERVER, env=env, check=True)
        tests = subprocess.run([str(binary), '-test.list', '^(Test|Example|Fuzz)'], cwd=SERVER / 'internal' / package,
                               check=True, capture_output=True, text=True).stdout.split()
        listed.update(f'{package}/{name}' for name in tests)
        jobs += batches(package, tests, times)
    print(f'compiled in {time.monotonic() - started:.0f} s', flush=True)

    work, results, failed, lock = queue.SimpleQueue(), {}, [], threading.Lock()
    finished, ran_others = set(), []
    for index, job in enumerate(sorted(jobs, key=lambda job: -job[0])):
        work.put((index, job))

    def run():
        while True:
            try:
                index, (_, package, names) = work.get_nowait()
            except queue.Empty:
                return
            log = OUTPUT / (f'{package}-{index:03}.log' if package else 'others.log')
            command = ([str(OUTPUT / f'{package}.test.exe'), '-test.v', '-test.timeout=20m',
                        f'-test.run=^({"|".join(names)})$'] if package else ['go', 'test', *names])
            begun = time.monotonic()
            with open(log, 'w', encoding='utf-8') as stream:
                code = subprocess.run(command, cwd=SERVER / 'internal' / package if package else SERVER,
                                      env=worker_env, stdout=stream, stderr=stream).returncode
            found = read_results(log.read_text(encoding='utf-8', errors='replace')) if package else {}
            with lock:
                finished.add(index)
                results.update({f'{package}/{name}': result for name, result in found.items()})
                if not package:
                    ran_others.append(True)
                    times['others'] = time.monotonic() - begun
                if code:
                    failed.append(log.name)

    threads = [threading.Thread(target=run) for _ in range(options.workers)]
    for thread in threads:
        thread.start()
    for thread in threads:
        thread.join()

    times.update({name: seconds for name, (_, seconds) in results.items()})
    history.write_text(json.dumps(times, indent=0, sort_keys=True))
    missing = sorted(listed - set(results))
    broken = sorted(name for name, (state, _) in results.items() if state == 'FAIL')
    others_state = 'failed' if 'others.log' in failed else 'passed' if ran_others else 'not run'
    skipped = sum(state == 'SKIP' for state, _ in results.values())
    print(f'{len(results)} of {len(listed)} split tests ran, {skipped} skipped, {len(broken)} failed; '
          f'{len(others)} other packages {others_state}; '
          f'total {time.monotonic() - started:.0f} s')
    for name, (_, seconds) in sorted(results.items(), key=lambda item: -item[1][1])[:10]:
        print(f'  {seconds:7.1f} s  {name}')
    for name in broken:
        print('FAIL', name)
    if missing:
        print('NOT RUN', *missing)
    lost = len(jobs) - len(finished)
    if lost:  # A worker stopped with an exception. Its job has no result.
        print(f'{lost} jobs did not finish')
    if failed:
        print('Failed logs in', OUTPUT, *sorted(failed))
    return 1 if failed or missing or broken or lost else 0


if __name__ == '__main__':
    sys.exit(main())
