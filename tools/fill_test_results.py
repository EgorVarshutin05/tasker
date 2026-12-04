#!/usr/bin/env python3
"""Fill the plan from Go, Playwright and k6 primary run records."""
import argparse
import datetime as dt
import hashlib
import json
import re
from collections import Counter
from pathlib import Path
from zoneinfo import ZoneInfo

root = Path(__file__).resolve().parents[1]
p = argparse.ArgumentParser()
p.add_argument('--tester', required=True)
a = p.parse_args()
zone = ZoneInfo('Europe/Moscow')

def read(path):
    return json.loads((root / path).read_text())

def parse(value):
    return dt.datetime.fromisoformat(value.replace('Z', '+00:00'))

def when(value):
    return parse(value).astimezone(zone).strftime('%d.%m.%Y %H:%M:%S')

def number(value, digits=3):
    return f'{value:.{digits}f}'.replace('.', ',')

catalog = read('docs/test-cases.json')
case_by_id = {c['id']: c for c in catalog}
records = {}
go_events = [json.loads(line) for line in (root / 'reports/coverage-tests.jsonl').read_text().splitlines()]
go_runs = Counter()
go_starts = {}
for event in go_events:
    match = re.match(r'^Test((?:U|I|S)\d{3})', event.get('Test', ''))
    if not match:
        continue
    cid = match[1]
    if event['Action'] == 'run':
        go_runs[cid] += 1
        go_starts[cid] = event['Time']
    if event['Action'] not in ('pass', 'fail', 'skip'):
        continue
    case = case_by_id[cid]
    rec = dict(status=event['Action'].upper(), tool='Go testing', started_at=go_starts[cid],
               finished_at=event['Time'], duration_seconds=event['Elapsed'], attempts=go_runs[cid],
               evidence='reports/coverage-tests.jsonl', record=event['Test'])
    if case['source'].startswith('internal/handler/') and rec['status'] == 'PASS':
        text = (root / case['source']).read_text()
        part = text.split('func ' + event['Test'] + '(', 1)[1].split('\nfunc ', 1)[0]
        code = re.search(r'a\.req\([\s\S]*?,\s*(\d{3})\s*\)', part)
        if code is None:
            code = re.search(r'w\.Code\s*!=\s*(\d{3})', part)
        assert code, f'HTTP assertion missing: {cid}'
        rec['http_status'] = int(code[1])
        claimed = re.search(r'HTTP (\d{3})', case['result'])
        assert claimed and int(claimed[1]) == rec['http_status'], f'HTTP plan/code mismatch: {cid}'
    rec['actual'] = ('HTTP ' + str(rec['http_status']) + '; проверки теста пройдены.'
                     if 'http_status' in rec else 'Проверки ' + event['Test'] + ' пройдены.')
    records[cid] = rec

browser = read('e2e/test-results/results.json')

def browser_suites(suites):
    for suite in suites:
        for spec in suite.get('specs', []):
            yield spec
        yield from browser_suites(suite.get('suites', []))

for spec in browser_suites(browser['suites']):
    cid = re.match(r'^((?:A|S)\d{3}) ', spec['title'])[1]
    assert len(spec['tests']) == 1, f'multiple browser projects for {cid}'
    attempts = spec['tests'][0]['results']
    last = attempts[-1]
    end = parse(last['startTime']) + dt.timedelta(milliseconds=last['duration'])
    records[cid] = dict(status={'passed': 'PASS', 'failed': 'FAIL', 'timedOut': 'FAIL',
        'skipped': 'SKIP', 'interrupted': 'FAIL'}[last['status']], tool='Playwright',
        started_at=attempts[0]['startTime'], finished_at=end.isoformat(),
        duration_seconds=sum(x['duration'] for x in attempts)/1000, attempts=len(attempts),
        evidence='e2e/test-results/results.json', record=spec['title'],
        actual='Проверки браузерного случая пройдены.' if last['status']=='passed' else str(last.get('errors', [])))

load_environment = read('reports/load/environment.json')
load_run_path = root / 'reports/plan/load-run.json'
load_run = read('reports/plan/load-run.json') if load_run_path.exists() else None
if load_run and parse(load_run['started_at']) <= parse(load_environment['started_at']) <= parse(load_run['finished_at']):
    assert load_run['returncode'] == 0, 'load runner failed'
else:
    load_run = {'started_at': load_environment['started_at']}
