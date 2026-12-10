#!/usr/bin/env python3
"""Deterministic Go Race package sharding and fail-closed report aggregation."""
import argparse
import hashlib
import json
import math
import os
import re
import subprocess
import sys
import tempfile
import time
from pathlib import Path

COUNTS = (2, 3, 4)
PACKAGE = re.compile(r'[A-Za-z0-9._~+/-]+\Z')
TEST_NAME = re.compile(r'(?:Test|Example|Fuzz)[A-Za-z0-9_]*\Z')


def require(condition, message):
    if not condition:
        raise ValueError(message)


def inventory(names):
    require(isinstance(names, list) and len(names) >= max(COUNTS), 'empty or too small inventory')
    require(all(isinstance(p, str) and PACKAGE.fullmatch(p) and not p.startswith('-') for p in names), 'invalid package')
    require(len(set(names)) == len(names), 'duplicate package')
    return sorted(names)


def current_inventory():
    return inventory(subprocess.check_output(['go', 'list', '-race', './...'], text=True).splitlines())


def partition(names, weights, count):
    names = inventory(names)
    require(type(count) is int and count in COUNTS, 'invalid shard count')
    require(isinstance(weights, dict), 'invalid weights')
    for value in weights.values():
        require(type(value) in (int, float) and math.isfinite(value) and value >= 0, 'invalid weight')
    known = [max(1, weights[p]) for p in names if p in weights]
    # New packages remain included with a conservative positive default.
    fallback = max(known, default=1)
    weight = lambda p: max(1, weights.get(p, fallback))
    shards = [[] for _ in range(count)]
    loads = [0.] * count
    for p in sorted(names, key=lambda p: (-weight(p), p)):
        index = min(range(count), key=lambda i: (loads[i], len(shards[i]), i))
        shards[index].append(p)
        loads[index] += weight(p)
    return shards


def identity():
    sha = os.environ['GITHUB_SHA']
    run = os.environ['GITHUB_RUN_ID']
    attempt = int(os.environ['GITHUB_RUN_ATTEMPT'])
    require(re.fullmatch(r'[0-9a-f]{40}', sha) and subprocess.check_output(['git', 'rev-parse', 'HEAD'], text=True).strip() == sha, 'checkout identity mismatch')
    require(run.isdecimal() and attempt > 0, 'invalid workflow run identity')
    return {'commit': sha, 'run': run, 'attempt': attempt}


def make_plan(names, weights, execution):
    names = inventory(names)
    return {'schema': 1, **execution, 'inventory': names,
            'matrix': {str(n): partition(names, weights, n) for n in COUNTS}}


def validate_plan(plan, execution, allow_prior_attempt=False):
    require(plan['schema'] == 1 and plan['commit'] == execution['commit'] and plan['run'] == execution['run'], 'wrong plan identity')
    plan_attempt = plan['attempt']
    require(type(plan_attempt) is int and plan_attempt > 0 and
            (plan_attempt <= execution['attempt'] if allow_prior_attempt else plan_attempt == execution['attempt']),
            'wrong plan attempt')
    names = inventory(plan['inventory'])
    require(set(plan['matrix']) == {str(n) for n in COUNTS}, 'wrong matrix')
    for n in COUNTS:
        shards = plan['matrix'][str(n)]
        require(len(shards) == n and all(isinstance(s, list) and s for s in shards), 'missing or empty shard')
        require(sorted(p for s in shards for p in s) == names, 'missing, repeated or unexpected package')
    return names


def plan_digest(plan):
    # The attempt is deliberately excluded: a partial GitHub rerun may reuse
    # the same immutable plan and successful shard reports from earlier attempts.
    payload = {key: value for key, value in plan.items() if key != 'attempt'}
    encoded = json.dumps(payload, sort_keys=True, separators=(',', ':'), allow_nan=False).encode('utf-8')
    return hashlib.sha256(encoded).hexdigest()


