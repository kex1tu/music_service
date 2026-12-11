#!/usr/bin/env python3
"""Summarize private Go JSON events and verification timings without exporting logs."""
import argparse
import json
import math
import os
import re
import sys
import tempfile
from pathlib import Path

PACKAGE = re.compile(r'[A-Za-z0-9._~+/-]+\Z')
TEST = re.compile(r'(?:Test|Example|Fuzz)[A-Za-z0-9_]*\Z')
STAGES = {
    'diff-check', 'secrets', 'go-tests', 'go-vet', 'sandbox-tests', 'go-race',
    'doccheck', 'production-build', 'api-types', 'full-test-prerequisites',
    'existing-browser-prerequisites', 'playwright', 'legacy-duplicates',
    'typecheck', 'lint', 'vitest', 'go', 'frontend',
}
TERMINAL = {'pass', 'fail', 'skip'}


def duration(value):
    if isinstance(value, bool) or not isinstance(value, (int, float)) or not math.isfinite(value) or value < 0:
        raise ValueError('invalid elapsed seconds')
    return value


def events(path):
    with Path(path).open(encoding='utf-8') as stream:
        for line in stream:
            event = json.loads(line)
            if not isinstance(event, dict):
                raise ValueError('invalid Go event')
            yield event


def decode(path, stream):
    # Preserve the old textual diagnostics privately; this output is not an artifact.
    for event in events(path):
        output = event.get('Output')
        if isinstance(output, str):
            stream.write(output)


def collect_go(path, inventory=None):
    packages, tests, cache_hits, no_tests = {}, {}, set(), set()
    build_failures = 0
    for event in events(path):
        action = event.get('Action')
        if action == 'build-fail':
            build_failures += 1
        pkg = event.get('Package')
        if pkg is None:
            continue  # Go 1.24+ build events use ImportPath.
        if not isinstance(pkg, str) or not PACKAGE.fullmatch(pkg):
            raise ValueError('invalid package identifier')
        name = event.get('Test')
        if action == 'output' and not name:
            output = event.get('Output', '')
            if not isinstance(output, str):
                raise ValueError('invalid output')
            if re.fullmatch(r'ok\s+' + re.escape(pkg) + r'\s+\(cached\)\s*', output):
                cache_hits.add(pkg)
            if re.fullmatch(r'\?\s+' + re.escape(pkg) + r'\s+\[no test files\]\s*', output):
                no_tests.add(pkg)
        if action not in TERMINAL:
            continue
        elapsed = duration(event.get('Elapsed', 0 if action == 'skip' else None))
        if name:
            # Arbitrary subtest titles can contain paths/fixture data. Exclude
            # them, and never sum nested durations as though they were serial.
            if isinstance(name, str) and TEST.fullmatch(name):
                tests.setdefault((pkg, name), []).append({'status': action, 'seconds': elapsed})
            continue
        if pkg in packages:
            raise ValueError('duplicate package terminal event')
        packages[pkg] = {'package': pkg, 'status': action, 'seconds': elapsed}
    if not packages:
        raise ValueError('no package terminal events')
    if inventory is not None:
        expected = Path(inventory).read_text(encoding='utf-8').splitlines()
        if not expected or len(expected) != len(set(expected)) or set(expected) != set(packages):
            raise ValueError('package inventory differs from terminal results')
    for pkg, info in packages.items():
        info['cached'] = pkg in cache_hits
        info['no_test_files'] = pkg in no_tests
    test_rows = []
    for (pkg, name), attempts in sorted(tests.items()):
        if pkg not in packages:
            raise ValueError('test without terminal package result')
        if packages[pkg]['cached']:
            continue  # cached event timestamps are not fresh observations
        test_rows.append({'package': pkg, 'test': name, 'attempts': attempts})
    rows = sorted(packages.values(), key=lambda row: row['package'])
    return {
        'packages': rows,
        'tests': test_rows,
        'build_failures': build_failures,
        'fresh_package_count': sum(not row['cached'] and not row['no_test_files'] for row in rows),
        'cached_package_count': sum(row['cached'] for row in rows),
        'all_packages_passed': not build_failures and all(
            row['status'] == 'pass' or (row['status'] == 'skip' and row['no_test_files']) for row in rows
        ),
    }


def collect_playwright(path):
    report = json.loads(Path(path).read_text(encoding='utf-8'))
    stats = report['stats']
    counts = {}
    for key in ('expected', 'unexpected', 'skipped', 'flaky'):
        value = stats[key]
        if isinstance(value, bool) or not isinstance(value, int) or value < 0:
            raise ValueError('invalid Playwright counters')
        counts[key] = value
    if sum(counts.values()) == 0:
        raise ValueError('empty Playwright counters')
    return counts


def collect_playwright_reports(*paths):
    keys = ('expected', 'unexpected', 'skipped', 'flaky')
    total = {key: 0 for key in keys}
    for path in paths:
        counts = collect_playwright(path)
        if counts['expected'] == 0:
            raise ValueError('empty Playwright suite')
        for key in keys:
            total[key] += counts[key]
    return total


