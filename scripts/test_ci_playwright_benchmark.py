import copy
import unittest

from ci_playwright_benchmark import check


def report(status="expected"):
    tests = [{"projectName": "", "expectedStatus": "passed", "status": status,
              "results": [{"status": "passed"}] if status == "expected" else []}]
    return {
        "suites": [{"specs": [{"id": "one", "tests": tests}]}],
        "errors": [],
        "stats": {"expected": int(status == "expected"), "unexpected": int(status == "unexpected"),
                  "skipped": int(status == "skipped"), "flaky": int(status == "flaky")},
    }


class BenchmarkTest(unittest.TestCase):
    def test_complete(self):
        self.assertEqual(check(report(), report(), report()), 1)

    def test_missing(self):
        with self.assertRaisesRegex(ValueError, "missing 1"):
            check(report(), report(), {"suites": [{"specs": [{"id": "two", "tests": report()["suites"][0]["specs"][0]["tests"]}]}], "errors": [], "stats": report()["stats"]})

    def test_skip(self):
        with self.assertRaisesRegex(ValueError, "non-PASS"):
            check(report(), report(), report("skipped"))

    def test_retry(self):
        retried = copy.deepcopy(report())
        retried["suites"][0]["specs"][0]["tests"][0]["results"].append({})
        with self.assertRaisesRegex(ValueError, "retried"):
            check(report(), report(), retried)

    def test_duplicate(self):
        duplicate = copy.deepcopy(report())
        duplicate["suites"].append(copy.deepcopy(duplicate["suites"][0]))
        with self.assertRaisesRegex(ValueError, "duplicate"):
            check(report(), report(), duplicate)


if __name__ == "__main__":
    unittest.main()