def run_shard(plan, count, index, execution, output):
    from ci_metrics import collect_go, decode
    names = validate_plan(plan, execution, allow_prior_attempt=True)
    require(current_inventory() == names, 'runner inventory mismatch')
    require(count in COUNTS and 0 <= index < count, 'invalid shard index')
    selected = plan['matrix'][str(count)][index]
    with tempfile.TemporaryDirectory() as tmp:
        raw = Path(tmp) / 'events.jsonl'
        expected = Path(tmp) / 'packages'
        expected.write_text('\n'.join(selected) + '\n', encoding='utf-8')
        start = time.monotonic()
        with raw.open('w', encoding='utf-8') as stream:
            rc = subprocess.run(['go', 'test', '-json', '-race', '-count=1', *selected], stdout=stream, check=False).returncode
        elapsed = time.monotonic() - start
        if rc != 0:
            decode(raw, sys.stderr)
        result = collect_go(raw, expected)
        report = {'schema': 1, **execution, 'count': count, 'index': index,
                  'plan_sha256': plan_digest(plan), 'seconds': elapsed, 'exit_code': rc,
                  'cache': os.environ.get('VERIFY_GO_CACHE_HIT', 'unknown'), 'result': result}
        write(output, report)
        require(rc == 0 and result['all_packages_passed'] is True and result['cached_package_count'] == 0,
                'race shard failed or returned cached test results')


def aggregate(plan, reports, execution):
    names = validate_plan(plan, execution)
    expected = {(n, i) for n in COUNTS for i in range(n)}
    seen = {}
    for report in reports:
        require(report['schema'] == 1 and all(report[k] == v for k, v in execution.items()), 'stale or foreign report')
        key = (report['count'], report['index'])
        require(key in expected and key not in seen and all(type(x) is int for x in key), 'unexpected or repeated shard')
        require(type(report['exit_code']) is int and report['exit_code'] == 0, 'failed command')
        seconds = report['seconds']
        require(type(seconds) in (int, float) and math.isfinite(seconds) and seconds >= 0, 'invalid duration')
        result = report['result']
        require(result['all_packages_passed'] is True and result['build_failures'] == 0 and result['cached_package_count'] == 0, 'failed or cached race result')
        rows = result['packages']
        require(sorted(row['package'] for row in rows) == sorted(plan['matrix'][str(key[0])][key[1]]), 'shard package mismatch')
        for row in rows:
            require(row['cached'] is False and (row['status'] == 'pass' or (row['status'] == 'skip' and row['no_test_files'] is True)), 'unsuccessful package')
        seen[key] = report
    require(set(seen) == expected, 'missing shard report')
    summary = {}
    for n in COUNTS:
        selected = [seen[n, i] for i in range(n)]
        require(sorted(row['package'] for r in selected for row in r['result']['packages']) == names, 'aggregate inventory mismatch')
        times = [r['seconds'] for r in selected]
        summary[str(n)] = {'packages': len(names), 'missing': 0, 'failed': 0, 'duplicate': 0,
                           'max_test_command_seconds': max(times), 'min_test_command_seconds': min(times),
                           'test_command_spread_seconds': max(times)-min(times), 'sum_test_command_seconds': sum(times),
                           'cache': [r['cache'] for r in selected]}
    return summary


