import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { runInNewContext } from 'node:vm';

const source = readFileSync(new URL('./renderer.js', import.meta.url), 'utf8');
// Bloco do sorteio de pergunta: do marcador até o listener de fechamento do
// modal de histórico (que acompanha o bloco).
const section = source.slice(
    source.indexOf('const questionDrawBtn = document.getElementById(\'questionDrawBtn\');'),
    source.indexOf('historyModalCloseBtn.addEventListener')
);
const script = section
    + '\nglobalThis.__question = { drawQuestion, renderQuestionModal, openQuestionModal, closeQuestionModal, questionModalBackdrop, questionDrawBtn, questionDrawAgainBtn };\n';

const IDS = [
    'questionDrawBtn', 'questionModalBackdrop', 'questionModalBody',
    'questionModalCloseBtn', 'questionModalCloseBottomBtn', 'questionDrawAgainBtn'
];

class Element {
    constructor(id) {
        this.id = id;
        this.children = [];
        this.textContent = '';
        this.disabled = false;
        this.parent = null;
        this._innerHTML = '';
        this.classList = {
            contains: name => this.className.split(' ').includes(name),
            add: name => this.classList.toggle(name, true),
            remove: name => this.classList.toggle(name, false),
            toggle: (name, enabled) => {
                const classes = new Set(this.className.split(' ').filter(Boolean));
                if (enabled === undefined) enabled = !classes.has(name);
                if (enabled) classes.add(name); else classes.delete(name);
                this.className = [...classes].join(' ');
            }
        };
        this.className = '';
        this.listeners = {};
    }
    get innerHTML() { return this._innerHTML; }
    set innerHTML(value) {
        this._innerHTML = value;
        if (value === '') this.children = [];
    }
    replaceChildren(...children) { this.children = children; children.forEach(child => { child.parent = this; }); }
    appendChild(child) { this.children.push(child); child.parent = this; return child; }
    setAttribute(name, value) { this.attributes = { ...this.attributes, [name]: String(value) }; }
    addEventListener(name, handler) { this.listeners[name] = handler; }
    click() { if (this.listeners.click) this.listeners.click(); }
    allText() {
        return [this.textContent, ...this.children.map(child => child.allText())].join(' ');
    }
}

function setup({ fetchImpl } = {}) {
    const byId = {};
    for (const id of IDS) byId[id] = new Element(id);
    const context = {
        document: {
            createElement: () => new Element(),
            getElementById: id => byId[id] || null,
            addEventListener() {},
            activeElement: null
        },
        window: {},
        fetch: fetchImpl || (async () => ({ ok: true, status: 200, json: async () => ({}) })),
        console: { error() {} },
        setTimeout,
        clearTimeout,
        sorteioLivePin: ''
    };
    runInNewContext(script, context);
    return { context, byId, question: context.__question };
}

test('sorteio bem-sucedido: pop-up abre com a pergunta e contagem', async () => {
    const payload = { question: 'pq a sua corrida?', nickname: 'seguidor1', uniqueId: 'u1', timestamp: 1000, total: 2, live: 'live1' };
    const { question, byId } = setup({
        fetchImpl: async () => ({ ok: true, status: 200, json: async () => payload })
    });

    await question.drawQuestion();

    assert.ok(byId.questionModalBackdrop.classList.contains('is-open'));
    const text = byId.questionModalBody.allText();
    assert.match(text, /seguidor1/);
    assert.match(text, /pq a sua corrida\?/);
    assert.match(text, /2 pergunta\(s\) de seguidor restante/);
});

test('novo sorteio: novo fetch e pop-up permanece aberto', async () => {
    let calls = 0;
    const { question, byId } = setup({
        fetchImpl: async () => {
            calls += 1;
            return { ok: true, status: 200, json: async () => ({ question: `pergunta ${calls}`, nickname: 'seguidor1', uniqueId: 'u1', timestamp: 1000, total: 1, live: 'live1' }) };
        }
    });

    await question.drawQuestion();
    byId.questionDrawAgainBtn.click();
    await new Promise(resolve => setTimeout(resolve, 0));

    assert.equal(calls, 2);
    assert.ok(byId.questionModalBackdrop.classList.contains('is-open'));
    assert.match(byId.questionModalBody.allText(), /pergunta 2/);
});

test('erro de pool vazio: mensagem aparece no pop-up e ele abre', async () => {
    const { question, byId } = setup({
        fetchImpl: async () => ({ ok: false, status: 409, json: async () => ({ error: 'sem perguntas de seguidor disponíveis' }) })
    });

    await question.drawQuestion();

    assert.ok(byId.questionModalBackdrop.classList.contains('is-open'));
    assert.match(byId.questionModalBody.allText(), /sem perguntas de seguidor disponíveis/);
});

test('fechar: fecha o pop-up pelos dois botões e pelo backdrop', async () => {
    const { question, byId } = setup({
        fetchImpl: async () => ({ ok: true, status: 200, json: async () => ({ question: 'pq vai?', nickname: 'seguidor1', uniqueId: 'u1', timestamp: 1000, total: 0, live: 'live1' }) })
    });

    await question.drawQuestion();
    assert.ok(byId.questionModalBackdrop.classList.contains('is-open'));

    byId.questionModalCloseBottomBtn.click();
    assert.ok(!byId.questionModalBackdrop.classList.contains('is-open'));

    await question.drawQuestion();
    byId.questionModalCloseBtn.click();
    assert.ok(!byId.questionModalBackdrop.classList.contains('is-open'));

    await question.drawQuestion();
    const backdropListener = byId.questionModalBackdrop.listeners.click;
    backdropListener({ target: byId.questionModalBackdrop });
    assert.ok(!byId.questionModalBackdrop.classList.contains('is-open'));
});