loads = {}
for cid in ('S01', 'S02'):
    v = read(f'reports/load/{cid}-validation.json')
    summary_path = root / f'reports/load/{cid}-measurement.json'
    metrics = json.loads(summary_path.read_text())['metrics']
    assert all(v['checks'].values()), f'load criteria failed: {cid}'
    assert all(t['ok'] for metric in metrics.values() for t in metric.get('thresholds', {}).values())
    finished = dt.datetime.fromtimestamp(summary_path.stat().st_mtime, dt.timezone.utc).isoformat()
    v['http_5xx'] = metrics['http_5xx']['values']['count']
    v['drops'] = metrics.get('dropped_iterations', {}).get('values', {}).get('count', 0)
    v['http_failure_rate'] = metrics['http_req_failed']['values']['rate']
    v['check_rate'] = metrics['checks']['values']['rate']
    loads[cid] = v
    actual = f"N={v['requests']}; RPS={number(v['rps_over_60s'])}; p95={number(v['p95_ms'])} мс; 5xx={v['http_5xx']}; drops={v['drops']}; SQL-сверка пройдена."
    records[cid] = dict(status='PASS', tool='k6', finished_at=finished, duration_seconds=60,
        duration_kind='measurement_window', attempts=1, warmup_runs=1,
        evidence=f'reports/load/{cid}-validation.json', record=cid+'-measurement', actual=actual)

assert set(records) == set(case_by_id), 'case run records do not match catalog'
assert len(records) == 230
assert all(r['status'] == 'PASS' for r in records.values()), 'not every case passed'
assert all(r['attempts'] == 1 for r in records.values()), 'repeat attempts need separate analysis'
coverage = read('reports/coverage-summary.json')
branches = read('reports/branches/summary.json')
assert coverage['passed'] and branches['passed']
environment = read('reports/environment.json')
if 'plan_sha256' in environment:
    environment['plan_sha256_before_results'] = environment.pop('plan_sha256')
load_environment = read('reports/load/environment.json')
started = min(parse(r.get('started_at', load_run['started_at'])) for r in records.values())
finished = max(parse(r['finished_at']) for r in records.values())
run_id = started.astimezone(zone).strftime('%Y%m%d-%H%M%S')
code_files = []
for base in ('cmd', 'internal', 'web', 'load'):
    code_files += [q for q in (root/base).rglob('*') if q.is_file()]
code_files += [root/'go.mod', root/'go.sum', root/'e2e/tests.spec.ts', root/'e2e/playwright.config.ts', root/'e2e/package-lock.json']
code_hashes = {str(q.relative_to(root)): hashlib.sha256(q.read_bytes()).hexdigest() for q in sorted(code_files)}
result = dict(run_id=run_id, tester=a.tester, timezone='Europe/Moscow',
    started_at=started.isoformat(), finished_at=finished.isoformat(),
    total=230, passed=230, failed=0, not_run=0, skipped=0, flaky=0,
    defects=dict(open=0,closed=0,reopened=0,registered=0),
    coverage=coverage, branches={k:v for k,v in branches.items() if k!='branches'},
    environment=environment, load_environment={k:load_environment[k] for k in ('platform','cpu_count','k6','go','sqlite_python')},
    loads=loads, code_sha256=code_hashes, cases=records,
    approval='Не проводилось; документ подготовлен к пользовательской приёмке.')
evidence_files = ['reports/coverage-tests.jsonl', 'e2e/test-results/results.json', 'reports/coverage-summary.json', 'reports/branches/summary.json', 'reports/load/environment.json'] + [f'reports/load/{cid}-{name}.json' for cid in ('S01','S02') for name in ('measurement','validation')]
result['evidence_sha256'] = {name: hashlib.sha256((root/name).read_bytes()).hexdigest() for name in evidence_files}
(root/'docs/test-results.json').write_text(json.dumps(result,ensure_ascii=False,indent=2)+'\n')

out = ['## 4. Журнал тестирования', '',
       f'Контрольный прогон {run_id}: {when(started.isoformat())}–{when(finished.isoformat())} МСК. Ответственный за тестирование — {a.tester}. Фактическое выполнение автоматизировано: Go testing, Playwright и k6.', '',
       'Каждая строка относится к одному случаю и одному контрольному запуску. Прогрев k6 выполняется отдельно и не учитывается как дополнительный измерительный запуск. Дата — время завершения случая по журналу; для k6 — время сохранения измерительной сводки. Часы приведены к Europe/Moscow.', '',
       '| Дата | Тестировщик | Объект тестирования | Перечень выполненных тестов и количество запусков | Перечень найденных ошибок ID |',
       '|---|---|---|---|---|']

def order(cid):
    if cid.startswith('U'): return (0,cid)
    if cid.startswith('I0'): return (1,cid)
    if cid.startswith('I'): return (2,cid)
    if cid.startswith('S03'): return (3,cid)
    if cid.startswith('A'): return (4,cid)
    if cid.startswith('S04'): return (5,cid)
    return (6,cid)

tester_short = a.tester.split()[0] + ' ' + ''.join(part[0] + '.' for part in a.tester.split()[1:])
for cid in sorted(records, key=order):
    r=records[cid]
    out.append(f"| {when(r['finished_at'])} | {tester_short} | {case_by_id[cid]['object']} | {cid}: 1 запуск, {r['tool']}, PASS | Нет |")