def aggregate_selected(plan, reports, execution, count, mode):
    """Build the normal CI metrics report from the newest report per shard.

    Earlier successful shards may be reused after a partial GitHub rerun, but
    only within the same workflow run, commit and immutable package plan. For
    a shard rerun, the highest attempt wins; a latest failed attempt blocks.
    """
    names = validate_plan(plan, execution, allow_prior_attempt=True)
    require(type(count) is int and count in COUNTS and mode in ('baseline', 'full'),
            'invalid integrated race configuration')
    require(len(reports) >= count, 'missing race shard reports')
    digest = plan_digest(plan)
    latest = {}
    for report in reports:
        require(report['schema'] == 1 and report['commit'] == execution['commit'] and
                report['run'] == execution['run'], 'foreign race shard report')
        attempt = report['attempt']
        require(type(attempt) is int and 0 < attempt <= execution['attempt'],
                'future or invalid race shard attempt')
        require(report['plan_sha256'] == digest, 'race shard package plan mismatch')
        n, index = report['count'], report['index']
        require(type(n) is int and n == count and type(index) is int and 0 <= index < count,
                'unexpected race shard identity')
        previous = latest.get(index)
        if previous is not None:
            require(previous['attempt'] != attempt, 'duplicate race shard report for one attempt')
            if attempt < previous['attempt']:
                continue
        latest[index] = report
    require(set(latest) == set(range(count)), 'missing race shard report')

    package_rows, test_rows, cache_states = [], [], []
    for index in range(count):
        report = latest[index]
        require(type(report['exit_code']) is int and report['exit_code'] == 0,
                f'race shard {index}: command failed')
        seconds = report['seconds']
        require(type(seconds) in (int, float) and math.isfinite(seconds) and seconds >= 0,
                f'race shard {index}: invalid duration')
        require(report['cache'] in ('true', 'false', 'unknown'),
                f'race shard {index}: invalid cache state')
        cache_states.append(report['cache'])
        result = report['result']
        require(result['all_packages_passed'] is True and result['build_failures'] == 0 and
                result['cached_package_count'] == 0, f'race shard {index}: failed, incomplete or cached suite')
        assigned = plan['matrix'][str(count)][index]
        rows = result['packages']
        package_names = [row['package'] for row in rows]
        require(len(package_names) == len(set(package_names)) and
                sorted(package_names) == sorted(assigned),
                f'race shard {index}: missing, duplicate or unexpected package')
        for row in rows:
            require(row['cached'] is False and type(row['no_test_files']) is bool and
                    (row['status'] == 'pass' or
                     (row['status'] == 'skip' and row['no_test_files'] is True)),
                    f'race shard {index}: unsuccessful package')
            elapsed = row['seconds']
            require(type(elapsed) in (int, float) and math.isfinite(elapsed) and elapsed >= 0,
                    f'race shard {index}: invalid package duration')
        require(type(result['fresh_package_count']) is int and
                result['fresh_package_count'] == sum(not row['no_test_files'] for row in rows),
                f'race shard {index}: incorrect fresh package count')
        tests = result['tests']
        require(isinstance(tests, list), f'race shard {index}: invalid test inventory')
        local_tests = set()
        testable_packages = {row['package'] for row in rows if not row['no_test_files']}
        for test in tests:
            key = (test['package'], test['test'])
            require(key[0] in testable_packages and isinstance(key[1], str) and TEST_NAME.fullmatch(key[1]) and
                    key not in local_tests, f'race shard {index}: invalid or duplicate top-level test')
            local_tests.add(key)
            attempts = test['attempts']
            require(isinstance(attempts, list) and bool(attempts),
                    f'race shard {index}: missing test attempts')
            for item in attempts:
                elapsed = item['seconds']
                require(item['status'] in ('pass', 'skip') and
                        type(elapsed) in (int, float) and math.isfinite(elapsed) and elapsed >= 0,
                        f'race shard {index}: failed or malformed test attempt')
        package_rows.extend(rows)
        test_rows.extend(tests)

    package_names = [row['package'] for row in package_rows]
    require(len(package_names) == len(set(package_names)) and sorted(package_names) == names,
            'aggregate race inventory is incomplete or duplicated')
    test_keys = [(row['package'], row['test']) for row in test_rows]
    require(len(test_keys) == len(set(test_keys)), 'aggregate race test inventory is duplicated')
    cache = cache_states[0] if len(set(cache_states)) == 1 else 'unknown'
    package_rows.sort(key=lambda row: row['package'])
    test_rows.sort(key=lambda row: (row['package'], row['test']))
    fresh = sum(not row['no_test_files'] for row in package_rows)
    return {
        'schema': 1, 'group': 'race_shards', 'mode': mode, 'commit': execution['commit'],
        'cache': {'go': cache, 'pnpm': 'unknown'},
        'stages': [{'name': 'go-race', 'status': 'PASS',
                    'seconds': max(latest[i]['seconds'] for i in range(count))}],
        'go': {'go-race': {'packages': package_rows, 'tests': test_rows,
                           'build_failures': 0, 'fresh_package_count': fresh,
                           'cached_package_count': 0, 'all_packages_passed': True}},
        'playwright': None, 'errors': [],
    }


