#!/usr/bin/env python3
"""Fail-closed inventory check for the isolated Playwright 1/2-shard experiment."""

import json
import sys
from pathlib import Path


def load(path):
    return json.loads(Path(path).read_text(encoding="utf-8"))


def inventory(report):
    found = {}

    def visit(suite):
        for spec in suite.get("specs", []):
            for test in spec.get("tests", []):
                key = (spec["id"], test.get("projectName", ""))
                if key in found:
                    raise ValueError(f"duplicate test: {key}")
                found[key] = test
        for child in suite.get("suites", []):
            visit(child)

    for suite in report.get("suites", []):
        visit(suite)
    if report.get("errors"):
        raise ValueError("report contains runner errors")
    if not found:
        raise ValueError("empty test inventory")
    return found


def check(discovery, single, sharded):
    expected = set(inventory(discovery))
    for label, report in (("1 shard", single), ("2 shards", sharded)):
        actual = inventory(report)
        if set(actual) != expected:
            raise ValueError(f"{label}: missing {len(expected - set(actual))}, extra {len(set(actual) - expected)}")
        for key, test in actual.items():
            if (test.get("expectedStatus") != "passed" or test.get("status") != "expected"
                    or len(test.get("results", [])) != 1
                    or test["results"][0].get("status") != "passed"):
                raise ValueError(f"{label}: non-PASS, skipped, flaky or retried test {key}: {test.get('status')}")
        stats = report.get("stats", {})
        if (stats.get("expected"), stats.get("unexpected"), stats.get("skipped"), stats.get("flaky")) != (
            len(expected), 0, 0, 0
        ):
            raise ValueError(f"{label}: invalid counters: {stats}")
    return len(expected)


if __name__ == "__main__":
    if len(sys.argv) != 4:
        sys.exit("usage: ci_playwright_benchmark.py discovery.json single.json sharded.json")
    try:
        count = check(*(load(path) for path in sys.argv[1:]))
    except (OSError, KeyError, ValueError) as exc:
        sys.exit(f"Playwright benchmark failed: {exc}")
    print(f"Playwright 1/2-shard inventory verified: {count} tests, all PASS")
