#!/usr/bin/env python3
"""Fail-closed aggregation of verification jobs and their normalized reports."""
import argparse
import hashlib
import json
import math
import os
import re
import sys
from pathlib import Path

GROUPS = {
    'static': ('diff-check', 'secrets', 'go-vet', 'doccheck'),
    'backend': ('go-tests',),
    'race': ('sandbox-tests',),
    'race_shards': ('go-race',),
    'build': ('production-build',),
    'api': ('api-types',),
    'browser': ('existing-browser-prerequisites', 'playwright'),
    'docker': ('docker-build', 'compose-config', 'runtime-dependencies',
               'non-root-readonly', 'persistent-mounts', 'invalid-runtime', 'healthcheck-contract',
               'image-secret-scan', 'application-runtime'),
}


class GateError(ValueError):
    pass


def require(condition, message):
    if not condition:
        raise GateError(message)


def hex_value(value, length):
    return isinstance(value, str) and re.fullmatch(r'[0-9a-f]{%d}' % length, value) is not None


def artifact_name(value, prefix, run, attempt):
    match = re.fullmatch(re.escape(f'{prefix}-{run}-') + r'([1-9][0-9]*)', value or '')
    return match is not None and int(match.group(1)) <= attempt


def check_jobs(needs, sha, run, attempt):
    require(hex_value(sha, 40) and run.isdecimal() and attempt > 0, 'invalid execution identity')
    require(set(needs) == {'prepare', *GROUPS}, 'missing or unexpected required job')
    for name in ('prepare', *GROUPS):
        require(needs[name]['result'] == 'success', f'{name}: required job not successful')
    prep = needs['prepare']['outputs']
    require(prep['commit_sha'] == sha and hex_value(prep['base_sha'], 40) and prep['base_sha'] != sha,
            'invalid prepared commit or base')
    require(artifact_name(prep['race_plan_name'], 'race-package-plan', run, attempt),
            'invalid Go Race package plan identity')
    for name in GROUPS:
        if name == 'race_shards':
            continue  # Matrix reports are validated together against the frozen package plan.
        outputs = needs[name]['outputs']
        require(artifact_name(outputs['report_name'], f'verification-metrics-{name}', run, attempt),
                f'{name}: invalid report identity')
    build = needs['build']['outputs']
    require(build['commit_sha'] == sha and hex_value(build['binary_sha256'], 64), 'invalid candidate identity')
    require(artifact_name(build['candidate_name'], 'music-manager-candidate', run, attempt),
            'invalid candidate artifact name')
    return build


def check_report(data, group, mode, sha):
    require(data['schema'] == 1 and data['group'] == group and data['mode'] == mode and data['commit'] == sha,
            f'{group}: invalid report identity')
    require(data['errors'] == [], f'{group}: incomplete metrics')
    expected = list(GROUPS[group])
    if mode == 'full' and group == 'browser':
        expected.insert(0, 'full-test-prerequisites')
    stages = data['stages']
    require([row['name'] for row in stages] == expected, f'{group}: incomplete or duplicate stages')
    for row in stages:
        seconds = row['seconds']
        require(row['status'] == 'PASS' and type(seconds) in (float, int) and
                math.isfinite(seconds) and seconds >= 0, f'{group}: invalid stage result')
    go_key = {'backend': 'go-tests', 'race_shards': 'go-race'}.get(group)
    require(set(data['go']) == ({go_key} if go_key else set()), f'{group}: invalid Go inventory')
    if go_key:
        result = data['go'][go_key]
        require(result['all_packages_passed'] is True and result['build_failures'] == 0,
                f'{group}: Go suite unsuccessful')
        rows = result['packages']
        names = [row['package'] for row in rows]
        require(bool(names) and len(names) == len(set(names)), f'{group}: empty or duplicate Go packages')
        for row in rows:
            require(type(row['no_test_files']) is bool and
                    (row['status'] == 'pass' or (row['status'] == 'skip' and row['no_test_files'] is True)),
                    f'{group}: unsuccessful Go package')
            if group == 'race_shards':
                require(row['cached'] is False, 'race shards: cached result is not fresh evidence')
        if group == 'race_shards':
            require(result['cached_package_count'] == 0 and
                    result['fresh_package_count'] == sum(not row['no_test_files'] for row in rows),
                    'race shards: incomplete fresh package accounting')
            tests = result['tests']
            require(isinstance(tests, list), 'race shards: invalid test inventory')
            test_keys = [(row['package'], row['test']) for row in tests]
            require(len(test_keys) == len(set(test_keys)), 'race shards: duplicate top-level test')
            testable_packages = {row['package'] for row in rows if not row['no_test_files']}
            for test in tests:
                require(test['package'] in testable_packages and isinstance(test['test'], str) and
                        isinstance(test['attempts'], list) and bool(test['attempts']),
                        'race shards: invalid top-level test result')
                for attempt in test['attempts']:
                    seconds = attempt['seconds']
                    require(attempt['status'] in ('pass', 'skip') and
                            type(seconds) in (float, int) and math.isfinite(seconds) and seconds >= 0,
                            'race shards: failed or malformed test attempt')
    if group == 'browser':
        counts = data['playwright']
        require(set(counts) == {'expected', 'unexpected', 'skipped', 'flaky'} and
                all(type(value) is int and value >= 0 for value in counts.values()) and
                counts['expected'] > 0 and not any(counts[key] for key in ('unexpected', 'skipped', 'flaky')),
                'browser: tests failed, skipped, flaky or empty')
    else:
        require(data['playwright'] is None, f'{group}: unexpected browser result')
    return len(stages)


