#!/usr/bin/env python3
"""Experimental race matrix only; does not satisfy the required CI gate."""
import argparse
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
    require(re.fullmatch(r'[0-9a-f]{40}', sha) and subprocess.check_output(['git', 'rev-parse', 'HEAD'], text=True).strip() == sha, 'checkout identity mismatch')
    return {'commit': sha, 'run': os.environ['GITHUB_RUN_ID'], 'attempt': int(os.environ['GITHUB_RUN_ATTEMPT'])}


def make_plan(names, weights, execution):
    names = inventory(names)
    return {'schema': 1, **execution, 'inventory': names,
            'matrix': {str(n): partition(names, weights, n) for n in COUNTS}}


def validate_plan(plan, execution):
    require(plan['schema'] == 1 and all(plan[k] == v for k, v in execution.items()), 'wrong plan identity')
    names = inventory(plan['inventory'])
    require(set(plan['matrix']) == {str(n) for n in COUNTS}, 'wrong matrix')
    for n in COUNTS:
        shards = plan['matrix'][str(n)]
        require(len(shards) == n and all(isinstance(s, list) and s for s in shards), 'missing or empty shard')
        require(sorted(p for s in shards for p in s) == names, 'missing, repeated or unexpected package')
    return names


def run_shard(plan, count, index, execution, output):
    from ci_metrics import collect_go, decode
    names = validate_plan(plan, execution)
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
                  'seconds': elapsed, 'exit_code': rc, 'cache': os.environ.get('VERIFY_GO_CACHE_HIT', 'unknown'),
                  'result': result}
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
    Path(path).write_text(json.dumps(data, indent=2, sort_keys=True, allow_nan=False)+'\n', encoding='utf-8')


def main():
    parser = argparse.ArgumentParser()
    sub = parser.add_subparsers(dest='command', required=True)
    p = sub.add_parser('plan'); p.add_argument('weights'); p.add_argument('output')
    p = sub.add_parser('run'); p.add_argument('plan'); p.add_argument('count', type=int); p.add_argument('index', type=int); p.add_argument('output')
    p = sub.add_parser('aggregate'); p.add_argument('plan'); p.add_argument('reports'); p.add_argument('jobs'); p.add_argument('output')
    args = parser.parse_args()
    execution = identity()
    if args.command == 'plan':
        write(args.output, make_plan(current_inventory(), read(args.weights)['weights'], execution))
    elif args.command == 'run':
        run_shard(read(args.plan), args.count, args.index, execution, args.output)
    else:
        summary = aggregate(read(args.plan), [read(p) for p in Path(args.reports).rglob('report.json')], execution)
        cache_states = {state for row in summary.values() for state in row['cache']}
        write(args.output, {'schema': 1, **execution, 'uniform_known_cache': cache_states in ({'true'}, {'false'}),
                            'configurations': job_metrics(read(args.jobs)['jobs'], execution, summary)})


if __name__ == '__main__':
    main()
