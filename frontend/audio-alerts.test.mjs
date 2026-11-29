import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { runInNewContext } from 'node:vm';

const source = readFileSync(new URL('./alerts.js', import.meta.url), 'utf8');
const ctx = {};
ctx.globalThis = ctx;
runInNewContext(source, ctx);

const {
    normalizePrefs,
    sanitizeSpokenName,
    sanitizeSpokenPhrase,
    shouldAlertTargetGift,
    formatTargetGiftSpeech,
    formatPixSpeech,
    formatEnqueteSpeech,
    createPixTicketTracker,
    createSpeechQueue,
} = ctx.TLMAlerts;

test('sanitizeSpokenName removes emojis, collapses flood and bounds length', () => {
    assert.equal(sanitizeSpokenName('🔥🔥 Joãoooooo  Silva 🎉🎉'), 'Joãooo Silva');
    assert.equal(sanitizeSpokenName('👑👑👑'), 'participante');
    const longName = 'A'.repeat(10) + 'bcdefghijklmnopqrstuvwxyz1234567890';
    assert.ok(Array.from(sanitizeSpokenName(longName, 20)).length <= 20);
});

test('sanitizeSpokenPhrase keeps punctuation and strips emoji noise', () => {
    assert.equal(
        sanitizeSpokenPhrase('Qual música você recomenda??? 🎸🎸 kkkkkkk'),
        'Qual música você recomenda??? kkk'
    );
});

test('shouldAlertTargetGift honors priority, all and off scopes', () => {
    assert.equal(shouldAlertTargetGift({ targetScope: 'priority' }, false), false);
    assert.equal(shouldAlertTargetGift({ targetScope: 'priority' }, true), true);
    assert.equal(shouldAlertTargetGift({ targetScope: 'all' }, false), true);
    assert.equal(shouldAlertTargetGift({ targetScope: 'off' }, true), false);
});

test('formatTargetGiftSpeech and formatPixSpeech produce natural pt-BR text', () => {
    assert.equal(
        formatTargetGiftSpeech({ nickname: 'Maria 🌸', giftName: 'Rosa', isPriority: true, tag: 'dedicatória' }),
        'Fura fila de Maria: Rosa, para dedicatória'
    );
    assert.equal(
        formatPixSpeech({ contactName: 'Carlos', paidFormatted: 'R$ 20,00' }),
        'Novo PIX na fila de Carlos, R$ 20,00'
    );
    assert.equal(
        formatEnqueteSpeech({ winner: 'Sim', tied: false, total: 12 }),
        'Enquete encerrada! Vencedora: Sim'
    );
    assert.equal(formatEnqueteSpeech({ winner: 'Sim', tied: false, total: 0 }), '');
});

test('createPixTicketTracker hydrates silently on first load and alerts only new pending tickets', () => {
    const tracker = createPixTicketTracker();
    const initial = tracker.process([
        { id: 10, status: 'pending' },
        { id: 11, status: 'pending' },
    ]);
    assert.deepEqual(Array.from(initial), [], 'initial page load must not trigger alerts');

    const sameLoad = tracker.process([
        { id: 10, status: 'pending' },
        { id: 11, status: 'pending' },
    ]);
    assert.deepEqual(Array.from(sameLoad), [], 'unchanged tickets must not re-alert');

    const withNew = tracker.process([
        { id: 11, status: 'pending' },
        { id: 12, status: 'pending' },
        { id: 13, status: 'answered' },
    ]);
    assert.deepEqual(Array.from(withNew, t => t.id), [12]);
});

test('createSpeechQueue caps pending utterances to prevent live lag', () => {
    const spoken = [];
    const callbacks = [];
    const q = createSpeechQueue(3, (text, done) => {
        spoken.push(text);
        callbacks.push(done);
    });

    q.enqueue('fala-1'); // inicia imediatamente
    q.enqueue('fala-2');
    q.enqueue('fala-3');
    q.enqueue('fala-4');
    q.enqueue('fala-5'); // descarta fala-2 para manter no máx 3 na espera

    assert.equal(spoken.length, 1);
    assert.equal(spoken[0], 'fala-1');
    assert.equal(q.pendingCount(), 3);

    while (callbacks.length > 0) {
        const next = callbacks.shift();
        next();
    }
    assert.deepEqual(spoken, ['fala-1', 'fala-3', 'fala-4', 'fala-5']);
});

test('normalizePrefs clamps volume and falls back safely', () => {
    const p = normalizePrefs({ volume: 9.5, targetScope: 'invalid', soundEnabled: 1 });
    assert.equal(p.volume, 1);
    assert.equal(p.targetScope, 'priority');
    assert.equal(p.soundEnabled, true);
    assert.equal(p.pixEnabled, true);
});