def check_reports(root, mode, sha):
    require(mode in ('baseline', 'full'), 'unsupported verification mode')
    require({path.name for path in root.iterdir()} == set(GROUPS), 'missing or unexpected report group')
    count = 0
    for group in GROUPS:
        directory = root / group
        require({path.name for path in directory.iterdir()} == {'verification-metrics.json'},
                f'{group}: missing or unexpected report file')
        count += check_report(json.loads((directory / 'verification-metrics.json').read_text()), group, mode, sha)
    expected = sum(len(stages) + (1 if mode == 'full' and group == 'browser' else 0)
                   for group, stages in GROUPS.items())
    require(count == expected, 'incorrect total stage count')
    return count


def check_candidate(binary, checksum, commit, sha):
    require(commit == sha and hex_value(sha, 40) and hex_value(checksum, 64), 'candidate identity mismatch')
    require(binary.is_file() and binary.stat().st_size > 0, 'missing or empty candidate')
    with binary.open('rb') as stream:
        actual = hashlib.file_digest(stream, 'sha256').hexdigest()
    require(actual == checksum, 'candidate checksum mismatch')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('command', choices=['preflight', 'verify'])
    parser.add_argument('--mode', choices=['baseline', 'full'], required=True)
    parser.add_argument('--reports', type=Path)
    parser.add_argument('--binary', type=Path)
    args = parser.parse_args()
    try:
        sha = os.environ['GITHUB_SHA']
        build = check_jobs(json.loads(os.environ['CI_NEEDS']), sha, os.environ['GITHUB_RUN_ID'],
                           int(os.environ['GITHUB_RUN_ATTEMPT']))
        if args.command == 'verify':
            require(args.reports is not None and args.binary is not None, 'reports and binary required')
            count = check_reports(args.reports, args.mode, sha)
            check_candidate(args.binary, build['binary_sha256'], build['commit_sha'], sha)
            message = f'CI gate: {args.mode} {count}/{count} PASS; candidate SHA256 verified'
            print(message)
            if os.environ.get('GITHUB_STEP_SUMMARY'):
                with open(os.environ['GITHUB_STEP_SUMMARY'], 'a', encoding='utf-8') as stream:
                    stream.write(f'## {message}\n\nCommit: `{sha}`\n')
        else:
            print('CI gate: all required job results and artifact identities validated')
        return 0
    except GateError as error:
        print(f'CI gate: {error}', file=sys.stderr)
        return 1
    except (ValueError, KeyError, TypeError, OSError, AttributeError, OverflowError):
        # Do not echo arbitrary JSON or output values from other jobs.
        print('CI gate rejected malformed verification evidence', file=sys.stderr)
        return 1


if __name__ == '__main__':
    sys.exit(main())
