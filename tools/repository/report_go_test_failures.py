"""Print bounded diagnostics for the tests and packages that failed."""
from collections import defaultdict, deque
import json
import os
from pathlib import Path
import sys


def report(path):
    output = defaultdict(lambda: deque(maxlen=16))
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
        tests = [failure for failure in failures if failure[1]] or failures
        for package, test in tests[:10]:
            print(f"::error title=Go test failed::{package} {test or ''}".rstrip())
    for package, test in failures:
        print(f"Failed {package}" + (f" {test}" if test else ""))
        for line in output[package, test]:
            if line:
                print(line)


if __name__ == "__main__":
    report(Path(sys.argv[1]))
