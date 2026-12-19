import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { runInNewContext } from 'node:vm';

const read = file => readFileSync(new URL('./' + file, import.meta.url), 'utf8');

// ---- Puro: banner do modo assistente ----

const renderer = read('renderer.js');
const start = renderer.indexOf('function showLiveAssistantBanner(');
const end = renderer.indexOf('function laNode(');
assert.ok(start > 0 && end > start, 'banner helper must exist in renderer.js');

function fakeDocument(bannerExists) {
    const nodes = [];
    function element(tag) {
        const node = {
            tag,
            children: [],
            attributes: {},
            setAttribute(name, value) { this.attributes[name] = value; },
            appendChild(child) { this.children.push(child); return child; },
            insertBefore(child) { this.children.push(child); return child; },
            get textContent() {
                return this.children.map(c => (typeof c === 'string' ? c : c.textContent || '')).join('');
            },
            set textContent(value) { this.children = [value]; },
        };
        nodes.push(node);
        return node;
    }
    return {
        nodes,
        createElement: element,
        createTextNode: text => ({ textContent: String(text) }),
        getElementById: id => (bannerExists && id === 'liveAssistantBanner' ? { id } : null),
        querySelector: () => element('div'),
    };
}

function runBanner(live, bannerExists) {
    const document = fakeDocument(bannerExists);
    const context = { document };
    runInNewContext(renderer.slice(start, end), context);
    context.showLiveAssistantBanner(live);
    return document.nodes;
}

test('banner renders the bound live and the PIX org-wide notice', () => {
    const nodes = runBanner('live1', false);
    const banner = nodes[0];
    assert.equal(banner.id, 'liveAssistantBanner');
    const text = banner.children.map(c => c.textContent).join('');
    assert.match(text, /Conta restrita/);
    assert.match(text, /@live1/);
    assert.match(text, /organização inteira/);
});

test('banner is skipped without a live scope or when already present', () => {
    assert.equal(runBanner('', false).length, 0);
    assert.equal(runBanner('live1', true).length, 0);
});

// ---- Contrato: CSS e gating dos botões ----

test('assistant mode keeps only the two answer buttons visible', () => {
    const html = read('index.html');
    // Override: os botões de resposta voltam a aparecer para o assistente…
    assert.ok(html.includes('html.live-assistant #pixAnswerBtn:not(.pix-hidden)'));
    assert.ok(html.includes('html.live-assistant .action-btn'));
    // …e o sorteio de perguntas (rota bloqueada) fica oculto.
    assert.ok(html.includes('html.live-assistant #questionDrawBtn'));
    // O modo leitura continua escondendo enquete, sorteio, conexão e composer.
    for (const id of ['#enqueteToggleBtn', '#sorteioDrawBtn', '#connectBtn', '#pixComposer', '#pixClaimBtn']) {
        assert.ok(html.includes('.read-only ' + id), `read-only must hide ${id}`);
    }
});

test('pix.js gates the answer button on the assistant role', () => {
    const pix = read('pix.js');
    assert.ok(pix.includes('state.isAssistant'));
    assert.ok(pix.includes('(state.canPair || state.isAssistant)'));
    assert.ok(pix.includes('(state.readonly && !state.isAssistant)'));
    // Enviar mensagem continua proibido para o assistente (readonly).
    assert.ok(pix.includes('if (!input || !state.selected || state.readonly) return;'));
});

test('auth.js exposes the assistant role helpers', () => {
    const auth = read('auth.js');
    assert.ok(auth.includes("currentUser.orgRole === 'live_assistant'"));
    assert.ok(auth.includes('assistant_revoked'));
    assert.ok(auth.includes('isLiveAssistant,'));
    assert.ok(auth.includes('getLiveScope,'));
});

test('renderer.js enters assistant mode and loads the owner section', () => {
    assert.ok(renderer.includes('classList.toggle("live-assistant", isLiveAssistant)'));
    assert.ok(renderer.includes('loadLiveAssistants()'));
    assert.ok(renderer.includes('/api/lives/assistants'));
});

test('owner section manages the allowed-lives allowlist via POST', () => {
    // Adicionar live: formulário do dono faz POST com active:true.
    assert.ok(renderer.includes('function renderAddLiveForm('));
    assert.ok(renderer.includes("body: JSON.stringify({ username: input.value.trim(), active: true }),"));
    // Remover live: desativa (active:false) e o backend para o monitoramento.
    assert.ok(renderer.includes('Remover live'));
    assert.ok(renderer.includes("body: JSON.stringify({ username: username, active: false }),"));
    // Ambos passam pelo mesmo endpoint owner-only.
    const posts = renderer.split("laApi('/api/org/allowed-lives', {").length - 1;
    assert.ok(posts >= 2, 'expected add and remove POSTs to /api/org/allowed-lives');
    assert.ok(renderer.includes("method: 'POST',"));
});

test('empty allowlist no longer dead-ends: guidance + add form render', () => {
    // A mensagem antiga de beco sem saída foi substituída por orientação + formulário.
    assert.ok(!renderer.includes('Nenhuma live autorizada para esta organização.'));
    assert.ok(renderer.includes('Nenhuma live cadastrada'));
    assert.ok(renderer.includes('renderAddLiveForm(async'));
    // Após adicionar/remover, o datalist de autocomplete é repopulado.
    assert.ok(renderer.split('await loadAllowedLiveChoices();').length - 1 >= 3);
});