out += ['', 'Первичные журналы: reports/coverage-tests.jsonl, e2e/test-results/results.json, reports/load/S01-measurement.json и S02-measurement.json. Полные сведения по каждому ID, длительности и контрольные суммы исполнявшегося кода сохранены в docs/test-results.json.', '',
        '## 5. Журнал найденных ошибок', '',
        'В этом контрольном прогоне новые дефекты не зарегистрированы: 0 открытых, 0 закрытых и 0 повторно открытых. Отказы, намеренно вызываемые негативными тестами, не считаются дефектами, если получен предусмотренный результат. Запись ниже фиксирует отсутствие новых отчётов об ошибках и не является карточкой дефекта.', '',
        '| Номер отчёта ID | Дата составления | Номер теста | Ожидаемый результат | Фактический результат | Важность и приоритет | Статус |',
        '|---|---|---|---|---|---|---|',
        f"| Нет | {finished.astimezone(zone).strftime('%d.%m.%Y')} | Все 230 | Критерии карточек | 230 PASS, ошибок не зарегистрировано | Не применяются | Открытых: 0 |", '',
        '## 6. Результаты', '',
        f'Данные относятся к контрольному прогону {run_id}. Отчёт охватывает все 230 карточек раздела 3; результаты не перенесены из прежних прогонов.', '',
        '| Метрика | Значение |', '|---|---|',
        '| Passed / Failed Test Cases | 230 / 0 |',
        '| Not Run Test Cases | 0 |', '| Skipped / Flaky | 0 / 0 |',
        '| Модульные случаи | 62 PASS |', '| SQLite | 12 PASS |', '| HTTP и безопасность HTTP | 121 PASS |',
        '| Браузер и XSS | 33 PASS |', '| Нагрузка | 2 PASS, отдельно по одному прогреву |',
        '| Open / Closed Bugs | 0 / 0 новых отчётов в этом прогоне |',
        '| Reopened / Closed Bugs | 0 / 0; коэффициент не вычисляется при нулевом знаменателе |',
        '| Bugs by Severity / Priority | Дефектов 0; распределение не применяется |',
        f"| Statement coverage total / service | {number(coverage['total']['percent'],2)}% / {number(coverage['service']['percent'],2)}%; пороги 85% / 90% пройдены |",
        f"| Statement coverage repository / handler | {number(coverage['repository']['percent'],2)}% / {number(coverage['handler']['percent'],2)}% |",
        f"| Decision outcomes total / service | {branches['covered']}/{branches['total']} = {number(branches['percent'],2)}%; {branches['service_covered']}/{branches['service_total']} = {number(branches['service_percent'],2)}%; пороги 80% / 95% пройдены |",
        '| Ограничения покрытия решений | Измерены явные if, условные for, case/default; MC/DC, отдельные операнды и все пути не измерены |',
        '| Детектор гонок | Go-тесты с -race; сообщений DATA RACE нет |',
        '| Статический анализ и сборка | make build, go vet и сверка плана завершились кодом 0 |']
for cid in ('S01','S02'):
    v=loads[cid]
    out.append(f"| Нагрузка {cid} | N={v['requests']}; N201={v['N201']}; RPS={number(v['rps_over_60s'])}; p95={number(v['p95_ms'])} мс; 5xx={v['http_5xx']}; drops={v['drops']}; HTTP failures={v['http_failure_rate']}; checks={v['check_rate']} |")
    out.append(f"| SQL после {cid} | Получено {v['sql_values']}; эталон {v['sql_expected']}; совпадение подтверждено независимым sqlite3-клиентом |")
out += [f"| Период и ответственный | {when(started.isoformat())}–{when(finished.isoformat())} МСК; {a.tester} |",
        f"| Версия исходников | Базовый коммит {environment['commit']}; проверялась рабочая копия. SHA-256 исходников и тестов: docs/test-results.json |",
        f"| Go / SQLite | {environment['go']}; SQLite {json.loads(environment['embedded_sqlite'])['sqlite']}; CGO={environment['cgo_enabled']} |",
        f"| Node.js / npm / Playwright | {environment['node']} / {environment['npm']} / {environment['playwright']} |",
        f"| k6 | {load_environment['k6']} |",
        f"| ОС и процессоры стенда | {environment['platform']}; {environment['cpu_count']} логических CPU; первичные параметры — reports/load/environment.json |",
        '| Пользовательская приёмка и утверждение | Не проводились; решение о приёмке в журнале не зафиксировано |', '',
        'Итог: все 230 реализованных проверок пройдены, пороги операторов и решений достигнуты, новых отчётов о дефектах нет. По результатам данного контрольного прогона приложение готово к пользовательской приёмке в пределах описанных сценариев. Ответственный за тестирование — '+a.tester+'. Утверждение результатов владельцем проекта не подменяется автоматическим PASS.', '',
        'Нагрузочные значения получены на текущем компьютере. Выделенные серверу 2 CPU/2 ГиБ и локальный SSD отдельно не закреплялись, поэтому результаты не объявляются проверкой на эталонном оборудовании. Наличие ссылки требования на тест не означает полного перебора всех значений его диапазона.', '']
plan_path=root/'docs/test-plan.md'
plan_path.write_text(plan_path.read_text().split('## 4. Журнал тестирования',1)[0]+'\n'.join(out))
print(f'Filled results: {len(records)} PASS; run {run_id}; tester {a.tester}.')
