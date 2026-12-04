import { test as base, expect, Page, TestInfo } from '@playwright/test';
import { ChildProcess, spawn, execFileSync } from 'node:child_process';
import { createServer } from 'node:net';
import { appendFileSync, mkdirSync } from 'node:fs';
import path from 'node:path';
import { createHash } from 'node:crypto';
const root = path.resolve(__dirname, '..');
type SQLRow = Record<string, string | number | null>;
class AppServer {
    process?: ChildProcess;
    url = '';
    readonly db: string;
    readonly log: string;
    constructor(readonly info: TestInfo) {
        this.db = info.outputPath('tasks.db');
        this.log = info.outputPath('server.log');
        mkdirSync(path.dirname(this.db), { recursive: true });
    }
    sql(query: string, args: unknown[] = []): SQLRow[] {
        const script = `import sqlite3,json,sys
c=sqlite3.connect(sys.argv[1],timeout=5)
c.row_factory=sqlite3.Row
r=c.execute(sys.argv[2],json.loads(sys.argv[3]))
rows=[dict(x) for x in r.fetchall()] if r.description else []
c.commit()
c.close()
print(json.dumps(rows,ensure_ascii=False))`;
        return JSON.parse(execFileSync('python3', ['-c', script, this.db, query, JSON.stringify(args)], { encoding: 'utf8' }));
    }
    async start(): Promise<void> {
        const socket = createServer();
        await new Promise<void>((resolve, reject) => {
            socket.once('error', reject);
            socket.listen(0, '127.0.0.1', resolve);
        });
        const address = socket.address();
        if (!address || typeof address === 'string') {
            throw new Error('No TCP port');
        }
        const port = address.port;
        await new Promise<void>((resolve, reject) => socket.close(err => err ? reject(err) : resolve()));
        this.url = `http://127.0.0.1:${port}`;
        const binary = process.env.TASKS_BINARY || path.join(root, 'bin/tasks');
        const child = spawn(binary, [], { env: { ...process.env, ADDR: `127.0.0.1:${port}`, DB_PATH: this.db }, stdio: ['ignore', 'pipe', 'pipe'] });
        this.process = child;
        let spawnError: Error | undefined;
        child.once('error', error => {
            spawnError = error;
        });
        child.stdout?.on('data', data => appendFileSync(this.log, data));
        child.stderr?.on('data', data => appendFileSync(this.log, data));
        const end = Date.now() + 5000;
        while (Date.now() < end) {
            if (spawnError) {
                throw spawnError;
            }
            if (child.exitCode !== null) {
                throw new Error(`Server exited: ${child.exitCode}`);
            }
            try {
                const response = await fetch(`${this.url}/api/tasks`, { signal: AbortSignal.timeout(500) });
                if (response.status === 401) {
                    return;
                }
            }
            catch (_) {
            }
            await new Promise(resolve => setTimeout(resolve, 50));
        }
        throw new Error('Server readiness exceeded 5 seconds');
    }
    async stop(): Promise<void> {
        const child = this.process;
        if (!child || child.exitCode !== null || child.signalCode !== null) {
            return;
        }
        await new Promise<void>((resolve, reject) => {
            const timer = setTimeout(() => {
                child.kill('SIGKILL');
                reject(new Error('Shutdown exceeded 5 seconds'));
            }, 5000);
            child.once('exit', () => {
                clearTimeout(timer);
                resolve();
            });
            child.kill('SIGTERM');
        });
        this.process = undefined;
    }
}
const test = base.extend<{
    app: AppServer;
}>({
    app: async ({ browser }, use, info) => {
        await info.attach('browser-version', { body: JSON.stringify({ version: browser.version(), executableOverride: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || null }), contentType: 'application/json' });
        const app = new AppServer(info);
        try {
            await app.start();
            await use(app);
        }
        finally {
            await app.stop();
        }
    },
});
const password = 'password1234';
const fixtureHash = "$2a$04$i35ztzoGJdyPcYTc6OzzQuh1yOXCvcyCArlaPVsf7r1cAD9FK8bhy";
function seedAccounts(app: AppServer) {
    app.sql('INSERT INTO users(id,email,name,password_hash) VALUES(1,?,?,?),(2,?,?,?),(3,?,?,?)', ['owner@example.com', 'Владелец', fixtureHash, 'member@example.com', 'Участник', fixtureHash, 'other@example.com', 'Посторонний', fixtureHash]);
    for (const id of [1, 2, 3]) {
        const token = id.toString(16).padStart(64, '0');
        app.sql('INSERT INTO sessions VALUES(?,?,4102444800)', [createHash('sha256').update(token).digest('hex'), id]);
    }
}
function seedTask(app: AppServer, title = 'Отчёт', status = 'new', project = false) {
    app.sql("INSERT INTO tasks(id,owner_id,project_id,assignee_id,title,description,status,priority,due_date,created_at,updated_at) VALUES(1,1,?,NULL,?,'Детали',?,'high','2027-01-15','2026-12-01T10:00:00Z','2026-12-01T10:00:00Z')", [project ? 1 : null, title, status]);
}
function seedProject(app: AppServer) {
    app.sql("INSERT INTO projects VALUES(1,'Запуск',1)");
    app.sql("INSERT INTO members VALUES(1,1,'owner')");
    app.sql("INSERT INTO members VALUES(1,2,'member')");
}
function seedPages(app: AppServer) {
    for (let i = 0; i < 22; i++)
        app.sql("INSERT INTO tasks(owner_id,title,description,status,priority,due_date,created_at,updated_at) VALUES(1,?,'','new',?,'','2026-12-01T10:00:00Z','2026-12-01T10:00:00Z')", ['Задача ' + i, i % 2 ? 'high' : 'low']);
}
async function openWorkspace(app: AppServer, page: Page, user = 1) {
    await page.context().addCookies([{ name: 'session', value: user.toString(16).padStart(64, '0'), url: app.url, httpOnly: true, sameSite: 'Strict' }]);
    await page.goto(app.url);
    await expect(page.locator('#workspace')).toBeVisible();
    await expect(page.locator('#task-count')).toContainText('Всего:');
}
async function prepare(app: AppServer, page: Page, kind = 'empty', user = 1) {
    seedAccounts(app);
    if (kind === 'project' || kind === 'shared') {
        seedProject(app);
    }
    if (kind === 'task' || kind === 'shared') {
        seedTask(app, 'Отчёт', 'new', kind === 'shared');
    }
    if (kind === 'done') {
        seedTask(app, 'Отчёт', 'done');
    }
    if (kind === 'pages') {
        seedPages(app);
    }
    await openWorkspace(app, page, user);
    if (kind === 'project' || kind === 'shared') {
        await page.locator('#project-list').getByRole('button', { name: 'Запуск', exact: true }).click();
        await expect(page.locator('#list-title')).toHaveText('Запуск');
        await expect(page.locator('#task-count')).toContainText('Всего:');
    }
}
async function openEditor(page: Page) {
    await page.getByRole('button', { name: 'Отчёт', exact: true }).click();
    await expect(page.locator('#task-dialog')).toBeVisible();
}
async function openDeletion(app: AppServer, page: Page) {
    await prepare(app, page, 'task');
    await openEditor(page);
    await page.locator('#delete-task').click();
    await expect(page.locator('#confirm-dialog')).toBeVisible();
}
async function emptyTaskForm(page: Page) {
    await page.locator('#new-task').click();
    await expect(page.locator('#task-dialog')).toBeVisible();
}
async function saveTask(page: Page) {
    await page.locator('#task-form').getByRole('button', { name: 'Сохранить', exact: true }).click();
}
test('A001 Регистрация в интерфейсе', async ({ app, page }) => {
    await page.goto(app.url);
    await page.locator('#auth-toggle').click();
    await page.getByLabel('Имя', { exact: true }).fill('Анна');
    await page.getByLabel('Электронная почта', { exact: true }).fill('anna@example.com');
    await page.getByLabel('Пароль', { exact: true }).fill(password);
    await page.getByRole('button', { name: 'Зарегистрироваться', exact: true }).click();
    await expect(page.locator('#workspace')).toBeVisible();
    expect(app.sql('SELECT email,name FROM users')).toEqual([{ email: 'anna@example.com', name: 'Анна' }]);
});
test('A002 Вход в интерфейсе', async ({ app, page }) => {
    seedAccounts(app);
    await page.goto(app.url);
    await page.getByLabel('Электронная почта', { exact: true }).fill('owner@example.com');
    await page.getByLabel('Пароль', { exact: true }).fill(password);
    await page.getByRole('button', { name: 'Войти', exact: true }).click();
    await expect(page.locator('#workspace')).toBeVisible();
    await expect(page.locator('#user-name')).toHaveText('Владелец');
});
test('A003 Неверный пароль в интерфейсе', async ({ app, page }) => {
    seedAccounts(app);
    await page.goto(app.url);
    await page.getByLabel('Электронная почта', { exact: true }).fill('owner@example.com');
    await page.getByLabel('Пароль', { exact: true }).fill('wrong-password');
    await page.getByRole('button', { name: 'Войти', exact: true }).click();
    await expect(page.locator('#auth-error')).toContainText('Проверьте почту и пароль');
    await expect(page.locator('#auth-view')).toBeVisible();
});
test('A004 Выход в интерфейсе', async ({ app, page }) => {
    await prepare(app, page);
    await page.locator('#logout').click();
    await expect(page.locator('#auth-view')).toBeVisible();
    expect(app.sql('SELECT count(*) AS n FROM sessions WHERE user_id=1')[0].n).toBe(0);
});
test('A005 Создание задачи в интерфейсе', async ({ app, page }) => {
    await prepare(app, page);
    await emptyTaskForm(page);
    await page.locator('#task-form [name=title]').fill('  Подготовить отчёт  ');
    await page.locator('#task-form [name=description]').fill('Данные за месяц');
    await page.locator('#task-form [name=priority]').selectOption('high');
    await page.locator('#task-form [name=due_date]').fill('2027-01-15');
    await saveTask(page);
    await expect(page.getByRole('button', { name: 'Подготовить отчёт', exact: true })).toBeVisible();
    expect(app.sql('SELECT title,description,priority,due_date FROM tasks')).toEqual([{ title: 'Подготовить отчёт', description: 'Данные за месяц', priority: 'high', due_date: '2027-01-15' }]);
});
test('A006 Название из пробелов в интерфейсе', async ({ app, page }) => {
    await prepare(app, page);
    await emptyTaskForm(page);
    await page.locator('#task-form [name=title]').fill('   ');
    await saveTask(page);
    await expect(page.locator('#task-form .form-error')).toContainText('Проверьте поля');
    expect(app.sql('SELECT count(*) AS n FROM tasks')[0].n).toBe(0);
});
test('A007 Редактирование названия', async ({ app, page }) => {
    await prepare(app, page, 'task');
    await openEditor(page);
    await page.locator('#task-form [name=title]').fill('Обновлённый отчёт');
    await saveTask(page);
    await expect(page.getByRole('button', { name: 'Обновлённый отчёт', exact: true })).toBeVisible();
    expect(app.sql('SELECT title FROM tasks WHERE id=1')[0].title).toBe('Обновлённый отчёт');
});
test('A008 Завершение задачи', async ({ app, page }) => {
    await prepare(app, page, 'task');
    await page.locator('.status-select').selectOption('done');
    await expect(page.locator('.status-select')).toHaveValue('done');
    expect(app.sql('SELECT status FROM tasks WHERE id=1')[0].status).toBe('done');
});
test('A009 Повторное открытие задачи', async ({ app, page }) => {
    await prepare(app, page, 'done');
    await page.locator('.status-select').selectOption('new');
    await expect(page.locator('.status-select')).toHaveValue('new');
    expect(app.sql('SELECT status FROM tasks WHERE id=1')[0].status).toBe('new');
});
test('A010 Пустой список в интерфейсе', async ({ app, page }) => {
    await prepare(app, page);
    await page.reload();
    await expect(page.getByText('Задач пока нет', { exact: true })).toBeVisible();
    await expect(page.locator('.task-card')).toHaveCount(0);
});
test('A011 Первая страница списка', async ({ app, page }) => {
    await prepare(app, page, 'pages');
    await page.reload();
    await expect(page.locator('.task-card')).toHaveCount(20);
});
test('A012 Вторая страница списка', async ({ app, page }) => {
    await prepare(app, page, 'pages');
    await page.locator('#next-page').click();
    await expect(page.locator('.task-card')).toHaveCount(2);
    await expect(page.locator('#page-number')).toHaveText('2');
});
test('A013 Фильтр приоритета в интерфейсе', async ({ app, page }) => {
    await prepare(app, page, 'pages');
    await page.locator('#filters [name=priority]').selectOption('high');
    await expect(page.locator('.task-card')).toHaveCount(11);
    await expect(page.locator('#page-number')).toHaveText('1');
});
test('A014 Поиск без совпадений в интерфейсе', async ({ app, page }) => {
    await prepare(app, page, 'pages');
    await page.locator('#filters [name=q]').fill('несуществующая');
    await expect(page.locator('.task-card')).toHaveCount(0);
});
test('A015 Сброс фильтров', async ({ app, page }) => {
    await prepare(app, page, 'pages');
    await page.locator('#filters [name=q]').fill('несуществующая');
    await expect(page.locator('.task-card')).toHaveCount(0);
    await page.getByRole('button', { name: 'Сбросить', exact: true }).click();
    await expect(page.locator('.task-card')).toHaveCount(20);
    await expect(page.locator('#filters [name=q]')).toHaveValue('');
});
test('A016 Сессия после перезапуска', async ({ app, page }) => {
    await prepare(app, page);
    await app.stop();
    await app.start();
    await page.goto(app.url);
    await expect(page.locator('#workspace')).toBeVisible();
    await expect(page.locator('#user-name')).toHaveText('Владелец');
});
test('A017 Задача после перезапуска', async ({ app, page }) => {
    await prepare(app, page, 'task');
    await app.stop();
    await app.start();
    await page.goto(app.url);
    await expect(page.getByRole('button', { name: 'Отчёт', exact: true })).toBeVisible();
});
test('A018 Создание проекта в интерфейсе', async ({ app, page }) => {
    await prepare(app, page);
    await page.locator('#new-project').click();
    await page.locator('#project-form [name=name]').fill('Запуск');
    await page.locator('#project-form').getByRole('button', { name: 'Создать проект', exact: true }).click();
    await expect(page.locator('#list-title')).toHaveText('Запуск');
    expect(app.sql('SELECT role FROM members WHERE user_id=1')[0].role).toBe('owner');
});
test('A019 Добавление участника в интерфейсе', async ({ app, page }) => {
    await prepare(app, page, 'project');
    await page.locator('#team-button').click();
    await page.locator('#member-form [name=email]').fill('other@example.com');
    await page.locator('#member-form').getByRole('button', { name: 'Добавить участника', exact: true }).click();
    await expect(page.locator('#members .member')).toHaveCount(3);
});
test('A020 Удаление участника в интерфейсе', async ({ app, page }) => {
    await prepare(app, page, 'shared');
    app.sql('UPDATE tasks SET assignee_id=2 WHERE id=1');
    await page.locator('#team-button').click();
    await page.getByRole('button', { name: 'Убрать Участник из проекта', exact: true }).click();
    await expect(page.locator('#members .member')).toHaveCount(1);
    expect(app.sql('SELECT assignee_id FROM tasks WHERE id=1')[0].assignee_id).toBeNull();
});
test('A021 Участник не видит управление командой', async ({ app, page }) => {
    await prepare(app, page, 'project', 2);
    await page.locator('#team-button').click();
    await expect(page.locator('#member-form')).toBeHidden();
    await expect(page.locator('#members .member')).toHaveCount(2);
});
test('A022 Назначение исполнителя в интерфейсе', async ({ app, page }) => {
    await prepare(app, page, 'shared');
    await openEditor(page);
    await page.locator('#task-form [name=assignee_id]').selectOption({ label: 'Участник' });
    await saveTask(page);
    await expect(page.locator('#task-dialog')).toBeHidden();
    expect(app.sql('SELECT assignee_id FROM tasks WHERE id=1')[0].assignee_id).toBe(2);
});
test('A023 Добавление комментария в интерфейсе', async ({ app, page }) => {
    await prepare(app, page, 'shared', 2);
    await openEditor(page);
    await page.locator('#comment-form [name=body]').fill('Приступаю');
    await page.locator('#comment-form').getByRole('button', { name: 'Отправить', exact: true }).click();
    await expect(page.locator('#comments')).toContainText('Приступаю');
    expect(app.sql('SELECT author_id FROM comments')[0].author_id).toBe(2);
});
test('A024 Чтение комментария коллеги', async ({ app, page }) => {
    seedAccounts(app);
    seedProject(app);
    seedTask(app, 'Отчёт', 'new', true);
    app.sql("INSERT INTO comments VALUES(1,1,2,'Приступаю','2026-12-01T11:00:00Z')");
    await openWorkspace(app, page);
    await page.locator('#project-list').getByRole('button', { name: 'Запуск', exact: true }).click();
    await expect(page.locator('#list-title')).toHaveText('Запуск');
    await page.getByRole('button', { name: 'Отчёт', exact: true }).click();
    await expect(page.locator('#comments')).toContainText('Приступаю');
    await expect(page.locator('#comments')).toContainText('Участник');
});
test('A025 Отмена удаления', async ({ app, page }) => {
    await openDeletion(app, page);
    await page.locator('#cancel-delete').click();
    await expect(page.locator('#task-dialog')).toBeVisible();
    expect(app.sql('SELECT count(*) AS n FROM tasks')[0].n).toBe(1);
});
test('A026 Подтверждение удаления', async ({ app, page }) => {
    await openDeletion(app, page);
    await page.locator('#confirm-delete').click();
    await expect(page.locator('.task-card')).toHaveCount(0);
    expect(app.sql('SELECT count(*) AS n FROM tasks')[0].n).toBe(0);
});
test('A027 Сообщение об отказе хранения', async ({ app, page }) => {
    await prepare(app, page);
    await emptyTaskForm(page);
    await page.locator('#task-form [name=title]').fill('Сбой');
    app.sql('DROP TABLE tasks');
    await saveTask(page);
    await expect(page.locator('#task-form .form-error')).toContainText('Не удалось сохранить');
    await expect(page.locator('#task-dialog')).toBeVisible();
    await expect(page.locator('#task-form [name=title]')).toHaveValue('Сбой');
});
test('A028 Мобильная раскладка', async ({ app, page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    seedAccounts(app);
    seedTask(app, 'Мобильная задача');
    await openWorkspace(app, page);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
    await page.screenshot({ path: base.info().outputPath('mobile.png'), fullPage: true });
});
test('A029 Открытие формы клавиатурой', async ({ app, page }) => {
    await prepare(app, page);
    await page.locator('#new-task').focus();
    await page.keyboard.press('Enter');
    await expect(page.locator('#task-dialog')).toBeVisible();
});
test('A030 Закрытие формы клавиатурой', async ({ app, page }) => {
    await prepare(app, page);
    await emptyTaskForm(page);
    await page.keyboard.press('Escape');
    await expect(page.locator('#task-dialog')).toBeHidden();
});
test('S041 XSS при добавлении задачи', async ({ app, page }) => {
    await prepare(app, page);
    await emptyTaskForm(page);
    const payload = '<img src=x onerror="window.xss=1">';
    await page.locator('#task-form [name=title]').fill(payload);
    await saveTask(page);
    await expect(page.getByRole('button', { name: payload, exact: true })).toBeVisible();
    await expect(page.locator('#task-list img')).toHaveCount(0);
    expect(await page.evaluate(() => ('xss' in window))).toBe(false);
});
test('S042 XSS при чтении сохранённой задачи', async ({ app, page }) => {
    seedAccounts(app);
    const payload = '<img src=x onerror="window.xss=1">';
    seedTask(app, payload);
    await openWorkspace(app, page);
    await expect(page.getByRole('button', { name: payload, exact: true })).toBeVisible();
    await expect(page.locator('#task-list img')).toHaveCount(0);
    expect(await page.evaluate(() => ('xss' in window))).toBe(false);
});
test('S043 XSS в комментарии', async ({ app, page }) => {
    await prepare(app, page, 'shared');
    await openEditor(page);
    await page.locator('#comment-form [name=body]').fill('<script>window.xss=1</script>');
    await page.locator('#comment-form').getByRole('button', { name: 'Отправить', exact: true }).click();
    await expect(page.locator('#comments')).toContainText('<script>window.xss=1</script>');
    expect(await page.evaluate(() => ('xss' in window))).toBe(false);
});
