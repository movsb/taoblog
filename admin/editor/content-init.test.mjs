import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';

function registry() {
	let ready;
	const context = { window: {}, document: { addEventListener(type, fn) { ready = fn; } }, console: { error() {} } };
	vm.runInNewContext(readFileSync(new URL('../../theme/init.js', import.meta.url), 'utf8'), context);
	return { app: context.window.TaoBlog, ready, document: context.document };
}

test('initializers run on page load and preview replacement with cleanup and failure isolation', () => {
	const { app, ready, document } = registry();
	const events = [];
	app.contentInitializers.push(root => { events.push(root); return () => events.push('cleanup'); });
	app.contentInitializers.push(() => { throw new Error('broken extension'); });
	app.contentInitializers.push(() => events.push('last'));
	ready();
	assert.deepEqual(events, [document, 'last']);
	const preview = {};
	app.initializeContent(preview);
	app.initializeContent(preview);
	assert.deepEqual(events.slice(2), [preview, 'last', 'cleanup', preview, 'last']);
	app.disposeContent(preview);
	assert.equal(events.at(-1), 'cleanup');
});

test('node initialization deduplicates bindings but initializes newly inserted nodes', () => {
	const { app } = registry();
	let nodes = [{}, {}];
	const root = { querySelectorAll: () => nodes };
	assert.equal(app.contentNodes(root, 'img', 'images').length, 2);
	assert.equal(app.contentNodes(root, 'img', 'images').length, 0);
	nodes = [nodes[0], {}];
	assert.equal(app.contentNodes(root, 'img', 'images').length, 1);
	assert.equal(app.contentNodes(root, 'img', 'another-extension').length, 2);
});

test('lightbox reinitialization destroys the old instance and removes global listeners', () => {
	const document = new EventTarget();
	const window = new EventTarget();
	const roots = new Set();
	document.querySelectorAll = () => [];
	document.createElement = () => ({ firstElementChild: {
		style: {}, classList: { remove() {} }, addEventListener() {}, querySelectorAll: () => [], remove() { roots.delete(this); },
	} });
	document.body = { appendChild(root) { roots.add(root); } };
	const context = { window, document, console, AbortController, setTimeout, clearTimeout };
	vm.runInNewContext(readFileSync(new URL('../../theme/init.js', import.meta.url), 'utf8'), context);
	vm.runInNewContext(readFileSync(new URL('../../theme/share/lightbox/lightbox.js', import.meta.url), 'utf8'), context);
	const app = window.TaoBlog;
	const preview = { querySelectorAll: () => [] };
	app.initializeContent(preview);
	const old = app.lightBox;
	assert.equal(roots.size, 1);
	app.initializeContent(preview);
	assert.notEqual(app.lightBox, old);
	assert.equal(old._events.signal.aborted, true);
	assert.equal(roots.size, 1);
	app.disposeContent(preview);
	assert.equal(roots.size, 0);
});
