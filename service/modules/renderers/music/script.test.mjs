import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import vm from 'node:vm';

const script = readFileSync(new URL('./script.js', import.meta.url), 'utf8');

function setup() {
	const timers = [], handlers = {};
	const element = () => {
		const classes = new Set();
		return {
			dataset: {}, children: [], attributes: {}, style: { setProperty() {} },
			classList: { add: x => classes.add(x), remove: x => classes.delete(x), contains: x => classes.has(x), toggle(x, value) { if (value) classes.add(x); else classes.delete(x); } },
			setAttribute(name, value) { this.attributes[name] = String(value); if (name === 'data-pitch') this.dataset.pitch = String(value); },
			appendChild(child) { this.children.push(child); },
		};
	};
	const button = { ...element(), addEventListener(name, handler) { handlers['button:' + name] = handler; } };
	const hit = { ...element(), dataset: { start: '1', end: '1' }, closest: () => hit };
	const label = { textContent: '' };
	let keyboard, context;
	const score = {
		isConnected: true,
		dataset: { piano: '/piano.json', events: JSON.stringify({
			e: [{ s: 1, t: 0, p: 60, d: .2 }, { s: 2, t: 0, p: 64, d: .5 }, { s: 3, t: .15, p: 60, d: .5 }, { s: 4, t: .4, p: 61, d: .1 }],
			s: { 1: 0 }, p: { 1: [{ s: 1, t: 0, p: 60, d: .3 }] },
		}) },
		querySelector(selector) { return selector === '.music-play' ? button : selector === '.music-hit.is-selected' ? hit : selector === '.music-controls' ? {} : label; },
		querySelectorAll(selector) { return selector === '.music-hit' ? [hit] : []; },
		appendChild(child) { keyboard = child; },
		addEventListener(name, handler) { handlers[name] = handler; }, dispatchEvent() {},
	};
	class AudioContext {
		constructor() { context = this; }
		currentTime = 0;
		destination = {};
		resume() { return Promise.resolve(); }
		decodeAudioData() { return Promise.resolve({}); }
		createBufferSource() { return { playbackRate: {}, connect() { return this; }, disconnect() {}, start() {}, stop() {} }; }
		createGain() { return { gain: { setValueAtTime() {}, exponentialRampToValueAtTime() {} }, connect() { return this; }, disconnect() {} }; }
	}
	vm.runInNewContext(script, {
		window: { AudioContext, addEventListener() {} }, location: { href: 'https://example.org/' }, URL,
		document: { readyState: 'complete', documentElement: {}, querySelectorAll: () => [score], createElement: element, createElementNS: element },
		MutationObserver: class { observe() {} }, CustomEvent: class {},
		setTimeout(callback, delay) { const task = { callback, delay }; timers.push(task); return task; }, clearTimeout(task) { if (task) task.cancelled = true; },
		fetch: async () => ({ ok: true, json: async () => ({ zones: [{ low: 0, high: 127, root: 60, file: 'sample.mp3' }] }), arrayBuffer: async () => new ArrayBuffer(0) }),
	});
	const keys = keyboard.children[0].children;
	const pressed = () => keys.filter(key => key.classList.contains('is-playing')).map(key => Number(key.dataset.pitch)).sort((a, b) => a - b);
	const runTimer = delay => {
		const timer = timers.findLast(task => task.delay === delay && !task.cancelled && !task.ran);
		assert.ok(timer, `missing ${delay}ms timer`);
		timer.ran = true;
		timer.callback();
	};
	return { keys, pressed, handlers, hit, runTimer, tick(time) { context.currentTime = time; runTimer(50); } };
}

async function settle() { for (let i = 0; i < 30; i++) await Promise.resolve(); }

test('88 keys cover A0 through C8, with black keys painted last', () => {
	const { keys } = setup();
	assert.equal(keys.length, 88);
	assert.equal(keys.filter(key => key.attributes.class.endsWith('white')).length, 52);
	assert.equal(keys.filter(key => key.attributes.class.endsWith('black')).length, 36);
	assert.equal(keys[0].dataset.pitch, '21');
	assert.equal(keys[51].dataset.pitch, '108');
	assert.ok(keys.slice(52).every(key => key.attributes.class.endsWith('black')));
});

test('audio clock drives chords, overlapping notes, black keys and pause cleanup', async () => {
	const player = setup();
	player.handlers['button:click']();
	await settle();
	assert.deepEqual(player.pressed(), [], 'lookahead scheduling must not light keys early');
	player.tick(.06);
	assert.deepEqual(player.pressed(), [60, 64]);
	player.tick(.35);
	assert.deepEqual(player.pressed(), [60, 64], 'overlapping C4 stays held after its first instance ends');
	player.tick(.5);
	assert.deepEqual(player.pressed(), [60, 61, 64]);
	player.tick(.61);
	assert.deepEqual(player.pressed(), [60]);
	player.handlers['button:click']();
	assert.deepEqual(player.pressed(), [], 'pause releases every key');
});

test('single-note audition lights only its note and releases it at the end', async () => {
	const player = setup();
	player.handlers.click({ target: player.hit, detail: 1 });
	player.runTimer(250);
	await settle();
	assert.deepEqual(player.pressed(), []);
	player.tick(.06);
	assert.deepEqual(player.pressed(), [60]);
	player.tick(.4);
	assert.deepEqual(player.pressed(), []);
});
