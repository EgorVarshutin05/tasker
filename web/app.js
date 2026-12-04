'use strict';
const $ = s => document.querySelector(s);
const labels = { new: 'Новая', in_progress: 'В работе', done: 'Выполнена', low: 'Низкий', medium: 'Средний', high: 'Высокий' };
const state = { user: null, projects: [], scope: 'personal', page: 1, task: null, members: [], register: false, request: 0 };
const messages = { validation: 'Проверьте поля и длину значений. Название — 1–100 символов, описание — до 5000; исполнитель должен быть участником проекта.', unauthorized: 'Войдите в аккаунт. Проверьте почту и пароль.', forbidden: 'Недостаточно прав для этого действия.', not_found: 'Запись не найдена или больше недоступна.', conflict: 'Эта почта уже зарегистрирована.', bad_json: 'Не удалось прочитать данные формы.', storage: 'Не удалось сохранить данные. Попробуйте ещё раз.', transition: 'Этот переход статуса недоступен.' };
async function api(path, method = 'GET', body) {
    let response;
    try {
        response = await fetch(path, { method, headers: { 'X-CSRF-Protection': '1', ...(body === undefined ? {} : { 'Content-Type': 'application/json' }) }, ...(body === undefined ? {} : { body: JSON.stringify(body) }) });
    }
    catch {
        throw new Error('Нет соединения с сервером. Проверьте подключение и повторите действие.');
    }
    if (!response.ok) {
        const data = await response.json().catch(() => ({}));
        if (response.status === 401 && state.user) {
            showAuth();
        }
        throw new Error(messages[data.error] || 'Не удалось выполнить запрос. Попробуйте ещё раз.');
    }
    return response.status === 204 ? null : response.json();
}
function el(tag, text, cls) {
    const n = document.createElement(tag);
    if (text !== undefined) {
        n.textContent = text;
    }
    if (cls) {
        n.className = cls;
    }
    return n;
}
let noticeTimer;
function notice(text) {
    $('#notice').textContent = text;
    clearTimeout(noticeTimer);
    noticeTimer = setTimeout(() => $('#notice').textContent = '', 3500);
}
function showAuth() {
    state.user = null;
    state.request++;
    document.querySelectorAll('dialog[open]').forEach(d => d.close());
    $('#workspace').hidden = true;
    $('#auth-view').hidden = false;
}
function currentProject() {
    return state.projects.find(p => String(p.id) === state.scope);
}
async function enter(user) {
    state.user = user;
    state.scope = 'personal';
    state.page = 1;
    $('#user-name').textContent = user.name;
    $('#auth-view').hidden = true;
    $('#workspace').hidden = false;
    await loadProjects();
    await loadTasks();
}
async function loadProjects() {
    state.projects = await api('/api/projects');
    renderNavigation();
}
function renderNavigation() {
    const list = $('#project-list');
    list.replaceChildren();
    for (const p of state.projects) {
        const b = el('button', p.name, 'nav-item');
        b.dataset.scope = String(p.id);
        list.append(b);
    }
    document.querySelectorAll('[data-scope]').forEach(b => b.classList.toggle('active', b.dataset.scope === state.scope));
    const p = currentProject();
    $('#list-title').textContent = p ? p.name : state.scope === 'all' ? 'Все доступные задачи' : 'Личные задачи';
    $('#scope-label').textContent = p ? 'Общее пространство' : 'Ваше пространство';
    $('#team-button').hidden = !p;
}
async function loadTasks() {
    const request = ++state.request;
    $('#list-error').textContent = '';
    const data = new FormData($('#filters'));
    const q = new URLSearchParams();
    for (const k of ['q', 'status', 'priority', 'due_after', 'due_before'])
        if (data.get(k)) {
            q.set(k, data.get(k));
        }
    const [sort, direction] = String(data.get('order')).split(':');
    q.set('sort', sort);
    q.set('direction', direction);
    q.set('page', String(state.page));
    q.set('limit', '20');
    if (state.scope !== 'all') {
        q.set('project_id', state.scope);
    }
    try {
        const result = await api('/api/tasks?' + q);
        if (request !== state.request) {
            return;
        }
        if (result.items.length === 0 && state.page > 1) {
            state.page--;
            return loadTasks();
        }
        renderTasks(result);
    }
    catch (e) {
        if (request === state.request) {
            $('#list-error').textContent = e.message;
            $('#task-list').replaceChildren();
            $('#task-count').textContent = '';
            $('#prev-page').disabled = true;
            $('#next-page').disabled = true;
        }
    }
}
function formatDate(value) {
    return value ? new Date(value.length === 10 ? value + 'T12:00:00' : value).toLocaleDateString('ru-RU') : '';
}
function renderTasks(result) {
    const list = $('#task-list');
    list.replaceChildren();
    if (!result.items.length) {
        const empty = el('div', undefined, 'empty');
        empty.append(el('h2', 'Задач пока нет'), el('p', 'Создайте задачу или измените фильтры.'));
        list.append(empty);
    }
    for (const t of result.items) {
        const card = el('article', undefined, 'task-card'), main = el('div', undefined, 'task-main'), open = el('button', t.title, 'task-open');
        open.type = 'button';
        open.addEventListener('click', () => openTask(t.id).catch(e => notice(e.message)));
        main.append(open);
        const meta = el('div', undefined, 'task-meta');
        meta.append(el('span', labels[t.priority] + ' приоритет', 'badge ' + t.priority));
        if (t.due_date) {
            const today = new Date();
            const local = [today.getFullYear(), String(today.getMonth() + 1).padStart(2, '0'), String(today.getDate()).padStart(2, '0')].join('-');
            meta.append(el('span', 'До ' + formatDate(t.due_date), t.due_date < local && t.status !== 'done' ? 'overdue' : ''));
        }
        if (t.project_id) {
            const p = state.projects.find(p => p.id === t.project_id);
            meta.append(el('span', p ? p.name : 'Проект'));
        }
        main.append(meta);
        const status = el('select', undefined, 'status-select');
        status.setAttribute('aria-label', 'Статус задачи «' + t.title + '»');
        for (const v of ['new', 'in_progress', 'done']) {
            const o = el('option', labels[v]);
            o.value = v;
            status.append(o);
        }
        status.value = t.status;
        status.addEventListener('change', async () => {
            status.disabled = true;
            try {
                await api('/api/tasks/' + t.id, 'PUT', { ...taskInput(t), status: status.value });
                await loadTasks();
                notice('Статус изменён');
            }
            catch (e) {
                status.value = t.status;
                notice(e.message);
            }
            finally {
                status.disabled = false;
            }
        });
        card.append(main, status);
        list.append(card);
    }
    $('#task-count').textContent = 'Всего: ' + result.total;
    $('#page-number').textContent = String(state.page);
    $('#prev-page').disabled = state.page === 1;
    $('#next-page').disabled = state.page * result.limit >= result.total;
}
function taskInput(t) {
    return { title: t.title, description: t.description, status: t.status, priority: t.priority, due_date: t.due_date, project_id: t.project_id, assignee_id: t.assignee_id };
}
async function openTask(id) {
    const t = id ? await api('/api/tasks/' + id) : null;
    const projectID = t ? t.project_id : (currentProject()?.id || null);
    const members = projectID ? await api('/api/projects/' + projectID + '/members') : [{ user_id: state.user.id, name: state.user.name }];
    state.task = t;
    state.taskProject = projectID;
    $('#task-context').textContent = projectID ? 'Проект: ' + (state.projects.find(p => p.id === projectID)?.name || 'Общий проект') : 'Личная задача';
    state.members = members;
    const f = $('#task-form');
    f.reset();
    f.querySelector('.form-error').textContent = '';
    $('#task-dialog-title').textContent = t ? 'Задача' : 'Новая задача';
    for (const k of ['title', 'description', 'status', 'priority', 'due_date'])
        if (t) {
            f.elements.namedItem(k).value = t[k];
        }
    const assignee = f.elements.namedItem('assignee_id');
    assignee.replaceChildren();
    const blank = el('option', 'Не назначен');
    blank.value = '';
    assignee.append(blank);
    for (const m of members) {
        const o = el('option', m.name);
        o.value = String(m.user_id);
        assignee.append(o);
    }
    assignee.value = t?.assignee_id ? String(t.assignee_id) : '';
    $('#task-dates').textContent = t ? 'Создана ' + formatDate(t.created_at) + ' · Изменена ' + formatDate(t.updated_at) : '';
    $('#delete-task').hidden = !t;
    $('#discussion').hidden = !t;
    $('#comment-form').reset();
    $('#comment-form .form-error').textContent = '';
    $('#comments').replaceChildren();
    $('#task-dialog').showModal();
    if (t) {
        try {
            await loadComments(t.id);
        }
        catch (e) {
            $('#comment-form .form-error').textContent = e.message;
        }
    }
}
async function loadComments(id) {
    const comments = await api('/api/tasks/' + id + '/comments');
    if (state.task?.id !== id) {
        return;
    }
    const container = $('#comments');
    container.replaceChildren();
    if (!comments.length) {
        container.append(el('p', 'Комментариев пока нет.', 'muted small'));
    }
    for (const c of comments) {
        const item = el('article', undefined, 'comment');
        item.append(el('div', c.author_name + ' · ' + formatDate(c.created_at), 'comment-meta'), el('p', c.body));
        container.append(item);
    }
}
async function loadMembers() {
    const p = currentProject();
    if (!p) {
        return;
    }
    const members = await api('/api/projects/' + p.id + '/members');
    const container = $('#members');
    container.replaceChildren();
    $('#member-form').hidden = p.role !== 'owner';
    for (const m of members) {
        const row = el('div', undefined, 'member'), info = el('div');
        info.append(el('div', m.name), el('div', m.email + ' · ' + (m.role === 'owner' ? 'Владелец' : 'Участник'), 'muted small'));
        row.append(info);
        if (p.role === 'owner' && m.role !== 'owner') {
            const remove = el('button', 'Убрать', 'quiet danger');
            remove.type = 'button';
            remove.setAttribute('aria-label', 'Убрать ' + m.name + ' из проекта');
            remove.addEventListener('click', async () => {
                remove.disabled = true;
                try {
                    await api('/api/projects/' + p.id + '/members/' + m.user_id, 'DELETE');
                    await loadMembers();
                    notice('Участник удалён');
                }
                catch (e) {
                    $('#team-error').textContent = e.message;
                }
                finally {
                    remove.disabled = false;
                }
            });
            row.append(remove);
        }
        container.append(row);
    }
}
function formAction(selector, action) {
    $(selector).addEventListener('submit', async (e) => {
        e.preventDefault();
        const f = e.currentTarget, error = f.querySelector('.form-error') || $('#auth-error'), button = f.querySelector('button:not([type="button"])');
        error.textContent = '';
        button.disabled = true;
        try {
            await action(f);
        }
        catch (e) {
            error.textContent = e.message;
        }
        finally {
            button.disabled = false;
        }
    });
}
formAction('#auth-form', async (f) => {
    const email = f.elements.email.value, password = f.elements.password.value;
    if (state.register) {
        if (new TextEncoder().encode(password).length > 72) {
            throw new Error('Пароль должен занимать не более 72 байт.');
        }
        await api('/api/auth/register', 'POST', { name: f.elements.name.value, email, password });
    }
    const user = await api('/api/auth/login', 'POST', { email, password });
    f.reset();
    await enter(user);
});
$('#auth-toggle').addEventListener('click', () => {
    state.register = !state.register;
    $('#name-label').hidden = !state.register;
    $('#legacy-note').hidden = !state.register;
    $('#auth-form').elements.name.required = state.register;
    $('#auth-form').elements.password.autocomplete = state.register ? 'new-password' : 'current-password';
    $('#auth-title').textContent = state.register ? 'Создайте аккаунт' : 'Рады вас видеть';
    $('#auth-submit').textContent = state.register ? 'Зарегистрироваться' : 'Войти';
    $('#auth-toggle').textContent = state.register ? 'Уже есть аккаунт? Войти' : 'Нет аккаунта? Зарегистрироваться';
    $('#auth-error').textContent = '';
});
$('#logout').addEventListener('click', async () => {
    try {
        await api('/api/auth/logout', 'POST');
        showAuth();
    }
    catch (e) {
        notice(e.message);
    }
});
$('nav').addEventListener('click', e => {
    const b = e.target.closest('[data-scope]');
    if (!b) {
        return;
    }
    state.scope = b.dataset.scope;
    state.page = 1;
    $('#filters').reset();
    renderNavigation();
    loadTasks();
});
let searchTimer;
$('#filters').addEventListener('submit', e => e.preventDefault());
$('#filters').addEventListener('input', () => {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
        state.page = 1;
        loadTasks();
    }, 250);
});
$('#filters').addEventListener('reset', () => {
    clearTimeout(searchTimer);
    setTimeout(() => {
        state.page = 1;
        loadTasks();
    }, 0);
});
$('#prev-page').addEventListener('click', () => {
    state.page--;
    loadTasks();
});
$('#next-page').addEventListener('click', () => {
    state.page++;
    loadTasks();
});
$('#new-task').addEventListener('click', () => openTask(null).catch(e => notice(e.message)));
formAction('#task-form', async (f) => {
    const d = new FormData(f);
    const inTask = { title: d.get('title'), description: d.get('description'), status: d.get('status'), priority: d.get('priority'), due_date: d.get('due_date'), assignee_id: d.get('assignee_id') ? Number(d.get('assignee_id')) : null, project_id: state.taskProject };
    const editing = !!state.task;
    await api('/api/tasks' + (editing ? '/' + state.task.id : ''), editing ? 'PUT' : 'POST', inTask);
    $('#task-dialog').close();
    await loadTasks();
    notice(editing ? 'Изменения сохранены' : 'Задача создана');
});
$('#delete-task').addEventListener('click', () => {
    $('#delete-error').textContent = '';
    $('#confirm-dialog').showModal();
});
$('#cancel-delete').addEventListener('click', () => $('#confirm-dialog').close());
$('#confirm-delete').addEventListener('click', async (e) => {
    e.currentTarget.disabled = true;
    try {
        await api('/api/tasks/' + state.task.id, 'DELETE');
        $('#confirm-dialog').close();
        $('#task-dialog').close();
        await loadTasks();
        notice('Задача удалена');
    }
    catch (e) {
        $('#delete-error').textContent = e.message;
    }
    finally {
        $('#confirm-delete').disabled = false;
    }
});
formAction('#comment-form', async (f) => {
    await api('/api/tasks/' + state.task.id + '/comments', 'POST', { body: f.elements.body.value });
    f.reset();
    await loadComments(state.task.id);
});
$('#new-project').addEventListener('click', () => {
    $('#project-form').reset();
    $('#project-form .form-error').textContent = '';
    $('#project-dialog').showModal();
});
formAction('#project-form', async (f) => {
    const p = await api('/api/projects', 'POST', { name: f.elements.name.value });
    await loadProjects();
    state.scope = String(p.id);
    state.page = 1;
    $('#filters').reset();
    renderNavigation();
    $('#project-dialog').close();
    await loadTasks();
    notice('Проект создан');
});
$('#team-button').addEventListener('click', async () => {
    $('#team-error').textContent = '';
    $('#member-form .form-error').textContent = '';
    $('#member-form').reset();
    try {
        await loadMembers();
        $('#team-dialog').showModal();
    }
    catch (e) {
        notice(e.message);
    }
});
formAction('#member-form', async (f) => {
    await api('/api/projects/' + currentProject().id + '/members', 'POST', { email: f.elements.email.value });
    f.reset();
    await loadMembers();
    notice('Участник добавлен');
});
document.querySelectorAll('.close-dialog').forEach(b => b.addEventListener('click', () => b.closest('dialog').close()));
(async () => {
    try {
        const u = await api('/api/me');
        await enter(u);
    }
    catch (e) {
        showAuth();
        if (!e.message.startsWith('Войдите')) {
            $('#auth-error').textContent = e.message;
        }
    }
})();