def collect_stages(path):
    rows, seen = [], set()
    for line in Path(path).read_text(encoding='utf-8').splitlines():
        name, result, ns = line.split('\t')
        if name not in STAGES or name in seen or result not in {'PASS', 'FAIL', 'BLOCK'} or not re.fullmatch(r'\d+', ns):
            raise ValueError('invalid stage record')
        seen.add(name)
        rows.append({'name': name, 'status': result, 'seconds': int(ns) / 1e9})
    if not rows:
        raise ValueError('no stage timings')
    return rows


def cache_state(value):
    return value if value in {'true', 'false'} else 'unknown'


def report(args):
    if not re.fullmatch(r'[0-9a-f]{40}', args.commit):
        raise ValueError('invalid commit SHA')
    data = {'schema': 1, 'commit': args.commit, 'mode': args.mode, 'group': args.group,
            'cache': {'go': cache_state(args.go_cache), 'pnpm': cache_state(args.pnpm_cache)},
            'stages': collect_stages(args.stages), 'go': {}, 'playwright': None, 'errors': []}
    for name in ('go-tests', 'go-race'):
        stage = next((row for row in data['stages'] if row['name'] == name), None)
        if not stage:
            continue
        try:
            result = collect_go(Path(args.logs) / (name + '.jsonl'), Path(args.logs) / (name + '.packages'))
            data['go'][name] = result
            if stage['status'] == 'PASS' and not result['all_packages_passed']:
                raise ValueError('success contradicts Go JSON')
        except (ValueError, OSError):
            # Never include parser errors or source lines in a published artifact.
            data['errors'].append(name + ': incomplete or inconsistent metrics')
    if any(row['name'] == 'playwright' for row in data['stages']):
        try:
            data['playwright'] = collect_playwright_reports(
                Path(args.logs) / 'playwright.json',
                Path(args.logs) / 'playwright-integration.json',
            )
        except (ValueError, KeyError, TypeError, OSError):
            data['errors'].append('playwright: incomplete or invalid metrics')
    target = Path(args.out)
    with tempfile.NamedTemporaryFile(mode='w', encoding='utf-8', dir=target.parent, delete=False) as temp:
        tmp = Path(temp.name)
        try:
            json.dump(data, temp, indent=2, allow_nan=False)
            temp.write('\n')
            temp.flush()
            os.replace(tmp, target)
        finally:
            tmp.unlink(missing_ok=True)
    print('## Verification timing (seconds)')
    print('| Stage | Status | Wall time |')
    print('| --- | --- | ---: |')
    for row in data['stages']:
        print(f"| {row['name']} | {row['status']} | {row['seconds']:.3f} |")
    for name, result in data['go'].items():
        print(f'\n### {name}: top 20 fresh packages')
        print('| Package | Reported elapsed |')
        print('| --- | ---: |')
        rows = [r for r in result['packages'] if not r['cached'] and not r['no_test_files']]
        for row in sorted(rows, key=lambda r: (-r['seconds'], r['package']))[:20]:
            print(f"| `{row['package']}` | {row['seconds']:.3f} |")
        print(f"\nCached packages (excluded): {result['cached_package_count']}")
        print('\nTop 20 top-level tests (individual attempts, not summed):')
        print('| Test | Reported elapsed |')
        print('| --- | ---: |')
        tests = [(r['package'], r['test'], i + 1, a['seconds']) for r in result['tests'] for i, a in enumerate(r['attempts'])]
        for pkg, test, i, elapsed in sorted(tests, key=lambda t: (-t[3], t[0], t[1], t[2]))[:20]:
            print(f'| `{pkg}/{test}` #{i} | {elapsed:.3f} |')
    if data['playwright'] is not None:
        print('\nPlaywright counts: ' + ', '.join(f'{k}={v}' for k, v in data['playwright'].items()))
    if data['errors']:
        print('\nMetrics incomplete; not suitable for sharding weights.')
    return 1 if data['errors'] else 0


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    subs = parser.add_subparsers(dest='command', required=True)
    d = subs.add_parser('decode')
    d.add_argument('path')
    r = subs.add_parser('report')
    for flag in ('stages', 'logs', 'out', 'commit'):
        r.add_argument('--' + flag, required=True)
    r.add_argument('--mode', choices=['quick', 'docs', 'baseline', 'full'], required=True)
    r.add_argument('--group', choices=['all', 'static', 'backend', 'race', 'race_shards', 'build', 'api', 'browser', 'legacy'], default='all')
    r.add_argument('--go-cache', default='unknown')
    r.add_argument('--pnpm-cache', default='unknown')
    args = parser.parse_args()
    try:
        if args.command == 'decode':
            decode(args.path, sys.stdout)
            return 0
        return report(args)
    except (ValueError, OSError, TypeError):
        print('CI metrics: invalid or unavailable input', file=sys.stderr)
        return 1


if __name__ == '__main__':
    sys.exit(main())
