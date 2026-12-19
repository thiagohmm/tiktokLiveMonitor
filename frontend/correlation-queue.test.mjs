import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { runInNewContext } from 'node:vm';

const source = readFileSync(new URL('./renderer.js', import.meta.url), 'utf8');
const section = (start, end) => source.slice(source.indexOf(start), source.indexOf(end));
const script = [
    section('const GIFT_TRANSLATIONS =', 'const usernameInput ='),
    section('function findTargetGiftRowByHistoryId(', 'async function loadTargetGiftHistoryFromApi('),
    section('function giftQueueSortKey(', 'function getTargetExpirationMinutes('),
    section('function addCorrelationMessageToList(', 'async function loadInitialState('),
].join('\n') + '\nglobalThis.__corr = { addUserToList, attachCorrelationToTargetGiftRow, applyCorrelationFeedbackSync, submitCorrelationFeedback };\n';

class Element {
    constructor() {
        this.dataset = {};
        this.children = [];
        this.attributes = {};
        this.style = {};
        this.className = '';
        this.hidden = false;
        this._text = '';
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
    get textContent() { return this._text; }
    set textContent(v) {
        this._text = String(v ?? '');
        if (v === '') this.children = [];
    }
    get innerText() { return this._text; }
    setAttribute(name, value) { this.attributes[name] = String(value); }
    getAttribute(name) { return this.attributes[name]; }
    addEventListener(name, handler) { this[name] = handler; }
    appendChild(child) { child.remove(); this.children.push(child); child.parent = this; return child; }
    prepend(child) { child.remove(); this.children.unshift(child); child.parent = this; return child; }
    remove() {
        if (this.parent) this.parent.children = this.parent.children.filter(c => c !== this);
        this.parent = null;
    }
    querySelectorAll(selector) {
        const names = selector.split(',').map(part => part.trim().slice(1));
        return this.children.flatMap(child => [
            ...(names.some(name => child.classList.contains(name)) ? [child] : []),
            ...child.querySelectorAll(selector)
        ]);
    }
    querySelector(selector) { return this.querySelectorAll(selector)[0] || null; }
    closest(selector) { return this.classList.contains(selector.slice(1)) ? this : this.parent?.closest(selector); }
}

function setup() {
    const requests = [];
    const userTableBody = new Element();
    const correlationMessagesTableBody = new Element();
    const badge = new Element();
    const targetGiftHistoryBtn = new Element();
    const context = {
        document: {
            createElement: () => new Element(),
            getElementById: id => (id === 'correlationModelBadge' ? badge : id === 'targetGiftHistoryBtn' ? targetGiftHistoryBtn : null),
        },
        userTableBody,
        correlationMessagesTableBody,
        autoRemoveTimers: {},
        activeModalType: null,
        sorteioLivePin: 'canal_teste',
        fetch: async (url, init) => {
            requests.push({ url, body: init?.body ? JSON.parse(init.body) : null });
            if (url === '/api/correlations/model') {
                return { ok: true, json: async () => ({ activeSource: 'trained', groupCount: 7, top1Accuracy: 0.92 }) };
            }
            return { ok: true, json: async () => ({ correlationId: 'corr-1', action: 'confirm' }) };
        },
        console: { error() {} },
        rememberLiveUser() {},
        addTargetGiftToHistory() {},
        createFollowerBadge() { return null; },
        followerStatusForDisplay() {},
        getTargetExpirationMs: () => 240000,
        markTargetGiftAnswered() {},
        loadPendingTargetGifts: async () => {},
        setTimeout: () => 1,
        clearTimeout: () => {},
    };
    runInNewContext(script, context);
    return { corr: context.__corr, userTableBody, requests, badge };
}

test('couples Random Forest question into Target Gift queue row and preserves pure giftName', async () => {
    const { corr, userTableBody, requests, badge } = setup();
    corr.addUserToList({
        historyId: 42,
        uniqueId: 'alice',
        nickname: 'Alice',
        giftName: 'Rosa',
        receivedAt: new Date().toISOString(),
    });

    const attached = corr.attachCorrelationToTargetGiftRow({
        correlationId: 'corr-alice-1',
        giftUserId: 'alice',
        giftNickname: 'Alice',
        giftName: 'Rosa',
        question: 'Qual música você recomenda?',
        confidence: 'high',
        score: 0.89,
        selectedSlot: 1,
        alternatives: [{ slot: 0, comment: 'toca sertanejo pf', score: 0.61 }],
    });
    assert.equal(attached, true);

    const row = userTableBody.children[0];
    assert.equal(row.dataset.giftName, 'Rosa', 'pure gift name must stay intact');
    const box = row.querySelector('.corr-inline-box');
    assert.ok(box, 'expected inline correlation box rendered inside target gift row');
    assert.equal(box.querySelector('.corr-inline-question').textContent, 'Qual música você recomenda?');
    assert.match(box.querySelector('.corr-inline-score').textContent, /89%/);

    // Swap via alternative button sends action='select' and updates question immediately.
    const altBtn = box.querySelector('.corr-alt-btn');
    assert.ok(altBtn, 'expected alternative swap button');
    altBtn.click();
    await new Promise(r => setImmediate(r));

    assert.equal(box.querySelector('.corr-inline-question').textContent, 'toca sertanejo pf');
    assert.equal(requests[0].url, '/api/correlations/feedback');
    assert.equal(requests[0].body.action, 'select');
    assert.equal(requests[0].body.selectedSlot, 0);
    assert.match(badge.textContent, /Floresta treinada · 7 feedback/);

    // SSE reject removes box cleanly.
    corr.applyCorrelationFeedbackSync({ correlationId: 'corr-alice-1', action: 'reject' });
    assert.equal(row.querySelector('.corr-inline-box'), null);
});

test('attaches new correlation to newer priority row instead of older bound row', () => {
    const { corr, userTableBody } = setup();
    const olderTs = new Date(Date.now() - 30000).toISOString();
    const newerTs = new Date().toISOString();

    corr.addUserToList({
        historyId: 10,
        uniqueId: 'bob',
        nickname: 'Bob',
        giftName: 'Rosa',
        receivedAt: olderTs,
    });
    corr.attachCorrelationToTargetGiftRow({
        correlationId: 'corr-bob-old',
        giftUserId: 'bob',
        giftNickname: 'Bob',
        giftName: 'Rosa',
        question: 'Pergunta antiga?',
        confidence: 'high',
        score: 0.9,
        selectedSlot: 0,
    });

    // Segunda entrega com fura-fila: reorderGiftQueue move esta linha para o topo (índice 0).
    corr.addUserToList({
        historyId: 11,
        uniqueId: 'bob',
        nickname: 'Bob',
        giftName: 'Rosa',
        isPriority: true,
        priorityAt: newerTs,
        receivedAt: newerTs,
    });
    const attached = corr.attachCorrelationToTargetGiftRow({
        correlationId: 'corr-bob-new',
        giftUserId: 'bob',
        giftNickname: 'Bob',
        giftName: 'Rosa',
        question: 'Pergunta nova?',
        confidence: 'high',
        score: 0.91,
        selectedSlot: 0,
    });
    assert.equal(attached, true);
    const rows = userTableBody.querySelectorAll('.user-row');
    const oldRow = rows.find(r => r.dataset.historyId === '10');
    const newRow = rows.find(r => r.dataset.historyId === '11');
    assert.equal(oldRow.dataset.correlationId, 'corr-bob-old');
    assert.equal(newRow.dataset.correlationId, 'corr-bob-new');
    assert.equal(newRow.querySelector('.corr-inline-question').textContent, 'Pergunta nova?');
});