def job_metrics(jobs, execution, summary):
    from datetime import datetime
    def ts(s):
        return datetime.fromisoformat(s.replace('Z', '+00:00')).timestamp()
    by_name = {j['name']: j for j in jobs}
    require(len(by_name) == len(jobs), 'duplicate job name')
    prep = by_name['Prepare race inventory']
    require(prep['conclusion'] == 'success', 'prepare did not pass')
    ready = ts(prep['completed_at'])
    for n in COUNTS:
        rows = [by_name[f'Race {n}/{i}'] for i in range(n)]
        require(all(j['conclusion'] == 'success' and j['head_sha'] == execution['commit'] for j in rows), 'job identity or conclusion mismatch')
        starts = [ts(j['started_at']) for j in rows]
        created = [ts(j['created_at']) for j in rows]
        ends = [ts(j['completed_at']) for j in rows]
        durations = [e-s for s,e in zip(starts, ends)]
        require(all(d >= 0 for d in durations) and all(s >= ready and s >= c for s,c in zip(starts, created)), 'invalid job timestamps')
        summary[str(n)].update(wall_clock_seconds=max(ends)-min(starts),
            ready_to_finish_seconds=max(ends)-ready,
            ready_to_start_seconds=[s-ready for s in starts],
            job_queue_seconds=[s-c for s,c in zip(starts, created)],
            runner_minutes=sum(durations)/60, slowest_job_seconds=max(durations),
            fastest_job_seconds=min(durations), job_spread_seconds=max(durations)-min(durations))
    return summary


def read(path):
    return json.loads(Path(path).read_text(encoding='utf-8'))


def write(path, data):
    target = Path(path)
    target.parent.mkdir(parents=True, exist_ok=True)
    target.write_text(json.dumps(data, indent=2, sort_keys=True, allow_nan=False)+'\n', encoding='utf-8')


def main():
    parser = argparse.ArgumentParser()
    sub = parser.add_subparsers(dest='command', required=True)
    p = sub.add_parser('plan'); p.add_argument('weights'); p.add_argument('output')
    p = sub.add_parser('run'); p.add_argument('plan'); p.add_argument('count', type=int); p.add_argument('index', type=int); p.add_argument('output')
    p = sub.add_parser('aggregate'); p.add_argument('plan'); p.add_argument('reports'); p.add_argument('jobs'); p.add_argument('output')
    p = sub.add_parser('aggregate-shards')
    p.add_argument('plan'); p.add_argument('reports'); p.add_argument('count', type=int)
    p.add_argument('mode', choices=['baseline', 'full']); p.add_argument('output')
    args = parser.parse_args()
    execution = identity()
    if args.command == 'plan':
        write(args.output, make_plan(current_inventory(), read(args.weights)['weights'], execution))
    elif args.command == 'run':
        run_shard(read(args.plan), args.count, args.index, execution, args.output)
    elif args.command == 'aggregate-shards':
        reports = [read(path) for path in sorted(Path(args.reports).rglob('report.json'))]
        write(args.output, aggregate_selected(read(args.plan), reports, execution, args.count, args.mode))
    else:
        summary = aggregate(read(args.plan), [read(p) for p in Path(args.reports).rglob('report.json')], execution)
        cache_states = {state for row in summary.values() for state in row['cache']}
        write(args.output, {'schema': 1, **execution, 'uniform_known_cache': cache_states in ({'true'}, {'false'}),
                            'configurations': job_metrics(read(args.jobs)['jobs'], execution, summary)})


if __name__ == '__main__':
    main()
