(function () {
    const byId = id => document.getElementById(id);
    const content = byId('adminContent');
    const message = byId('pageMessage');
    const pendingBanner = byId('pendingBanner');
    const usersBody = byId('usersBody');
    const livesBody = byId('livesBody');
    const livesScopeSelect = byId('livesScopeSelect');
    const livesAccountCol = byId('livesAccountCol');

    let isPlatformAdmin = false;

    function showMessage(text, kind = 'error') {
        message.textContent = text;
        message.className = `message visible ${kind}`;
    }

    function clearMessage() {
        message.textContent = '';
        message.className = 'message';
    }

    function cell(row, value) {
        const td = document.createElement('td');
        td.textContent = value == null || value === '' ? '—' : String(value);
        row.appendChild(td);
        return td;
    }

    function actionButton(label, className, handler) {
        const button = document.createElement('button');
        button.type = 'button';
        button.textContent = label;
        if (className) button.className = className;
        button.addEventListener('click', handler);
        return button;
    }

    async function api(path, options) {
        const response = await window.TLMAuth.authFetch(path, options);
        const payload = await response.json().catch(() => ({}));
        if (!response.ok) throw new Error(payload.error || `Erro HTTP ${response.status}`);
        return payload;
    }

    // ---- Helpers puros (cobertos por admin-legacy.test.mjs) ----

    function formatDay(day) {
        const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(String(day || ''));
        return match ? `${match[3]}/${match[2]}/${match[1]}` : (day || '—');
    }

    function formatTime(value) {
        if (!value) return '—';
        const date = new Date(value);
        if (Number.isNaN(date.getTime())) return '—';
        return date.toLocaleTimeString('pt-BR', { hour: '2-digit', minute: '2-digit' });
    }

    function formatDuration(start, end) {
        if (!start || !end) return 'Em andamento';
        const ms = new Date(end).getTime() - new Date(start).getTime();
        if (!Number.isFinite(ms) || ms < 0) return '—';
        const minutes = Math.round(ms / 60000);
        return `${Math.floor(minutes / 60)}h ${minutes % 60}min`;
    }

    function sessionDeleteParams(live) {
        return new URLSearchParams({ id: live.id, live: live.name || '', day: live.day || '' }).toString();
    }

    // ---- fim dos helpers puros ----

    function renderUsers(users, pendingCount) {
        usersBody.replaceChildren();
        const accounts = (users || []).filter(user => user.role !== 'admin');
        const pending = typeof pendingCount === 'number'
            ? pendingCount
            : accounts.filter(user => !user.active).length;

        if (pendingBanner) {
            if (pending > 0) {
                pendingBanner.textContent = pending === 1
                    ? '1 cadastro aguardando aprovação.'
                    : `${pending} cadastros aguardando aprovação.`;
                pendingBanner.classList.add('visible');
            } else {
                pendingBanner.classList.remove('visible');
            }
        }

        if (!accounts.length) {
            const row = document.createElement('tr');
            cell(row, 'Nenhuma conta cadastrada.').colSpan = 3;
            usersBody.appendChild(row);
            return;
        }

        accounts.forEach(user => {
            const row = document.createElement('tr');
            if (!user.active) row.className = 'pending-row';
            cell(row, user.email);

            const statusCell = document.createElement('td');
            const badge = document.createElement('span');
            badge.className = `badge ${user.active ? 'approved' : 'pending'}`;
            badge.textContent = user.active ? 'Ativa' : 'Aguardando aprovação';
            statusCell.appendChild(badge);
            row.appendChild(statusCell);

            const actions = document.createElement('td');
            actions.appendChild(actionButton(
                user.active ? 'Suspender' : 'Aprovar',
                user.active ? 'secondary' : 'approve',
                () => toggleUser(user)
            ));
            actions.appendChild(actionButton('Remover', 'danger', () => deleteUser(user)));
            row.appendChild(actions);
            usersBody.appendChild(row);
        });
    }

    async function loadUsers() {
        try {
            const payload = await api('/api/admin/users');
            renderUsers(payload.users || [], payload.pendingCount);
        } catch (error) {
            showMessage(error.message);
        }
    }

    async function createUser(event) {
        if (event) event.preventDefault();
        clearMessage();
        const emailInput = byId('subscriberEmail');
        const passwordInput = byId('subscriberPassword');
        const btn = byId('createSubscriberBtn');
        const email = emailInput.value.trim();
        const password = passwordInput.value;
        if (!email || password.length < 12) {
            showMessage('Informe o e-mail e uma senha com pelo menos 12 caracteres.');
            return;
        }
        btn.disabled = true;
        try {
            await api('/api/admin/users', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ email, password, active: true }),
            });
            emailInput.value = '';
            passwordInput.value = '';
            showMessage('Conta cadastrada e liberada para acesso.', 'success');
            await loadUsers();
        } catch (error) {
            showMessage(error.message);
        } finally {
            btn.disabled = false;
        }
    }

    async function toggleUser(user) {
        clearMessage();
        try {
            await api('/api/admin/users/update', {
                method: 'PATCH',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ id: user.id, active: !user.active }),
            });
            showMessage(user.active ? 'Conta suspensa.' : 'Conta aprovada e liberada.', 'success');
            await loadUsers();
        } catch (error) {
            showMessage(error.message);
        }
    }

    async function deleteUser(user) {
        if (!confirm(`Remover a conta ${user.email}?`)) return;
        clearMessage();
        try {
            await api('/api/admin/users/delete?id=' + encodeURIComponent(user.id), { method: 'POST' });
            showMessage('Conta removida.', 'success');
            await loadUsers();
        } catch (error) {
            showMessage(error.message);
        }
    }

    function showingAllLives() {
        return isPlatformAdmin && livesScopeSelect && livesScopeSelect.value === 'all';
    }

    function renderLives(lives) {
        const showAccount = showingAllLives();
        if (livesAccountCol) livesAccountCol.hidden = !showAccount;
        const colSpan = showAccount ? 7 : 6;
        livesBody.replaceChildren();

        if (!lives || !lives.length) {
            const row = document.createElement('tr');
            cell(row, 'Nenhuma live registrada.').colSpan = colSpan;
            livesBody.appendChild(row);
            return;
        }

        lives.forEach(live => {
            const row = document.createElement('tr');
            cell(row, live.name);
            if (showAccount) cell(row, live.account || live.orgId || '—');
            cell(row, formatDay(live.day));
            cell(row, formatTime(live.startedAt));
            cell(row, formatDuration(live.startedAt, live.endedAt));
            cell(row, live.events || 0);
            const actions = document.createElement('td');
            actions.appendChild(actionButton('Apagar', 'danger', () => deleteLive(live)));
            row.appendChild(actions);
            livesBody.appendChild(row);
        });
    }

    async function loadLives() {
        try {
            const query = showingAllLives() ? '?scope=all&limit=200' : '?limit=200';
            const payload = await api('/api/admin/lives' + query);
            renderLives(payload.lives || []);
        } catch (error) {
            showMessage(error.message);
        }
    }

    async function deleteLive(live) {
        if (!live || !live.id) return;
        if (!confirm(`Apagar a live "${live.name}" do dia ${formatDay(live.day)}? Essa ação não pode ser desfeita.`)) return;
        clearMessage();
        try {
            await api('/api/admin/lives/session/delete?' + sessionDeleteParams(live), { method: 'POST' });
            showMessage('Live apagada.', 'success');
            await loadLives();
        } catch (error) {
            showMessage(error.message);
        }
    }

    byId('backBtn').addEventListener('click', () => { window.location.href = '/index.html'; });
    byId('logoutBtn').addEventListener('click', () => window.TLMAuth.signOut());
    byId('refreshUsersBtn').addEventListener('click', loadUsers);
    byId('refreshLivesBtn').addEventListener('click', loadLives);
    byId('createUserForm').addEventListener('submit', createUser);
    if (livesScopeSelect) livesScopeSelect.addEventListener('change', loadLives);

    (async function bootstrap() {
        const user = await window.TLMAuth.requireOrgManager();
        if (!user) return;
        isPlatformAdmin = user.role === 'admin';
        const hasOrg = !!user.orgId && !user.orgError;
        const who = user.email || user.displayName || user.id || 'modo local';
        byId('adminIdentity').textContent = isPlatformAdmin
            ? `Administrador: ${who}`
            : `Conta: ${who}`;

        content.style.display = 'block';
        byId('usersPanel').hidden = !isPlatformAdmin;
        byId('livesPanel').hidden = !(isPlatformAdmin || (hasOrg && user.canManageOrg));
        if (livesScopeSelect) {
            livesScopeSelect.hidden = !isPlatformAdmin;
            if (isPlatformAdmin) livesScopeSelect.value = 'all';
        }

        const tasks = [];
        if (isPlatformAdmin) tasks.push(loadUsers());
        if (isPlatformAdmin || (hasOrg && user.canManageOrg)) tasks.push(loadLives());
        await Promise.all(tasks);
    })();
})();
