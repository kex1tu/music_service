import copy
import unittest
from ci_race_benchmark import COUNTS, aggregate, aggregate_selected, inventory, job_metrics, make_plan, partition, plan_digest, validate_plan

EXEC = {'commit': 'a'*40, 'run': '123', 'attempt': 1}
NAMES = [f'fixture/pkg{i}' for i in range(31)]
WEIGHTS = {p: i for i,p in enumerate(NAMES)}


def fixture():
    plan = make_plan(NAMES, WEIGHTS, EXEC)
    reports = []
    for n in COUNTS:
        for i, shard in enumerate(plan['matrix'][str(n)]):
            reports.append(dict(schema=1, **EXEC, count=n, index=i, plan_sha256=plan_digest(plan), seconds=100+i, exit_code=0, cache='true', result=dict(
                all_packages_passed=True, build_failures=0, cached_package_count=0,
                packages=[dict(package=p, status='pass', cached=False, no_test_files=False) for p in shard])))
    return plan, reports


def integrated_fixture(attempt=1):
    execution = dict(EXEC, attempt=attempt)
    plan = make_plan(NAMES, WEIGHTS, execution)
    reports = []
    for index, shard in enumerate(plan['matrix']['3']):
        rows = [dict(package=p, status='pass', seconds=1.0, cached=False, no_test_files=False) for p in shard]
        tests = [dict(package=p, test='TestExample', attempts=[dict(status='pass', seconds=0.1)]) for p in shard]
        reports.append(dict(schema=1, **execution, count=3, index=index,
                            plan_sha256=plan_digest(plan), seconds=100+index, exit_code=0,
                            cache='true', result=dict(all_packages_passed=True, build_failures=0,
                            fresh_package_count=len(shard), cached_package_count=0,
                            packages=rows, tests=tests)))
    return plan, reports


