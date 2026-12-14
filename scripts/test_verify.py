#!/usr/bin/env python3
"""Offline smoke tests of verify.sh orchestration; not tests of Music Service."""
import os
import pathlib
import shutil
import stat
import subprocess
import tempfile
import unittest

SCRIPT = pathlib.Path(__file__).with_name('verify.sh').resolve()

class VerifySmoke(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix='verify-fixture-')
        self.addCleanup(self.temp.cleanup)
        self.root = pathlib.Path(self.temp.name) / 'repo'
        self.root.mkdir()
        self.bin = pathlib.Path(self.temp.name) / 'mock-bin'
        self.bin.mkdir()
        self.log_dir = pathlib.Path(self.temp.name) / 'logs'
        self.log_dir.mkdir()
        self.env = dict(os.environ, PATH=f'{self.bin}:{os.environ["PATH"]}', TMPDIR=str(self.log_dir))
        self.env.pop('GITHUB_STEP_SUMMARY', None)
        self.env.pop('VERIFY_METRICS_FILE', None)
        self.put('scripts/verify.sh', SCRIPT.read_text())
        self.put('scripts/build-production.sh', '#!/usr/bin/env bash\nexit "${MOCK_BUILD_RC:-0}"\n')
        self.put('frontend/package.json', '{"devDependencies":{}}\n')
        self.put('frontend/src/shared/api/generated/openapi.ts', 'generated\n')
        for name in ('navigation', 'library', 'components'):
            self.put(f'frontend/tests/{name}.spec.ts', '// fixture\n')
        self.mock('go', '#!/usr/bin/env bash\nif [[ ${1:-} == test && ${2:-} == -v && ${3:-} == ./... ]]; then exit "${MOCK_GO_RC:-0}"; fi\nexit 0\n')
        self.mock('pnpm', r'''#!/usr/bin/env bash
if [[ ${3:-} == exec && ${4:-} == playwright && $* == *--list* ]]; then
  printf "%s\\n" "${MOCK_PLAYWRIGHT_LIST:-  audit.spec.ts:1:1 test\\n  radar.spec.ts:1:1 test\\n  accessibility.spec.ts:1:1 test\\n  account.spec.ts:1:1 test}"
  exit 0
fi
if [[ ${3:-} == exec ]]; then printf "%s\n" "${MOCK_API:-generated}" > "${@: -1}"; fi
if [[ ${3:-} == test:e2e ]]; then
  [[ $* == *--forbid-only* && $* == *--reporter=line,json* && -n ${PLAYWRIGHT_JSON_OUTPUT_FILE:-} ]] || exit 3
  if [[ ${MOCK_E2E_NO_REPORT:-0} != 1 ]]; then
    if [[ -n ${MOCK_E2E_REPORT+x} ]]; then printf "%s" "$MOCK_E2E_REPORT"; else printf "%s" '{"stats":{"expected":3,"unexpected":0,"skipped":0,"flaky":0}}'; fi > "$PLAYWRIGHT_JSON_OUTPUT_FILE"
  fi
  exit "${MOCK_E2E_RC:-0}"
fi
exit 0
''')
        self.mock('gitleaks', '#!/usr/bin/env bash\n[[ $* == *--redact=100* ]] || exit 3\nif grep -q "SYNTHETIC_TEST_MARKER"; then exit 1; fi\nexit 0\n')
        self.git('init', '-q'); self.git('config', 'user.email', 'fixture@example.invalid'); self.git('config', 'user.name', 'Fixture')
        self.git('add', '.'); self.git('commit', '-qm', 'fixture')
        self.base = self.git('rev-parse', 'HEAD').strip()
    def put(self, rel, content):
        p = self.root / rel; p.parent.mkdir(parents=True, exist_ok=True); p.write_text(content)
    def mock(self, name, content):
        p = self.bin / name; p.write_text(content); p.chmod(0o755)
    def git(self, *args):
        return subprocess.check_output(['git', *args], cwd=self.root, env=self.env, text=True)
    def verify(self, mode, *args, caller_umask=0o022, **env):
        p = subprocess.run(['bash', 'scripts/verify.sh', mode, *args], cwd=self.root, env=dict(self.env, **env), text=True, capture_output=True, timeout=15, umask=caller_umask)
        return p.returncode, p.stdout + p.stderr
    def baseline(self, **env): return self.verify('baseline', '--base', self.base, **env)
    def test_quick(self):
        rc, out = self.verify('quick'); self.assertEqual(rc, 0, out); self.assertIn('PASS  api-types', out)
    def test_docs(self):
        rc, out = self.verify('docs'); self.assertEqual(rc, 0, out); self.assertIn('PASS  doccheck', out)
    def test_baseline(self):
        rc, out = self.baseline(); self.assertEqual(rc, 0, out); self.assertIn('Baseline is not full coverage', out)
    def test_full_missing(self):
        rc, out = self.verify('full', '--base', self.base); self.assertNotEqual(rc, 0); self.assertIn('FAIL  full-test-prerequisites', out); self.assertIn('audit.spec.ts', out); self.assertIn('radar.spec.ts', out); self.assertIn('account.spec.ts', out); self.assertIn('@axe-core/playwright', out)
    @unittest.skipUnless(shutil.which('node'), 'node required for prerequisite test')
    def test_full_wired(self):
        for name in ('audit','radar','accessibility','account'): self.put(f'frontend/tests/{name}.spec.ts', '// fixture only\n')
        self.put('frontend/package.json', '{"devDependencies":{"@axe-core/playwright":"fixture"}}\n')
        self.git('add', '.'); rc, out = self.verify('full', '--base', self.base); self.assertEqual(rc, 0, out)
    @unittest.skipUnless(shutil.which('node'), 'node required for prerequisite test')
    def test_full_rejects_undiscovered_accessibility_suite(self):
        for name in ('audit','radar','accessibility','account'): self.put(f'frontend/tests/{name}.spec.ts', '// fixture only\n')
        self.put('frontend/package.json', '{"devDependencies":{"@axe-core/playwright":"fixture"}}\n')
        self.git('add', '.')
        rc, out = self.verify('full', '--base', self.base, MOCK_PLAYWRIGHT_LIST='  audit.spec.ts:1:1 test\\n  radar.spec.ts:1:1 test')
        self.assertNotEqual(rc, 0, out)
        self.assertIn('Required test is not discovered by Playwright: accessibility.spec.ts', out)
    @unittest.skipUnless(shutil.which('node'), 'node required for prerequisite test')
    def test_full_propagates_accessibility_suite_failure(self):
        for name in ('audit','radar','accessibility','account'): self.put(f'frontend/tests/{name}.spec.ts', '// fixture only\n')
        self.put('frontend/package.json', '{"devDependencies":{"@axe-core/playwright":"fixture"}}\n')
        self.git('add', '.')
        rc, out = self.verify('full', '--base', self.base, MOCK_E2E_RC='9')
        self.assertNotEqual(rc, 0, out)
        self.assertIn('FAIL  playwright (exit 9', out)
    def test_api_drift_does_not_overwrite(self):
        rc, out = self.verify('quick', MOCK_API='different'); self.assertNotEqual(rc, 0); self.assertIn('FAIL  api-types', out); self.assertEqual((self.root/'frontend/src/shared/api/generated/openapi.ts').read_text(), 'generated\n')
    def test_secret_staged(self):
        self.put('marker.txt', 'SYNTHETIC_TEST_MARKER\n'); self.git('add', 'marker.txt'); rc, out = self.baseline(); self.assertNotEqual(rc, 0); self.assertIn('FAIL  secrets', out); self.assertNotIn('SYNTHETIC_TEST_MARKER', out)
    def test_secret_unstaged(self):
        self.put('frontend/package.json', '{"marker":"SYNTHETIC_TEST_MARKER"}\n'); rc, out = self.baseline(); self.assertNotEqual(rc, 0); self.assertIn('FAIL  secrets', out); self.assertNotIn('SYNTHETIC_TEST_MARKER', out)
    def test_secret_committed(self):
        self.put('marker.txt', 'SYNTHETIC_TEST_MARKER\n'); self.git('add', '.'); self.git('commit', '-qm', 'fixture change'); rc, out = self.baseline(); self.assertNotEqual(rc, 0); self.assertIn('FAIL  secrets', out)
    def test_removed_secret_is_not_a_new_secret(self):
        self.put('marker.txt', 'SYNTHETIC_TEST_MARKER\n')
        self.git('add', 'marker.txt'); self.git('commit', '-qm', 'add temporary fixture')
        self.git('rm', 'marker.txt'); self.git('commit', '-qm', 'remove temporary fixture')
        rc, out = self.baseline(); self.assertEqual(rc, 0, out)
    def test_untracked(self):
        self.put('new.txt', 'untracked\n'); rc, out = self.baseline(); self.assertNotEqual(rc, 0); self.assertIn('FAIL  secrets', out)
    def test_go_failure(self):
        rc, out = self.baseline(MOCK_GO_RC='7'); self.assertNotEqual(rc, 0); self.assertIn('FAIL  go-tests (exit 7', out)
    def test_preserves_caller_umask_and_private_logs(self):
        self.mock('go', '#!/usr/bin/env bash\nif [[ $* == "test -v ./..." ]]; then umask > "$MOCK_UMASK_FILE"; fi\n')
        observed = self.log_dir / 'observed-umask'
        for mask in (0o022, 0o077):
            with self.subTest(mask=mask):
                rc, out = self.baseline(caller_umask=mask, MOCK_UMASK_FILE=str(observed))
                self.assertEqual(rc, 0, out)
                self.assertEqual(int(observed.read_text().strip(), 8), mask)
        dirs = list(self.log_dir.glob('music-verify.*'))
        self.assertEqual(len(dirs), 2)
        for directory in dirs:
            self.assertEqual(stat.S_IMODE(directory.stat().st_mode), 0o700)
            for name in ('go-tests.log', 'secrets.log', 'playwright.json', 'playwright.stats'):
                self.assertEqual(stat.S_IMODE((directory / name).stat().st_mode), 0o600)
    def test_go_failure_context_not_lost_after_passing_tests(self):
        self.mock('go', '#!/usr/bin/env bash\nif [[ $* == "test -v ./..." ]]; then\n  echo "    fixture_test.go:42: expected 0644, got 0600"\n  echo "--- FAIL: TestFixturePermissions (0.00s)"\n  for i in {1..100}; do echo "--- PASS: TestOther (0.00s)"; done\n  exit 7\nfi\n')
        rc, out = self.baseline()
        self.assertNotEqual(rc, 0)
        self.assertIn('FAIL  go-tests (exit 7', out)
        self.assertIn('--- FAIL: TestFixturePermissions', out)
        self.assertIn('expected 0644, got 0600', out)
    def test_race_failure(self):
        self.mock('go', '#!/usr/bin/env bash\nif [[ $* == "test -race -count=1 ./..." ]]; then exit 8; fi\n')
        rc, out = self.baseline()
        self.assertNotEqual(rc, 0)
        self.assertIn('FAIL  go-race (exit 8', out)
    def test_build_failure(self):
        rc, out = self.baseline(MOCK_BUILD_RC='9'); self.assertNotEqual(rc, 0); self.assertIn('FAIL  production-build (exit 9', out)
    def test_e2e_failure(self):
        rc, out = self.baseline(MOCK_E2E_RC='4'); self.assertNotEqual(rc, 0); self.assertIn('FAIL  playwright (exit 4', out)
    def test_e2e_failure_context_survives_later_progress(self):
        # Wrap the existing mock so report and exit-status checks still run.
        pnpm = self.bin / 'pnpm'
        original = self.bin / 'pnpm-original'
        pnpm.rename(original)
        self.mock('pnpm', '#!/usr/bin/env bash\nif [[ ${3:-} == test:e2e ]]; then\n  echo "  1) tests/audit.spec.ts:42:1 fixture"\n  echo "    Error: expected visible control"\n  for i in {1..100}; do echo "[$i/100] passing test"; done\nfi\nexec "$(dirname "$0")/pnpm-original" "$@"\n')
        rc, out = self.baseline(MOCK_E2E_RC='4')
        self.assertNotEqual(rc, 0, out)
        self.assertIn('FAIL  playwright (exit 4', out)
        self.assertIn('tests/audit.spec.ts:42:1 fixture', out)
        self.assertIn('expected visible control', out)
    def test_e2e_counts_in_output_and_summary(self):
        summary = self.log_dir / 'summary.md'
        rc, out = self.baseline(GITHUB_STEP_SUMMARY=str(summary))
        self.assertEqual(rc, 0, out)
        counts = 'Playwright: executed=3, passed=3, failed=0, skipped=0, flaky=0'
        self.assertIn(counts, out)
        self.assertIn(counts, summary.read_text())
    def test_e2e_rejects_skipped_on_success(self):
        report = '{"stats":{"expected":2,"unexpected":0,"skipped":1,"flaky":0}}'
        rc, out = self.baseline(MOCK_E2E_REPORT=report)
        self.assertNotEqual(rc, 0, out)
        self.assertIn('FAIL  playwright (exit 1', out)
        self.assertIn('skipped=1', out)
    def test_e2e_reports_all_failed_without_invalid_report(self):
        report = '{"stats":{"expected":0,"unexpected":3,"skipped":0,"flaky":0}}'
        rc, out = self.baseline(MOCK_E2E_REPORT=report, MOCK_E2E_RC='1')
        self.assertNotEqual(rc, 0, out)
        self.assertIn('Playwright: executed=3, passed=0, failed=3, skipped=0, flaky=0', out)
        self.assertNotIn('missing or invalid execution report', out)

    def test_e2e_rejects_zero_tests(self):
        report = '{"stats":{"expected":0,"unexpected":0,"skipped":0,"flaky":0}}'
        rc, out = self.baseline(MOCK_E2E_REPORT=report)
        self.assertNotEqual(rc, 0, out)
        self.assertIn('FAIL  playwright (exit 1', out)
    def test_e2e_rejects_unexpected_failure_on_success(self):
        report = '{"stats":{"expected":2,"unexpected":1,"skipped":0,"flaky":0}}'
        rc, out = self.baseline(MOCK_E2E_REPORT=report)
        self.assertNotEqual(rc, 0, out)
        self.assertIn('failed=1', out)
    def test_e2e_rejects_invalid_report(self):
        for report in ('', 'not json', '{}', '{"stats":{"expected":3,"unexpected":0,"skipped":-1,"flaky":0}}'):
            with self.subTest(report=report):
                rc, out = self.baseline(MOCK_E2E_REPORT=report)
                self.assertNotEqual(rc, 0, out)
                self.assertIn('missing or invalid execution report', out)
    def test_e2e_rejects_missing_report(self):
        rc, out = self.baseline(MOCK_E2E_NO_REPORT='1')
        self.assertNotEqual(rc, 0, out)
        self.assertIn('missing or invalid execution report', out)
    def test_e2e_preserves_exit_code_without_report(self):
        rc, out = self.baseline(MOCK_E2E_NO_REPORT='1', MOCK_E2E_RC='9')
        self.assertNotEqual(rc, 0, out)
        self.assertIn('FAIL  playwright (exit 9', out)
    def test_e2e_rejects_flaky(self):
        report = '{"stats":{"expected":2,"unexpected":0,"skipped":0,"flaky":1}}'
        rc, out = self.baseline(MOCK_E2E_REPORT=report)
        self.assertNotEqual(rc, 0, out)
        self.assertIn('FAIL  playwright (exit 1', out)
        self.assertIn('flaky=1', out)
    def test_summary_does_not_expose_secret(self):
        summary = self.log_dir / 'summary.md'
        self.put('marker.txt', 'SYNTHETIC_TEST_MARKER\n'); self.git('add', 'marker.txt')
        rc, out = self.baseline(GITHUB_STEP_SUMMARY=str(summary))
        self.assertNotEqual(rc, 0, out)
        content = summary.read_text()
        self.assertIn('| secrets | FAIL (1) |', content)
        self.assertIn('| go-tests | PASS |', content)
        self.assertIn('failed/blocked', content)
        self.assertNotIn('SYNTHETIC_TEST_MARKER', content)
    def test_browser_group_does_not_require_go(self):
        for name in ('audit','radar','accessibility','account'):
            self.put(f'frontend/tests/{name}.spec.ts', '// fixture only\n')
        self.put('frontend/package.json', '{"devDependencies":{"@axe-core/playwright":"fixture"}}\n')
        self.git('add', '.')
        self.mock('go', '#!/usr/bin/env bash\nexit 99\n')
        rc, out = self.verify('full', '--base', self.base, '--group', 'browser')
        self.assertEqual(rc, 0, out)

    def test_browser_group_rejects_skipped_and_flaky(self):
        for counters in ('"skipped":1,"flaky":0', '"skipped":0,"flaky":1'):
            report = '{"stats":{"expected":2,"unexpected":0,' + counters + '}}'
            rc, out = self.verify('baseline', '--base', self.base, '--group', 'browser', MOCK_E2E_REPORT=report)
            self.assertNotEqual(rc, 0, out)
            self.assertIn('FAIL  playwright', out)
            self.assertNotIn('PASS  go-tests', out)
    def test_base_required(self):
        rc, out = self.verify('baseline'); self.assertEqual(rc, 2, out)
    def test_invalid_base(self):
        rc, out = self.verify('full', '--base', 'not-a-ref'); self.assertNotEqual(rc, 0); self.assertNotIn('RESULT full', out)
    def test_diff_failure(self):
        self.put('marker.txt', 'trailing space \n'); self.git('add', '.'); rc, out = self.verify('docs'); self.assertNotEqual(rc, 0); self.assertIn('FAIL  diff-check', out)

if __name__ == '__main__': unittest.main(verbosity=2)
