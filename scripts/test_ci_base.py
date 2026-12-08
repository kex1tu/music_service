#!/usr/bin/env python3
"""Offline regression tests for CI comparison range selection."""
import pathlib
import subprocess
import tempfile
import unittest

SCRIPT = pathlib.Path(__file__).with_name('resolve-ci-base.sh').resolve()


class CIBaseTests(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory(prefix='ci-base-')
        self.addCleanup(temporary.cleanup)
        self.root = pathlib.Path(temporary.name)
        self.git('init', '-q')
        self.git('config', 'user.email', 'fixture@example.invalid')
        self.git('config', 'user.name', 'Fixture')
        self.git('commit', '--allow-empty', '-qm', 'base')
        self.base = self.git('rev-parse', 'HEAD')
        self.git('update-ref', 'refs/remotes/origin/develop', self.base)
        self.git('commit', '--allow-empty', '-qm', 'second')
        self.parent = self.git('rev-parse', 'HEAD')
        self.git('commit', '--allow-empty', '-qm', 'third')
        self.head = self.git('rev-parse', 'HEAD')

    def git(self, *args):
        return subprocess.check_output(['git', *args], cwd=self.root, text=True).strip()

    def resolve(self, event, ref, sha=''):
        return subprocess.run(['bash', str(SCRIPT), event, ref, sha], cwd=self.root,
                              text=True, capture_output=True, timeout=10)

    def assert_base(self, event, ref, sha, expected):
        result = self.resolve(event, ref, sha)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.stdout.strip(), expected)

    def test_pr_base(self):
        self.assert_base('pull_request', '12/merge', self.base, self.base)

    def test_push_covers_all_commits(self):
        self.assert_base('push', 'develop', self.base, self.base)

    def test_manual_integration_parent(self):
        for ref in ('develop', 'main'):
            self.assert_base('workflow_dispatch', ref, '', self.parent)

    def test_manual_feature_merge_base(self):
        self.assert_base('workflow_dispatch', 'feat/example', '', self.base)

    def test_manual_explicit_base(self):
        self.assert_base('workflow_dispatch', 'main', self.base, self.base)

    def test_missing_event_base_fails(self):
        for event in ('pull_request', 'push'):
            self.assertNotEqual(self.resolve(event, 'develop').returncode, 0)

    def test_invalid_missing_and_empty_base_fail(self):
        for sha in ('HEAD^', '0' * 40, 'f' * 40, self.head, '--help'):
            with self.subTest(sha=sha):
                self.assertNotEqual(self.resolve('push', 'develop', sha).returncode, 0)

    def test_nonancestor_fails(self):
        tree = self.git('rev-parse', 'HEAD^{tree}')
        other = self.git('commit-tree', tree, '-p', self.base, '-m', 'diverged')
        self.assertNotEqual(self.resolve('push', 'develop', other).returncode, 0)

    def test_manual_feature_without_develop_fails(self):
        self.git('update-ref', '-d', 'refs/remotes/origin/develop')
        self.assertNotEqual(self.resolve('workflow_dispatch', 'feat/example').returncode, 0)

    def test_unknown_event_fails(self):
        self.assertNotEqual(self.resolve('pull_request_target', 'main', self.base).returncode, 0)


if __name__ == '__main__':
    unittest.main(verbosity=2)