class BenchmarkTests(unittest.TestCase):
    def test_partition_all_counts_and_determinism(self):
        for n in COUNTS:
            shards = partition(NAMES, WEIGHTS, n)
            self.assertEqual(shards, partition(list(reversed(NAMES)), WEIGHTS, n))
            self.assertEqual(sorted(p for s in shards for p in s), sorted(NAMES))
            self.assertTrue(all(shards))

    def test_unknown_package_kept(self):
        names = NAMES + ['fixture/new']
        self.assertIn('fixture/new', sum(partition(names, WEIGHTS, 3), []))

    def test_invalid_inputs(self):
        for names in [[], NAMES+[NAMES[0]], NAMES+['-x']]:
            with self.assertRaises(ValueError): inventory(names)
        for weight in [float('nan'), -1, True]:
            with self.assertRaises(ValueError): partition(NAMES, {NAMES[0]:weight}, 3)

    def test_missing_and_duplicate_plan_packages(self):
        for mutation in ('missing', 'duplicate', 'empty'):
            p, _ = fixture()
            shards = p['matrix']['2']
            if mutation == 'missing': shards[0].pop()
            if mutation == 'duplicate': shards[0].append(shards[1][0])
            if mutation == 'empty': shards[0] = []
            with self.assertRaises(ValueError): validate_plan(p, EXEC)

    def test_aggregate_success(self):
        p,r = fixture()
        for n,s in aggregate(p,r,EXEC).items():
            self.assertEqual(s['packages'], 31)
            self.assertEqual(s['missing']+s['duplicate']+s['failed'], 0)

    def test_missing_duplicate_report(self):
        p,r = fixture()
        for reports in [r[:-1], r+[r[0]]]:
            with self.assertRaises(ValueError): aggregate(p,reports,EXEC)

    def test_stale_attempt_run_sha(self):
        for key,value in [('attempt',2),('run','999'),('commit','b'*40)]:
            p,r = fixture(); r[0][key] = value
            with self.assertRaises(ValueError): aggregate(p,r,EXEC)

    def test_missing_duplicate_package(self):
        for mutation in ('missing','duplicate'):
            p,r = fixture(); rows = r[0]['result']['packages']
            if mutation == 'missing': rows.pop()
            else: rows.append(copy.deepcopy(rows[0]))
            with self.assertRaises(ValueError): aggregate(p,r,EXEC)

    def test_non_success_and_cached(self):
        for key,value in [('status','fail'),('status','skip'),('cached',True)]:
            p,r = fixture(); r[0]['result']['packages'][0][key]=value
            with self.assertRaises(ValueError): aggregate(p,r,EXEC)
        for key,value in [('all_packages_passed',False),('build_failures',1),('cached_package_count',1)]:
            p,r = fixture(); r[0]['result'][key]=value
            with self.assertRaises(ValueError): aggregate(p,r,EXEC)
        p,r=fixture(); r[0]['exit_code']=1
        with self.assertRaises(ValueError): aggregate(p,r,EXEC)

    def test_no_test_files_are_not_false_failure(self):
        p,r=fixture(); r[0]['result']['packages'][0].update(status='skip',no_test_files=True)
        self.assertEqual(aggregate(p,r,EXEC)['2']['packages'],31)

    def test_integrated_three_shards_produce_gate_report(self):
        plan, reports = integrated_fixture()
        result = aggregate_selected(plan, reports, EXEC, 3, 'baseline')
        self.assertEqual(result['group'], 'race_shards')
        self.assertEqual(result['stages'][0]['name'], 'go-race')
        self.assertEqual(result['stages'][0]['seconds'], 102)
        self.assertEqual(len(result['go']['go-race']['packages']), 31)
        self.assertEqual(len(result['go']['go-race']['tests']), 31)
        self.assertEqual(result['go']['go-race']['cached_package_count'], 0)

    def test_partial_rerun_reuses_prior_success_and_prefers_latest(self):
        plan, old = integrated_fixture(1)
        current = dict(EXEC, attempt=2)
        failed_old = copy.deepcopy(old[0])
        failed_old['exit_code'] = 8
        failed_old['result']['all_packages_passed'] = False
        rerun = copy.deepcopy(old[0])
        rerun['attempt'] = 2
        rerun['seconds'] = 90
        result = aggregate_selected(plan, [failed_old, old[1], old[2], rerun], current, 3, 'baseline')
        self.assertEqual(result['stages'][0]['seconds'], 102)

    def test_latest_failed_rerun_blocks_even_if_old_attempt_passed(self):
        plan, old = integrated_fixture(1)
        current = dict(EXEC, attempt=2)
        failed = copy.deepcopy(old[0])
        failed['attempt'] = 2
        failed['exit_code'] = 9
        with self.assertRaises(ValueError):
            aggregate_selected(plan, old + [failed], current, 3, 'baseline')

    def test_missing_duplicate_and_future_shard_reports(self):
        plan, reports = integrated_fixture()
        for candidate in (reports[:-1], reports + [reports[0]]):
            with self.assertRaises(ValueError):
                aggregate_selected(plan, candidate, EXEC, 3, 'baseline')
        future = copy.deepcopy(reports)
        future[0]['attempt'] = 2
        with self.assertRaises(ValueError):
            aggregate_selected(plan, future, EXEC, 3, 'baseline')

    def test_wrong_sha_run_plan_or_shard_identity(self):
        mutations = [('commit', 'b'*40), ('run', '999'), ('plan_sha256', '0'*64),
                     ('count', 2), ('index', 3)]
        for key, value in mutations:
            plan, reports = integrated_fixture()
            reports[0][key] = value
            with self.subTest(key=key), self.assertRaises(ValueError):
                aggregate_selected(plan, reports, EXEC, 3, 'baseline')

    def test_missing_duplicate_or_failed_package_and_test_blocks(self):
        for mutation in ('missing', 'duplicate', 'failed', 'cached', 'bad-skip'):
            plan, reports = integrated_fixture()
            row = reports[0]['result']['packages'][0]
            if mutation == 'missing':
                reports[0]['result']['packages'].pop()
            elif mutation == 'duplicate':
                reports[0]['result']['packages'].append(copy.deepcopy(row))
            elif mutation == 'failed':
                row['status'] = 'fail'
            elif mutation == 'cached':
                row['cached'] = True
            else:
                row.update(status='skip', no_test_files=False)
            with self.subTest(mutation=mutation), self.assertRaises(ValueError):
                aggregate_selected(plan, reports, EXEC, 3, 'baseline')
        plan, reports = integrated_fixture()
        reports[0]['result']['tests'][0]['attempts'][0]['status'] = 'fail'
        with self.assertRaises(ValueError):
            aggregate_selected(plan, reports, EXEC, 3, 'baseline')

    def test_no_test_files_are_allowed_but_not_silently_counted_fresh(self):
        plan, reports = integrated_fixture()
        row = reports[0]['result']['packages'][0]
        row.update(status='skip', no_test_files=True)
        reports[0]['result']['fresh_package_count'] -= 1
        reports[0]['result']['tests'] = [test for test in reports[0]['result']['tests']
                                          if test['package'] != row['package']]
        result = aggregate_selected(plan, reports, EXEC, 3, 'baseline')
        self.assertEqual(result['go']['go-race']['fresh_package_count'], 30)

    def test_job_metrics(self):
        p,r=fixture(); summary=aggregate(p,r,EXEC)
        jobs=[dict(name='Prepare race inventory',conclusion='success',completed_at='2026-01-01T00:00:10Z')]
        for n in COUNTS:
            for i in range(n):
                jobs.append(dict(name=f'Race {n}/{i}',conclusion='success',head_sha=EXEC['commit'],created_at='2026-01-01T00:00:11Z',started_at=f'2026-01-01T00:00:{12+i:02d}Z',completed_at=f'2026-01-01T00:02:{12+i:02d}Z'))
        result=job_metrics(jobs,EXEC,summary)
        self.assertEqual(result['4']['runner_minutes'],8)
        self.assertEqual(result['4']['wall_clock_seconds'],123)
        self.assertEqual(result['4']['ready_to_start_seconds'],[2,3,4,5])
        self.assertEqual(result['4']['job_queue_seconds'],[1,2,3,4])
        jobs[1]['conclusion']='cancelled'
        with self.assertRaises(ValueError): job_metrics(jobs,EXEC,summary)

if __name__ == '__main__': unittest.main(verbosity=2)
