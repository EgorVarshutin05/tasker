#!/usr/bin/env python3
"""Check case IDs, executable cases, independent HTTP requests and plan cards."""
import argparse
import json
import os
import re
import subprocess
from collections import Counter
from pathlib import Path

root = Path(__file__).resolve().parents[1]
p = argparse.ArgumentParser()
p.add_argument('--catalog-only', action='store_true', help='check catalog before rendering cards')
a = p.parse_args()
catalog = json.loads((root / 'docs/test-cases.json').read_text())
counts = Counter(c['id'] for c in catalog)
requirements = json.loads((root / 'docs/requirements.json').read_text())
req_by_id = {r['id']: r for r in requirements}
assert len(req_by_id) == len(requirements), 'duplicate requirement ID'
for r in requirements:
    assert re.fullmatch(r'[FN]\d{2}\.\d{2}', r['id']), r['id']
    assert r['statement'].startswith('Система должна '), r['id']
    assert re.search(r'\bпри\b', r['statement']), f"condition missing: {r['id']}"
    refs = set(re.findall(r'[FN]\d{2}\.\d{2}', r['statement'] + ' ' + r['criteria']))
    assert refs <= set(req_by_id), f"unknown requirement reference in {r['id']}"
    assert all(r.get(k) for k in ('criteria', 'acceptance', 'tests')), r['id']
    assert set(r['tests']) <= set(counts), f"unknown case in {r['id']}"
for c in catalog:
    assert set(c['requirements']) <= set(req_by_id), f"unknown requirement in {c['id']}"
    expected = {r['id'] for r in requirements if c['id'] in r['tests']}
    assert set(c['requirements']) == expected, f"requirement links differ for {c['id']}"

assert all(n == 1 for n in counts.values()), 'duplicate catalog ID'
required = ('id', 'title', 'group', 'type', 'object', 'preconditions', 'inputs',
            'indirect', 'steps', 'result', 'postconditions', 'source', 'requirements')
for c in catalog:
    assert all(c.get(key) for key in required), f"missing field in {c['id']}"
    assert (root / c['source']).is_file(), f"source missing: {c['source']}"

go = os.environ.get('GO', 'go')
executed = json.loads(subprocess.check_output([go, 'run', './tools/testinventory', str(root)], cwd=root, text=True))
executed += json.loads(subprocess.check_output(['node', 'tools/browser_inventory.cjs'], cwd=root, text=True))
seen = Counter(c['id'] for c in executed)
assert all(n == 1 for n in seen.values()), 'duplicate executable ID'
load_ids = {'S01', 'S02'}
assert set(counts) == set(seen) | load_ids, f"catalog/code mismatch: {set(counts) ^ (set(seen) | load_ids)}"
by_id = {c['id']: c for c in catalog}
for c in executed:
    assert c['source'] == by_id[c['id']]['source'], f"wrong source for {c['id']}"
    assert c.get('subtests', 0) == 0, f"grouped t.Run: {c['id']}"
    if c['source'].startswith('internal/handler/'):
        assert c['requests'] == 1, f"HTTP case must make one request: {c['id']}"
        assert c['loops'] == 0, f"HTTP cases must not iterate over variants: {c['id']}"
    if c['source'].startswith('internal/service/'):
        assert c['loops'] == 0, f"unit case groups variants: {c['id']}"
if not a.catalog_only:
    plan = (root / 'docs/test-plan.md').read_text()
    ids = re.findall(r'^#### ((?:U|I|A|S)\d{3}|S0[12]) ', plan, re.M)
    assert Counter(ids) == counts, 'plan cards/catalog mismatch'
    assert len(re.findall(r'^## [1-6]\. ', plan, re.M)) == 6, 'six plan sections required'
    result_path = root / 'docs/test-results.json'
    if result_path.exists():
        results = json.loads(result_path.read_text())
        assert set(results['cases']) == set(counts), 'execution/catalog mismatch'
        assert len(re.findall(r'^\*\*Фактический результат:\*\* ', plan, re.M)) == len(catalog), 'missing actual case results'
        journal = plan.split('## 4. Журнал тестирования',1)[1].split('## 5. Журнал найденных ошибок',1)[0]
        journal_ids = re.findall(r'\| ((?:U|I|A|S)\d{3}|S0[12]): 1 запуск,', journal)
        assert Counter(journal_ids) == counts, 'execution journal/catalog mismatch'
        status_counts = Counter(r['status'] for r in results['cases'].values())
        assert results['passed'] == status_counts['PASS'] and results['failed'] == status_counts['FAIL'], 'result totals mismatch'
        assert results['tester'], 'tester missing'
        journals = plan.split('## 4. Журнал тестирования',1)[1]
        assert not re.search(r'^\|(?: *\|){2,} *$', journals, re.M), 'empty journal row'

    for r in requirements:
        row = '| ' + ' | '.join(r[k] for k in ('id', 'statement', 'criteria', 'acceptance')) + ' |'
        assert row in plan, f"requirement missing from plan: {r['id']}"
    for c in catalog:
        assert f"**Источник:** {c['source']}" in plan, f"missing source {c['id']}"
out = root / 'reports/plan'
out.mkdir(parents=True, exist_ok=True)
(out / 'case-audit.json').write_text(json.dumps({'passed': True, 'catalog_cases': len(catalog),
    'requirements': len(requirements),
    'go_cases': sum(c['source'].endswith('.go') for c in executed),
    'browser_cases': sum(c['source'].endswith('.ts') for c in executed),
    'load_cases': 2, 'http_cases': sum(c['source'].startswith('internal/handler/') for c in executed),
    'cases': executed}, ensure_ascii=False, indent=2) + '\n')
print(f"Case audit PASS: {len(catalog)} cards; {len(executed)} independent executable cases; 2 load scenarios.")
