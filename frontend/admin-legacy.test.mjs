import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { runInNewContext } from 'node:vm';

const source = readFileSync(new URL('./admin.js', import.meta.url), 'utf8');
const start = source.indexOf('// ---- Helpers puros');
const end = source.indexOf('// ---- fim dos helpers puros ----');
assert.ok(start > 0 && end > start, 'helper markers must exist in admin.js');
const context = { URLSearchParams };
runInNewContext(source.slice(start, end), context);
const { formatDay, formatDuration, sessionDeleteParams } = context;

test('formatDay converts YYYY-MM-DD to pt-BR without timezone shift', () => {
    assert.equal(formatDay('2026-12-19'), '19/12/2026');
    assert.equal(formatDay(''), '—');
});

test('formatDuration handles finished and in-progress sessions', () => {
    assert.equal(formatDuration('2026-12-19T10:00:00Z', '2026-12-19T11:35:00Z'), '1h 35min');
    assert.equal(formatDuration('2026-12-19T10:00:00Z', ''), 'Em andamento');
});

test('sessionDeleteParams includes id, live and day safety guards', () => {
    const qs = sessionDeleteParams({ id: 'sess-1', name: 'mama_voodoo777', day: '2026-12-19' });
    const params = new URLSearchParams(qs);
    assert.equal(params.get('id'), 'sess-1');
    assert.equal(params.get('live'), 'mama_voodoo777');
    assert.equal(params.get('day'), '2026-12-19');
});
