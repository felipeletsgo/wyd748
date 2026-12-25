"""Print bounded diagnostics for the tests and packages that failed."""
from collections import defaultdict, deque
import json
import os
from pathlib import Path
import re
import sys

# The lines that name a cause: a test message, a race, a panic or a time limit.
CAUSE = re.compile(r"\.go:\d+(:\d+)?: |DATA RACE|^panic|test timed out")


def report(path):
    output = defaultdict(lambda: deque(maxlen=60))
    # A long attached log must not remove the line that names the cause.
    causes = defaultdict(list)
    failures = []
    with path.open(encoding="utf-8", errors="replace") as stream:
        for line in stream:
            try:
                event = json.loads(line)
            except json.JSONDecodeError:
                print(line.rstrip()[:1000])
                continue
            action = event.get("Action")
            package = event.get("Package", event.get("ImportPath", "go test"))
            test = event.get("Test")
            key = package, test
            if action in {"output", "build-output"}:
                line = event.get("Output", "").rstrip()[:1000]
                output[key].append(line)
                if len(causes[key]) < 5 and CAUSE.search(line):
                    causes[key].append(line.strip()[:300])
            elif action in {"fail", "build-fail"}:
                failures.append(key)
    if os.environ.get("GITHUB_ACTIONS") == "true":
        # GitHub shows ten annotations for a step, also without a sign-in.
        # A parent test only repeats the failure of its subtests.
        # A package without a failed test did not build or stopped.
        tests = [(package, test) for package, test in failures
                 if not any(p == package and t and (not test or t.startswith(test + "/")) for p, t in failures)]
        for package, test in tests[:10]:
            last = [line.strip()[:300] for line in list(output[package, test])[-6:]]
            message = "\n".join([f"{package} {test or ''}".rstrip(), *causes[package, test], *last])
            print("::error title=Go test failed::" + message.replace("%", "%25").replace("\r", "").replace("\n", "%0A"))
    for package, test in failures:
        print(f"Failed {package}" + (f" {test}" if test else ""))
        for line in output[package, test]:
            if line:
                print(line)


if __name__ == "__main__":
    report(Path(sys.argv[1]))
