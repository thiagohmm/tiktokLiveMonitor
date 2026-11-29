// Alertas Sonoros (Web Audio API) e Leitura em Voz Alta (Web Speech API / TTS)
// Preferências individuais por navegador (localStorage), sem custo de servidor.
(function (root) {
    'use strict';

    const STORAGE_KEY = 'tlm.audioAlerts.v1';
    const MAX_SPEECH_QUEUE = 5;

    const DEFAULT_PREFS = Object.freeze({
        soundEnabled: false,
        ttsEnabled: false,
        volume: 0.8,
        targetScope: 'priority', // 'priority' | 'all' | 'off'
        readQuestionInTTS: false,
        pixEnabled: true,
        enqueteEnabled: true,
    });

    function normalizePrefs(raw) {
        const src = raw && typeof raw === 'object' ? raw : {};
        const vol = Number(src.volume);
        const volume = Number.isFinite(vol) ? Math.min(1, Math.max(0, vol)) : DEFAULT_PREFS.volume;
        const scope = src.targetScope === 'all' || src.targetScope === 'off' || src.targetScope === 'priority'
            ? src.targetScope
            : DEFAULT_PREFS.targetScope;
        return {
            soundEnabled: Boolean(src.soundEnabled),
            ttsEnabled: Boolean(src.ttsEnabled),
            volume,
            targetScope: scope,
            readQuestionInTTS: Boolean(src.readQuestionInTTS),
            pixEnabled: src.pixEnabled === undefined ? DEFAULT_PREFS.pixEnabled : Boolean(src.pixEnabled),
            enqueteEnabled: src.enqueteEnabled === undefined ? DEFAULT_PREFS.enqueteEnabled : Boolean(src.enqueteEnabled),
        };
    }

    function collapseRepeatedChars(text) {
        return String(text || '').replace(/(.)\1{3,}/gu, '$1$1$1');
    }

    // Remove emojis/símbolos ruidosos e limita o comprimento para evitar spam no TTS.
    function sanitizeSpokenName(raw, maxChars = 28) {
        const cleaned = collapseRepeatedChars(raw)
            .replace(/[^\p{L}\p{N}\s._-]/gu, ' ')
            .replace(/\s+/g, ' ')
            .trim();
        if (!cleaned) return 'participante';
        const chars = Array.from(cleaned);
        if (chars.length <= maxChars) return cleaned;
        return chars.slice(0, maxChars).join('').trim();
    }

    function sanitizeSpokenPhrase(raw, maxChars = 110) {
        const cleaned = collapseRepeatedChars(raw)
            .replace(/[^\p{L}\p{N}\s$,.;:?!-]/gu, ' ')
            .replace(/\s+/g, ' ')
            .trim();
        if (!cleaned) return '';
        const chars = Array.from(cleaned);
        if (chars.length <= maxChars) return cleaned;
        return chars.slice(0, maxChars).join('').trim();
    }

    function shouldAlertTargetGift(prefs, isPriority) {
        const p = normalizePrefs(prefs);
        if (p.targetScope === 'off') return false;
        if (p.targetScope === 'all') return true;
        return Boolean(isPriority);
    }

    function formatTargetGiftSpeech(payload) {
        if (!payload) return '';
        const name = sanitizeSpokenName(payload.nickname || payload.uniqueId);
        const gift = sanitizeSpokenPhrase(payload.giftName || 'presente', 40) || 'presente';
        const tag = sanitizeSpokenPhrase(payload.tag || '', 32);
        const prefix = payload.isPriority ? 'Fura fila de' : 'Presente alvo de';
        const base = `${prefix} ${name}: ${gift}`;
        return tag ? `${base}, para ${tag}` : base;
    }

    function formatPixSpeech(payload) {
        if (!payload) return '';
        const name = sanitizeSpokenName(payload.contactName || 'cliente');
        const amount = sanitizeSpokenPhrase(payload.paidFormatted || '', 28);
        return amount ? `Novo PIX na fila de ${name}, ${amount}` : `Novo PIX na fila de ${name}`;
    }

    function formatEnqueteSpeech(payload) {
        if (!payload || !Number(payload.total)) return '';
        const winner = sanitizeSpokenPhrase(payload.winner || '', 40);
        if (!winner) return '';
        if (payload.tied) {
            return `Enquete encerrada com empate em ${winner}`;
        }
        return `Enquete encerrada! Vencedora: ${winner}`;
    }

    // Rastreia IDs pendentes da Fila PIX: hidrata em silêncio na 1ª carga e
    // devolve apenas os novos tickets pendentes nas cargas seguintes.
    function createPixTicketTracker() {
        let hydrated = false;
        const seenIds = new Set();
        return {
            process(tickets) {
                const list = Array.isArray(tickets) ? tickets : [];
                const fresh = [];
                for (const ticket of list) {
                    if (!ticket || ticket.status !== 'pending' || ticket.id == null) continue;
                    const key = String(ticket.id);
                    if (!seenIds.has(key)) {
                        seenIds.add(key);
                        if (hydrated) {
                            fresh.push(ticket);
                        }
                    }
                }
                if (seenIds.size > 500) {
                    const keep = Array.from(seenIds).slice(-300);
                    seenIds.clear();
                    for (const k of keep) seenIds.add(k);
                }
                hydrated = true;
                return fresh;
            },
            reset() {
                hydrated = false;
                seenIds.clear();
            },
        };
    }

    // Fila limitada de falas para não acumular atraso durante rajadas na live.
    function createSpeechQueue(maxSize, speakFn) {
        const limit = Math.max(1, Number(maxSize) || MAX_SPEECH_QUEUE);
        const queue = [];
        let speaking = false;

        function pump() {
            if (speaking || queue.length === 0) return;
            const nextText = queue.shift();
            speaking = true;
            let settled = false;
            const done = () => {
                if (settled) return;
                settled = true;
                speaking = false;
                pump();
            };
            try {
                speakFn(nextText, done);
            } catch (_) {
                done();
            }
        }

        return {
            enqueue(text) {
                const clean = String(text || '').trim();
                if (!clean) return 0;
                while (queue.length >= limit) {
                    queue.shift();
                }
                queue.push(clean);
                pump();
                return queue.length;
            },
            pendingCount() {
                return queue.length;
            },
            clear() {
                queue.length = 0;
            },
        };
    }

    // ── Camada de navegador (DOM + Web Audio + SpeechSynthesis) ──────────

    const TONE_SEQUENCES = {
        priority: [
            { freq: 880, dur: 0.11, type: 'triangle' },
            { freq: 1174.66, dur: 0.18, type: 'triangle' },
        ],
        target: [
            { freq: 659.25, dur: 0.14, type: 'sine' },
        ],
        pix: [
            { freq: 987.77, dur: 0.09, type: 'sine' },
            { freq: 1318.51, dur: 0.20, type: 'sine' },
        ],
        enquete: [
            { freq: 523.25, dur: 0.09, type: 'triangle' },
            { freq: 659.25, dur: 0.09, type: 'triangle' },
            { freq: 783.99, dur: 0.16, type: 'triangle' },
        ],
    };

    let prefs = DEFAULT_PREFS;
    let audioCtx = null;
    const pixTracker = createPixTicketTracker();

    function loadPrefs() {
        try {
            if (typeof localStorage === 'undefined') return { ...DEFAULT_PREFS };
            const raw = localStorage.getItem(STORAGE_KEY);
            if (!raw) return { ...DEFAULT_PREFS };
            return normalizePrefs(JSON.parse(raw));
        } catch (_) {
            return { ...DEFAULT_PREFS };
        }
    }

    function savePrefs(next) {
        prefs = normalizePrefs(next);
        try {
            if (typeof localStorage !== 'undefined') {
                localStorage.setItem(STORAGE_KEY, JSON.stringify(prefs));
            }
        } catch (_) { /* noop */ }
        syncHeaderBadge();
        return prefs;
    }

    function ensureAudioContext() {
        if (typeof window === 'undefined') return null;
        const Ctor = window.AudioContext || window.webkitAudioContext;
        if (!Ctor) return null;
        if (!audioCtx) {
            try { audioCtx = new Ctor(); } catch (_) { return null; }
        }
        if (audioCtx && audioCtx.state === 'suspended') {
            audioCtx.resume().catch(() => {});
        }
        return audioCtx;
    }

    function playTone(kind) {
        if (!prefs.soundEnabled || prefs.volume <= 0) return;
        const ctx = ensureAudioContext();
        if (!ctx) return;
        const notes = TONE_SEQUENCES[kind] || TONE_SEQUENCES.target;
        const peak = Math.max(0.02, Math.min(0.45, prefs.volume * 0.35));
        let cursor = ctx.currentTime + 0.01;

        for (const note of notes) {
            const osc = ctx.createOscillator();
            const gain = ctx.createGain();
            osc.type = note.type || 'sine';
            osc.frequency.setValueAtTime(note.freq, cursor);
            gain.gain.setValueAtTime(0.0001, cursor);
            gain.gain.linearRampToValueAtTime(peak, cursor + 0.015);
            gain.gain.exponentialRampToValueAtTime(0.0001, cursor + note.dur);
            osc.connect(gain);
            gain.connect(ctx.destination);
            osc.start(cursor);
            osc.stop(cursor + note.dur + 0.01);
            cursor += note.dur + 0.025;
        }
    }

    const speechQueue = createSpeechQueue(MAX_SPEECH_QUEUE, (text, done) => {
        if (typeof window === 'undefined' || !('speechSynthesis' in window) || typeof window.SpeechSynthesisUtterance !== 'function') {
            done();
            return;
        }
        const utterance = new window.SpeechSynthesisUtterance(text);
        utterance.lang = 'pt-BR';
        utterance.volume = Math.max(0.1, Math.min(1, prefs.volume));
        utterance.rate = 1.06;
        const timeout = setTimeout(done, 9000);
        const finish = () => {
            clearTimeout(timeout);
            done();
        };
        utterance.onend = finish;
        utterance.onerror = finish;
        window.speechSynthesis.speak(utterance);
    });

    function speak(text) {
        if (!prefs.ttsEnabled || prefs.volume <= 0 || !text) return;
        speechQueue.enqueue(text);
    }

    function onTargetGift(data) {
        if (!data || !shouldAlertTargetGift(prefs, data.isPriority)) return;
        playTone(data.isPriority ? 'priority' : 'target');
        speak(formatTargetGiftSpeech({
            nickname: data.nickname,
            uniqueId: data.uniqueId,
            giftName: typeof root.translateGiftName === 'function' ? root.translateGiftName(data.giftName) : data.giftName,
            isPriority: Boolean(data.isPriority),
            tag: data.tag || (typeof root.targetGiftTagFor === 'function' ? root.targetGiftTagFor(data.giftName) : ''),
        }));
    }

    function onCorrelation(data) {
        if (!data || data.replacement || !prefs.ttsEnabled || !prefs.readQuestionInTTS) return;
        if (String(data.confidence || '').toLowerCase() !== 'high') return;
        const question = sanitizeSpokenPhrase(data.question || '', 95);
        if (!question) return;
        const author = sanitizeSpokenName(data.giftNickname || data.giftUserId);
        speak(`Pergunta de ${author}: ${question}`);
    }

    function onPixTicketsLoaded(tickets, helpers) {
        const fresh = pixTracker.process(tickets);
        if (!prefs.pixEnabled || fresh.length === 0) return;
        playTone('pix');
        for (const ticket of fresh.slice(0, 3)) {
            const contactName = helpers && typeof helpers.contactLabel === 'function'
                ? helpers.contactLabel(ticket.contact)
                : (ticket.contact && (ticket.contact.pushName || ticket.contact.phoneE164)) || 'cliente';
            const paidFormatted = ticket.paidTotalCents > 0 && helpers && typeof helpers.formatBRL === 'function'
                ? helpers.formatBRL(ticket.paidTotalCents)
                : '';
            speak(formatPixSpeech({ contactName, paidFormatted }));
        }
    }

    function onEnqueteResult(data) {
        if (!prefs.enqueteEnabled || !data || !Number(data.total)) return;
        playTone('enquete');
        speak(formatEnqueteSpeech(data));
    }

    function testAlert() {
        ensureAudioContext();
        const prevSound = prefs.soundEnabled;
        const prevTts = prefs.ttsEnabled;
        prefs = { ...prefs, soundEnabled: true, ttsEnabled: true };
        playTone('priority');
        speak('Alertas sonoros e voz ativados no monitor.');
        prefs = { ...prefs, soundEnabled: prevSound, ttsEnabled: prevTts };
    }

    function syncHeaderBadge() {
        if (typeof document === 'undefined') return;
        const btn = document.getElementById('alertsBtn');
        if (!btn) return;
        const active = prefs.soundEnabled || prefs.ttsEnabled;
        btn.classList.toggle('alerts-active', active);
        btn.setAttribute('aria-pressed', active ? 'true' : 'false');
    }

    function syncControlsFromPrefs() {
        if (typeof document === 'undefined') return;
        const byId = id => document.getElementById(id);
        const soundChk = byId('alertsSoundChk');
        const ttsChk = byId('alertsTtsChk');
        const volRange = byId('alertsVolumeRange');
        const volLabel = byId('alertsVolumeLabel');
        const scopeSel = byId('alertsTargetScopeSelect');
        const readQChk = byId('alertsReadQuestionChk');
        const pixChk = byId('alertsPixChk');
        const enqChk = byId('alertsEnqueteChk');

        if (soundChk) soundChk.checked = prefs.soundEnabled;
        if (ttsChk) ttsChk.checked = prefs.ttsEnabled;
        if (volRange) volRange.value = String(Math.round(prefs.volume * 100));
        if (volLabel) volLabel.textContent = `${Math.round(prefs.volume * 100)}%`;
        if (scopeSel) scopeSel.value = prefs.targetScope;
        if (readQChk) readQChk.checked = prefs.readQuestionInTTS;
        if (pixChk) pixChk.checked = prefs.pixEnabled;
        if (enqChk) enqChk.checked = prefs.enqueteEnabled;
        syncHeaderBadge();
    }

    function bindUI() {
        if (typeof document === 'undefined') return;
        prefs = loadPrefs();
        const btn = document.getElementById('alertsBtn');
        const popover = document.getElementById('alertsPopover');
        if (!btn || !popover || btn.dataset.bound === '1') return;
        btn.dataset.bound = '1';

        syncControlsFromPrefs();

        const setOpen = open => {
            popover.hidden = !open;
            btn.setAttribute('aria-expanded', open ? 'true' : 'false');
            if (open) {
                ensureAudioContext();
                syncControlsFromPrefs();
            }
        };

        btn.addEventListener('click', event => {
            event.stopPropagation();
            setOpen(popover.hidden);
        });

        popover.addEventListener('click', event => event.stopPropagation());

        document.addEventListener('click', () => {
            if (!popover.hidden) setOpen(false);
        });
        document.addEventListener('keydown', event => {
            if (event.key === 'Escape' && !popover.hidden) setOpen(false);
        });

        const readControls = () => {
            ensureAudioContext();
            const byId = id => document.getElementById(id);
            const volRaw = Number(byId('alertsVolumeRange')?.value ?? 80);
            const updated = savePrefs({
                soundEnabled: Boolean(byId('alertsSoundChk')?.checked),
                ttsEnabled: Boolean(byId('alertsTtsChk')?.checked),
                volume: Math.max(0, Math.min(1, volRaw / 100)),
                targetScope: byId('alertsTargetScopeSelect')?.value || 'priority',
                readQuestionInTTS: Boolean(byId('alertsReadQuestionChk')?.checked),
                pixEnabled: Boolean(byId('alertsPixChk')?.checked),
                enqueteEnabled: Boolean(byId('alertsEnqueteChk')?.checked),
            });
            const volLabel = byId('alertsVolumeLabel');
            if (volLabel) volLabel.textContent = `${Math.round(updated.volume * 100)}%`;
        };

        for (const id of ['alertsSoundChk', 'alertsTtsChk', 'alertsTargetScopeSelect', 'alertsReadQuestionChk', 'alertsPixChk', 'alertsEnqueteChk']) {
            const node = document.getElementById(id);
            if (node) node.addEventListener('change', readControls);
        }
        const volRange = document.getElementById('alertsVolumeRange');
        if (volRange) volRange.addEventListener('input', readControls);

        const testBtn = document.getElementById('alertsTestBtn');
        if (testBtn) testBtn.addEventListener('click', testAlert);
    }

    if (typeof document !== 'undefined') {
        if (document.readyState === 'loading') {
            document.addEventListener('DOMContentLoaded', bindUI);
        } else {
            bindUI();
        }
    }

    root.TLMAlerts = {
        DEFAULT_PREFS,
        MAX_SPEECH_QUEUE,
        normalizePrefs,
        sanitizeSpokenName,
        sanitizeSpokenPhrase,
        shouldAlertTargetGift,
        formatTargetGiftSpeech,
        formatPixSpeech,
        formatEnqueteSpeech,
        createPixTicketTracker,
        createSpeechQueue,
        onTargetGift,
        onCorrelation,
        onPixTicketsLoaded,
        onEnqueteResult,
        testAlert,
        bindUI,
    };
})(typeof globalThis !== 'undefined' ? globalThis : window);
