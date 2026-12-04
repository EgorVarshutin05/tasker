#!/usr/bin/env python3
"""Keep the numbered plan cards in sync with the explicit case catalog."""
import json
from datetime import datetime
from zoneinfo import ZoneInfo
from collections import defaultdict
from pathlib import Path
root = Path(__file__).resolve().parents[1]
path = root / 'docs/test-plan.md'
plan = path.read_text()
cases = json.loads((root / 'docs/test-cases.json').read_text())
requirements = json.loads((root / 'docs/requirements.json').read_text())
result_path = root / 'docs/test-results.json'
execution = json.loads(result_path.read_text()) if result_path.exists() else None

rows = ['<!-- requirements:start -->', '',
        'Каждая строка задаёт одно наблюдаемое действие или правило. Условия и критерии применяются совместно с контрактами раздела 1.2. ID вида Fxx.yy обозначает самостоятельное функциональное требование; Nxx.yy — требование к качеству или защите. Префикс объединяет предметную область, но не заменяет отдельные требования.', '']
for prefix, title in [('F', 'Функциональные требования'), ('N', 'Требования к качеству и защите')]:
    rows.extend(['**' + title + '**', '',
                 '| ID | Требование | Критерий приёмки | Аттестация |',
                 '|---|---|---|---|'])
    for r in sorted((r for r in requirements if r['id'].startswith(prefix)), key=lambda r: r['id']):
        rows.append('| ' + ' | '.join(r[k] for k in ('id', 'statement', 'criteria', 'acceptance')) + ' |')
    rows.append('')
rows.extend(['Связи с проверками приведены в поле «Требования» каждой карточки и в матрице раздела 3.12. Перечень реализаций и критерии не расширяют текущие возможности приложения.', '', '<!-- requirements:end -->'])
left, rest = plan.split('<!-- requirements:start -->', 1)
_, right = rest.split('<!-- requirements:end -->', 1)
plan = left + '\n'.join(rows) + right

groups = ['Модульные проверки', 'Интеграция SQLite', 'HTTP пользователи', 'HTTP проекты',
          'HTTP задачи', 'HTTP комментарии', 'HTTP границы', 'Безопасность HTTP',
          'Браузер', 'Безопасность браузера', 'Нагрузка']
out = ['## 3. Детальный план тестов', '',
       'Каждая карточка соответствует одному самостоятельному тесту. У HTTP-карточки ровно один проверяемый запрос; SQL-фикстура готовит данные до него. Несколько проверок полей одного ответа составляют один контракт результата. У браузерной карточки одно проверяемое действие пользователя; фоновые GET и автоматический вход после регистрации относятся к поведению приложения.', '',
       'Каждый тест запускается на новой фикстуре. Подготовка и очистка не являются отдельными проверяемыми запросами. I011 проверяет одну характеристику конкурентного сохранения без HTTP; S01 и S02 являются отдельными нагрузочными сценариями однотипных запросов.', '',
       'Порядок карточек: правила данных → SQLite → пользователи → проекты → задачи → комментарии → границы протокола → безопасность → интерфейс → нагрузка. HTTP-операции расположены в порядке создания, чтения, изменения и удаления; для каждого действия сначала успешные случаи, затем отказы. В аутентификации сначала регистрация, затем вход, проверка сессии и выход. ID уникальны и не зависят от положения карточки в документе.', '']
out.extend(['**Навигация по темам:**', ''])
for n, group in enumerate(groups, 1):
    anchor = '3' + str(n) + '-' + group.lower().replace(' ', '-')
    count = sum(c['group'] == group for c in cases)
    out.append(f'{n}. [{group}](#{anchor}) — {count} отдельных карточек.')
