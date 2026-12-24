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
                output[key].append(event.get("Output", "").rstrip()[:1000])
            elif action in {"fail", "build-fail"}:
                failures.append(key)
    if os.environ.get("GITHUB_ACTIONS") == "true":
        # GitHub shows ten annotations for a step, also without a sign-in.
        # A parent test only repeats the failure of its subtests.
        # A package without a failed test did not build or stopped.
        tests = [(package, test) for package, test in failures
                 if not any(p == package and t and (not test or t.startswith(test + "/")) for p, t in failures)]
        for package, test in tests[:10]:
            causes = [line.strip()[:300] for line in output[package, test] if CAUSE.search(line)][:8]
            message = "\n".join([f"{package} {test or ''}".rstrip(), *causes])
            print("::error title=Go test failed::" + message.replace("%", "%25").replace("\r", "").replace("\n", "%0A"))
    for package, test in failures:
        print(f"Failed {package}" + (f" {test}" if test else ""))
        for line in output[package, test]:
            if line:
                print(line)


if __name__ == "__main__":
    report(Path(sys.argv[1]))
