import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { runInNewContext } from 'node:vm';

const source = readFileSync(new URL('./renderer.js', import.meta.url), 'utf8');
// Bloco da enquete é a última seção do renderer.js; expõe as funções p/ o teste.
const section = source.slice(source.indexOf("const enqueteToggleBtn = document.getElementById('enqueteToggleBtn');"));
const script = section
    + '\nglobalThis.__enquete = { applyEnqueteStateView, handleEnqueteStateEvent, handleEnqueteResultEvent, renderEnquete, renderEnqueteResults, formatEnqueteCountdown, stopEnqueteCountdown };\n';

// DOM mínimo: o suficiente para o render real da enquete (innerHTML, classes,
// texto e filhos).
class Element {
    constructor() {
        this.dataset = {};
        this.children = [];
        this.style = {};
        this.className = '';
        this.textContent = '';
        this.hidden = false;
        this.disabled = false;
        this.value = '';
        this.title = '';
        this.type = '';
        this._innerHTML = '';
        this.parent = null;
        this.classList = {
            contains: name => this.className.split(' ').includes(name),
            add: name => this.classList.toggle(name, true),
            toggle: (name, enabled) => {
                const classes = new Set(this.className.split(' ').filter(Boolean));
                if (enabled === undefined) enabled = !classes.has(name);
                if (enabled) classes.add(name); else classes.delete(name);
                this.className = [...classes].join(' ');
            }
        };
    }
    get innerHTML() { return this._innerHTML; }
    set innerHTML(value) {
        this._innerHTML = value;
        if (value === '') this.children = [];
    }
    appendChild(child) { this.children.push(child); child.parent = this; return child; }
    addEventListener(name, handler) { this[name] = handler; }
    focus() {}
    word() { return this.children[0]?.children[0]?.textContent || ''; }
    allText() {
        return [this.textContent, ...this.children.map(child => child.allText())].join(' ');
    }
}

const IDS = [
    'enqueteToggleBtn', 'enqueteResetBtn', 'enqueteQuestionInput', 'enqueteWordInput',
    'enqueteAddWordBtn', 'enqueteWords', 'enqueteStatus', 'enqueteResults',
    'enqueteTotal', 'enqueteCopyBtn', 'enqueteLiveLabel'
];

function setup() {
    const byId = {};
    for (const id of IDS) byId[id] = new Element();
    const context = {
        document: {
            createElement: () => new Element(),
            getElementById: id => byId[id] || null,
            activeElement: null
        },
        window: { confirm: () => true },
        fetch: async () => ({ ok: true, status: 200, json: async () => ({}) }),
        console: { error() {} },
        setTimeout,
        clearTimeout,
        sorteioLivePin: ''
    };
    runInNewContext(script, context);
    const results = () => byId.enqueteResults.children;
    return {
        context,
        byId,
        enquete: context.__enquete,
        banners: () => results().filter(el => el.classList.contains('enquete-final-banner')),
        rows: () => results().filter(el => el.classList.contains('enquete-result-row'))
    };
}

test('encerrada com vencedora: banner de resultado final no topo das barras', () => {
    const { enquete, banners, rows, byId } = setup();
    enquete.applyEnqueteStateView({
        active: false,
        question: 'Sim ou não, fechado?',
        options: [
            { word: 'sim', votes: 12, voters: [] },
            { word: 'não', votes: 3, voters: [] }
        ],
        total: 15,
        winner: 'sim',
        tied: false,
        startedAt: 1000,
        endedAt: 65000
    });
    assert.equal(banners().length, 1);
    assert.equal(byId.enqueteResults.children[0], banners()[0], 'banner fica antes das linhas');
    const text = banners()[0].allText();
    assert.match(text, /Resultado final · 15 voto\(s\)/);
    assert.match(text, /encerrada às \d{2}:\d{2}/);
    assert.match(text, /Sim ou não, fechado\?/);
    assert.match(text, /🏆 Vencedora: "sim"/);
    const [winnerRow, loserRow] = rows();
    assert.equal(winnerRow.word(), 'sim');
    assert.ok(winnerRow.classList.contains('leading'));
    assert.ok(!loserRow.classList.contains('leading'));
    assert.ok(!loserRow.classList.contains('tied'));
});

test('encerrada com empate: banner de empate e só a vencedora em destaque', () => {
    const { enquete, banners, rows } = setup();
    enquete.applyEnqueteStateView({
        active: false,
        question: '',
        options: [
            { word: 'sim', votes: 5, voters: [] },
            { word: 'não', votes: 5, voters: [] }
        ],
        total: 10,
        winner: 'sim',
        tied: true,
        startedAt: 0,
        endedAt: 120000
    });
    assert.equal(banners().length, 1);
    assert.match(banners()[0].allText(), /🤝 Empate — vence por ordem de cadastro: "sim"/);
    const [winnerRow, tiedRow] = rows();
    assert.equal(winnerRow.word(), 'sim');
    assert.ok(winnerRow.classList.contains('leading'));
    assert.ok(!winnerRow.classList.contains('tied'));
    assert.equal(tiedRow.word(), 'não');
    assert.ok(tiedRow.classList.contains('tied'));
    assert.ok(!tiedRow.classList.contains('leading'));
});

test('enquete aberta: sem banner, destaque nas linhas à frente', () => {
    const { enquete, banners, rows } = setup();
    enquete.applyEnqueteStateView({
        active: true,
        question: '',
        options: [
            { word: 'sim', votes: 2, voters: [] },
            { word: 'não', votes: 7, voters: [] }
        ],
        total: 9,
        winner: '',
        tied: false,
        startedAt: 1000,
        endedAt: 0
    });
    assert.equal(banners().length, 0);
    assert.ok(!rows()[0].classList.contains('leading')); // 'sim' (2) não é a líder
    assert.ok(rows()[1].classList.contains('leading')); // 'não' (7) lidera
});

test('encerrada sem votos: sem banner', () => {
    const { enquete, banners, byId } = setup();
    enquete.applyEnqueteStateView({
        active: false,
        question: '',
        options: [
            { word: 'sim', votes: 0, voters: [] },
            { word: 'não', votes: 0, voters: [] }
        ],
        total: 0,
        winner: '',
        tied: false,
        startedAt: 1000,
        endedAt: 2000
    });
    assert.equal(banners().length, 0);
    assert.equal(byId.enqueteTotal.textContent, '0');
});

test('evento SSE enquete-result mantém o banner após o encerramento', () => {
    const { enquete, banners } = setup();
    enquete.applyEnqueteStateView({
        active: true,
        question: '',
        options: [
            { word: 'sim', votes: 4, voters: [] },
            { word: 'não', votes: 1, voters: [] }
        ],
        total: 5,
        winner: '',
        tied: false,
        startedAt: 1000,
        endedAt: 0
    });
    assert.equal(banners().length, 0);
    enquete.handleEnqueteResultEvent({
        active: false,
        winner: 'sim',
        tied: false,
        options: [
            { word: 'sim', votes: 4, voters: [] },
            { word: 'não', votes: 1, voters: [] }
        ],
        endedAt: 90000
    });
    assert.equal(banners().length, 1);
    assert.match(banners()[0].allText(), /🏆 Vencedora: "sim"/);
});

test('formatEnqueteCountdown formata MM:SS e nunca fica negativo', () => {
    const { enquete } = setup();
    assert.equal(enquete.formatEnqueteCountdown(1000 + 90_000, 1000), '01:30');
    assert.equal(enquete.formatEnqueteCountdown(1000 + 4_200, 1000), '00:05');
    assert.equal(enquete.formatEnqueteCountdown(1000, 5000), '00:00');
});