out.append('')
def case_order(c):
    if c['group'] == 'HTTP пользователи':
        route_order = {'/api/auth/register': 0, '/api/auth/login': 1, '/api/me': 2, '/api/auth/logout': 3}
        return (route_order.get(c['object'].split(' ', 1)[1], 4), c['type'] == 'негативный', c['id'])
    if c['group'] in ('HTTP задачи', 'HTTP проекты', 'HTTP комментарии'):
        method = c['object'].split(' ', 1)[0]
        return ({'POST': 0, 'GET': 1, 'PUT': 2, 'DELETE': 3}[method], c['type'] == 'негативный', c['id'])
    return (0, False, c['id'])

for index, group in enumerate(groups, 1):
    out.extend([f'### 3.{index} {group}', ''])
    for c in sorted((c for c in cases if c['group'] == group), key=case_order):
        out.extend([f"#### {c['id']} {c['title']}", '',
                    f"**Цель:** {c['title']}.", '', f"**Тип:** {c['type']}.", '',
                    f"**Объект:** {c['object']}.", '',
                    f"**Предусловия:** {c['preconditions']}", '',
                    f"**Входные данные:** {c['inputs']}", '',
                    f"**Косвенные данные:** {c['indirect']}", '', '**Шаги:**', ''])
        out.extend(f'{n}. {step}' for n, step in enumerate(c['steps'], 1))
        out.extend(['', f"**Результат и проверка:** {c['result']}", '',
                    f"**Постусловия:** {c['postconditions']}", '',
                    f"**Источник:** {c['source']}", '',
                    f"**Требования:** {', '.join(c['requirements'])}.", ''])
        if execution and c['id'] in execution['cases']:
            r = execution['cases'][c['id']]
            stamp = datetime.fromisoformat(r['finished_at'].replace('Z', '+00:00')).astimezone(ZoneInfo('Europe/Moscow')).strftime('%d.%m.%Y %H:%M:%S')
            duration = f"{r['duration_seconds']:.3f}".replace('.', ',')
            details = r['actual'] + ' ' if r['tool'] == 'k6' else ('HTTP ' + str(r['http_status']) + '; ' if 'http_status' in r else '')
            duration_note = '60 с измерения' if r.get('duration_kind') == 'measurement_window' else duration + ' с по журналу'
            out.extend([f"**Фактический результат:** {r['status']}; {details}{stamp} МСК; {r['attempts']} запуск; {duration_note}. Протокол по ID — в разделе 4.", ''])

refs = defaultdict(list)
for c in cases:
    for req in c['requirements']:
        refs[req].append(c['id'])
out.extend(['### 3.12 Трассируемость требований', ''])
for req, ids in sorted(refs.items()):
    out.extend([f"**{req}:** {', '.join(sorted(ids))}.", ''])
out.extend(['### 3.13 Сверка плана с кодом', '',
            'docs/requirements.json содержит самостоятельные требования, критерии приёмки и ссылки на тесты. docs/test-cases.json содержит поля карточек. tools/sync_test_plan.py обновляет таблицы раздела 1.1 и карточки раздела 3. tools/check_test_plan.py сверяет ID с Go AST и Playwright AST, запрещает t.Run и циклы вариантов в модульных и HTTP-тестах, проверяет ровно один HTTP-вызов в каждом HTTP-тесте и двустороннее соответствие ID требований и тестов. Повторный запуск отдельного случая не зависит от предыдущего.', '',
            'Пример отдельного запуска: go test ./internal/handler -run ^TestI100CreatePersonal$. Для браузера: cd e2e; npx playwright test --grep ^A005. Полная сверка: make test-plan. Отчёт сверки: reports/plan/case-audit.json.', '',
            'Фактические результаты хранятся отдельно в docs/verification.md и reports/. Проценты операторов и решений измеряются разными инструментами. Разделы 4–6 заполнены по первичным журналам контрольного прогона; инструмент tools/fill_test_results.py переносит факты в документ без изменения критериев карточек.', ''])
left = plan.split('## 3. Детальный план тестов', 1)[0]
right = '## 4. Журнал тестирования' + plan.split('## 4. Журнал тестирования', 1)[1]
path.write_text(left + '\n'.join(out) + '\n' + right)
print(f'Updated {len(cases)} independent cards.')
